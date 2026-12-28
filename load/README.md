# Load test

k6 2.4 scripts that drive the API, and a Grafana dashboard that shows the client and server side of a run. Results go in [docs/load-test-report.md](../docs/load-test-report.md). Run the commands from the repository root.

## Quick start

```bash
task load:up
task load:smoke
task load:load
```

Each profile has a task, `task load:<profile>`. [docs/load/RUNBOOK.md](../docs/load/RUNBOOK.md) has the full procedure, with the screenshots to take.

Grafana is at <http://127.0.0.1:3000>. It needs no sign-in, and opens on the dashboard.

Against k3d, run the port forwards in two other terminals (`task k3d:prometheus` and `task k3d:grafana`), then:

```bash
task load:run PROFILE=smoke BASE_URL=http://127.0.0.1:9080 PROM_URL=http://127.0.0.1:19090
```

Grafana of k3d is at <http://127.0.0.1:13000>.

## Method

- **One flow**: every profile runs `lib/flow.js`. One iteration sends one API request, so the arrival rate is the request rate
- **Open model**: arrival-rate executors keep sending at the set rate when the server slows down. If k6 runs out of VUs, it counts `dropped_iterations`
- **Setup**: creates or reuses a pool of `load_user_N` accounts, one project each, with the next user as collaborator. Then it signs in once for every VU, which takes about 10 minutes for 200 VUs
- **Mix**: about 65% reads and 35% writes

| Request | Share |
|---|---|
| List todos | 25% |
| Get a todo | 14% |
| List and get projects | 14% |
| List subtasks | 6% |
| Profile (`/auth/me`), members and activity feed (or invitations, if there is no feed) | 6% |
| Create, patch, move and delete todos | 29% |
| Create and toggle subtasks | 5% |
| Delete a subtask | 1% |

A VU that doesn't know a todo yet lists or creates one instead, so the real shares differ slightly at the start.

### Rate limits

- **Per user** (20 requests per second): the pool is big enough to stay under it at the peak rate
- **429 responses**: they aren't counted as failures. The `rate_limited` rate counts them, with its own threshold
- **Register, login and refresh** (per IP address, and k6 has one): 10, 20 and 60 a minute. Setup waits for `Retry-After`. The first run of a profile also registers its users
- **No overrides**: load tests run with the default `RL_*` limits of the services

### Tokens

Access tokens last 15 minutes. Each VU has its own session from setup, and refreshes it after 50% to 75% of that time, also when it starts late. The VUs of a run are spread over time, about 20 refreshes a minute for 200 VUs, under the limit of 60. A VU that is refused keeps its token and tries again, or waits if the token has expired. A VU signs in again only if its refresh token no longer works, and on 401 it renews and retries once, after a pause. Setup refreshes its own tokens, so it can take longer than 15 minutes.

The summary and Prometheus count `auth_refreshes`, `auth_relogins` and `auth_unauthorized` (API requests that got 401).

### Conflicts

VUs share projects, so a patch can meet an old version (409) and a request can meet a deleted todo (404). Both are expected, and the `conflicts` rate counts them.

## Profiles

| Profile | Shape (defaults) | Users | Purpose |
|---|---|---|---|
| `smoke` | 10 rps for 1 min | 2 | The script and the stack work |
| `load` | Ramp 10 to 200 rps in 2 min, then 200 rps for 84 min | 40 | The run of the report: 200 × 5,040 s = 1,008,000 requests, plus the warm-up |
| `stress` | 200, 300, 400 and 600 rps, 3 min each | 80 | Behavior above the target |
| `spike` | 67 rps, a jump to 800 rps for 1 min, and back | 100 | A sudden burst and the recovery |
| `soak` | 100 rps for 30 min | 40 | Leaks and growth. Set `DURATION` for longer |
| `breakpoint` | Ramp 50 to 1,200 rps in 10 min, stops when a threshold fails | 120 | Where the system gives up |

`RATE` (the base rate, 200), `DURATION`, `WARMUP` and `USERS` change the defaults. Pass other k6 flags after `--`:

```bash
task load:run PROFILE=load -- -e RATE=50 -e DURATION=1m -e WARMUP=20s
```

Keep `USERS` at least at the peak rate divided by 15.

## Known limits

Measured on a laptop with Docker Desktop, before any tuning:

- **Writes are the limit**: reads take about 10 ms, but every write waits for the single SQLite writer. At 50 rps the p95 was 215 ms and the p99 1.2 s. At 150 rps and more, the p95 was seconds and writes got 503 after 10 s. The results varied a lot between runs. Lower `RATE` for a run that has to pass, and expect the default `load` run to fail until writes get faster
- **Zipkin keeps only the latest traces**: it holds up to 100,000 spans in memory and drops the oldest. `task load:up` samples 10% of the traces, plus those with errors. The metrics and the dashboard count every request

## Results

- **Thresholds**: p95 under 500 ms, p99 under 1 s, under 1% failed requests and under 1% rate limited. `breakpoint` stops at p95 1 s or 5%
- **Summary**: each run writes `load/results/<profile>-<time>.json`, which Git ignores
- **Exit code**: not 0 if a threshold failed

## Reading the dashboard

Set the time range to the run. `Service` filters the HTTP and runtime panels.

| Row | What to look for |
|---|---|
| HTTP | Which route gets slow or fails first. p99 far above p95 points to waiting, such as for the single SQLite writer |
| Protection | 429s mean that the pool is too small for the rate. Fail-opens and revocation 503s mean that Valkey didn't answer |
| Events | Growing outbox lag or unsent events mean that the relay can't keep up. Any dead-letter depth needs a look |
| Go runtime | Goroutines or heap that only grow point to a leak |
| k6 | Latency as the client sees it. Dropped iterations mean that the target rate wasn't reached |

The k6 panels count the API requests of the flow only. Failed is the share of requests with an unexpected status, rate limited the share with 429, and conflicts the share with 404 or 409. The p95 panel needs native histograms, which `task load:run` turns on.
