package database

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultMaxConns = 5

func Connect(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}

	config.MaxConns = defaultMaxConns
	if v := os.Getenv("DB_MAX_CONNS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			config.MaxConns = int32(n)
		}
	}

	if !strings.Contains(config.ConnConfig.Host, "pooler.supabase.com") {
		slog.Warn("DATABASE_URL does not look like a Supabase pooled connection; direct connections have a much lower connection limit and are not recommended for hosted deployments with multiple instances",
			"host", config.ConnConfig.Host, "port", config.ConnConfig.Port)
	}

	return pgxpool.NewWithConfig(ctx, config)
}
