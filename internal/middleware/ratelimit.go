package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

var cleanupOnce sync.Once

func startRateLimitCleanup(pool *pgxpool.Pool) {
	cleanupOnce.Do(func() {
		go func() {
			for range time.Tick(time.Hour) {
				if _, err := pool.Exec(context.Background(), `DELETE FROM rate_limits WHERE window_end < now() - interval '1 hour'`); err != nil {
					slog.Warn("rate limit cleanup failed", "error", err)
				}
			}
		}()
	})
}

func RateLimit(pool *pgxpool.Pool, key string, limit int, window time.Duration) gin.HandlerFunc {
	startRateLimitCleanup(pool)
	seconds := window.Seconds()

	return func(c *gin.Context) {
		rateKey := key + ":" + c.ClientIP()

		var count int
		err := pool.QueryRow(c.Request.Context(),
			`INSERT INTO rate_limits (key, count, window_end)
			 VALUES ($1, 1, now() + make_interval(secs => $2))
			 ON CONFLICT (key) DO UPDATE SET
			   count = CASE WHEN rate_limits.window_end < now() THEN 1 ELSE rate_limits.count + 1 END,
			   window_end = CASE WHEN rate_limits.window_end < now() THEN now() + make_interval(secs => $2) ELSE rate_limits.window_end END
			 RETURNING count`,
			rateKey, seconds,
		).Scan(&count)
		if err != nil {
			slog.Warn("rate limit check failed, allowing request", "error", err)
			c.Next()
			return
		}

		if count > limit {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests, try again later"})
			return
		}

		c.Next()
	}
}
