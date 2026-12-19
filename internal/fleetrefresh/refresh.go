// Package fleetrefresh builds a reviewed candidate from explicitly supplied
// GitHub projects and the existing validated fleet signals. It never writes
// state or manages credentials.
package fleetrefresh

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"

	"mission-control/internal/dashboard"
	"mission-control/internal/githubmeta"
)

var (
	roles  = []string{"Gelt", "Brain", "Mission Control"}
	sha    = regexp.MustCompile(`^[0-9a-f]{40}$`)
	branch = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9/._-]{0,199}$`)
)

// Source names a project in the existing snapshot and its explicitly approved
// repository. Repository names are provided by the operator and are not saved.
type Source struct{ Project, Repository string }

func ParseSources(values []string) ([]Source, error) {
	if len(values) != len(roles) {
		return nil, fmt.Errorf("supply exactly one repository for each of Gelt, Brain and Mission Control")
	}
	out := make([]Source, 0, len(roles))
	usedRoles, usedRepos := map[string]bool{}, map[string]bool{}
	for _, value := range values {
		project, repo, ok := strings.Cut(value, "=")
		if !ok {
			return nil, fmt.Errorf("project must be NAME=OWNER/REPOSITORY")
		}
		canonical := ""
		for _, role := range roles {
			if strings.EqualFold(strings.TrimSpace(project), role) {
				canonical = role
			}
		}
		_, _, err := githubmeta.ParseRepository(repo)
		if canonical == "" || err != nil || usedRoles[canonical] || usedRepos[strings.ToLower(repo)] {
			return nil, fmt.Errorf("invalid or duplicate project mapping")
		}
		usedRoles[canonical], usedRepos[strings.ToLower(repo)] = true, true
		out = append(out, Source{canonical, repo})
	}
	sort.Slice(out, func(i, j int) bool { return roleIndex(out[i].Project) < roleIndex(out[j].Project) })
	return out, nil
}
func roleIndex(role string) int {
	for i, r := range roles {
		if r == role {
			return i
		}
	}
	return len(roles)
}

type Reader interface {
	Get(context.Context, string, string, any) error
}

// GitHubCLI uses the operator's existing gh session. Only explicit GET routes
// and field projections are passed to it. No raw responses or errors are kept.
type GitHubCLI struct{}

func (GitHubCLI) Get(ctx context.Context, route, projection string, dst any) error {
	cmd := exec.CommandContext(ctx, "gh", "api", "--hostname", "github.com", "--method", "GET", "--jq", projection, route)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	cmd.Stderr = io.Discard
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("GitHub read unavailable")
	}
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("GitHub read unavailable")
	}
	const limit = 256 << 10
	body, readErr := io.ReadAll(io.LimitReader(pipe, limit+1))
	if readErr != nil || len(body) > limit {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if readErr != nil || waitErr != nil || len(body) > limit {
		return fmt.Errorf("GitHub read unavailable")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	if decoder.Decode(dst) != nil {
		return fmt.Errorf("GitHub response invalid")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return fmt.Errorf("GitHub response invalid")
	}
	return nil
}

// Optional provider values may be absent or have an unexpected type. They
// become unknown while unused fields are ignored by encoding/json.
type optionalString string

func (s *optionalString) UnmarshalJSON(b []byte) error {
	var v string
	if json.Unmarshal(b, &v) == nil {
		*s = optionalString(v)
	}
	return nil
}

type optionalID int64

func (n *optionalID) UnmarshalJSON(b []byte) error {
	var v int64
	if json.Unmarshal(b, &v) == nil && v > 0 {
		*n = optionalID(v)
	}
	return nil
}

type repository struct {
	FullName      string          `json:"full_name"`
	DefaultBranch optionalString  `json:"default_branch"`
	Private       json.RawMessage `json:"private"`
	Visibility    optionalString  `json:"visibility"`
}
type optionalHead struct {
	SHA optionalString `json:"sha"`
}

func (h *optionalHead) UnmarshalJSON(b []byte) error {
	type plain optionalHead
	var value plain
	if json.Unmarshal(b, &value) == nil {
		*h = optionalHead(value)
	}
	return nil
}

type optionalUser struct {
	Login optionalString `json:"login"`
}

func (u *optionalUser) UnmarshalJSON(b []byte) error {
	type plain optionalUser
	var value plain
	if json.Unmarshal(b, &value) == nil {
		*u = optionalUser(value)
	}
	return nil
}

type ref struct {
	Object optionalHead `json:"object"`
}
type run struct {
	ID         int64          `json:"id"`
	WorkflowID optionalID     `json:"workflow_id"`
	Head       optionalString `json:"head_sha"`
	Status     optionalString `json:"status"`
	Conclusion optionalString `json:"conclusion"`
	Updated    optionalString `json:"updated_at"`
}
type runs struct {
	Total json.RawMessage `json:"total_count"`
	Runs  []run           `json:"workflow_runs"`
}
type pull struct {
	Number  int64          `json:"number"`
	State   optionalString `json:"state"`
	Created optionalString `json:"created_at"`
	Merged  optionalString `json:"merged_at"`
	Head    optionalHead   `json:"head"`
}
type review struct {
	State     optionalString `json:"state"`
	Commit    optionalString `json:"commit_id"`
	Submitted optionalString `json:"submitted_at"`
	User      optionalUser   `json:"user"`
}

const (
	repoProjection   = `{full_name,default_branch,private,visibility}`
	refProjection    = `{object:{sha:(if (.object|type) == "object" then .object.sha else null end)}}`
	runProjection    = `{total_count,workflow_runs:(if (.workflow_runs|type) == "array" then [.workflow_runs[]|{id,workflow_id,head_sha,status,conclusion,updated_at}] else null end)}`
	pullProjection   = `if type == "array" then [.[]|{number,state,created_at,merged_at,head:{sha:(if (.head|type) == "object" then .head.sha else null end)}}] else null end`
	reviewProjection = `if type == "array" then [.[]|{state,commit_id,submitted_at,user:{login:(if (.user|type) == "object" then .user.login else null end)}}] else null end`
)

func normalize(name string) string {
	parts := strings.Split(name, "/")
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToLower(parts[len(parts)-1]))
}
func timestamp(value string, now time.Time) string {
	at, err := time.Parse(time.RFC3339, value)
	if err != nil || at.After(now.Add(5*time.Minute)) {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}
func validSHA(value string) string {
	if sha.MatchString(value) {
		return value
	}
	return ""
}
func recordPrefix(id string) string {
	sum := sha256.Sum256([]byte(id))
	return "gh-" + hex.EncodeToString(sum[:8])
}
func status(value, conclusion string) string {
	switch value {
	case "in_progress":
		return "running"
	case "queued", "requested", "waiting", "pending":
		return "pending"
	case "completed":
		switch conclusion {
		case "success":
			return "passed"
		case "skipped", "neutral", "cancelled":
			return conclusion
		case "failure", "timed_out", "action_required", "startup_failure":
			return "failed"
		}
	}
	return "unknown"
}
func reviewStatus(rows []review, head string, now time.Time) string {
	if head == "" || len(rows) >= 100 {
		return "unknown"
	}
	type decision struct {
		state string
		head  string
		at    time.Time
	}
	latest := map[string]decision{}
	unknown := false
	for _, r := range rows {
		if r.State == "COMMENTED" || r.State == "PENDING" {
			continue
		}
		at, err := time.Parse(time.RFC3339, timestamp(string(r.Submitted), now))
		if r.Commit == "" || r.User.Login == "" || err != nil {
			unknown = true
			continue
		}
		login := strings.ToLower(string(r.User.Login))
		if previous, ok := latest[login]; !ok || !at.Before(previous.at) {
			latest[login] = decision{string(r.State), string(r.Commit), at}
		}
	}
	approved, historicalApproval := false, false
	for _, d := range latest {
		switch d.state {
		case "CHANGES_REQUESTED":
			return "changes_requested"
		case "APPROVED":
			if d.head == head {
				approved = true
			} else {
				historicalApproval = true
			}
		case "DISMISSED":
		default:
			unknown = true
		}
	}
	if unknown {
		return "unknown"
	}
	if approved {
		return "approved"
	}
	if historicalApproval {
		return "unknown"
	}
	return "pending"
}

// Build preserves the supplied non-GitHub fleet signals and PaperDesk
// projection. A failure in any required read rejects the entire candidate.
func Build(ctx context.Context, baseline dashboard.Snapshot, sources []Source, reader Reader, clock func() time.Time) (dashboard.Snapshot, error) {
	values := make([]string, 0, len(sources))
	for _, s := range sources {
		values = append(values, s.Project+"="+s.Repository)
	}
	sources, err := ParseSources(values)
	if err != nil {
		return dashboard.Snapshot{}, err
	}
	if err := baseline.Validate(clock()); err != nil {
		return dashboard.Snapshot{}, fmt.Errorf("existing snapshot is invalid")
	}
	ids := map[string]string{}
	selected := map[string]bool{}
	existingIDs := map[string]bool{}
	for _, p := range baseline.Projects {
		existingIDs[p.ID] = true
	}
	var added []dashboard.Project
	for _, source := range sources {
		for _, p := range baseline.Projects {
			if normalize(p.Name) == normalize(source.Project) {
				if ids[source.Project] != "" {
					return dashboard.Snapshot{}, fmt.Errorf("ambiguous existing project %s", source.Project)
				}
				ids[source.Project], selected[p.ID] = p.ID, true
			}
		}
		if ids[source.Project] == "" {
			id := "fleet-" + normalize(source.Project)
			if existingIDs[id] {
				return dashboard.Snapshot{}, fmt.Errorf("project identity conflict for %s", source.Project)
			}
			ids[source.Project], selected[id], existingIDs[id] = id, true, true
			added = append(added, dashboard.Project{ID: id, Name: source.Project})
		}
	}
	// Copy slices before modifying them. Original source timestamps remain
	// untouched for tasks, decisions, milestones and other projects.
	out := baseline
	out.Projects = append([]dashboard.Project(nil), baseline.Projects...)
	out.Projects = append(out.Projects, added...)
	out.Evidence, out.Reviews, out.PullRequests = nil, nil, nil
	for _, e := range baseline.Evidence {
		if !selected[e.ProjectID] || e.Kind != "ci" {
			out.Evidence = append(out.Evidence, e)
		}
	}
	for _, r := range baseline.Reviews {
		if !selected[r.ProjectID] {
			out.Reviews = append(out.Reviews, r)
		}
	}
	for _, p := range baseline.PullRequests {
		if !selected[p.ProjectID] {
			out.PullRequests = append(out.PullRequests, p)
		}
	}
	for _, source := range sources {
		id := ids[source.Project]
		base := "repos/" + source.Repository
		fail := func() (dashboard.Snapshot, error) {
			return dashboard.Snapshot{}, fmt.Errorf("%s GitHub observations unavailable or invalid", source.Project)
		}
		var repo repository
		if reader.Get(ctx, base, repoProjection, &repo) != nil || !strings.EqualFold(repo.FullName, source.Repository) {
			return fail()
		}
		public := bytes.Equal(bytes.TrimSpace(repo.Private), []byte("false")) && repo.Visibility == "public"
		provenance := func(path string) dashboard.Provenance {
			p := dashboard.Provenance{Source: "GitHub metadata"}
			if public {
				p.Reference = "https://github.com/" + source.Repository + "/" + path
			}
			return p
		}
		head, observed := "", clock().UTC().Format(time.RFC3339)
		defaultBranch := string(repo.DefaultBranch)
		if branch.MatchString(defaultBranch) && !strings.Contains(defaultBranch, "..") && !strings.Contains(defaultBranch, "//") {
			var r ref
			if reader.Get(ctx, base+"/git/ref/heads/"+url.PathEscape(defaultBranch), refProjection, &r) != nil {
				return fail()
			}
			head = validSHA(string(r.Object.SHA))
		}
		for i := range out.Projects {
			if out.Projects[i].ID == id {
				out.Projects[i].HeadSHA, out.Projects[i].ObservedAt = head, observed
				out.Projects[i].Provenance = &dashboard.Provenance{Source: "GitHub metadata"}
			}
		}
		var workflows runs
		route := base + "/actions/runs?per_page=10"
		if head != "" {
			route += "&head_sha=" + head
		}
		if reader.Get(ctx, route, runProjection, &workflows) != nil || workflows.Runs == nil || len(workflows.Runs) > 10 {
			return fail()
		}
		prefix := recordPrefix(id)
		var total int64
		complete := json.Unmarshal(workflows.Total, &total) == nil && total == int64(len(workflows.Runs))
		for _, r := range workflows.Runs {
			if r.ID < 1 {
				return fail()
			}
			name := fmt.Sprintf("CI run %d", r.ID)
			state := "unknown"
			if r.WorkflowID > 0 {
				name = fmt.Sprintf("CI workflow %d", r.WorkflowID)
				state = status(string(r.Status), string(r.Conclusion))
			}
			if head != "" && validSHA(string(r.Head)) != head {
				complete = false
			}
			out.Evidence = append(out.Evidence, dashboard.Evidence{ID: fmt.Sprintf("%s-run-%d", prefix, r.ID), ProjectID: id,
				Kind: "ci", Name: name, HeadSHA: validSHA(string(r.Head)), Status: state,
				ObservedAt: timestamp(string(r.Updated), clock()), Provenance: provenance(fmt.Sprintf("actions/runs/%d", r.ID))})
		}
		if head != "" && !complete {
			// An explicit unknown coverage observation prevents a bounded page
			// of passing runs from being presented as complete CI evidence.
			out.Evidence = append(out.Evidence, dashboard.Evidence{ID: prefix + "-ci-coverage", ProjectID: id,
				Kind: "ci", Name: "CI coverage incomplete", HeadSHA: head, Status: "unknown",
				ObservedAt: clock().UTC().Format(time.RFC3339), Provenance: dashboard.Provenance{Source: "GitHub metadata"}})
		}
		for _, state := range []string{"open", "closed"} {
			var pulls []pull
			route := base + "/pulls?state=" + state + "&sort=updated&direction=desc&per_page=10"
			if reader.Get(ctx, route, pullProjection, &pulls) != nil || pulls == nil || len(pulls) > 10 {
				return fail()
			}
			for _, p := range pulls {
				if p.Number < 1 {
					return fail()
				}
				opened, merged := timestamp(string(p.Created), clock()), timestamp(string(p.Merged), clock())
				pullState := "unknown"
				if state == "open" {
					merged = ""
				}
				if state == "open" && p.State == "open" {
					pullState = "open"
				}
				if state == "closed" && p.State == "closed" && merged != "" {
					pullState = "merged"
				}
				if state == "closed" && pullState == "unknown" {
					continue
				}
				if opened != "" && merged != "" && merged < opened {
					return fail()
				}
				title := fmt.Sprintf("PR #%d", p.Number)
				out.PullRequests = append(out.PullRequests, dashboard.PullRequest{ID: fmt.Sprintf("%s-pr-%d", prefix, p.Number), ProjectID: id,
					Title: title, Status: pullState, OpenedAt: opened, MergedAt: merged, Provenance: provenance(fmt.Sprintf("pull/%d", p.Number))})
				if pullState != "open" {
					continue
				}
				reviewState, reviewedAt := "unknown", ""
				if prHead := validSHA(string(p.Head.SHA)); prHead != "" {
					var reviews []review
					route := fmt.Sprintf("%s/pulls/%d/reviews?per_page=100", base, p.Number)
					if reader.Get(ctx, route, reviewProjection, &reviews) != nil || reviews == nil || len(reviews) > 100 {
						return fail()
					}
					reviewState = reviewStatus(reviews, prHead, clock())
					reviewedAt = clock().UTC().Format(time.RFC3339)
				}
				out.Reviews = append(out.Reviews, dashboard.Review{ID: fmt.Sprintf("%s-review-%d", prefix, p.Number), ProjectID: id,
					Title: title, Status: reviewState, ObservedAt: reviewedAt, Provenance: provenance(fmt.Sprintf("pull/%d", p.Number))})
			}
		}
	}
	out.GeneratedAt = clock().UTC().Format(time.RFC3339)
	if err := out.Validate(clock()); err != nil {
		return dashboard.Snapshot{}, fmt.Errorf("collected snapshot failed validation")
	}
	return out, nil
}
