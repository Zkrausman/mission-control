package dashboard

import (
	"encoding/json"
	"net/http"

	"mission-control/internal/gelthealth"
)

// WithGeltHealthReadOnly adds one fixed no-store summary endpoint. The caller
// keeps the existing loopback/exact-authority guard outside this handler.
func WithGeltHealthReadOnly(next http.Handler, read func() gelthealth.View) http.Handler {
	endpoint := http.NewServeMux()
	endpoint.HandleFunc("GET /api/gelt-health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodHead {
			return
		}
		_ = json.NewEncoder(w).Encode(read())
	})
	protected := securityHeaders(endpoint)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/gelt-health" {
			protected.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
