package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFleetDashboardEntryPoint(t *testing.T) {
	handler := NewHandler(Snapshot{Version: SchemaVersion})
	for _, tc := range []struct {
		path string
		want string
	}{
		{"/", `role="tablist"`},
		{"/fleet-dashboard-model.js", "MissionFleet"},
		{"/fleet-dashboard.js", "MissionDashboardNavigation"},
		{"/fleet-dashboard.css", "#070c09"},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), tc.want) {
			t.Errorf("GET %s: status %d or expected content missing", tc.path, response.Code)
		}
	}
	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	var body map[string]string
	if health.Code != http.StatusOK || json.Unmarshal(health.Body.Bytes(), &body) != nil || body["status"] != "available" {
		t.Errorf("GET /api/health: status %d or invalid response", health.Code)
	}
}
