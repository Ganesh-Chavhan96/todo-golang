package grpc

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
)

// startCall serves svc and starts a GetUser that reaches the service.
func startCall(t *testing.T, svc *fake, entered <-chan struct{}, timeout time.Duration) (cancel func(), served, called <-chan error) {
	t.Helper()
	server := newServer(t, svc, ServerConfig{})
	lis := bufconn.Listen(1 << 20)
	ctx, stop := context.WithCancel(t.Context())
	servedCh, calledCh := make(chan error, 1), make(chan error, 1)
	go func() { servedCh <- Serve(ctx, server, lis, timeout) }()
	users := authv1.NewUserServiceClient(dial(t, lis))
	callCtx := withToken(t.Context(), currentToken)
	go func() {
		_, err := users.GetUser(callCtx, &authv1.GetUserRequest{UserId: aliceID})
		calledCh <- err
	}()
	<-entered
	return stop, servedCh, calledCh
}

func TestServeLetsACallInFlightFinish(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}), make(chan struct{})
	svc := &fake{before: func(context.Context) error {
		close(entered)
		<-release
		return nil
	}}
	cancel, served, called := startCall(t, svc, entered, 10*time.Second)

	cancel()
	select {
	case err := <-served:
		t.Fatalf("Serve returned %v with a call in flight", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)

	if err := <-called; err != nil {
		t.Errorf("GetUser: %v", err)
	}
	if err := <-served; err != nil {
		t.Errorf("Serve: %v", err)
	}
}

func TestServeStopsAfterTheTimeout(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}), make(chan struct{})
	// The handler ignores its context, so it doesn't end with the connection.
	svc := &fake{before: func(context.Context) error {
		close(entered)
		<-release
		return nil
	}}
	const timeout = 100 * time.Millisecond
	cancel, served, called := startCall(t, svc, entered, timeout)
	defer close(release)

	start := time.Now()
	cancel()
	select {
	case err := <-served:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Serve = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve didn't return after the timeout")
	}
	if elapsed := time.Since(start); elapsed < timeout {
		t.Errorf("Serve returned after %v, before the timeout of %v", elapsed, timeout)
	}
	if got := status.Code(<-called); got != codes.Unavailable {
		t.Errorf("code of the call = %v, want %v", got, codes.Unavailable)
	}
}

func TestServeWithADoneContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Serve(ctx, newServer(t, &fake{}, ServerConfig{}), bufconn.Listen(1), time.Second); err != nil {
		t.Errorf("Serve: %v", err)
	}
}

func TestServeReportsAListenerFailure(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1)
	if err := lis.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := Serve(t.Context(), newServer(t, &fake{}, ServerConfig{}), lis, time.Second); err == nil {
		t.Error("Serve returned no error")
	}
}
