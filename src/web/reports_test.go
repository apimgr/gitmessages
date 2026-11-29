package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	ConfigurePersistentRateLimit(nil, []byte("0123456789abcdef0123456789abcdef"))
	os.Exit(m.Run())
}

func TestBrowserReportRoutesValidateMediaAndDiscardMalformedBodies(t *testing.T) {
	configureReportTestLimiter(t)
	tests := []struct {
		name        string
		contentType string
		body        string
		status      int
	}{
		{name: "csp", contentType: "application/csp-report", body: `{`, status: http.StatusNoContent},
		{name: "nel", contentType: "application/reports+json", body: `[]`, status: http.StatusNoContent},
		{name: "default", contentType: "application/json", body: `[]`, status: http.StatusUnsupportedMediaType},
		{name: "unknown", contentType: "application/reports+json", body: `[]`, status: http.StatusNotFound},
	}
	for index, test := range tests {
		request := httptest.NewRequest(http.MethodPost, APIBasePath()+"/server/reports/"+test.name, strings.NewReader(test.body))
		request.SetPathValue("name", test.name)
		request.Header.Set("Content-Type", test.contentType)
		request.RemoteAddr = "198.19.0." + string(rune('1'+index)) + ":1234"
		response := httptest.NewRecorder()
		reportAPI(response, request)
		if response.Code != test.status {
			t.Fatalf("%s report status=%d body=%q, want %d", test.name, response.Code, response.Body.String(), test.status)
		}
		if test.status == http.StatusNoContent && response.Body.Len() != 0 {
			t.Fatalf("%s report returned a response body: %q", test.name, response.Body.String())
		}
	}
}

func TestReportingHeadersAdvertiseModernAndLegacyEndpoints(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "https://example.test/server/about", nil)
	response := httptest.NewRecorder()
	setReportingHeaders(response, request)
	if !strings.Contains(response.Header().Get("Reporting-Endpoints"), `default="https://example.test/api/v1/server/reports/default"`) || !strings.Contains(response.Header().Get("Report-To"), `"group":"nel"`) {
		t.Fatalf("reporting headers were incomplete: Reporting-Endpoints=%q Report-To=%q", response.Header().Get("Reporting-Endpoints"), response.Header().Get("Report-To"))
	}
	if !strings.Contains(response.Header().Get("NEL"), `"failure_fraction":1`) {
		t.Fatalf("NEL header did not use the configured sample rate: %q", response.Header().Get("NEL"))
	}
}

func TestContentSecurityPolicyUsesBothReportingAPIMechanisms(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "https://example.test/server/about", nil)
	response := httptest.NewRecorder()
	secureHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(response, request)
	policy := response.Header().Get("Content-Security-Policy")
	if !strings.Contains(policy, "report-to default") || !strings.Contains(policy, "report-uri https://example.test/api/v1/server/reports/csp") {
		t.Fatalf("CSP reporting directives missing or incorrect: %q", policy)
	}
}

func TestCSPAuditDirectiveIsAllowlistedAndContainsNoURL(t *testing.T) {
	body := []byte(`{"csp-report":{"violated-directive":"script-src-elem https://tracker.example/path","blocked-uri":"https://tracker.example/path"}}`)
	if got := cspViolatedDirective("csp", body); got != "script-src-elem" {
		t.Fatalf("sanitized CSP directive = %q", got)
	}
	if got := cspViolatedDirective("csp", []byte(`{"csp-report":{"violated-directive":"https://tracker.example/path"}}`)); got != "" {
		t.Fatalf("URL-shaped CSP directive was retained: %q", got)
	}
}

func TestHealthReportsRateLimitCacheFallbackWithoutDegrading(t *testing.T) {
	previous := rateLimitFallbackActive.Load()
	rateLimitFallbackActive.Store(true)
	t.Cleanup(func() { rateLimitFallbackActive.Store(previous) })
	ConfigureRateLimitCache(failingSlidingCounter{})
	t.Cleanup(func() { ConfigureRateLimitCache(nil) })
	response, _ := buildHealthResponse()
	cacheFeature, ok := response.Features["cache"].(map[string]any)
	if !ok || cacheFeature["fallback"] != true || cacheFeature["status"] != "ok" || response.Checks["cache"] != "ok" {
		t.Fatalf("cache fallback health = %#v, overall status %q", response.Features["cache"], response.Status)
	}
}

func configureReportTestLimiter(t *testing.T) {
	t.Helper()
	rateLimitDatabaseMu.RLock()
	store := rateLimitDatabase
	secret := append([]byte(nil), rateLimitSecret...)
	rateLimitDatabaseMu.RUnlock()
	ConfigurePersistentRateLimit(nil, []byte("0123456789abcdef0123456789abcdef"))
	t.Cleanup(func() { ConfigurePersistentRateLimit(store, secret) })
}
