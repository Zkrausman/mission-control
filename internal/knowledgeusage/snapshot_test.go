package knowledgeusage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var nowFixture = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

func fixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../../fixtures/knowledge-usage-demo.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func TestAggregateSnapshotAndFreshness(t *testing.T) {
	s, err := Decode(fixture(t), nowFixture)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Synthetic || len(s.Providers) != 2 || s.Freshness(nowFixture) != "fresh" {
		t.Fatal("fixture not decoded")
	}
	if total, ok := s.Providers[0].Searches.total(); !ok || total != 84 {
		t.Fatalf("total %d %v", total, ok)
	}
	if _, ok := s.Providers[1].Searches.total(); ok {
		t.Fatal("invented total from unknown mode")
	}
	if s.Providers[1].ObservedAt != nil || s.Providers[1].LatencyP95MS != nil {
		t.Fatal("invented timing")
	}
	if s.Freshness(nowFixture.Add(25*time.Hour)) != "stale" {
		t.Fatal("old window remained fresh")
	}
	if s.Freshness(s.Window.End.Add(-time.Minute)) != "unknown" {
		t.Fatal("future window called fresh")
	}
}
func TestStrictSchemaRejectsAmbiguousOrInconsistentInput(t *testing.T) {
	original := string(fixture(t))
	cases := map[string]string{
		"null synthetic marker":    strings.Replace(original, `"synthetic": true`, `"synthetic": null`, 1),
		"unknown field":            strings.Replace(original, `"slot": 1,`, `"slot": 1, "unexpected": "synthetic",`, 1),
		"duplicate field":          strings.Replace(original, `"slot": 1,`, `"slot": 1, "slot": 3,`, 1),
		"case alias":               strings.Replace(original, `"slot": 1,`, `"Slot": 1,`, 1),
		"duplicate provider":       strings.Replace(original, `"slot": 2`, `"slot": 1`, 1),
		"search bound":             strings.Replace(original, `"lexical": 24`, `"lexical": 1000000001`, 1),
		"negative count":           strings.Replace(original, `"lexical": 24`, `"lexical": -1`, 1),
		"partial partition":        strings.Replace(original, `"supported": 14`, `"supported": 15`, 1),
		"miss subset":              strings.Replace(original, `"reviewed_misses": 3`, `"reviewed_misses": 21`, 1),
		"reuse subset":             strings.Replace(original, `"reused_decision_groups": 6`, `"reused_decision_groups": 21`, 1),
		"latency zero samples":     strings.Replace(original, `"latency_samples": 80`, `"latency_samples": 0`, 1),
		"latency too many samples": strings.Replace(original, `"latency_samples": 80`, `"latency_samples": 85`, 1),
		"latency invalid":          strings.Replace(original, `"latency_p95_ms": 128.4`, `"latency_p95_ms": -1`, 1),
		"wrong schema":             strings.Replace(original, Schema, "knowledge-usage/v2", 1),
		"bad provider observation": strings.Replace(original, "2026-12-08T09:03:00Z", "2026-12-08T08:55:00Z", 1),
		"future generated":         strings.Replace(original, "2026-12-08T09:05:00Z", "2026-12-09T09:05:00Z", 1),
		"global overcount":         strings.Replace(strings.Replace(original, `"unique_decision_groups": 28`, `"unique_decision_groups": 36`, 1), `"supported": 18`, `"supported": 26`, 1),
		"trailing JSON":            original + "{}",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode([]byte(input), nowFixture); err == nil {
				t.Fatal("invalid input accepted")
			}
		})
	}
	if _, err := Decode(bytes.Repeat([]byte(" "), MaxBytes+1), nowFixture); err == nil {
		t.Fatal("overbound input accepted")
	}
}
func TestExplicitReadOnlyFileAndUnconfiguredViews(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "provided.json")
	if v := ReadView("", nowFixture); v.State != "disabled" || v.Snapshot != nil {
		t.Fatal("default not disabled")
	}
	if v := ReadView(path, nowFixture); v.State != "unavailable" || v.Snapshot != nil {
		t.Fatal("missing input not unknown")
	}
	data := fixture(t)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	v := ReadView(path, nowFixture)
	if v.State != "ready" || v.Snapshot == nil {
		t.Fatalf("read failed %+v", v)
	}
	body, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte(root)) || bytes.Contains(body, []byte("provided.json")) {
		t.Fatal("file identity escaped")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, after) {
		t.Fatal("read changed input")
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	v = ReadView(path, nowFixture)
	if v.State != "unavailable" || v.Snapshot != nil {
		t.Fatal("invalid replacement retained previous data")
	}
	if v := ReadView(root, nowFixture); v.State != "unavailable" {
		t.Fatal("directory accepted")
	}
}
