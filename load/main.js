// k6 entry point: k6 run -e PROFILE=smoke main.js. See README.md.
import { iteration, prepare } from './lib/flow.js';
import { profile, profileName } from './lib/profiles.js';

export const options = {
  scenarios: profile.scenarios,
  thresholds: profile.thresholds,
  // Registration is limited per IP address, so a new pool takes minutes.
  setupTimeout: '30m',
  summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(95)', 'p(99)'],
  // Without "url": every ID would be its own time series.
  systemTags: ['method', 'name', 'status', 'scenario', 'expected_response', 'check', 'error_code'],
  tags: { profile: profileName },
};

export function setup() {
  return prepare(profile.users, profile.vus);
}

export default function (data) {
  iteration(data);
}

export function handleSummary(data) {
  // It holds the access tokens of the users.
  delete data.setup_data;
  const stamp = new Date().toISOString().replace(/[:.]/g, '-');
  const value = (metric, stat) => {
    const v = data.metrics[metric] && data.metrics[metric].values[stat];
    return v === undefined ? 'n/a' : Math.round(v * 10000) / 10000;
  };
  // A counter that was never added to isn't in the data.
  const count = (metric) => (data.metrics[metric] ? data.metrics[metric].values.count : 0);
  const failed = Object.entries(data.metrics)
    .flatMap(([name, m]) => Object.entries(m.thresholds || {}).filter(([, t]) => !t.ok).map(([expr]) => `${name}: ${expr}`));
  const lines = [
    `profile=${profileName}`,
    `requests=${value('http_reqs', 'count')} rps=${value('http_reqs', 'rate')} dropped_iterations=${value('dropped_iterations', 'count')}`,
    `api p95=${value('http_req_duration{kind:api}', 'p(95)')}ms p99=${value('http_req_duration{kind:api}', 'p(99)')}ms`,
    `api failed=${value('http_req_failed{kind:api}', 'rate')} rate_limited=${value('rate_limited', 'rate')} conflicts=${value('conflicts', 'rate')}`,
    `auth refreshes=${count('auth_refreshes')} relogins=${count('auth_relogins')} unauthorized=${count('auth_unauthorized')}`,
    `failed thresholds: ${failed.join('; ') || 'none'}`,
  ];
  return {
    stdout: `\n${lines.join('\n')}\n`,
    [`results/${profileName}-${stamp}.json`]: JSON.stringify(data, null, 2),
  };
}
