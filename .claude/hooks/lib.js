'use strict';
// Shared by the status line and hooks. Node built-ins only.
const fs = require('fs');
const path = require('path');

const THRESHOLD = 70; // context percentage at which a handover update is due
const POSSIBLY_STALE_MS = 30 * 60 * 1000;
const HIDE_MS = 2 * 60 * 60 * 1000;

// Project root. Tests point it at a temp directory with setRoot().
let root = path.join(__dirname, '..', '..');
const setRoot = (dir) => {
  root = dir;
};
const rootPath = (...parts) => path.join(root, ...parts);
const stateDir = () => rootPath('.claude', 'state');
const agentsDir = () => path.join(stateDir(), 'agents');
const contextFile = (session) => path.join(stateDir(), `context-${session}.json`);
const warnedFile = (session) => path.join(stateDir(), `warned-${session}.json`);

// Hook JSON from stdin, or {} if it is missing or not a JSON object.
function readInput() {
  try {
    const input = JSON.parse(fs.readFileSync(0, 'utf8'));
    return input && typeof input === 'object' ? input : {};
  } catch {
    return {};
  }
}

// IDs become path segments (and reset deletes recursively), so reject anything unusual.
const safeId = (id) => (typeof id === 'string' && /^[A-Za-z0-9_-]{1,128}$/.test(id) ? id : '');

const sanitize = (value) =>
  String(value || 'agent').replace(/[^\w .:-]/g, '').slice(0, 40) || 'agent';

// Active agents for a session, oldest first. Unreadable and hidden entries are skipped.
function listActive(sessionId) {
  const session = safeId(sessionId);
  if (!session) return [];
  const dir = path.join(agentsDir(), session);
  let names;
  try {
    names = fs.readdirSync(dir);
  } catch {
    return [];
  }
  const agents = [];
  for (const name of names) {
    if (!name.endsWith('.json')) continue;
    try {
      const entry = JSON.parse(fs.readFileSync(path.join(dir, name), 'utf8'));
      const age = Date.now() - Date.parse(entry.started_at);
      if (!(age <= HIDE_MS)) continue;
      agents.push({
        type: sanitize(entry.agent_type),
        minutes: Math.max(0, Math.floor(age / 60000)),
        stale: age > POSSIBLY_STALE_MS,
        age,
      });
    } catch {
      // Removed or half-written while we were reading it.
    }
  }
  return agents.sort((a, b) => b.age - a.age);
}

const agentLabel = (agent) => `${agent.type} ${agent.minutes}m${agent.stale ? '?' : ''}`;

module.exports = {
  THRESHOLD,
  setRoot,
  rootPath,
  stateDir,
  agentsDir,
  contextFile,
  warnedFile,
  readInput,
  safeId,
  sanitize,
  listActive,
  agentLabel,
};
