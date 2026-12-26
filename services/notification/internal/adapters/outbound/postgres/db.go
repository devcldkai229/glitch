package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB wraps a shared pgx pool and a GORM handle over that pool.
type DB struct {
	Pool *pgxpool.Pool
	Gorm *gorm.DB
}

// OpenConfig configures pool open.
type OpenConfig struct {
	DatabaseURL string
	MaxConns    int32
	// API adds a server-side statement timeout (request-serving processes).
	API bool
}

// Open creates a pgx pool and GORM DB sharing the same connections.
// AutoMigrate is never called — goose owns schema.
func Open(ctx context.Context, cfg OpenConfig) (*DB, error) {
	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("postgres: DATABASE_URL is required")
	}
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse config: %w", err)
	}
	if cfg.MaxConns > 0 {
		poolCfg.MaxConns = cfg.MaxConns
	}
	poolCfg.MaxConnLifetime = 30 * time.Minute

	open := pgwatch.Open
	if cfg.API {
		open = pgwatch.OpenAPI
	}
	pool, err := open(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ping: %w", err)
	}

	sqlDB := stdlib.OpenDBFromPool(pool)
	gdb, err := gorm.Open(postgres.New(postgres.Config{
		Conn: sqlDB,
	}), &gorm.Config{
		SkipDefaultTransaction: true,
		PrepareStmt:            true,
		Logger:                 logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: gorm open: %w", err)
	}

	return &DB{Pool: pool, Gorm: gdb}, nil
}

// Close releases the pool.
func (d *DB) Close() {
	if d != nil && d.Pool != nil {
		d.Pool.Close()
	}
}
