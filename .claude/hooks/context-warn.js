'use strict';
// UserPromptSubmit and PostToolUse(Agent): ask for a handover update, once per 10-point step
// from the threshold (70, 80, 90).
const fs = require('fs');
const { THRESHOLD, contextFile, warnedFile, readInput, safeId } = require('./lib.js');

// Returns the hook output to print, or '' to stay silent.
function run(input) {
  const session = safeId(input.session_id);
  // agent_id means the call was made inside a subagent; only the main session is warned.
  if (!session || input.agent_id) return '';

  let used;
  try {
    used = JSON.parse(fs.readFileSync(contextFile(session), 'utf8')).used_percentage;
  } catch {
    return ''; // No state yet.
  }
  if (typeof used !== 'number') return '';

  const marker = warnedFile(session);
  if (used < THRESHOLD) {
    fs.rmSync(marker, { force: true });
    return '';
  }

  const step = Math.min(90, Math.floor(used / 10) * 10);
  let warned = 0;
  try {
    warned = JSON.parse(fs.readFileSync(marker, 'utf8')).step;
  } catch {
    // Not warned yet.
  }
  if (step <= warned) return '';
  fs.writeFileSync(marker, JSON.stringify({ step }));

  return JSON.stringify({
    hookSpecificOutput: {
      hookEventName: input.hook_event_name || 'UserPromptSubmit',
      additionalContext: `Context is at ${Math.floor(used)}%. Before continuing, update .claude/handover/CURRENT.md (delegate to a developer) with current status, decisions and next steps.`,
    },
  });
}

function main() {
  try {
    process.stdout.write(run(readInput()));
  } catch {
    // A failed warning must not disturb the session.
  }
}

module.exports = { main, run };

if (require.main === module) main();
