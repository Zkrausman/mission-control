package dashboard_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf8"

	"mission-control/internal/dashboard"
	"mission-control/internal/geltfleet"
	"mission-control/internal/linearfeed"
)

const sample = `{"version":"1","projects":[{"id":"demo","name":"Fixture"}]}`
const replay = `{"Schema":"gelt.synthetic.replay.v1","Source":{"Mode":"replay"},"Fleet":[{"strategy_id":"x","mode":"replay","bar_ts":"2026-01-03T00:00:00Z","Bars":1,"Freshness":"current","Equity":"0","Drawdown":"0"}]}`

func FuzzOfflineSnapshot(f *testing.F) {
	for _, seed := range []string{sample, `{"version":`, sample + " {}", "\xff", `{"version":"1","linear":{"tickets":[]}}`} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 8192 {
			return
		}
		if _, err := dashboard.DecodeSnapshot(data); err == nil && (!json.Valid(data) || !utf8.Valid(data)) {
			t.Fatal("accepted malformed snapshot")
		}
	})
}

func TestOfflineSnapshotFiles(t *testing.T) {
	now := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, valid, text string
		limit             int
		accept            func(string) bool
	}{
		{"dashboard", sample, "Fixture", len(sample), func(path string) bool {
			_, err := dashboard.ReadSnapshots([]string{path}, int64(len(sample)))
			return err == nil
		}},
		{"fleet", replay, "x", geltfleet.MaxBytes, func(path string) bool { return geltfleet.Read(path, now).State == "ready" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "snapshot.json")
			write := func(data []byte) {
				t.Helper()
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			valid := []byte(tc.valid)
			write(valid)
			if !tc.accept(path) {
				t.Fatal("rejected control")
			}
			if err := os.Symlink(path, path+".link"); err != nil {
				t.Fatal(err)
			}
			if tc.accept(path + ".link") {
				t.Fatal("accepted final symlink")
			}
			for name, data := range map[string][]byte{
				"truncated": valid[:len(valid)-1],
				"utf8":      bytes.Replace(valid, []byte(tc.text), []byte{0xff}, 1),
				"oversized": append(bytes.Clone(valid), bytes.Repeat([]byte(" "), tc.limit+1-len(valid))...),
			} {
				write(data)
				if tc.accept(path) {
					t.Errorf("accepted %s", name)
				}
			}
		})
	}
}

type fixtureTransport []byte

func (body fixtureTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
}

func TestOfflineLinearResponses(t *testing.T) {
	// Refresh uses the default transport. Keep this test serial and entirely in memory.
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	good, err := os.ReadFile("../linearfeed/testdata/issues.json")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	for name, body := range map[string][]byte{
		"control": good, "malformed": []byte(`{"data":`), "invalid encoding": append(bytes.Clone(good), 0xff),
		"over limit": append(bytes.Clone(good), bytes.Repeat([]byte(" "), (1<<20)+1-len(good))...),
	} {
		http.DefaultTransport = fixtureTransport(body)
		got, err := linearfeed.Refresh(t.Context(), dashboard.Snapshot{Version: "1"}, "fixture-only", now, 1<<20)
		if err != nil || got.Linear == nil {
			t.Fatalf("%s: missing projection: %v", name, err)
		}
		if name == "control" {
			if !got.Linear.Complete || got.Linear.Status != "ok" || len(got.Linear.Tickets) == 0 {
				t.Fatal("control failed")
			}
		} else if got.Linear.Complete || got.Linear.Status != "stale" || len(got.Linear.Tickets) != 0 {
			t.Errorf("%s: expected stale empty projection", name)
		}
	}
}
