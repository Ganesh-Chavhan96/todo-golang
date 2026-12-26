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

## Conclusions

_TBD_
