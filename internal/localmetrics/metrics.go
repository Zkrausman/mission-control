package localmetrics

import (
	"sync"
	"time"
)

type Reading struct {
	Percent *float64 `json:"percent"`
	Source  string   `json:"source"`
	Reason  string   `json:"reason,omitempty"`
}

type Sample struct {
	Enabled    bool             `json:"enabled"`
	ObservedAt string           `json:"observed_at,omitempty"`
	CPU        Reading          `json:"cpu"`
	RAM        Reading          `json:"ram"`
	GPU        Reading          `json:"gpu"`
	Disk       Reading          `json:"disk"`
	Pressure   Pressure         `json:"pressure"`
	Resources  ResourceCapacity `json:"resources"`
}

type Counters struct{ Total, Idle uint64 }
type rawSample struct {
	cpu            Counters
	cpuOK          bool
	cpuSource      string
	ram, gpu, disk Reading
	pressure       rawPressure
	resources      ResourceCapacity
}

type Sampler struct {
	mu             sync.Mutex
	read           func() rawSample
	clock          func() time.Time
	previous       Counters
	previousOK     bool
	previousPaging pagingCounters
	last           time.Time
	cached         Sample
}

func New() *Sampler { return &Sampler{read: readPlatform, clock: time.Now} }
func Disabled() Sample {
	u := Reading{Source: "Local OS", Reason: "Disabled by operator"}
	return Sample{CPU: u, RAM: u, GPU: u, Disk: u, Pressure: disabledPressure(), Resources: allUnknownCapacity("Disabled by operator")}
}
func value(v float64, source string) Reading {
	if v < 0 || v > 100 {
		return Reading{Source: source, Reason: "Invalid percentage"}
	}
	return Reading{Percent: &v, Source: source}
}
func unavailable(source, reason string) Reading { return Reading{Source: source, Reason: reason} }

func (s *Sampler) Read() Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	if !s.last.IsZero() && now.Sub(s.last) < 2*time.Second {
		return s.cached
	}
	r := s.read()
	source := r.cpuSource
	if source == "" {
		source = "Local aggregate CPU counters"
	}
	cpu := unavailable(source, "CPU sample unavailable")
	if r.cpuOK {
		cpu = unavailable(source, "Awaiting second sample")
		if s.previousOK {
			cpu = unavailable(source, "Counters did not advance or reset")
			if r.cpu.Total > s.previous.Total && r.cpu.Idle >= s.previous.Idle {
				total := r.cpu.Total - s.previous.Total
				idle := r.cpu.Idle - s.previous.Idle
				if idle <= total {
					cpu = value(100*float64(total-idle)/float64(total), source)
				}
			}
		}
	}
	pressure := pressureSample(r.pressure, s.previousPaging, now.Sub(s.last), now, s.cached.Pressure.History)
	s.previousPaging = r.pressure.paging
	s.previous = r.cpu
	s.previousOK = r.cpuOK
	s.last = now
	r.resources.Headroom = memoryHeadroom(r.resources, pressure.Memory)
	s.cached = Sample{Enabled: true, ObservedAt: now.UTC().Format(time.RFC3339), CPU: cpu, RAM: r.ram, GPU: r.gpu, Disk: r.disk, Pressure: pressure, Resources: r.resources}
	return s.cached
}
