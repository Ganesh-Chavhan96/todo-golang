// Package valkeyx connects to Valkey.
package valkeyx

import (
	"context"
	"fmt"
	"net"

	"github.com/valkey-io/valkey-go"
)

// Client is a valkey-go client for a single Valkey server. Close releases it.
type Client struct {
	valkey.Client
}

// New returns a client of the server at addr, which must be host:port. An
// unreachable server is not an error, so that the services start while Valkey is
// down: the client connects on a later command. Use Ping to check the server.
func New(_ context.Context, addr string) (*Client, error) {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return nil, fmt.Errorf("connect to valkey: %w", err)
	}
	vc, err := valkey.NewClient(valkey.ClientOption{
		InitAddress:       []string{addr},
		ForceSingleClient: true,
		DisableCache:      true, // client-side caching is not used
	})
	// With ForceSingleClient, a failed first dial returns a usable client too.
	if vc == nil {
		return nil, fmt.Errorf("connect to valkey at %s: %w", addr, err)
	}
	return &Client{Client: vc}, nil
}

// Ping checks that the server answers. valkey-go retries while the server is
// down, so ctx should have a deadline.
func (c *Client) Ping(ctx context.Context) error {
	if err := c.Do(ctx, c.B().Ping().Build()).Error(); err != nil {
		return fmt.Errorf("ping valkey: %w", err)
	}
	return nil
}
