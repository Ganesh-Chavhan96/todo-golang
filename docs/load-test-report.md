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

Go benchmarks on a temporary database, not a k6 run: 64 writers (create, update and move, each with its outbox insert), 16 readers, and the relay and the activity projection on the same database. A write fails after 5 s. Host: Windows 11, 14 logical CPUs, shared with other work, so single runs vary a lot. The builds ran interleaved.

```
go test -run '^$' -bench ConcurrentWrites -benchtime 2000x ./internal/todo/store/storebench/
```

Median of the runs:

| Build | Runs | Writes/s | p50 (ms) | p95 (ms) | p99 (ms) | Failed writes per run | Events unsent when the writes ended |
|---|---|---|---|---|---|---|---|
| Before | 5 | 69 | 515 | 3,204 | 5,002 | 0–42 | About 2,000 |
| `synchronous=NORMAL`, read pool per CPU | 6 | 127 | 323 | 1,562 | 2,514 | 0–225 | About 2,000 |
| After: also the write queue | 6 | 94 | 612 | 1,287 | 1,864 | 0–90 | 6–144 |

Writes delivered to the activity feed per second, in the three rounds that measured it:

| Build | Round 1 | Round 2 | Round 3 (busy host) |
|---|---|---|---|
| Before | 43 | 61 | Not done in 60 s |
| `synchronous=NORMAL` | 114 | 131 | 20 |
| Also read pool per CPU | 121 | 83 | 33 |
| After: also the write queue | 126 | 30 | 66 |

- `synchronous=NORMAL` gives most of the gain. It removes the sync of every commit.
- A read pool sized to the CPUs, instead of 6 connections, made no difference that stands out from the noise.
- The write queue serves writes in arrival order. It lowers p95 and p99 and lets the relay keep up, which adds two commits for each write while requests run. The price is a higher p50 and fewer request writes per second.
- A larger `cache_size`, `mmap_size` and `wal_autocheckpoint` made no clear difference and are not set.
- One login costs one argon2id verification: about 170 ms of CPU time and 64 MiB (`go test -run '^$' -bench Verify -benchmem ./internal/auth/password/`). The parameters are unchanged.

## Conclusions

_TBD_
