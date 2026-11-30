package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"time"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
	_ "modernc.org/sqlite"
)

// Open connects to local SQLite or remote Turso. Local operations share one
// connection so competing writes queue in database/sql instead of failing with
// SQLITE_BUSY. A busy timeout also handles brief contention from other processes.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		// url.Parse errors include the input, which can contain a Turso token.
		return nil, errors.New("Database.TursoConnectionString is not a valid database URL")
	}
	local := u.Scheme == "file"
	if local {
		query := u.Query()
		// Driver options apply to every new connection, including replacements.
		// Explicit timeout options (and later _pragma settings) take precedence.
		if !query.Has("_busy_timeout") && !query.Has("_timeout") {
			query.Set("_busy_timeout", "5000")
		}
		u.RawQuery = query.Encode()
		dsn = u.String()
	}

	db, err := sql.Open("libsql", dsn)
	if err != nil {
		return nil, errors.New("could not open database using Database.TursoConnectionString")
	}

	if local {
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		// Keep the connection for the pool's lifetime, including in-memory DBs.
	} else {
		db.SetMaxOpenConns(25)
		db.SetMaxIdleConns(25)
		db.SetConnMaxLifetime(5 * time.Minute)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		if cause := pingCtx.Err(); cause != nil {
			return nil, fmt.Errorf("pinging database: %w", cause)
		}
		// The driver can also echo a rejected connection string when it first connects.
		return nil, errors.New("pinging database failed (check Database.TursoConnectionString and database availability)")
	}

	return db, nil
}
