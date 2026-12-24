package httpx

import (
	"net/http"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

// JSONErrors serves mux, with the JSON error shape instead of the plain text of
// mux for an unknown path (404 not_found) and for a method that a known path
// doesn't have (405 method_not_allowed, with the Allow header of mux). Pass the
// result to Chain. Don't register a "/" pattern on mux to catch unknown paths,
// since it turns every 405 into a 404.
func JSONErrors(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// mux answers "*" itself, with 400.
		if r.RequestURI != "*" {
			// Only the handlers that mux makes up itself have no pattern.
			if h, pattern := mux.Handler(r); pattern == "" {
				probe := &probe{header: http.Header{}}
				h.ServeHTTP(probe, r)
				switch probe.status {
				case http.StatusNotFound:
					WriteError(w, r, apperr.NotFound("the resource was not found"))
					return
				case http.StatusMethodNotAllowed:
					w.Header().Set("Allow", probe.header.Get("Allow"))
					WriteError(w, r, apperr.MethodNotAllowed("the method is not allowed"))
					return
				}
			}
		}
		// The mux gets r itself, so that Route sees the pattern it sets.
		mux.ServeHTTP(w, r)
	})
}

// probe takes the status and headers of a response and drops its body.
type probe struct {
	header http.Header
	status int
}

func (p *probe) Header() http.Header { return p.header }

func (p *probe) WriteHeader(status int) {
	if p.status == 0 {
		p.status = status
	}
}

func (p *probe) Write(b []byte) (int, error) {
	p.WriteHeader(http.StatusOK)
	return len(b), nil
}
