package httptransport

import (
	"net/http"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

// perIP limits each client address to perMin requests per minute, in the bucket
// that key names. It runs before the body is read, so that invalid requests
// count too. Like every rate limit it fails open.
func perIP(l ratelimit.Allower, key func(ip string) string, perMin int) func(http.Handler) http.Handler {
	rule := ratelimit.Rule{Rate: perMin, Per: time.Minute}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			res := l.Allow(r.Context(), key(httpx.ClientIP(r)), rule)
			ratelimit.SetHeaders(w.Header(), res)
			if !res.Allowed {
				httpx.WriteError(w, r, apperr.RateLimited("too many requests"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
