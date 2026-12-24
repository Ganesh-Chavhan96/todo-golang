// Package endpoint holds the go-kit endpoints of the auth service, which the
// transports call. The transports validate the requests.
package endpoint

import (
	"context"
	"fmt"
	"log/slog"

	kitendpoint "github.com/go-kit/kit/endpoint"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

// AuthEndpoints are the endpoints of the auth REST API. Each takes the Auth*
// request of its name and returns the matching response.
type AuthEndpoints struct {
	Register       kitendpoint.Endpoint
	Login          kitendpoint.Endpoint
	Refresh        kitendpoint.Endpoint
	Logout         kitendpoint.Endpoint
	Me             kitendpoint.Endpoint
	UpdateMe       kitendpoint.Endpoint
	ChangePassword kitendpoint.Endpoint
	JWKS           kitendpoint.Endpoint
}

// AuthRegisterRequest is the request of Register.
type AuthRegisterRequest struct {
	Input model.RegisterInput
}

// AuthRegisterResponse is the response of Register.
type AuthRegisterResponse struct {
	User model.User
}

// AuthLoginRequest is the request of Login.
type AuthLoginRequest struct {
	Input model.LoginInput
}

// AuthLoginResponse is the response of Login. A failure of the service is in
// Err, not in the error of the endpoint, so that RateLimit reaches the
// transport with it.
type AuthLoginResponse struct {
	Tokens    model.Tokens
	RateLimit ratelimit.Result
	Err       error
}

// Failed implements the go-kit endpoint.Failer interface.
func (r AuthLoginResponse) Failed() error { return r.Err }

// AuthRefreshRequest is the request of Refresh.
type AuthRefreshRequest struct {
	RefreshToken string `json:"-"`
}

// AuthRefreshResponse is the response of Refresh.
type AuthRefreshResponse struct {
	Tokens model.Tokens
}

// AuthLogoutRequest is the request of Logout.
type AuthLogoutRequest struct {
	Principal    authn.Principal
	RefreshToken string `json:"-"`
}

// AuthLogoutResponse is the response of Logout.
type AuthLogoutResponse struct{}

// AuthMeRequest is the request of Me.
type AuthMeRequest struct {
	UserID string
}

// AuthMeResponse is the response of Me.
type AuthMeResponse struct {
	User model.User
}

// AuthUpdateMeRequest is the request of UpdateMe.
type AuthUpdateMeRequest struct {
	UserID string
	Input  model.UpdateProfileInput
}

// AuthUpdateMeResponse is the response of UpdateMe.
type AuthUpdateMeResponse struct {
	User model.User
}

// AuthChangePasswordRequest is the request of ChangePassword.
type AuthChangePasswordRequest struct {
	Principal       authn.Principal
	CurrentPassword string `json:"-"`
	NewPassword     string `json:"-"`
}

// AuthChangePasswordResponse is the response of ChangePassword.
type AuthChangePasswordResponse struct{}

// AuthJWKSRequest is the request of JWKS.
type AuthJWKSRequest struct{}

// AuthJWKSResponse is the response of JWKS.
type AuthJWKSResponse struct {
	Set authn.JWKSet
}

// The requests and responses that carry passwords or tokens log and print
// without them.

const authRedacted = "[REDACTED]"

// LogValue implements slog.LogValuer.
func (AuthRefreshRequest) LogValue() slog.Value { return slog.StringValue(authRedacted) }

// String implements fmt.Stringer.
func (AuthRefreshRequest) String() string { return authRedacted }

// GoString implements fmt.GoStringer.
func (AuthRefreshRequest) GoString() string { return authRedacted }

// LogValue implements slog.LogValuer.
func (AuthLogoutRequest) LogValue() slog.Value { return slog.StringValue(authRedacted) }

// String implements fmt.Stringer.
func (AuthLogoutRequest) String() string { return authRedacted }

// GoString implements fmt.GoStringer.
func (AuthLogoutRequest) GoString() string { return authRedacted }

// LogValue implements slog.LogValuer.
func (AuthChangePasswordRequest) LogValue() slog.Value { return slog.StringValue(authRedacted) }

// String implements fmt.Stringer.
func (AuthChangePasswordRequest) String() string { return authRedacted }

// GoString implements fmt.GoStringer.
func (AuthChangePasswordRequest) GoString() string { return authRedacted }

// LogValue implements slog.LogValuer.
func (AuthLoginResponse) LogValue() slog.Value { return slog.StringValue(authRedacted) }

// String implements fmt.Stringer.
func (AuthLoginResponse) String() string { return authRedacted }

// GoString implements fmt.GoStringer.
func (AuthLoginResponse) GoString() string { return authRedacted }

// LogValue implements slog.LogValuer.
func (AuthRefreshResponse) LogValue() slog.Value { return slog.StringValue(authRedacted) }

// String implements fmt.Stringer.
func (AuthRefreshResponse) String() string { return authRedacted }

// GoString implements fmt.GoStringer.
func (AuthRefreshResponse) GoString() string { return authRedacted }

// MakeAuthEndpoints returns the endpoints of svc.
func MakeAuthEndpoints(svc model.Service) AuthEndpoints {
	return AuthEndpoints{
		Register: authEndpoint(func(ctx context.Context, r AuthRegisterRequest) (any, error) {
			u, err := svc.Register(ctx, r.Input)
			if err != nil {
				return nil, err
			}
			return AuthRegisterResponse{User: u}, nil
		}),
		Login: authEndpoint(func(ctx context.Context, r AuthLoginRequest) (any, error) {
			t, limit, err := svc.Login(ctx, r.Input)
			return AuthLoginResponse{Tokens: t, RateLimit: limit, Err: err}, nil
		}),
		Refresh: authEndpoint(func(ctx context.Context, r AuthRefreshRequest) (any, error) {
			t, err := svc.Refresh(ctx, r.RefreshToken)
			if err != nil {
				return nil, err
			}
			return AuthRefreshResponse{Tokens: t}, nil
		}),
		Logout: authEndpoint(func(ctx context.Context, r AuthLogoutRequest) (any, error) {
			if err := svc.Logout(ctx, r.Principal, r.RefreshToken); err != nil {
				return nil, err
			}
			return AuthLogoutResponse{}, nil
		}),
		Me: authEndpoint(func(ctx context.Context, r AuthMeRequest) (any, error) {
			u, err := svc.Me(ctx, r.UserID)
			if err != nil {
				return nil, err
			}
			return AuthMeResponse{User: u}, nil
		}),
		UpdateMe: authEndpoint(func(ctx context.Context, r AuthUpdateMeRequest) (any, error) {
			u, err := svc.UpdateMe(ctx, r.UserID, r.Input)
			if err != nil {
				return nil, err
			}
			return AuthUpdateMeResponse{User: u}, nil
		}),
		ChangePassword: authEndpoint(func(ctx context.Context, r AuthChangePasswordRequest) (any, error) {
			if err := svc.ChangePassword(ctx, r.Principal, r.CurrentPassword, r.NewPassword); err != nil {
				return nil, err
			}
			return AuthChangePasswordResponse{}, nil
		}),
		JWKS: authEndpoint(func(_ context.Context, _ AuthJWKSRequest) (any, error) {
			return AuthJWKSResponse{Set: svc.JWKS()}, nil
		}),
	}
}

// authEndpoint adapts f to an endpoint. A request of another type is a bug of
// the transport, and an internal error.
func authEndpoint[Request any](f func(context.Context, Request) (any, error)) kitendpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		r, ok := request.(Request)
		if !ok {
			return nil, fmt.Errorf("endpoint: request is %T, not %T", request, *new(Request))
		}
		return f(ctx, r)
	}
}
