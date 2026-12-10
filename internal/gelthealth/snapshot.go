// Package gelthealth accepts only a sanitized, caller-exported Gelt health
// summary. It never opens a Gelt journal or performs an operational action.
package gelthealth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"
	"unicode/utf8"
)

const Schema = "gelt-health/v1"
const MaxBytes = 32 << 10
const MaxCount = 1_000_000
const StaleAfter = 24 * time.Hour

const controlProvenance = "caller_supplied_recorded_local_control"
const journalProvenance = "caller_supplied_analytical_aggregates"

type Provenance struct {
	ControlSource string `json:"control_source"`
	JournalSource string `json:"journal_source"`
}

type Control struct {
	State          string     `json:"state"`
	ObservedAt     *time.Time `json:"observed_at,omitempty"`
	Initialized    *bool      `json:"initialized,omitempty"`
	Breaker        string     `json:"breaker"`
	Lockout        string     `json:"lockout"`
	Reconciliation string     `json:"reconciliation"`
	Consistent     *bool      `json:"consistent,omitempty"`
}

type Journal struct {
	State              string     `json:"state"`
	ObservedAt         *time.Time `json:"observed_at,omitempty"`
	Entries            *uint64    `json:"entries,omitempty"`
	Observations       *uint64    `json:"observations,omitempty"`
	RiskWithinLimits   *uint64    `json:"risk_within_limits,omitempty"`
	RiskLimitExceeded  *uint64    `json:"risk_limit_exceeded,omitempty"`
	RiskUnavailable    *uint64    `json:"risk_unavailable,omitempty"`
	BreakerClear       *uint64    `json:"breaker_clear,omitempty"`
	BreakerHalted      *uint64    `json:"breaker_halted,omitempty"`
	BreakerUnavailable *uint64    `json:"breaker_unavailable,omitempty"`
}

type Snapshot struct {
	Synthetic   bool       `json:"synthetic,omitempty"`
	Schema      string     `json:"schema"`
	GeneratedAt time.Time  `json:"generated_at"`
	Provenance  Provenance `json:"provenance"`
	Control     Control    `json:"control"`
	Journal     Journal    `json:"journal"`
}

type View struct {
	State     string    `json:"state"`
	ReadAt    time.Time `json:"read_at"`
	Freshness string    `json:"freshness"`
	Snapshot  *Snapshot `json:"snapshot,omitempty"`
	Reason    string    `json:"reason,omitempty"`
}

func countOK(value *uint64) bool { return value == nil || *value <= MaxCount }

func validStatus(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}

