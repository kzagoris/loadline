// Package db opens the Postgres connection pool and runs migrations.
//
// If DATABASE_URL is set it is used as is. Otherwise the package uses an
// embedded Postgres that stores its data under api/.data. When another
// process (the API server or the seed command) already runs the embedded
// server, Open connects to it instead of starting a second one.
package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	EmbeddedPort = 5488
	embeddedDB   = "loadline"
)

// EmbeddedURL is the connection string of the local embedded server.
var EmbeddedURL = fmt.Sprintf("postgres://postgres:postgres@localhost:%d/%s?sslmode=disable", EmbeddedPort, embeddedDB)

// Open returns a migrated pool and a function that closes it (and stops
// the embedded server if this call started it).
func Open(ctx context.Context, dataRoot string) (*pgxpool.Pool, func(), error) {
	url := os.Getenv("DATABASE_URL")
	var stopEmbedded func()

	if url == "" {
		url = EmbeddedURL
		if !reachable(ctx, url) {
			stop, err := StartEmbedded(dataRoot, filepath.Join(dataRoot, "cache"), EmbeddedPort, embeddedDB)
			if err != nil {
				return nil, nil, err
			}
			stopEmbedded = stop
		}
	}

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		if stopEmbedded != nil {
			stopEmbedded()
		}
		return nil, nil, err
	}
	if err := Migrate(ctx, pool); err != nil {
		pool.Close()
		if stopEmbedded != nil {
			stopEmbedded()
		}
		return nil, nil, err
	}
	closer := func() {
		pool.Close()
		if stopEmbedded != nil {
			stopEmbedded()
		}
	}
	return pool, closer, nil
}

// StartEmbedded starts an embedded Postgres 17 with its data in
// dataRoot/pg. The first run downloads the binaries into cacheDir.
func StartEmbedded(dataRoot, cacheDir string, port uint32, database string) (func(), error) {
	abs, err := filepath.Abs(dataRoot)
	if err != nil {
		return nil, err
	}
	cacheAbs, err := filepath.Abs(cacheDir)
	if err != nil {
		return nil, err
	}
	cfg := embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V17).
		Port(port).
		Database(database).
		DataPath(filepath.Join(abs, "pg")).
		RuntimePath(filepath.Join(abs, "runtime")).
		CachePath(cacheAbs).
		StartTimeout(60 * time.Second).
		StartParameters(map[string]string{
			"shared_buffers": "256MB",
			"work_mem":       "32MB",
			"max_wal_size":   "2GB",
			"jit":            "off",
		})
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	logFile, err := os.OpenFile(filepath.Join(abs, "postgres.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	cfg = cfg.Logger(logFile)
	pg := embeddedpostgres.NewDatabase(cfg)
	if err := pg.Start(); err != nil {
		return nil, fmt.Errorf("start embedded postgres: %w", err)
	}
	return func() { _ = pg.Stop(); logFile.Close() }, nil
}

func reachable(ctx context.Context, url string) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return false
	}
	defer pool.Close()
	return pool.Ping(ctx) == nil
}
