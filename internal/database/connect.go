package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"time"

	"github.com/mhpenta/starterB/internal/config"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
	_ "modernc.org/sqlite"
)

// GetConnection opens local SQLite or remote Turso. Local operations share one
// connection so competing writes queue in database/sql instead of failing with
// SQLITE_BUSY. A busy timeout also handles brief contention from other processes.
func GetConnection(dbCfg config.Database) (*sql.DB, error) {
	dsn := dbCfg.TursoConnectionString
	u, err := url.Parse(dsn)
	if err != nil {
		return nil, fmt.Errorf("parsing database URL: %w", err)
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
		return nil, fmt.Errorf("opening database: %w", err)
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

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}

	return db, nil
}
