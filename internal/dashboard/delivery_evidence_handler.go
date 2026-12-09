package dashboard

import (
	"encoding/json"
	"mission-control/internal/deliveryevidence"
	"net/http"
)

// WithDeliveryEvidenceReadOnly extends an existing handler at a fixed path.
// The existing loopback/exact-authority guard remains outside this handler.
func WithDeliveryEvidenceReadOnly(next http.Handler, read func() deliveryevidence.View) http.Handler {
	endpoint := http.NewServeMux()
	endpoint.HandleFunc("GET /api/delivery-evidence", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodHead {
			return
		}
		_ = json.NewEncoder(w).Encode(read())
	})
	protected := securityHeaders(endpoint)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/delivery-evidence" {
			protected.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
