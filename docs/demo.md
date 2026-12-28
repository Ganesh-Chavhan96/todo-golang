# Demo (10 minutes)

A walkthrough of the app on Docker Compose. Commands are for a POSIX shell (Git Bash on Windows), from the repository root. Items marked **Say** are talking points.

## Before the demo

```sh
task secrets   # once per checkout
task up
```

The first `task up` builds images and can take several minutes, so run it early. Open two separate browser windows, one of them private, at <http://127.0.0.1:8080/>. Don't duplicate a tab: the copy shares its refresh token, and both get logged out.

For a clean start, delete the data first: `docker compose -f deploy/compose/compose.yaml down -v`.

## 1. Register and log in (1 min)

1. Window A: select **Register**. Email `asha@example.com`, username `asha`, password `demo-password-1`. Select **Register**
2. Window B: register `ben@example.com`, username `ben`, same password
3. Registering leads to the login page. Sign in in both windows with the email or username

**Say:** Access tokens are Ed25519 JWTs that last 15 minutes. Refresh tokens rotate on every use, and logout revokes them through Valkey. Passwords are hashed with argon2id.

## 2. Create a project and invite (2 min)

1. Window A: under **Your projects**, enter the name `Launch` and select **Create project**, then open it
2. Select **Members**, enter `ben` under **Email or username** and select **Send invitation**
3. Window B: select **Invitations** in the top bar, then **Accept**, then open `Launch`

**Say:** `todo` looks up Ben in `auth` over gRPC with a service token. A user who isn't a member gets 404, not 403, so projects aren't revealed.

## 3. Todos: move, filters and paging (2 min)

1. Window A, **Board**: in **New todo in Pending**, add `Write docs`, `Fix bug` and `Ship release`
2. Drag a card by its handle to **In progress**
3. Open `Write docs`, set **Priority** to **High** and **Assignee** to Ben, then **Save**. Add a subtask with **Add subtask**
4. Filters and paging are part of the API (the board has no filter controls). Copy the project ID from the address bar of the board and run:

```sh
TOKEN=$(curl -s http://127.0.0.1:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"identifier":"asha","password":"demo-password-1"}' | sed -n 's/.*"access_token":"\([^"]*\)".*/\1/p')
PROJECT=paste-the-project-id
curl -s "http://127.0.0.1:8080/api/v1/projects/$PROJECT/todos?priority=high" -H "Authorization: Bearer $TOKEN"
curl -s "http://127.0.0.1:8080/api/v1/projects/$PROJECT/todos?limit=2&sort=created_at" -H "Authorization: Bearer $TOKEN"
```

5. Take `next_cursor` from the last response and add `&cursor=<value>` to the same URL for the next page

**Say:** Other filters are `status`, `assignee`, `overdue` and `q`. Paging uses signed keyset cursors, never `OFFSET`, and a cursor is rejected if the filter or sort changes. Concurrent edits of one todo get 409.

## 4. Activity feed (1 min)

1. Select **Activity**, then **Refresh**

**Say:** Each change wrote an outbox row in the same transaction. A relay sent it to an SQS FIFO queue (ElasticMQ), grouped by project so the order holds, and a consumer built this feed. Failed messages go to a dead-letter queue.

## 5. Trash and restore (1 min)

1. Open `Fix bug` and select **Move to trash**
2. Select **Trash**, then **Restore** on `Fix bug`, and return to **Board**

**Say:** Only the owner can restore or delete permanently. The trash is purged after 30 days. A restored todo goes to the end of its column.

## 6. Rate limit: 429 (1 min)

```sh
for i in 1 2 3 4 5 6; do
  curl -s -o /dev/null -D - http://127.0.0.1:8080/api/v1/auth/login -H 'Content-Type: application/json' \
    -d '{"identifier":"nobody","password":"wrong-password"}' | grep -iE '^(HTTP|RateLimit|Retry-After)'
done
```

The first five get 401 and the sixth 429 with `Retry-After`. The identifier doesn't exist, so no demo account is locked.

**Say:** Token buckets in Valkey: 5 logins a minute per account and 20 per address. Rate limits fail open, while revocation checks fail closed.

## 7. Grafana and Zipkin (2 min)

1. Open <http://127.0.0.1:3000>. It opens on **Todo-Golang overview**. Show requests per second, latency, **Rate limited requests (429)** and the **Events** row
2. In window A, move a card, so that there is a fresh trace
3. Open <http://127.0.0.1:9411>, set `serviceName=todo` and select **Run query**. A trace shows up about 5 seconds after its first span. Open one of a move or an invitation

**Say:** One trace covers the request, the gRPC call to `auth` (for an invitation), the publish by the relay and the consumer. The public API starts a new trace and only links an incoming `traceparent`.

## 8. Kubernetes (optional, run it before the demo)

```sh
task k3d:up
task k3d:smoke
```

Open <http://127.0.0.1:9080/>. It can run next to Compose. `task k3d:down` deletes the cluster.

**Say:** The same images, with kustomize, NetworkPolicies, the `restricted` Pod Security Standard and Traefik ingress. CI also renders and validates the manifests.

## Wrap-up

**Say:** Unit, integration, race and godog end-to-end tests run in CI, with vulnerability, secret and image scans, and `main` takes only pull requests with green checks.
