// Command smoke checks a running k3d deployment: the main journey through the
// ingress, the routes, the trace of a request in Zipkin and the Prometheus
// targets. It exits with 1 at the first failure. Run it with "task k3d:smoke".
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	runTimeout = 3 * time.Minute
	maxBody    = 4 << 20
)

type smoke struct {
	base        string
	kubeContext string
	client      *http.Client
}

func main() {
	base := flag.String("base", "http://127.0.0.1:9080", "address of the ingress")
	kubeContext := flag.String("context", "k3d-todo-golang", "kubectl context of the cluster")
	flag.Parse()

	s := &smoke{
		base:        *base,
		kubeContext: *kubeContext,
		client: &http.Client{
			Timeout: 15 * time.Second,
			// The redirect of /docs is checked, not followed.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	err := s.run(ctx)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "smoke failed:", err)
		os.Exit(1)
	}
	fmt.Println("smoke passed")
}

func (s *smoke) run(ctx context.Context) error {
	// Traefik takes a moment to load new routes.
	err := eventually(ctx, time.Minute, func() error {
		_, err := s.call(ctx, request{method: http.MethodGet, path: "/api/v1/projects", want: http.StatusUnauthorized})
		return err
	})
	if err != nil {
		return err
	}
	if err := s.routes(ctx); err != nil {
		return err
	}
	todoID, err := s.journey(ctx)
	if err != nil {
		return err
	}
	if err := eventually(ctx, time.Minute, func() error { return s.traced(ctx, todoID) }); err != nil {
		return err
	}
	fmt.Println("ok  Zipkin has the trace of the move")
	// Prometheus scrapes every 15 s.
	if err := eventually(ctx, time.Minute, func() error { return s.scraped(ctx) }); err != nil {
		return err
	}
	fmt.Println("ok  Prometheus targets auth and todo are up")
	return nil
}

// routes checks the path routing of the ingress.
func (s *smoke) routes(ctx context.Context) error {
	checks := []struct {
		path     string
		want     int
		contains string
	}{
		{"/", http.StatusOK, `<div id="root">`},
		{"/api/v1/auth/.well-known/jwks.json", http.StatusOK, `"keys"`},
		{"/docs", http.StatusFound, ""},
		{"/docs/auth/", http.StatusOK, "swagger"},
		{"/docs/todo/", http.StatusOK, "swagger"},
		// Not routed to a service, so the web app answers.
		{"/metrics", http.StatusOK, `<div id="root">`},
	}
	for _, c := range checks {
		body, err := s.call(ctx, request{method: http.MethodGet, path: c.path, want: c.want})
		if err != nil {
			return err
		}
		if !strings.Contains(strings.ToLower(string(body)), strings.ToLower(c.contains)) {
			return fmt.Errorf("GET %s: the body has no %q", c.path, c.contains)
		}
	}
	return nil
}

// journey registers a user and takes a todo through a project. It returns the
// ID of the todo.
func (s *smoke) journey(ctx context.Context) (string, error) {
	name := "smoke_" + randomHex(5)
	password := randomHex(16)

	_, err := s.call(ctx, request{
		method: http.MethodPost, path: "/api/v1/auth/register", want: http.StatusCreated,
		body: map[string]string{"email": name + "@example.com", "username": name, "password": password},
	})
	if err != nil {
		return "", err
	}
	var tokens struct {
		AccessToken string `json:"access_token"`
	}
	err = s.decode(ctx, request{
		method: http.MethodPost, path: "/api/v1/auth/login", want: http.StatusOK,
		body: map[string]string{"identifier": name, "password": password},
	}, &tokens)
	if err != nil {
		return "", err
	}
	token := tokens.AccessToken

	var project, todo struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	err = s.decode(ctx, request{
		method: http.MethodPost, path: "/api/v1/projects", token: token, want: http.StatusCreated,
		body: map[string]string{"name": "Smoke test"},
	}, &project)
	if err != nil {
		return "", err
	}
	list, err := s.call(ctx, request{method: http.MethodGet, path: "/api/v1/projects", token: token, want: http.StatusOK})
	if err != nil {
		return "", err
	}
	if !bytes.Contains(list, []byte(project.ID)) {
		return "", errors.New("the list of projects doesn't have the new project")
	}
	err = s.decode(ctx, request{
		method: http.MethodPost, path: "/api/v1/projects/" + project.ID + "/todos", token: token, want: http.StatusCreated,
		body: map[string]string{"title": "Check the deployment"},
	}, &todo)
	if err != nil {
		return "", err
	}
	err = s.decode(ctx, request{
		method: http.MethodPost, path: "/api/v1/todos/" + todo.ID + "/move", token: token, want: http.StatusOK,
		body: map[string]string{"status": "in_progress"},
	}, &todo)
	if err != nil {
		return "", err
	}
	if todo.Status != "in_progress" {
		return "", fmt.Errorf("the moved todo has status %q", todo.Status)
	}
	return todo.ID, nil
}

// traced checks that the spans of the move went through the collector. The
// trace is found by its path, since todo doesn't take the trace ID of a client.
func (s *smoke) traced(ctx context.Context, todoID string) error {
	query := url.Values{"annotationQuery": {"url.path=/api/v1/todos/" + todoID + "/move"}}
	body, err := s.proxy(ctx, "zipkin:9411", "api/v2/traces?"+query.Encode())
	if err != nil {
		return err
	}
	var traces []json.RawMessage
	if err := json.Unmarshal(body, &traces); err != nil {
		return fmt.Errorf("zipkin traces: %w", err)
	}
	if len(traces) == 0 {
		return errors.New("zipkin has no trace of the move")
	}
	return nil
}

func (s *smoke) scraped(ctx context.Context) error {
	body, err := s.proxy(ctx, "prometheus:9090", "api/v1/targets")
	if err != nil {
		return err
	}
	var targets struct {
		Data struct {
			ActiveTargets []struct {
				Labels map[string]string `json:"labels"`
				Health string            `json:"health"`
			} `json:"activeTargets"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &targets); err != nil {
		return fmt.Errorf("prometheus targets: %w", err)
	}
	up := map[string]bool{}
	for _, t := range targets.Data.ActiveTargets {
		up[t.Labels["job"]] = t.Health == "up"
	}
	if !up["auth"] || !up["todo"] {
		return fmt.Errorf("prometheus targets aren't up: %v", up)
	}
	return nil
}

// proxy reads from a service that the ingress doesn't expose, through the
// Kubernetes API server.
func (s *smoke) proxy(ctx context.Context, service, path string) ([]byte, error) {
	target := "/api/v1/namespaces/todo/services/" + service + "/proxy/" + path
	// #nosec G204 -- the arguments come from the flags of the caller
	out, err := exec.CommandContext(ctx, "kubectl", "--context", s.kubeContext, "get", "--raw", target).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("kubectl get --raw %s: %w: %s", target, err, bytes.TrimSpace(out))
	}
	return out, nil
}

type request struct {
	method, path, token string
	body                any
	want                int
}

// call sends the request and returns the body, or an error if the status isn't
// the wanted one.
func (s *smoke) call(ctx context.Context, r request) ([]byte, error) {
	var body io.Reader
	if r.body != nil {
		b, err := json.Marshal(r.body)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, r.method, s.base+r.path, body)
	if err != nil {
		return nil, err
	}
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	resp, err := s.client.Do(req) // #nosec G704 -- the address is a flag of the caller
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	got, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", r.method, r.path, err)
	}
	if resp.StatusCode != r.want {
		// The body of a success can hold tokens, so only an error is shown.
		detail := ""
		if resp.StatusCode >= http.StatusBadRequest {
			detail = ": " + strings.TrimSpace(string(got))
		}
		return nil, fmt.Errorf("%s %s: status %d, want %d%s", r.method, r.path, resp.StatusCode, r.want, detail)
	}
	fmt.Printf("ok  %d %s %s\n", resp.StatusCode, r.method, r.path)
	return got, nil
}

func (s *smoke) decode(ctx context.Context, r request, v any) error {
	body, err := s.call(ctx, r)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("%s %s: %w", r.method, r.path, err)
	}
	return nil
}

// eventually retries fn every 2 s until it succeeds or the time is up.
func eventually(ctx context.Context, limit time.Duration, fn func() error) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for {
		err := fn()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(2 * time.Second):
		}
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails
	return hex.EncodeToString(b)
}
