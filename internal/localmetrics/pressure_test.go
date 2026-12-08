package localmetrics

import (
	"testing"
	"time"
)

func TestPSIWindowsAndUnsupportedCPUFull(t *testing.T) {
	input := "some avg10=2.25 avg60=1.50 avg300=0.25 total=123\nfull avg10=0.10 avg60=0.20 avg300=0.30 total=9"
	cpu := parsePSI(input, "fixture", false)
	if cpu.Some == nil || cpu.Some.Avg10 != 2.25 || cpu.Some.Avg60 != 1.5 || cpu.Some.Avg300 != .25 || cpu.Full != nil {
		t.Fatalf("CPU PSI: %+v", cpu)
	}
	memory := parsePSI(input, "fixture", true)
	if memory.Full == nil || memory.Full.Avg10 != .1 {
		t.Fatalf("memory PSI: %+v", memory)
	}
	for _, bad := range []string{"some avg10=NaN avg60=0 avg300=0 total=0", "some avg10=101 avg60=0 avg300=0 total=0", "some avg10=0 avg60=0 avg300=0 total=bad", "some avg10=0 avg60=0 avg300=0 total=1\nsome avg10=1 avg60=1 avg300=1 total=2"} {
		if got := parsePSI(bad, "fixture", true); got.Some != nil {
			t.Errorf("accepted malformed PSI %q", bad)
		}
	}
}
func TestPagingAndAdvisoryUnknownAndReset(t *testing.T) {
	a := parsePaging("pswpin 10\npswpout 20\npgmajfault 30\n")
	b := parsePaging("pswpin 12\npswpout 20\npgmajfault 35\n")
	p := pagingChanges(a, b, 2*time.Second, "fixture")
	if p.SwapInPages == nil || *p.SwapInPages != 2 || *p.SwapOutPages != 0 || *p.MajorFaults != 5 || *p.IntervalSeconds != 2 {
		t.Fatalf("paging: %+v", p)
	}
	if pagingChanges(b, a, time.Second, "fixture").SwapInPages != nil {
		t.Fatal("counter reset became zero")
	}
	if pagingChanges(a, b, 61*time.Second, "fixture").IntervalSeconds != nil {
		t.Fatal("accepted stale interval")
	}
	if pagingChanges(pagingCounters{}, b, time.Second, "fixture").MajorFaults != nil {
		t.Fatal("invented first sample")
	}
	low := parsePSI("some avg10=0 avg60=0 avg300=0 total=0\nfull avg10=0 avg60=0 avg300=0 total=0", "fixture", true)
	pressure := Pressure{CPU: low, Memory: low, IO: low, Paging: p}
	if got := advice(pressure); got.State != "caution" {
		t.Fatalf("swap activity: %+v", got)
	}
	pressure.Paging = pagingChanges(a, a, time.Second, "fixture")
	if got := advice(pressure); got.State != "low_observed_pressure" {
		t.Fatalf("low signals: %+v", got)
	}
	pressure.Memory.Full = nil
	if got := advice(pressure); got.State != "unknown" {
		t.Fatalf("missing full: %+v", got)
	}
}
func TestPressureHistoryBound(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	stall := parsePSI("some avg10=0 avg60=0 avg300=0 total=0", "fixture", false)
	raw := rawPressure{cpu: stall, memory: stall, io: stall}
	var p Pressure
	for i := 0; i < maxPressureHistory+10; i++ {
		p = pressureSample(raw, pagingCounters{}, time.Second, now.Add(time.Duration(i)*time.Second), p.History)
	}
	if len(p.History) != maxPressureHistory || p.History[0].CPU == nil {
		t.Fatalf("history: %+v", p.History)
	}
	p = pressureSample(raw, pagingCounters{}, time.Second, now.Add(11*time.Minute), p.History)
	if len(p.History) != 1 {
		t.Fatalf("old history retained: %d", len(p.History))
	}
}

func TestDisabledPressureDoesNotInventObservations(t *testing.T) {
	p := Disabled().Pressure
	if p.CPU.Some != nil || p.Memory.Some != nil || p.IO.Some != nil || p.Paging.SwapInPages != nil || len(p.History) != 0 || p.Advisory.State != "unknown" {
		t.Fatalf("disabled pressure: %+v", p)
	}
}
