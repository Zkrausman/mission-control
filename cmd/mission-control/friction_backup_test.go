package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestFrictionBackupRestore(t *testing.T) {
	for _, journal := range []string{"delete", "wal"} {
		t.Run(journal, func(t *testing.T) {
			src, dst := privateFrictionTestDir(t), privateFrictionTestDir(t)
			reports := writeFrictionFixture(t, privateFrictionTestDir(t), "reports.jsonl",
				syntheticFrictionJSONL("fr-00000001", "2026-12-15T19:00:00Z")+"\n"+
					syntheticFrictionJSONL("fr-00000002", "2026-12-15T20:00:00Z")+"\n")
			dispositions := writeFrictionFixture(t, src, frictionDispositionFileName,
				`{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"no_action_needed"}]}`)
			if _, err := migrateFrictionSQLite(src, reports, dispositions, false); err != nil {
				t.Fatal(err)
			}
			source := frictionSQLitePath(src)
			db, err := openFrictionSQLiteFile(source, false)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			// Only the disposable source exercises WAL. Managed stores require DELETE.
			var mode string
			if err := db.QueryRow("PRAGMA journal_mode=" + journal).Scan(&mode); err != nil || mode != journal {
				t.Fatalf("journal %q: %v", mode, err)
			}
			if _, err := db.Exec("UPDATE reports SET title='Committed fixture' WHERE id='fr-00000002'"); err != nil {
				t.Fatal(err)
			}
			if journal == "wal" {
				if info, err := os.Stat(source + "-wal"); err != nil || info.Size() <= 32 {
					t.Fatal("missing committed WAL frames")
				}
			}
			checkBackupRows(t, source, db)
			backup := writeFrictionFixture(t, privateFrictionTestDir(t), "backup.db", "")
			if _, err := db.Exec("VACUUM INTO ?", backup); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			copyDB, err := openFrictionSQLiteFile(backup, true)
			if err != nil {
				t.Fatal(err)
			}
			defer copyDB.Close()
			checkBackupRows(t, backup, copyDB)
			for name, path := range map[string]string{frictionSQLiteFileName: backup, frictionStorageMarkerName: filepath.Join(src, frictionStorageMarkerName)} {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				writeFrictionFixture(t, dst, name, string(data))
			}
			restored, err := openFrictionSQLite(dst, true)
			if err != nil {
				t.Fatal(err)
			}
			defer restored.close()
			checkBackupRows(t, frictionSQLitePath(dst), restored.db)
		})
	}
}

func checkBackupRows(t *testing.T, path string, db *sql.DB) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Fatalf("expected private regular database: %v", err)
	}
	var integrity, title string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("integrity %q: %v", integrity, err)
	}
	for table, want := range map[string]int{"metadata": 9, "reports": 2, "dispositions": 1} {
		var got int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&got); err != nil || got != want {
			t.Fatalf("%s got %d want %d: %v", table, got, want, err)
		}
	}
	if err := db.QueryRow("SELECT title FROM reports WHERE id='fr-00000002'").Scan(&title); err != nil || title != "Committed fixture" {
		t.Fatalf("committed title %q: %v", title, err)
	}
}
