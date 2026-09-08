package database

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhpenta/starterB/internal/config"
)

func TestApplyMigrationsCreatesLocalSchemaAndIsIdempotent(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "starter-b.db")
	db, err := GetConnection(config.Database{
		TursoConnectionString: "file:" + databasePath,
	})
	if err != nil {
		t.Fatalf("get local connection: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	for i := 0; i < 2; i++ {
		if err := ApplyMigrations(context.Background(), db); err != nil {
			t.Fatalf("apply migrations pass %d: %v", i+1, err)
		}
	}

	var applicationTables int
	if err := db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name != 'schema_migrations'",
	).Scan(&applicationTables); err != nil {
		t.Fatal(err)
	}
	if applicationTables != 0 {
		t.Fatalf("fresh starter has %d application tables, want 0", applicationTables)
	}

	var migrationCount int
	if err := db.QueryRowContext(
		context.Background(),
		"SELECT COUNT(*) FROM schema_migrations",
	).Scan(&migrationCount); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if migrationCount != 0 {
		t.Fatalf("migration count = %d, want 0", migrationCount)
	}
}

func TestGetConnectionReturnsPingError(t *testing.T) {
	db, err := GetConnection(config.Database{
		TursoConnectionString: "unsupported://database",
	})
	if err == nil {
		t.Fatal("expected ping error, got nil")
	}
	if db != nil {
		t.Fatal("database handle must be nil after failed ping")
	}
	if !strings.Contains(err.Error(), "pinging database") {
		t.Fatalf("error = %q, want ping context", err)
	}
}
