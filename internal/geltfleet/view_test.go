package geltfleet

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const forward = `{"Schema":"gelt.shadowfleet.forward.v1","mode":"live-forward","Source":{"Mode":"live-forward"},
"expected_bar_ts":"2026-01-03T00:00:00Z","Fleet":[{"strategy_id":"private","mode":"live-forward",
"bar_ts":"2026-01-02T00:00:00Z","Bars":5,"Freshness":"gap","Equity":"-50/3","Drawdown":"1/3",
"Legs":[{"Symbol":"https://invalid.example/<script>"}]}]}`

func TestForward(t *testing.T) {
	now := time.Date(2026, 1, 4, 3, 0, 0, 0, time.UTC)
	v := project([]byte(forward), now)
	if v.Mode != "LIVE-FORWARD" || v.Equity != "-16.67" || v.WorstDrawdown != "33.33" || !v.Gap || !v.Stale || v.Age != "2d 3h" || v.Counts["gap"] != 1 || len(v.Events)+len(v.Stages) != 0 {
		t.Fatal(v)
	}
	assertPrivate(t, v)
	for _, bad := range []string{"", "1/0", "1e9999999", "NaN", "-0x1", "09", strings.Repeat("1", 257)} {
		if project([]byte(strings.ReplaceAll(forward, "-50/3", bad)), now).State != "invalid" {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, bad := range []string{forward + "{}", strings.Replace(forward, "live-forward", "replay", 1), strings.Replace(forward, "gap", "<script>", 1), strings.Replace(forward, "2026", "2099", 1)} {
		if project([]byte(bad), now).State != "invalid" {
			t.Error("accepted malformed export")
		}
	}
}

func assertPrivate(t *testing.T, v View) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil || strings.Contains(string(b), "private") || strings.Contains(string(b), "https") || strings.Contains(string(b), "script") {
		t.Fatal("private field in projection")
	}
}

func TestReplay(t *testing.T) {
	data := `{"Schema":"gelt.synthetic.replay.v1","Source":{"Mode":"replay"},"Fleet":[
 {"strategy_id":"a","mode":"replay","bar_ts":"2026-01-03T00:00:00Z","Bars":1,"Freshness":"current","Equity":"1/3","Drawdown":"0"},
 {"strategy_id":"b","mode":"replay","bar_ts":"2026-01-03T00:00:00Z","Bars":1,"Freshness":"current","Equity":"1/3","Drawdown":"1/20"}],
 "Transitions":null,"Lifecycle":{"Schema":"gelt.synthetic.lifecycle.v1","Strategies":[{"strategy_id":"a","Stage":"replay"},{"strategy_id":"b","Stage":"replay"}]}}`
	v := project([]byte(data), time.Date(2026, 1, 4, 20, 0, 0, 0, time.UTC))
	if v.Mode != "REPLAY" || v.Gap || v.Stale || v.Equity != "0.67" || v.WorstDrawdown != "5.00" || v.Stages["replay"] != 2 || len(v.Events) != 0 {
		t.Fatal(v)
	}
}

func TestBooksReplay(t *testing.T) {
	data := `{"Schema":"gelt.synthetic.replay.v1","SyntheticContractOnly":true,"Lifecycle":{"schema":"gelt.synthetic.lifecycle.v1","strategies":[{"strategy_id":"private","stage":"paused","sample_status":"gap","reason":"<script>"}]},
 "Transitions":[
 {"Strategy":"private","At":"2026-01-01T00:00:00Z","From":"candidate","To":"backtest-gated"},
 {"Strategy":"private","At":"2026-01-04T00:00:00Z","From":"paper-allocated","To":"paused","Key":"https://invalid.example"},
 {"Strategy":"private","At":"2026-01-03T00:00:00Z","From":"shadow","To":"paper-allocated"},
 {"Strategy":"private","At":"2026-01-02T00:00:00Z","From":"backtest-gated","To":"shadow"}]}`
	v := project([]byte(data), time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC))
	if !v.Gap || v.Stages["paused"] != 1 || v.Equity != "" || len(v.Events) != 3 || !strings.Contains(v.Events[0], "paper-allocated → paused") || !strings.HasPrefix(v.Events[2], "2026-01-02") {
		t.Fatal(v)
	}
	assertPrivate(t, v)
}

func TestReplayEquityWireContract(t *testing.T) {
	now := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	replay := func(equity string) View {
		data := `{"Schema":"gelt.synthetic.replay.v1","Source":{"Mode":"replay"},"Fleet":[
 {"strategy_id":"x","mode":"replay","bar_ts":"2026-01-03T00:00:00Z","Bars":1,"Freshness":"current","Equity":"` + equity + `","Drawdown":"0"}]}`
		return project([]byte(data), now)
	}
	for input, want := range map[string]string{"50/3": "16.67", "0": "0.00"} {
		if v := replay(input); v.State != "ready" || v.Equity != want {
			t.Errorf("Equity %q: got state %q, equity %q, want ready and %q", input, v.State, v.Equity, want)
		}
	}
	if v := replay("16.67"); v.State != "invalid" {
		t.Errorf("decimal Equity 16.67: got state %q, want invalid", v.State)
	}
}
