package geltfleet

import (
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"
)

type View struct {
	State                 string
	Mode                  string `json:",omitempty"`
	Age                   string `json:",omitempty"`
	Gap, Stale            bool
	Counts                map[string]int `json:",omitempty"`
	Stages                map[string]int `json:",omitempty"`
	Equity, WorstDrawdown string
	Events                []string `json:",omitempty"`
}

var invalid = View{State: "invalid"}

type export struct {
	Schema, Mode string
	Expected     time.Time `json:"expected_bar_ts"`
	Source       struct{ Mode string }
	Fleet        []struct {
		ID                                string `json:"strategy_id"`
		Mode, Equity, Drawdown, Freshness string
		Bar                               time.Time `json:"bar_ts"`
		Bars                              int
	}
	Lifecycle struct {
		Schema     string
		Strategies []struct {
			ID     string `json:"strategy_id"`
			Stage  string
			Status string     `json:"sample_status"`
			Sample *time.Time `json:"last_qualified_sample"`
		}
	}
	SyntheticContractOnly bool
	Gaps                  []json.RawMessage
	Transitions           []transition
}
type transition struct {
	Strategy, From, To string
	At                 time.Time
}

// Rat.SetString also accepts exponents and alternate bases. Bound both
// operands and the fleet size before doing any exact arithmetic.
var fraction = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,255})(/[1-9][0-9]{0,255})?$`)

func rational(s string) *big.Rat {
	if !fraction.MatchString(s) {
		return nil
	}
	r, _ := new(big.Rat).SetString(s)
	return r
}

func project(data []byte, now time.Time) View {
	var x export
	if !utf8.Valid(data) || json.Unmarshal(data, &x) != nil || len(x.Fleet) > 128 || len(x.Lifecycle.Strategies) > 128 {
		return invalid
	}
	v := View{State: "ready", Gap: len(x.Gaps) > 0, Counts: map[string]int{}, Stages: map[string]int{}}
	switch x.Schema {
	case "gelt.shadowfleet.forward.v1":
		if len(x.Transitions) > 0 || len(x.Lifecycle.Strategies) > 0 || x.Mode != "live-forward" || x.Source.Mode != x.Mode || len(x.Fleet) == 0 || x.Expected.IsZero() || x.Expected.After(now) {
			return invalid
		}
		v.Mode = "LIVE-FORWARD"
	case "gelt.synthetic.replay.v1":
		if len(x.Fleet) > 0 {
			if len(x.Transitions) > 0 || x.Source.Mode != "replay" {
				return invalid
			}
		} else if !x.SyntheticContractOnly || len(x.Lifecycle.Strategies) == 0 {
			return invalid
		}
		v.Mode = "REPLAY"
	default:
		return invalid
	}

	ids := map[string]bool{}
	var oldest time.Time
	complete := len(x.Fleet) > 0
	total, worst := new(big.Rat), new(big.Rat)
	for _, s := range x.Fleet {
		if s.ID == "" || ids[s.ID] || s.Mode != x.Source.Mode || s.Bars < 0 || s.Bar.After(now) || (s.Bars == 0) != s.Bar.IsZero() {
			return invalid
		}
		ids[s.ID] = true
		switch s.Freshness {
		case "current":
			if s.Bars == 0 {
				return invalid
			}
		case "gap":
			v.Gap = true
		case "halted":
			complete = false
		case "stale":
			v.Stale = true
		default:
			return invalid
		}
		v.Counts[s.Freshness]++
		if s.Bars == 0 {
			complete = false
			continue
		}
		if v.Mode == "LIVE-FORWARD" {
			if s.Bar.After(x.Expected) {
				return invalid
			}
			v.Gap = v.Gap || s.Bar.Before(x.Expected)
		}
		if oldest.IsZero() || s.Bar.Before(oldest) {
			oldest = s.Bar
		}
		eq, dd := rational(s.Equity), rational(s.Drawdown)
		if eq == nil || dd == nil || dd.Sign() < 0 {
			return invalid
		}
		total.Add(total, eq)
		if dd.Cmp(worst) > 0 {
			worst.Set(dd)
		}
	}
	if complete {
		v.Equity = total.FloatString(2)
		v.WorstDrawdown = worst.Mul(worst, big.NewRat(100, 1)).FloatString(2)
	}

	rows := x.Lifecycle.Strategies
	if len(rows) > 0 && (x.Lifecycle.Schema != "gelt.synthetic.lifecycle.v1" || len(ids) > 0 && len(rows) != len(ids)) {
		return invalid
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if r.ID == "" || seen[r.ID] || len(ids) > 0 && !ids[r.ID] || !stage(r.Stage) {
			return invalid
		}
		seen[r.ID] = true
		v.Stages[r.Stage]++
		v.Gap = v.Gap || r.Status == "gap"
		v.Stale = v.Stale || r.Status == "stale"
		if len(ids) == 0 && r.Sample != nil {
			if r.Sample.IsZero() || r.Sample.After(now) {
				return invalid
			}
			if oldest.IsZero() || r.Sample.Before(oldest) {
				oldest = *r.Sample
			}
		}
	}
	if !oldest.IsZero() {
		age := now.Sub(oldest)
		switch {
		case age >= 24*time.Hour:
			v.Age = fmt.Sprintf("%dd %dh", age/(24*time.Hour), age/time.Hour%24)
		case age >= time.Hour:
			v.Age = fmt.Sprintf("%dh %dm", age/time.Hour, age/time.Minute%60)
		default:
			v.Age = fmt.Sprintf("%dm", age/time.Minute)
		}
		// The producer targets yesterday's UTC daily bar.
		v.Stale = v.Stale || oldest.Before(now.Truncate(24*time.Hour).Add(-24*time.Hour))
	}
	slices.SortStableFunc(x.Transitions, func(a, b transition) int { return a.At.Compare(b.At) })
	for i := len(x.Transitions) - 1; i >= 0 && len(v.Events) < 3; i-- {
		t := x.Transitions[i]
		if (!seen[t.Strategy] && !ids[t.Strategy]) || !stage(t.From) || !stage(t.To) || t.At.IsZero() || t.At.After(now) {
			return invalid
		}
		v.Events = append(v.Events, t.At.UTC().Format("2006-01-02 15:04 UTC")+" · "+t.From+" → "+t.To)
	}
	return v
}

func stage(s string) bool {
	switch s {
	case "candidate", "backtest-gated", "shadow", "paper-allocated", "paused", "replay":
		return true
	}
	return false
}
