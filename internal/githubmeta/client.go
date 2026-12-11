// Package githubmeta reads a bounded allowlist of public GitHub metadata. It
// never authenticates, follows redirects, reads repository contents, or writes
// to GitHub.
package githubmeta

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"mission-control/internal/dashboard"
)

const (
	apiBaseURL        = "https://api.github.com"
	maxRepositories   = 5
	maxRunsPerRepo    = 10
	maxPullsPerRepo   = 10
	maxReviewsPerPull = 100
	maxResponseBytes  = 256 << 10
)

var repositoryComponent = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type Client struct {
	baseURL    string
	httpClient *http.Client
	maxBytes   int64
}

func NewClient() *Client {
	transport := &http.Transport{
		Proxy:               nil,
		MaxConnsPerHost:     1,
		MaxIdleConnsPerHost: 1,
	}
	return &Client{
		baseURL: apiBaseURL,
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   5 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		maxBytes: maxResponseBytes,
	}
}

func ParseRepository(value string) (owner, name string, err error) {
	parts := strings.Split(value, "/")
	if len(parts) != 2 || !validComponent(parts[0], 39) || !validComponent(parts[1], 100) {
		return "", "", fmt.Errorf("repository must be an explicit public owner/name pair")
	}
	return parts[0], parts[1], nil
}

func (c *Client) Fetch(ctx context.Context, repositories []string) (dashboard.Snapshot, error) {
	if len(repositories) == 0 || len(repositories) > maxRepositories {
		return dashboard.Snapshot{}, fmt.Errorf("supply between one and %d explicit repositories", maxRepositories)
	}

	now := time.Now().UTC()
	type repositoryRef struct{ owner, name string }
	selected := make([]repositoryRef, 0, len(repositories))
	seen := make(map[string]struct{}, len(repositories))
	for _, repository := range repositories {
		owner, name, err := ParseRepository(repository)
		if err != nil {
			return dashboard.Snapshot{}, fmt.Errorf("%q: %w", repository, err)
		}
		key := strings.ToLower(owner + "/" + name)
		if _, exists := seen[key]; exists {
			return dashboard.Snapshot{}, fmt.Errorf("repository %q was supplied more than once", repository)
		}
		seen[key] = struct{}{}
		selected = append(selected, repositoryRef{owner: owner, name: name})
	}

	snapshot := dashboard.Snapshot{
		Version:     dashboard.SchemaVersion,
		GeneratedAt: now.Format(time.RFC3339),
		Projects:    []dashboard.Project{},
		Evidence:    []dashboard.Evidence{},
		Reviews:     []dashboard.Review{},
		Tasks:       []dashboard.Task{},
	}
	for _, repository := range selected {
		project, evidence, reviews, err := c.fetchOne(ctx, repository.owner, repository.name)
		if err != nil {
			return dashboard.Snapshot{}, fmt.Errorf("fetch public repository metadata: %w", err)
		}
		snapshot.Projects = append(snapshot.Projects, project)
		snapshot.Evidence = append(snapshot.Evidence, evidence...)
		snapshot.Reviews = append(snapshot.Reviews, reviews...)
	}
	if err := snapshot.Validate(time.Now()); err != nil {
		return dashboard.Snapshot{}, fmt.Errorf("GitHub metadata did not fit the Mission Control snapshot: %w", err)
	}
	return snapshot, nil
}

