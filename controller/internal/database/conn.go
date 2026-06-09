package database

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Connect opens a PostgreSQL connection pool, verifies connectivity, applies
// any pending migrations, and returns the pool wrapped in a *Queries.
func Connect(connStr string, migrationsDir string) (*Queries, error) {
	pool, err := sql.Open("pgx", connStr)
	if err != nil {
		return nil, fmt.Errorf("database.Connect: open: %w", err)
	}

	pool.SetMaxOpenConns(25)
	pool.SetMaxIdleConns(5)
	pool.SetConnMaxLifetime(5 * time.Minute)

	if err := pool.Ping(); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database.Connect: ping: %w", err)
	}

	// Run migrations before handing out the pool.
	if err := RunMigrations(pool, migrationsDir); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database.Connect: migrate: %w", err)
	}

	return New(pool), nil
}

// Close closes the underlying database connection pool. It is safe to call
// on a transaction-scoped Queries (no-op).
func (q *Queries) Close() error {
	if db, ok := q.db.(*sql.DB); ok {
		return db.Close()
	}
	return nil
}
