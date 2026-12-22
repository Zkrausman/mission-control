package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	frictionSQLiteFileName      = "friction-inbox.sqlite"
	frictionStorageMarkerName   = "friction-storage.json"
	frictionSQLiteSchemaVersion = 2
)

type frictionStorageMarker struct {
	Version int    `json:"version"`
	Backend string `json:"backend"`
	StoreID string `json:"store_id"`
}

type frictionSQLiteStore struct {
	db          *sql.DB
	reportsPath string
}

type frictionSQLiteReport struct {
	ID          string
	CreatedAt   string
	CreatedAtNS int64
	Status      string
	Service     string
	Title       string
	Intent      string
	Details     string
	Workaround  string
}

func frictionSQLitePath(stateDir string) string {
	if stateDir == "" || !filepath.IsAbs(stateDir) || filepath.Clean(stateDir) != stateDir {
		return ""
	}
	return filepath.Join(stateDir, frictionSQLiteFileName)
}

func readFrictionStorageMarkerData(stateDir string) (frictionStorageMarker, bool, error) {
	var empty frictionStorageMarker
	if err := requirePrivateDir(stateDir); err != nil {
		return empty, false, err
	}
	path := filepath.Join(stateDir, frictionStorageMarkerName)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return empty, false, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || !privateOwner(info) {
		return empty, false, errors.New("friction storage marker unavailable")
	}
	data, err := readPrivate(path, 1024)
	if err != nil {
		return empty, false, errors.New("friction storage marker unavailable")
	}
	var marker frictionStorageMarker
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	decodeErr := decoder.Decode(&marker)
	var trailing any
	if decodeErr == nil && decoder.Decode(&trailing) != io.EOF {
		decodeErr = errors.New("trailing marker data")
	}
	if decodeErr != nil || marker.Version != frictionSQLiteSchemaVersion || (marker.Backend != "sqlite" && marker.Backend != "legacy") || !validFrictionStoreID(marker.StoreID) {
		return empty, false, errors.New("unsupported friction storage marker")
	}
	return marker, true, nil
}

func readFrictionStorageMarker(stateDir string) (bool, error) {
	marker, present, err := readFrictionStorageMarkerData(stateDir)
	return present && marker.Backend == "sqlite", err
}

func readFrictionStorageMode(stateDir string) (frictionStorageMarker, bool, error) {
	marker, present, err := readFrictionStorageMarkerData(stateDir)
	if err != nil {
		return marker, false, err
	}
	if present {
		if marker.Backend == "sqlite" {
			if _, err := os.Lstat(frictionSQLitePath(stateDir)); err != nil {
				return marker, false, errors.New("marked friction store is missing; refusing legacy fallback")
			}
			return marker, true, nil
		}
		return marker, false, nil
	}
	if _, err := os.Lstat(frictionSQLitePath(stateDir)); err == nil {
		return marker, false, errors.New("SQLite friction store exists without its marker; refusing legacy fallback")
	} else if !errors.Is(err, os.ErrNotExist) {
		return marker, false, errors.New("SQLite friction store state is unavailable")
	}
	return marker, false, nil
}

func writeFrictionStorageMarker(stateDir, storeID string) error {
	return writeFrictionStorageMarkerBackend(stateDir, "sqlite", storeID)
}

func writeFrictionStorageMarkerBackend(stateDir, backend, storeID string) error {
	if backend != "sqlite" && backend != "legacy" {
		return errors.New("invalid friction storage backend")
	}
	if !validFrictionStoreID(storeID) {
		return errors.New("invalid friction store identity")
	}
	data, err := json.Marshal(frictionStorageMarker{Version: frictionSQLiteSchemaVersion, Backend: backend, StoreID: storeID})
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return atomicWrite(stateDir, frictionStorageMarkerName, data, 0o600)
}

func newFrictionStoreID() (string, error) {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", errors.New("friction store identity could not be created")
	}
	return hex.EncodeToString(value[:]), nil
}

