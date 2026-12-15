package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	frictionDispositionFileName  = "friction-dispositions.json"
	frictionDispositionsMaxBytes = 1 << 20
	frictionDispositionsMaxItems = 5000
	frictionCursorMaxBytes       = 256
)

var (
	frictionLinearReferencePattern = regexp.MustCompile(`^FLEET-[1-9][0-9]{0,8}$`)
	frictionReportReferencePattern = regexp.MustCompile(`^fr-[0-9a-f]{8}$`)
	frictionCommitReferencePattern = regexp.MustCompile(`(?i)^[0-9a-f]{40}$`)
	frictionPRReferencePattern     = regexp.MustCompile(`^https://github\.com/Zkrausman/mission-control/pull/[1-9][0-9]{0,8}$`)
)

type frictionDisposition struct {
	ReportID    string `json:"report_id"`
	Disposition string `json:"disposition"`
	Reference   string `json:"reference,omitempty"`
	Verified    bool   `json:"verified,omitempty"`
}

type frictionDispositionFile struct {
	Version      int                   `json:"version"`
	Dispositions []frictionDisposition `json:"dispositions"`
}

type frictionDispositionRead struct {
	State   string
	Records map[string]frictionDisposition
}

type frictionCursor struct {
	CreatedAt time.Time
	ID        string
	Set       bool
}

type frictionDispositionImportSummary struct {
	Added     int
	Updated   int
	Unchanged int
}

func localFrictionDispositionsPath(stateDir string) string {
	if stateDir == "" || !filepath.IsAbs(stateDir) || filepath.Clean(stateDir) != stateDir {
		return ""
	}
	return filepath.Join(stateDir, frictionDispositionFileName)
}

func readFrictionDispositions(path string) frictionDispositionRead {
	empty := frictionDispositionRead{State: "empty", Records: map[string]frictionDisposition{}}
	if path == "" || !filepath.IsAbs(path) || filepath.Clean(path) != path || !safeFrictionPathParents(path) {
		return frictionDispositionRead{State: "unavailable", Records: empty.Records}
	}
	root := filepath.Dir(path)
	if err := requirePrivateDir(root); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// A missing store directory is an empty ledger. Unsafe, inaccessible,
			// or mis-owned paths remain unavailable and never hide source reports.
			return empty
		}
		return frictionDispositionRead{State: "unavailable", Records: empty.Records}
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return empty
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > frictionDispositionsMaxBytes {
		return frictionDispositionRead{State: "unavailable", Records: empty.Records}
	}
	data, err := readPrivate(path, frictionDispositionsMaxBytes)
	if err != nil {
		return frictionDispositionRead{State: "unavailable", Records: empty.Records}
	}
	file, records, err := decodeFrictionDispositionFile(data)
	if err != nil || file.Version != 1 {
		return frictionDispositionRead{State: "unavailable", Records: empty.Records}
	}
	state := "ready"
	if len(records) == 0 {
		state = "empty"
	}
	return frictionDispositionRead{State: state, Records: records}
}

func decodeFrictionDispositionFile(data []byte) (frictionDispositionFile, map[string]frictionDisposition, error) {
	var file frictionDispositionFile
	if len(data) == 0 || len(data) > frictionDispositionsMaxBytes {
		return file, nil, errors.New("invalid disposition file size")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return file, nil, errors.New("invalid disposition file")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return file, nil, errors.New("trailing disposition data")
	}
	if file.Version != 1 || file.Dispositions == nil || len(file.Dispositions) > frictionDispositionsMaxItems {
		return file, nil, errors.New("unsupported disposition file")
	}
	records := make(map[string]frictionDisposition, len(file.Dispositions))
	for _, record := range file.Dispositions {
		if err := validateFrictionDispositionRecord(record); err != nil {
			return file, nil, errors.New("invalid disposition record")
		}
		if _, exists := records[record.ReportID]; exists {
			return file, nil, errors.New("duplicate disposition record")
		}
		records[record.ReportID] = record
	}
	return file, records, nil
}

func validateFrictionDispositionRecord(record frictionDisposition) error {
	if !frictionIDPattern.MatchString(record.ReportID) {
		return errors.New("invalid disposition identity")
	}
	if record.Reference != strings.TrimSpace(record.Reference) || len(record.Reference) > 128 {
		return errors.New("invalid disposition reference")
	}
	switch record.Disposition {
	case "tracked_in_linear":
		if !record.Verified || !frictionLinearReferencePattern.MatchString(record.Reference) {
			return errors.New("tracked disposition needs verified FLEET issue reference")
		}
	case "resolved":
		if !record.Verified || !(frictionCommitReferencePattern.MatchString(record.Reference) || frictionPRReferencePattern.MatchString(record.Reference)) {
			return errors.New("resolved disposition needs verified merged fix reference")
		}
	case "duplicate":
		if record.Verified || (record.Reference != "" && !frictionLinearReferencePattern.MatchString(record.Reference) && !frictionReportReferencePattern.MatchString(record.Reference)) {
			return errors.New("invalid duplicate reference")
		}
	case "no_action_needed":
		if record.Verified || record.Reference != "" {
			return errors.New("no-action disposition cannot carry a reference")
		}
	default:
		return errors.New("unknown disposition")
	}
	return nil
}

