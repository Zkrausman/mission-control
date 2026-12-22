package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Schema v2 has one service label per report, not a separate repository
// identity. Repo matches that label. Severity is the existing workaround flag.
type frictionSearch struct {
	View, Text, Repo, Severity, Status, Age, Format string
	Limit, Offset                                   int
	Cutoff                                          time.Time
	LegacyChips                                     bool
}

// The managed health wrapper accepts a string view selector and forwards it
// unchanged. Keep plain triage/all for internal callers and encode extended
// views per request, without shared state or changing the authority wrapper.
func (s frictionSearch) selector() string {
	data, _ := json.Marshal(s)
	return string(data)
}

func frictionSelection(selector string) frictionSearch {
	if selector == "all" || selector == "triage" {
		return frictionSearch{View: selector, Limit: frictionReportsMaxItems}
	}
	var s frictionSearch
	if json.Unmarshal([]byte(selector), &s) != nil || (s.View != "triage" && s.View != "all") || s.Limit < 1 || s.Limit > frictionExportLimit {
		return frictionSearch{}
	}
	return s
}

func parseFrictionSearch(r *http.Request, now time.Time) (frictionSearch, frictionCursor, frictionInboxFilter, error) {
	bad := func() (frictionSearch, frictionCursor, frictionInboxFilter, error) {
		return frictionSearch{}, frictionCursor{}, frictionInboxFilter{}, errors.New("invalid filter")
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return bad()
	}
	for _, values := range q {
		if len(values) != 1 || !utf8.ValidString(values[0]) || strings.ContainsRune(values[0], 0) {
			return bad()
		}
	}
	s := frictionSearch{
		Text: q.Get("q"), Repo: q.Get("repo"), Severity: q.Get("severity"),
		Status: q.Get("status"), Age: q.Get("age"), Format: q.Get("format"),
		Limit: 50, Cutoff: now.UTC().Add(-14 * 24 * time.Hour),
	}
	if utf8.RuneCountInString(s.Text) > 128 || utf8.RuneCountInString(s.Repo) > 80 {
		return bad()
	}
	if q.Has("age") && s.Age == "" {
		return bad()
	}
	switch s.Age {
	case "", "all", "active", "stale":
	default:
		return bad()
	}
	switch s.Severity {
	case "", "all", "hard_blocker", "workaround":
	default:
		return bad()
	}
	switch s.Status {
	case "", "all", "open", "triage":
	case "resolved", "duplicate", "tracked_in_linear", "no_action_needed":
		if !q.Has("view") {
			q.Set("view", "all")
		}
	default:
		return bad()
	}
	maxLimit := 200
	switch s.Format {
	case "csv", "json":
		s.Limit = frictionExportLimit
		maxLimit = frictionExportLimit
	case "":
		if q.Has("format") {
			return bad()
		}
	default:
		return bad()
	}
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n < 1 || !allASCIIDigits(q.Get("limit")) {
			return bad()
		}
		s.Limit = min(n, maxLimit)
	}
	if q.Has("offset") {
		n, err := strconv.Atoi(q.Get("offset"))
		if err != nil || !allASCIIDigits(q.Get("offset")) || n < 0 || n > 0 && q.Has("cursor") {
			return bad()
		}
		s.Offset = n
	}
	originalSize := len(q)
	for _, key := range []string{"q", "repo", "severity", "status", "age", "limit", "offset", "format"} {
		q.Del(key)
	}
	legacy := &http.Request{URL: &url.URL{RawQuery: q.Encode()}}
	view, cursor, filter, err := parseFrictionInboxQuery(legacy)
	s.LegacyChips = len(q) == originalSize && (filter.HasWorkaround || filter.Service != "")
	s.View = view
	return s, cursor, filter, err
}

// The legacy input is already bounded to 2,000 lines. Use one source and
// disposition snapshot across all cursor pages so exports stay consistent.
func readLegacyFrictionPage(path, sidecar, selector string, cursor frictionCursor, filter frictionInboxFilter) frictionInboxView {
	s := frictionSelection(selector)
	if s.View == "" {
		return unavailableFrictionSQLiteView("triage")
	}
	source := readFrictionReports(path)
	dispositions := readFrictionDispositions(sidecar)
	rows := make([]frictionReport, 0, s.Limit)
	var page frictionInboxView
	for {
		page = buildFrictionInboxFilteredView(source, dispositions, s.View, cursor, filter)
		for _, r := range page.Reports {
			if !s.matches(r) {
				continue
			}
			if s.Offset > 0 {
				s.Offset--
				continue
			}
			rows = append(rows, r)
			if len(rows) > s.Limit {
				break
			}
		}
		if len(rows) > s.Limit || !page.HasMore {
			break
		}
		last := page.Reports[len(page.Reports)-1]
		cursor = frictionCursor{ID: last.ID, CreatedAt: last.CreatedAt, Set: true}
	}
	page.HasMore = len(rows) > s.Limit
	page.NextCursor = ""
	if page.HasMore {
		rows = rows[:s.Limit]
		page.NextCursor = encodeFrictionCursor(rows[len(rows)-1])
	}
	page.Reports = rows
	page.Count = len(rows)
	if page.State == "ready" && page.Count == 0 {
		page.State = "empty"
	}
	return page
}

func (s frictionSearch) matches(r frictionReport) bool {
	if s.Repo != "" && !strings.EqualFold(s.Repo, r.Service) {
		return false
	}
	if s.Severity != "" && s.Severity != "all" && (s.Severity == "workaround") != (strings.TrimSpace(r.Workaround) != "") {
		return false
	}
	if s.Status != "" && s.Status != "all" && s.Status != r.Status && s.Status != r.Disposition && !(s.Status == "triage" && r.Disposition == "") {
		return false
	}
	if s.Age != "" && s.Age != "all" && (s.Age == "stale") != r.CreatedAt.Before(s.Cutoff) {
		return false
	}
	if s.Text == "" {
		return true
	}
	needle := strings.ToLower(s.Text)
	for _, text := range []string{r.ID, r.Service, r.Title, r.Intent, r.Details, r.Workaround, r.Reference} {
		if strings.Contains(strings.ToLower(text), needle) {
			return true
		}
	}
	return false
}
