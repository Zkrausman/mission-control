package dashboard

import (
	"fmt"
	"regexp"
	"time"
)

type LinearSnapshot struct {
	Status     string         `json:"linear_status,omitempty"`
	ObservedAt string         `json:"observed_at"`
	Complete   bool           `json:"complete"`
	Tickets    []LinearTicket `json:"tickets"`
}

type LinearTicket struct {
	CompletedAt string   `json:"completedAt,omitempty"`
	UpdatedAt   string   `json:"updatedAt,omitempty"`
	Completed   bool     `json:"completed,omitempty"`
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Status      string   `json:"status"`
	Labels      []string `json:"labels"`
	ParentID    string   `json:"parentId"`
	BlockedBy   []string `json:"blockedBy"`
}

var fleetID = regexp.MustCompile(`^FLEET-[1-9][0-9]{0,8}$`)

// Preserve missing relation lists (null) and unresolved targets so the panel
// can display the rest of the observation without certifying completeness.
func (l *LinearSnapshot) validate() error {
	if !oneOf(l.Status, "", "ok", "stale", "unconfigured") {
		return fmt.Errorf("invalid Linear status")
	}
	if len(l.Tickets) > MaxRecords {
		return fmt.Errorf("too many Linear tickets")
	}
	if err := validateText("linear.observed_at", l.ObservedAt, 48, false); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, t := range l.Tickets {
		if !fleetID.MatchString(t.ID) || seen[t.ID] || len(t.Labels) > 32 || len(t.BlockedBy) > MaxRecords {
			return fmt.Errorf("invalid Linear identity or list size")
		}
		seen[t.ID] = true
		if t.CompletedAt != "" {
			if _, err := time.Parse(time.RFC3339Nano, t.CompletedAt); err != nil {
				return fmt.Errorf("invalid Linear completion time")
			}
		}
		if t.UpdatedAt != "" {
			if _, err := time.Parse(time.RFC3339, t.UpdatedAt); err != nil {
				return fmt.Errorf("invalid Linear update time")
			}
		}
		if err := validateText("linear.title", t.Title, 512, true); err != nil {
			return err
		}
		if err := validateText("linear.status", t.Status, 80, true); err != nil {
			return err
		}
		for _, label := range t.Labels {
			if err := validateText("linear.label", label, 80, true); err != nil {
				return err
			}
		}
		if t.ParentID != "" && !idPattern.MatchString(t.ParentID) {
			return fmt.Errorf("invalid Linear parent")
		}
		for _, id := range t.BlockedBy {
			if id != "" && !idPattern.MatchString(id) {
				return fmt.Errorf("invalid Linear blocker")
			}
		}
	}
	return nil
}
