package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProxyAuthorityFlagValidation(t *testing.T) {
	var flags proxyAuthorityFlags
	for _, valid := range []string{"mission-control.example.ts.net:8443", "another.example.test:9443"} {
		if err := flags.Set(valid); err != nil {
			t.Fatalf("valid authority %q: %v", valid, err)
		}
	}
	for _, invalid := range []string{"mission-control.example.ts.net:8443", "*.example.ts.net:8443", "https://example.test:8443", "example.test", "example.test:", "example.test:0", "example.test:65536", "example.test:08443", "Example.test:8443", "example.test.:8443", "-bad.example.test:8443", "bad-.test:8443", "example..test:8443", "127.0.0.1:8443", "[::1]:8443", "localhost:8443", "example.test:8443/path", "user@example.test:8443", "example.test:8443 ", "example.123:8443"} {
		if err := flags.Set(invalid); err == nil {
			t.Errorf("accepted invalid or duplicate authority %q", invalid)
		}
	}
	for _, valid := range []string{"one.example.test:8443", "two.example.test:8443", "three.example.test:8443"} {
		if err := flags.Set(valid); err != nil {
			t.Fatal(err)
		}
	}
	if err := flags.Set("four.example.test:8443"); err == nil {
		t.Fatal("accepted more than five authorities")
	}
}

func TestExactProxyAuthorityAndDefaultLoopback(t *testing.T) {
	const proxy = "mission-control.example.ts.net:8443"
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := allowedHTTPAuthority(next, []string{proxy})
	for _, test := range []struct {
		host, remote string
		enabled      bool
		want         int
	}{
		{proxy, "127.0.0.1:34567", true, 200},
		{proxy, "[::1]:34567", true, 200},
		{proxy, "127.0.0.1:34567", false, 403},
		{proxy, "192.0.2.10:34567", true, 403},
		{"mission-control.example.ts.net:8444", "127.0.0.1:34567", true, 403},
		{"mission-control.example.ts.net", "127.0.0.1:34567", true, 403},
		{"other.example.ts.net:8443", "127.0.0.1:34567", true, 403},
		{"Mission-Control.example.ts.net:8443", "127.0.0.1:34567", true, 403},
		{"mission-control.example.ts.net.:8443", "127.0.0.1:34567", true, 403},
		{"127.0.0.1", "127.0.0.1:34567", false, 200},
		{"127.0.0.1:8080", "127.0.0.1:34567", true, 200},
		{"[::1]", "[::1]:34567", false, 200},
		{"[::1]:8080", "[::1]:34567", true, 200},
		{"127.0.0.1:", "127.0.0.1:34567", true, 403},
		{"127.0.0.1:abc", "127.0.0.1:34567", true, 403},
		{"127.0.0.1:0", "127.0.0.1:34567", true, 403},
		{"[127.0.0.1]:8080", "127.0.0.1:34567", true, 403},
		{"::1", "[::1]:34567", true, 403},
		{"", "127.0.0.1:34567", true, 403},
	} {
		use := handler
		if !test.enabled {
			use = loopbackHostOnly(next)
		}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = test.host
		req.RemoteAddr = test.remote
		// The presence of forwarded metadata must not alter authority checks.
		req.Header.Set("X-Forwarded-Host", proxy)
		req.Header.Set("Forwarded", "host="+proxy)
		req.Header.Set("X-Forwarded-For", "127.0.0.1")
		rec := httptest.NewRecorder()
		use.ServeHTTP(rec, req)
		if rec.Code != test.want {
			t.Errorf("host %q remote %q enabled=%v: got %d want %d", test.host, test.remote, test.enabled, rec.Code, test.want)
		}
	}
}
