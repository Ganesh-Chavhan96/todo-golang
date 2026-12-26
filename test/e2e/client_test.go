//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

var (
	baseURL = env("E2E_BASE_URL", "http://127.0.0.1:8080")
	// The health and metrics endpoints aren't routed through Traefik.
	// compose.e2e.yaml publishes them.
	authOpsURL = env("E2E_AUTH_OPS_URL", "http://127.0.0.1:18081")
	todoOpsURL = env("E2E_TODO_OPS_URL", "http://127.0.0.1:18082")

	httpClient = &http.Client{
		Timeout:   15 * time.Second,
		Transport: &http.Transport{MaxIdleConnsPerHost: 128},
	}

	// reached holds "METHOD /path" of every request that succeeded.
	reached sync.Map
)

type response struct {
	method, url string
	sent        []byte
	status      int
	header      http.Header
	body        []byte
}

func (r *response) ok() bool { return r.status >= 200 && r.status < 300 }

func (r *response) String() string {
	return fmt.Sprintf("%s %s %s -> %d %s", r.method, r.url, r.sent, r.status, r.body)
}

func (r *response) decode(v any) error {
	if err := json.Unmarshal(r.body, v); err != nil {
		return fmt.Errorf("decode response: %w: %s", err, r)
	}
	return nil
}

func (r *response) errorCode() string {
	var e struct {
		Error struct{ Code string }
	}
	_ = json.Unmarshal(r.body, &e)
	return e.Error.Code
}

// send sends one request. A nil body sends none.
func send(method, url, token string, body any) (*response, error) {
	res := &response{method: method, url: url}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode request: %w", err)
		}
		res.sent, reader = b, bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, url, reader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	res.status, res.header = resp.StatusCode, resp.Header
	if res.body, err = io.ReadAll(resp.Body); err != nil {
		return nil, fmt.Errorf("read response of %s %s: %w", method, url, err)
	}
	if res.ok() {
		reached.Store(method+" "+req.URL.Path, true)
	}
	return res, nil
}

// sendPatiently is send, but it waits and retries while the request is rate
// limited. Only the rate limit scenarios want to see a 429.
func sendPatiently(method, url, token string, body any) (*response, error) {
	for attempt := 0; ; attempt++ {
		res, err := send(method, url, token, body)
		if err != nil || res.status != http.StatusTooManyRequests || attempt == 20 {
			return res, err
		}
		wait, err := strconv.Atoi(res.header.Get("Retry-After"))
		if err != nil || wait < 1 {
			return res, nil
		}
		time.Sleep(time.Duration(wait) * time.Second)
	}
}

// parallel runs n calls at the same time and returns their responses.
func parallel(n int, call func(i int) (*response, error)) ([]*response, error) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	out := make([]*response, n)
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			<-start
			out[i], errs[i] = call(i)
		})
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
