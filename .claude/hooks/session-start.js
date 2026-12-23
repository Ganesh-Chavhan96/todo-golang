'use strict';
// SessionStart: clear stale agent entries, prune old state and load the handover note.
const fs = require('fs');
const path = require('path');
const { rootPath, stateDir, agentsDir, readInput } = require('./lib.js');
const { reset } = require('./track-agents.js');

const HANDOVER = '.claude/handover/CURRENT.md';
const MAX_CHARS = 9800;
const TRUNCATED = `\n[truncated, read ${HANDOVER}]`;
const PRUNE_MS = 3 * 24 * 60 * 60 * 1000;

// Deletes state files and per-session agent folders not modified for 3 days.
function prune() {
  const cutoff = Date.now() - PRUNE_MS;
  // Only files directly in state/, and only folders directly in state/agents/.
  for (const [dir, folders] of [[stateDir(), false], [agentsDir(), true]]) {
    let entries;
    try {
      entries = fs.readdirSync(dir, { withFileTypes: true });
    } catch {
      continue;
    }
    for (const entry of entries) {
      if (entry.isDirectory() !== folders) continue;
      const target = path.join(dir, entry.name);
      try {
        if (fs.statSync(target).mtimeMs < cutoff) fs.rmSync(target, { recursive: true, force: true });
      } catch {
        // In use or already gone.
      }
    }
  }
}

// The handover note as session context, at most MAX_CHARS long. Throws if there is no note.
function handoverContext() {
  const content = fs.readFileSync(rootPath(HANDOVER), 'utf8');
  const context = `Handover notes from ${HANDOVER}:\n\n${content}`;
  if (context.length <= MAX_CHARS) return context;
  return context.slice(0, MAX_CHARS - TRUNCATED.length) + TRUNCATED;
}

function main() {
  const input = readInput();
  try {
    if (input.source === 'startup' || input.source === 'clear') reset(input);
    prune();
  } catch {
    // Failed cleanup must not block the handover.
  }

  try {
    process.stdout.write(
      JSON.stringify({
        hookSpecificOutput: { hookEventName: 'SessionStart', additionalContext: handoverContext() },
      }),
    );
  } catch {
    // No handover note yet.
  }
}

module.exports = { main, prune, handoverContext, MAX_CHARS, TRUNCATED };

if (require.main === module) main();
