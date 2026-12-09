package localmetrics

import (
	"fmt"
	"math"
)

// Capacity describes measured kernel-reported aggregate capacity. Nil values
// represent unavailable quantities, not zero. RAM has no literal occupied-byte
// counter here: MemAvailable is the kernel's estimate of usable headroom.
type Capacity struct {
	State          string  `json:"state"`
	TotalBytes     *uint64 `json:"total_bytes"`
	AvailableBytes *uint64 `json:"available_bytes"`
	OccupiedBytes  *uint64 `json:"occupied_bytes"`
	Source         string  `json:"source"`
	Reason         string  `json:"reason,omitempty"`
}

type ResourceCapacity struct {
	RAM      Capacity `json:"ram"`
	Swap     Capacity `json:"swap"`
	TmpRAM   Capacity `json:"tmp_ram"`
	Headroom Advisory `json:"headroom"`
}

const GiB uint64 = 1 << 30

func unknownCapacity(source, reason string) Capacity {
	return Capacity{State: "unavailable", Source: source, Reason: reason}
}
func allUnknownCapacity(reason string) ResourceCapacity {
	u := unknownCapacity("Local OS", reason)
	return ResourceCapacity{RAM: u, Swap: u, TmpRAM: u, Headroom: Advisory{State: "unknown", Reasons: []string{reason}}}
}
func capacity(total, available uint64, occupied *uint64, source string) Capacity {
	if total == 0 || available > total || occupied != nil && (*occupied > total || *occupied > total-available) {
		return unknownCapacity(source, "Inconsistent capacity counters")
	}
	return Capacity{State: "available", TotalBytes: &total, AvailableBytes: &available, OccupiedBytes: occupied, Source: source}
}
func capacityPercent(c Capacity, n *uint64) (float64, bool) {
	if c.State != "available" || c.TotalBytes == nil || *c.TotalBytes == 0 || n == nil || *n > *c.TotalBytes {
		return 0, false
	}
	return 100 * float64(*n) / float64(*c.TotalBytes), true
}

func memoryHeadroom(resources ResourceCapacity, memory StallReading) Advisory {
	var reasons []string
	severity := 0
	missing := false
	add := func(level int, reason string) {
		if level > severity {
			severity = level
		}
		reasons = append(reasons, reason)
	}
	if available, ok := capacityPercent(resources.RAM, resources.RAM.AvailableBytes); ok {
		switch {
		case *resources.RAM.AvailableBytes <= GiB || available <= 5:
			add(2, "RAM available is at most 1 GiB or 5% of total")
		case *resources.RAM.AvailableBytes <= 4*GiB || available <= 15:
			add(1, "RAM available is at most 4 GiB or 15% of total")
		}
	} else {
		missing = true
	}
	if resources.Swap.State != "not_configured" {
		if used, ok := capacityPercent(resources.Swap, resources.Swap.OccupiedBytes); ok {
			if used >= 80 {
				add(1, "Swap occupancy is at least 80%; occupancy alone does not establish active paging")
			}
		} else {
			missing = true
		}
	}
	if resources.TmpRAM.State != "not_ram_backed" {
		if used, ok := capacityPercent(resources.TmpRAM, resources.TmpRAM.OccupiedBytes); ok {
			switch {
			case used >= 95:
				add(2, "RAM-backed /tmp filesystem occupancy is at least 95%")
			case used >= 80:
				add(1, "RAM-backed /tmp filesystem occupancy is at least 80%")
			}
		} else {
			missing = true
		}
	}
	for _, rule := range []struct {
		window            *StallWindow
		warning, critical float64
		kind              string
	}{
		{memory.Some, 5, 20, "Memory PSI some avg10"},
		{memory.Full, 1, 5, "Memory PSI full avg10"},
	} {
		if rule.window == nil || math.IsNaN(rule.window.Avg10) || math.IsInf(rule.window.Avg10, 0) || rule.window.Avg10 < 0 || rule.window.Avg10 > 100 {
			missing = true
			continue
		}
		switch {
		case rule.window.Avg10 >= rule.critical:
			add(2, fmt.Sprintf("%s is at least %.0f%%", rule.kind, rule.critical))
		case rule.window.Avg10 >= rule.warning:
			add(1, fmt.Sprintf("%s is at least %.0f%%", rule.kind, rule.warning))
		}
	}
	if severity > 0 {
		if missing {
			reasons = append(reasons, "Some applicable capacity or memory-stall observations are unavailable")
		}
		state := "caution"
		if severity == 2 {
			state = "critical"
		}
		return Advisory{State: state, Reasons: reasons}
	}
	if missing {
		return Advisory{State: "unknown", Reasons: []string{"Applicable capacity or memory-stall observations are unavailable"}}
	}
	return Advisory{State: "observed_headroom", Reasons: []string{"Measured memory observations did not cross warning thresholds; workload capacity is not guaranteed"}}
}
