// The six profiles. RATE (requests per second), DURATION, WARMUP and USERS
// override the defaults.
export const profileName = __ENV.PROFILE || 'smoke';

const num = (name, fallback) => Number(__ENV[name] || fallback);
const RATE = num('RATE', 200);
const WARMUP = __ENV.WARMUP || '2m';
const DURATION = __ENV.DURATION;

// At most 200 VUs: each signs in again about every 10 minutes, and login is
// limited to 20 a minute per IP address.
const vus = { preAllocatedVUs: 100, maxVUs: 200 };

const constant = (rate, duration, more) => ({
  executor: 'constant-arrival-rate', rate, timeUnit: '1s', duration, ...vus, ...more,
});
const ramping = (startRate, stages) => ({
  executor: 'ramping-arrival-rate', startRate, timeUnit: '1s', stages, ...vus,
});
const to = (target, duration) => ({ target: Math.round(target), duration });

const thresholds = {
  'http_req_duration{kind:api}': ['p(95)<500', 'p(99)<1000'],
  'http_req_failed{kind:api}': ['rate<0.01'],
  rate_limited: ['rate<0.01'],
  checks: ['rate>0.99'],
};

// Users are chosen so that the peak rate stays well under 20 requests per second
// per user.
const profiles = {
  smoke: () => ({
    users: 2,
    scenarios: { smoke: constant(10, DURATION || '1m', { preAllocatedVUs: 2, maxVUs: 10 }) },
  }),
  // With the defaults: 200 requests per second for 84 minutes is 1,008,000
  // requests, after the warm-up.
  load: () => ({
    users: 40,
    scenarios: {
      warmup: ramping(10, [to(RATE, WARMUP)]),
      load: constant(RATE, DURATION || '84m', { startTime: WARMUP }),
    },
  }),
  stress: () => ({
    users: 80,
    scenarios: {
      stress: ramping(10, [
        to(RATE, WARMUP), to(RATE, '3m'), to(RATE * 1.5, '1m'), to(RATE * 1.5, '3m'),
        to(RATE * 2, '1m'), to(RATE * 2, '3m'), to(RATE * 3, '1m'), to(RATE * 3, '3m'), to(0, '1m'),
      ]),
    },
  }),
  spike: () => ({
    users: 100,
    scenarios: {
      spike: ramping(10, [
        to(RATE / 3, WARMUP), to(RATE / 3, '2m'), to(RATE * 4, '10s'), to(RATE * 4, '1m'),
        to(RATE / 3, '10s'), to(RATE / 3, '3m'),
      ]),
    },
  }),
  soak: () => ({
    users: 40,
    scenarios: {
      warmup: ramping(10, [to(RATE / 2, WARMUP)]),
      soak: constant(Math.round(RATE / 2), DURATION || '30m', { startTime: WARMUP }),
    },
  }),
  // Ramps until a threshold fails, which stops the run.
  breakpoint: () => ({
    users: 120,
    scenarios: { breakpoint: ramping(50, [to(RATE * 6, DURATION || '10m')]) },
    thresholds: {
      'http_req_duration{kind:api}': [{ threshold: 'p(95)<1000', abortOnFail: true, delayAbortEval: '1m' }],
      'http_req_failed{kind:api}': [{ threshold: 'rate<0.05', abortOnFail: true, delayAbortEval: '1m' }],
      rate_limited: [{ threshold: 'rate<0.05', abortOnFail: true, delayAbortEval: '1m' }],
    },
  }),
};

if (!profiles[profileName]) {
  throw new Error(`unknown PROFILE "${profileName}": use ${Object.keys(profiles).join(', ')}`);
}

const chosen = profiles[profileName]();

export const profile = {
  scenarios: chosen.scenarios,
  thresholds: chosen.thresholds || thresholds,
  users: num('USERS', chosen.users),
};
