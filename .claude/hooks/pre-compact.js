'use strict';
// PreCompact: log the compaction and tell the summariser what to keep.
const fs = require('fs');
const path = require('path');
const { execFileSync } = require('child_process');
const { rootPath, readInput, sanitize, listActive, agentLabel } = require('./lib.js');

function git(args) {
  return execFileSync('git', args, {
    cwd: rootPath(),
    encoding: 'utf8',
    timeout: 3000,
    stdio: ['ignore', 'pipe', 'ignore'],
    windowsHide: true,
  }).trim();
}

function gitSummary() {
  try {
    // First line is "## <branch>...", the rest are changed files.
    const [head, ...changes] = git(['--no-optional-locks', 'status', '--porcelain', '--branch']).split('\n');
    return `${head.replace(/^## /, '')}, ${changes.length} changed file(s)`;
  } catch {
    return 'no-git';
  }
}

function main() {
  const input = readInput();
  try {
    const log = rootPath('.claude', 'handover', 'compaction-log.md');
    const agents = listActive(input.session_id).map(agentLabel);
    const block = [
      `## ${new Date().toISOString()}`,
      '',
      `- Trigger: ${sanitize(input.trigger || 'unknown')}`,
      `- Git: ${gitSummary()}`,
      `- Active agents: ${agents.join(', ') || 'none'}`,
      '',
      '',
    ].join('\n');
    fs.mkdirSync(path.dirname(log), { recursive: true });
    fs.appendFileSync(log, block);
  } catch {
    // Logging is best effort.
  }

  process.stdout.write(
    'Preserve: current phase/stage, decisions made, pending user decisions, active work items and owners, next steps. See .claude/handover/CURRENT.md.\n',
  );
}

module.exports = { main };

if (require.main === module) main();
