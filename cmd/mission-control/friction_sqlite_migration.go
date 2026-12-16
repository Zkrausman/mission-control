package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const frictionImportMaxLineBytes = 1 << 20

type frictionSQLiteImportSummary struct {
	ReportsAdded       int
	ReportsUpdated     int
	ReportsUnchanged   int
	ReportRows         int
	Skipped            int
	DuplicateRows      int
	PendingAppend      bool
	DispositionsAdded  int
	DispositionsUpdate int
	DispositionsSame   int
}

type frictionSourceImportStats struct {
	State         string
	Skipped       int
	Duplicates    int
	ValidRows     int
	Pending       bool
	HadSource     bool
	SourceSize    int64
	SourceMtimeNS int64
	SourceSHA256  string
}

type frictionDispositionMergeSummary struct {
	Added     int
	Updated   int
	Unchanged int
}

func migrateFrictionSQLite(stateDir, reportsPath, dispositionsPath string, dryRun bool) (frictionSQLiteImportSummary, error) {
	var summary frictionSQLiteImportSummary
	if err := requirePrivateDir(stateDir); err != nil {
		return summary, errors.New("private friction state unavailable")
	}
	marker, markerPresent, err := readFrictionStorageMarkerData(stateDir)
	if err != nil {
		return summary, err
	}
	marked := markerPresent && marker.Backend == "sqlite"
	if !dryRun {
		if err := cleanupFrictionSQLiteStage(stateDir); err != nil {
			return summary, err
		}
	}
	path := frictionSQLitePath(stateDir)
	info, statErr := os.Lstat(path)
	exists := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return summary, errors.New("friction store unavailable")
	}
	if marked && !exists {
		return summary, errors.New("marked friction store is missing; refusing legacy fallback")
	}
	if exists {
		if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || !privateOwner(info) {
			return summary, errors.New("private friction store unavailable")
		}
	}
	incoming := map[string]frictionDisposition{}
	if !marked {
		incoming, err = loadFrictionDispositionInput(dispositionsPath)
		if err != nil {
			return summary, err
		}
	}
	if dryRun {
		db, err := openFrictionMemoryStore()
		if err != nil {
			return summary, err
		}
		defer db.Close()
		if exists {
			current, err := openFrictionSQLiteFile(path, true)
			if err != nil {
				return summary, errors.New("friction store unavailable")
			}
			defer current.Close()
			if err := copyFrictionSQLiteState(current, db); err != nil {
				return summary, errors.New("friction store unavailable")
			}
			if markerPresent && verifyFrictionStoragePair(current, marker) != nil {
				return summary, errors.New("friction store identity mismatch")
			}
		}
		if err := applyFrictionSQLiteImport(db, reportsPath, incoming, &summary); err != nil {
			return frictionSQLiteImportSummary{}, err
		}
		return summary, nil
	}
	if exists {
		db, err := openFrictionSQLiteFile(path, false)
		if err != nil {
			return summary, errors.New("friction store unavailable")
		}
		defer db.Close()
		if err := verifyFrictionSQLite(db); err != nil {
			return summary, err
		}
		storeID, err := frictionSQLiteStoreIdentity(db)
		if err != nil || (markerPresent && verifyFrictionStoragePair(db, marker) != nil) {
			return summary, errors.New("friction store identity mismatch")
		}
		if err := applyFrictionSQLiteImport(db, reportsPath, incoming, &summary); err != nil {
			return frictionSQLiteImportSummary{}, err
		}
		if err := writeFrictionStorageMarker(stateDir, storeID); err != nil {
			return frictionSQLiteImportSummary{}, errors.New("friction storage marker could not be installed")
		}
		return summary, nil
	}
	return createAndImportFrictionSQLite(stateDir, reportsPath, incoming, &summary)
}

func syncFrictionSQLite(stateDir, reportsPath string, dryRun bool) (frictionSQLiteImportSummary, error) {
	return syncFrictionSQLiteContext(context.Background(), stateDir, reportsPath, dryRun, "")
}

func syncFrictionSQLiteContext(ctx context.Context, stateDir, reportsPath string, dryRun bool, expectedStoreID string) (frictionSQLiteImportSummary, error) {
	var summary frictionSQLiteImportSummary
	marked, err := readFrictionStorageMarker(stateDir)
	if err != nil || !marked {
		return summary, errors.New("SQLite friction store is not enabled")
	}
	store, err := openFrictionSQLiteContext(ctx, stateDir, dryRun)
	if err != nil {
		return summary, err
	}
	defer store.close()
	if expectedStoreID != "" {
		var storeID string
		err := store.db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key='store_id'").Scan(&storeID)
		if err != nil || !validFrictionStoreID(expectedStoreID) || storeID != expectedStoreID {
			return summary, errors.New("friction store identity mismatch")
		}
	}
	if dryRun {
		memory, err := openFrictionMemoryStore()
		if err != nil {
			return summary, err
		}
		defer memory.Close()
		if err := copyFrictionSQLiteState(store.db, memory); err != nil {
			return summary, errors.New("friction store unavailable")
		}
		if err := applyFrictionSQLiteImportContext(ctx, memory, reportsPath, nil, &summary, nil, nil); err != nil {
			return frictionSQLiteImportSummary{}, err
		}
		return summary, nil
	}
	if err := applyFrictionSQLiteImportContext(ctx, store.db, reportsPath, nil, &summary, nil, nil); err != nil {
		return frictionSQLiteImportSummary{}, err
	}
	return summary, nil
}

