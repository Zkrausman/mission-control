// Package deliveryevidence validates optional, pre-aggregated local
// delivery observations. It neither collects evidence nor runs a workflow.
package deliveryevidence

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"
	"unicode/utf8"
)

const (
	Schema            = "delivery-evidence/v1"
	MaxBytes          = 16 << 10
	MaxWindow         = 31 * 24 * time.Hour
	MaxCount   uint64 = 1_000_000
	MaxTotal   uint64 = 9_007_199_254_740_991 // exact browser integer
	StaleAfter        = 24 * time.Hour
)

type Window struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Duration contains only observed complete intervals, never estimated work.
// A reported zero requires at least one measured sample.
type Duration struct {
	Samples *uint64 `json:"samples"`
	TotalMS *uint64 `json:"total_ms"`
}
type Tokens struct {
	Samples     *uint64 `json:"samples"`
	TotalTokens *uint64 `json:"total_tokens"`
}
type Work struct {
	ObservedItems  *uint64   `json:"observed_items"`
	CompletedItems *uint64   `json:"completed_items"`
	StalledItems   *uint64   `json:"stalled_items"`
	Elapsed        *Duration `json:"elapsed"`
}
type Milestones struct {
	Observed  *uint64 `json:"observed"`
	Completed *uint64 `json:"completed"`
}
type Verification struct {
	ObservedChecks            *uint64   `json:"observed_checks"`
	CompletedChecks           *uint64   `json:"completed_checks"`
	RepeatEligibleChecks      *uint64   `json:"repeat_eligible_checks"`
	UnchangedHeadRepeatChecks *uint64   `json:"unchanged_head_repeat_checks"`
	Duration                  *Duration `json:"duration"`
}
type Responses struct {
	ObservedResponses    *uint64 `json:"observed_responses"`
	AssessedResponses    *uint64 `json:"assessed_responses"`
	ReceiptOnlyResponses *uint64 `json:"receipt_only_responses"`
}
type TokenUsage struct {
	ObservedInvocations *uint64 `json:"observed_invocations"`
	Input               *Tokens `json:"input"`
	Output              *Tokens `json:"output"`
	Total               *Tokens `json:"total"`
}
type Snapshot struct {
	Schema       string        `json:"schema"`
	Synthetic    bool          `json:"synthetic,omitempty"`
	GeneratedAt  time.Time     `json:"generated_at"`
	Window       Window        `json:"window"`
	Work         *Work         `json:"work"`
	Milestones   *Milestones   `json:"milestones"`
	Verification *Verification `json:"verification"`
	Responses    *Responses    `json:"responses"`
	TokenUsage   *TokenUsage   `json:"token_usage"`
}

func countsOK(counts ...*uint64) bool {
	for _, n := range counts {
		if n != nil && *n > MaxCount {
			return false
		}
	}
	return true
}
func boundedBy(subset, population *uint64) bool {
	return subset == nil || population == nil || *subset <= *population
}
func sumOK(samples, total, population *uint64) bool {
	return countsOK(samples) && boundedBy(samples, population) &&
		(total == nil || samples != nil && *samples > 0 && *total <= MaxTotal)
}
func durationOK(d *Duration, population *uint64, windowMS uint64) bool {
	if d == nil {
		return true
	}
	// MaxCount * MaxWindow.Milliseconds() fits both uint64 and JS exact integers.
	return sumOK(d.Samples, d.TotalMS, population) &&
		(d.TotalMS == nil || *d.TotalMS <= *d.Samples*windowMS)
}
func tokenOK(t *Tokens, population *uint64) bool {
	return t == nil || sumOK(t.Samples, t.TotalTokens, population)
}