func (c *Client) fetchOne(ctx context.Context, owner, name string) (dashboard.Project, []dashboard.Evidence, []dashboard.Review, error) {
	base := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
	var repository repositoryResponse
	if err := c.getJSON(ctx, base, &repository); err != nil {
		return dashboard.Project{}, nil, nil, err
	}
	if repository.Private == nil || *repository.Private {
		return dashboard.Project{}, nil, nil, fmt.Errorf("repository is private or unavailable")
	}
	expected := owner + "/" + name
	if repository.FullName == "" || !strings.EqualFold(repository.FullName, expected) {
		return dashboard.Project{}, nil, nil, fmt.Errorf("GitHub returned metadata for an unexpected repository")
	}
	projectID := makeProjectID(owner, name)
	project := dashboard.Project{
		ID:                   projectID,
		Name:                 repository.FullName,
		Visibility:           dashboard.VisibilityPublic,
		VisibilityObservedAt: time.Now().UTC().Format(time.RFC3339),
		VisibilitySource:     dashboard.VisibilitySourceGitHubPublicAPI,
		Provenance:           &dashboard.Provenance{Source: "GitHub public API", Reference: "https://github.com/" + repository.FullName},
	}
	// The default branch reference identifies the head independently from workflow results.
	if repository.DefaultBranch != "" {
		var ref struct {
			Object struct {
				SHA string `json:"sha"`
			} `json:"object"`
		}
		if err := c.getJSON(ctx, base+"/git/ref/heads/"+url.PathEscape(repository.DefaultBranch), &ref); err != nil {
			return dashboard.Project{}, nil, nil, err
		}
		if ref.Object.SHA == "" {
			return dashboard.Project{}, nil, nil, fmt.Errorf("GitHub branch response missing head SHA")
		}
		project.HeadSHA = ref.Object.SHA
		project.ObservedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if repository.Description != nil {
		project.Description = *repository.Description
	}

	var runs workflowRunsResponse
	if err := c.getJSON(ctx, base+"/actions/runs?per_page=10&page=1", &runs); err != nil {
		return dashboard.Project{}, nil, nil, err
	}
	if runs.WorkflowRuns == nil {
		return dashboard.Project{}, nil, nil, fmt.Errorf("GitHub workflow response did not include a run list")
	}
	evidence := make([]dashboard.Evidence, 0, min(len(runs.WorkflowRuns), maxRunsPerRepo))
	for _, run := range runs.WorkflowRuns[:min(len(runs.WorkflowRuns), maxRunsPerRepo)] {
		if run.ID < 1 {
			return dashboard.Project{}, nil, nil, fmt.Errorf("GitHub returned a workflow run without a valid ID")
		}
		name := run.Name
		if name == "" {
			name = fmt.Sprintf("Workflow run %d", run.ID)
		}
		evidence = append(evidence, dashboard.Evidence{
			ID:         fmt.Sprintf("%s-run-%d", projectID, run.ID),
			ProjectID:  projectID,
			Kind:       "ci",
			HeadSHA:    run.HeadSHA,
			Name:       name,
			Status:     workflowStatus(run.Status, run.Conclusion),
			ObservedAt: run.UpdatedAt,
			Provenance: dashboard.Provenance{
				Source:    "GitHub public API",
				Reference: fmt.Sprintf("https://github.com/%s/actions/runs/%d", repository.FullName, run.ID),
			},
		})
	}

	var pulls []pullRequestResponse
	if err := c.getJSON(ctx, base+"/pulls?state=open&per_page=10&page=1", &pulls); err != nil {
		return dashboard.Project{}, nil, nil, err
	}
	if pulls == nil {
		return dashboard.Project{}, nil, nil, fmt.Errorf("GitHub pull request response did not include a list")
	}
	if len(pulls) > maxPullsPerRepo {
		pulls = pulls[:maxPullsPerRepo]
	}
	reviews := make([]dashboard.Review, 0, len(pulls))
	for _, pull := range pulls {
		if pull.Number < 1 {
			return dashboard.Project{}, nil, nil, fmt.Errorf("GitHub returned an open pull request without a valid number")
		}
		var submittedReviews []pullReviewResponse
		reviewsPath := fmt.Sprintf("%s/pulls/%d/reviews?per_page=%d&page=1", base, pull.Number, maxReviewsPerPull)
		if err := c.getJSON(ctx, reviewsPath, &submittedReviews); err != nil {
			return dashboard.Project{}, nil, nil, err
		}
		if submittedReviews == nil {
			return dashboard.Project{}, nil, nil, fmt.Errorf("GitHub review response did not include a list")
		}
		if len(submittedReviews) > maxReviewsPerPull {
			submittedReviews = submittedReviews[:maxReviewsPerPull]
		}
		reviews = append(reviews, dashboard.Review{
			ID:         fmt.Sprintf("%s-pr-%d", projectID, pull.Number),
			ProjectID:  projectID,
			Title:      pull.Title,
			Status:     reviewStatus(submittedReviews, pull.Head.SHA),
			ObservedAt: pull.UpdatedAt,
			Provenance: dashboard.Provenance{
				Source:    "GitHub public API",
				Reference: fmt.Sprintf("https://github.com/%s/pull/%d", repository.FullName, pull.Number),
			},
		})
	}
	return project, evidence, reviews, nil
}

func (c *Client) getJSON(ctx context.Context, path string, destination any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.baseURL, "/")+path, nil)
	if err != nil {
		return fmt.Errorf("build public API request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "mission-control-local")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	response, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request public GitHub metadata: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub public API returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, c.maxBytes+1))
	if err != nil {
		return fmt.Errorf("read public GitHub metadata: %w", err)
	}
	if int64(len(body)) > c.maxBytes {
		return fmt.Errorf("GitHub public API response exceeds %d bytes", c.maxBytes)
	}
	if !utf8.Valid(body) {
		return fmt.Errorf("GitHub public API response must be valid UTF-8")
	}
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("decode GitHub public metadata: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("GitHub public API response contained trailing JSON")
		}
		return fmt.Errorf("decode GitHub public metadata: %w", err)
	}
	return nil
}

