// The flow that every profile runs. One iteration sends one API request (plus a
// sign-in when the access token is old), so the arrival rate of a profile is its
// request rate.
import http from 'k6/http';
import exec from 'k6/execution';
import { check, sleep } from 'k6';
import { Rate } from 'k6/metrics';

const BASE = (__ENV.BASE_URL || 'http://127.0.0.1:8080').replace(/\/$/, '');
const API = `${BASE}/api/v1`;
// Only for the throwaway accounts of a local load test.
const PASSWORD = __ENV.USER_PASSWORD || `load-test-${'x'.repeat(8)}`;

// Share of the requests that got 429.
const rateLimited = new Rate('rate_limited');
// Share of the requests that lost a race with another VU: 409 for an old
// version, or 404 for a todo or subtask that was just deleted.
const conflicts = new Rate('conflicts');

// 409 and 429 aren't failures: they are counted by the rates above.
const EXPECTED = http.expectedStatuses(200, 201, 204, 409, 429);
const EXPECTED_STALE = http.expectedStatuses(200, 201, 204, 404, 409, 429);

function send(method, url, name, body, token, opts) {
  const o = opts || {};
  const headers = { 'Content-Type': 'application/json' };
  if (token) headers.Authorization = `Bearer ${token}`;
  return http.request(method, url, body ? JSON.stringify(body) : null, {
    headers,
    tags: { name: `${method} ${name}`, kind: o.kind || 'api' },
    responseCallback: o.expected || EXPECTED,
  });
}

// ---- Setup ----------------------------------------------------------------

// Retries a setup request for as long as it is rate limited. The limits of
// register and login are per IP address, and every request of k6 has the same.
function patiently(fn) {
  for (let attempt = 0; attempt < 60; attempt++) {
    const res = fn();
    if (res.status !== 429) return res;
    sleep(Number(res.headers['Retry-After'] || 1) + 0.1);
  }
  return exec.test.abort('setup was rate limited for too long');
}

function must(res, ...statuses) {
  if (!statuses.includes(res.status)) {
    exec.test.abort(`setup: ${res.request.method} ${res.url} returned ${res.status}: ${res.body}`);
  }
  return res;
}

function login(username, kind) {
  return send('POST', `${API}/auth/login`, '/auth/login', { identifier: username, password: PASSWORD }, null, {
    kind,
    // 401 in setup means that the user doesn't exist yet.
    expected: http.expectedStatuses(200, 401, 429),
  });
}

// Signs the user in, and registers it first if it doesn't exist.
function signIn(username) {
  let res = patiently(() => login(username, 'setup'));
  if (res.status === 401) {
    const user = { email: `${username}@load.example.com`, username, password: PASSWORD };
    must(patiently(() => send('POST', `${API}/auth/register`, '/auth/register', user, null, { kind: 'setup' })), 201, 409);
    res = patiently(() => login(username, 'setup'));
  }
  return must(res, 200).json('access_token');
}

function ensureProject(owner, name) {
  const list = must(patiently(() => send('GET', `${API}/projects?limit=100`, '/projects', null, owner, { kind: 'setup' })), 200);
  const found = list.json('items').find((p) => p.name === name);
  if (found) return found.id;
  const body = { name, description: 'Created by the k6 load test' };
  return must(patiently(() => send('POST', `${API}/projects`, '/projects', body, owner, { kind: 'setup' })), 201).json('id');
}

// Creates or reuses a pool of users. Every user owns a project, and the next
// user of the pool is a collaborator in it.
export function prepare(count) {
  const users = [];
  for (let i = 0; i < count; i++) {
    const username = `load_user_${i}`;
    const token = signIn(username);
    users.push({ username, token, at: Date.now() });
  }
  for (let i = 0; i < count; i++) {
    const owner = users[i];
    const project = ensureProject(owner.token, `load-${i}`);
    owner.projects = (owner.projects || []).concat(project);
    if (count < 2) continue;
    const other = users[(i + 1) % count];
    const invite = must(patiently(() => send('POST', `${API}/projects/${project}/invitations`, '/projects/{id}/invitations',
      { identifier: other.username }, owner.token, { kind: 'setup' })), 201, 409);
    if (invite.status === 201) {
      must(patiently(() => send('POST', `${API}/invitations/${invite.json('id')}/accept`, '/invitations/{iid}/accept',
        null, other.token, { kind: 'setup' })), 200);
    }
    other.projects = (other.projects || []).concat(project);
  }
  const probe = patiently(() => send('GET', `${API}/projects/${users[0].projects[0]}/activity`, '/projects/{id}/activity',
    null, users[0].token, { kind: 'setup', expected: http.expectedStatuses(200, 404, 405, 429) }));
  return { users, activity: probe.status === 200 };
}

// ---- The mix --------------------------------------------------------------

// State of one VU: its own session, and the todos and subtasks it knows.
let me = null;
const todos = [];
const subtasks = [];
const KEEP = 50;

const pick = (list) => list[Math.floor(Math.random() * list.length)];
const remember = (list, item) => {
  list.push(item);
  if (list.length > KEEP) list.shift();
};
const forget = (list, id) => {
  const i = list.findIndex((x) => x.id === id);
  if (i >= 0) list.splice(i, 1);
};

