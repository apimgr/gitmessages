package database

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestIncrementRateLimitUsesWeightedPreviousWindow(t *testing.T) {
	store, err := OpenSQLite(filepath.Join(projectTestDir(t), "rate-window.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	window := time.Minute
	firstWindow := time.Unix(1000, 0).UTC()
	for range 10 {
		if allowed, _, err := store.IncrementRateLimit(ctx, "hashed-identity", window, 10, firstWindow); err != nil || !allowed {
			t.Fatalf("first-window request allowed=%t, err=%v; want allowed", allowed, err)
		}
	}
	secondWindow := time.Unix(1050, 0).UTC()
	if allowed, _, err := store.IncrementRateLimit(ctx, "hashed-identity", window, 6, secondWindow); err != nil || !allowed {
		t.Fatalf("weighted request allowed=%t, err=%v; want allowed at limit", allowed, err)
	}
	if allowed, _, err := store.IncrementRateLimit(ctx, "hashed-identity", window, 6, secondWindow); err != nil || allowed {
		t.Fatalf("request beyond weighted limit allowed=%t, err=%v; want rejected", allowed, err)
	}
	snapshots, err := store.RateLimitSnapshots(ctx, secondWindow, 10)
	if err != nil || len(snapshots) != 1 {
		t.Fatalf("rate-limit snapshots=%#v, err=%v; want one persisted counter", snapshots, err)
	}
	if snapshot := snapshots[0]; snapshot.Count != 2 || snapshot.PreviousCount != 10 || snapshot.WindowSeconds != 60 {
		t.Fatalf("persisted sliding-window snapshot=%#v", snapshot)
	}
}

func TestIncrementRateLimitReturnsResetDelay(t *testing.T) {
	store, err := OpenSQLite(filepath.Join(projectTestDir(t), "rate-retry.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	allowed, retry, err := store.IncrementRateLimit(context.Background(), "hashed-identity", time.Minute, 1, time.Unix(1001, 0).UTC())
	if err != nil || !allowed || retry != 19*time.Second {
		t.Fatalf("first request allowed=%t retry=%s err=%v; want allowed with 19s", allowed, retry, err)
	}
}
