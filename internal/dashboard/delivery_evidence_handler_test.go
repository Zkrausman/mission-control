package dashboard

import (
	"mission-control/internal/deliveryevidence"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDeliveryEvidenceEndpointReadOnlyAndNoStore(t *testing.T) {
	reads := 0
	h := WithDeliveryEvidenceReadOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }), func() deliveryevidence.View { reads++; return deliveryevidence.ReadView("", time.Now()) })
	request := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}
	w := request("GET", "/api/delivery-evidence")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"disabled"`) || strings.Contains(w.Body.String(), `"snapshot"`) || w.Header().Get("Cache-Control") != "no-store" || reads != 1 {
		t.Fatal("unexpected delivery evidence read")
	}
	if w := request("HEAD", "/api/delivery-evidence"); w.Code != 200 || w.Body.Len() != 0 || reads != 1 {
		t.Fatal("HEAD should not sample")
	}
	if w := request("POST", "/api/delivery-evidence"); w.Code != 405 || reads != 1 {
		t.Fatal("unexpected non-read behavior")
	}
	if w := request("GET", "/api/view"); w.Code != 204 || reads != 1 {
		t.Fatal("other endpoints changed")
	}
}
