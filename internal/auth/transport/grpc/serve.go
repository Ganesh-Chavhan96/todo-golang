package grpc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"google.golang.org/grpc"
)

// Serve serves srv on lis until ctx is done, then gives the calls in flight
// shutdownTimeout to finish before closing their connections. It closes lis.
//
// After the timeout it returns an error that wraps context.DeadlineExceeded,
// without waiting for handlers that ignore the cancellation of their context.
func Serve(ctx context.Context, srv *grpc.Server, lis net.Listener, shutdownTimeout time.Duration) error {
	served := make(chan error, 1)
	go func() { served <- srv.Serve(lis) }()

	select {
	case err := <-served:
		srv.Stop()
		return fmt.Errorf("serve %s: %w", lis.Addr(), err)
	case <-ctx.Done():
	}

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		srv.GracefulStop()
	}()

	timer := time.NewTimer(shutdownTimeout)
	defer timer.Stop()
	var shutdownErr error
	select {
	case <-stopped:
	case <-timer.C:
		// Stop closes the connections, which cancels the calls in flight.
		srv.Stop()
		shutdownErr = fmt.Errorf("shut down %s: %w", lis.Addr(), context.DeadlineExceeded)
	}
	// ErrServerStopped means that the server stopped before Serve started.
	if err := <-served; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return errors.Join(shutdownErr, fmt.Errorf("serve %s: %w", lis.Addr(), err))
	}
	return shutdownErr
}
