// The flow that every profile runs. One iteration sends one API request (plus a
// token refresh when the access token is old), so the arrival rate of a profile is its
// request rate.
import http from 'k6/http';
import exec from 'k6/execution';
import { check, sleep } from 'k6';
import { Counter, Rate } from 'k6/metrics';

const BASE = (__ENV.BASE_URL || 'http://127.0.0.1:8080').replace(/\/$/, '');
const API = `${BASE}/api/v1`;
// Only for the throwaway accounts of a local load test.
const PASSWORD = __ENV.USER_PASSWORD || `load-test-${'x'.repeat(8)}`;

// Share of the requests that got 429.
const rateLimited = new Rate('rate_limited');
// Share of the requests that lost a race with another VU: 409 for an old
// version, or 404 for a todo or subtask that was just deleted.
const conflicts = new Rate('conflicts');
// How the VUs keep their tokens, and the API requests that got 401.
const refreshes = new Counter('auth_refreshes');
const relogins = new Counter('auth_relogins');
const unauthorized = new Counter('auth_unauthorized');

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

function refresh(s, kind) {
  return send('POST', `${API}/auth/refresh`, '/auth/refresh', { refresh_token: s.refresh }, null, {
    kind,
    expected: http.expectedStatuses(200, 429),
  });
}

// The tokens of a login or refresh response. They are renewed after 50% to 75%
// of the lifetime of the access token (7.5 to 11 minutes of 15), so that it
// doesn't expire in use and the VUs don't all renew at once.
function tokensOf(res) {
  const t = res.json();
  const lifetime = t.expires_in * 1000;
  const renewAt = Date.now() + lifetime * (0.5 + Math.random() * 0.25);
  return { token: t.access_token, refresh: t.refresh_token, renewAt, expiresAt: Date.now() + lifetime };
}

// Starts a session of the user, and registers it first if it doesn't exist.
function signIn(username) {
  let res = patiently(() => login(username, 'setup'));
  if (res.status === 401) {
    const user = { email: `${username}@load.example.com`, username, password: PASSWORD };
    must(patiently(() => send('POST', `${API}/auth/register`, '/auth/register', user, null, { kind: 'setup' })), 201, 409);
    res = patiently(() => login(username, 'setup'));
  }
  return { username, ...tokensOf(must(res, 200)) };
}

// The access token of a session of setup, which can take longer than a token
// lasts.
function fresh(s) {
  if (Date.now() >= s.renewAt) Object.assign(s, tokensOf(must(patiently(() => refresh(s, 'setup')), 200)));
  return s.token;
}

function ensureProject(owner, name) {
  const list = must(patiently(() => send('GET', `${API}/projects?limit=100`, '/projects', null, owner, { kind: 'setup' })), 200);
  const found = list.json('items').find((p) => p.name === name);
  if (found) return found.id;
  const body = { name, description: 'Created by the k6 load test' };
  return must(patiently(() => send('POST', `${API}/projects`, '/projects', body, owner, { kind: 'setup' })), 201).json('id');
}

// Creates or reuses a pool of users. Every user owns a project, and the next
// user of the pool is a collaborator in it. Then it starts one session for every
// VU: a refresh token works only once, so VUs can't share one.
export function prepare(count, vus) {
  const users = [];
  for (let i = 0; i < count; i++) users.push(signIn(`load_user_${i}`));
  for (let i = 0; i < count; i++) {
    const owner = users[i];
    const project = ensureProject(fresh(owner), `load-${i}`);
    owner.projects = (owner.projects || []).concat(project);
    if (count < 2) continue;
    const other = users[(i + 1) % count];
    const invite = must(patiently(() => send('POST', `${API}/projects/${project}/invitations`, '/projects/{id}/invitations',
      { identifier: other.username }, fresh(owner), { kind: 'setup' })), 201, 409);
    if (invite.status === 201) {
      must(patiently(() => send('POST', `${API}/invitations/${invite.json('id')}/accept`, '/invitations/{iid}/accept',
        null, fresh(other), { kind: 'setup' })), 200);
    }
    other.projects = (other.projects || []).concat(project);
  }
  const probe = patiently(() => send('GET', `${API}/projects/${users[0].projects[0]}/activity`, '/projects/{id}/activity',
    null, fresh(users[0]), { kind: 'setup', expected: http.expectedStatuses(200, 404, 405, 429) }));
  // Session i belongs to user i % count.
  const sessions = users.slice();
  for (let i = count; i < vus; i++) sessions.push(signIn(users[i % count].username));
  return { users, sessions, activity: probe.status === 200 };
}

// ---- The mix --------------------------------------------------------------

// State of one VU: its own session, and the todos and subtasks it knows.
let me = null;
// No second try after a 401 before this time.
let retryAt = 0;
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

// A pause of 5 to 10 seconds.
const backoff = () => 5000 * (1 + Math.random());

// Refreshes the session of the VU. It signs in again
// only if the refresh token no longer works, for example because a response got
// lost.
function renew() {
  if (me.refresh) {
    const res = refresh(me, 'auth');
    rateLimited.add(res.status === 429);
    if (res.status === 200) {
      Object.assign(me, tokensOf(res));
      refreshes.add(1);
      return true;
    }
    if (res.status !== 401) return false;
    me.refresh = null;
  }
  const res = login(me.username, 'auth');
  rateLimited.add(res.status === 429);
  if (res.status !== 200) return false;
  Object.assign(me, tokensOf(res));
  relogins.add(1);
  return true;
}

// Access tokens last 15 minutes. A VU takes its own session from setup and
// renews it before the token expires, also when it starts late.
function session(data) {
  if (!me) {
    const i = exec.vu.idInTest - 1;
    const user = data.users[i % data.users.length];
    // A VU without a session of setup signs in.
    me = { ...(data.sessions[i] || { username: user.username, renewAt: 0, expiresAt: 0 }), projects: user.projects };
  }
  for (let attempt = 0; attempt < 12 && Date.now() >= me.renewAt; attempt++) {
    if (renew()) return;
    // The token still works: try again in a later iteration. An expired one
    // would only get 401, so wait, for example for the refresh limit.
    if (Date.now() < me.expiresAt) me.renewAt = Date.now() + backoff();
    else sleep(backoff() / 1000);
  }
}

function call(method, path, name, body, opts) {
  const request = () => send(method, `${API}${path}`, name, body, me.token, opts);
  let res = request();
  if (res.status === 401) {
    unauthorized.add(1);
    // Renews and tries once more, after a pause.
    if (Date.now() >= retryAt) {
      retryAt = Date.now() + backoff();
      sleep(1 + Math.random());
      if (renew()) res = request();
    }
  }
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

const deleteSubtask = () => {
  if (subtasks.length === 0) return createSubtask();
  const s = pick(subtasks);
  forget(subtasks, s.id);
  return call('DELETE', `/subtasks/${s.id}`, '/subtasks/{sid}', null, stale);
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
    [2, toggleSubtask],
    [1, deleteSubtask],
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
