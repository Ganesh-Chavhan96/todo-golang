# Docker Compose

Local infrastructure for development and integration tests, and the auth, todo and web services. Run the commands from the repository root. Run `task secrets` once before the first `task up`.

| Command | What it does |
|---|---|
| `task secrets` | Creates `deploy/compose/.env` and the JWT keys in `deploy/compose/secrets/` |
| `task up` | Builds the app images, starts the stack and waits until every service is healthy |
| `task down` | Stops the stack and keeps the volumes |
| `task logs` | Follows the logs |
| `task ps` | Lists the services |

To remove the volumes too, run `docker compose -f deploy/compose/compose.yaml down -v`.

Docker 28 or later is needed, because the collector health check mounts an image as a volume.

## Ports

All ports are published on `127.0.0.1` only. Port `9091` (gRPC) is never published.

| Port | Service |
|---|---|
| 8080 | Traefik |
| 6379 | Valkey |
| 9324 | ElasticMQ |
| 9411 | Zipkin |
| 9090 | Prometheus |
| 3000 | Grafana |

The OTel Collector accepts OTLP on `otel-collector:4317` (gRPC) and `:4318` (HTTP) inside the Compose network.

## Traces

The collector samples whole traces before it sends them to Zipkin. `OTEL_TRACE_SAMPLE_PERCENT` sets the share to keep, 100 by default, and traces with an error are always kept. A trace shows up about 5 seconds after its first span. Metrics aren't sampled.

Zipkin keeps up to 100,000 spans in memory and drops the oldest. It has a 512 MB heap and a 1 GB memory limit.

## App services

### Auth

`auth` is built from `deploy/auth.Dockerfile`, with the repository root as the build context. Traefik routes `/api/v1/auth` and the Swagger UI at `/docs/auth/` to it, for example <http://127.0.0.1:8080/docs/auth/>. Ports 8081 and 9091 aren't published, and Traefik doesn't route `/healthz`, `/readyz` or `/metrics`, so they are reachable only inside the Compose network.

- The database is in the `auth-data` volume
- `INTERNAL_GRPC_TOKEN` comes from `.env`, so every `docker compose` command needs that file
- `TRUSTED_PROXIES` is the fixed address of Traefik, `172.30.57.250/32`. If the subnet of the Compose network, `172.30.57.0/24`, clashes with a network on your host, change the subnet, the address of Traefik and `TRUSTED_PROXIES` in `compose.yaml`
- The health check runs `/auth healthcheck`, because the image has no shell

### Todo

`todo` serves the REST API for projects, members and invitations. It gets user details from `auth` over gRPC on `auth:9091`. It is built from `deploy/todo.Dockerfile`, with the repository root as the build context, and listens on port 8082.

Traefik routes these paths to it:

- `/api/v1` and every path under it, except `/api/v1/auth`, which goes to `auth`
- The Swagger UI at `/docs/todo/`, for example <http://127.0.0.1:8080/docs/todo/>. `/docs` redirects to it

Port 8082 isn't published, and Traefik doesn't route `/healthz`, `/readyz` or `/metrics`, so they are reachable only inside the Compose network. Prometheus scrapes `todo:8082` and shows the `todo` target as up.

- The database is in the `todo-data` volume
- `INTERNAL_GRPC_TOKEN` and `CURSOR_HMAC_KEYS` come from `.env`
- `TRUSTED_PROXIES` is the same as for `auth`
- The health check runs `/todo healthcheck`

### Key files

Mount the key files one by one. A mount of the whole `secrets` directory is unreadable to the app containers: they run as UID 65532, and the directory is 0700. `auth` mounts `jwt_private.pem` only, and `todo` mounts `jwt_public.pem` only.

The key files are 0644 so that the containers can read them. Keys that were created before that change stay 0600 until you run `task secrets -- -force`, which also replaces the values in `.env`.

### Web

`web` is the React app, built from `web/Dockerfile` with `web/` as the build context. nginx serves the built files on port 5173, which isn't published. Traefik sends every path that isn't an API or docs path to it, so the app is at <http://127.0.0.1:8080/>.

- The health check requests `/healthz` of nginx, which Traefik doesn't route there
- The configuration of nginx is `web/nginx.conf`. It sets the Content-Security-Policy and returns `index.html` for the routes of the app
- [web/README.md](../../web/README.md) describes development and testing
