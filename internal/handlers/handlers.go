package handlers

import "github.com/jackc/pgx/v5/pgxpool"

type Handlers struct {
	Pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Handlers {
	return &Handlers{Pool: pool}
}
