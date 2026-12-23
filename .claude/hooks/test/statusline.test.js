'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const lib = require('../lib.js');
const { contextSegment, render } = require('../../statusline.js');

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'hooks-status-'));
lib.setRoot(tmp);
test.after(() => fs.rmSync(tmp, { recursive: true, force: true }));

test('context colour changes at 50 and at the threshold', () => {
  const cases = [[null, 2, false], [49, 32, false], [50, 33, false], [69.9, 33, false], [70, 31, true], [95, 31, true]];
  for (const [used, color, warns] of cases) {
    const segment = contextSegment(used);
    assert.ok(segment.startsWith(`\x1b[${color}m`), `colour for ${used}`);
    assert.strictEqual(segment.includes('handover'), warns, `warning for ${used}`);
  }
});

test('render prints two lines, saves context and strips control characters', () => {
  const out = render({
    session_id: 'sess1',
    model: { display_name: 'Mo\u001b[2J\ndel' },
    context_window: { used_percentage: 12 },
    workspace: { current_dir: tmp },
  });
  assert.strictEqual(out.trimEnd().split('\n').length, 2);
  assert.ok(out.includes('Mo[2Jdel'));
  assert.ok(!out.includes('\x1b[2J'));
  assert.strictEqual(JSON.parse(fs.readFileSync(lib.contextFile('sess1'), 'utf8')).used_percentage, 12);
});
