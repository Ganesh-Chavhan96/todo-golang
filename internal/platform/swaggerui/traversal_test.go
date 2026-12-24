package swaggerui_test

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/api/openapi"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/swaggerui"
)

func docsServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("GET /docs/auth/", swaggerui.Handler("/docs/auth/", openapi.AuthYAML, "auth.yaml"))
	h, err := httpx.Chain(httpx.JSONErrors(mux), httpx.Config{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

// raw sends target as it is, since an http.Client may clean it.
func raw(t *testing.T, srv *httptest.Server, method, target string) (status int, header http.Header, body string) {
	t.Helper()
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := io.WriteString(conn, method+" "+target+" HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: method})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, res.Header, string(read)
}

func TestNoTraversal(t *testing.T) {
	srv := docsServer(t)
	for _, target := range []string{
		"/docs/auth/../",
		"/docs/auth/../swaggerui.go",
		"/docs/auth/../../go.mod",
		"/docs/auth/%2e%2e/",
		"/docs/auth/%2E%2E/swaggerui.go",
		"/docs/auth/%2e%2e%2fswaggerui.go",
		"/docs/auth/..%2f..%2fgo.mod",
		"/docs/auth/..%5c..%5cgo.mod",
		"/docs/auth/%252e%252e%252fswaggerui.go",
		"/docs/auth/assets/index.html",
		"/docs/auth//index.html",
		"/docs/auth/./../auth/nope",
		"/docs/auth/index.html/../../../go.mod",
		"/docs/auth/%00",
	} {
		status, _, body := raw(t, srv, http.MethodGet, target)
		// The mux redirects an unclean path, and everything else is unknown.
		if status != http.StatusTemporaryRedirect && status != http.StatusNotFound {
			t.Errorf("%s: %d %.80q", target, status, body)
		}
		if strings.Contains(body, "package swaggerui") || strings.Contains(body, "module github.com") {
			t.Errorf("%s: served a file of the source tree", target)
		}
	}
}

func TestHeaders(t *testing.T) {
	srv := docsServer(t)
	const csp = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'"
	for _, name := range []string{"", "init.js", "swagger-ui.css", "swagger-ui-bundle.js", "auth.yaml"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			status, h, body := raw(t, srv, method, "/docs/auth/"+name)
			if status != http.StatusOK || h.Get("Content-Security-Policy") != csp ||
				h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-cache" {
				t.Errorf("%s %q: %d %v", method, name, status, h)
			}
			if method == http.MethodHead && body != "" {
				t.Errorf("HEAD %q: has a body", name)
			}
		}
	}
	if _, _, body := raw(t, srv, http.MethodGet, "/docs/auth/auth.yaml"); body != string(openapi.AuthYAML) {
		t.Error("the served spec differs from the embedded one")
	}
	status, header, body := raw(t, srv, http.MethodPost, "/docs/auth/")
	if status != http.StatusMethodNotAllowed || header.Get("Allow") != "GET, HEAD" ||
		!strings.Contains(body, `"code":"method_not_allowed"`) {
		t.Errorf("POST: %d %v %s", status, header, body)
	}
}
