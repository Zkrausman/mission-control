package localmetrics

import (
	"testing"
	"time"
)

func TestSamplerRequiresDeltaAndCachesBoundedSamples(t *testing.T) {
	now := time.Unix(0, 0)
	calls := 0
	s := &Sampler{clock: func() time.Time { return now }, read: func() rawSample {
		calls++
		return rawSample{cpu: Counters{Total: uint64(calls * 100), Idle: uint64(calls * 40)}, cpuOK: true, ram: value(50, "fixture"), gpu: unavailable("fixture", "Unavailable"), disk: value(15, "fixture")}
	}}
	a := s.Read()
	if a.CPU.Percent != nil || !a.Enabled || a.RAM.Percent == nil {
		t.Fatalf("first sample: %+v", a)
	}
	_ = s.Read()
	if calls != 1 {
		t.Fatal("cache failed")
	}
	now = now.Add(2 * time.Second)
	b := s.Read()
	if b.CPU.Percent == nil || *b.CPU.Percent != 60 {
		t.Fatalf("CPU delta: %+v", b)
	}
	if b.GPU.Percent != nil {
		t.Fatal("invented GPU metric")
	}
}
