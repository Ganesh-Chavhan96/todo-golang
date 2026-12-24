package swaggerui_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/api/openapi"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/swaggerui"
)

func TestHandler(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("GET /docs/auth/", swaggerui.Handler("/docs/auth/", openapi.AuthYAML, "auth.yaml"))
	get := func(h http.Handler, target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		return rec
	}

	for _, tc := range []struct{ path, contentType, contains string }{
		{"", "text/html; charset=utf-8", `<div id="swagger-ui"></div>`},
		{"index.html", "text/html; charset=utf-8", `<div id="swagger-ui"></div>`},
		{"init.js", "text/javascript; charset=utf-8", `url: "./auth.yaml"`},
		{"swagger-ui.css", "text/css; charset=utf-8", ".swagger-ui"},
		{"swagger-ui-bundle.js", "text/javascript; charset=utf-8", "SwaggerUIBundle"},
		{"swagger-ui-bundle.js.LICENSE.txt", "text/plain; charset=utf-8", "license"},
		{"LICENSE", "text/plain; charset=utf-8", "Apache License"},
		{"NOTICE", "text/plain; charset=utf-8", "swagger-ui"},
		{"auth.yaml", "application/yaml", "title: Todo-Golang auth API"},
	} {
		rec := get(mux, "/docs/auth/"+tc.path)
		if rec.Code != 200 || rec.Header().Get("Content-Type") != tc.contentType ||
			!strings.Contains(rec.Body.String(), tc.contains) {
			t.Errorf("%q: %d %q", tc.path, rec.Code, rec.Header().Get("Content-Type"))
		}
		if rec.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%q: no Content-Security-Policy", tc.path)
		}
	}

	// Every script of the page is a file that is served, and none is inline.
	page := get(mux, "/docs/auth/").Body.String()
	scripts := regexp.MustCompile(`<script src="\./([^"]+)"></script>`).FindAllStringSubmatch(page, -1)
	if len(scripts) != 2 || strings.Count(page, "<script") != 2 {
		t.Errorf("scripts = %v", scripts)
	}

	rec := get(mux, "/docs/auth/nope")
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Errorf("unknown file: %d %s", rec.Code, rec.Body)
	}

	// The mux redirects the prefix without its slash, and so does the handler
	// when it gets the request.
	if rec := get(mux, "/docs/auth"); rec.Code != 307 || rec.Header().Get("Location") != "/docs/auth/" {
		t.Errorf("mux redirect: %d %v", rec.Code, rec.Header())
	}
	for _, prefix := range []string{"/docs/todo/", "docs/todo"} {
		h := swaggerui.Handler(prefix, openapi.TodoYAML, "todo.yaml")
		rec := get(h, "/docs/todo?a=b")
		if rec.Code != 301 || rec.Header().Get("Location") != "todo/?a=b" {
			t.Errorf("%s: redirect: %d %v", prefix, rec.Code, rec.Header())
		}
		if rec := get(h, "/docs/todo/todo.yaml"); !strings.Contains(rec.Body.String(), "title: Todo service API") {
			t.Errorf("%s: spec: %d", prefix, rec.Code)
		}
	}
}
