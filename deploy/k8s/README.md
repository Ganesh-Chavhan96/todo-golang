# k3d deployment

The whole app on a local Kubernetes cluster: the same services as [Docker Compose](../compose/README.md), behind the Traefik that ships with k3s. Run the commands from the repository root.

## Prerequisites

- Docker
- [k3d](https://k3d.io) 5.9, kubectl 1.31 or later and [go-task](https://taskfile.dev) 3
- Go, for the secrets and the smoke check
- Port `9080` free on `127.0.0.1`. Compose uses `8080`, so both can run at once

## Commands

| Command | What it does |
|---|---|
| `task k3d:up` | Creates the secrets and the cluster if they're missing, builds and imports the images, deploys and waits for every rollout. Run it again after a change |
| `task k3d:smoke` | Checks the running deployment |
| `task k3d:logs -- todo` | Follows the logs of a deployment (`auth` by default) |
| `task k3d:zipkin` | Forwards Zipkin to <http://127.0.0.1:19411> until Ctrl+C |
| `task k3d:prometheus` | Forwards Prometheus to <http://127.0.0.1:19090> until Ctrl+C |
| `task k3d:grafana` | Forwards Grafana to <http://127.0.0.1:13000> until Ctrl+C |
| `task k3d:down` | Deletes the cluster and all its data |

The cluster is added to your kubeconfig as `k3d-todo-golang`. Your current context doesn't change, so pass `--context k3d-todo-golang -n todo` to kubectl.

The smoke check registers a user, signs in, creates and lists a project, and creates and moves a todo, all through the ingress. It also checks the routes, that Zipkin has the trace of the move and that Prometheus scrapes `auth` and `todo`. Each run leaves its user and project behind.

## URLs

| URL | What |
|---|---|
| <http://127.0.0.1:9080/> | Web app |
| <http://127.0.0.1:9080/docs> | Swagger UI of todo (`/docs/auth/` for auth) |
| <http://127.0.0.1:9080/api/v1> | REST API |
| <http://127.0.0.1:19411> | Zipkin, with `task k3d:zipkin` |
| <http://127.0.0.1:19090> | Prometheus, with `task k3d:prometheus` |
| <http://127.0.0.1:13000> | Grafana, with `task k3d:grafana` |

## Architecture

```mermaid
flowchart LR
  host[127.0.0.1:9080] --> traefik[Traefik]
  traefik --> web
  traefik --> auth
  traefik --> todo
  todo -- gRPC --> auth
  todo --> elasticmq
  auth --> valkey
  todo --> valkey
  auth --> otel[otel-collector]
  todo --> otel
  otel --> zipkin
  prometheus --> auth
  prometheus --> todo
  grafana --> prometheus
  grafana --> zipkin
```

| Path | Content |
|---|---|
| `k3d.yaml` | The cluster: one node, a pinned k3s image and the port |
| `base/` | Deployments, services, volumes, configuration and NetworkPolicies |
| `overlays/k3d/` | Ingress routes, `TRUSTED_PROXIES` and the NetworkPolicy of the ingress |
| `components/grafana/` | Grafana and its NetworkPolicies. Its data sources and dashboard are in `deploy/compose/grafana`, which Compose uses too |
| `smoke/` | The smoke check |

## Decisions

### Ingress

The cluster uses the Traefik that ships with k3s, not a second one with the version of Compose. The pinned k3s image pins its version, and there is no extra controller to install or update. `overlays/k3d/ingress.yaml` has the rules and priorities of `deploy/compose/traefik/dynamic.yml`, so change both together.

### SQLite volumes

`auth` and `todo` are Deployments with one replica, the `Recreate` strategy and a volume each. SQLite has one writer, and `Recreate` stops the old pod before the new one starts. A StatefulSet would add stable pod names and a volume per replica, which a single replica doesn't use. The price is a short outage at each rollout.

Valkey also has a volume, as in Compose, so that revoked tokens stay revoked after a restart.

### Secrets

`task k3d:up` creates the Kubernetes Secrets from the files that `task secrets` writes: `deploy/compose/.env` and `deploy/compose/secrets/`. Compose and k3d therefore share them, and no value is in the repository or in the output of Kustomize. `auth` gets the private key only, `todo` gets the public key and the cursor keys, and both get the gRPC token.

After `task secrets -- -force`, run `task k3d:up` again. It restarts the app.

### Client IP and trusted proxies

Rate limits and the masked client IP in the logs depend on `X-Forwarded-For`, so the services believe it only from a trusted proxy:

- `TRUSTED_PROXIES` is the pod network, `10.42.0.0/16`. The address of the Traefik pod changes with each restart, so it can't be listed
- NetworkPolicies let only Traefik and Prometheus reach the REST ports, so no other pod can send a forged header
- Traefik replaces the `X-Forwarded-For` that a client sends

The load balancer of k3d doesn't keep the address of the client, so every request from the host looks like the same client, as with Compose. They share the login limit of 20 a minute per IP address.

### Hardening

- The namespace enforces the `restricted` Pod Security Standard: every pod runs as a numbered non-root user with no capabilities, no privilege escalation and the default seccomp profile
- Every root file system is read-only. What a program writes goes to a volume or an `emptyDir`
- No pod gets a service account token
- Every container has requests and limits
- NetworkPolicies deny incoming traffic except the connections in the diagram

Traffic inside the cluster is plaintext, as noted in [grpc-auth.md](../../docs/design/grpc-auth.md).

## Differences from Compose

| Topic | Compose | k3d |
|---|---|---|
| Address | `127.0.0.1:8080` | `127.0.0.1:9080` |
| Traefik | Pinned image, file provider | The one of k3s, `IngressRoute` resources |
| Published ports | Valkey, ElasticMQ, Zipkin, Prometheus and Grafana too | The ingress only. Zipkin, Prometheus and Grafana by port forward |
| Secrets | `.env` and mounted files | Kubernetes Secrets built from the same files |
| Health checks | `healthcheck` subcommand and tools in the images | Probes on `/healthz` and `/readyz`, or on the port |
| Start order | `depends_on` | None. A pod isn't ready until its checks pass |
| `down` | Keeps the volumes | Deletes the data with the cluster |

`base/config/` holds copies of `elasticmq.conf`, `otel-collector.yaml` and `prometheus.yml` from `deploy/compose`, because `kubectl apply -k` can't read files outside its directory. Edit the file in `deploy/compose` and copy it over. CI fails if they differ.

## Troubleshooting

- A pod doesn't start: `kubectl --context k3d-todo-golang -n todo describe pod <name>`
- After Docker restarts, `task k3d:up` starts the cluster again
- For a clean start, run `task k3d:down`, then `task k3d:up`
