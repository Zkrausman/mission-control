// Package knowledgeusage accepts only provider-supplied aggregate counts.
// It has no provider execution, event ingestion, account or network access.
package knowledgeusage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"time"
	"unicode/utf8"
)

const Schema = "knowledge-usage/v1"
const MaxBytes = 64 << 10
const MaxProviders = 16
const MaxCount = 1_000_000_000
const MaxWindow = 366 * 24 * time.Hour
const StaleAfter = 24 * time.Hour

type Window struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}
type SearchCounts struct {
	Lexical  *uint64 `json:"lexical"`
	Semantic *uint64 `json:"semantic"`
	Hybrid   *uint64 `json:"hybrid"`
	Other    *uint64 `json:"other"`
}
type ReviewCounts struct {
	UniqueDecisionGroups *uint64 `json:"unique_decision_groups"`
	Supported            *uint64 `json:"supported"`
	Partial              *uint64 `json:"partial"`
	Unsupported          *uint64 `json:"unsupported"`
	ReviewedMisses       *uint64 `json:"reviewed_misses"`
	ReusedDecisionGroups *uint64 `json:"reused_decision_groups"`
}
type Provider struct {
	Slot           int          `json:"slot"`
	ObservedAt     *time.Time   `json:"observed_at,omitempty"`
	Searches       SearchCounts `json:"searches"`
	Reviewed       ReviewCounts `json:"reviewed"`
	LatencyP95MS   *float64     `json:"latency_p95_ms,omitempty"`
	LatencySamples *uint64      `json:"latency_samples,omitempty"`
}
type Snapshot struct {
	Synthetic               bool          `json:"synthetic,omitempty"`
	Schema                  string        `json:"schema"`
	GeneratedAt             time.Time     `json:"generated_at"`
	Window                  Window        `json:"window"`
	Providers               []Provider    `json:"providers"`
	ReviewedAcrossProviders *ReviewCounts `json:"reviewed_across_providers,omitempty"`
}
type View struct {
	State     string    `json:"state"`
	ReadAt    time.Time `json:"read_at"`
	Freshness string    `json:"freshness"`
	Snapshot  *Snapshot `json:"snapshot,omitempty"`
	Reason    string    `json:"reason,omitempty"`
}

func countOK(n *uint64) bool             { return n == nil || *n <= MaxCount }
func (s SearchCounts) counts() []*uint64 { return []*uint64{s.Lexical, s.Semantic, s.Hybrid, s.Other} }
func (s SearchCounts) total() (uint64, bool) {
	var total uint64
	for _, n := range s.counts() {
		if n == nil {
			return 0, false
		}
		total += *n
	}
	return total, true
}
func (r ReviewCounts) validate() error {
	for _, n := range []*uint64{r.UniqueDecisionGroups, r.Supported, r.Partial, r.Unsupported, r.ReviewedMisses, r.ReusedDecisionGroups} {
		if !countOK(n) {
			return fmt.Errorf("review count exceeds bound")
		}
	}
	if r.UniqueDecisionGroups != nil {
		total := *r.UniqueDecisionGroups
		sum := uint64(0)
		complete := true
		for _, n := range []*uint64{r.Supported, r.Partial, r.Unsupported} {
			if n == nil {
				complete = false
				continue
			}
			sum += *n
		}
		if sum > total || complete && sum != total {
			return fmt.Errorf("review support classification does not partition reviewed groups")
		}
		for _, n := range []*uint64{r.ReviewedMisses, r.ReusedDecisionGroups} {
			if n != nil && *n > total {
				return fmt.Errorf("review subset exceeds unique reviewed groups")
			}
		}
	}
	return nil
}
func (s Snapshot) Validate(now time.Time) error {
	if s.Schema != Schema {
		return fmt.Errorf("unsupported knowledge-usage schema")
	}
	if s.GeneratedAt.IsZero() || s.Window.Start.IsZero() || s.Window.End.IsZero() ||
		!s.Window.Start.Before(s.Window.End) || s.Window.End.Sub(s.Window.Start) > MaxWindow ||
		s.Window.End.After(s.GeneratedAt) || s.GeneratedAt.After(now.Add(5*time.Minute)) {
		return fmt.Errorf("invalid knowledge reporting window or timestamp")
	}
	if len(s.Providers) < 1 || len(s.Providers) > MaxProviders {
		return fmt.Errorf("provider count outside bound")
	}
	seen := map[int]bool{}
	for _, p := range s.Providers {
		if p.Slot < 1 || p.Slot > MaxProviders || seen[p.Slot] {
			return fmt.Errorf("invalid or duplicate provider slot")
		}
		seen[p.Slot] = true
		if p.ObservedAt != nil && (p.ObservedAt.IsZero() || p.ObservedAt.Before(s.Window.End) || p.ObservedAt.After(s.GeneratedAt)) {
			return fmt.Errorf("invalid provider observation timestamp")
		}
		for _, n := range p.Searches.counts() {
			if !countOK(n) {
				return fmt.Errorf("search count exceeds bound")
			}
		}
		if err := p.Reviewed.validate(); err != nil {
			return err
		}
		if !countOK(p.LatencySamples) {
			return fmt.Errorf("latency count exceeds bound")
		}
		if p.LatencySamples != nil {
			if total, ok := p.Searches.total(); ok && *p.LatencySamples > total {
				return fmt.Errorf("latency samples exceed reported searches")
			}
		}
		if p.LatencyP95MS != nil {
			v := *p.LatencyP95MS
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 600_000 || p.LatencySamples != nil && *p.LatencySamples == 0 {
				return fmt.Errorf("invalid latency percentile")
			}
			if total, ok := p.Searches.total(); ok && total == 0 {
				return fmt.Errorf("latency percentile without searches")
			}
		}
	}
	if s.ReviewedAcrossProviders != nil {
		if err := s.ReviewedAcrossProviders.validate(); err != nil {
			return err
		}
		if total := s.ReviewedAcrossProviders.UniqueDecisionGroups; total != nil {
			var sum uint64
			complete := true
			for _, p := range s.Providers {
				n := p.Reviewed.UniqueDecisionGroups
				if n == nil {
					complete = false
					continue
				}
				if *n > *total {
					return fmt.Errorf("cross-provider deduplicated count below a provider count")
				}
				sum += *n
			}
			if complete && *total > sum {
				return fmt.Errorf("cross-provider deduplicated count exceeds provider counts")
			}
		}
	}
	return nil
}