func encodeFrictionDispositionFile(records map[string]frictionDisposition) ([]byte, error) {
	if len(records) > frictionDispositionsMaxItems {
		return nil, errors.New("disposition capacity reached")
	}
	list := make([]frictionDisposition, 0, len(records))
	for _, record := range records {
		if err := validateFrictionDispositionRecord(record); err != nil {
			return nil, errors.New("invalid disposition store")
		}
		list = append(list, record)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ReportID < list[j].ReportID })
	data, err := json.MarshalIndent(frictionDispositionFile{Version: 1, Dispositions: list}, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if len(data) > frictionDispositionsMaxBytes {
		return nil, errors.New("disposition file size limit reached")
	}
	return data, nil
}

func writeFrictionDispositionFile(stateDir string, records map[string]frictionDisposition) error {
	if err := requirePrivateDir(stateDir); err != nil {
		return errors.New("private disposition store unavailable")
	}
	data, err := encodeFrictionDispositionFile(records)
	if err != nil {
		return err
	}
	return atomicWrite(stateDir, frictionDispositionFileName, data, 0o600)
}

func importFrictionDispositions(stateDir, inputPath string, dryRun bool) (frictionDispositionImportSummary, error) {
	var summary frictionDispositionImportSummary
	if err := requirePrivateDir(stateDir); err != nil {
		return summary, errors.New("private disposition store unavailable")
	}
	if !safeFrictionPathParents(inputPath) {
		return summary, errors.New("private disposition import unavailable")
	}
	incomingData, err := readPrivate(inputPath, frictionDispositionsMaxBytes)
	if err != nil {
		return summary, errors.New("private disposition import unavailable")
	}
	_, incoming, err := decodeFrictionDispositionFile(incomingData)
	if err != nil {
		return summary, errors.New("invalid disposition import")
	}
	current := readFrictionDispositions(filepath.Join(stateDir, frictionDispositionFileName))
	if current.State == "unavailable" {
		return summary, errors.New("existing disposition store unavailable")
	}
	merged := make(map[string]frictionDisposition, len(current.Records)+len(incoming))
	for id, record := range current.Records {
		merged[id] = record
	}
	for id, record := range incoming {
		if existing, exists := merged[id]; exists {
			if sameFrictionDisposition(existing, record) {
				summary.Unchanged++
				continue
			}
			if !verifiedFrictionDispositionTransition(existing, record) {
				return summary, errors.New("conflicting disposition import")
			}
			merged[id] = record
			summary.Updated++
			continue
		}
		merged[id] = record
		summary.Added++
	}
	changed := summary.Added > 0 || summary.Updated > 0
	if changed {
		if _, err := encodeFrictionDispositionFile(merged); err != nil {
			return summary, errors.New("merged disposition store exceeds limits")
		}
	}
	if changed && !dryRun {
		if err := writeFrictionDispositionFile(stateDir, merged); err != nil {
			return frictionDispositionImportSummary{}, errors.New("disposition import could not be saved")
		}
	}
	return summary, nil
}

func sameFrictionDisposition(existing, incoming frictionDisposition) bool {
	return existing.Disposition == incoming.Disposition && existing.Reference == incoming.Reference && existing.Verified == incoming.Verified
}

func verifiedFrictionDispositionTransition(existing, incoming frictionDisposition) bool {
	return existing.Disposition == "tracked_in_linear" && existing.Verified &&
		incoming.Disposition == "resolved" && incoming.Verified
}

type frictionInboxFilter struct {
	Service       string
	HasWorkaround bool
}

func parseFrictionInboxQuery(r *http.Request) (string, frictionCursor, frictionInboxFilter, error) {
	query := r.URL.Query()
	for key, values := range query {
		if (key != "view" && key != "cursor" && key != "service" && key != "workaround") || len(values) != 1 {
			return "", frictionCursor{}, frictionInboxFilter{}, errors.New("unsupported query")
		}
	}
	view := "triage"
	if values, ok := query["view"]; ok {
		view = values[0]
	}
	if view != "triage" && view != "all" {
		return "", frictionCursor{}, frictionInboxFilter{}, errors.New("invalid view")
	}
	cursor := frictionCursor{}
	if values, ok := query["cursor"]; ok {
		parsed, err := decodeFrictionCursor(values[0])
		if err != nil {
			return "", frictionCursor{}, frictionInboxFilter{}, err
		}
		cursor = parsed
	}
	filter := frictionInboxFilter{}
	if values, ok := query["service"]; ok {
		switch values[0] {
		case "Gelt", "Brain", "Earn Lab":
			filter.Service = values[0]
		default:
			return "", frictionCursor{}, frictionInboxFilter{}, errors.New("invalid service filter")
		}
	}
	if values, ok := query["workaround"]; ok {
		if values[0] != "present" {
			return "", frictionCursor{}, frictionInboxFilter{}, errors.New("invalid workaround filter")
		}
		filter.HasWorkaround = true
	}
	return view, cursor, filter, nil
}

