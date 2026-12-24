// Package httptransport serves the todo REST API of api/openapi/todo.yaml and
// its Swagger UI.
package httptransport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	kitendpoint "github.com/go-kit/kit/endpoint"
	kittransport "github.com/go-kit/kit/transport"
	kithttp "github.com/go-kit/kit/transport/http"

	"github.com/Ganesh-Chavhan96/todo-golang/api/openapi"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/swaggerui"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
)

// Options configures NewHandler.
type Options struct {
	Verifier    *authn.Verifier
	Revocations authn.Revocations
	APILimiter  ratelimit.Allower // of the per-user API limit
	RPS         int               // requests per second per user
	Burst       int               // burst per user
	Logger      *slog.Logger      // nil means slog.Default()
}

// NewHandler returns the handler of the projects, members and invitations of the
// todo REST API and of Swagger UI at /docs/todo/. It has no health or metrics
// endpoints and no httpx.Chain, which the caller adds.
func NewHandler(eps endpoint.ProjectEndpoints, opts Options) (http.Handler, error) {
	switch {
	case opts.Verifier == nil:
		return nil, errors.New("new todo handler: no verifier")
	case opts.Revocations == nil:
		return nil, errors.New("new todo handler: no revocations")
	case opts.APILimiter == nil:
		return nil, errors.New("new todo handler: no API limiter")
	case opts.RPS <= 0 || opts.Burst <= 0:
		return nil, fmt.Errorf("new todo handler: RPS %d and burst %d must be positive", opts.RPS, opts.Burst)
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}

	serverOptions := []kithttp.ServerOption{
		kithttp.ServerErrorEncoder(encodeError),
		// The error encoder logs every 5xx, so this is only for debugging.
		kithttp.ServerErrorHandler(kittransport.ErrorHandlerFunc(func(ctx context.Context, err error) {
			log.FromContext(ctx, opts.Logger).Debug("todo request error", "error", err.Error())
		})),
	}
	serve := func(e kitendpoint.Endpoint, dec kithttp.DecodeRequestFunc, enc kithttp.EncodeResponseFunc) http.Handler {
		return withExchange(kithttp.NewServer(e, dec, enc, serverOptions...))
	}

	authenticate := authn.Middleware(opts.Verifier, opts.Revocations, httpx.WriteError)
	limit := ratelimit.PerUser(opts.APILimiter, opts.RPS, opts.Burst, httpx.WriteError)
	protect := func(h http.Handler) http.Handler { return authenticate(limit(h)) }

	// Every operation of the API needs a signed-in user.
	mux := http.NewServeMux()
	handle := func(pattern string, e kitendpoint.Endpoint, dec kithttp.DecodeRequestFunc, enc kithttp.EncodeResponseFunc) {
		mux.Handle(pattern, protect(serve(e, dec, enc)))
	}
	handle("GET /api/v1/projects", eps.ListProjects, decodeListProjects, encodeProjectPage)
	handle("POST /api/v1/projects", eps.CreateProject, decodeCreateProject, encodeProject(http.StatusCreated))
	handle("GET /api/v1/projects/{id}", eps.GetProject, decodeGetProject, encodeProject(http.StatusOK))
	handle("PATCH /api/v1/projects/{id}", eps.UpdateProject, decodeUpdateProject, encodeProject(http.StatusOK))
	handle("DELETE /api/v1/projects/{id}", eps.DeleteProject, decodeDeleteProject, encodeNoContent)
	handle("GET /api/v1/projects/{id}/members", eps.ListMembers, decodeListMembers, encodeMemberPage)
	handle("DELETE /api/v1/projects/{id}/members/{uid}", eps.RemoveMember, decodeRemoveMember, encodeNoContent)
	handle("POST /api/v1/projects/{id}/leave", eps.LeaveProject, decodeLeaveProject, encodeNoContent)
	handle("GET /api/v1/projects/{id}/invitations",
		eps.ListProjectInvitations, decodeListProjectInvitations, encodeInvitationPage)
	handle("POST /api/v1/projects/{id}/invitations",
		eps.CreateInvitation, decodeCreateInvitation, encodeInvitation(http.StatusCreated))
	handle("DELETE /api/v1/projects/{id}/invitations/{iid}",
		eps.CancelInvitation, decodeCancelInvitation, encodeNoContent)
	handle("GET /api/v1/invitations", eps.ListMyInvitations, decodeListMyInvitations, encodeInvitationPage)
	handle("POST /api/v1/invitations/{iid}/accept",
		eps.AcceptInvitation, decodeAcceptInvitation, encodeInvitation(http.StatusOK))
	handle("POST /api/v1/invitations/{iid}/decline",
		eps.DeclineInvitation, decodeDeclineInvitation, encodeInvitation(http.StatusOK))

	docs := swaggerui.Handler("/docs/todo/", openapi.TodoYAML, "todo.yaml")
	mux.Handle("GET /docs/todo/", docs)
	// Without this, mux redirects with an absolute path, which loses a path
	// prefix that a proxy removed.
	mux.Handle("GET /docs/todo", docs)

	return httpx.JSONErrors(mux), nil
}

// exchange is what the go-kit decoders and error encoder need and their
// signatures don't have.
type exchange struct {
	w http.ResponseWriter
	r *http.Request
}

type exchangeKey struct{}

func withExchange(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), exchangeKey{}, exchange{w: w, r: r})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func exchangeFrom(ctx context.Context) exchange {
	// withExchange wraps every go-kit server.
	x, _ := ctx.Value(exchangeKey{}).(exchange)
	return x
}

func encodeError(ctx context.Context, err error, w http.ResponseWriter) {
	httpx.WriteError(w, exchangeFrom(ctx).r, err)
}
