package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mission-control/internal/geltfleet"
)

func TestGeltFleetOptional(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private")
	test := func(file, method, url string, status int, want string) {
		t.Helper()
		h := geltFleetHandler(http.NotFoundHandler(), file, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, url, nil))
		if w.Code != status || !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("%d %q", w.Code, w.Body.String())
		}
		if status == 200 && (w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Security-Policy") == "") {
			t.Fatal("missing protection")
		}
	}
	const url = "http://127.0.0.1/api/gelt-fleet"
	test("", "GET", url, 200, "disconnected")
	test(path, "GET", url, 200, "disconnected")
	test(path, "GET", "http://example.invalid/api/gelt-fleet", 403, "")
	test(path, "POST", url, 405, "")
	test(path, "GET", url+"-other", 404, "")
	for _, s := range []string{"{private", strings.Repeat(" ", geltfleet.MaxBytes+1)} {
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		test(path, "GET", url, 200, "invalid")
	}
	valid := `{"Schema":"gelt.synthetic.replay.v1","SyntheticContractOnly":true,"Lifecycle":{"schema":"gelt.synthetic.lifecycle.v1","strategies":[{"strategy_id":"private","stage":"shadow"}]}}`
	if err := os.WriteFile(path, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	test(path, "GET", url, 200, "ready")
	if err := os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	test(path+".link", "GET", url, 200, "invalid")
	test(filepath.Dir(path), "GET", url, 200, "invalid")
}
