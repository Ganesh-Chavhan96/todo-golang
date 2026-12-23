'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const lib = require('../lib.js');
const { run } = require('../context-warn.js');

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'hooks-warn-'));
lib.setRoot(tmp);
fs.mkdirSync(lib.stateDir(), { recursive: true });
test.after(() => fs.rmSync(tmp, { recursive: true, force: true }));

const at = (used, input = {}) => {
  fs.writeFileSync(lib.contextFile('s'), JSON.stringify({ used_percentage: used }));
  return run({ session_id: 's', hook_event_name: 'PostToolUse', ...input });
};

test('warns once per 10-point step and again after dropping below 70', () => {
  assert.strictEqual(at(69), '');
  assert.ok(at(72));
  assert.strictEqual(at(79), '');
  assert.ok(at(82));
  assert.strictEqual(at(82), '');
  assert.ok(at(91));
  assert.strictEqual(at(100), '');
  assert.strictEqual(at(75), '');
  assert.strictEqual(at(40), '');
  assert.ok(!fs.existsSync(lib.warnedFile('s')));
  assert.ok(at(70));
});

test('uses the event name from the input and skips subagent calls', () => {
  at(10);
  assert.strictEqual(at(85, { agent_id: 'a1' }), '');
  assert.strictEqual(JSON.parse(at(85)).hookSpecificOutput.hookEventName, 'PostToolUse');
});
