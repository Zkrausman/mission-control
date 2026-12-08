package localmetrics

import (
	"math"
	"strconv"
	"strings"
	"time"
)

const maxPressureHistory = 30
const pressureHistoryWindow = 10 * time.Minute
const maxPagingInterval = 60 * time.Second

type StallWindow struct {
	Avg10  float64 `json:"avg10"`
	Avg60  float64 `json:"avg60"`
	Avg300 float64 `json:"avg300"`
}
type StallReading struct {
	Some   *StallWindow `json:"some"`
	Full   *StallWindow `json:"full"`
	Source string       `json:"source"`
	Reason string       `json:"reason,omitempty"`
}
type PagingDeltas struct {
	SwapInPages     *uint64  `json:"swap_in_pages"`
	SwapOutPages    *uint64  `json:"swap_out_pages"`
	MajorFaults     *uint64  `json:"major_faults"`
	IntervalSeconds *float64 `json:"interval_seconds"`
	Source          string   `json:"source"`
	Reason          string   `json:"reason,omitempty"`
}
type PressurePoint struct {
	ObservedAt string   `json:"observed_at"`
	CPU        *float64 `json:"cpu_some_avg10"`
	Memory     *float64 `json:"memory_some_avg10"`
	IO         *float64 `json:"io_some_avg10"`
}
type Advisory struct {
	State   string   `json:"state"`
	Reasons []string `json:"reasons"`
}
type Pressure struct {
	CPU      StallReading    `json:"cpu"`
	Memory   StallReading    `json:"memory"`
	IO       StallReading    `json:"io"`
	Paging   PagingDeltas    `json:"paging"`
	History  []PressurePoint `json:"history"`
	Advisory Advisory        `json:"advisory"`
}
type pagingCounters struct{ in, out, major *uint64 }
type rawPressure struct {
	cpu, memory, io StallReading
	paging          pagingCounters
	pagingSource    string
}

func unknownStall(source, reason string) StallReading {
	return StallReading{Source: source, Reason: reason}
}

