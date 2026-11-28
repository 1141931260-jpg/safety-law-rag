package db

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenPragmasAndIdempotentMigrate(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	database, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer database.Close()

	var journalMode string
	if err := database.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode error = %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	var fk int
	if err := database.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatalf("query foreign_keys error = %v", err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys = %d, want 1", fk)
	}

	if err := Migrate(database); err != nil {
		t.Fatalf("first Migrate() error = %v", err)
	}
	if err := Migrate(database); err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}

	// Verify ensureColumn is idempotent on existing and new columns.
	tx, err := database.Begin()
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	if err := ensureColumn(tx, "documents", "title", "TEXT NOT NULL DEFAULT ''"); err != nil {
		t.Fatalf("ensureColumn(existing) error = %v", err)
	}
	if err := ensureColumn(tx, "documents", "doc_code_probe", "TEXT DEFAULT ''"); err != nil {
		t.Fatalf("ensureColumn(new) error = %v", err)
	}
	if err := ensureColumn(tx, "documents", "doc_code_probe", "TEXT DEFAULT ''"); err != nil {
		t.Fatalf("ensureColumn(duplicate) error = %v", err)
	}
	_ = tx.Rollback()
}
