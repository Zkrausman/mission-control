package gelthealth

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var healthNow = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

func fixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../../fixtures/gelt-health-demo.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDecodeSanitizedSummaryAndFreshness(t *testing.T) {
	snapshot, err := Decode(fixture(t), healthNow)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Synthetic || snapshot.Journal.Observations == nil || *snapshot.Journal.Observations != 3 ||
		snapshot.Journal.Entries == nil || *snapshot.Journal.Entries != 0 || snapshot.Freshness(healthNow) != "fresh" {
		t.Fatal("summary or measured zero was not preserved")
	}
	if snapshot.Freshness(healthNow.Add(25*time.Hour)) != "stale" {
		t.Fatal("old export remained fresh")
	}
	if snapshot.Freshness(snapshot.GeneratedAt.Add(-time.Minute)) != "unknown" {
		t.Fatal("future export was treated as fresh")
	}
	oldControl := snapshot
	old := healthNow.Add(-StaleAfter - time.Minute)
	oldControl.Control.ObservedAt = &old
	if oldControl.Freshness(healthNow) != "stale" {
		t.Fatal("fresh export concealed a stale control observation")
	}
}

func TestControlProvenanceRequiresCallerSuppliedOrigin(t *testing.T) {
	original := string(fixture(t))
	callerSupplied := original
	if !strings.Contains(callerSupplied, `"caller_supplied_recorded_local_control"`) {
		t.Fatal("fixture control provenance was not found")
	}
	if _, err := Decode([]byte(callerSupplied), healthNow); err != nil {
		t.Fatalf("caller-supplied control provenance rejected: %v", err)
	}
	legacyClaim := strings.Replace(
		callerSupplied,
		`"caller_supplied_recorded_local_control"`,
		`"recorded_local_control"`,
		1,
	)
	if _, err := Decode([]byte(legacyClaim), healthNow); err == nil {
		t.Fatal("control provenance omitted caller-supplied origin")
	}
}

func TestStrictSchemaRejectsPrivateFieldsAndInconsistentCounts(t *testing.T) {
	original := string(fixture(t))
	cases := map[string]string{
		"identifier":       strings.Replace(original, `"entries": 0`, `"entries": 0, "id": "private-row"`, 1),
		"position":         strings.Replace(original, `"entries": 0`, `"entries": 0, "position": "private-position"`, 1),
		"pnl":              strings.Replace(original, `"entries": 0`, `"entries": 0, "pnl_usd": 100`, 1),
		"raw journal":      strings.Replace(original, `"entries": 0`, `"entries": 0, "raw_journal": []`, 1),
		"duplicate member": strings.Replace(original, `"state": "available"`, `"state": "available", "state": "missing"`, 1),
		"provenance":       strings.Replace(original, journalProvenance, "operator-supplied", 1),
		"overcount":        strings.Replace(original, `"risk_within_limits": 3`, `"risk_within_limits": 4`, 1),
		"future export":    strings.Replace(original, "2026-12-09T09:05:00Z", "2026-12-09T10:06:00Z", 1),
		"mis-cased member": strings.Replace(original, `"entries": 0`, `"Entries": 0`, 1),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode([]byte(input), healthNow); err == nil {
				t.Fatal("invalid input accepted")
			}
		})
	}
	if _, err := Decode(bytes.Repeat([]byte(" "), MaxBytes+1), healthNow); err == nil {
		t.Fatal("overbound input accepted")
	}
	deep := []byte(strings.Repeat("[", 9) + "0" + strings.Repeat("]", 9))
	if _, err := Decode(deep, healthNow); err == nil {
		t.Fatal("over-nested input accepted")
	}
}

func TestUnavailableSourcesKeepCountsUnknown(t *testing.T) {
	input := strings.Replace(string(fixture(t)), `"state": "available",
    "observed_at": "2026-12-09T09:04:00Z",
    "initialized": true,
    "breaker": "clear",
    "lockout": "clear",
    "reconciliation": "clear",
    "consistent": true`, `"state": "unavailable",
    "breaker": "unknown",
    "lockout": "unknown",
    "reconciliation": "unknown"`, 1)
	input = strings.Replace(input, `"state": "available",
    "observed_at": "2026-12-09T09:03:00Z",
    "entries": 0,
    "observations": 3,
    "risk_within_limits": 3,
    "risk_limit_exceeded": 0,
    "risk_unavailable": 0,
    "breaker_clear": 3,
    "breaker_halted": 0,
    "breaker_unavailable": 0`, `"state": "missing"`, 1)
	snapshot, err := Decode([]byte(input), healthNow)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Control.ObservedAt != nil || snapshot.Control.Initialized != nil || snapshot.Journal.Observations != nil || snapshot.Journal.Entries != nil {
		t.Fatal("unavailable values were converted into data")
	}
}

func TestExplicitReadOnlyFileAndGenericUnavailableView(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "summary.json")
	if view := ReadView("", healthNow); view.State != "disabled" || view.Snapshot != nil {
		t.Fatal("input should be disabled by default")
	}
	if view := ReadView(path, healthNow); view.State != "unavailable" || view.Snapshot != nil {
		t.Fatal("missing input should be unavailable")
	}
	data := fixture(t)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	view := ReadView(path, healthNow)
	if view.State != "ready" || view.Snapshot == nil {
		t.Fatalf("read failed: %+v", view)
	}
	body, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte(root)) || bytes.Contains(body, []byte("summary.json")) || bytes.Contains(body, []byte("pnl")) || bytes.Contains(body, []byte("position")) {
		t.Fatal("private identity escaped the typed view")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, after) {
		t.Fatal("read changed the source file")
	}
	if view := ReadView(root, healthNow); view.State != "unavailable" {
		t.Fatal("directory accepted as a health summary")
	}
	link := filepath.Join(t.TempDir(), "summary-link.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatalf("symlink unavailable: %v", err)
	}
	if view := ReadView(link, healthNow); view.State != "unavailable" {
		t.Fatal("symlink accepted as a health summary")
	}
}
