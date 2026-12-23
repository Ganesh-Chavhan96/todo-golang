// Package valkeyx connects to Valkey.
package valkeyx

import (
	"context"
	"errors"
	"fmt"

	"github.com/valkey-io/valkey-go"
)

// Client is a valkey-go client for a single Valkey server. Close releases it.
type Client struct {
	valkey.Client
}

// New connects to the server at addr and pings it, so that an unreachable
// server is an error.
func New(ctx context.Context, addr string) (*Client, error) {
	if addr == "" {
		return nil, errors.New("connect to valkey: empty address")
	}
	vc, err := valkey.NewClient(valkey.ClientOption{
		InitAddress:       []string{addr},
		ForceSingleClient: true,
		DisableCache:      true, // client-side caching is not used
	})
	if err != nil {
		return nil, fmt.Errorf("connect to valkey at %s: %w", addr, err)
	}
	c := &Client{Client: vc}
	if err := c.Ping(ctx); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// Ping checks that the server answers.
func (c *Client) Ping(ctx context.Context) error {
	if err := c.Do(ctx, c.B().Ping().Build()).Error(); err != nil {
		return fmt.Errorf("ping valkey: %w", err)
	}
	return nil
}