func createAndImportFrictionSQLite(stateDir, reportsPath string, incoming map[string]frictionDisposition, summary *frictionSQLiteImportSummary) (frictionSQLiteImportSummary, error) {
	storeID, err := newFrictionStoreID()
	if err != nil {
		return frictionSQLiteImportSummary{}, err
	}
	stagePath := filepath.Join(stateDir, ".friction-inbox.sqlite.migration-stage")
	stage, err := os.OpenFile(stagePath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return frictionSQLiteImportSummary{}, errors.New("friction store could not be staged")
	}
	if err := stage.Chmod(0o600); err != nil {
		stage.Close()
		os.Remove(stagePath)
		return frictionSQLiteImportSummary{}, errors.New("friction store could not be staged")
	}
	if err := stage.Close(); err != nil {
		os.Remove(stagePath)
		return frictionSQLiteImportSummary{}, errors.New("friction store could not be staged")
	}
	defer os.Remove(stagePath)
	db, err := openFrictionSQLiteFile(stagePath, false)
	if err != nil {
		return frictionSQLiteImportSummary{}, errors.New("friction store could not be initialized")
	}
	if err := createFrictionSQLiteSchema(db); err != nil {
		db.Close()
		return frictionSQLiteImportSummary{}, err
	}
	if err := initializeFrictionSQLiteMetadata(db, storeID); err != nil {
		db.Close()
		return frictionSQLiteImportSummary{}, errors.New("friction store metadata could not be initialized")
	}
	if err := applyFrictionSQLiteImport(db, reportsPath, incoming, summary); err != nil {
		db.Close()
		return frictionSQLiteImportSummary{}, err
	}
	if err := db.Close(); err != nil {
		return frictionSQLiteImportSummary{}, errors.New("friction store could not be finalized")
	}
	file, err := os.OpenFile(stagePath, os.O_RDONLY, 0)
	if err != nil {
		return frictionSQLiteImportSummary{}, errors.New("friction store could not be finalized")
	}
	err = file.Sync()
	file.Close()
	if err != nil {
		return frictionSQLiteImportSummary{}, errors.New("friction store could not be finalized")
	}
	path := frictionSQLitePath(stateDir)
	if err := os.Link(stagePath, path); err != nil {
		return frictionSQLiteImportSummary{}, errors.New("friction store appeared during migration; retry after review")
	}
	if err := syncDirectory(stateDir); err != nil {
		os.Remove(path)
		return frictionSQLiteImportSummary{}, errors.New("friction store could not be committed")
	}
	if err := writeFrictionStorageMarker(stateDir, storeID); err != nil {
		return frictionSQLiteImportSummary{}, errors.New("friction storage marker could not be installed")
	}
	return *summary, nil
}

func cleanupFrictionSQLiteStage(stateDir string) error {
	path := filepath.Join(stateDir, ".friction-inbox.sqlite.migration-stage")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || !privateOwner(info) {
		return errors.New("interrupted friction migration stage is unsafe; refusing cleanup")
	}
	if err := os.Remove(path); err != nil {
		return errors.New("interrupted friction migration stage could not be cleared")
	}
	return syncDirectory(stateDir)
}

