//go:build linux

package localmetrics

import "testing"

func TestAggregateParsers(t *testing.T) {
	c, ok := parseCPU("cpu 10 5 20 40 5 5 5 10 9 8\ncpu0 1 2 3 4")
	if !ok || c.Total != 100 || c.Idle != 45 {
		t.Fatalf("cpu %+v %t", c, ok)
	}
	if _, ok := parseCPU("cpu x 5 20 40"); ok {
		t.Fatal("accepted malformed CPU")
	}
	ram := parseRAM("MemTotal: 1000 kB\nMemAvailable: 250 kB\n")
	if ram.Percent == nil || *ram.Percent != 75 {
		t.Fatalf("RAM %+v", ram)
	}
	if v := parseRAM("MemTotal: 1000 kB\n"); v.Percent != nil {
		t.Fatal("invented available memory")
	}
}
