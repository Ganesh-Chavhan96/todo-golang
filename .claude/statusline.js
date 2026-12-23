'use strict';
// Claude Code status line: context usage and active subagents. Node built-ins only.
const fs = require('fs');
const path = require('path');
const { THRESHOLD, stateDir, contextFile, readInput, safeId, listActive, agentLabel } = require('./hooks/lib.js');

const COLOR = { dim: 2, red: 31, green: 32, yellow: 33, magenta: 35, cyan: 36 };
const paint = (color, text) => `\x1b[${COLOR[color]}m${text}\x1b[0m`;
// Removes control characters so no input value can inject terminal escape sequences.
const clean = (v) => String(v).replace(/[\u0000-\u001f\u007f-\u009f]/g, '');
const isNum = (v) => typeof v === 'number' && Number.isFinite(v);
const kilo = (v) => {
  if (!isNum(v)) return '?';
  return v < 1000 ? String(v) : `${Number((v / 1000).toFixed(1))}k`;
};

// Reads .git/HEAD instead of spawning git, which alone takes over 200 ms on Windows machines
// with endpoint scanning. Not identical to `git rev-parse --abbrev-ref HEAD`: on a branch with no
// commits yet this shows the branch name where git fails, and GIT_DIR is ignored.
function branch(cwd) {
  for (let dir = path.resolve(cwd); ; dir = path.dirname(dir)) {
    try {
      let gitDir = path.join(dir, '.git');
      // In worktrees and submodules, .git is a file pointing at the real directory.
      if (fs.statSync(gitDir).isFile()) {
        gitDir = path.resolve(dir, fs.readFileSync(gitDir, 'utf8').replace(/^gitdir:/, '').trim());
      }
      const head = fs.readFileSync(path.join(gitDir, 'HEAD'), 'utf8').trim();
      return head.startsWith('ref: ') ? head.replace(/^ref: (refs\/heads\/)?/, '') : 'HEAD';
    } catch {
      if (path.dirname(dir) === dir) return 'no-git';
    }
  }
}

function saveContext(sessionId, used) {
  if (!safeId(sessionId)) return;
  try {
    fs.mkdirSync(stateDir(), { recursive: true });
    fs.writeFileSync(
      contextFile(sessionId),
      JSON.stringify({ used_percentage: used, updated_at: new Date().toISOString() }),
    );
  } catch {
    // The display still works without the state file.
  }
}

function contextSegment(used) {
  if (used === null) return paint('dim', 'ctx --%');
  const color = used >= THRESHOLD ? 'red' : used >= 50 ? 'yellow' : 'green';
  const warning = used >= THRESHOLD ? ' ⚠ handover' : '';
  return paint(color, `ctx ${Math.floor(used)}%${warning}`);
}

function agentsLine(sessionId) {
  let agents;
  try {
    agents = listActive(sessionId);
  } catch {
    return 'agents: ?';
  }
  if (!agents.length) return `agents: ${paint('dim', 'none')}`;
  return `agents: ${agents.map((a) => paint('magenta', agentLabel(a))).join(', ')}`;
}

function render(data) {
  const ctx = data.context_window || {};
  const used = isNum(ctx.used_percentage) ? ctx.used_percentage : null;
  const cost = data.cost?.total_cost_usd;
  const sessionId = typeof data.session_id === 'string' ? data.session_id : '';

  saveContext(sessionId, used);

  const line1 = [
    paint('cyan', clean(data.model?.display_name || 'Claude')),
    contextSegment(used),
    `${kilo(ctx.total_input_tokens)}/${kilo(ctx.context_window_size)}`,
    isNum(cost) ? `$${cost.toFixed(2)}` : '$?',
    clean(sessionId.slice(0, 8)) || 'no-session',
    clean(branch(data.workspace?.current_dir || process.cwd())),
  ].join(' | ');

  return `${line1}\n${agentsLine(sessionId)}\n`;
}

function main() {
  try {
    process.stdout.write(render(readInput()));
  } catch {
    process.stdout.write('Claude | status unavailable\n');
  }
}

module.exports = { main, render, contextSegment };

if (require.main === module) main();
