# todo-golang

A multi-user, project-based todo app. Users create projects, invite collaborators, move todos on a Kanban board and follow an activity feed. It is built as two Go services (`auth` and `todo`) with [go-kit](https://github.com/go-kit/kit) layers, a React frontend, SQLite, Valkey and ElasticMQ (SQS), and it runs in Docker Compose or k3d.

Documents: [requirements](docs/requirements/requirements-v1.md), [design](docs/design/phase2-design.md), [events](docs/design/events.md), [gRPC auth](docs/design/grpc-auth.md), [rate limits](docs/design/rate-limit.md), [user stories](docs/stories/README.md) and a [10-minute demo](docs/demo.md).

## Architecture

```mermaid
flowchart LR
  browser[Browser] --> traefik[Traefik]
  traefik --> web[web: nginx and React]
  traefik -- REST --> auth[auth]
  traefik -- REST --> todo[todo]
  todo -- gRPC --> auth
  auth --> authdb[(auth.db)]
  todo --> tododb[(todo.db)]
  auth --> valkey[(Valkey)]
  todo --> valkey
  todo -- outbox relay --> sqs[[ElasticMQ FIFO and DLQ]]
  sqs -- activity consumer --> todo
  auth -- OTLP --> collector[OTel Collector]
  todo -- OTLP --> collector
  collector --> zipkin[Zipkin]
  prometheus[Prometheus] --> auth
  prometheus --> todo
  grafana[Grafana] --> prometheus
  grafana --> zipkin
```

- **Layers**: transport → endpoint → service → store. `cmd/` only wires them together
- **Storage**: each service owns a SQLite database (WAL, `synchronous=NORMAL`, one writer with a FIFO queue)
- **Auth**: Ed25519 JWT access tokens (15 minutes), rotating refresh tokens and a revocation list in Valkey. Internal gRPC calls need a service token
- **Events**: each change writes an outbox row in the same transaction. A relay publishes it to an SQS FIFO queue, and a consumer builds the activity feed

## Services and ports

Compose publishes these ports on `127.0.0.1` only:

| Port | Service | Use |
|---|---|---|
| 8080 | Traefik | Web app at `/`, REST API at `/api/v1`, Swagger UI at `/docs` (todo) and `/docs/auth/` |
| 3000 | Grafana | Dashboard |
| 9090 | Prometheus | Metrics |
| 9411 | Zipkin | Traces |
| 6379 | Valkey | Revocation list and rate limits |
| 9324 | ElasticMQ | SQS-compatible queue |

Inside the Compose network, `auth` serves REST on 8081 and gRPC on 9091, `todo` serves REST on 8082 and `web` serves on 5173. `/healthz`, `/readyz` and `/metrics` aren't routed through Traefik. See the [Compose README](deploy/compose/README.md).

## Quick start

You need Docker 28 or later, [go-task](https://taskfile.dev) 3 and Go (see `go.mod` for the version).

```sh
task secrets   # once: creates deploy/compose/.env and the JWT keys
task up        # builds the images, starts the stack and waits until it's healthy
```

Open the web app at <http://127.0.0.1:8080/>. `task down` stops the stack and keeps the data. To work on the frontend, see [web/README.md](web/README.md).

## Tests

| Kind | Command | Needs |
|---|---|---|
| Unit | `task test` | Go |
| Unit and integration | `task test:integration` | `task up` |
| Race detector | `task test:race` | Docker (runs in a Linux container) |
| End-to-end (godog) | `task test:e2e` | `task secrets` and `task up`. See [test/e2e](test/e2e/README.md) |
| Frontend | `npm test -- --run` in `web` | `npm ci` |

## Load testing

The k6 profiles are in [load/](load/README.md). Start the stack with `task load:up`, then run `task load:<profile>` (`smoke`, `load`, `stress`, `spike`, `soak` or `breakpoint`). The [runbook](docs/load/RUNBOOK.md) has the procedure.

Results: see [docs/load-test-report.md](docs/load-test-report.md) (not filled in yet).

## Deployment (k3d)

`task k3d:up` deploys the whole app to a local k3d cluster at <http://127.0.0.1:9080/>. `task k3d:smoke` checks it and `task k3d:down` deletes it. See [deploy/k8s](deploy/k8s/README.md) for the prerequisites and details.

## Observability

| Tool | Compose | k3d |
|---|---|---|
| Grafana (no sign-in; opens on the dashboard) | <http://127.0.0.1:3000> | `task k3d:grafana`, then <http://127.0.0.1:13000> |
| Zipkin | <http://127.0.0.1:9411> | `task k3d:zipkin`, then <http://127.0.0.1:19411> |
| Prometheus | <http://127.0.0.1:9090> | `task k3d:prometheus`, then <http://127.0.0.1:19090> |

Grafana's data sources (Prometheus and Zipkin) and dashboard are provisioned from `deploy/compose/grafana`. Traces go through the OTel Collector, which keeps all of them by default and 10% in load mode (traces with errors are always kept). Metrics aren't sampled.

## CI

CI runs on pull requests and on pushes to `main` (`.github/workflows/ci.yml`). Jobs are skipped when their inputs don't exist. Run the local commands from the repository root. `task` targets are in `Taskfile.yml`.

| Job | What it checks | Run it locally |
| --- | --- | --- |
| `pr-title` | The PR title is a conventional commit (pull requests only) | None |
| `go` | Vet, lint, unit and integration tests with the race detector, coverage summary | `task lint`, `task up`, `task test:integration`, `task test:race` |
| `govulncheck` | Known Go vulnerabilities that the code calls | `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 -tags integration,e2e ./...` |
| `proto` | `buf lint`, breaking changes against the base branch (pull requests only), generated code | `task proto`, `buf breaking --against ".git#branch=main"` |
| `openapi` | OpenAPI lint, generated models | `task openapi:lint`, `task gen:openapi` |
| `web` | Lint, tests, build, generated API types | In `web`: `npm ci`, `npm run lint`, `npm test -- --run`, `npm run build`, `npm run gen:api` |
| `web-audit` | npm packages with HIGH or CRITICAL advisories | In `web`: `npm audit --audit-level=high` |
| `gitleaks` | Secrets in the history, with `.gitleaks.toml` | `docker run --rm -v "${PWD}:/repo:ro" ghcr.io/gitleaks/gitleaks:v8.30.1 git --redact --log-opts=HEAD /repo` |
| `schema` | Migrations, query plans and DBML parity (on `main`, and pull requests that change specs, DBML, migrations or workflows) | `python specs/004-schema/validate.py` |
| `docker` | Images build and have no fixable HIGH or CRITICAL vulnerabilities (Trivy) | `docker build -t scan -f deploy/auth.Dockerfile .`, then `docker run --rm -v /var/run/docker.sock:/var/run/docker.sock aquasec/trivy:0.77.0 image --severity HIGH,CRITICAL --ignore-unfixed --scanners vuln --exit-code 1 scan` |
| `e2e` | godog end-to-end tests against the Compose stack. On failure, the logs are in the `e2e-logs` artifact | `task secrets`, `task up`, `task test:e2e` |
| `k8s` | Compose and Kubernetes configuration copies match, manifests pass kubeconform | `kubectl kustomize deploy/k8s/overlays/k3d`, piped to `kubeconform -strict -kubernetes-version 1.35.5 -skip IngressRoute,Middleware` |

`main` is protected: changes need a pull request, the checks must pass and merges are squash only. The required checks include the names of the `docker` matrix jobs, one per Dockerfile, such as `docker (deploy/auth.Dockerfile, .)`. If you add, rename or remove a Dockerfile, update the list in the branch protection settings too. Otherwise pull requests wait for a check that never runs, or a new image isn't required.

## Repository layout

| Path | Content |
|---|---|
| `cmd/auth`, `cmd/todo` | Service entry points (wiring only) |
| `cmd/devsecrets` | The tool behind `task secrets` |
| `internal/auth`, `internal/todo` | The services, in go-kit layers |
| `internal/platform` | Shared packages |
| `internal/gen` | Generated code |
| `api/` | OpenAPI and proto contracts |
| `web/` | React frontend |
| `load/` | k6 scripts |
| `test/e2e`, `test/spike` | End-to-end tests and spikes |
| `deploy/` | Dockerfiles, Compose and Kubernetes |
| `docs/` | Requirements, design, stories, demo and load testing |
| `specs/`, `.specify/` | Spec Kit work items and configuration |
| `Taskfile.yml` | Task targets |
