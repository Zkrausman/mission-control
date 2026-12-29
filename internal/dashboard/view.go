package dashboard

import (
	"sync"
	"time"

	"mission-control/internal/buildinfo"
)

// RevisionEvidence is a per-record interpretation, never a release readiness claim.
type RevisionEvidence struct {
	Relation      string `json:"relation"`
	CurrentStatus string `json:"current_status"`
}

func RevisionStatuses(s Snapshot) map[string]RevisionEvidence {
	heads := make(map[string]string, len(s.Projects))
	for _, p := range s.Projects {
		heads[p.ID] = p.HeadSHA
	}
	result := make(map[string]RevisionEvidence, len(s.Evidence))
	for _, e := range s.Evidence {
		v := RevisionEvidence{Relation: "unknown", CurrentStatus: "unknown"}
		if e.HeadSHA != "" && heads[e.ProjectID] != "" {
			if e.HeadSHA == heads[e.ProjectID] {
				v.Relation = "current"
				v.CurrentStatus = e.Status
			} else {
				v.Relation = "historical"
			}
		}
		result[e.ID] = v
	}
	return result
}

// Build identifies the server separately from the v1 view and snapshot schemas.
type Build struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

func serverBuild() Build {
	d := buildinfo.Info()
	return Build{Version: d.Version, Commit: d.Commit}
}

// View is the stable machine-readable representation used by the human UI.
type View struct {
	Build            Build                       `json:"build"`
	Version          string                      `json:"version"`
	Snapshot         Snapshot                    `json:"snapshot"`
	RevisionEvidence map[string]RevisionEvidence `json:"revision_evidence"`
	LastGoodAt       string                      `json:"last_good_at"`
	LastAttemptAt    string                      `json:"last_attempt_at"`
	RefreshState     string                      `json:"refresh_state"`
	Stale            bool                        `json:"stale"`
}

type Store struct {
	mu                    sync.Mutex
	snapshot              Snapshot
	load                  func() (Snapshot, error)
	clock                 func() time.Time
	lastGood, lastAttempt time.Time
	state                 string
}

func NewStore(s Snapshot, load func() (Snapshot, error), clock func() time.Time) *Store {
	now := clock()
	return &Store{snapshot: s, load: load, clock: clock, lastGood: now, lastAttempt: now, state: "ready"}
}

// Refresh attempts one read of the configured snapshot. Concurrent calls and
// calls within one second of an attempt return the existing state.
func (s *Store) Refresh() {
	s.mu.Lock()
	now := s.clock()
	if s.load == nil || s.state == "refreshing" || now.Sub(s.lastAttempt) < time.Second {
		s.mu.Unlock()
		return
	}
	s.state = "refreshing"
	s.lastAttempt = now
	s.mu.Unlock()
	fresh, err := s.load()
	if err == nil {
		err = fresh.Validate(s.clock())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.state = "failed"
		return
	}
	s.snapshot = fresh
	s.lastGood = s.clock()
	s.state = "ready"
}

func (s *Store) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	generated, err := time.Parse(time.RFC3339, s.snapshot.GeneratedAt)
	stale := s.state != "ready" || err != nil || now.Sub(generated) > 24*time.Hour
	return View{Build: serverBuild(), Version: "1", Snapshot: s.snapshot, RevisionEvidence: RevisionStatuses(s.snapshot), LastGoodAt: s.lastGood.UTC().Format(time.RFC3339), LastAttemptAt: s.lastAttempt.UTC().Format(time.RFC3339), RefreshState: s.state, Stale: stale}
}
