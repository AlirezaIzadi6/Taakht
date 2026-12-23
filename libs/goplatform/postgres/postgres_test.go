package postgres_test

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/postgres"
)

func TestOpenPoolValidation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	if _, err := postgres.OpenPool(ctx, ""); err == nil {
		t.Fatal("expected error for empty databaseURL")
	}

	if _, err := postgres.OpenPool(ctx, "   "); err == nil {
		t.Fatal("expected error for whitespace databaseURL")
	}

	if _, err := postgres.OpenPool(ctx, "://not-a-valid-url"); err == nil {
		t.Fatal("expected error for invalid databaseURL")
	}
}

func TestMigrateValidation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	validFS := fstest.MapFS{
		"migrations/001_init.sql": &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n")},
	}
	emptyDirFS := fstest.MapFS{
		"other/readme.txt": &fstest.MapFile{Data: []byte("hi")},
	}

	t.Run("nil pool", func(t *testing.T) {
		t.Parallel()
		if err := postgres.Migrate(ctx, nil, validFS, "migrations"); err == nil {
			t.Fatal("expected error for nil pool")
		}
	})

	t.Run("nil fs", func(t *testing.T) {
		t.Parallel()
		if err := postgres.Migrate(ctx, &pgxpool.Pool{}, nil, "migrations"); err == nil {
			t.Fatal("expected error for nil migrationsFS")
		}
	})

	t.Run("missing migrations dir", func(t *testing.T) {
		t.Parallel()
		if err := postgres.Migrate(ctx, &pgxpool.Pool{}, validFS, "nonexistent"); err == nil {
			t.Fatal("expected error for nonexistent migrations dir")
		}
	})

	t.Run("empty migrations dir", func(t *testing.T) {
		t.Parallel()
		if err := postgres.Migrate(ctx, &pgxpool.Pool{}, emptyDirFS, "other"); err == nil {
			t.Fatal("expected error when migrations dir has no sql files")
		}
	})
}
