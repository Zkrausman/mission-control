package dashboard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	SchemaVersion = "1"
	MaxProjects   = 50
	MaxRecords    = 250
	MaxHistory    = 25

	VisibilityPublic  = "public"
	VisibilityPrivate = "private"
	VisibilityUnknown = "unknown"

	VisibilitySourceGitHubPublicAPI = "github_public_api"
	VisibilitySourceOwnerSupplied   = "owner_supplied"
)

var (
	shaPattern        = regexp.MustCompile(`^[0-9a-f]{40}$`)
	idPattern         = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	localPathPattern  = regexp.MustCompile(`(?i)(^|[\s"'=])(/[a-z0-9._-]+(/[a-z0-9._-]+)*|[a-z]:\\[^\s\\]+(\\[^\s\\]+)*)`)
	credentialPattern = regexp.MustCompile(`(?i)(gh[pousr]_[A-Za-z0-9_]{12,}|github_pat_[A-Za-z0-9_]{12,}|AKIA[0-9A-Z]{16}|-----BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY-----|\b(token|password|secret|api[_-]?key)\s*[:=]\s*[^\s,;]{8,})`)
)

// Snapshot is a deliberately small allowlist of generic delivery facts. It has
// no arbitrary metadata maps, repository crawler configuration, or commands.
type Snapshot struct {
	Synthetic    bool          `json:"synthetic,omitempty"`
	Version      string        `json:"version"`
	GeneratedAt  string        `json:"generated_at,omitempty"`
	Projects     []Project     `json:"projects"`
	Evidence     []Evidence    `json:"evidence"`
	Reviews      []Review      `json:"reviews"`
	Tasks        []Task        `json:"tasks"`
	Milestones   []Milestone   `json:"milestones,omitempty"`
	Decisions    []Decision    `json:"decisions,omitempty"`
	PullRequests []PullRequest `json:"pull_requests,omitempty"`
}

type Project struct {
	ID                   string      `json:"id"`
	Name                 string      `json:"name"`
	Description          string      `json:"description,omitempty"`
	HeadSHA              string      `json:"head_sha,omitempty"`
	ObservedAt           string      `json:"observed_at,omitempty"`
	Visibility           string      `json:"visibility,omitempty"`
	VisibilityObservedAt string      `json:"visibility_observed_at,omitempty"`
	VisibilitySource     string      `json:"visibility_source,omitempty"`
	Provenance           *Provenance `json:"provenance,omitempty"`
}

type Provenance struct {
	Source    string `json:"source"`
	Reference string `json:"reference,omitempty"`
}

type Evidence struct {
	ID         string     `json:"id"`
	ProjectID  string     `json:"project_id"`
	Kind       string     `json:"kind"`
	HeadSHA    string     `json:"head_sha,omitempty"`
	Name       string     `json:"name"`
	Status     string     `json:"status"`
	ObservedAt string     `json:"observed_at,omitempty"`
	QueuedAt   string     `json:"queued_at,omitempty"`
	StartedAt  string     `json:"started_at,omitempty"`
	Provenance Provenance `json:"provenance"`
}

type Review struct {
	ID         string     `json:"id"`
	ProjectID  string     `json:"project_id"`
	Title      string     `json:"title"`
	Status     string     `json:"status"`
	ObservedAt string     `json:"observed_at,omitempty"`
	Provenance Provenance `json:"provenance"`
}

type Task struct {
	ID           string      `json:"id"`
	ProjectID    string      `json:"project_id"`
	Title        string      `json:"title"`
	Status       string      `json:"status"`
	UpdatedAt    string      `json:"updated_at,omitempty"`
	StalledSince string      `json:"stalled_since,omitempty"`
	History      []TaskEvent `json:"history,omitempty"`
	Provenance   Provenance  `json:"provenance"`
}

// TaskEvent is an explicit owner-supplied observation, not inferred activity.
type TaskEvent struct {
	Timestamp  string     `json:"timestamp"`
	Status     string     `json:"status"`
	Note       string     `json:"note,omitempty"`
	Provenance Provenance `json:"provenance"`
}

