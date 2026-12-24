package grpc

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	authorizationKey = "authorization"
	bearerPrefix     = "Bearer "
)

// authenticator rejects calls that don't carry the current or the previous
// service token, as docs/design/grpc-auth.md describes.
//
// It is a pair of gRPC interceptors and not a go-kit ServerBefore, which can't
// reject a call.
type authenticator struct {
	// Digests have one length, so the comparison time doesn't depend on the
	// length of a token.
	accepted [][sha256.Size]byte
}

func newAuthenticator(current, previous string) (*authenticator, error) {
	if current == "" {
		return nil, errors.New("service token is required")
	}
	a := &authenticator{accepted: [][sha256.Size]byte{sha256.Sum256([]byte(current))}}
	if previous != "" {
		a.accepted = append(a.accepted, sha256.Sum256([]byte(previous)))
	}
	return a, nil
}

// check returns the same error for every failure, so that it tells a caller
// nothing about the token.
func (a *authenticator) check(ctx context.Context) error {
	values := metadata.ValueFromIncomingContext(ctx, authorizationKey)
	if len(values) == 1 {
		if token, ok := strings.CutPrefix(values[0], bearerPrefix); ok {
			digest := sha256.Sum256([]byte(token))
			match := 0
			for _, want := range a.accepted {
				match |= subtle.ConstantTimeCompare(digest[:], want[:])
			}
			if match == 1 {
				return nil
			}
		}
	}
	return status.Error(codes.Unauthenticated, "a valid service token is required")
}

func (a *authenticator) unary(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if err := a.check(ctx); err != nil {
		return nil, err
	}
	return handler(ctx, req)
}

func (a *authenticator) stream(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	if err := a.check(ss.Context()); err != nil {
		return err
	}
	return handler(srv, ss)
}
