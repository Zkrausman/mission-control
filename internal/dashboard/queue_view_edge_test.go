//go:build unix

package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"mission-control/internal/geltfleet"
)

func queueEdgeResponse(t *testing.T, path string) map[string]any {
	t.Helper()
	w := httptest.NewRecorder()
	WithQueueView(http.NotFoundHandler(), path).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/queue-view", nil))
	var body map[string]any
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &body) != nil || body == nil {
		t.Fatalf("expected uncached queue JSON, HTTP %d", w.Code)
	}
	return body
}

func TestQueueViewEdges(t *testing.T) {
	const reason = "RED_MAIN on Zkrausman/mission-control (abcdef0)"
	const fixture = `{"schema":"fleet.runtime_queue_view.v1","generated_at":"STAMP","mode":"queue-only","merge_queue_halted":true,"halt_reason":"RED_MAIN on Zkrausman/mission-control (abcdef0)","ready_unblocked_count":0,"open_prs":[]}`
	current := strings.Replace(fixture, "STAMP", time.Now().UTC().Truncate(time.Second).Format(time.RFC3339), 1)
	full := current + strings.Repeat(" ", geltfleet.MaxBytes-len(current))
	for _, tc := range []struct {
		name, data          string
		unavailable, halted bool
		wantReason          string
	}{
		{"at byte cap", full, false, true, reason},
		{"over byte cap", full + " ", true, false, ""},
		{"symlink", current, true, false, ""},
		{"fifo", "", true, false, ""},
		{"zero timestamp", strings.Replace(fixture, "STAMP", "0001-01-01T00:00:00Z", 1), true, false, ""},
		{"missing timestamp", strings.Replace(fixture, `"generated_at":"STAMP",`, "", 1), true, false, ""},
		{"missing halt flag", strings.Replace(current, `"merge_queue_halted":true,`, "", 1), true, false, ""},
		{"unknown reason", strings.Replace(current, reason, "Synthetic note", 1), false, true, "Reason unavailable"},
		{"resumed", strings.Replace(current, `"merge_queue_halted":true`, `"merge_queue_halted":false`, 1), false, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "queue.json")
			if tc.name == "fifo" {
				if err := syscall.Mkfifo(path, 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
					t.Fatal(err)
				}
				if tc.name == "symlink" {
					if err := os.Symlink(path, path+".link"); err != nil {
						t.Fatal(err)
					}
					path += ".link"
				}
			}
			got := queueEdgeResponse(t, path)
			if tc.unavailable {
				if len(got) != 1 || got["state"] != "unavailable" {
					t.Fatalf("expected unavailable only, got %v", got)
				}
				return
			}
			if got["schema"] != "fleet.runtime_queue_view.v1" || got["merge_queue_halted"] != tc.halted || got["halt_reason"] != tc.wantReason {
				t.Fatalf("incorrect banner JSON: %v", got)
			}
		})
	}
}

func TestQueueViewObservationTime(t *testing.T) {
	// The current wire contract supplies a timestamp but has no age classifier.
	// Ensure old/skewed observations are never restamped or labelled fresh.
	for _, stamp := range []string{"2000-01-01T00:00:00Z", "2100-01-01T00:00:00Z"} {
		t.Run(stamp, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "queue.json")
			data := `{"schema":"fleet.runtime_queue_view.v1","generated_at":"` + stamp + `","mode":"dry-run","merge_queue_halted":false,"halt_reason":"","ready_unblocked_count":0,"open_prs":[]}`
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			got := queueEdgeResponse(t, path)
			if len(got) == 1 && (got["state"] == "unavailable" || got["state"] == "unknown" || got["state"] == "stale") {
				return
			}
			// Characterize the v1 gap explicitly. A timestamp-only response must
			// preserve the entire supplied projection without adding a fresh claim.
			var original map[string]any
			if err := json.Unmarshal([]byte(data), &original); err != nil {
				t.Fatal(err)
			}
			if reflect.DeepEqual(got, original) {
				t.Logf("queue contract gap: generated_at=%s returned unchanged without explicit stale/unknown state", stamp)
				return
			}
			if got["generated_at"] != stamp || got["fresh"] == true || got["stale"] == false {
				t.Fatalf("misleading queue clock: %v", got)
			}
			classified := got["stale"] == true
			for _, field := range []string{"state", "freshness"} {
				if v, ok := got[field]; ok {
					if v != "stale" && v != "unknown" {
						t.Fatalf("unexpected %s for skewed snapshot: %v", field, v)
					}
					classified = true
				}
			}
			if !classified {
				t.Fatalf("unclassified queue response changed: %v", got)
			}
		})
	}
}
