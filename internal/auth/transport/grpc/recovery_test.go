package grpc

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
)

// checkPanic checks the status of a call that panicked and the log of the panic.
func checkPanic(t *testing.T, err error, logs, method string) {
	t.Helper()
	checkCode(t, err, codes.Internal)
	if got := status.Convert(err).Message(); got != internalMessage {
		t.Errorf("message = %q, want %q", got, internalMessage)
	}
	// The stack names the function that panicked, which is in this file.
	for _, want := range []string{"level=ERROR", "method=" + method, "boom", "stack=", "recovery_test.go"} {
		if !strings.Contains(logs, want) {
			t.Errorf("the log lacks %q: %s", want, logs)
		}
	}
	if strings.Contains(logs, currentToken) {
		t.Errorf("the log holds the token: %s", logs)
	}
}

func TestRecoveryOfAUnaryCall(t *testing.T) {
	t.Parallel()
	logs := &syncBuffer{}
	var panicked atomic.Bool
	svc := &fake{before: func(context.Context) error {
		if panicked.CompareAndSwap(false, true) {
			panic("boom")
		}
		return nil
	}}
	conn := connect(t, svc, ServerConfig{Logger: slog.New(slog.NewTextHandler(logs, nil))})
	users := authv1.NewUserServiceClient(conn)
	ctx := withToken(t.Context(), currentToken)

	_, err := users.GetUser(ctx, &authv1.GetUserRequest{UserId: aliceID})
	checkPanic(t, err, logs.String(), authv1.UserService_GetUser_FullMethodName)

	if _, err := users.GetUser(ctx, &authv1.GetUserRequest{UserId: aliceID}); err != nil {
		t.Errorf("GetUser after the panic: %v", err)
	}
}

func TestRecoveryOfAStream(t *testing.T) {
	t.Parallel()
	const method = "/test.Panic/Stream"
	logs := &syncBuffer{}
	server := newServer(t, &fake{}, ServerConfig{Logger: slog.New(slog.NewTextHandler(logs, nil))},
		grpc.WaitForHandlers(true))
	// UserService has no streaming method, so the test registers one.
	desc := grpc.StreamDesc{
		StreamName:    "Stream",
		Handler:       func(any, grpc.ServerStream) error { panic("boom") },
		ServerStreams: true,
	}
	server.RegisterService(&grpc.ServiceDesc{ServiceName: "test.Panic", Streams: []grpc.StreamDesc{desc}}, nil)
	conn := start(t, server)
	ctx := withToken(t.Context(), currentToken)

	// The second stream shows that the server survived the first.
	for range 2 {
		stream, err := conn.NewStream(ctx, &desc, method)
		if err != nil {
			t.Fatalf("NewStream: %v", err)
		}
		checkPanic(t, stream.RecvMsg(&emptypb.Empty{}), logs.String(), method)
	}
	if _, err := authv1.NewUserServiceClient(conn).GetUser(ctx, &authv1.GetUserRequest{UserId: aliceID}); err != nil {
		t.Errorf("GetUser after the panics: %v", err)
	}
}
