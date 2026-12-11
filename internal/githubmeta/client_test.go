package githubmeta

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"mission-control/internal/dashboard"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func mockResponse(request *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

func mockClient(transport roundTripFunc) *Client {
	client := NewClient()
	client.httpClient = &http.Client{
		Transport: transport,
		Timeout:   5 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client
}

func TestFetchReadsOnlyBoundedPublicMetadataWithoutAuthentication(t *testing.T) {
	fixtures := map[string]string{
		"/repos/example/atlas-service/git/ref/heads/main": "testdata/head.json",
		"/repos/example/atlas-service":                    "testdata/repository.json",
		"/repos/example/atlas-service/actions/runs":       "testdata/workflow_runs.json",
		"/repos/example/atlas-service/pulls":              "testdata/pulls.json",
		"/repos/example/atlas-service/pulls/71/reviews":   "testdata/reviews_71.json",
		"/repos/example/atlas-service/pulls/72/reviews":   "testdata/reviews_72.json",
	}
	requestCount := 0
	client := mockClient(func(request *http.Request) (*http.Response, error) {
		requestCount++
		if request.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", request.Method)
		}
		if request.URL.Host != "api.github.com" {
			t.Errorf("request host = %q, want api.github.com", request.URL.Host)
		}
		if request.Header.Get("Authorization") != "" {
			t.Errorf("request unexpectedly had Authorization header")
		}
		if request.Header.Get("Cookie") != "" {
			t.Errorf("request unexpectedly had Cookie header")
		}
		if request.Header.Get("User-Agent") != "mission-control-local" {
			t.Errorf("User-Agent = %q", request.Header.Get("User-Agent"))
		}
		fixture, ok := fixtures[request.URL.Path]
		if !ok {
			return mockResponse(request, http.StatusNotFound, "not found"), nil
		}
		switch request.URL.Path {
		case "/repos/example/atlas-service/actions/runs":
			if request.URL.Query().Get("per_page") != "10" || request.URL.Query().Get("page") != "1" {
				t.Errorf("workflow request was not bounded: %s", request.URL.RawQuery)
			}
		case "/repos/example/atlas-service/pulls":
			if request.URL.Query().Get("per_page") != "10" || request.URL.Query().Get("page") != "1" || request.URL.Query().Get("state") != "open" {
				t.Errorf("pull request request was not bounded: %s", request.URL.RawQuery)
			}
		case "/repos/example/atlas-service/pulls/71/reviews", "/repos/example/atlas-service/pulls/72/reviews":
			if request.URL.Query().Get("per_page") != "100" || request.URL.Query().Get("page") != "1" {
				t.Errorf("review request was not bounded: %s", request.URL.RawQuery)
			}
		}
		data, err := os.ReadFile(fixture)
		if err != nil {
			return nil, err
		}
		return mockResponse(request, http.StatusOK, string(data)), nil
	})
	snapshot, err := client.Fetch(context.Background(), []string{"example/atlas-service"})
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if requestCount != 6 {
		t.Fatalf("made %d requests, want 6 bounded metadata reads", requestCount)
	}
	if len(snapshot.Projects) != 1 || snapshot.Projects[0].Name != "example/atlas-service" {
		t.Fatalf("unexpected projects: %#v", snapshot.Projects)
	}
	project := snapshot.Projects[0]
	if project.Visibility != dashboard.VisibilityPublic || project.VisibilitySource != dashboard.VisibilitySourceGitHubPublicAPI {
		t.Fatalf("public repository visibility lacks explicit source: %#v", project)
	}
	if _, err := time.Parse(time.RFC3339, project.VisibilityObservedAt); err != nil {
		t.Fatalf("visibility observation timestamp is invalid: %q", project.VisibilityObservedAt)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshal fetched snapshot: %v", err)
	}
	decoded, err := dashboard.DecodeSnapshot(encoded)
	if err != nil {
		t.Fatalf("decode fetched snapshot: %v", err)
	}
	if decoded.Projects[0].Visibility != dashboard.VisibilityPublic || decoded.Projects[0].VisibilitySource != dashboard.VisibilitySourceGitHubPublicAPI {
		t.Fatalf("visibility metadata was not preserved by snapshot decoding: %#v", decoded.Projects[0])
	}
	if len(snapshot.Evidence) != 2 || snapshot.Evidence[0].Status != "passed" || snapshot.Evidence[1].Status != "running" {
		t.Fatalf("unexpected workflow evidence: %#v", snapshot.Evidence)
	}
	if len(snapshot.Reviews) != 2 || snapshot.Reviews[0].Status != "approved" || snapshot.Reviews[1].Status != "pending" {
		t.Fatalf("unexpected review state: %#v", snapshot.Reviews)
	}
	if snapshot.Reviews[0].Provenance.Reference != "https://github.com/example/atlas-service/pull/71" {
		t.Fatalf("unexpected provenance: %#v", snapshot.Reviews[0].Provenance)
	}
	if err := snapshot.Validate(time.Now()); err != nil {
		t.Fatalf("fetched snapshot failed validation: %v", err)
	}
}

func TestFetchRefusesPrivateOrUnspecifiedRepositories(t *testing.T) {
	requestCount := 0
	client := mockClient(func(request *http.Request) (*http.Response, error) {
		requestCount++
		return mockResponse(request, http.StatusOK, `{"private":true,"full_name":"example/private-repo"}`), nil
	})
	if _, err := client.Fetch(context.Background(), []string{"example/private-repo"}); err == nil || !strings.Contains(err.Error(), "private or unavailable") {
		t.Fatalf("Fetch() error = %v, want private-or-unavailable error", err)
	}
	if requestCount != 1 {
		t.Fatalf("made %d requests after private metadata, want exactly one", requestCount)
	}
	unspecified := mockClient(func(request *http.Request) (*http.Response, error) {
		return mockResponse(request, http.StatusOK, `{"full_name":"example/unverified-repo"}`), nil
	})
	if _, err := unspecified.Fetch(context.Background(), []string{"example/unverified-repo"}); err == nil || !strings.Contains(err.Error(), "private or unavailable") {
		t.Fatalf("Fetch() error = %v, want missing-visibility rejection", err)
	}
	for _, repositories := range [][]string{nil, {"a/b", "c/d", "e/f", "g/h", "i/j", "k/l"}, {"https://github.com/example/repo"}, {"../example/repo"}, {"example/repo", "EXAMPLE/REPO"}} {
		if _, err := client.Fetch(context.Background(), repositories); err == nil {
			t.Errorf("Fetch(%q) accepted invalid repository selection", repositories)
		}
	}
	if requestCount != 1 {
		t.Fatalf("invalid selections made additional requests: count=%d", requestCount)
	}
}

func TestProjectVisibilityValidationKeepsLegacyUnknownAndRequiresProvenance(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	validTime := "2026-12-11T11:00:00Z"
	tests := []struct {
		name       string
		visibility string
		observedAt string
		source     string
		wantError  bool
	}{
		{name: "legacy omitted means unknown"},
		{name: "public GitHub observation", visibility: dashboard.VisibilityPublic, observedAt: validTime, source: dashboard.VisibilitySourceGitHubPublicAPI},
		{name: "owner supplied private observation", visibility: dashboard.VisibilityPrivate, observedAt: validTime, source: dashboard.VisibilitySourceOwnerSupplied},
		{name: "explicit sourced unknown", visibility: dashboard.VisibilityUnknown, observedAt: validTime, source: dashboard.VisibilitySourceOwnerSupplied},
		{name: "state without timestamp", visibility: dashboard.VisibilityPublic, source: dashboard.VisibilitySourceGitHubPublicAPI, wantError: true},
		{name: "timestamp without state", observedAt: validTime, source: dashboard.VisibilitySourceOwnerSupplied, wantError: true},
		{name: "private cannot be claimed by public API", visibility: dashboard.VisibilityPrivate, observedAt: validTime, source: dashboard.VisibilitySourceGitHubPublicAPI, wantError: true},
		{name: "invalid source", visibility: dashboard.VisibilityPublic, observedAt: validTime, source: "untrusted detail", wantError: true},
		{name: "invalid state", visibility: "restricted", observedAt: validTime, source: dashboard.VisibilitySourceOwnerSupplied, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := dashboard.Snapshot{
				Version: dashboard.SchemaVersion,
				Projects: []dashboard.Project{{
					ID: "synthetic", Name: "Synthetic Project", Visibility: test.visibility,
					VisibilityObservedAt: test.observedAt, VisibilitySource: test.source,
				}},
			}
			err := snapshot.Validate(now)
			if test.wantError && err == nil {
				t.Fatal("Validate() accepted invalid visibility metadata")
			}
			if !test.wantError && err != nil {
				t.Fatalf("Validate() rejected valid visibility metadata: %v", err)
			}
		})
	}
}

