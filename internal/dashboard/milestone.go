package dashboard

import (
	"fmt"
	"time"
)

const MaxMilestones = 100
const MaxDependencies = 12

// Milestone and its history are owner-supplied observations persisted in the
// configured snapshot. Dependencies express declared work ordering only.
type Milestone struct {
	ID         string      `json:"id"`
	ProjectID  string      `json:"project_id"`
	Title      string      `json:"title"`
	Status     string      `json:"status"`
	ObservedAt string      `json:"observed_at,omitempty"`
	DueAt      string      `json:"due_at,omitempty"`
	DependsOn  []string    `json:"depends_on,omitempty"`
	History    []TaskEvent `json:"history,omitempty"`
	Provenance Provenance  `json:"provenance"`
}

func validateMilestones(s Snapshot, projectIDs map[string]struct{}, seen map[string]struct{}, now time.Time) error {
	if len(s.Milestones) > MaxMilestones {
		return fmt.Errorf("milestones exceeds %d", MaxMilestones)
	}
	ids := make(map[string]Milestone, len(s.Milestones))
	for i, m := range s.Milestones {
		field := fmt.Sprintf("milestones[%d]", i)
		if err := validateRecordBase(field, m.ID, m.ProjectID, projectIDs, m.Provenance, seen); err != nil {
			return err
		}
		if err := validateText(field+".title", m.Title, 160, true); err != nil {
			return err
		}
		if !oneOf(m.Status, "open", "in_progress", "stalled", "awaiting_owner", "done", "unknown") {
			return fmt.Errorf("%s.status is invalid", field)
		}
		if err := validateOptionalTimestamp(field+".observed_at", m.ObservedAt, now); err != nil {
			return err
		}
		if m.DueAt != "" {
			if _, err := time.Parse(time.RFC3339, m.DueAt); err != nil {
				return fmt.Errorf("%s.due_at must be RFC3339", field)
			}
		}
		if len(m.DependsOn) > MaxDependencies {
			return fmt.Errorf("%s.depends_on exceeds %d", field, MaxDependencies)
		}
		if len(m.History) > MaxHistory {
			return fmt.Errorf("%s.history exceeds %d", field, MaxHistory)
		}
		previous := time.Time{}
		for j, event := range m.History {
			prefix := fmt.Sprintf("%s.history[%d]", field, j)
			if !oneOf(event.Status, "open", "in_progress", "stalled", "awaiting_owner", "done", "unknown") {
				return fmt.Errorf("%s.status is invalid", prefix)
			}
			if err := validateTimestamp(prefix+".timestamp", event.Timestamp, now); err != nil {
				return err
			}
			at, _ := time.Parse(time.RFC3339, event.Timestamp)
			if !at.After(previous) {
				return fmt.Errorf("%s must follow previous event", prefix)
			}
			previous = at
			if err := validateText(prefix+".note", event.Note, 240, false); err != nil {
				return err
			}
			if err := validateText(prefix+".provenance.source", event.Provenance.Source, 80, true); err != nil {
				return err
			}
			if err := validateText(prefix+".provenance.reference", event.Provenance.Reference, 240, false); err != nil {
				return err
			}
		}
		if len(m.History) > 0 {
			last := m.History[len(m.History)-1]
			observed, err := time.Parse(time.RFC3339, m.ObservedAt)
			if err != nil || !observed.Equal(previous) || last.Status != m.Status || last.Provenance != m.Provenance {
				return fmt.Errorf("%s current observation must match latest history", field)
			}
		}
		ids[m.ID] = m
	}
	colors := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		if colors[id] == 1 {
			return fmt.Errorf("milestone dependency cycle")
		}
		if colors[id] == 2 {
			return nil
		}
		colors[id] = 1
		used := map[string]bool{}
		for _, dep := range ids[id].DependsOn {
			if _, ok := ids[dep]; !ok {
				return fmt.Errorf("milestone dependency references unknown ID")
			}
			if used[dep] {
				return fmt.Errorf("duplicate milestone dependency")
			}
			used[dep] = true
			if err := visit(dep); err != nil {
				return err
			}
		}
		colors[id] = 2
		return nil
	}
	for _, m := range s.Milestones {
		if err := visit(m.ID); err != nil {
			return err
		}
	}
	return nil
}