// ReadSnapshot reads only the path explicitly supplied by the operator and
// rejects oversized, malformed, trailing, unknown, or invalid data.
func ReadSnapshot(path string, maxBytes int64) (Snapshot, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Snapshot{}, fmt.Errorf("stat snapshot: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Snapshot{}, fmt.Errorf("snapshot must be a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return Snapshot{}, fmt.Errorf("open snapshot: %w", err)
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return Snapshot{}, fmt.Errorf("snapshot must be a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return Snapshot{}, fmt.Errorf("read snapshot: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return Snapshot{}, fmt.Errorf("snapshot exceeds %d bytes", maxBytes)
	}
	snapshot, err := DecodeSnapshot(data)
	if err != nil {
		return Snapshot{}, err
	}
	return snapshot, nil
}

func DecodeSnapshot(data []byte) (Snapshot, error) {
	if !utf8.Valid(data) {
		return Snapshot{}, fmt.Errorf("decode snapshot: input must be valid UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var snapshot Snapshot
	if err := decoder.Decode(&snapshot); err != nil {
		return Snapshot{}, fmt.Errorf("decode snapshot: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return Snapshot{}, fmt.Errorf("decode snapshot: unexpected trailing JSON value")
		}
		return Snapshot{}, fmt.Errorf("decode snapshot: %w", err)
	}
	if err := snapshot.Validate(time.Now()); err != nil {
		return Snapshot{}, fmt.Errorf("invalid snapshot: %w", err)
	}
	return snapshot, nil
}

func (s Snapshot) Validate(now time.Time) error {
	if s.Version != SchemaVersion {
		return fmt.Errorf("version must be %q", SchemaVersion)
	}
	if len(s.Projects) > MaxProjects {
		return fmt.Errorf("projects exceeds limit of %d", MaxProjects)
	}
	if len(s.Evidence) > MaxRecords || len(s.Reviews) > MaxRecords || len(s.Tasks) > MaxRecords {
		return fmt.Errorf("evidence, reviews, and tasks are limited to %d records each", MaxRecords)
	}
	if s.GeneratedAt != "" {
		if err := validateTimestamp("generated_at", s.GeneratedAt, now); err != nil {
			return err
		}
	}

	projectIDs := make(map[string]struct{}, len(s.Projects))
	for i, project := range s.Projects {
		if err := validateID(fmt.Sprintf("projects[%d].id", i), project.ID); err != nil {
			return err
		}
		if _, exists := projectIDs[project.ID]; exists {
			return fmt.Errorf("duplicate project id %q", project.ID)
		}
		projectIDs[project.ID] = struct{}{}
		if err := validateOptionalTimestamp(fmt.Sprintf("projects[%d].observed_at", i), project.ObservedAt, now); err != nil {
			return err
		}
		if err := validateProjectVisibility(i, project, now); err != nil {
			return err
		}
		if project.Provenance != nil {
			if err := validateText(fmt.Sprintf("projects[%d].provenance.source", i), project.Provenance.Source, 80, true); err != nil {
				return err
			}
			if err := validateText(fmt.Sprintf("projects[%d].provenance.reference", i), project.Provenance.Reference, 240, false); err != nil {
				return err
			}
		}
		if project.HeadSHA != "" && !shaPattern.MatchString(project.HeadSHA) {
			return fmt.Errorf("projects[%d].head_sha must be a full lowercase 40-character SHA", i)
		}
		if err := validateText(fmt.Sprintf("projects[%d].name", i), project.Name, 140, true); err != nil {
			return err
		}
		if err := validateText(fmt.Sprintf("projects[%d].description", i), project.Description, 350, false); err != nil {
			return err
		}
	}

	seen := make(map[string]struct{}, len(s.Evidence)+len(s.Reviews)+len(s.Tasks))
	for i, evidence := range s.Evidence {
		prefix := fmt.Sprintf("evidence[%d]", i)
		if err := validateRecordBase(prefix, evidence.ID, evidence.ProjectID, projectIDs, evidence.Provenance, seen); err != nil {
			return err
		}
		if evidence.Kind != "ci" && evidence.Kind != "test" {
			return fmt.Errorf("%s.kind must be ci or test", prefix)
		}
		if err := validateText(prefix+".name", evidence.Name, 240, true); err != nil {
			return err
		}
		if evidence.HeadSHA != "" && !shaPattern.MatchString(evidence.HeadSHA) {
			return fmt.Errorf("%s.head_sha must be a full lowercase 40-character SHA", prefix)
		}
		if !oneOf(evidence.Status, "passed", "failed", "running", "pending", "skipped", "neutral", "cancelled", "unknown") {
			return fmt.Errorf("%s.status is invalid", prefix)
		}
		if err := validateOrderedDates(prefix, now, lifecycleField{"queued_at", evidence.QueuedAt}, lifecycleField{"started_at", evidence.StartedAt}, lifecycleField{"observed_at", evidence.ObservedAt}); err != nil {
			return err
		}
	}
	for i, review := range s.Reviews {
		prefix := fmt.Sprintf("reviews[%d]", i)
		if err := validateRecordBase(prefix, review.ID, review.ProjectID, projectIDs, review.Provenance, seen); err != nil {
			return err
		}
		if err := validateText(prefix+".title", review.Title, 240, true); err != nil {
			return err
		}
		if !oneOf(review.Status, "approved", "changes_requested", "pending", "unknown") {
			return fmt.Errorf("%s.status is invalid", prefix)
		}
		if err := validateOptionalTimestamp(prefix+".observed_at", review.ObservedAt, now); err != nil {
			return err
		}
	}
	for i, task := range s.Tasks {
		prefix := fmt.Sprintf("tasks[%d]", i)
		if err := validateRecordBase(prefix, task.ID, task.ProjectID, projectIDs, task.Provenance, seen); err != nil {
			return err
		}
		if err := validateText(prefix+".title", task.Title, 160, true); err != nil {
			return err
		}
		if !oneOf(task.Status, "open", "in_progress", "stalled", "awaiting_owner", "done", "unknown") {
			return fmt.Errorf("%s.status is invalid", prefix)
		}
		if err := validateOptionalTimestamp(prefix+".updated_at", task.UpdatedAt, now); err != nil {
			return err
		}
		if err := validateOptionalTimestamp(prefix+".stalled_since", task.StalledSince, now); err != nil {
			return err
		}
		if len(task.History) > MaxHistory {
			return fmt.Errorf("%s.history exceeds %d events", prefix, MaxHistory)
		}
		var previous time.Time
		for j, event := range task.History {
			field := fmt.Sprintf("%s.history[%d]", prefix, j)
			if !oneOf(event.Status, "open", "in_progress", "stalled", "awaiting_owner", "done", "unknown") {
				return fmt.Errorf("%s.status is invalid", field)
			}
			if err := validateTimestamp(field+".timestamp", event.Timestamp, now); err != nil {
				return err
			}
			date, _ := time.Parse(time.RFC3339, event.Timestamp)
			if !date.After(previous) {
				return fmt.Errorf("%s must follow previous event chronologically", field)
			}
			previous = date
			if err := validateText(field+".note", event.Note, 240, false); err != nil {
				return err
			}
			if err := validateText(field+".provenance.source", event.Provenance.Source, 80, true); err != nil {
				return err
			}
			if err := validateText(field+".provenance.reference", event.Provenance.Reference, 240, false); err != nil {
				return err
			}
		}
		if len(task.History) > 0 {
			last := task.History[len(task.History)-1]
			updated, err := time.Parse(time.RFC3339, task.UpdatedAt)
			if err != nil || !updated.Equal(previous) || last.Status != task.Status || last.Provenance != task.Provenance {
				return fmt.Errorf("%s current status, update timestamp and provenance must match latest history event", prefix)
			}
		}
		if task.StalledSince != "" && task.UpdatedAt != "" {
			stalled, _ := time.Parse(time.RFC3339, task.StalledSince)
			updated, _ := time.Parse(time.RFC3339, task.UpdatedAt)
			if stalled.After(updated) {
				return fmt.Errorf("%s.stalled_since follows updated_at", prefix)
			}
		}
		if task.StalledSince != "" && task.Status != "stalled" {
			return fmt.Errorf("%s.stalled_since is only valid for stalled tasks", prefix)
		}
	}
	if err := validateMilestones(s, projectIDs, seen, now); err != nil {
		return err
	}
	if err := validateDecisions(s, projectIDs, seen, now); err != nil {
		return err
	}
	return validatePullRequests(s, projectIDs, seen, now)
}

func validateProjectVisibility(index int, project Project, now time.Time) error {
	prefix := fmt.Sprintf("projects[%d]", index)
	if project.Visibility == "" {
		if project.VisibilityObservedAt != "" || project.VisibilitySource != "" {
			return fmt.Errorf("%s visibility metadata requires an explicit visibility state", prefix)
		}
		return nil // Older snapshots have no visibility observation and remain unknown.
	}
	if !oneOf(project.Visibility, VisibilityPublic, VisibilityPrivate, VisibilityUnknown) {
		return fmt.Errorf("%s.visibility is invalid", prefix)
	}
	if err := validateTimestamp(prefix+".visibility_observed_at", project.VisibilityObservedAt, now); err != nil {
		return err
	}
	if !oneOf(project.VisibilitySource, VisibilitySourceGitHubPublicAPI, VisibilitySourceOwnerSupplied) {
		return fmt.Errorf("%s.visibility_source is invalid", prefix)
	}
	if project.VisibilitySource == VisibilitySourceGitHubPublicAPI && project.Visibility != VisibilityPublic {
		return fmt.Errorf("%s GitHub public API visibility must be public", prefix)
	}
	if project.Visibility == VisibilityPrivate && project.VisibilitySource != VisibilitySourceOwnerSupplied {
		return fmt.Errorf("%s private visibility must come from owner-supplied metadata", prefix)
	}
	return nil
}

func validateRecordBase(prefix, id, projectID string, projectIDs map[string]struct{}, provenance Provenance, seen map[string]struct{}) error {
	if err := validateID(prefix+".id", id); err != nil {
		return err
	}
	if _, exists := seen[id]; exists {
		return fmt.Errorf("duplicate record id %q", id)
	}
	seen[id] = struct{}{}
	if _, exists := projectIDs[projectID]; !exists {
		return fmt.Errorf("%s.project_id references unknown project %q", prefix, projectID)
	}
	if err := validateText(prefix+".provenance.source", provenance.Source, 80, true); err != nil {
		return err
	}
	return validateText(prefix+".provenance.reference", provenance.Reference, 240, false)
}

func validateID(field, value string) error {
	if !idPattern.MatchString(value) {
		return fmt.Errorf("%s must be 1-64 letters, digits, dots, dashes, or underscores and start with a letter or digit", field)
	}
	return nil
}

func validateText(field, value string, max int, required bool) error {
	if required && strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", field)
	}
	if len(value) > max {
		return fmt.Errorf("%s exceeds %d bytes", field, max)
	}
	for _, r := range value {
		if r < 0x20 && r != '\n' && r != '\t' {
			return fmt.Errorf("%s contains a control character", field)
		}
	}
	if localPathPattern.MatchString(value) {
		return fmt.Errorf("%s must not contain a local filesystem path", field)
	}
	if credentialPattern.MatchString(value) {
		return fmt.Errorf("%s resembles a credential; remove it before importing", field)
	}
	return nil
}

func validateOptionalTimestamp(field, value string, now time.Time) error {
	if value == "" {
		return nil
	}
	return validateTimestamp(field, value, now)
}

func validateTimestamp(field, value string, now time.Time) error {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return fmt.Errorf("%s must be RFC3339: %w", field, err)
	}
	if parsed.After(now.Add(5 * time.Minute)) {
		return fmt.Errorf("%s is more than five minutes in the future", field)
	}
	return nil
}

func oneOf(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
