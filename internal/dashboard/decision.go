package dashboard

import (
	"fmt"
	"regexp"
	"time"
)

const MaxDecisions = 100

// Decision is an explicitly supplied observation of an owner ask. It contains
// no executable action and does not confer approval authority.
type Decision struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"project_id"`
	Title       string     `json:"title"`
	Rationale   string     `json:"rationale"`
	Scope       string     `json:"scope"`
	Status      string     `json:"status"`
	ObservedAt  string     `json:"observed_at,omitempty"`
	Provenance  Provenance `json:"provenance"`
	ApprovalURL string     `json:"approval_url,omitempty"`
}

// The operator supplies an existing official page. We validate its exact
// shape and never contact it or submit an approval.
var approvalSurfacePattern = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9][A-Za-z0-9._-]{0,99}/(pull|actions/runs)/[1-9][0-9]{0,18}$`)

func validateDecisions(s Snapshot, projectIDs map[string]struct{}, seen map[string]struct{}, now time.Time) error {
	if len(s.Decisions) > MaxDecisions {
		return fmt.Errorf("decisions exceeds %d", MaxDecisions)
	}
	for i, d := range s.Decisions {
		field := fmt.Sprintf("decisions[%d]", i)
		if err := validateRecordBase(field, d.ID, d.ProjectID, projectIDs, d.Provenance, seen); err != nil {
			return err
		}
		if err := validateText(field+".title", d.Title, 160, true); err != nil {
			return err
		}
		if err := validateText(field+".rationale", d.Rationale, 500, true); err != nil {
			return err
		}
		if err := validateText(field+".scope", d.Scope, 350, true); err != nil {
			return err
		}
		if !oneOf(d.Status, "pending", "approved", "declined", "completed") {
			return fmt.Errorf("%s.status is invalid", field)
		}
		if err := validateOptionalTimestamp(field+".observed_at", d.ObservedAt, now); err != nil {
			return err
		}
		if d.ApprovalURL != "" && !approvalSurfacePattern.MatchString(d.ApprovalURL) {
			return fmt.Errorf("%s.approval_url must be an exact HTTPS GitHub pull request or Actions run page", field)
		}
	}
	return nil
}
