# Docker Compose

Local infrastructure for development and integration tests. Run the commands from the repository root.

| Command | What it does |
|---|---|
| `task secrets` | Creates `deploy/compose/.env` and the JWT keys in `deploy/compose/secrets/` |
| `task up` | Starts the stack and waits until every service is healthy |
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

The OTel Collector accepts OTLP on `otel-collector:4317` (gRPC) and `:4318` (HTTP) inside the Compose network.

## App services

`auth`, `todo` and the frontend (`web`) aren't in the stack yet. Until they join it, Traefik answers their routes with an error, and Prometheus shows the `auth` and `todo` targets as down. The names and ports that Traefik and Prometheus expect are `auth:8081`, `todo:8082` and `web:5173`.
