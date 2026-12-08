package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireLoopback(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8080", "[::1]:8080"} {
		if err := requireLoopback(addr); err != nil {
			t.Errorf("requireLoopback(%q): %v", addr, err)
		}
	}
	for _, addr := range []string{"0.0.0.0:8080", "192.0.2.10:8080", "localhost:8080", "not-an-address"} {
		if err := requireLoopback(addr); err == nil {
			t.Errorf("requireLoopback(%q) accepted non-loopback address", addr)
		}
	}
}

func TestLoopbackHTTPAuthority(t *testing.T) {
	handler := loopbackHostOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	for _, test := range []struct {
		host string
		want int
	}{{"127.0.0.1:8080", 200}, {"[::1]:8080", 200}, {"example.invalid", 403}, {"localhost:8080", 403}} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = test.host
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != test.want {
			t.Fatalf("%s: got %d want %d", test.host, rec.Code, test.want)
		}
	}
}
