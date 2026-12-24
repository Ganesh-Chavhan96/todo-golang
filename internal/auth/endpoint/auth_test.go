package endpoint

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

// loginService fails Login and Me. Its other methods panic.
type loginService struct{ model.Service }

var errLogin = apperr.Unauthenticated("invalid credentials")

func (loginService) Login(context.Context, model.LoginInput) (model.Tokens, ratelimit.Result, error) {
	return model.Tokens{}, ratelimit.Result{Evaluated: true, Limit: 5}, errLogin
}

func (loginService) Me(context.Context, string) (model.User, error) {
	return model.User{ID: "partial"}, errLogin
}

func TestAuthLoginKeepsRateLimitOnError(t *testing.T) {
	res, err := MakeAuthEndpoints(loginService{}).Login(t.Context(), AuthLoginRequest{})
	if err != nil {
		t.Fatalf("endpoint error = %v, want it in the response", err)
	}
	r, ok := res.(AuthLoginResponse)
	if !ok || !errors.Is(r.Failed(), errLogin) || r.RateLimit.Limit != 5 {
		t.Errorf("response = %#v", res)
	}
}

func TestAuthEndpointErrors(t *testing.T) {
	eps := MakeAuthEndpoints(loginService{})
	if res, err := eps.Me(t.Context(), AuthMeRequest{}); res != nil || !errors.Is(err, errLogin) {
		t.Errorf("Me = %v, %v, want the service error and no response", res, err)
	}
	// A request of the wrong type is a bug of the transport.
	if _, err := eps.Me(t.Context(), AuthRefreshRequest{}); err == nil {
		t.Error("Me accepted a request of another type")
	}
}

func TestAuthRequestsNotPrinted(t *testing.T) {
	const secret = "s3cr3tvalue"
	for _, v := range []any{
		AuthRegisterRequest{Input: model.RegisterInput{Password: secret}},
		AuthLoginRequest{Input: model.LoginInput{Password: secret}},
		AuthRefreshRequest{RefreshToken: secret},
		AuthLogoutRequest{RefreshToken: secret},
		AuthChangePasswordRequest{CurrentPassword: secret, NewPassword: secret},
		AuthLoginResponse{Tokens: model.Tokens{AccessToken: secret}},
		AuthRefreshResponse{Tokens: model.Tokens{RefreshToken: secret}},
	} {
		var buf bytes.Buffer
		slog.New(slog.NewJSONHandler(&buf, nil)).Info("x", "value", v)
		for _, out := range []string{buf.String(), fmt.Sprintf("%v %+v %#v %s", v, v, v, v)} {
			if strings.Contains(out, secret) {
				t.Errorf("%T shows a secret: %s", v, out)
			}
		}
	}
}
