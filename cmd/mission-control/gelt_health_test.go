package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeltHealthConfigPathAndAuthority(t *testing.T) {
	path, err := geltHealthPath("synthetic-summary.json")
	if err != nil || !filepath.IsAbs(path) || !configuredGeltHealthPathValid(path) || configuredGeltHealthPathValid("relative.json") {
		t.Fatal("configured Gelt health path was not normalized and validated")
	}
	handler := geltHealthHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }), "", []string{"dashboard.example.ts.net:8443"})
	read := func(host string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "http://"+host+"/api/gelt-health", nil)
		r.RemoteAddr = "127.0.0.1:50000"
		r.Header.Set("X-Forwarded-Host", "dashboard.example.ts.net:8443")
		handler.ServeHTTP(w, r)
		return w
	}
	if w := read("127.0.0.1:8080"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"state":"disabled"`) {
		t.Fatal("loopback read unavailable")
	}
	if w := read("dashboard.example.ts.net:8443"); w.Code != http.StatusOK {
		t.Fatal("allowed private authority unavailable")
	}
	if w := read("unexpected.example.ts.net:8443"); w.Code != http.StatusForbidden {
		t.Fatal("unexpected authority allowed")
	}
}
