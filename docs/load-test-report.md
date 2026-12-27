# Load test report

The method and the profiles are in [load/README.md](../load/README.md). Everything marked _TBD_ is filled in by S10-B.

## Setup

| Item | Value |
|---|---|
| Date and commit | _TBD_ |
| Target (Compose or k3d) | _TBD_ |
| Host CPU, memory and OS | _TBD_ |
| Docker CPU and memory limits | _TBD_ |
| k6 version and where it ran | _TBD_ |

k6 runs on the same machine as the system under test, so they share CPU. Read the numbers with that in mind.

## Method

- One request per iteration, about 65% reads and 35% writes
- Warm-up with `ramping-arrival-rate`, then sustained `constant-arrival-rate`
- Target: at least 1,000,000 requests (`load`: 200 rps for 84 min)
- Client metrics from k6 by remote write, server metrics scraped by Prometheus every 15 s
- Changes to the defaults: _TBD_

## Results

| Profile | Requests | Average rps | p50 | p95 | p99 | Failed | 429 | Dropped iterations | Passed |
|---|---|---|---|---|---|---|---|---|---|
| smoke | _TBD_ | | | | | | | | |
| load | _TBD_ | | | | | | | | |
| stress | _TBD_ | | | | | | | | |
| spike | _TBD_ | | | | | | | | |
| soak | _TBD_ | | | | | | | | |
| breakpoint | _TBD_ | | | | | | | | |

### Smoke

_TBD_

### Load

_TBD_

### Stress

_TBD_

### Spike

_TBD_

### Soak

_TBD_

### Breakpoint

_TBD_

## Grafana screenshots

_TBD: HTTP, events, Go runtime and k6 rows of the load run._

## Findings and mitigations

### Finding 1: _TBD_

- **Observed**:
- **Cause**:
- **Mitigation tried**:
- **Effect** (before and after):

### Finding 2: _TBD_

- **Observed**:
- **Cause**:
- **Mitigation tried**:
- **Effect** (before and after):

### Finding 3: _TBD_

- **Observed**:
- **Cause**:
- **Mitigation tried**:
- **Effect** (before and after):

## SQLite write path (S10-P)

Go benchmarks on a temporary database, not a k6 run: 64 writers (create, update and move, each with its outbox insert), 16 readers, and the relay and the activity projection on the same database. A write fails after 5 s. Host: Windows 11, 14 logical CPUs, shared with other work, so single runs vary a lot.

```
go test -run '^$' -bench ConcurrentWrites -benchtime 2000x ./internal/todo/store/storebench/
```

Median of 3 runs. "Before" is `main` at 27e1f43. "After" is `synchronous=NORMAL`, a read pool of one connection per CPU (at least 4) and the write queue.

| Build | Writes/s | p50 (ms) | p95 (ms) | p99 (ms) | Delivered/s | Events unsent when the writes ended | Failed writes |
|---|---|---|---|---|---|---|---|
| Before | 110 | 394 | 1,698 | 2,593 | 56 | 2,030 | 0 |
| After | 82 | 588 | 1,486 | 1,775 | 81 | 18 | 0 |

Run 1 of "Before" timed out while waiting for delivery to the activity feed.

- The trade-off: request writes per second are lower and p50 is higher. p95 and p99 are lower, and more events per second reach the activity feed.
- The write queue serves writes in arrival order, so the relay keeps up. That adds two commits for each write while requests run.
- The S10-B k6 run decides whether to keep the queue.
- A larger `cache_size`, `mmap_size` and `wal_autocheckpoint` made no clear difference and are not set.
- One login costs one argon2id verification: about 170 ms of CPU time and 64 MiB (`go test -run '^$' -bench Verify -benchmem ./internal/auth/password/`). The parameters are unchanged.

## Conclusions

_TBD_
