package dashboard

import (
	"fmt"
	"time"
)

// PullRequest is one explicitly supplied lifecycle observation. Missing dates
// remain unknown; this is not a complete repository ledger.
type PullRequest struct {
	ID                string     `json:"id"`
	ProjectID         string     `json:"project_id"`
	Title             string     `json:"title"`
	Status            string     `json:"status"`
	OpenedAt          string     `json:"opened_at,omitempty"`
	MergedAt          string     `json:"merged_at,omitempty"`
	ReviewRequestedAt string     `json:"review_requested_at,omitempty"`
	ReviewedAt        string     `json:"reviewed_at,omitempty"`
	Provenance        Provenance `json:"provenance"`
}

func validateOrderedDates(prefix string, now time.Time, fields ...struct{ name, value string }) error {
	var previous time.Time
	for _, f := range fields {
		if err := validateOptionalTimestamp(prefix+"."+f.name, f.value, now); err != nil {
			return err
		}
		if f.value == "" {
			continue
		}
		at, _ := time.Parse(time.RFC3339, f.value)
		if !previous.IsZero() && at.Before(previous) {
			return fmt.Errorf("%s.%s precedes earlier lifecycle timestamp", prefix, f.name)
		}
		previous = at
	}
	return nil
}

type lifecycleField = struct{ name, value string }

func validatePullRequests(s Snapshot, projectIDs map[string]struct{}, seen map[string]struct{}, now time.Time) error {
	if len(s.PullRequests) > MaxRecords {
		return fmt.Errorf("pull_requests exceeds %d", MaxRecords)
	}
	for i, p := range s.PullRequests {
		prefix := fmt.Sprintf("pull_requests[%d]", i)
		if err := validateRecordBase(prefix, p.ID, p.ProjectID, projectIDs, p.Provenance, seen); err != nil {
			return err
		}
		if err := validateText(prefix+".title", p.Title, 240, true); err != nil {
			return err
		}
		if !oneOf(p.Status, "open", "merged", "closed", "unknown") {
			return fmt.Errorf("%s.status is invalid", prefix)
		}
		if p.MergedAt != "" && p.Status != "merged" {
			return fmt.Errorf("%s.merged_at requires merged status", prefix)
		}
		if err := validateOrderedDates(prefix, now, lifecycleField{"opened_at", p.OpenedAt}, lifecycleField{"review_requested_at", p.ReviewRequestedAt}, lifecycleField{"reviewed_at", p.ReviewedAt}, lifecycleField{"merged_at", p.MergedAt}); err != nil {
			return err
		}
	}
	return nil
}
