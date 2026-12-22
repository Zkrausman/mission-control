package deliveryevidence

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestEvidenceInputEdges(t *testing.T) {
	valid := string(document(""))
	padded := valid + strings.Repeat(" ", MaxBytes-len(valid))
	generated := func(at time.Time) string {
		return strings.Replace(valid, "2026-12-08T09:00:00Z", at.Format(time.RFC3339Nano), 1)
	}
	for _, tc := range []struct{ name, body, freshness string }{
		{"missing file", "", ""},
		{"empty file", "", ""},
		{"missing fields", "{}", ""},
		{"truncated", valid[:len(valid)-1], ""},
		{"trailing document", valid + valid, ""},
		{"at limit", padded, "fresh"},
		{"over limit", padded + " ", ""},
		{"invalid time", strings.Replace(valid, "09:00:00", "25:00:00", 1), ""},
		{"missing generation", strings.Replace(valid, `"generated_at":"2026-12-08T09:00:00Z",`, "", 1), ""},
		{"invalid window", strings.Replace(valid, "07:00:00", "08:00:00", 1), ""},
		{"before window end", generated(clock.Add(-3 * time.Hour)), ""},
		{"at skew limit", generated(clock.Add(5 * time.Minute)), "unknown"},
		{"over skew limit", generated(clock.Add(5*time.Minute + time.Nanosecond)), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.body)
			if tc.name != "missing file" {
				s, err := Decode(data, clock)
				if tc.freshness == "" {
					if err == nil || s != (Snapshot{}) {
						t.Fatal("expected decode error and no partial snapshot")
					}
				} else if err != nil || s.Freshness(clock) != tc.freshness {
					t.Fatalf("freshness=%s err=%v", s.Freshness(clock), err)
				}
			}
			if runtime.GOOS != "linux" {
				return
			} // Only Linux supports file input.
			path := filepath.Join(t.TempDir(), "evidence.json")
			if tc.name != "missing file" {
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			v := ReadView(path, clock)
			if tc.freshness == "" {
				if v.State != "unavailable" || v.Freshness != "unknown" || v.Snapshot != nil || v.Reason != "Configured delivery evidence input unavailable or invalid" {
					t.Fatalf("unexpected failure view: %+v", v)
				}
			} else if v.State != "ready" || v.Snapshot == nil || v.Freshness != tc.freshness || v.Reason != "" {
				t.Fatalf("unexpected evidence view: %+v", v)
			}
		})
	}
}
