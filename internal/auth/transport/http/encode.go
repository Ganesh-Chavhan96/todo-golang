package httptransport

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	authapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/auth"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

// responseAs returns response as a T. A response of another type is a bug of
// the endpoint, and the error encoder makes it a 500.
func responseAs[T any](response any) (T, error) {
	r, ok := response.(T)
	if !ok {
		return r, fmt.Errorf("encode response: it is %T, not %T", response, r)
	}
	return r, nil
}

func userBody(u model.User) authapi.User {
	return authapi.User{
		Id:          u.ID,
		Email:       u.Email,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

func tokenBody(t model.Tokens) authapi.TokenResponse {
	return authapi.TokenResponse{
		AccessToken:      t.AccessToken,
		TokenType:        authapi.TokenResponseTokenType(t.TokenType),
		ExpiresIn:        t.ExpiresIn,
		RefreshToken:     t.RefreshToken,
		RefreshExpiresIn: t.RefreshExpiresIn,
	}
}

func jwksBody(set authn.JWKSet) authapi.JWKSet {
	keys := make([]authapi.JWK, len(set.Keys))
	for i, k := range set.Keys {
		keys[i] = authapi.JWK{
			Kty: authapi.JWKKty(k.Kty),
			Crv: authapi.JWKCrv(k.Crv),
			X:   k.X,
			Kid: k.Kid,
			Use: authapi.JWKUse(k.Use),
			Alg: authapi.JWKAlg(k.Alg),
		}
	}
	return authapi.JWKSet{Keys: keys}
}

func encodeRegister(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.AuthRegisterResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, userBody(r.User))
	return nil
}

func encodeLogin(ctx context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.AuthLoginResponse](response)
	if err != nil {
		return err
	}
	// Errors carry the headers too. A Result that wasn't evaluated sets none.
	ratelimit.SetHeaders(w.Header(), r.RateLimit)
	if failed := r.Failed(); failed != nil {
		encodeError(ctx, failed, w)
		return nil
	}
	httpx.WriteJSON(w, http.StatusOK, tokenBody(r.Tokens))
	return nil
}

func encodeRefresh(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.AuthRefreshResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, tokenBody(r.Tokens))
	return nil
}

func encodeNoContent(_ context.Context, w http.ResponseWriter, _ any) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func encodeMe(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.AuthMeResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, userBody(r.User))
	return nil
}

func encodeUpdateMe(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.AuthUpdateMeResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, userBody(r.User))
	return nil
}

func encodeJWKS(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.AuthJWKSResponse](response)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	httpx.WriteJSON(w, http.StatusOK, jwksBody(r.Set))
	return nil
}
