package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"strings"
)

//go:embed schema
var migrations embed.FS

// ApplyMigrations applies each embedded schema file once, in filename order.
// Keeping the migrations in the binary makes both local and deployed startup
// use the same schema path.
func ApplyMigrations(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`); err != nil {
		return fmt.Errorf("create schema migrations table: %w", err)
	}

	entries, err := migrations.ReadDir("schema")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}

		applied, err := migrationApplied(ctx, db, entry.Name())
		if err != nil {
			return err
		}
		if applied {
			continue
		}

		contents, err := migrations.ReadFile("schema/" + entry.Name())
		if err != nil {
			return fmt.Errorf("read migration %q: %w", entry.Name(), err)
		}

		if err := applyMigration(ctx, db, entry.Name(), string(contents)); err != nil {
			return err
		}
	}

	return nil
}

func migrationApplied(ctx context.Context, db *sql.DB, version string) (bool, error) {
	var count int
	if err := db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM schema_migrations WHERE version = ?",
		version,
	).Scan(&count); err != nil {
		return false, fmt.Errorf("check migration %q: %w", version, err)
	}
	return count > 0, nil
}

// applyMigration claims the version and runs its statements in one
// transaction. Instances that start together can all pass the unlocked
// migrationApplied check, so the claim is what decides who applies: its insert
// takes the database write lock, later instances wait on it, and once the
// winner commits they find the version recorded and skip the statements. A
// failed migration rolls its claim back with it.
func applyMigration(ctx context.Context, db *sql.DB, version, statement string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %q: %w", version, err)
	}
	defer func() { _ = tx.Rollback() }()

	claim, err := tx.ExecContext(
		ctx,
		"INSERT INTO schema_migrations (version) VALUES (?) ON CONFLICT (version) DO NOTHING",
		version,
	)
	if err != nil {
		return fmt.Errorf("record migration %q: %w", version, err)
	}
	claimed, err := claim.RowsAffected()
	if err != nil {
		return fmt.Errorf("record migration %q: %w", version, err)
	}
	if claimed == 0 {
		// Another instance applied it between the check and the claim.
		return nil
	}

	if _, err := tx.ExecContext(ctx, statement); err != nil {
		return fmt.Errorf("apply migration %q: %w", version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %q: %w", version, err)
	}

	return nil
}
