package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeliveryEvidenceConfigAndAuthority(t *testing.T) {
	p, err := deliveryEvidencePath("synthetic-aggregate.json")
	if err != nil || !filepath.IsAbs(p) || !configuredDeliveryEvidencePathValid(p) || configuredDeliveryEvidencePathValid("relative.json") {
		t.Fatal("configured path normalization failed")
	}
	h := deliveryEvidenceHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }), "", []string{"dashboard.example.ts.net:8443"})
	read := func(host string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://"+host+"/api/delivery-evidence", nil)
		r.RemoteAddr = "127.0.0.1:50000"
		h.ServeHTTP(w, r)
		return w
	}
	if w := read("127.0.0.1:8080"); w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"disabled"`) {
		t.Fatal("loopback read unavailable")
	}
	if w := read("dashboard.example.ts.net:8443"); w.Code != 200 {
		t.Fatal("allowed private authority unavailable")
	}
	if w := read("unexpected.example.ts.net:8443"); w.Code == 200 {
		t.Fatal("unexpected authority allowed")
	}
}