// Validate uses the reader clock only for export timestamp sanity. It never
// derives any missing counts, durations, token totals, or lifecycle facts.
func (s Snapshot) Validate(now time.Time) error {
	if s.Schema != Schema {
		return errors.New("unsupported delivery evidence schema")
	}
	w := s.Window
	if w.Start.IsZero() || w.End.IsZero() || s.GeneratedAt.IsZero() ||
		!w.Start.Before(w.End) || w.End.Sub(w.Start) > MaxWindow ||
		w.End.After(s.GeneratedAt) || s.GeneratedAt.After(now.Add(5*time.Minute)) {
		return errors.New("invalid delivery evidence window or export time")
	}
	windowMS := uint64(w.End.Sub(w.Start).Milliseconds())
	if w := s.Work; w != nil {
		if !countsOK(w.ObservedItems, w.CompletedItems, w.StalledItems) ||
			!boundedBy(w.CompletedItems, w.ObservedItems) || !boundedBy(w.StalledItems, w.ObservedItems) ||
			!durationOK(w.Elapsed, w.CompletedItems, windowMS) ||
			w.Elapsed != nil && !boundedBy(w.Elapsed.Samples, w.ObservedItems) {
			return errors.New("inconsistent work coverage or elapsed time")
		}
	}
	if m := s.Milestones; m != nil {
		if !countsOK(m.Observed, m.Completed) || !boundedBy(m.Completed, m.Observed) {
			return errors.New("inconsistent milestone coverage")
		}
	}
	if v := s.Verification; v != nil {
		if !countsOK(v.ObservedChecks, v.CompletedChecks, v.RepeatEligibleChecks, v.UnchangedHeadRepeatChecks) ||
			!boundedBy(v.CompletedChecks, v.ObservedChecks) || !boundedBy(v.RepeatEligibleChecks, v.ObservedChecks) ||
			!boundedBy(v.UnchangedHeadRepeatChecks, v.RepeatEligibleChecks) || !boundedBy(v.UnchangedHeadRepeatChecks, v.ObservedChecks) ||
			!durationOK(v.Duration, v.CompletedChecks, windowMS) ||
			v.Duration != nil && !boundedBy(v.Duration.Samples, v.ObservedChecks) {
			return errors.New("inconsistent verification coverage or duration")
		}
	}
	if r := s.Responses; r != nil {
		if !countsOK(r.ObservedResponses, r.AssessedResponses, r.ReceiptOnlyResponses) ||
			!boundedBy(r.AssessedResponses, r.ObservedResponses) ||
			!boundedBy(r.ReceiptOnlyResponses, r.AssessedResponses) || !boundedBy(r.ReceiptOnlyResponses, r.ObservedResponses) {
			return errors.New("inconsistent response assessment coverage")
		}
	}
	if t := s.TokenUsage; t != nil {
		if !countsOK(t.ObservedInvocations) || !tokenOK(t.Input, t.ObservedInvocations) ||
			!tokenOK(t.Output, t.ObservedInvocations) || !tokenOK(t.Total, t.ObservedInvocations) {
			return errors.New("inconsistent reported token coverage")
		}
	}
	return nil
}

func knownMember(key string) bool {
	switch key {
	case "schema", "synthetic", "generated_at", "window", "start", "end",
		"work", "observed_items", "completed_items", "stalled_items", "elapsed",
		"milestones", "observed", "completed",
		"verification", "observed_checks", "completed_checks", "repeat_eligible_checks", "unchanged_head_repeat_checks", "duration",
		"responses", "observed_responses", "assessed_responses", "receipt_only_responses",
		"token_usage", "observed_invocations", "input", "output", "total", "samples", "total_ms", "total_tokens":
		return true
	default:
		return false
	}
}

// encoding/json matches struct fields case-insensitively and accepts duplicate
// members. Scan exact names and reject duplicates before typed decoding.
func scanValue(d *json.Decoder, depth int) error {
	if depth > 8 {
		return errors.New("excessive nesting")
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	if delim != '{' {
		return errors.New("unexpected container")
	}
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		k, ok := key.(string)
		if !ok || !knownMember(k) || seen[k] {
			return errors.New("invalid or duplicate JSON member")
		}
		seen[k] = true
		if k == "synthetic" {
			v, err := d.Token()
			if err != nil {
				return err
			}
			if _, ok := v.(bool); !ok {
				return errors.New("invalid synthetic marker")
			}
			continue
		}
		if err := scanValue(d, depth+1); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

// Decode accepts bytes from a future explicitly selected local file. All
// failures are generic and never return raw input, filenames or field values.
func Decode(data []byte, now time.Time) (Snapshot, error) {
	if len(data) == 0 || len(data) > MaxBytes || !utf8.Valid(data) {
		return Snapshot{}, errors.New("invalid or oversized delivery evidence input")
	}
	scan := json.NewDecoder(bytes.NewReader(data))
	scan.UseNumber()
	if err := scanValue(scan, 0); err != nil {
		return Snapshot{}, errors.New("invalid or ambiguous delivery evidence JSON")
	}
	if _, err := scan.Token(); err != io.EOF {
		return Snapshot{}, errors.New("trailing delivery evidence JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var s Snapshot
	if err := dec.Decode(&s); err != nil {
		return Snapshot{}, errors.New("delivery evidence schema mismatch")
	}
	if err := s.Validate(now); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}

// Freshness measures the reporting window's age, not export recency.
func (s Snapshot) Freshness(now time.Time) string {
	if s.GeneratedAt.IsZero() || s.Window.End.IsZero() || s.GeneratedAt.After(now) || s.Window.End.After(now) {
		return "unknown"
	}
	if now.Sub(s.Window.End) > StaleAfter {
		return "stale"
	}
	return "fresh"
}
