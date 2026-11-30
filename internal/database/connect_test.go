package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openLocalTestDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestOpenKeepsCredentialsOutOfErrors(t *testing.T) {
	const token = "placeholder-private-token"
	for _, dsn := range []string{
		"libsql://db.example:invalid?authToken=" + token,
		"file://invalid-host/db?authToken=" + token,
	} {
		db, err := Open(t.Context(), dsn)
		if err == nil {
			_ = db.Close()
			t.Fatal("expected an invalid database URL to fail")
		}
		if strings.Contains(err.Error(), token) || !strings.Contains(err.Error(), "Database.TursoConnectionString") {
			t.Fatal("diagnostic must name the database setting and omit the token")
		}
	}
}

func TestLocalConnectionOptionsSurviveReplacement(t *testing.T) {
	for _, tc := range []struct {
		name, options string
		wantTimeout   int
	}{
		{"default", "", 5000},
		{"explicit timeout", "&_busy_timeout=75", 75},
		{"timeout alias", "&_timeout=80", 80},
		{"pragma override", "&_pragma=busy_timeout(90)", 90},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dsn := "file:" + filepath.Join(t.TempDir(), "options.db") + "?_pragma=foreign_keys(1)" + tc.options
			db := openLocalTestDB(t, dsn)
			for pass := 0; pass < 2; pass++ {
				var timeout, foreignKeys int
				if err := db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil {
					t.Fatal(err)
				}
				if err := db.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
					t.Fatal(err)
				}
				if timeout != tc.wantTimeout || foreignKeys != 1 {
					t.Fatalf("pass %d: timeout=%d, foreign_keys=%d", pass, timeout, foreignKeys)
				}
				if pass == 0 {
					conn, err := db.Conn(context.Background())
					if err != nil {
						t.Fatal(err)
					}
					// Discard the physical connection to exercise driver initialization again.
					err = conn.Raw(func(any) error { return driver.ErrBadConn })
					_ = conn.Close()
					if !errors.Is(err, driver.ErrBadConn) {
						t.Fatalf("discard connection: %v", err)
					}
				}
			}
		})
	}
}

func TestLocalCompetingWritesWaitForCommit(t *testing.T) {
	for _, separatePool := range []bool{false, true} {
		name := "same pool"
		if separatePool {
			name = "separate pools"
		}
		t.Run(name, func(t *testing.T) {
			dsn := "file:" + filepath.Join(t.TempDir(), "writes.db")
			db := openLocalTestDB(t, dsn)
			if _, err := db.Exec("CREATE TABLE items (id INTEGER PRIMARY KEY)"); err != nil {
				t.Fatal(err)
			}
			writer := db
			if separatePool {
				writer = openLocalTestDB(t, dsn)
			}
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := tx.Exec("INSERT INTO items VALUES (1)"); err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				_, err := writer.ExecContext(ctx, "INSERT INTO items VALUES (2)")
				done <- err
			}()
			select {
			case err := <-done:
				t.Fatalf("write finished while lock was held: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("competing write: %v", err)
				}
			case <-ctx.Done():
				t.Fatal("write did not resume after commit")
			}
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM items").Scan(&count); err != nil || count != 2 {
				t.Fatalf("row count=%d, error=%v", count, err)
			}
		})
	}
}

func TestLocalQueuedOperationHonorsCancellation(t *testing.T) {
	db := openLocalTestDB(t, "file:"+filepath.Join(t.TempDir(), "cancel.db"))
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := db.ExecContext(ctx, "SELECT 1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("queued operation error=%v, want deadline exceeded", err)
	}
}

func TestOpenHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	db, err := Open(ctx, "file:"+filepath.Join(t.TempDir(), "canceled.db"))
	if !errors.Is(err, context.Canceled) {
		if db != nil {
			_ = db.Close()
		}
		t.Fatalf("Open error = %v, want %v", err, context.Canceled)
	}
	if db != nil {
		_ = db.Close()
		t.Fatal("database handle must be nil after canceled open")
	}
}
