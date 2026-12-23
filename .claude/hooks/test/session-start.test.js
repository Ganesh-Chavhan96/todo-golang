'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const lib = require('../lib.js');
const { handoverContext, prune, MAX_CHARS, TRUNCATED } = require('../session-start.js');

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'hooks-start-'));
lib.setRoot(tmp);
test.after(() => fs.rmSync(tmp, { recursive: true, force: true }));

const note = path.join(tmp, '.claude', 'handover', 'CURRENT.md');
fs.mkdirSync(path.dirname(note), { recursive: true });

test('a short handover note is passed through', () => {
  fs.writeFileSync(note, 'short');
  assert.ok(handoverContext().endsWith('short'));
});

test('a long handover note is truncated with a pointer to the file', () => {
  fs.writeFileSync(note, 'x'.repeat(20000));
  const context = handoverContext();
  assert.strictEqual(context.length, MAX_CHARS);
  assert.ok(context.endsWith(TRUNCATED));
  assert.strictEqual(TRUNCATED, '\n[truncated, read .claude/handover/CURRENT.md]');
});

test('prune removes only state older than 3 days', () => {
  const old = new Date(Date.now() - 4 * 24 * 60 * 60 * 1000);
  const oldDir = path.join(lib.agentsDir(), 'old');
  const newDir = path.join(lib.agentsDir(), 'new');
  fs.mkdirSync(oldDir, { recursive: true });
  fs.mkdirSync(newDir);
  for (const file of [lib.contextFile('old'), lib.contextFile('new'), lib.warnedFile('old')]) {
    fs.writeFileSync(file, '{}');
  }
  for (const target of [oldDir, lib.contextFile('old'), lib.warnedFile('old'), lib.agentsDir()]) {
    fs.utimesSync(target, old, old);
  }
  prune();
  assert.deepStrictEqual(fs.readdirSync(lib.agentsDir()), ['new']);
  assert.deepStrictEqual(fs.readdirSync(lib.stateDir()).sort(), ['agents', 'context-new.json']);
});
