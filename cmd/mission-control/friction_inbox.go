package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	frictionReportsRoute    = "/api/friction-reports"
	frictionReportsMaxBytes = 2 << 20
	frictionReportMaxLine   = 16 << 10
	frictionReportsMaxLines = 2000
	frictionReportsMaxItems = 100
	frictionFieldMaxRunes   = 512
	tailscaleStatusMaxBytes = 1 << 20
)

var (
	frictionIDPattern               = regexp.MustCompile(`^fr-[0-9a-f]{8}$`)
	frictionAuthorizationCredential = regexp.MustCompile(`(?i)\b(?:proxy-)?authorization\b\s*[:=]\s*(?:(?:bearer|basic)\s+[^\s,;]+|[^\s,;]+)`)
	frictionSecretAssignment        = regexp.MustCompile(`(?i)\b[A-Z0-9_-]{0,48}(?:api[_-]?key|access[_-]?token|refresh[_-]?token|client[_-]?secret|secret|password|authorization|credential|token|key)\b\s*[:=]\s*[^\s,;]+`)
	frictionBearer                  = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{8,}`)
	frictionTokenPattern            = regexp.MustCompile(`(?i)\b(?:sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{20,}|lin_api_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{20,}|xox[baprs]-[A-Za-z0-9-]{12,}|tskey-(?:auth|client|node)-[A-Za-z0-9_-]{12,}|tspk_[A-Za-z0-9_-]{12,}|AKIA[0-9A-Z]{16})\b`)
	frictionURLPattern              = regexp.MustCompile(`(?i)\bhttps?://[^\s<>]+`)
	frictionAddressPattern          = regexp.MustCompile(`(?i)\b[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}\b`)
	frictionLocalPathPattern        = regexp.MustCompile(`(?i)(?:/(?:home|users|root|tmp|var/tmp|run/user)/)[^\s<>"']*`)
	frictionIPv4Pattern             = regexp.MustCompile(`\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b`)
	frictionQuerySecretPattern      = regexp.MustCompile(`(?i)([?&](?:api[_-]?key|access[_-]?token|refresh[_-]?token|token|secret|password|auth|code)=)[^&\s]+`)
)