func validFrictionStoreID(value string) bool {
	if len(value) != 64 {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == 32 && strings.ToLower(value) == value
}

func openFrictionSQLite(stateDir string, readOnly bool) (*frictionSQLiteStore, error) {
	return openFrictionSQLiteContext(context.Background(), stateDir, readOnly)
}

func openFrictionSQLiteContext(ctx context.Context, stateDir string, readOnly bool) (*frictionSQLiteStore, error) {
	if err := requirePrivateDir(stateDir); err != nil {
		return nil, errors.New("private friction store unavailable")
	}
	path := frictionSQLitePath(stateDir)
	if path == "" || !safeFrictionPathParents(path) {
		return nil, errors.New("private friction store unavailable")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || !privateOwner(info) {
		return nil, errors.New("private friction store unavailable")
	}
	if readOnly && info.Size() == 0 {
		return nil, errors.New("friction store is not initialized")
	}
	mode := "rw"
	if readOnly {
		mode = "ro"
	}
	uri := (&url.URL{Scheme: "file", Path: path}).String() + "?mode=" + mode + "&_pragma=busy_timeout%3d5000"
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, errors.New("friction store unavailable")
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if !readOnly {
		if _, err := db.ExecContext(ctx, "PRAGMA synchronous=FULL"); err != nil {
			db.Close()
			return nil, errors.New("friction store unavailable")
		}
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, errors.New("friction store unavailable")
	}
	if readOnly {
		if _, err := db.ExecContext(ctx, "PRAGMA query_only=ON"); err != nil {
			db.Close()
			return nil, errors.New("friction store unavailable")
		}
	}
	marker, marked, err := readFrictionStorageMarkerData(stateDir)
	if err != nil || !marked || marker.Backend != "sqlite" || verifyFrictionSQLiteContext(ctx, db) != nil || verifyFrictionStoragePairContext(ctx, db, marker) != nil {
		db.Close()
		return nil, errors.New("friction store identity or schema is unavailable")
	}
	return &frictionSQLiteStore{db: db}, nil
}

func openFrictionSQLiteFile(path string, readOnly bool) (*sql.DB, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || !privateOwner(info) {
		return nil, errors.New("private friction store unavailable")
	}
	mode := "rw"
	if readOnly {
		mode = "ro"
	}
	uri := (&url.URL{Scheme: "file", Path: path}).String() + "?mode=" + mode + "&_pragma=busy_timeout%3d5000"
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if !readOnly {
		if _, err := db.Exec("PRAGMA synchronous=FULL"); err != nil {
			db.Close()
			return nil, err
		}
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if readOnly {
		if _, err := db.Exec("PRAGMA query_only=ON"); err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

func createFrictionSQLiteSchema(db *sql.DB) error {
	statements := []string{
		`CREATE TABLE metadata (key TEXT PRIMARY KEY, value TEXT NOT NULL) WITHOUT ROWID`,
		`CREATE TABLE reports (
			id TEXT PRIMARY KEY CHECK(length(id) = 11),
			created_at TEXT NOT NULL,
			created_at_ns INTEGER NOT NULL,
			status TEXT NOT NULL CHECK(status = 'open'),
			service TEXT NOT NULL,
			title TEXT NOT NULL,
			intent TEXT NOT NULL,
			details TEXT NOT NULL,
			workaround TEXT NOT NULL
		) WITHOUT ROWID`,
		`CREATE INDEX reports_order_idx ON reports(created_at_ns DESC, id DESC)`,
		`CREATE TABLE dispositions (
			report_id TEXT PRIMARY KEY CHECK(length(report_id) = 11),
			disposition TEXT NOT NULL,
			reference TEXT NOT NULL,
			verified INTEGER NOT NULL CHECK(verified IN (0, 1))
		) WITHOUT ROWID`,
		`PRAGMA user_version=2`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return fmt.Errorf("could not initialize friction store")
		}
	}
	return nil
}

func initializeFrictionSQLiteMetadata(db *sql.DB, storeID string) error {
	if !validFrictionStoreID(storeID) {
		return errors.New("invalid friction store identity")
	}
	emptyHash := sha256.Sum256(nil)
	_, err := db.Exec(`INSERT INTO metadata(key,value) VALUES
		('schema_version',?),('store_id',?),('source_state','empty'),('source_skipped','0'),
		('source_omitted','0'),('source_pending','0'),('source_bytes','0'),('source_mtime_ns','0'),('source_sha256',?)`,
		strconv.Itoa(frictionSQLiteSchemaVersion), storeID, hex.EncodeToString(emptyHash[:]))
	return err
}

func verifyFrictionSQLite(db *sql.DB) error {
	return verifyFrictionSQLiteContext(context.Background(), db)
}

func verifyFrictionSQLiteContext(ctx context.Context, db *sql.DB) error {
	var journalMode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil || !strings.EqualFold(journalMode, "delete") {
		return errors.New("unsupported friction store journal mode")
	}
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != frictionSQLiteSchemaVersion {
		return errors.New("unsupported friction store schema")
	}
	var schema string
	if err := db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key='schema_version'").Scan(&schema); err != nil || schema != strconv.Itoa(frictionSQLiteSchemaVersion) {
		return errors.New("unsupported friction store schema")
	}
	var storeID string
	if err := db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key='store_id'").Scan(&storeID); err != nil || !validFrictionStoreID(storeID) {
		return errors.New("friction store identity is unavailable")
	}
	var sourceSHA256 string
	if err := db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key='source_sha256'").Scan(&sourceSHA256); err != nil || !validSHA256Hex(sourceSHA256) {
		return errors.New("friction source checkpoint is unavailable")
	}
	var metadataCount int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM metadata WHERE key IN
		('schema_version','store_id','source_state','source_skipped','source_omitted','source_pending','source_bytes','source_mtime_ns','source_sha256')`).Scan(&metadataCount); err != nil || metadataCount != 9 {
		return errors.New("friction store metadata is incomplete")
	}
	checks := []string{
		`SELECT id,created_at,created_at_ns,status,service,title,intent,details,workaround FROM reports LIMIT 0`,
		`SELECT report_id,disposition,reference,verified FROM dispositions LIMIT 0`,
		`SELECT value FROM metadata WHERE key IN ('store_id','source_state','source_skipped','source_omitted','source_pending','source_bytes','source_mtime_ns','source_sha256')`,
	}
	for _, query := range checks {
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			return errors.New("friction store schema is incomplete")
		}
		rows.Close()
	}
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&integrity); err != nil || integrity != "ok" {
		return errors.New("friction store integrity check failed")
	}
	return nil
}

func verifyFrictionStoragePair(db *sql.DB, marker frictionStorageMarker) error {
	return verifyFrictionStoragePairContext(context.Background(), db, marker)
}

func verifyFrictionStoragePairContext(ctx context.Context, db *sql.DB, marker frictionStorageMarker) error {
	if marker.Version != frictionSQLiteSchemaVersion || (marker.Backend != "sqlite" && marker.Backend != "legacy") || !validFrictionStoreID(marker.StoreID) {
		return errors.New("unsupported friction storage marker")
	}
	var storeID string
	if err := db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key='store_id'").Scan(&storeID); err != nil || storeID != marker.StoreID {
		return errors.New("friction store identity mismatch")
	}
	return nil
}

func validSHA256Hex(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size
}

func frictionSQLiteStoreIdentity(db *sql.DB) (string, error) {
	var storeID string
	if err := db.QueryRow("SELECT value FROM metadata WHERE key='store_id'").Scan(&storeID); err != nil || !validFrictionStoreID(storeID) {
		return "", errors.New("friction store identity is unavailable")
	}
	return storeID, nil
}

func frictionInboxReaderForLocalState(stateDir, reportsPath, dispositionsPath string) (func(string, frictionCursor, frictionInboxFilter) frictionInboxView, func(), frictionStorageMarker, bool, error) {
	var emptyMarker frictionStorageMarker
	if _, err := os.Lstat(stateDir); errors.Is(err, os.ErrNotExist) {
		return func(view string, cursor frictionCursor, filter frictionInboxFilter) frictionInboxView {
			return readLegacyFrictionPage(reportsPath, dispositionsPath, view, cursor, filter)
		}, func() {}, emptyMarker, false, nil
	} else if err != nil {
		return nil, func() {}, emptyMarker, false, errors.New("private friction state unavailable")
	}
	marker, marked, err := readFrictionStorageMode(stateDir)
	if err != nil {
		return nil, func() {}, emptyMarker, false, err
	}
	if !marked {
		return func(view string, cursor frictionCursor, filter frictionInboxFilter) frictionInboxView {
			return readLegacyFrictionPage(reportsPath, dispositionsPath, view, cursor, filter)
		}, func() {}, emptyMarker, false, nil
	}
	store, err := openFrictionSQLite(stateDir, true)
	if err != nil {
		return nil, func() {}, emptyMarker, false, err
	}
	store.reportsPath = reportsPath
	return store.readView, store.close, marker, true, nil
}

type frictionLocalStorageSnapshot struct {
	DirectoryPresent bool
	MarkerPresent    bool
	SQLite           bool
	Marker           frictionStorageMarker
}

func readFrictionLocalStorageSnapshot(stateDir string) (frictionLocalStorageSnapshot, error) {
	var snapshot frictionLocalStorageSnapshot
	info, err := os.Lstat(stateDir)
	if errors.Is(err, os.ErrNotExist) {
		return snapshot, nil
	}
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return snapshot, errors.New("private friction state unavailable")
	}
	if err := requirePrivateDir(stateDir); err != nil {
		return snapshot, err
	}
	snapshot.DirectoryPresent = true
	marker, present, err := readFrictionStorageMarkerData(stateDir)
	if err != nil {
		return frictionLocalStorageSnapshot{}, err
	}
	snapshot.Marker, snapshot.MarkerPresent = marker, present
	if present && marker.Backend == "sqlite" {
		if _, err := os.Lstat(frictionSQLitePath(stateDir)); err != nil {
			return frictionLocalStorageSnapshot{}, errors.New("marked friction store is missing; refusing legacy fallback")
		}
		snapshot.SQLite = true
		return snapshot, nil
	}
	if !present {
		if _, err := os.Lstat(frictionSQLitePath(stateDir)); err == nil {
			return frictionLocalStorageSnapshot{}, errors.New("SQLite friction store exists without its marker; refusing legacy fallback")
		} else if !errors.Is(err, os.ErrNotExist) {
			return frictionLocalStorageSnapshot{}, errors.New("SQLite friction store state is unavailable")
		}
	}
	return snapshot, nil
}

// Direct `serve` may span an offline migration or rollback. Resolve the backend
// for every GET and discard the result if its storage mode changed during the
// read; the managed worker uses its lifetime lock and a fixed reader instead.
func frictionInboxReaderForCurrentLocalState(stateDir, reportsPath, dispositionsPath string) func(string, frictionCursor, frictionInboxFilter) frictionInboxView {
	return func(view string, cursor frictionCursor, filter frictionInboxFilter) frictionInboxView {
		before, err := readFrictionLocalStorageSnapshot(stateDir)
		if err != nil {
			return unavailableFrictionSQLiteView(view)
		}
		var result frictionInboxView
		if before.SQLite {
			store, err := openFrictionSQLite(stateDir, true)
			if err != nil {
				return unavailableFrictionSQLiteView(view)
			}
			store.reportsPath = reportsPath
			result = store.readView(view, cursor, filter)
			store.close()
		} else {
			result = readLegacyFrictionPage(reportsPath, dispositionsPath, view, cursor, filter)
		}
		after, err := readFrictionLocalStorageSnapshot(stateDir)
		if err != nil || after != before {
			return unavailableFrictionSQLiteView(view)
		}
		return result
	}
}

func (s *frictionSQLiteStore) close() {
	if s != nil && s.db != nil {
		_ = s.db.Close()
	}
}

func (s *frictionSQLiteStore) readView(selector string, cursor frictionCursor, filter frictionInboxFilter) frictionInboxView {
	search := frictionSelection(selector)
	view := search.View
	if view == "" {
		return unavailableFrictionSQLiteView("triage")
	}
	if s == nil || s.db == nil {
		return unavailableFrictionSQLiteView(view)
	}
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return unavailableFrictionSQLiteView(view)
	}
	defer tx.Rollback()
	var sourceState string
	var skipped, omitted, pending int
	for key, target := range map[string]*int{
		"source_skipped": &skipped,
		"source_omitted": &omitted,
		"source_pending": &pending,
	} {
		var value string
		if err := tx.QueryRow("SELECT value FROM metadata WHERE key=?", key).Scan(&value); err != nil {
			return unavailableFrictionSQLiteView(view)
		}
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return unavailableFrictionSQLiteView(view)
		}
		*target = parsed
	}
	if err := tx.QueryRow("SELECT value FROM metadata WHERE key='source_state'").Scan(&sourceState); err != nil || (sourceState != "empty" && sourceState != "ready" && sourceState != "partial") {
		return unavailableFrictionSQLiteView(view)
	}
	var sourceBytesText, sourceMtimeText string
	if err := tx.QueryRow("SELECT value FROM metadata WHERE key='source_bytes'").Scan(&sourceBytesText); err != nil {
		return unavailableFrictionSQLiteView(view)
	}
	if err := tx.QueryRow("SELECT value FROM metadata WHERE key='source_mtime_ns'").Scan(&sourceMtimeText); err != nil {
		return unavailableFrictionSQLiteView(view)
	}
	var sourceSHA256 string
	if err := tx.QueryRow("SELECT value FROM metadata WHERE key='source_sha256'").Scan(&sourceSHA256); err != nil || !validSHA256Hex(sourceSHA256) {
		return unavailableFrictionSQLiteView(view)
	}
	sourceBytes, bytesErr := strconv.ParseInt(sourceBytesText, 10, 64)
	sourceMtime, mtimeErr := strconv.ParseInt(sourceMtimeText, 10, 64)
	if bytesErr != nil || mtimeErr != nil || sourceBytes < 0 || sourceMtime < 0 {
		return unavailableFrictionSQLiteView(view)
	}
	sourcePending := pending > 0
	if s.reportsPath != "" {
		currentPending, unavailable := frictionSourceFreshness(s.reportsPath, sourceBytes, sourceMtime)
		if unavailable {
			return unavailableFrictionSQLiteView(view)
		}
		sourcePending = sourcePending || currentPending
	}
	dispositionRows, err := tx.Query("SELECT report_id,disposition,reference,verified FROM dispositions")
	if err != nil {
		return unavailableFrictionSQLiteView(view)
	}
	dispositionCount := 0
	for dispositionRows.Next() {
		var record frictionDisposition
		if err := dispositionRows.Scan(&record.ReportID, &record.Disposition, &record.Reference, &record.Verified); err != nil || validateFrictionDispositionRecord(record) != nil {
			dispositionRows.Close()
			return unavailableFrictionSQLiteView(view)
		}
		dispositionCount++
		if dispositionCount > frictionDispositionsMaxItems {
			dispositionRows.Close()
			return unavailableFrictionSQLiteView(view)
		}
	}
	if err := dispositionRows.Err(); err != nil {
		dispositionRows.Close()
		return unavailableFrictionSQLiteView(view)
	}
	dispositionRows.Close()
	dispositionState := "empty"
	if dispositionCount > 0 {
		dispositionState = "ready"
	}
	if view != "all" {
		view = "triage"
	}
	query := `SELECT r.id,r.created_at,r.status,r.service,r.title,r.intent,r.details,r.workaround,
		COALESCE(d.disposition,''),COALESCE(d.reference,''),COALESCE(d.verified,0)
		FROM reports r LEFT JOIN dispositions d ON d.report_id=r.id
		WHERE (?='all' OR d.report_id IS NULL)
		AND (?='' OR r.service=?)
		AND (?=0 OR trim(r.workaround)<>'')
		AND (:repo='' OR r.service=:repo COLLATE NOCASE)
		AND (:severity IN ('','all') OR (:severity='workaround')=(trim(r.workaround)<>''))
		AND (:status IN ('','all') OR r.status=:status OR d.disposition=:status OR (:status='triage' AND d.report_id IS NULL))
		AND (:age IN ('','all') OR (:age='stale')=(r.created_at_ns < :cutoff))
		AND (:text='' OR instr(lower(r.title),lower(:text)) OR instr(lower(r.details),lower(:text))
		     OR instr(lower(r.intent),lower(:text)) OR instr(lower(r.workaround),lower(:text))
		     OR instr(lower(r.service),lower(:text)) OR instr(r.id,lower(:text))
		     OR instr(lower(d.reference),lower(:text)))
		AND (?=0 OR r.created_at_ns < ? OR (r.created_at_ns=? AND r.id < ?))
		ORDER BY r.created_at_ns DESC,r.id DESC LIMIT ? OFFSET ?`
	createdNS := cursor.CreatedAt.UTC().UnixNano()
	cursorSet := 0
	if cursor.Set {
		cursorSet = 1
	}
	rows, err := tx.Query(query, view, filter.Service, filter.Service, boolInt(filter.HasWorkaround),
		sql.Named("repo", search.Repo), sql.Named("severity", search.Severity), sql.Named("status", search.Status),
		sql.Named("age", search.Age), sql.Named("cutoff", search.Cutoff.UnixNano()), sql.Named("text", search.Text),
		cursorSet, createdNS, createdNS, cursor.ID, search.Limit+1, search.Offset)
	if err != nil {
		return unavailableFrictionSQLiteView(view)
	}
	reports := make([]frictionReport, 0, search.Limit+1)
	for rows.Next() {
		var report frictionReport
		var verified int
		var createdAtText string
		if err := rows.Scan(&report.ID, &createdAtText, &report.Status, &report.Service, &report.Title, &report.Intent, &report.Details, &report.Workaround, &report.Disposition, &report.Reference, &verified); err != nil {
			rows.Close()
			return unavailableFrictionSQLiteView(view)
		}
		createdAt, err := time.Parse(time.RFC3339Nano, createdAtText)
		if err != nil || !frictionIDPattern.MatchString(report.ID) || report.Status != "open" {
			rows.Close()
			return unavailableFrictionSQLiteView(view)
		}
		if report.Disposition != "" {
			record := frictionDisposition{ReportID: report.ID, Disposition: report.Disposition, Reference: report.Reference, Verified: verified != 0}
			if err := validateFrictionDispositionRecord(record); err != nil {
				rows.Close()
				return unavailableFrictionSQLiteView(view)
			}
		}
		report.CreatedAt = createdAt.UTC()
		report.Verified = verified != 0
		report.Service = sanitizeFrictionText(report.Service, 80)
		report.Title = sanitizeFrictionText(report.Title, frictionFieldMaxRunes)
		report.Intent = sanitizeFrictionText(report.Intent, frictionFieldMaxRunes)
		report.Details = sanitizeFrictionText(report.Details, frictionFieldMaxRunes)
		report.Workaround = sanitizeFrictionText(report.Workaround, frictionFieldMaxRunes)
		reports = append(reports, report)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return unavailableFrictionSQLiteView(view)
	}
	rows.Close()
	hasMore := len(reports) > search.Limit
	if hasMore {
		reports = reports[:search.Limit]
	}
	state := sourceState
	if sourcePending {
		state = "partial"
	}
	if state == "empty" && len(reports) > 0 {
		return unavailableFrictionSQLiteView(view)
	}
	if state == "ready" && len(reports) == 0 && !cursor.Set && view == "triage" && dispositionCount > 0 {
		// A fully reviewed inbox is an empty triage view even though the source
		// itself still contains reports.
		state = "empty"
	} else if len(reports) == 0 && state == "ready" {
		state = "empty"
	}
	nextCursor := ""
	if hasMore && len(reports) > 0 {
		nextCursor = encodeFrictionCursor(reports[len(reports)-1])
	}
	return frictionInboxView{
		State:             state,
		View:              view,
		Count:             len(reports),
		Skipped:           skipped,
		Omitted:           omitted,
		SourcePending:     sourcePending,
		DispositionsState: dispositionState,
		HasMore:           hasMore,
		NextCursor:        nextCursor,
		Reports:           reports,
	}
}

func frictionSourceFreshness(path string, importedBytes, importedMtime int64) (pending, unavailable bool) {
	if path == "" || !safeFrictionPathParents(path) {
		return false, true
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, importedBytes > 0
	}
	if err != nil || !info.Mode().IsRegular() || !privateOwner(info) || info.Size() < importedBytes {
		return false, true
	}
	if info.Size() > importedBytes {
		return true, false
	}
	if importedBytes > 0 && info.ModTime().UnixNano() != importedMtime {
		return true, false
	}
	return false, false
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func unavailableFrictionSQLiteView(view string) frictionInboxView {
	view = frictionSelection(view).View
	if view != "all" {
		view = "triage"
	}
	return frictionInboxView{
		State:             "unavailable",
		View:              view,
		DispositionsState: "unavailable",
		Reports:           []frictionReport{},
	}
}

func frictionSQLiteReportFromSource(data []byte) (frictionSQLiteReport, error) {
	var source frictionReportSource
	if err := jsonUnmarshalReport(data, &source); err != nil {
		return frictionSQLiteReport{}, err
	}
	if !frictionIDPattern.MatchString(source.ID) || source.Status != "open" || strings.TrimSpace(source.Title) == "" || strings.TrimSpace(source.Intent) == "" || strings.TrimSpace(source.Details) == "" {
		return frictionSQLiteReport{}, errors.New("invalid report")
	}
	createdAt, err := time.Parse(time.RFC3339, source.CreatedAt)
	if err != nil {
		return frictionSQLiteReport{}, errors.New("invalid report")
	}
	createdAt = createdAt.UTC()
	return frictionSQLiteReport{
		ID:          source.ID,
		CreatedAt:   createdAt.Format(time.RFC3339Nano),
		CreatedAtNS: createdAt.UnixNano(),
		Status:      "open",
		Service:     sanitizeFrictionText(source.Service, 80),
		Title:       sanitizeFrictionText(source.Title, frictionFieldMaxRunes),
		Intent:      sanitizeFrictionText(source.Intent, frictionFieldMaxRunes),
		Details:     sanitizeFrictionText(source.Details, frictionFieldMaxRunes),
		Workaround:  sanitizeFrictionText(source.Workaround, frictionFieldMaxRunes),
	}, nil
}

// Kept as a small helper so source decoding remains an explicit allowlist:
// fields such as meta are parsed by the typed struct but never persisted.
func jsonUnmarshalReport(data []byte, target *frictionReportSource) error {
	return json.Unmarshal(data, target)
}
