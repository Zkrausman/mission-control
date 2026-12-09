package deliveryevidence

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

var clock = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../fixtures/delivery-evidence-demo.json")
	if err != nil {
		t.Fatal("synthetic fixture unavailable")
	}
	return b
}
func TestSyntheticFixtureAndNullableCoverage(t *testing.T) {
	s, err := Decode(fixture(t), clock)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Synthetic || s.Freshness(clock) != "fresh" {
		t.Fatal("synthetic or fresh state lost")
	}
	if s.Work == nil || *s.Work.Elapsed.Samples != 5 || *s.Work.Elapsed.TotalMS != 5400000 {
		t.Fatal("measured time lost")
	}
	if s.Responses == nil || s.Responses.ReceiptOnlyResponses == nil || *s.Responses.ReceiptOnlyResponses != 0 {
		t.Fatal("measured zero lost")
	}
	if s.TokenUsage.Total.TotalTokens != nil || *s.TokenUsage.Total.Samples != 0 {
		t.Fatal("unknown direct token total inferred")
	}
	if *s.TokenUsage.Input.TotalTokens != 7200 || *s.TokenUsage.Output.TotalTokens != 1800 {
		t.Fatal("reported token data lost")
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Decode(b, clock); err != nil {
		t.Fatal("typed output did not round trip")
	}
}

const header = `"schema":"delivery-evidence/v1","generated_at":"2026-12-08T09:00:00Z","window":{"start":"2026-12-08T07:00:00Z","end":"2026-12-08T08:00:00Z"}`

func document(extra string) []byte {
	if extra == "" {
		return []byte("{" + header + "}")
	}
	return []byte("{" + header + "," + extra + "}")
}
func TestUnknownAndMeasuredZero(t *testing.T) {
	s, err := Decode(document(""), clock)
	if err != nil || s.Work != nil || s.TokenUsage != nil {
		t.Fatal("absent groups should remain unknown")
	}
	s, err = Decode(document(`"work":{"observed_items":0,"stalled_items":null},"token_usage":{"observed_invocations":1,"input":{"samples":1,"total_tokens":0},"output":null}`), clock)
	if err != nil {
		t.Fatal(err)
	}
	if *s.Work.ObservedItems != 0 || s.Work.StalledItems != nil || *s.TokenUsage.Input.TotalTokens != 0 || s.TokenUsage.Output != nil {
		t.Fatal("zero and unknown conflated")
	}
}
func TestRejectInconsistentCoverage(t *testing.T) {
	for _, extra := range []string{
		`"work":{"observed_items":1,"completed_items":2}`,
		`"work":{"observed_items":1,"stalled_items":2}`,
		`"work":{"observed_items":1,"elapsed":{"samples":2}}`,
		`"work":{"completed_items":1,"elapsed":{"samples":2}}`,
		`"work":{"elapsed":{"samples":1,"total_ms":3600001}}`,
		`"work":{"elapsed":{"samples":0,"total_ms":0}}`,
		`"work":{"elapsed":{"total_ms":1}}`,
		`"milestones":{"observed":2,"completed":3}`,
		`"verification":{"observed_checks":2,"completed_checks":3}`,
		`"verification":{"observed_checks":2,"unchanged_head_repeat_checks":3}`,
		`"verification":{"repeat_eligible_checks":2,"unchanged_head_repeat_checks":3}`,
		`"verification":{"completed_checks":1,"duration":{"samples":2}}`,
		`"responses":{"observed_responses":1,"receipt_only_responses":2}`,
		`"responses":{"assessed_responses":1,"receipt_only_responses":2}`,
		`"token_usage":{"observed_invocations":1,"total":{"samples":2,"total_tokens":17}}`,
		`"token_usage":{"input":{"samples":0,"total_tokens":0}}`,
		`"token_usage":{"input":{"samples":1,"total_tokens":9007199254740992}}`,
		`"work":{"observed_items":1000001}`,
		`"work":{"observed_items":-1}`,
		`"work":{"observed_items":1.5}`,
	} {
		if _, err := Decode(document(extra), clock); err == nil {
			t.Errorf("accepted inconsistent synthetic case %s", extra)
		}
	}
}
func TestNoPrivateOrAmbiguousMembers(t *testing.T) {
	for _, extra := range []string{
		`"work":{"observed_items":1,"observed_items":0}`,
		`"work":{"observed_items":1,"OBSERVED_ITEMS":0}`,
		`"work":{"slot":1}`,
		`"work":{"observed_items":"1"}`,
		`"work":{"observed_items":[]}`,
		`"work":{"completed":1}`, // known field, wrong context
		`"response_text":"synthetic private sentinel"`,
		`"work":{"path":"synthetic private sentinel"}`,
		`"synthetic":null`,
		`"synthetic":1`,
	} {
		_, err := Decode(document(extra), clock)
		if err == nil || strings.Contains(err.Error(), "synthetic private sentinel") {
			t.Fatalf("accepted or echoed unexpected member: %s", extra)
		}
	}
	for _, data := range [][]byte{append(document(""), []byte("{}")...), make([]byte, MaxBytes+1), {0xff}, []byte("[]"), []byte("null")} {
		if _, err := Decode(data, clock); err == nil {
			t.Fatal("accepted ambiguous or oversized input")
		}
	}
}
func TestFreshnessAndWindowBounds(t *testing.T) {
	s, err := Decode(document(""), clock)
	if err != nil {
		t.Fatal(err)
	}
	if s.Freshness(clock.Add(23*time.Hour)) != "stale" || s.Freshness(clock.Add(-2*time.Hour)) != "unknown" {
		t.Fatal("freshness based on export or future data")
	}
	s.GeneratedAt = clock.Add(2 * time.Minute)
	if err := s.Validate(clock); err != nil || s.Freshness(clock) != "unknown" {
		t.Fatal("small future skew should remain unknown")
	}
	s.GeneratedAt = clock.Add(6 * time.Minute)
	if err := s.Validate(clock); err == nil {
		t.Fatal("accepted far-future export")
	}
	s.GeneratedAt = clock
	s.Window.Start = s.Window.End.Add(-MaxWindow - time.Second)
	if err := s.Validate(clock); err == nil {
		t.Fatal("accepted excessive window")
	}
	s.Window.Start = s.Window.End
	if err := s.Validate(clock); err == nil {
		t.Fatal("accepted empty window")
	}
}
