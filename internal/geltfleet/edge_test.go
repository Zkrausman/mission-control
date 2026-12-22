//go:build unix

package geltfleet

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestFleetReadFileEdges(t *testing.T) {
	now := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	full := forward + strings.Repeat(" ", MaxBytes-len(forward))
	for _, tc := range []struct{ name, data, state string }{
		{"at byte cap", full, "ready"},
		{"over byte cap", full + " ", "invalid"},
		{"symlink", forward, "invalid"},
		{"fifo", "", "invalid"},
		{"missing", "", "disconnected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "fleet.json")
			switch tc.name {
			case "missing":
			case "fifo":
				if err := syscall.Mkfifo(path, 0600); err != nil {
					t.Fatal(err)
				}
			default:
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
			// An empty FIFO must fail at the file boundary, not as malformed JSON.
			if tc.state == "invalid" {
				if data, err := ReadBounded(path); err != os.ErrInvalid || data != nil {
					t.Fatalf("expected file refusal, got %d bytes and %v", len(data), err)
				}
			}
			got := Read(path, now)
			if got.State != tc.state {
				t.Fatalf("state %q, want %q", got.State, tc.state)
			}
			if tc.state != "ready" && (got.Mode != "" || got.Age != "" || got.Equity != "" || len(got.Counts) != 0) {
				t.Fatalf("unexpected projection: %+v", got)
			}
		})
	}
}

func TestFleetReadClockEdges(t *testing.T) {
	now := time.Date(2026, 1, 4, 12, 0, 0, 0, time.UTC)
	const expected = "2026-01-03T00:00:00Z"
	const bar = "2026-01-02T00:00:00Z"
	current := strings.Replace(forward, `"Freshness":"gap"`, `"Freshness":"current"`, 1)
	for _, tc := range []struct {
		name, expectedAt, barAt, state, age string
		stale                               bool
	}{
		{"yesterday UTC boundary", expected, expected, "ready", "1d 12h", false},
		{"before UTC boundary", expected, "2026-01-02T23:59:59Z", "ready", "1d 12h", true},
		{"old despite current label", expected, bar, "ready", "2d 12h", true},
		{"future expected", "2026-01-04T12:00:01Z", expected, "invalid", "", false},
		{"future observation", expected, "2026-01-04T12:00:01Z", "invalid", "", false},
		{"bar after expected", expected, "2026-01-03T01:00:00Z", "invalid", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := strings.NewReplacer(expected, tc.expectedAt, bar, tc.barAt).Replace(current)
			path := filepath.Join(t.TempDir(), "fleet.json")
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			got := Read(path, now)
			if got.State != tc.state || got.Stale != tc.stale || got.Age != tc.age {
				t.Fatalf("unexpected clock projection: %+v", got)
			}
		})
	}
}
