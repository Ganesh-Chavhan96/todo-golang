// Package swaggerui serves Swagger UI, embedded in the binary, for one OpenAPI
// spec.
package swaggerui

import (
	"bytes"
	"embed"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
)

//go:embed assets
var assets embed.FS

// policy lets the page load only what this handler serves. Swagger UI needs
// inline styles and data: images.
const policy = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'"

type file struct {
	contentType string
	body        []byte
}

// Handler serves Swagger UI under prefix, such as "/docs/auth/", showing spec,
// which it serves at prefix+specFile, such as "auth.yaml". Register it for GET
// on the prefix:
//
//	mux.Handle("GET /docs/auth/", swaggerui.Handler("/docs/auth/", openapi.AuthYAML, "auth.yaml"))
//
// prefix without its trailing slash redirects to prefix.
func Handler(prefix string, spec []byte, specFile string) http.Handler {
	prefix = "/" + strings.Trim(prefix, "/") + "/"
	if prefix == "//" {
		prefix = "/"
	}

	// Marshalling a string can't fail, and it quotes the URL for JavaScript.
	url, _ := json.Marshal("./" + specFile)
	files := map[string]file{
		"init.js": {"text/javascript; charset=utf-8", []byte(
			"window.ui = SwaggerUIBundle({\n" +
				"  url: " + string(url) + ",\n" +
				"  dom_id: \"#swagger-ui\",\n" +
				// Otherwise the page sends the spec URL to validator.swagger.io.
				"  validatorUrl: null\n" +
				"});\n")},
	}
	for name, contentType := range map[string]string{
		"index.html":                       "text/html; charset=utf-8",
		"swagger-ui.css":                   "text/css; charset=utf-8",
		"swagger-ui-bundle.js":             "text/javascript; charset=utf-8",
		"swagger-ui-bundle.js.LICENSE.txt": "text/plain; charset=utf-8",
		"LICENSE":                          "text/plain; charset=utf-8",
		"NOTICE":                           "text/plain; charset=utf-8",
	} {
		body, err := assets.ReadFile("assets/" + name)
		if err != nil {
			panic(err) // the file is missing from the build
		}
		files[name] = file{contentType, body}
	}
	files[""] = files["index.html"]
	files[specFile] = file{"application/yaml", spec}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path+"/" == prefix {
			// A relative target keeps any path prefix that a proxy removed.
			target := prefix[strings.LastIndex(strings.TrimSuffix(prefix, "/"), "/")+1:]
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			w.Header().Set("Location", target)
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}
		name, ok := strings.CutPrefix(r.URL.Path, prefix)
		f, found := files[name]
		if !ok || !found {
			httpx.WriteError(w, r, apperr.NotFound("the resource was not found"))
			return
		}
		h := w.Header()
		h.Set("Content-Type", f.contentType)
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		// The names don't change with the version, so browsers must revalidate.
		h.Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f.body))
	})
}
