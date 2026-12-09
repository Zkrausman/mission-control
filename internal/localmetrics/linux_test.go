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

func TestMemoryCapacityUsesKernelReportedBytes(t *testing.T) {
	ram, swap := parseMemoryCapacity("MemTotal: 16777216 kB\nMemAvailable: 8388608 kB\nSwapTotal: 4194304 kB\nSwapFree: 1048576 kB\n")
	if ram.State != "available" || ram.TotalBytes == nil || *ram.TotalBytes != 16*GiB || ram.AvailableBytes == nil || *ram.AvailableBytes != 8*GiB || ram.OccupiedBytes != nil {
		t.Fatalf("RAM: %+v", ram)
	}
	if swap.State != "available" || swap.TotalBytes == nil || *swap.TotalBytes != 4*GiB || swap.AvailableBytes == nil || *swap.AvailableBytes != GiB || swap.OccupiedBytes == nil || *swap.OccupiedBytes != 3*GiB {
		t.Fatalf("swap: %+v", swap)
	}
	_, swap = parseMemoryCapacity("SwapTotal: 0 kB\nSwapFree: 0 kB\n")
	if swap.State != "not_configured" || swap.TotalBytes == nil || *swap.TotalBytes != 0 {
		t.Fatalf("zero swap: %+v", swap)
	}
	for _, input := range []string{
		"MemTotal: 10 kB\nMemAvailable: 11 kB\n",
		"MemTotal: 10 kB\nMemAvailable: 5 bytes\n",
		"MemTotal: 18446744073709551615 kB\nMemAvailable: 1 kB\n",
		"MemTotal: 10 kB\nMemAvailable: 5 kB\nMemAvailable: 4 kB\n",
		"MemTotal: 10 kB\n",
	} {
		ram, _ := parseMemoryCapacity(input)
		if ram.State != "unavailable" || ram.AvailableBytes != nil {
			t.Fatalf("invented RAM capacity for %q", input)
		}
	}
	for _, input := range []string{"SwapTotal: 0 kB\nSwapFree: 1 kB\n", "SwapTotal: 1 kB\nSwapFree: 2 kB\n", "SwapTotal: 5 kB\n", "SwapTotal: 5 kB\nSwapFree: 3 kB\nSwapFree: 2 kB\n"} {
		_, swap := parseMemoryCapacity(input)
		if swap.State != "unavailable" || swap.OccupiedBytes != nil {
			t.Fatalf("invented swap occupancy for %q", input)
		}
	}
}

func TestTmpRAMCapacityDistinguishesFilesystemTypes(t *testing.T) {
	c := tmpRAMCapacity(tmpfsMagic, 100, 40, 35, 4096)
	if c.State != "available" || c.TotalBytes == nil || *c.TotalBytes != 409600 || c.AvailableBytes == nil || *c.AvailableBytes != 143360 || c.OccupiedBytes == nil || *c.OccupiedBytes != 245760 {
		t.Fatalf("tmpfs: %+v", c)
	}
	if c := tmpRAMCapacity(0xef53, 100, 40, 35, 4096); c.State != "not_ram_backed" || c.OccupiedBytes != nil {
		t.Fatalf("non RAM: %+v", c)
	}
	if c := tmpRAMCapacity(ramfsMagic, 0, 0, 0, 4096); c.State != "unbounded" || c.TotalBytes != nil {
		t.Fatalf("ramfs: %+v", c)
	}
	for _, c := range []Capacity{
		tmpRAMCapacity(tmpfsMagic, 10, 11, 1, 4096),
		tmpRAMCapacity(tmpfsMagic, 10, 4, 5, 4096),
		tmpRAMCapacity(tmpfsMagic, 10, 4, 4, 0),
		tmpRAMCapacity(tmpfsMagic, ^uint64(0), 4, 4, 4096),
	} {
		if c.State != "unavailable" || c.OccupiedBytes != nil {
			t.Fatalf("invalid tmpfs: %+v", c)
		}
	}
}

func TestMeasuredZeroMemoryAndSwapCapacity(t *testing.T) {
	ram, swap := parseMemoryCapacity("MemTotal: 1000 kB\nMemAvailable: 0 kB\nSwapTotal: 1000 kB\nSwapFree: 1000 kB\n")
	if ram.State != "available" || ram.AvailableBytes == nil || *ram.AvailableBytes != 0 {
		t.Fatal("zero available RAM became unknown")
	}
	if swap.State != "available" || swap.OccupiedBytes == nil || *swap.OccupiedBytes != 0 {
		t.Fatal("zero occupied swap became unknown")
	}
}
