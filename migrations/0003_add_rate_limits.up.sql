CREATE TABLE rate_limits (
    key        TEXT PRIMARY KEY,
    count      INTEGER NOT NULL,
    window_end TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_rate_limits_window_end ON rate_limits (window_end);