func (s Snapshot) Validate(now time.Time) error {
	if s.Schema != Schema || s.GeneratedAt.IsZero() || s.GeneratedAt.After(now.Add(5*time.Minute)) {
		return fmt.Errorf("invalid Gelt health schema or export time")
	}
	if s.Provenance.ControlSource != controlProvenance || s.Provenance.JournalSource != journalProvenance {
		return fmt.Errorf("invalid Gelt health provenance")
	}
	if !validStatus(s.Control.State, "available", "unavailable") ||
		!validStatus(s.Control.Breaker, "clear", "halted", "unknown") ||
		!validStatus(s.Control.Lockout, "clear", "active", "unknown") ||
		!validStatus(s.Control.Reconciliation, "clear", "pending", "unknown") {
		return fmt.Errorf("invalid recorded control status")
	}
	if s.Control.State == "available" {
		if s.Control.ObservedAt == nil || s.Control.ObservedAt.IsZero() || s.Control.ObservedAt.After(s.GeneratedAt) {
			return fmt.Errorf("invalid recorded control observation time")
		}
	} else if s.Control.ObservedAt != nil || s.Control.Initialized != nil || s.Control.Consistent != nil ||
		s.Control.Breaker != "unknown" || s.Control.Lockout != "unknown" || s.Control.Reconciliation != "unknown" {
		return fmt.Errorf("unavailable control must remain unknown")
	}

	j := s.Journal
	if !validStatus(j.State, "available", "missing", "invalid", "unavailable") {
		return fmt.Errorf("invalid journal state")
	}
	for _, n := range []*uint64{j.Entries, j.Observations, j.RiskWithinLimits, j.RiskLimitExceeded, j.RiskUnavailable, j.BreakerClear, j.BreakerHalted, j.BreakerUnavailable} {
		if !countOK(n) {
			return fmt.Errorf("journal aggregate exceeds bound")
		}
	}
	if j.State != "available" {
		if j.ObservedAt != nil || j.Entries != nil || j.Observations != nil || j.RiskWithinLimits != nil || j.RiskLimitExceeded != nil || j.RiskUnavailable != nil || j.BreakerClear != nil || j.BreakerHalted != nil || j.BreakerUnavailable != nil {
			return fmt.Errorf("non-available journal must not include counts")
		}
		return nil
	}
	if j.ObservedAt == nil || j.ObservedAt.IsZero() || j.ObservedAt.After(s.GeneratedAt) {
		return fmt.Errorf("invalid journal observation time")
	}
	if err := validatePartition(j.Observations, j.RiskWithinLimits, j.RiskLimitExceeded, j.RiskUnavailable); err != nil {
		return err
	}
	if err := validatePartition(j.Observations, j.BreakerClear, j.BreakerHalted, j.BreakerUnavailable); err != nil {
		return err
	}
	return nil
}

func validatePartition(total, first, second, third *uint64) error {
	if total == nil {
		return nil
	}
	var sum uint64
	complete := true
	for _, value := range []*uint64{first, second, third} {
		if value == nil {
			complete = false
			continue
		}
		sum += *value
	}
	if sum > *total || complete && sum != *total {
		return fmt.Errorf("journal status counts do not match observation count")
	}
	return nil
}

func (s Snapshot) Freshness(now time.Time) string {
	observations := []*time.Time{&s.GeneratedAt, s.Control.ObservedAt, s.Journal.ObservedAt}
	stale := false
	for _, observed := range observations {
		if observed == nil {
			continue
		}
		if observed.IsZero() || observed.After(now) {
			return "unknown"
		}
		if now.Sub(*observed) > StaleAfter {
			stale = true
		}
	}
	if stale {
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

func knownMember(key string) bool {
	switch key {
	case "schema", "synthetic", "generated_at", "provenance", "control_source", "journal_source", "control", "journal",
		"state", "observed_at", "initialized", "breaker", "lockout", "reconciliation", "consistent", "entries", "observations",
		"risk_within_limits", "risk_limit_exceeded", "risk_unavailable", "breaker_clear", "breaker_halted", "breaker_unavailable":
		return true
	default:
		return false
	}
}

func scanValue(d *json.Decoder, depth int) error {
	if depth > 8 {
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
				return fmt.Errorf("duplicate or invalid Gelt health member")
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
	if len(data) == 0 || len(data) > MaxBytes || !utf8.Valid(data) {
		return Snapshot{}, fmt.Errorf("Gelt health input exceeds bound or is invalid UTF-8")
	}
	scan := json.NewDecoder(bytes.NewReader(data))
	scan.UseNumber()
	if err := scanValue(scan, 1); err != nil {
		return Snapshot{}, fmt.Errorf("invalid or ambiguous Gelt health JSON")
	}
	if _, err := scan.Token(); err != io.EOF {
		return Snapshot{}, fmt.Errorf("trailing Gelt health JSON")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var snapshot Snapshot
	if err := decoder.Decode(&snapshot); err != nil || decoder.Decode(new(any)) != io.EOF {
		return Snapshot{}, fmt.Errorf("invalid Gelt health structure")
	}
	if err := snapshot.Validate(now); err != nil {
		return Snapshot{}, err
	}
	return snapshot, nil
}
