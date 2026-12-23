package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Pools separates SQLite write and read connections as specified in BLUEPRINT.md.
// Writer is strictly capped at 1 connection with BEGIN IMMEDIATE (_txlock=immediate),
// while Reader allows concurrent read queries and VACUUM INTO snapshots.
type Pools struct {
	Writer *sql.DB
	Reader *sql.DB
}

func (p *Pools) Close() error {
	var errW, errR error
	if p.Reader != nil {
		errR = p.Reader.Close()
	}
	if p.Writer != nil {
		errW = p.Writer.Close()
	}
	if errW != nil {
		return errW
	}
	return errR
}

func Open(dbPath string) (*Pools, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, fmt.Errorf("resolve db path: %w", err)
	}
	uriPath := filepath.ToSlash(absPath)

	writerDSN := fmt.Sprintf(
		"file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(FULL)&_txlock=immediate",
		uriPath,
	)
	readerDSN := fmt.Sprintf(
		"file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(FULL)",
		uriPath,
	)

	writerDB, err := sql.Open("sqlite", writerDSN)
	if err != nil {
		return nil, fmt.Errorf("open writer db: %w", err)
	}
	writerDB.SetMaxOpenConns(1)
	writerDB.SetMaxIdleConns(1)

	if err := writerDB.PingContext(context.Background()); err != nil {
		_ = writerDB.Close()
		return nil, fmt.Errorf("ping writer db: %w", err)
	}

	readerDB, err := sql.Open("sqlite", readerDSN)
	if err != nil {
		_ = writerDB.Close()
		return nil, fmt.Errorf("open reader db: %w", err)
	}
	readerDB.SetMaxOpenConns(4)
	readerDB.SetMaxIdleConns(4)

	if err := readerDB.PingContext(context.Background()); err != nil {
		_ = readerDB.Close()
		_ = writerDB.Close()
		return nil, fmt.Errorf("ping reader db: %w", err)
	}

	pools := &Pools{Writer: writerDB, Reader: readerDB}
	if err := migrate(context.Background(), pools.Writer); err != nil {
		_ = pools.Close()
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	return pools, nil
}

func migrate(ctx context.Context, writer *sql.DB) error {
	sqlBytes, err := migrationsFS.ReadFile("migrations/001_init.sql")
	if err != nil {
		return fmt.Errorf("read migration 001_init.sql: %w", err)
	}
	tx, err := writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, string(sqlBytes)); err != nil {
		return fmt.Errorf("exec migration 001_init.sql: %w", err)
	}
	return tx.Commit()
}
