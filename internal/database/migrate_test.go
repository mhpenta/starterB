package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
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

// openMigrationTestDB opens its own connection pool on path, like a separate
// application instance would, and ensures the bookkeeping table exists.
func openMigrationTestDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := GetConnection(config.Database{TursoConnectionString: "file:" + path})
	if err != nil {
		t.Fatalf("get local connection: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := ApplyMigrations(context.Background(), db); err != nil {
		t.Fatalf("apply embedded migrations: %v", err)
	}
	return db
}

func countRows(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var count int
	if err := db.QueryRowContext(context.Background(), query, args...).Scan(&count); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return count
}

// A second instance that passed the "already applied?" check before the first
// one committed must skip the migration rather than fail on its statements.
func TestApplyMigrationSkipsVersionAppliedByAnotherInstance(t *testing.T) {
	db := openMigrationTestDB(t, filepath.Join(t.TempDir(), "starter-b.db"))
	const version = "0001_widgets.sql"
	// Not idempotent on purpose: running it twice fails.
	const statement = "CREATE TABLE widgets (id INTEGER PRIMARY KEY); INSERT INTO widgets (id) VALUES (1);"

	for i := 0; i < 2; i++ {
		if err := applyMigration(context.Background(), db, version, statement); err != nil {
			t.Fatalf("apply pass %d: %v", i+1, err)
		}
	}

	if got := countRows(t, db, "SELECT COUNT(*) FROM widgets"); got != 1 {
		t.Fatalf("widgets rows = %d, want 1 (migration must run exactly once)", got)
	}
	if got := countRows(t, db, "SELECT COUNT(*) FROM schema_migrations WHERE version = ?", version); got != 1 {
		t.Fatalf("recorded versions = %d, want 1", got)
	}
}

func TestApplyMigrationIsSafeAcrossConcurrentInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "starter-b.db")
	const instances = 4
	pools := make([]*sql.DB, instances)
	for i := range pools {
		pools[i] = openMigrationTestDB(t, path)
	}
	const version = "0001_widgets.sql"
	const statement = "CREATE TABLE widgets (id INTEGER PRIMARY KEY); INSERT INTO widgets (id) VALUES (1);"

	start := make(chan struct{})
	errs := make([]error, instances)
	var wg sync.WaitGroup
	for i, db := range pools {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = applyMigration(context.Background(), db, version, statement)
		}()
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("instance %d: %v", i, err)
		}
	}
	if got := countRows(t, pools[0], "SELECT COUNT(*) FROM widgets"); got != 1 {
		t.Fatalf("widgets rows = %d, want 1 (migration must run exactly once)", got)
	}
}

func TestApplyMigrationRollsBackClaimOnFailure(t *testing.T) {
	db := openMigrationTestDB(t, filepath.Join(t.TempDir(), "starter-b.db"))
	const version = "0001_broken.sql"

	if err := applyMigration(context.Background(), db, version, "CREATE TABLE widgets (id INTEGER PRIMARY KEY); THIS IS NOT SQL;"); err == nil {
		t.Fatal("expected the broken migration to fail")
	}
	if got := countRows(t, db, "SELECT COUNT(*) FROM schema_migrations WHERE version = ?", version); got != 0 {
		t.Fatalf("recorded versions = %d, want 0 so the migration is retried", got)
	}
	if got := countRows(t, db, "SELECT COUNT(*) FROM sqlite_master WHERE name = 'widgets'"); got != 0 {
		t.Fatal("partial schema from the failed migration must be rolled back")
	}
}