func TestGetJSONBoundsResponseAndDoesNotFollowRedirects(t *testing.T) {
	t.Run("body limit", func(t *testing.T) {
		client := mockClient(func(request *http.Request) (*http.Response, error) {
			return mockResponse(request, http.StatusOK, strings.Repeat("x", 64)), nil
		})
		client.maxBytes = 16
		var destination map[string]any
		if err := client.getJSON(context.Background(), "/metadata", &destination); err == nil || !strings.Contains(err.Error(), "exceeds 16 bytes") {
			t.Fatalf("getJSON() error = %v, want response size rejection", err)
		}
	})

	t.Run("redirect", func(t *testing.T) {
		requestCount := 0
		client := mockClient(func(request *http.Request) (*http.Response, error) {
			requestCount++
			response := mockResponse(request, http.StatusFound, "")
			response.Header.Set("Location", "https://example.invalid/metadata")
			return response, nil
		})
		var destination map[string]any
		if err := client.getJSON(context.Background(), "/metadata", &destination); err == nil || !strings.Contains(err.Error(), "HTTP 302") {
			t.Fatalf("getJSON() error = %v, want redirect rejection", err)
		}
		if requestCount != 1 {
			t.Fatalf("followed redirect: made %d requests", requestCount)
		}
	})
}

