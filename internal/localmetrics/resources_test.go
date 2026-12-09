package localmetrics

import "testing"

func TestMemoryHeadroomWarningsRequireObservedCapacity(t *testing.T) {
	quiet := StallReading{Some: &StallWindow{}, Full: &StallWindow{}}
	configured := ResourceCapacity{RAM: capacity(16*GiB, 8*GiB, nil, "fixture"), Swap: Capacity{State: "not_configured"}, TmpRAM: Capacity{State: "not_ram_backed"}}
	if a := memoryHeadroom(configured, quiet); a.State != "observed_headroom" {
		t.Fatalf("quiet capacity: %+v", a)
	}
	missing := configured
	missing.RAM = unknownCapacity("fixture", "Unavailable")
	if a := memoryHeadroom(missing, quiet); a.State != "unknown" {
		t.Fatalf("missing RAM: %+v", a)
	}
	if a := memoryHeadroom(configured, StallReading{}); a.State != "unknown" {
		t.Fatalf("missing PSI: %+v", a)
	}
	limited := configured
	limited.RAM = capacity(16*GiB, 3*GiB, nil, "fixture")
	if a := memoryHeadroom(limited, quiet); a.State != "caution" {
		t.Fatalf("limited RAM: %+v", a)
	}
	critical := configured
	critical.RAM = capacity(16*GiB, GiB, nil, "fixture")
	if a := memoryHeadroom(critical, quiet); a.State != "critical" {
		t.Fatalf("critical RAM: %+v", a)
	}
	occupied := uint64(9) * GiB
	limited = missing
	limited.Swap = capacity(10*GiB, GiB, &occupied, "fixture")
	if a := memoryHeadroom(limited, quiet); a.State != "caution" || len(a.Reasons) < 2 {
		t.Fatalf("swap plus missing RAM: %+v", a)
	}
	occupied = 95
	critical = configured
	critical.TmpRAM = capacity(100, 5, &occupied, "fixture")
	if a := memoryHeadroom(critical, quiet); a.State != "critical" {
		t.Fatalf("full tmpfs: %+v", a)
	}
	configured.TmpRAM = Capacity{State: "unbounded"}
	if a := memoryHeadroom(configured, quiet); a.State != "unknown" {
		t.Fatalf("unbounded tmp: %+v", a)
	}
	if a := memoryHeadroom(configured, StallReading{Some: &StallWindow{Avg10: 20}, Full: &StallWindow{}}); a.State != "critical" {
		t.Fatalf("measured stalls: %+v", a)
	}
}

func TestDisabledResourceCapacityIsUnknown(t *testing.T) {
	s := Disabled()
	if s.Enabled || s.Resources.Headroom.State != "unknown" || s.Resources.RAM.AvailableBytes != nil || s.Resources.Swap.OccupiedBytes != nil || s.Resources.TmpRAM.TotalBytes != nil {
		t.Fatalf("disabled sample supplied measurements: %+v", s.Resources)
	}
}
