package httptransport

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	authapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/auth"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
)

// decodeBody is httpx.DecodeJSON that also rejects a null field, since no field
// of the spec is nullable and a null would otherwise read as omitted.
func decodeBody(ctx context.Context, r *http.Request, dst any) error {
	var body bytes.Buffer
	r.Body = io.NopCloser(io.TeeReader(r.Body, &body))
	if err := httpx.DecodeJSON(exchangeFrom(ctx).w, r, dst); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body.Bytes(), &fields); err != nil {
		return apperr.Internal(err) // DecodeJSON accepted it as an object
	}
	var v validation
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if string(fields[name]) == "null" {
			v.add(name, "must not be null")
		}
	}
	return v.err()
}

func decodeRegister(ctx context.Context, r *http.Request) (any, error) {
	var body authapi.RegisterRequest
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	var v validation
	v.email("email", body.Email)
	v.username("username", body.Username)
	v.newPassword("password", body.Password)
	if body.DisplayName != nil {
		*body.DisplayName = strings.TrimSpace(*body.DisplayName)
		v.displayName("display_name", *body.DisplayName)
	}
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.AuthRegisterRequest{Input: model.RegisterInput{
		Email:       body.Email,
		Username:    body.Username,
		Password:    body.Password,
		DisplayName: body.DisplayName,
	}}, nil
}

func decodeLogin(ctx context.Context, r *http.Request) (any, error) {
	var body authapi.LoginRequest
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	var v validation
	v.identifier("identifier", body.Identifier)
	v.existingPassword("password", body.Password)
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.AuthLoginRequest{Input: model.LoginInput{
		Identifier: body.Identifier,
		Password:   body.Password,
		ClientIP:   httpx.ClientIP(r),
	}}, nil
}

// refreshToken decodes and validates a RefreshRequest.
func refreshToken(ctx context.Context, r *http.Request) (string, error) {
	var body authapi.RefreshRequest
	if err := decodeBody(ctx, r, &body); err != nil {
		return "", err
	}
	var v validation
	v.refreshToken("refresh_token", body.RefreshToken)
	return body.RefreshToken, v.err()
}

func decodeRefresh(ctx context.Context, r *http.Request) (any, error) {
	token, err := refreshToken(ctx, r)
	if err != nil {
		return nil, err
	}
	return endpoint.AuthRefreshRequest{RefreshToken: token}, nil
}

// principal returns the Principal that authn.Middleware put in ctx.
func principal(ctx context.Context) (authn.Principal, error) {
	p, ok := authn.FromContext(ctx)
	if !ok {
		return authn.Principal{}, apperr.Unauthenticated("authentication required")
	}
	return p, nil
}

func decodeLogout(ctx context.Context, r *http.Request) (any, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	token, err := refreshToken(ctx, r)
	if err != nil {
		return nil, err
	}
	return endpoint.AuthLogoutRequest{Principal: p, RefreshToken: token}, nil
}

func decodeMe(ctx context.Context, _ *http.Request) (any, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	return endpoint.AuthMeRequest{UserID: p.UserID}, nil
}

func decodeUpdateMe(ctx context.Context, r *http.Request) (any, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	var body authapi.UpdateProfileRequest
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	var v validation
	if body.Email == nil && body.Username == nil && body.DisplayName == nil {
		v.add("body", "must have at least one field")
	}
	if body.Email != nil {
		v.email("email", *body.Email)
	}
	if body.Username != nil {
		v.username("username", *body.Username)
	}
	if body.DisplayName != nil {
		*body.DisplayName = strings.TrimSpace(*body.DisplayName)
		v.displayName("display_name", *body.DisplayName)
	}
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.AuthUpdateMeRequest{UserID: p.UserID, Input: model.UpdateProfileInput{
		Email:       body.Email,
		Username:    body.Username,
		DisplayName: body.DisplayName,
	}}, nil
}

func decodeChangePassword(ctx context.Context, r *http.Request) (any, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	var body authapi.ChangePasswordRequest
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	var v validation
	v.existingPassword("current_password", body.CurrentPassword)
	v.newPassword("new_password", body.NewPassword)
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.AuthChangePasswordRequest{
		Principal:       p,
		CurrentPassword: body.CurrentPassword,
		NewPassword:     body.NewPassword,
	}, nil
}

func decodeJWKS(context.Context, *http.Request) (any, error) {
	return endpoint.AuthJWKSRequest{}, nil
}