// Access tokens last 15 minutes. A VU signs in again after 7 to 12 minutes; the
// spread keeps the sign-ins under the limit per IP address. Every sign-in starts
// its own session, so VUs that share a user don't disturb each other.
function session(data) {
  if (!me) {
    const user = data.users[(exec.vu.idInTest - 1) % data.users.length];
    me = { ...user, renewAfter: (420 + Math.random() * 300) * 1000 };
  }
  if (Date.now() - me.at > me.renewAfter) {
    const res = login(me.username, 'auth');
    rateLimited.add(res.status === 429);
    if (res.status === 200) {
      me.token = res.json('access_token');
      me.at = Date.now();
    } else {
      me.renewAfter += 15000;
    }
  }
  return me;
}

function call(method, path, name, body, opts) {
  const res = send(method, `${API}${path}`, name, body, me.token, opts);
  rateLimited.add(res.status === 429);
  conflicts.add(res.status === 409 || res.status === 404);
  check(res, { 'status is expected': (r) => r.status < 400 || r.status === 404 || r.status === 409 || r.status === 429 });
  return res;
}

const stale = { expected: EXPECTED_STALE };
const todoOf = (t) => ({ id: t.id, version: t.version, status: t.status });

function listTodos() {
  const status = pick(['pending', 'in_progress', 'done']);
  const res = call('GET', `/projects/${pick(me.projects)}/todos?status=${status}`, '/projects/{id}/todos');
  if (res.status !== 200) return;
  for (const t of res.json('items').slice(0, 5)) {
    forget(todos, t.id);
    remember(todos, todoOf(t));
  }
}

function createTodo() {
  const res = call('POST', `/projects/${pick(me.projects)}/todos`, '/projects/{id}/todos', {
    title: `Load todo ${exec.vu.idInTest}-${exec.vu.iterationInInstance}`,
    description: 'Created by the k6 load test',
    priority: pick(['low', 'medium', 'high']),
  });
  if (res.status === 201) remember(todos, { ...todoOf(res.json()), mine: true });
}

// Runs fn with a known todo, or lists todos to learn some.
function withTodo(fn) {
  if (todos.length === 0) return Math.random() < 0.5 ? createTodo() : listTodos();
  return fn(pick(todos));
}

function update(todo, res) {
  if (res.status === 200) Object.assign(todo, todoOf(res.json()));
  else if (res.status === 404) forget(todos, todo.id);
}

const getTodo = () => withTodo((t) => update(t, call('GET', `/todos/${t.id}`, '/todos/{tid}', null, stale)));

const patchTodo = () => withTodo((t) => {
  const body = { version: t.version, title: `Edited ${Date.now()}`, priority: pick(['low', 'medium', 'high']) };
  const res = call('PATCH', `/todos/${t.id}`, '/todos/{tid}', body, stale);
  update(t, res);
  // Another VU changed it: the next list brings the new version.
  if (res.status === 409) forget(todos, t.id);
});

const moveTodo = () => withTodo((t) => update(t, call('POST', `/todos/${t.id}/move`, '/todos/{tid}/move',
  { status: pick(['pending', 'in_progress', 'done']) }, stale)));

// Only a VU's own todos, which keeps the others' 404s rare.
const deleteTodo = () => {
  const t = todos.find((x) => x.mine);
  if (!t) return createTodo();
  forget(todos, t.id);
  return call('DELETE', `/todos/${t.id}`, '/todos/{tid}', null, stale);
};

const createSubtask = () => withTodo((t) => {
  const res = call('POST', `/todos/${t.id}/subtasks`, '/todos/{tid}/subtasks', { title: 'Load subtask' }, stale);
  if (res.status === 201) remember(subtasks, { id: res.json('id') });
  else if (res.status === 404) forget(todos, t.id);
});

const listSubtasks = () => withTodo((t) => call('GET', `/todos/${t.id}/subtasks`, '/todos/{tid}/subtasks', null, stale));

const toggleSubtask = () => {
  if (subtasks.length === 0) return createSubtask();
  const s = pick(subtasks);
  const res = call('PATCH', `/subtasks/${s.id}`, '/subtasks/{sid}', { done: Math.random() < 0.5 }, stale);
  if (res.status === 404) forget(subtasks, s.id);
};

// The weights add up to 100: about 65% reads and 35% writes.
function mix(data) {
  return [
    [25, listTodos],
    [14, getTodo],
    [9, () => call('GET', '/projects', '/projects')],
    [5, () => call('GET', `/projects/${pick(me.projects)}`, '/projects/{id}')],
    [6, listSubtasks],
    [3, () => call('GET', '/auth/me', '/auth/me')],
    [2, () => call('GET', `/projects/${pick(me.projects)}/members`, '/projects/{id}/members')],
    [1, data.activity
      ? () => call('GET', `/projects/${pick(me.projects)}/activity`, '/projects/{id}/activity')
      : () => call('GET', '/invitations', '/invitations')],
    [9, createTodo],
    [8, patchTodo],
    [7, moveTodo],
    [5, deleteTodo],
    [3, createSubtask],
    [3, toggleSubtask],
  ];
}

export function iteration(data) {
  session(data);
  let n = Math.random() * 100;
  for (const [weight, run] of mix(data)) {
    n -= weight;
    if (n < 0) return run();
  }
}
