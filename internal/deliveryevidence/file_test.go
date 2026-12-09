//go:build linux

package deliveryevidence

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplicitFileReadAndReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "delivery.json")
	if v := ReadView("", clock); v.State != "disabled" || v.Snapshot != nil {
		t.Fatal("not disabled by default")
	}
	if v := ReadView(path, clock); v.State != "unavailable" || v.Snapshot != nil {
		t.Fatal("missing must be unavailable")
	}
	replace := func(data []byte) {
		t.Helper()
		tmp := filepath.Join(dir, "next.json")
		if err := os.WriteFile(tmp, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, path); err != nil {
			t.Fatal(err)
		}
	}
	replace(fixture(t))
	v := ReadView(path, clock)
	if v.State != "ready" || v.Snapshot == nil || v.Freshness != "fresh" {
		t.Fatal("valid file not read")
	}
	raw, err := json.Marshal(v)
	if err != nil || strings.Contains(string(raw), path) {
		t.Fatal("typed output contains configured path")
	}
	replace([]byte(`{"invalid":"synthetic sentinel"}`))
	v = ReadView(path, clock)
	raw, _ = json.Marshal(v)
	if v.State != "unavailable" || v.Snapshot != nil || strings.Contains(string(raw), "synthetic sentinel") || strings.Contains(string(raw), path) {
		t.Fatal("invalid replacement not safely withheld")
	}
	replace(fixture(t))
	if ReadView(path, clock).State != "ready" {
		t.Fatal("valid replacement did not recover")
	}
	if ReadView(dir, clock).State != "unavailable" {
		t.Fatal("directory should be unavailable")
	}
	replace(make([]byte, MaxBytes+1))
	if ReadView(path, clock).State != "unavailable" {
		t.Fatal("oversized document accepted")
	}
}
