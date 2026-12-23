'use strict';
// Tracks active subagents, one file per agent: .claude/state/agents/<session_id>/<agent_id>.json
// main(<start|stop|reset>) reads the hook JSON from stdin.
const fs = require('fs');
const path = require('path');
const { agentsDir, readInput, safeId, sanitize } = require('./lib.js');

function start(input) {
  const session = safeId(input.session_id);
  const agent = safeId(input.agent_id);
  if (!session || !agent) return;
  const dir = path.join(agentsDir(), session);
  fs.mkdirSync(dir, { recursive: true });
  const entry = {
    agent_id: agent,
    agent_type: sanitize(input.agent_type),
    started_at: new Date().toISOString(),
  };
  fs.writeFileSync(path.join(dir, `${agent}.json`), JSON.stringify(entry));
}

function stop(input) {
  const session = safeId(input.session_id);
  const agent = safeId(input.agent_id);
  if (!session || !agent) return;
  fs.rmSync(path.join(agentsDir(), session, `${agent}.json`), { force: true });
}

function reset(input) {
  const session = safeId(input.session_id);
  if (!session) return;
  fs.rmSync(path.join(agentsDir(), session), { recursive: true, force: true });
}

function main(mode) {
  try {
    const action = { start, stop, reset }[mode];
    if (action) action(readInput());
  } catch {
    // Tracking must never disturb the session.
  }
}

module.exports = { main, start, stop, reset };

if (require.main === module) main(process.argv[2]);
