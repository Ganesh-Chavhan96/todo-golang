# todo-golang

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
