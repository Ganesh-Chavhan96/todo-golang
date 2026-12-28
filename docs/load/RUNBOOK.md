# Load test runbook

How to run the six k6 profiles against Docker Compose and collect the results for [the report](../load-test-report.md). The profiles and the method are in [load/README.md](../../load/README.md). Run the commands from the repository root.

## Prerequisites

- Docker 28 or later, [go-task](https://taskfile.dev) 3, Go and [k6](https://k6.io) 2.4
- Ports 8080, 3000, 9090, 9411, 6379 and 9324 free on `127.0.0.1`
- A machine that does nothing else during a run: k6 and the system under test share it
- If the k3d cluster is running, stop it to free CPU and memory: `k3d cluster stop todo-golang`

## Start in load mode

```bash
task secrets   # once per checkout
task load:up
```

`task load:up` starts the stack and keeps 10% of the traces, plus every trace with an error. The metrics, and so the dashboard, count every request. A value of `OTEL_TRACE_SAMPLE_PERCENT` in your shell replaces the 10. A later `task up` sets it back to 100.

For a clean baseline, without the data of earlier runs, remove the volumes first: `docker compose -f deploy/compose/compose.yaml down -v`. This deletes the databases and the metrics.

Grafana is at <http://127.0.0.1:3000>, Zipkin at <http://127.0.0.1:9411> and Prometheus at <http://127.0.0.1:9090>.

## Run the profiles

Run one at a time, in this order, with a pause of 2 minutes between runs so that the outbox drains and the graphs separate. The durations include setup, which signs in once for every VU, at 20 a minute. The first run of a profile also registers its new users, at 10 a minute, which can add up to 10 minutes.

| Profile | Command | Expected duration |
|---|---|---|
| Smoke | `task load:smoke` | 1 to 2 min |
| Load | `task load:load` | About 97 min (10 setup, 2 warm-up, 84 at 200 rps) |
| Stress | `task load:stress` | About 30 min |
| Spike | `task load:spike` | About 20 min |
| Soak | `task load:soak` | About 45 min |
| Breakpoint | `task load:breakpoint` | Up to 20 min. It stops when a threshold fails |

Each run prints a summary and writes `load/results/<profile>-<time>.json`, which Git ignores. Keep the printed summary for the report. An exit code that isn't 0 means that a threshold failed.

Pass other k6 flags after `--`, for example a short trial of the load profile: `task load:load -- -e DURATION=3m -e WARMUP=30s`.

## Screenshots

After each run, set the time range of the dashboard to the run, keep `Service` at `All`, and save each panel as `docs/load/screenshots/<profile>-<name>.png`, for example `load-latency-p95.png`. To see one panel full screen, hover over it and press `v`.

| Panel | Name | Smoke | Load | Stress | Spike | Soak | Breakpoint |
|---|---|---|---|---|---|---|---|
| Requests per second | `rps` | Yes | Yes | Yes | Yes | Yes | Yes |
| Error rate (4xx and 5xx) | `error-rate` | Yes | Yes | Yes | Yes | Yes | Yes |
| Latency p95 | `latency-p95` | Yes | Yes | Yes | Yes | Yes | Yes |
| Latency p99 | `latency-p99` | | Yes | Yes | Yes | Yes | Yes |
| k6 http_req_duration p95 | `k6-p95` | Yes | Yes | Yes | Yes | Yes | Yes |
| k6 failures and 429s | `k6-failures` | | Yes | Yes | Yes | Yes | Yes |
| k6 requests per second | `k6-rps` | | Yes | Yes | Yes | | Yes |
| Outbox lag | `outbox-lag` | | Yes | Yes | Yes | Yes | Yes |
| Outbox unsent | `outbox-unsent` | | Yes | Yes | Yes | Yes | Yes |
| Dead-letter queue depth | `dlq` | | Yes | Yes | | Yes | |
| Rate limit fail-opens | `fail-opens` | | Yes | Yes | Yes | | Yes |
| Revocation checks failed (503) | `revocation-503` | | Yes | Yes | Yes | | Yes |
| Goroutines | `goroutines` | | Yes | | | Yes | |
| Heap in use | `heap` | | Yes | | | Yes | |

For the load run, also take `load-latency-p50.png`, `load-events.png` (Events consumed and failed) and `load-rate-limited.png`, and one trace from Zipkin as `load-trace.png`.

## What to watch

| Signal | Where | Meaning |
|---|---|---|
| 503 responses | Error rate, and the `status="503"` series of k6 | A write waited too long for SQLite, or a revocation check failed. See the next query and the logs |
| Auth writes (register, login, refresh, logout) | Latency and 5xx of the `auth` routes | They write directly, not through the FIFO write queue of `todo`, so they can starve or time out first |
| Rate limit fail-opens | Panel | Valkey didn't answer, so requests passed without a limit |
| Outbox lag and unsent | Events row | The relay can't keep up. It should fall back to about 0 after the run |
| Dead-letter queue depth | Events row | Above 0 needs a look: `task logs -- todo` |
| Dropped iterations | k6 summary | The target rate wasn't reached |
| Zipkin memory | `docker stats` | Should level off under its 1 GB limit |

The count of 503 responses of a run, in Prometheus (set the range to the length of the run):

```
sum by (job, route) (increase(http_requests_total{code="503"}[100m]))
```

Watch the containers in another terminal with `docker stats`.

Zipkin holds the latest 100,000 spans, so at 200 rps it has only the last minutes of a run. Look at traces while the run is on, or right after it.

## Stop safely

1. To end a run early, press Ctrl+C once. k6 finishes the requests in flight and writes the summary. A second Ctrl+C kills it, and the summary is lost
2. Wait until Outbox unsent is back to 0
3. Take the screenshots
4. Run `task down`. It keeps the volumes, so the metrics are still there after the next `task load:up`

Don't add `-v` to `down` until you have all the screenshots.

## Troubleshooting

- A service stopped: `task ps`, then `task logs -- <service>`
- Zipkin restarted: the spans before the restart are lost. The metrics aren't affected
- Setup is slow or says it was rate limited: wait a minute and run it again
- Setup aborts with a 503 right after `task load:up`: run it again