func knownMember(key string) bool {
	switch key {
	case "schema", "synthetic", "generated_at", "window", "start", "end", "providers", "reviewed_across_providers",
		"slot", "observed_at", "searches", "reviewed", "latency_p95_ms", "latency_samples",
		"lexical", "semantic", "hybrid", "other", "unique_decision_groups", "supported", "partial", "unsupported", "reviewed_misses", "reused_decision_groups":
		return true
	default:
		return false
	}
}

// Reject duplicates and excessive nesting before decoding typed fields.
// The size limit also bounds token and object allocation.
func scanValue(d *json.Decoder, depth int) error {
	if depth > 12 {
		return fmt.Errorf("JSON nesting exceeds bound")
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || !knownMember(name) || seen[name] {
				return fmt.Errorf("duplicate or invalid JSON member")
			}
			seen[name] = true
			if name == "synthetic" {
				value, err := d.Token()
				if err != nil {
					return err
				}
				if _, ok := value.(bool); !ok {
					return fmt.Errorf("synthetic marker must be boolean")
				}
				continue
			}
			if err := scanValue(d, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := scanValue(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter")
	}
	_, err = d.Token()
	return err
}

func Decode(data []byte, now time.Time) (Snapshot, error) {
	if len(data) > MaxBytes || !utf8.Valid(data) {
		return Snapshot{}, fmt.Errorf("knowledge usage input exceeds bound or is invalid UTF-8")
	}
	scan := json.NewDecoder(bytes.NewReader(data))
	scan.UseNumber()
	if err := scanValue(scan, 0); err != nil {
		return Snapshot{}, fmt.Errorf("invalid or ambiguous knowledge usage JSON")
	}
	if _, err := scan.Token(); err != io.EOF {
		return Snapshot{}, fmt.Errorf("trailing knowledge usage JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var s Snapshot
	if err := dec.Decode(&s); err != nil {
		return Snapshot{}, fmt.Errorf("knowledge usage schema mismatch")
	}
	if err := s.Validate(now); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}

func (s Snapshot) Freshness(now time.Time) string {
	if s.GeneratedAt.After(now) || s.Window.End.After(now) {
		return "unknown"
	}
	if now.Sub(s.Window.End) > StaleAfter {
		return "stale"
	}
	return "fresh"
}
func EmptyView(state, reason string, now time.Time) View {
	return View{State: state, ReadAt: now.UTC(), Freshness: "unknown", Reason: reason}
}
func (s Snapshot) View(now time.Time) View {
	return View{State: "ready", ReadAt: now.UTC(), Freshness: s.Freshness(now), Snapshot: &s}
}
