package postgres

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// OpenPool parses databaseURL, creates a pgxpool.Pool, and verifies connectivity with Ping.
func OpenPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, errors.New("postgres: databaseURL must not be empty")
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse config: %w", err)
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ping: %w", err)
	}

	return pool, nil
}

// Migrate applies embedded SQL migrations from dir inside migrationsFS using goose/v3
// without mutating any global goose state.
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrationsFS fs.FS, dir string) error {
	if pool == nil {
		return errors.New("postgres: pool must not be nil")
	}
	if migrationsFS == nil {
		return errors.New("postgres: migrationsFS must not be nil")
	}

	subFS := migrationsFS
	if dir != "" && dir != "." {
		var err error
		subFS, err = fs.Sub(migrationsFS, dir)
		if err != nil {
			return fmt.Errorf("postgres: sub fs %q: %w", dir, err)
		}
	}

	entries, err := fs.ReadDir(subFS, ".")
	if err != nil {
		return fmt.Errorf("postgres: read migrations dir %q: %w", dir, err)
	}

	hasSQL := false
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".sql" {
			hasSQL = true
			break
		}
	}
	if !hasSQL {
		return fmt.Errorf("postgres: no .sql migrations found in %q", dir)
	}

	db := stdlib.OpenDBFromPool(pool)
	defer func() {
		_ = db.Close()
	}()

	provider, err := goose.NewProvider(goose.DialectPostgres, db, subFS)
	if err != nil {
		return fmt.Errorf("postgres: create goose provider: %w", err)
	}

	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("postgres: apply migrations: %w", err)
	}

	return nil
}
