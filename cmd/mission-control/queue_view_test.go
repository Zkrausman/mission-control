package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mission-control/internal/dashboard"
	"mission-control/internal/geltfleet"
)

const queueFixture = `{"schema":"fleet.runtime_queue_view.v1","generated_at":"2026-12-21T12:00:00+00:00",
"mode":"queue-only","merge_queue_halted":true,"halt_reason":"RED_MAIN on Zkrausman/mission-control (abcdef0)",
"ready_unblocked_count":0,"actions":["private"],"tickets":["private"],"open_prs":[
{"repo":"Zkrausman/mission-control","pr":1234,"ci_green":false,"bot":"not_applicable","path_check":"no_linear_allowed_paths_contract","title":"private"},
{"repo":"Zkrausman/Gelt","pr":12,"ci_green":true,"bot":"clean","path_check":"protected_path:private"}]}`

func TestQueueView(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private")
	request := func(file, method, host string, code int, want string) {
		t.Helper()
		h := allowedHTTPAuthority(dashboard.WithQueueView(http.NotFoundHandler(), file), nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "http://"+host+"/api/queue-view", nil))
		if w.Code != code || !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("unexpected response for %s, status %d, wanted %s", method, w.Code, want)
		}
		if code == 200 && (w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Security-Policy") == "") {
			t.Fatal("missing response protections")
		}
	}
	const host = "127.0.0.1"
	request("", "GET", host, 200, `"state":"unset"`)
	request(path, "GET", host, 200, "unavailable")
	request(path, "GET", "invalid.example", 403, "")
	request(path, "POST", host, 405, "")
	check := func(data, want string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		request(path, "GET", host, 200, want)
	}
	for _, bad := range []string{
		"{", queueFixture + "{}",
		strings.Replace(queueFixture, "v1", "v2", 1),
		strings.Replace(queueFixture, "false", "null", 1),
		strings.Replace(queueFixture, "queue-only", "private", 1),
		strings.Replace(queueFixture, `"ready_unblocked_count":0`, `"ready_unblocked_count":-1`, 1),
	} {
		check(bad, "unavailable")
	}
	full := queueFixture + strings.Repeat(" ", geltfleet.MaxBytes-len(queueFixture))
	check(full+" ", "unavailable")
	check(full, `"path_check":"protected_path"`)
	check(strings.Replace(queueFixture, "RED_MAIN", "private", 1), "Reason unavailable")
	for _, mode := range []string{"dry-run", "queue-only", "routine"} {
		check(strings.Replace(queueFixture, "queue-only", mode, 1), mode)
	}
	if err := os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	request(path+".link", "GET", host, 200, "unavailable")
	request(filepath.Dir(path), "GET", host, 200, "unavailable")
}

// Check the embedded entry point even on Go-only hosts. The browser suite
// measures the rendered alert and badges at 390px.
func TestQueueViewMobileAssets(t *testing.T) {
	h := dashboard.NewHandler(dashboard.Snapshot{Version: dashboard.SchemaVersion})
	for url, markers := range map[string][]string{
		"/":                    {`id="queue-view"`, `src="/queue-view.js"`, `id="ticket-sequence"`},
		"/queue-view.js":       {`setAttribute("role", "alert")`, "Merge queue halted", "view.halt_reason", "#ticket-sequence", "pr.ci_green", "pr.bot", "pr.path_check"},
		"/fleet-dashboard.css": {".queue-row { display: flex; flex-wrap: wrap;", ".queue-row .fleet-chip { white-space: normal; max-width: 100%;"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		for _, marker := range markers {
			if !strings.Contains(w.Body.String(), marker) {
				t.Errorf("%s missing %q", url, marker)
			}
		}
	}
	if os.Getenv("MC_TEST_QUEUE_BROWSER") == "1" {
		cmd := exec.CommandContext(t.Context(), "node", "../../tests/fleet-dashboard-browser.cjs")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("390px browser acceptance: %v\n%s", err, out)
		}
	}
}