func validComponent(value string, max int) bool {
	return len(value) <= max && repositoryComponent.MatchString(value) && value != "." && value != ".."
}

func makeProjectID(owner, name string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(owner + "/" + name)))
	return "gh-" + hex.EncodeToString(sum[:8])
}

func workflowStatus(status string, conclusion *string) string {
	if status != "completed" {
		if status == "in_progress" {
			return "running"
		}
		if oneOf(status, "queued", "requested", "waiting", "pending") {
			return "pending"
		}
		return "unknown"
	}
	if conclusion == nil {
		return "unknown"
	}
	switch *conclusion {
	case "success":
		return "passed"
	case "skipped", "neutral", "cancelled":
		return *conclusion
	case "failure", "timed_out", "action_required", "startup_failure":
		return "failed"
	default:
		return "unknown"
	}
}

func reviewStatus(reviews []pullReviewResponse, headSHA string) string {
	if headSHA == "" || len(reviews) >= maxReviewsPerPull {
		return "unknown"
	}
	type latestReview struct {
		state     string
		submitted time.Time
	}
	latestByReviewer := make(map[string]latestReview, len(reviews))
	unknownState := false
	for _, review := range reviews {
		// Non-decision comments or pending reviews do not supersede a submitted decision.
		if review.State == "COMMENTED" || review.State == "PENDING" {
			continue
		}
		if review.CommitID != "" && review.CommitID != headSHA {
			continue
		}
		if review.User.Login == "" || review.CommitID == "" {
			unknownState = true
			continue
		}
		submitted, err := time.Parse(time.RFC3339, review.SubmittedAt)
		if err != nil {
			unknownState = true
			continue
		}
		login := strings.ToLower(review.User.Login)
		existing, exists := latestByReviewer[login]
		if !exists || !submitted.Before(existing.submitted) {
			latestByReviewer[login] = latestReview{state: review.State, submitted: submitted}
		}
	}
	approved, changesRequested := false, false
	for _, review := range latestByReviewer {
		switch review.state {
		case "APPROVED":
			approved = true
		case "CHANGES_REQUESTED":
			changesRequested = true
		case "COMMENTED", "DISMISSED", "PENDING":
		default:
			unknownState = true
		}
	}
	if changesRequested {
		return "changes_requested"
	}
	if unknownState {
		return "unknown"
	}
	if approved {
		return "approved"
	}
	return "pending"
}

func oneOf(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if value == candidate {
			return true
		}
	}
	return false
}

type repositoryResponse struct {
	DefaultBranch string  `json:"default_branch"`
	Private       *bool   `json:"private"`
	FullName      string  `json:"full_name"`
	Description   *string `json:"description"`
}

type workflowRunsResponse struct {
	WorkflowRuns []workflowRunResponse `json:"workflow_runs"`
}

type workflowRunResponse struct {
	HeadSHA    string  `json:"head_sha"`
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	Conclusion *string `json:"conclusion"`
	UpdatedAt  string  `json:"updated_at"`
}

type pullRequestResponse struct {
	Number    int64  `json:"number"`
	Title     string `json:"title"`
	UpdatedAt string `json:"updated_at"`
	Head      struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

type pullReviewResponse struct {
	User struct {
		Login string `json:"login"`
	} `json:"user"`
	State       string `json:"state"`
	SubmittedAt string `json:"submitted_at"`
	CommitID    string `json:"commit_id"`
}
