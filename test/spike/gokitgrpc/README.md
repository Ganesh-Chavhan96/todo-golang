# go-kit over gRPC spike

Spike for work item S2-5 ([#85](https://github.com/Ganesh-Chavhan96/todo-golang/issues/85)). It asks whether go-kit's gRPC transport still works with a current grpc-go, and settles the pattern that S3 follows. The tests run with the unit tests, so a dependency upgrade that breaks the stack fails CI.

```sh
go test -count=1 ./test/spike/...
```

## Result

It works. No workaround or fork is needed.

| Module | Version |
|---|---|
| `github.com/go-kit/kit` | v0.13.0 |
| `google.golang.org/grpc` | v1.86.0 |
| `google.golang.org/protobuf` and `protoc-gen-go` | v1.36.12 |
| `protoc-gen-go-grpc` | v1.6.2 |
| `go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc` | v0.73.0 |

## What was proven

Over `bufconn`, with the generated `auth.v1` code:

- `GetUser` and `LookupUser`, including both members of the `oneof`
- Errors map to statuses and back, and the cause of an error never goes on the wire
- The service token check of [grpc-auth.md](../../../docs/design/grpc-auth.md): current and previous token, and `UNAUTHENTICATED` for anything else
- The client's 2 s deadline reaches the server, and a call that misses it ends with `DEADLINE_EXCEEDED`
- The server span is a child of the client span, carried by the W3C `traceparent` metadata
- No goroutine is left behind (`goleak`)

## Gotchas

| Gotcha | What to do |
|---|---|
| go-kit's gRPC client takes the reply type as a value of type `any` and accepts a struct or a pointer. Its documentation suggests a struct, but copying a generated message fails `go vet` (`copylocks`) | Pass a pointer: `&authv1.GetUserResponse{}` |
| `grpc.NewClient` doesn't connect. A wrong address or a server that is down shows up as `UNAVAILABLE` on the first call, not at startup | Don't treat a successful `NewClient` as a health check |
| `grpc.NewClient` resolves the target with DNS by default, unlike the deprecated `grpc.Dial` | Use `passthrough:///` for a custom dialer such as `bufconn` |
| go-kit's gRPC client sets no deadline | Add one in an endpoint middleware |
| go-kit's client replaces the outgoing metadata of the context | Set metadata in `ClientBefore` |
| A go-kit `ServerBefore` can't reject a call | Check the token in a gRPC interceptor |
| go-kit's server drops errors unless it has a `ServerErrorHandler` | Set one that logs |
| A server span can end after the client has its response | In tests, use `grpc.WaitForHandlers(true)` and stop the server before reading spans |

## Accepted risk

go-kit is dormant. v0.13.0, from May 2023, is the latest release. The risk is accepted because the part used here is small: `endpoint.Endpoint` and the two adapters in `transport/grpc`, which call only long-standing grpc-go APIs. If a later grpc-go breaks them, these tests fail, and the adapters can be replaced by hand-written handlers without touching the service layer.

## Pattern for S3

| Layer | Content | Here |
|---|---|---|
| Service | A Go interface with domain types that returns `*apperr.Error` | `service.go` |
| Endpoint | One `endpoint.Endpoint` for each method | `service.go` |
| Server transport | One `kitgrpc.NewServer` for each method, behind a type that embeds `UnimplementedUserServiceServer`. One function maps errors to statuses | `server.go` |
| Interceptors and tracing | Token check as an interceptor, `otelgrpc` as a stats handler | `auth.go`, `server.go` |
| Client transport | Implements the same service interface, with the deadline and the error mapping as endpoint middleware | `client.go` |

The client returns `not_found` (404) and `validation_failed` (400) as they are, and `unavailable` (503) for everything else, including a rejected token. The gRPC status stays in `Error.Err` for logs.

In a service, call `otel.Setup` from `internal/platform/otel` first and pass no tracing options: `otelgrpc` then uses the global tracer provider and propagator.

## Not covered

S3 still has to add:

- `BatchGetUsers`
- Field validation from `auth.proto`, such as the UUIDv7 format and the username pattern
- Server reflection when `ENV=dev`, which needs a stream interceptor with the same token check
- An exemption for `grpc.health.v1.Health`, if it's served
- Logging of internal errors, and of a rejected token on the client
- Graceful shutdown with `GracefulStop`