type frictionReport struct {
	ID          string    `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	Status      string    `json:"status"`
	Service     string    `json:"service"`
	Title       string    `json:"title"`
	Intent      string    `json:"intent"`
	Details     string    `json:"details"`
	Workaround  string    `json:"workaround"`
	Disposition string    `json:"disposition,omitempty"`
	Reference   string    `json:"reference,omitempty"`
	Verified    bool      `json:"verified,omitempty"`
}

type frictionInboxView struct {
	State             string           `json:"state"`
	View              string           `json:"view"`
	Count             int              `json:"count"`
	Skipped           int              `json:"skipped,omitempty"`
	Omitted           int              `json:"omitted,omitempty"`
	SourcePending     bool             `json:"source_pending,omitempty"`
	DispositionsState string           `json:"dispositions_state"`
	HasMore           bool             `json:"has_more"`
	NextCursor        string           `json:"next_cursor,omitempty"`
	Reports           []frictionReport `json:"reports"`
}

// frictionReportSource includes only fields from the local writer that may be
// shown to the owner. Meta is deliberately parsed into an ignored value so
// paths, branch names, thread IDs, commits, and host metrics never reach JSON.
type frictionReportSource struct {
	ID         string          `json:"id"`
	CreatedAt  string          `json:"created_at"`
	Status     string          `json:"status"`
	Service    string          `json:"service"`
	Title      string          `json:"title"`
	Intent     string          `json:"intent"`
	Details    string          `json:"details"`
	Workaround string          `json:"workaround"`
	Meta       json.RawMessage `json:"meta"`
}

func localFrictionReportsPath() string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) || filepath.Clean(home) != home {
		return ""
	}
	return filepath.Join(home, ".local", "state", "fleet-feedback", "reports.jsonl")
}

func frictionInboxHandler(next http.Handler, path, dispositionsPath string, authorities []string, ownerLogin string) http.Handler {
	return frictionInboxHandlerWithReader(next, authorities, ownerLogin, func(view string, cursor frictionCursor, filter frictionInboxFilter) frictionInboxView {
		// Preserve the standalone file handler's historical 100-row history
		// pages for old chip-only clients. Managed and direct serve both use
		// frictionInboxHandlerWithReader and default to 50 on either backend.
		if s := frictionSelection(view); s.View == "all" && s.LegacyChips {
			return readFrictionInboxFilteredView(path, dispositionsPath, s.View, cursor, filter)
		}
		return readLegacyFrictionPage(path, dispositionsPath, view, cursor, filter)
	})
}

func frictionInboxHandlerWithReader(next http.Handler, authorities []string, ownerLogin string, readView func(string, frictionCursor, frictionInboxFilter) frictionInboxView) http.Handler {
	allowed := make(map[string]struct{}, len(authorities))
	for _, authority := range authorities {
		if validTailscaleServeAuthority(authority) {
			allowed[authority] = struct{}{}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != frictionReportsRoute {
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if !authorizedFrictionRequest(r, allowed, ownerLogin) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "{\"error\":\"not available\"}\n")
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		search, cursor, filter, err := parseFrictionSearch(r, time.Now())
		if err != nil {
			http.Error(w, "invalid friction inbox query", http.StatusBadRequest)
			return
		}
		view := readView(search.selector(), cursor, filter)
		if search.Format != "" {
			writeFrictionExport(w, search.Format, view)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(view)
	})
}

func validTailscaleServeAuthority(authority string) bool {
	if !validProxyAuthority(authority) {
		return false
	}
	host, _, err := net.SplitHostPort(authority)
	return err == nil && strings.HasSuffix(host, ".ts.net")
}

func authorizedFrictionRequest(r *http.Request, allowed map[string]struct{}, ownerLogin string) bool {
	// Serve supplies the identity header, and the loopback peer check blocks
	// remote header spoofing. This trusts other processes on the local host; it
	// does not establish cryptographic provenance for the proxy process itself.
	if !validTailscaleLogin(ownerLogin) || len(allowed) == 0 {
		return false
	}
	if _, ok := allowed[r.Host]; !ok || !loopbackRemote(r.RemoteAddr) {
		return false
	}
	values := r.Header.Values("Tailscale-User-Login")
	return len(values) == 1 && values[0] == ownerLogin
}

func loopbackRemote(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validTailscaleLogin(login string) bool {
	if login == "" || len(login) > 255 || strings.TrimSpace(login) != login {
		return false
	}
	for _, r := range login {
		if unicode.IsControl(r) || unicode.IsSpace(r) || r == ',' {
			return false
		}
	}
	return true
}

func readFrictionInbox(path string) frictionInboxView {
	return buildFrictionInboxView(readFrictionReports(path), frictionDispositionRead{State: "empty", Records: map[string]frictionDisposition{}}, "triage", frictionCursor{})
}

type frictionReportRead struct {
	State   string
	Reports []frictionReport
	Skipped int
	Omitted int
}

func readFrictionReports(path string) frictionReportRead {
	if path == "" || !safeFrictionPathParents(path) {
		return frictionReportRead{State: "unavailable", Reports: []frictionReport{}}
	}
	before, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return frictionReportRead{State: "empty", Reports: []frictionReport{}}
	}
	if err != nil || !before.Mode().IsRegular() || before.Size() > frictionReportsMaxBytes {
		return frictionReportRead{State: "unavailable", Reports: []frictionReport{}}
	}
	f, err := os.Open(path)
	if err != nil {
		return frictionReportRead{State: "unavailable", Reports: []frictionReport{}}
	}
	defer f.Close()
	after, err := f.Stat()
	if err != nil || !after.Mode().IsRegular() || !os.SameFile(before, after) || after.Size() > frictionReportsMaxBytes {
		return frictionReportRead{State: "unavailable", Reports: []frictionReport{}}
	}
	data, err := io.ReadAll(io.LimitReader(f, frictionReportsMaxBytes+1))
	if err != nil || len(data) > frictionReportsMaxBytes {
		return frictionReportRead{State: "unavailable", Reports: []frictionReport{}}
	}
	return decodeFrictionReports(data)
}

func safeFrictionPathParents(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	for parent := filepath.Dir(path); ; parent = filepath.Dir(parent) {
		info, err := os.Lstat(parent)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return false
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return false
		}
		if parent == filepath.Dir(parent) {
			break
		}
	}
	return true
}

func decodeFrictionInbox(data []byte) frictionInboxView {
	return buildFrictionInboxView(decodeFrictionReports(data), frictionDispositionRead{State: "empty", Records: map[string]frictionDisposition{}}, "triage", frictionCursor{})
}

func decodeFrictionReports(data []byte) frictionReportRead {
	if len(bytes.TrimSpace(data)) == 0 {
		return frictionReportRead{State: "empty", Reports: []frictionReport{}}
	}
	text := strings.TrimSuffix(string(data), "\n")
	lines := strings.Split(text, "\n")
	skipped, omitted := 0, 0
	if len(lines) > frictionReportsMaxLines {
		omitted += len(lines) - frictionReportsMaxLines
		lines = lines[len(lines)-frictionReportsMaxLines:]
	}
	reportsByID := make(map[string]frictionReport, len(lines))
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line) > frictionReportMaxLine {
			skipped++
			continue
		}
		var source frictionReportSource
		if json.Unmarshal([]byte(line), &source) != nil {
			skipped++
			continue
		}
		if !frictionIDPattern.MatchString(source.ID) || source.Status != "open" || strings.TrimSpace(source.Title) == "" || strings.TrimSpace(source.Intent) == "" || strings.TrimSpace(source.Details) == "" {
			skipped++
			continue
		}
		createdAt, err := time.Parse(time.RFC3339, source.CreatedAt)
		if err != nil {
			skipped++
			continue
		}
		report := frictionReport{
			ID:         source.ID,
			CreatedAt:  createdAt.UTC(),
			Status:     "open",
			Service:    sanitizeFrictionText(source.Service, 80),
			Title:      sanitizeFrictionText(source.Title, frictionFieldMaxRunes),
			Intent:     sanitizeFrictionText(source.Intent, frictionFieldMaxRunes),
			Details:    sanitizeFrictionText(source.Details, frictionFieldMaxRunes),
			Workaround: sanitizeFrictionText(source.Workaround, frictionFieldMaxRunes),
		}
		if _, exists := reportsByID[report.ID]; exists {
			skipped++
		}
		// Repeated IDs in the append-only source join to one stable report. The
		// newest valid occurrence wins, while the duplicate remains visible in
		// the partial-source count.
		reportsByID[report.ID] = report
	}
	reports := make([]frictionReport, 0, len(reportsByID))
	for _, report := range reportsByID {
		reports = append(reports, report)
	}
	sort.SliceStable(reports, func(i, j int) bool {
		if reports[i].CreatedAt.Equal(reports[j].CreatedAt) {
			return reports[i].ID > reports[j].ID
		}
		return reports[i].CreatedAt.After(reports[j].CreatedAt)
	})
	state := "empty"
	if skipped > 0 || omitted > 0 {
		state = "partial"
	} else if len(reports) > 0 {
		state = "ready"
	}
	return frictionReportRead{State: state, Skipped: skipped, Omitted: omitted, Reports: reports}
}

func sanitizeFrictionText(value string, maxRunes int) string {
	if len(value) > 4096 {
		value = value[:4096]
	}
	value = strings.ToValidUTF8(value, "�")
	var clean strings.Builder
	for _, r := range value {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			if unicode.IsSpace(r) {
				clean.WriteByte(' ')
			}
			continue
		}
		clean.WriteRune(r)
	}
	value = strings.Join(strings.Fields(clean.String()), " ")
	value = frictionAuthorizationCredential.ReplaceAllString(value, "[redacted credential]")
	value = frictionSecretAssignment.ReplaceAllString(value, "[redacted credential]")
	value = frictionBearer.ReplaceAllString(value, "Bearer [redacted]")
	value = frictionTokenPattern.ReplaceAllString(value, "[redacted credential]")
	value = frictionQuerySecretPattern.ReplaceAllString(value, "$1[redacted]")
	value = frictionURLPattern.ReplaceAllString(value, "[link omitted]")
	value = frictionAddressPattern.ReplaceAllString(value, "[address omitted]")
	value = frictionLocalPathPattern.ReplaceAllString(value, "[local path omitted]")
	value = frictionIPv4Pattern.ReplaceAllString(value, "[address omitted]")
	return truncateRunes(strings.TrimSpace(value), maxRunes)
}

func truncateRunes(value string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	if maxRunes == 1 {
		return "…"
	}
	return string(runes[:maxRunes-1]) + "…"
}

func tailscaleOwnerLogin() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tailscale", "status", "--json")
	limited := &boundedBuffer{limit: tailscaleStatusMaxBytes}
	cmd.Stdout = limited
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil || limited.overflow {
		return ""
	}
	return parseTailscaleOwnerLogin(limited.Bytes())
}

type boundedBuffer struct {
	buffer   bytes.Buffer
	limit    int
	overflow bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buffer.Len() {
		b.overflow = true
		return 0, errors.New("output exceeded limit")
	}
	return b.buffer.Write(p)
}

func (b *boundedBuffer) Bytes() []byte { return b.buffer.Bytes() }

func parseTailscaleOwnerLogin(data []byte) string {
	var status struct {
		Self struct {
			UserID json.RawMessage `json:"UserID"`
		} `json:"Self"`
		User map[string]struct {
			LoginName string `json:"LoginName"`
		} `json:"User"`
	}
	if json.Unmarshal(data, &status) != nil {
		return ""
	}
	var userID string
	rawID := strings.TrimSpace(string(status.Self.UserID))
	if strings.HasPrefix(rawID, `"`) {
		if json.Unmarshal(status.Self.UserID, &userID) != nil {
			return ""
		}
	} else {
		if rawID == "" || !allASCIIDigits(rawID) {
			return ""
		}
		userID = rawID
	}
	if userID == "" || userID == "0" {
		return ""
	}
	profile, ok := status.User[userID]
	if !ok || !validTailscaleLogin(profile.LoginName) {
		return ""
	}
	return profile.LoginName
}

func allASCIIDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	_, err := strconv.ParseUint(value, 10, 64)
	return err == nil
}
