package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/apimgr/gitmessages/src/cache"
)

func TestRequestRateLimitBucketUsesMethodAndHealthRoute(t *testing.T) {
	tests := []struct {
		method string
		path   string
		class  string
	}{
		{method: http.MethodGet, path: "/api/v1/types", class: "read"},
		{method: http.MethodPost, path: "/api/v1/builder", class: "write"},
		{method: http.MethodGet, path: "/server/healthz", class: "health"},
	}
	for _, test := range tests {
		t.Run(test.class, func(t *testing.T) {
			r := httptest.NewRequest(test.method, test.path, nil)
			class, bucket := requestRateLimitBucket(r)
			if class != test.class || bucket.Requests <= 0 || bucket.Window <= 0 {
				t.Fatalf("bucket = %q %#v; want configured %q bucket", class, bucket, test.class)
			}
		})
	}
}

type failingSlidingCounter struct{}

func (failingSlidingCounter) Increment(context.Context, string, time.Duration) (int64, error) {
	return 0, errors.New("cache unavailable")
}

func (failingSlidingCounter) IncrementSliding(context.Context, string, time.Duration, int, time.Time) (bool, time.Duration, error) {
	return false, 0, errors.New("cache unavailable")
}

func (failingSlidingCounter) Stats() cache.Stats { return cache.Stats{} }

func (failingSlidingCounter) Close() error { return nil }

func TestRateLimitFallsBackToMemoryWhenCacheUnavailable(t *testing.T) {
	configureReportTestLimiter(t)
	ConfigureRateLimitCache(failingSlidingCounter{})
	t.Cleanup(func() { ConfigureRateLimitCache(nil) })
	rateLimitFallbackActive.Store(false)
	key := "cache-fallback-rate-limit-test"
	request := httptest.NewRequest(http.MethodGet, "/api/v1/types", nil)
	first, _, err := incrementRateLimit(request, failingSlidingCounter{}, key, 1, time.Minute)
	if err != nil || !first || !rateLimitFallbackActive.Load() {
		t.Fatalf("first fallback request allowed=%t err=%v fallback=%t", first, err, rateLimitFallbackActive.Load())
	}
	second, _, err := incrementRateLimit(request, failingSlidingCounter{}, key, 1, time.Minute)
	if err != nil || second {
		t.Fatalf("request beyond fallback limit allowed=%t err=%v; want rejected", second, err)
	}
}

func TestMemoryRateLimitUsesWeightedPreviousWindow(t *testing.T) {
	key := "memory-rate-window-test"
	limits.Lock()
	delete(limits.clients, key)
	limits.Unlock()
	t.Cleanup(func() {
		limits.Lock()
		delete(limits.clients, key)
		limits.Unlock()
	})
	window := time.Minute
	firstWindow := time.Unix(1000, 0).UTC()
	for range 10 {
		if allowed, _, err := incrementMemoryRateLimit(key, 10, window, firstWindow); err != nil || !allowed {
			t.Fatalf("first-window request allowed=%t err=%v", allowed, err)
		}
	}
	secondWindow := time.Unix(1050, 0).UTC()
	if allowed, _, err := incrementMemoryRateLimit(key, 6, window, secondWindow); err != nil || !allowed {
		t.Fatalf("weighted-window request allowed=%t err=%v; want allowed", allowed, err)
	}
	if allowed, _, err := incrementMemoryRateLimit(key, 6, window, secondWindow); err != nil || allowed {
		t.Fatalf("request beyond weighted limit allowed=%t err=%v; want rejected", allowed, err)
	}
}

func TestRateLimitCounterKeyUsesInstallationSecret(t *testing.T) {
	t.Cleanup(func() { ConfigurePersistentRateLimit(nil, []byte("0123456789abcdef0123456789abcdef")) })
	ConfigurePersistentRateLimit(nil, []byte("0123456789abcdef0123456789abcdef"))
	key, ok := rateLimitCounterKey("ip:192.0.2.1", "read")
	if !ok || strings.Contains(key, "192.0.2.1") {
		t.Fatalf("rate-limit key %q, keyed=%t; want keyed digest without the source identity", key, ok)
	}
	other, _ := rateLimitCounterKey("ip:192.0.2.1", "write")
	if other == key {
		t.Fatal("endpoint classes shared a rate-limit key")
	}
}

func TestRateLimitFailsClosedWithoutHMACKey(t *testing.T) {
	t.Cleanup(func() { ConfigurePersistentRateLimit(nil, []byte("0123456789abcdef0123456789abcdef")) })
	ConfigureRateLimitCache(nil)
	ConfigurePersistentRateLimit(nil, nil)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/types", nil)
	request.RemoteAddr = "192.0.2.9:1234"
	response := httptest.NewRecorder()
	called := false
	rateLimit(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(response, request)
	if called || response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "" {
		t.Fatalf("request passed without a keyed limiter: called=%t status=%d retry=%q", called, response.Code, response.Header().Get("Retry-After"))
	}
}
