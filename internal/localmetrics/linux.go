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

func parseRAM(input string) Reading {
	const source = "Linux aggregate memory counters"
	var total, available uint64
	found := false
	for _, line := range strings.Split(input, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[2] != "kB" {
			continue
		}
		n, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			continue
		}
		if f[0] == "MemTotal:" {
			total = n
		}
		if f[0] == "MemAvailable:" {
			available = n
			found = true
		}
	}
	if total == 0 || !found || available > total {
		return unavailable(source, "Memory counters unavailable")
	}
	return value(100*float64(total-available)/float64(total), source)
}

func readPlatform() rawSample {
	r := rawSample{cpuSource: "Linux aggregate CPU counters", ram: unavailable("Linux aggregate memory counters", "Unavailable"), gpu: unavailable("Linux DRM aggregate GPU busy", "No supported GPU busy counters"), disk: unavailable("Linux root filesystem capacity", "Unavailable")}
	if data, err := readBounded("/proc/stat"); err == nil {
		r.cpu, r.cpuOK = parseCPU(data)
	}
	if data, err := readBounded("/proc/meminfo"); err == nil {
		r.ram = parseRAM(data)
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
