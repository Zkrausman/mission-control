package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCoordinationReadPreservesHTTPAuthority(t *testing.T) {
	root := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	handler := managedCoordinationHandler(http.NotFoundHandler(), root, []string{"dashboard.example:8443"})
	for _, item := range []struct {
		host, peer string
		want       int
	}{
		{"127.0.0.1:8080", "127.0.0.1:1234", 200},
		{"dashboard.example:8443", "127.0.0.1:1234", 200},
		{"other.example:8443", "127.0.0.1:1234", 403},
		{"dashboard.example:8443", "192.0.2.1:1234", 403},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/coordination", nil)
		req.Host = item.host
		req.RemoteAddr = item.peer
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != item.want {
			t.Fatalf("authority result %d; want %d", rec.Code, item.want)
		}
	}
}