func encodeFrictionCursor(report frictionReport) string {
	value := report.CreatedAt.UTC().Format(time.RFC3339Nano) + "\n" + report.ID
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

func decodeFrictionCursor(value string) (frictionCursor, error) {
	if value == "" || len(value) > frictionCursorMaxBytes {
		return frictionCursor{}, errors.New("invalid cursor size")
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil {
		return frictionCursor{}, errors.New("invalid cursor encoding")
	}
	parts := strings.Split(string(decoded), "\n")
	if len(parts) != 2 || !frictionIDPattern.MatchString(parts[1]) {
		return frictionCursor{}, errors.New("invalid cursor fields")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return frictionCursor{}, errors.New("invalid cursor timestamp")
	}
	return frictionCursor{CreatedAt: createdAt.UTC(), ID: parts[1], Set: true}, nil
}

func reportAfterFrictionCursor(report frictionReport, cursor frictionCursor) bool {
	if !cursor.Set {
		return true
	}
	if report.CreatedAt.Before(cursor.CreatedAt) {
		return true
	}
	return report.CreatedAt.Equal(cursor.CreatedAt) && report.ID < cursor.ID
}

func readFrictionInboxView(reportsPath, dispositionsPath, view string, cursor frictionCursor) frictionInboxView {
	return readFrictionInboxFilteredView(reportsPath, dispositionsPath, view, cursor, frictionInboxFilter{})
}

func readFrictionInboxFilteredView(reportsPath, dispositionsPath, view string, cursor frictionCursor, filter frictionInboxFilter) frictionInboxView {
	return buildFrictionInboxFilteredView(readFrictionReports(reportsPath), readFrictionDispositions(dispositionsPath), view, cursor, filter)
}

func buildFrictionInboxView(source frictionReportRead, dispositionRead frictionDispositionRead, view string, cursor frictionCursor) frictionInboxView {
	return buildFrictionInboxFilteredView(source, dispositionRead, view, cursor, frictionInboxFilter{})
}

func buildFrictionInboxFilteredView(source frictionReportRead, dispositionRead frictionDispositionRead, view string, cursor frictionCursor, filter frictionInboxFilter) frictionInboxView {
	if view != "all" {
		view = "triage"
	}
	if dispositionRead.Records == nil {
		dispositionRead.Records = map[string]frictionDisposition{}
	}
	if dispositionRead.State == "unavailable" {
		// A broken sidecar must never hide reports or imply that triage is complete.
		dispositionRead.Records = map[string]frictionDisposition{}
	}
	matched := make([]frictionReport, 0, len(source.Reports))
	for _, report := range source.Reports {
		if record, ok := dispositionRead.Records[report.ID]; ok {
			report.Disposition = record.Disposition
			report.Reference = record.Reference
			report.Verified = record.Verified
		}
		if view == "triage" && report.Disposition != "" {
			continue
		}
		if filter.Service != "" && report.Service != filter.Service {
			continue
		}
		if filter.HasWorkaround && strings.TrimSpace(report.Workaround) == "" {
			continue
		}
		if !reportAfterFrictionCursor(report, cursor) {
			continue
		}
		matched = append(matched, report)
	}
	hasMore := len(matched) > frictionReportsMaxItems
	if hasMore {
		matched = matched[:frictionReportsMaxItems]
	}
	state := "ready"
	if source.State == "unavailable" {
		state = "unavailable"
		matched = []frictionReport{}
		hasMore = false
	} else if source.State == "partial" || dispositionRead.State == "unavailable" {
		state = "partial"
	} else if len(matched) == 0 {
		state = "empty"
	}
	nextCursor := ""
	if hasMore && len(matched) > 0 {
		nextCursor = encodeFrictionCursor(matched[len(matched)-1])
	}
	return frictionInboxView{
		State:             state,
		View:              view,
		Count:             len(matched),
		Skipped:           source.Skipped,
		Omitted:           source.Omitted,
		DispositionsState: dispositionRead.State,
		HasMore:           hasMore,
		NextCursor:        nextCursor,
		Reports:           matched,
	}
}

func localFrictionDispositionPath() string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) || filepath.Clean(home) != home {
		return ""
	}
	return localFrictionDispositionsPath(filepath.Join(home, ".local", "state", "mission-control"))
}

func writeFrictionDispositionImportSummary(w io.Writer, summary frictionDispositionImportSummary, dryRun bool) {
	if dryRun {
		_, _ = fmt.Fprintf(w, "Preview: %d new, %d updated, %d unchanged; disposition store unchanged\n", summary.Added, summary.Updated, summary.Unchanged)
		return
	}
	_, _ = fmt.Fprintf(w, "Imported: %d new, %d updated, %d unchanged\n", summary.Added, summary.Updated, summary.Unchanged)
}
