package gokitgrpc

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	authorizationKey = "authorization"
	bearerPrefix     = "Bearer "

	// minTokenLength is 32 random bytes in unpadded base64url.
	minTokenLength = 43
)

// authInterceptor rejects unary calls that don't carry the current or the
// previous service token, as docs/design/grpc-auth.md describes. An empty
// previous token is unset and never matches.
//
// It is a gRPC interceptor and not a go-kit ServerBefore, because a
// ServerRequestFunc can only change the context: it can't reject a call.
func authInterceptor(current, previous string) (grpc.UnaryServerInterceptor, error) {
	if len(current) < minTokenLength {
		return nil, fmt.Errorf("service token must be at least %d characters", minTokenLength)
	}
	if previous != "" && len(previous) < minTokenLength {
		return nil, fmt.Errorf("previous service token must be empty or at least %d characters", minTokenLength)
	}

	// Digests have one length, so the comparison time doesn't depend on the
	// length of a token.
	accepted := [][sha256.Size]byte{sha256.Sum256([]byte(current))}
	if previous != "" {
		accepted = append(accepted, sha256.Sum256([]byte(previous)))
	}

	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		values := metadata.ValueFromIncomingContext(ctx, authorizationKey)
		if len(values) != 1 {
			return nil, errUnauthenticated()
		}
		token, ok := strings.CutPrefix(values[0], bearerPrefix)
		if !ok {
			return nil, errUnauthenticated()
		}
		digest := sha256.Sum256([]byte(token))
		match := 0
		for _, want := range accepted {
			match |= subtle.ConstantTimeCompare(digest[:], want[:])
		}
		if match != 1 {
			return nil, errUnauthenticated()
		}
		return handler(ctx, req)
	}, nil
}

// errUnauthenticated is the same for every failure, so that it tells a caller
// nothing about the token.
func errUnauthenticated() error {
	return status.Error(codes.Unauthenticated, "a valid service token is required")
}
