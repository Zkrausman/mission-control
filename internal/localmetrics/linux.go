//go:build linux

package localmetrics

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
)

const maxMetricBytes = 64 * 1024

func readBounded(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxMetricBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxMetricBytes {
		return "", fmt.Errorf("metric exceeds bound")
	}
	return string(data), nil
}

func parseCPU(input string) (Counters, bool) {
	line, _, _ := strings.Cut(input, "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return Counters{}, false
	}
	var c Counters
	for i, field := range f[1:min(len(f), 9)] {
		n, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return Counters{}, false
		}
		if ^uint64(0)-c.Total < n {
			return Counters{}, false
		}
		c.Total += n
		if i == 3 || i == 4 {
			c.Idle += n
		}
	}
	return c, c.Total > 0 && c.Idle <= c.Total
}

// Parse only the fixed aggregate fields used by the dashboard. Duplicate,
// malformed or overflowing fields are unavailable rather than guessed.
func parseMemoryCapacity(input string) (Capacity, Capacity) {
	const ramSource = "Linux MemAvailable / MemTotal"
	const swapSource = "Linux SwapFree / SwapTotal"
	wanted := map[string]bool{"MemTotal:": true, "MemAvailable:": true, "SwapTotal:": true, "SwapFree:": true}
	seen := map[string]bool{}
	counters := map[string]uint64{}
	for _, line := range strings.Split(input, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || !wanted[f[0]] {
			continue
		}
		key := f[0]
		if seen[key] {
			delete(counters, key)
			continue
		}
		seen[key] = true
		if len(f) != 3 || f[2] != "kB" {
			continue
		}
		n, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil || n > ^uint64(0)/1024 {
			continue
		}
		counters[key] = n * 1024
	}
	ram := unknownCapacity(ramSource, "Memory counters unavailable")
	total, tOK := counters["MemTotal:"]
	available, aOK := counters["MemAvailable:"]
	if tOK && aOK {
		ram = capacity(total, available, nil, ramSource)
	}
	swap := unknownCapacity(swapSource, "Swap counters unavailable")
	st, stOK := counters["SwapTotal:"]
	sf, sfOK := counters["SwapFree:"]
	if stOK && sfOK {
		if st == 0 && sf == 0 {
			zero := uint64(0)
			swap = Capacity{State: "not_configured", TotalBytes: &zero, AvailableBytes: &zero, OccupiedBytes: &zero, Source: swapSource, Reason: "No configured swap capacity"}
		} else if st > 0 && sf <= st {
			used := st - sf
			swap = capacity(st, sf, &used, swapSource)
		} else {
			swap = unknownCapacity(swapSource, "Inconsistent swap counters")
		}
	}
	return ram, swap
}

func ramReading(ram Capacity) Reading {
	const source = "Linux aggregate memory counters"
	if available, ok := capacityPercent(ram, ram.AvailableBytes); ok {
		return value(100-available, source)
	}
	return unavailable(source, "Memory counters unavailable")
}

func parseRAM(input string) Reading {
	ram, _ := parseMemoryCapacity(input)
	return ramReading(ram)
}

const tmpfsMagic uint32 = 0x01021994
const ramfsMagic uint32 = 0x858458f6

// statfs measures the filesystem containing /tmp, not exclusive directory
// contents. A disk-backed filesystem is not a RAM-backed temporary store.
func tmpRAMCapacity(kind uint32, blocks, free, available uint64, blockSize int64) Capacity {
	const source = "Linux /tmp filesystem capacity"
	switch kind {
	case ramfsMagic:
		return Capacity{State: "unbounded", Source: source, Reason: "RAM-backed ramfs does not expose bounded capacity"}
	case tmpfsMagic:
		// Available blocks can differ from free blocks; occupied is total-free.
		if blockSize <= 0 || blocks == 0 || free > blocks || available > free || blocks > ^uint64(0)/uint64(blockSize) {
			return unknownCapacity(source, "Invalid tmpfs capacity counters")
		}
		size := uint64(blockSize)
		used := (blocks - free) * size
		return capacity(blocks*size, available*size, &used, source+" (tmpfs)")
	default:
		return Capacity{State: "not_ram_backed", Source: source, Reason: "Filesystem containing /tmp is not tmpfs or ramfs"}
	}
}

func readPlatform() rawSample {
	r := rawSample{resources: allUnknownCapacity("Kernel counters unavailable"), cpuSource: "Linux aggregate CPU counters", ram: unavailable("Linux aggregate memory counters", "Unavailable"), gpu: unavailable("Linux DRM aggregate GPU busy", "No supported GPU busy counters"), disk: unavailable("Linux root filesystem capacity", "Unavailable")}
	if data, err := readBounded("/proc/stat"); err == nil {
		r.cpu, r.cpuOK = parseCPU(data)
	}
	if data, err := readBounded("/proc/meminfo"); err == nil {
		r.resources.RAM, r.resources.Swap = parseMemoryCapacity(data)
		r.ram = ramReading(r.resources.RAM)
	}
	var busy float64
	count := 0
	// Fixed, bounded DRM indices; only aggregate busy percentage attributes.
	for i := 0; i < 8; i++ {
		data, err := readBounded(fmt.Sprintf("/sys/class/drm/card%d/device/gpu_busy_percent", i))
		if err != nil {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(data), 10, 8)
		if err != nil || n > 100 {
			continue
		}
		busy += float64(n)
		count++
	}
	if count > 0 {
		r.gpu = value(busy/float64(count), fmt.Sprintf("Linux DRM mean busy (%d supported devices)", count))
	}
	var fs syscall.Statfs_t
	if syscall.Statfs("/", &fs) == nil && fs.Blocks > 0 && fs.Bavail <= fs.Blocks {
		r.disk = value(100*float64(fs.Blocks-fs.Bavail)/float64(fs.Blocks), "Linux root filesystem unavailable capacity")
	}
	var tmp syscall.Statfs_t
	if syscall.Statfs("/tmp", &tmp) == nil {
		r.resources.TmpRAM = tmpRAMCapacity(uint32(tmp.Type), tmp.Blocks, tmp.Bfree, tmp.Bavail, int64(tmp.Bsize))
	} else {
		r.resources.TmpRAM = unknownCapacity("Linux /tmp filesystem capacity", "Filesystem counters unavailable")
	}
	r.pressure = readLinuxPressure()
	return r
}

func readLinuxPressure() rawPressure {
	read := func(resource string, full bool) StallReading {
		source := "Linux system PSI " + resource
		if data, err := readBounded("/proc/pressure/" + resource); err == nil {
			return parsePSI(data, source, full)
		}
		return unknownStall(source, "PSI unavailable")
	}
	p := rawPressure{cpu: read("cpu", false), memory: read("memory", true), io: read("io", true), pagingSource: "Linux aggregate vmstat counters"}
	if data, err := readBounded("/proc/vmstat"); err == nil {
		p.paging = parsePaging(data)
	}
	return p
}