func TestRepositoryParsingAndStatusMapping(t *testing.T) {
	if owner, name, err := ParseRepository("synthetic-owner/public-repo"); err != nil || owner != "synthetic-owner" || name != "public-repo" {
		t.Fatalf("ParseRepository() = %q, %q, %v", owner, name, err)
	}
	for _, value := range []string{"", "owner", "owner/repo/extra", "https://github.com/owner/repo", "../repo", "owner/.."} {
		if _, _, err := ParseRepository(value); err == nil {
			t.Errorf("ParseRepository(%q) accepted invalid input", value)
		}
	}
	success := "success"
	failure := "failure"
	neutral := "neutral"
	cancelled := "cancelled"
	for _, test := range []struct {
		status     string
		conclusion *string
		want       string
	}{
		{"completed", &success, "passed"},
		{"completed", &failure, "failed"},
		{"in_progress", nil, "running"},
		{"completed", &neutral, "neutral"},
		{"completed", &cancelled, "cancelled"},
		{"future_state", nil, "unknown"},
	} {
		if got := workflowStatus(test.status, test.conclusion); got != test.want {
			t.Errorf("workflowStatus(%q, %v) = %q, want %q", test.status, test.conclusion, got, test.want)
		}
	}
}

func TestReviewStatusUsesLatestReviewForCurrentHead(t *testing.T) {
	reviews := []pullReviewResponse{
		{User: reviewUser("reviewer"), State: "CHANGES_REQUESTED", SubmittedAt: "2026-12-08T07:00:00Z", CommitID: "head"},
		{User: reviewUser("reviewer"), State: "COMMENTED", SubmittedAt: "2026-12-08T08:00:00Z", CommitID: "head"},
		{User: reviewUser("other"), State: "APPROVED", SubmittedAt: "2026-12-08T08:10:00Z", CommitID: "old-head"},
	}
	if got := reviewStatus(reviews, "head"); got != "changes_requested" {
		t.Fatalf("reviewStatus() = %q, want changes_requested after current comment and stale approval", got)
	}
	reviews = append(reviews, pullReviewResponse{
		User:        reviewUser("reviewer-two"),
		State:       "CHANGES_REQUESTED",
		SubmittedAt: "2026-12-08T08:12:00Z",
		CommitID:    "head",
	})
	if got := reviewStatus(reviews, "head"); got != "changes_requested" {
		t.Fatalf("reviewStatus() = %q, want changes_requested", got)
	}
	reviews = append(reviews, pullReviewResponse{
		User:        reviewUser("reviewer-three"),
		State:       "FUTURE_STATE",
		SubmittedAt: "2026-12-08T08:13:00Z",
		CommitID:    "head",
	})
	if got := reviewStatus(reviews, "head"); got != "changes_requested" {
		t.Fatalf("reviewStatus() = %q, want changes_requested when a known blocking review exists", got)
	}
	if got := reviewStatus(reviews[:2], "head"); got != "changes_requested" {
		t.Fatalf("reviewStatus() = %q, want changes_requested after a later comment", got)
	}
	if got := reviewStatus(make([]pullReviewResponse, maxReviewsPerPull), "head"); got != "unknown" {
		t.Fatalf("bounded full page must be unknown, got %q", got)
	}
	if got := reviewStatus(reviews, ""); got != "unknown" {
		t.Fatalf("reviewStatus() = %q, want unknown without a pull request head SHA", got)
	}
}

func TestFetchRejectsOversizedPublicMetadataWithoutIncludingResponseBody(t *testing.T) {
	secretLikeBody := `{"private":false,"full_name":"example/repo","description":"` + strings.Repeat("x", 64) + `"}`
	client := mockClient(func(request *http.Request) (*http.Response, error) {
		return mockResponse(request, http.StatusOK, secretLikeBody), nil
	})
	client.maxBytes = 16
	_, err := client.Fetch(context.Background(), []string{"example/repo"})
	if err == nil || strings.Contains(err.Error(), "xxxx") {
		t.Fatalf("Fetch() error = %v, want generic bounded-response error", err)
	}
}

func TestFetchRejectsMissingMetadataLists(t *testing.T) {
	requestCount := 0
	client := mockClient(func(request *http.Request) (*http.Response, error) {
		requestCount++
		if request.URL.Path == "/repos/example/repo" {
			return mockResponse(request, http.StatusOK, `{"private":false,"full_name":"example/repo"}`), nil
		}
		return mockResponse(request, http.StatusOK, `{"workflow_runs":null}`), nil
	})
	if _, err := client.Fetch(context.Background(), []string{"example/repo"}); err == nil || !strings.Contains(err.Error(), "did not include a run list") {
		t.Fatalf("Fetch() error = %v, want missing-list error", err)
	}
	if requestCount != 2 {
		t.Fatalf("made %d requests, want stop at missing workflow list", requestCount)
	}
}

func reviewUser(login string) struct {
	Login string `json:"login"`
} {
	return struct {
		Login string `json:"login"`
	}{Login: login}
}
