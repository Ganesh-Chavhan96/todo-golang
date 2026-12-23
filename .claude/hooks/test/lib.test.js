'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const lib = require('../lib.js');
const tracker = require('../track-agents.js');

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'hooks-lib-'));
lib.setRoot(tmp);
test.after(() => fs.rmSync(tmp, { recursive: true, force: true }));

test('safeId accepts plain IDs and rejects everything else', () => {
  assert.strictEqual(lib.safeId('ab-12_CD'), 'ab-12_CD');
  assert.strictEqual(lib.safeId('a'.repeat(128)), 'a'.repeat(128));
  for (const bad of ['', '..', '../x', 'a/b', 'a\\b', 'a b', 'a'.repeat(129), 7, null, undefined, ['a']]) {
    assert.strictEqual(lib.safeId(bad), '', JSON.stringify(bad));
  }
});

test('sanitize strips unsafe characters, limits length and has a fallback', () => {
  assert.strictEqual(lib.sanitize('\u001b[2J\nX'), '2JX');
  assert.strictEqual(lib.sanitize('plugin:developer-1 v2.0'), 'plugin:developer-1 v2.0');
  assert.strictEqual(lib.sanitize('a'.repeat(60)).length, 40);
  assert.strictEqual(lib.sanitize(undefined), 'agent');
  assert.strictEqual(lib.sanitize('\n\u0007'), 'agent');
});

test('start stores a sanitized type and stop removes the entry', () => {
  const ids = { session_id: 's1', agent_id: 'a1' };
  tracker.start({ ...ids, agent_type: '\u001b[2J\nX' });
  const file = path.join(lib.agentsDir(), 's1', 'a1.json');
  assert.strictEqual(JSON.parse(fs.readFileSync(file, 'utf8')).agent_type, '2JX');
  assert.strictEqual(lib.listActive('s1').length, 1);
  tracker.stop(ids);
  assert.deepStrictEqual(lib.listActive('s1'), []);
});

test('entries over 30 minutes are marked "?", over 2 hours hidden', () => {
  const dir = path.join(lib.agentsDir(), 's2');
  fs.mkdirSync(dir, { recursive: true });
  for (const [name, minutes] of [['fresh', 5], ['old', 45], ['dead', 121]]) {
    const started_at = new Date(Date.now() - minutes * 60000).toISOString();
    fs.writeFileSync(path.join(dir, `${name}.json`), JSON.stringify({ agent_type: name, started_at }));
  }
  fs.writeFileSync(path.join(dir, 'broken.json'), '{');
  assert.deepStrictEqual(lib.listActive('s2').map(lib.agentLabel), ['old 45m?', 'fresh 5m']);
});
