package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"
)

// RateLimitSnapshot is the persisted sliding-window state used to seed process fallback counters.
type RateLimitSnapshot struct {
	Key           string
	Count         int
	PreviousCount int
	WindowStart   int64
	WindowSeconds int
	UpdatedAt     int64
}

// RateLimitSnapshots returns the newest active counters for fallback seeding.
func (s *Store) RateLimitSnapshots(ctx context.Context, now time.Time, maxEntries int) (snapshots []RateLimitSnapshot, returnErr error) {
	if s == nil {
		return nil, errors.New("database store is required")
	}
	if maxEntries < 1 {
		maxEntries = 4096
	}
	cutoff := now.UTC().Unix() - 48*60*60
	rows, err := s.read.QueryContext(ctx, `SELECT key,count,prev_count,window_start,window_seconds,updated_at FROM rate_limits WHERE updated_at >= ? ORDER BY updated_at DESC LIMIT ?`, cutoff, maxEntries)
	if err != nil {
		return nil, fmt.Errorf("read rate limit snapshots: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil && returnErr == nil {
			returnErr = fmt.Errorf("close rate limit snapshots: %w", err)
		}
	}()
	for rows.Next() {
		var snapshot RateLimitSnapshot
		if err := rows.Scan(&snapshot.Key, &snapshot.Count, &snapshot.PreviousCount, &snapshot.WindowStart, &snapshot.WindowSeconds, &snapshot.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan rate limit snapshot: %w", err)
		}
		snapshots = append(snapshots, snapshot)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rate limit snapshots: %w", err)
	}
	return snapshots, nil
}

// IncrementRateLimit records one request and evaluates the weighted two-window limit.
func (s *Store) IncrementRateLimit(ctx context.Context, key string, window time.Duration, limit int, now time.Time) (bool, time.Duration, error) {
	if s == nil || key == "" || window < time.Second || limit <= 0 {
		return false, 0, errors.New("database, hashed key, positive limit, and window are required")
	}
	windowSeconds := int64(window / time.Second)
	if windowSeconds <= 0 {
		return false, 0, errors.New("rate limit window must be at least one second")
	}
	now = now.UTC()
	nowSeconds := now.Unix()
	windowStart := nowSeconds - nowSeconds%windowSeconds
	var allowed bool
	var retryAfter time.Duration
	err := s.Write(ctx, func(tx *sql.Tx) error {
		var count, previous, storedStart, storedWindow int64
		err := tx.QueryRowContext(ctx, `SELECT count,prev_count,window_start,window_seconds FROM rate_limits WHERE key=?`, key).Scan(&count, &previous, &storedStart, &storedWindow)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if errors.Is(err, sql.ErrNoRows) {
			count, previous, storedStart = 0, 0, windowStart
		} else if storedWindow != windowSeconds {
			count, previous, storedStart = 0, 0, windowStart
		} else if storedStart < windowStart {
			if storedStart+windowSeconds == windowStart {
				previous = count
			} else {
				previous = 0
			}
			count = 0
			storedStart = windowStart
		}
		count++
		elapsed := nowSeconds - storedStart
		if elapsed < 0 {
			elapsed = 0
		}
		if elapsed > windowSeconds {
			elapsed = windowSeconds
		}
		estimated := float64(previous)*(1-float64(elapsed)/float64(windowSeconds)) + float64(count)
		allowed = estimated <= float64(limit)
		remaining := windowSeconds - elapsed
		if remaining < 1 {
			remaining = 1
		}
		retryAfter = time.Duration(remaining) * time.Second
		if _, err := tx.ExecContext(ctx, `INSERT INTO rate_limits(key,count,prev_count,window_start,window_seconds,updated_at) VALUES(?,?,?,?,?,?) ON CONFLICT(key) DO UPDATE SET count=excluded.count,prev_count=excluded.prev_count,window_start=excluded.window_start,window_seconds=excluded.window_seconds,updated_at=excluded.updated_at`, key, count, previous, storedStart, windowSeconds, nowSeconds); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return false, 0, fmt.Errorf("increment rate limit counter: %w", err)
	}
	return allowed, retryAfter, nil
}

// RetryAfterSeconds rounds a positive delay up to the next whole second.
func RetryAfterSeconds(delay time.Duration) string {
	seconds := int64(math.Ceil(delay.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	return fmt.Sprintf("%d", seconds)
}

// CleanupRateLimits removes counters older than the maximum supported window history.
func (s *Store) CleanupRateLimits(ctx context.Context, now time.Time) error {
	if s == nil {
		return errors.New("database store is required")
	}
	cutoff := now.UTC().Unix() - 48*60*60
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM rate_limits WHERE window_start < ?`, cutoff)
		return err
	}); err != nil {
		return fmt.Errorf("cleanup old rate limit counters: %w", err)
	}
	return nil
}