func openFrictionMemoryStore() (*sql.DB, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := createFrictionSQLiteSchema(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := initializeFrictionSQLiteMetadata(db, strings.Repeat("0", 64)); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func copyFrictionSQLiteState(source, target *sql.DB) error {
	if err := verifyFrictionSQLite(source); err != nil {
		return err
	}
	conn, err := target.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	for _, table := range []struct {
		query  string
		insert string
		args   func(*sql.Rows) ([]any, error)
	}{
		{
			query:  `SELECT key,value FROM metadata`,
			insert: `INSERT OR REPLACE INTO metadata(key,value) VALUES(?,?)`,
			args: func(rows *sql.Rows) ([]any, error) {
				var key, value string
				if err := rows.Scan(&key, &value); err != nil {
					return nil, err
				}
				return []any{key, value}, nil
			},
		},
		{
			query:  `SELECT id,created_at,created_at_ns,status,service,title,intent,details,workaround FROM reports`,
			insert: `INSERT INTO reports(id,created_at,created_at_ns,status,service,title,intent,details,workaround) VALUES(?,?,?,?,?,?,?,?,?)`,
			args: func(rows *sql.Rows) ([]any, error) {
				var report frictionSQLiteReport
				if err := rows.Scan(&report.ID, &report.CreatedAt, &report.CreatedAtNS, &report.Status, &report.Service, &report.Title, &report.Intent, &report.Details, &report.Workaround); err != nil {
					return nil, err
				}
				return []any{report.ID, report.CreatedAt, report.CreatedAtNS, report.Status, report.Service, report.Title, report.Intent, report.Details, report.Workaround}, nil
			},
		},
		{
			query:  `SELECT report_id,disposition,reference,verified FROM dispositions`,
			insert: `INSERT INTO dispositions(report_id,disposition,reference,verified) VALUES(?,?,?,?)`,
			args: func(rows *sql.Rows) ([]any, error) {
				var record frictionDisposition
				if err := rows.Scan(&record.ReportID, &record.Disposition, &record.Reference, &record.Verified); err != nil {
					return nil, err
				}
				return []any{record.ReportID, record.Disposition, record.Reference, record.Verified}, nil
			},
		},
	} {
		rows, err := source.Query(table.query)
		if err != nil {
			return err
		}
		for rows.Next() {
			args, err := table.args(rows)
			if err != nil {
				rows.Close()
				return err
			}
			if _, err := conn.ExecContext(context.Background(), table.insert, args...); err != nil {
				rows.Close()
				return err
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	if _, err := conn.ExecContext(context.Background(), "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

func loadFrictionDispositionInput(path string) (map[string]frictionDisposition, error) {
	if path == "" {
		return map[string]frictionDisposition{}, nil
	}
	if !safeFrictionPathParents(path) {
		return nil, errors.New("private disposition store unavailable")
	}
	read := readFrictionDispositions(path)
	if read.State == "unavailable" {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return map[string]frictionDisposition{}, nil
		}
		return nil, errors.New("existing disposition store unavailable")
	}
	return read.Records, nil
}

func applyFrictionSQLiteImport(db *sql.DB, reportsPath string, incoming map[string]frictionDisposition, summary *frictionSQLiteImportSummary) error {
	return applyFrictionSQLiteImportWithHooks(db, reportsPath, incoming, summary, nil, nil)
}

func applyFrictionSQLiteImportWithHook(db *sql.DB, reportsPath string, incoming map[string]frictionDisposition, summary *frictionSQLiteImportSummary, beforeCommit func() error) error {
	return applyFrictionSQLiteImportWithHooks(db, reportsPath, incoming, summary, beforeCommit, nil)
}

func applyFrictionSQLiteImportWithHooks(db *sql.DB, reportsPath string, incoming map[string]frictionDisposition, summary *frictionSQLiteImportSummary, beforeCommit, afterSourceRead func() error) error {
	return applyFrictionSQLiteImportContext(context.Background(), db, reportsPath, incoming, summary, beforeCommit, afterSourceRead)
}

func applyFrictionSQLiteImportContext(ctx context.Context, db *sql.DB, reportsPath string, incoming map[string]frictionDisposition, summary *frictionSQLiteImportSummary, beforeCommit, afterSourceRead func() error) error {
	var committedSummary frictionSQLiteImportSummary
	conn, err := db.Conn(ctx)
	if err != nil {
		return errors.New("friction store unavailable")
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return errors.New("friction store is busy or unavailable")
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	if _, err := conn.ExecContext(ctx, `CREATE TEMP TABLE incoming_reports (
		id TEXT PRIMARY KEY,created_at TEXT NOT NULL,created_at_ns INTEGER NOT NULL,status TEXT NOT NULL,
		service TEXT NOT NULL,title TEXT NOT NULL,intent TEXT NOT NULL,details TEXT NOT NULL,workaround TEXT NOT NULL
	) WITHOUT ROWID`); err != nil {
		return errors.New("friction import could not start")
	}
	if _, err := conn.ExecContext(ctx, `CREATE TEMP TABLE seen_report_ids(id TEXT PRIMARY KEY) WITHOUT ROWID`); err != nil {
		return errors.New("friction import could not start")
	}
	if _, err := conn.ExecContext(ctx, `CREATE TEMP TABLE prior_reports (
		id TEXT PRIMARY KEY,created_at TEXT NOT NULL,created_at_ns INTEGER NOT NULL,status TEXT NOT NULL,
		service TEXT NOT NULL,title TEXT NOT NULL,intent TEXT NOT NULL,details TEXT NOT NULL,workaround TEXT NOT NULL
	) WITHOUT ROWID`); err != nil {
		return errors.New("friction import could not start")
	}
	if _, err := conn.ExecContext(ctx, `CREATE TEMP TABLE prior_seen_report_ids(id TEXT PRIMARY KEY) WITHOUT ROWID`); err != nil {
		return errors.New("friction import could not start")
	}
	var priorSourceBytes, priorSourceSHA256 string
	if err := conn.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key='source_bytes'").Scan(&priorSourceBytes); err != nil {
		return errors.New("friction source state unavailable")
	}
	if err := conn.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key='source_sha256'").Scan(&priorSourceSHA256); err != nil {
		return errors.New("friction source state unavailable")
	}
	priorBytes, err := strconv.ParseInt(priorSourceBytes, 10, 64)
	if err != nil || priorBytes < 0 || len(priorSourceSHA256) != 64 {
		return errors.New("friction source checkpoint is invalid")
	}
	if _, err := hex.DecodeString(priorSourceSHA256); err != nil {
		return errors.New("friction source checkpoint is invalid")
	}
	stats, err := loadWholeFrictionSourceContext(ctx, conn, reportsPath, priorBytes, priorSourceSHA256, afterSourceRead)
	if err != nil {
		return err
	}
	if !stats.HadSource && priorBytes > 0 {
		return errors.New("friction report source is missing; refusing stale sync")
	}
	if stats.HadSource && stats.SourceSize < priorBytes {
		return errors.New("friction report source is shorter than the last import")
	}
	if err := verifyExistingFrictionReportsMatchPrefix(ctx, conn); err != nil {
		return err
	}
	merge, err := mergeIncomingFrictionReports(ctx, conn)
	if err != nil {
		return errors.New("friction report merge failed")
	}
	current, err := loadFrictionDispositionsFromConnContext(ctx, conn)
	if err != nil {
		return errors.New("friction disposition store unavailable")
	}
	merged, dispositionSummary, err := mergeFrictionDispositionRecords(current, incoming)
	if err != nil {
		return err
	}
	if _, err := encodeFrictionDispositionFile(merged); err != nil {
		return errors.New("merged disposition store exceeds limits")
	}
	if incoming != nil {
		for id, record := range merged {
			if existing, ok := current[id]; ok && sameFrictionDisposition(existing, record) {
				continue
			}
			if _, err := conn.ExecContext(ctx, `INSERT INTO dispositions(report_id,disposition,reference,verified)
				VALUES(?,?,?,?) ON CONFLICT(report_id) DO UPDATE SET disposition=excluded.disposition,reference=excluded.reference,verified=excluded.verified`,
				record.ReportID, record.Disposition, record.Reference, record.Verified); err != nil {
				return errors.New("friction dispositions could not be saved")
			}
		}
	}
	sourceState := stats.State
	if sourceState == "" {
		sourceState = "empty"
	}
	var priorReports int
	if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM reports").Scan(&priorReports); err != nil {
		return errors.New("friction store summary unavailable")
	}
	if !stats.HadSource && priorReports > 0 {
		return errors.New("friction report source is missing; refusing stale sync")
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO metadata(key,value) VALUES
		('source_state',?),('source_skipped',?),('source_omitted','0'),('source_pending',?),('source_bytes',?),('source_mtime_ns',?),('source_sha256',?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value WHERE metadata.value<>excluded.value`,
		sourceState, strconv.Itoa(stats.Skipped+stats.Duplicates), boolString(stats.Pending), strconv.FormatInt(stats.SourceSize, 10), strconv.FormatInt(stats.SourceMtimeNS, 10), stats.SourceSHA256); err != nil {
		return errors.New("friction source state could not be saved")
	}
	var total int
	if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM reports").Scan(&total); err != nil {
		return errors.New("friction store summary unavailable")
	}
	committedSummary.ReportsAdded = merge.Added
	committedSummary.ReportsUpdated = merge.Updated
	committedSummary.ReportsUnchanged = merge.Unchanged
	committedSummary.ReportRows = total
	committedSummary.Skipped = stats.Skipped
	committedSummary.DuplicateRows = stats.Duplicates
	committedSummary.PendingAppend = stats.Pending
	committedSummary.DispositionsAdded = dispositionSummary.Added
	committedSummary.DispositionsUpdate = dispositionSummary.Updated
	committedSummary.DispositionsSame = dispositionSummary.Unchanged
	if beforeCommit != nil {
		if err := beforeCommit(); err != nil {
			return errors.New("friction import interrupted before commit")
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return errors.New("friction import could not commit")
	}
	committed = true
	if summary != nil {
		*summary = committedSummary
	}
	return nil
}

func boolString(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func loadWholeFrictionSourceContext(ctx context.Context, conn *sql.Conn, path string, priorBytes int64, priorSHA256 string, afterSnapshotRead func() error) (frictionSourceImportStats, error) {
	stats := frictionSourceImportStats{State: "empty"}
	emptyHash := sha256.Sum256(nil)
	if path == "" || !safeFrictionPathParents(path) {
		return stats, errors.New("friction report source unavailable")
	}
	before, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		stats.SourceSHA256 = hex.EncodeToString(emptyHash[:])
		if priorBytes != 0 || priorSHA256 != stats.SourceSHA256 {
			return stats, errors.New("friction report source is missing or has changed")
		}
		return stats, nil
	}
	if err != nil || !before.Mode().IsRegular() || !privateOwner(before) {
		return stats, errors.New("friction report source unavailable")
	}
	f, err := openPrivateFile(path)
	if err != nil {
		return stats, errors.New("friction report source unavailable")
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !privateOwner(opened) || !os.SameFile(before, opened) {
		return stats, errors.New("friction report source changed during import")
	}
	if priorBytes < 0 || opened.Size() < priorBytes {
		return stats, errors.New("friction report source is shorter than the last import")
	}
	stats.HadSource, stats.SourceSize, stats.SourceMtimeNS = true, opened.Size(), opened.ModTime().UnixNano()
	fullHash := sha256.New()
	prefixHash := sha256.New()
	prefixRemaining := priorBytes
	reader := bufio.NewReaderSize(io.LimitReader(f, opened.Size()), 64<<10)
	var line []byte
	var priorLine []byte
	var priorStats frictionSourceImportStats
	var pendingTail []byte
	for {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		part, readErr := reader.ReadSlice('\n')
		_, _ = fullHash.Write(part)
		if prefixRemaining > 0 {
			prefixLength := int64(len(part))
			if prefixLength > prefixRemaining {
				prefixLength = prefixRemaining
			}
			prefixPart := part[:prefixLength]
			_, _ = prefixHash.Write(prefixPart)
			priorLine = append(priorLine, prefixPart...)
			for {
				newline := bytes.IndexByte(priorLine, '\n')
				if newline < 0 {
					break
				}
				if err := importWholeFrictionLineTo(ctx, conn, priorLine[:newline], &priorStats, "prior_reports", "prior_seen_report_ids"); err != nil {
					return stats, err
				}
				priorLine = priorLine[newline+1:]
				if len(priorLine) == 0 {
					priorLine = nil
				}
			}
			prefixRemaining -= prefixLength
		}
		line = append(line, part...)
		if len(line) > frictionImportMaxLineBytes {
			return stats, errors.New("friction report line exceeds migration limit")
		}
		if readErr == nil {
			if err := importWholeFrictionLineTo(ctx, conn, line[:len(line)-1], &stats, "incoming_reports", "seen_report_ids"); err != nil {
				return stats, err
			}
			line = line[:0]
			continue
		}
		if errors.Is(readErr, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(readErr, io.EOF) {
			if len(line) > 0 {
				pendingTail = append([]byte(nil), line...)
			}
			break
		}
		return stats, errors.New("friction report source read failed")
	}
	if afterSnapshotRead != nil {
		if err := afterSnapshotRead(); err != nil {
			return stats, errors.New("friction report source changed during import")
		}
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(opened, after) || after.Size() < opened.Size() {
		return stats, errors.New("friction report source changed during import")
	}
	if prefixRemaining != 0 || hex.EncodeToString(prefixHash.Sum(nil)) != priorSHA256 {
		return stats, errors.New("friction report source history changed since the last import")
	}
	if len(priorLine) > 0 {
		if err := importWholeFrictionLineTo(ctx, conn, priorLine, &priorStats, "prior_reports", "prior_seen_report_ids"); err != nil {
			return stats, err
		}
	}
	pathAfter, err := os.Lstat(path)
	if err != nil || !os.SameFile(opened, pathAfter) {
		return stats, errors.New("friction report source changed during import")
	}
	if after.Size() > opened.Size() || after.ModTime().UnixNano() != opened.ModTime().UnixNano() {
		stats.Pending = true
	}
	stats.SourceSHA256 = hex.EncodeToString(fullHash.Sum(nil))
	if len(pendingTail) > 0 {
		if stats.Pending {
			return stats, errors.New("friction report source changed during import")
		} else if err := importWholeFrictionLineTo(ctx, conn, pendingTail, &stats, "incoming_reports", "seen_report_ids"); err != nil {
			return stats, err
		}
	}
	if stats.Skipped > 0 || stats.Duplicates > 0 || stats.Pending {
		stats.State = "partial"
	} else if stats.ValidRows > 0 {
		stats.State = "ready"
	}
	return stats, nil
}

func verifyExistingFrictionReportsMatchPrefix(ctx context.Context, conn *sql.Conn) error {
	var mismatches int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM reports r LEFT JOIN prior_reports i ON i.id=r.id
		WHERE i.id IS NULL OR r.created_at<>i.created_at OR r.created_at_ns<>i.created_at_ns OR r.status<>i.status OR
		r.service<>i.service OR r.title<>i.title OR r.intent<>i.intent OR r.details<>i.details OR r.workaround<>i.workaround`).Scan(&mismatches); err != nil {
		return errors.New("friction store could not be compared with its source")
	}
	var priorCount, reportCount int
	if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM prior_reports").Scan(&priorCount); err != nil {
		return errors.New("friction source prefix could not be counted")
	}
	if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM reports").Scan(&reportCount); err != nil {
		return errors.New("friction store could not be counted")
	}
	if mismatches != 0 || reportCount != priorCount {
		return errors.New("existing friction rows do not match the imported source prefix")
	}
	return nil
}

func importWholeFrictionLineTo(ctx context.Context, conn *sql.Conn, data []byte, stats *frictionSourceImportStats, reportsTable, seenTable string) error {
	if !((reportsTable == "incoming_reports" && seenTable == "seen_report_ids") || (reportsTable == "prior_reports" && seenTable == "prior_seen_report_ids")) {
		return errors.New("invalid internal friction import table")
	}
	data = []byte(strings.TrimSuffix(strings.TrimSuffix(string(data), "\r"), "\n"))
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	report, err := frictionSQLiteReportFromSource(data)
	if err != nil {
		stats.Skipped++
		return nil
	}
	stats.ValidRows++
	seen, err := conn.ExecContext(ctx, "INSERT OR IGNORE INTO "+seenTable+"(id) VALUES(?)", report.ID)
	if err != nil {
		return err
	}
	if n, _ := seen.RowsAffected(); n == 0 {
		stats.Duplicates++
	}
	_, err = conn.ExecContext(ctx, `INSERT INTO `+reportsTable+`(id,created_at,created_at_ns,status,service,title,intent,details,workaround)
		VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET created_at=excluded.created_at,created_at_ns=excluded.created_at_ns,status=excluded.status,
		service=excluded.service,title=excluded.title,intent=excluded.intent,details=excluded.details,workaround=excluded.workaround`,
		report.ID, report.CreatedAt, report.CreatedAtNS, report.Status, report.Service, report.Title, report.Intent, report.Details, report.Workaround)
	return err
}

type frictionReportMergeCounts struct{ Added, Updated, Unchanged int }

func mergeIncomingFrictionReports(ctx context.Context, conn *sql.Conn) (frictionReportMergeCounts, error) {
	var counts frictionReportMergeCounts
	queries := []struct {
		target *int
		query  string
	}{
		{&counts.Added, `SELECT count(*) FROM incoming_reports i LEFT JOIN reports r ON r.id=i.id WHERE r.id IS NULL`},
		{&counts.Updated, `SELECT count(*) FROM incoming_reports i JOIN reports r ON r.id=i.id WHERE
			r.created_at<>i.created_at OR r.created_at_ns<>i.created_at_ns OR r.status<>i.status OR r.service<>i.service OR
			r.title<>i.title OR r.intent<>i.intent OR r.details<>i.details OR r.workaround<>i.workaround`},
		{&counts.Unchanged, `SELECT count(*) FROM incoming_reports i JOIN reports r ON r.id=i.id WHERE
			r.created_at=i.created_at AND r.created_at_ns=i.created_at_ns AND r.status=i.status AND r.service=i.service AND
			r.title=i.title AND r.intent=i.intent AND r.details=i.details AND r.workaround=i.workaround`},
	}
	for _, item := range queries {
		if err := conn.QueryRowContext(ctx, item.query).Scan(item.target); err != nil {
			return counts, err
		}
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO reports(id,created_at,created_at_ns,status,service,title,intent,details,workaround)
		SELECT id,created_at,created_at_ns,status,service,title,intent,details,workaround FROM incoming_reports WHERE 1
		ON CONFLICT(id) DO UPDATE SET created_at=excluded.created_at,created_at_ns=excluded.created_at_ns,status=excluded.status,
		service=excluded.service,title=excluded.title,intent=excluded.intent,details=excluded.details,workaround=excluded.workaround
		WHERE reports.created_at<>excluded.created_at OR reports.created_at_ns<>excluded.created_at_ns OR reports.status<>excluded.status OR
		reports.service<>excluded.service OR reports.title<>excluded.title OR reports.intent<>excluded.intent OR reports.details<>excluded.details OR reports.workaround<>excluded.workaround`); err != nil {
		return counts, err
	}
	return counts, nil
}

func loadFrictionDispositionsFromConn(conn *sql.Conn) (map[string]frictionDisposition, error) {
	return loadFrictionDispositionsFromConnContext(context.Background(), conn)
}

func loadFrictionDispositionsFromConnContext(ctx context.Context, conn *sql.Conn) (map[string]frictionDisposition, error) {
	rows, err := conn.QueryContext(ctx, `SELECT report_id,disposition,reference,verified FROM dispositions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := map[string]frictionDisposition{}
	for rows.Next() {
		var record frictionDisposition
		if err := rows.Scan(&record.ReportID, &record.Disposition, &record.Reference, &record.Verified); err != nil {
			return nil, err
		}
		if err := validateFrictionDispositionRecord(record); err != nil {
			return nil, errors.New("invalid friction disposition store")
		}
		records[record.ReportID] = record
	}
	return records, rows.Err()
}

func mergeFrictionDispositionRecords(current, incoming map[string]frictionDisposition) (map[string]frictionDisposition, frictionDispositionMergeSummary, error) {
	merged := make(map[string]frictionDisposition, len(current)+len(incoming))
	for id, record := range current {
		merged[id] = record
	}
	var summary frictionDispositionMergeSummary
	for id, record := range incoming {
		if err := validateFrictionDispositionRecord(record); err != nil {
			return nil, summary, errors.New("invalid disposition import")
		}
		if existing, ok := merged[id]; ok {
			if sameFrictionDisposition(existing, record) {
				summary.Unchanged++
				continue
			}
			if !verifiedFrictionDispositionTransition(existing, record) {
				return nil, summary, errors.New("conflicting disposition import")
			}
			merged[id] = record
			summary.Updated++
			continue
		}
		merged[id] = record
		summary.Added++
	}
	return merged, summary, nil
}

func importFrictionDispositionsSQLite(stateDir, inputPath string, dryRun bool) (frictionDispositionImportSummary, error) {
	var summary frictionDispositionImportSummary
	_, marked, err := readFrictionStorageMode(stateDir)
	if err != nil || !marked {
		return summary, errors.New("SQLite friction store is not enabled")
	}
	if !safeFrictionPathParents(inputPath) {
		return summary, errors.New("private disposition import unavailable")
	}
	data, err := readPrivate(inputPath, frictionDispositionsMaxBytes)
	if err != nil {
		return summary, errors.New("private disposition import unavailable")
	}
	_, incoming, err := decodeFrictionDispositionFile(data)
	if err != nil {
		return summary, errors.New("invalid disposition import")
	}
	if dryRun {
		store, err := openFrictionSQLite(stateDir, true)
		if err != nil {
			return summary, err
		}
		defer store.close()
		conn, err := store.db.Conn(context.Background())
		if err != nil {
			return summary, err
		}
		defer conn.Close()
		current, err := loadFrictionDispositionsFromConn(conn)
		if err != nil {
			return summary, err
		}
		merged, counts, err := mergeFrictionDispositionRecords(current, incoming)
		if err != nil {
			return summary, err
		}
		if _, err := encodeFrictionDispositionFile(merged); err != nil {
			return summary, errors.New("merged disposition store exceeds limits")
		}
		return frictionDispositionImportSummary{Added: counts.Added, Updated: counts.Updated, Unchanged: counts.Unchanged}, nil
	}
	return importFrictionDispositionsSQLiteApply(stateDir, inputPath, incoming)
}

func importFrictionDispositionsSQLiteApply(stateDir, inputPath string, incoming map[string]frictionDisposition) (frictionDispositionImportSummary, error) {
	var summary frictionDispositionImportSummary
	marker, marked, err := readFrictionStorageMarkerData(stateDir)
	if err != nil || !marked || marker.Backend != "sqlite" {
		return summary, errors.New("SQLite friction store is not enabled")
	}
	path := frictionSQLitePath(stateDir)
	db, err := openFrictionSQLiteFile(path, false)
	if err != nil {
		return summary, errors.New("friction store unavailable")
	}
	defer db.Close()
	if err := verifyFrictionSQLite(db); err != nil {
		return summary, err
	}
	if err := verifyFrictionStoragePair(db, marker); err != nil {
		return summary, err
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		return summary, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "BEGIN IMMEDIATE"); err != nil {
		return summary, errors.New("friction store is busy or unavailable")
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	current, err := loadFrictionDispositionsFromConn(conn)
	if err != nil {
		return summary, err
	}
	merged, counts, err := mergeFrictionDispositionRecords(current, incoming)
	if err != nil {
		return summary, err
	}
	if _, err := encodeFrictionDispositionFile(merged); err != nil {
		return summary, errors.New("merged disposition store exceeds limits")
	}
	for id, record := range merged {
		if old, ok := current[id]; ok && sameFrictionDisposition(old, record) {
			continue
		}
		if _, err := conn.ExecContext(context.Background(), `INSERT INTO dispositions(report_id,disposition,reference,verified) VALUES(?,?,?,?) ON CONFLICT(report_id) DO UPDATE SET disposition=excluded.disposition,reference=excluded.reference,verified=excluded.verified`, record.ReportID, record.Disposition, record.Reference, record.Verified); err != nil {
			return summary, errors.New("friction dispositions could not be saved")
		}
	}
	if _, err := conn.ExecContext(context.Background(), "COMMIT"); err != nil {
		return summary, errors.New("friction disposition import could not commit")
	}
	committed = true
	return frictionDispositionImportSummary{Added: counts.Added, Updated: counts.Updated, Unchanged: counts.Unchanged}, nil
}

func validateFrictionLegacyRollback(source *sql.DB, reportsPath string) error {
	if reportsPath == "" {
		return errors.New("legacy report source is unavailable; refusing rollback")
	}
	memory, err := openFrictionMemoryStore()
	if err != nil {
		return errors.New("legacy report source could not be checked")
	}
	defer memory.Close()
	if err := copyFrictionSQLiteState(source, memory); err != nil {
		return errors.New("friction store could not be checked for rollback")
	}
	var syncSummary frictionSQLiteImportSummary
	if err := applyFrictionSQLiteImport(memory, reportsPath, nil, &syncSummary); err != nil {
		return errors.New("legacy report source does not continue the imported history")
	}
	if syncSummary.PendingAppend || syncSummary.Skipped != 0 || syncSummary.DuplicateRows != 0 {
		return errors.New("legacy report source is partial or changing; refusing rollback")
	}
	legacy := readFrictionReports(reportsPath)
	if legacy.State != "ready" && legacy.State != "empty" {
		return errors.New("legacy report reader cannot represent the current source; refusing rollback")
	}
	legacyReports := make(map[string]frictionReport, len(legacy.Reports))
	for _, report := range legacy.Reports {
		legacyReports[report.ID] = report
	}
	rows, err := memory.Query(`SELECT id,created_at,status,service,title,intent,details,workaround FROM reports`)
	if err != nil {
		return errors.New("legacy report comparison failed")
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id, createdAtText string
		var report frictionReport
		if err := rows.Scan(&id, &createdAtText, &report.Status, &report.Service, &report.Title, &report.Intent, &report.Details, &report.Workaround); err != nil {
			return errors.New("legacy report comparison failed")
		}
		createdAt, err := time.Parse(time.RFC3339Nano, createdAtText)
		legacyReport, found := legacyReports[id]
		if err != nil || !found {
			return errors.New("legacy report source is missing imported rows; refusing rollback")
		}
		report.ID = id
		report.CreatedAt = createdAt.UTC()
		if report != legacyReport {
			return errors.New("legacy report content differs from SQLite; refusing rollback")
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return errors.New("legacy report comparison failed")
	}
	if count != len(legacyReports) {
		return errors.New("legacy report source differs from SQLite; refusing rollback")
	}
	return nil
}

func rollbackFrictionSQLite(stateDir, reportsPath string, apply bool) (int, error) {
	marker, marked, err := readFrictionStorageMode(stateDir)
	if err != nil || !marked {
		return 0, errors.New("SQLite friction store is not enabled")
	}
	store, err := openFrictionSQLite(stateDir, true)
	if err != nil {
		return 0, err
	}
	defer store.close()
	if err := validateFrictionLegacyRollback(store.db, reportsPath); err != nil {
		return 0, err
	}
	conn, err := store.db.Conn(context.Background())
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	records, err := loadFrictionDispositionsFromConn(conn)
	if err != nil {
		return 0, err
	}
	if _, err := encodeFrictionDispositionFile(records); err != nil {
		return 0, errors.New("friction dispositions cannot be replayed to legacy store")
	}
	if !apply {
		return len(records), nil
	}
	if err := replayFrictionRollback(stateDir, marker.StoreID, records, writeFrictionStorageMarkerBackend); err != nil {
		return 0, err
	}
	return len(records), nil
}

func replayFrictionRollback(stateDir, storeID string, records map[string]frictionDisposition, writeMarker func(string, string, string) error) error {
	if err := writeFrictionDispositionFile(stateDir, records); err != nil {
		return errors.New("legacy disposition replay may be incomplete; verify sidecar and storage marker before restarting")
	}
	// The sidecar is durable before atomically switching the marker to legacy.
	// The SQLite database and its identity remain as a rollback checkpoint.
	if err := writeMarker(stateDir, "legacy", storeID); err != nil {
		return errors.New("legacy disposition replay saved; storage marker state is uncertain, verify marker and both stores before restarting")
	}
	return nil
}

func writeFrictionSQLiteImportSummary(w io.Writer, summary frictionSQLiteImportSummary, dryRun bool) {
	verb := "Imported"
	ending := ""
	if dryRun {
		verb = "Preview"
		ending = "; store unchanged"
	}
	_, _ = fmt.Fprintf(w, "%s: %d report rows (%d added, %d updated, %d unchanged), %d skipped, %d duplicate, %d dispositions added, %d updated, %d unchanged%s\n",
		verb, summary.ReportRows, summary.ReportsAdded, summary.ReportsUpdated, summary.ReportsUnchanged,
		summary.Skipped, summary.DuplicateRows, summary.DispositionsAdded, summary.DispositionsUpdate, summary.DispositionsSame, ending)
}
