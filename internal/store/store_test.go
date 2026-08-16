package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"foodbatch/internal/model"
	_ "modernc.org/sqlite"
)

// TestMigratePatchesLegacyLocationColumns simulates a database created by an
// earlier schema version that predates the enabled/quarantine columns on the
// locations table. CREATE TABLE IF NOT EXISTS cannot add columns to an
// already-existing table, so Migrate must backfill them idempotently.
func TestMigratePatchesLegacyLocationColumns(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	const legacyLocations = `CREATE TABLE locations (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  code        TEXT NOT NULL,
  name        TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  deleted_at  TEXT
);`
	if _, err := db.ExecContext(context.Background(), legacyLocations); err != nil {
		t.Fatalf("seed legacy locations table: %v", err)
	}
	if _, err := db.ExecContext(context.Background(),
		"INSERT INTO locations (code, name, description, created_at, updated_at) VALUES (?,?,?,?,?)",
		"A-01", "A区1架", "", "2026-08-16 12:00:00", "2026-08-16 12:00:00"); err != nil {
		t.Fatalf("seed legacy location row: %v", err)
	}

	st := NewFromDB(db, "sqlite")
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate legacy db: %v", err)
	}

	// After migration, location queries selecting enabled/quarantine must work,
	// and the pre-existing row must pick up the column defaults.
	locs, total, err := st.ListLocations(context.Background(), model.PageQuery{Page: 1, PageSize: 10}, "")
	if err != nil {
		t.Fatalf("ListLocations after migrate: %v", err)
	}
	if total != 1 || len(locs) != 1 {
		t.Fatalf("expected 1 location, got total=%d items=%d", total, len(locs))
	}
	if !locs[0].Enabled {
		t.Fatalf("legacy location should default to enabled=true, got %+v", locs[0])
	}
	if locs[0].Quarantine {
		t.Fatalf("legacy location should default to quarantine=false, got %+v", locs[0])
	}

	// A fresh location insert referencing the columns must succeed.
	loc := &model.Location{
		Code: "B-01", Name: "B区1架", Enabled: true, Quarantine: false,
		CreatedAt: "2026-08-16 12:00:00", UpdatedAt: "2026-08-16 12:00:00",
	}
	if err := st.CreateLocation(context.Background(), loc); err != nil {
		t.Fatalf("CreateLocation on backfilled table: %v", err)
	}

	// Re-running migrate on the now-current schema must be a no-op (idempotent).
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("re-migrate current db: %v", err)
	}
}