// PSI averages are percentages of wall-clock time over the kernel's 10,
// 60, and 300 second windows. "full" CPU pressure is undefined at the
// system level; its compatibility zero must not be interpreted as measured.
func parsePSI(input, source string, allowFull bool) StallReading {
	result := unknownStall(source, "Stall counters unavailable or malformed")
	seen := map[string]bool{}
	invalid := map[string]bool{}
	for _, line := range strings.Split(input, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		kind := fields[0]
		if kind != "some" && (kind != "full" || !allowFull) {
			continue
		}
		if seen[kind] {
			invalid[kind] = true
			continue
		}
		seen[kind] = true
		if len(fields) != 5 {
			invalid[kind] = true
			continue
		}
		values := map[string]string{}
		for _, field := range fields[1:] {
			key, val, ok := strings.Cut(field, "=")
			if !ok || values[key] != "" {
				invalid[kind] = true
				break
			}
			values[key] = val
		}
		if invalid[kind] {
			continue
		}
		var window StallWindow
		ok := true
		for _, pair := range []struct {
			name   string
			target *float64
		}{{"avg10", &window.Avg10}, {"avg60", &window.Avg60}, {"avg300", &window.Avg300}} {
			number, err := strconv.ParseFloat(values[pair.name], 64)
			if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 || number > 100 {
				ok = false
				break
			}
			*pair.target = number
		}
		if _, err := strconv.ParseUint(values["total"], 10, 64); err != nil {
			ok = false
		}
		if !ok {
			invalid[kind] = true
			continue
		}
		if kind == "some" {
			result.Some = &window
		} else {
			result.Full = &window
		}
	}
	if invalid["some"] {
		result.Some = nil
	}
	if invalid["full"] {
		result.Full = nil
	}
	if result.Some != nil {
		result.Reason = ""
	}
	return result
}
func parsePaging(input string) pagingCounters {
	var result pagingCounters
	seen := map[string]bool{}
	for _, line := range strings.Split(input, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		var target **uint64
		switch f[0] {
		case "pswpin":
			target = &result.in
		case "pswpout":
			target = &result.out
		case "pgmajfault":
			target = &result.major
		default:
			continue
		}
		if seen[f[0]] {
			*target = nil
			continue
		}
		seen[f[0]] = true
		if len(f) != 2 {
			continue
		}
		n, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			continue
		}
		*target = &n
	}
	return result
}
func delta(prev, next *uint64) *uint64 {
	if prev == nil || next == nil || *next < *prev {
		return nil
	}
	value := *next - *prev
	return &value
}
func pagingChanges(previous, current pagingCounters, elapsed time.Duration, source string) PagingDeltas {
	p := PagingDeltas{Source: source, Reason: "Awaiting comparable second sample"}
	if elapsed <= 0 || elapsed > maxPagingInterval {
		return p
	}
	seconds := elapsed.Seconds()
	p.IntervalSeconds = &seconds
	p.SwapInPages = delta(previous.in, current.in)
	p.SwapOutPages = delta(previous.out, current.out)
	p.MajorFaults = delta(previous.major, current.major)
	if p.SwapInPages != nil && p.SwapOutPages != nil && p.MajorFaults != nil {
		p.Reason = ""
	} else {
		p.Reason = "One or more counters unavailable or reset"
	}
	return p
}
func some10(r StallReading) *float64 {
	if r.Some == nil {
		return nil
	}
	v := r.Some.Avg10
	return &v
}
func advice(p Pressure) Advisory {
	var reasons []string
	missing := false
	for _, rule := range []struct {
		window    *StallWindow
		threshold float64
		label     string
	}{
		{p.CPU.Some, 20, "CPU some avg10 is at least 20%"},
		{p.Memory.Some, 5, "Memory some avg10 is at least 5%"},
		{p.IO.Some, 10, "I/O some avg10 is at least 10%"},
		{p.Memory.Full, 1, "Memory full avg10 is at least 1%"},
		{p.IO.Full, 2, "I/O full avg10 is at least 2%"},
	} {
		if rule.window == nil {
			missing = true
			continue
		}
		if rule.window.Avg10 >= rule.threshold {
			reasons = append(reasons, rule.label)
		}
	}
	if p.Paging.SwapInPages == nil || p.Paging.SwapOutPages == nil {
		missing = true
	}
	if p.Paging.SwapInPages != nil && *p.Paging.SwapInPages > 0 || p.Paging.SwapOutPages != nil && *p.Paging.SwapOutPages > 0 {
		reasons = append(reasons, "Swap paging observed in the sample interval")
	}
	if len(reasons) > 0 {
		if missing {
			reasons = append(reasons, "Some required observations are unavailable")
		}
		return Advisory{State: "caution", Reasons: reasons}
	}
	if missing {
		return Advisory{State: "unknown", Reasons: []string{"Required comparable stall or swap observations are unavailable"}}
	}
	return Advisory{State: "low_observed_pressure", Reasons: []string{"Current observed stall and swap signals are below advisory thresholds; workload capacity is not guaranteed"}}
}
func disabledPressure() Pressure {
	u := unknownStall("Local OS", "Disabled by operator")
	return Pressure{CPU: u, Memory: u, IO: u, Paging: PagingDeltas{Source: "Local OS", Reason: "Disabled by operator"}, History: []PressurePoint{}, Advisory: Advisory{State: "unknown", Reasons: []string{"Local metrics disabled"}}}
}
func pressureSample(raw rawPressure, previous pagingCounters, elapsed time.Duration, now time.Time, prior []PressurePoint) Pressure {
	p := Pressure{CPU: raw.cpu, Memory: raw.memory, IO: raw.io, Paging: pagingChanges(previous, raw.paging, elapsed, raw.pagingSource), History: []PressurePoint{}}
	cutoff := now.Add(-pressureHistoryWindow)
	for _, point := range prior {
		t, err := time.Parse(time.RFC3339, point.ObservedAt)
		if err == nil && !t.Before(cutoff) {
			p.History = append(p.History, point)
		}
	}
	p.History = append(p.History, PressurePoint{ObservedAt: now.UTC().Format(time.RFC3339), CPU: some10(p.CPU), Memory: some10(p.Memory), IO: some10(p.IO)})
	if len(p.History) > maxPressureHistory {
		p.History = p.History[len(p.History)-maxPressureHistory:]
	}
	p.Advisory = advice(p)
	return p
}
