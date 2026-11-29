package web

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/apimgr/gitmessages/src/config"
	"github.com/apimgr/gitmessages/src/database"
)

const maxBrowserReportBytes = 1 << 20

func reportAPI(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	mediaType, _, mediaErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if name != "csp" && name != "nel" && name != "default" {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", tr(r, "errors.not_found"))
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", tr(r, "api.method_not_allowed"))
		return
	}
	if !reportMediaTypeAllowed(name, mediaType, mediaErr == nil) {
		writeError(w, r, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Unsupported report media type")
		return
	}
	limited, retry := browserReportRateLimited(r)
	if limited {
		w.Header().Set("Retry-After", database.RetryAfterSeconds(retry))
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBrowserReportBytes))
	if err == nil {
		if count, valid := browserReportCount(name, body); valid {
			directive := cspViolatedDirective(name, body)
			recordBrowserReportAudit(r, name, mediaType, count, directive)
			if name == "csp" {
				slog.Warn("security.csp_violation", "route", name, "media_type", mediaType, "report_count", count, "client_ip", requestClientIP(r), "violated_directive", directive)
			} else {
				slog.Info("security.browser_report", "route", name, "media_type", mediaType, "report_count", count, "client_ip", requestClientIP(r))
			}
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func cspViolatedDirective(name string, body []byte) string {
	if name != "csp" {
		return ""
	}
	var report map[string]map[string]json.RawMessage
	if json.Unmarshal(body, &report) != nil {
		return ""
	}
	var directive string
	if json.Unmarshal(report["csp-report"]["violated-directive"], &directive) != nil {
		return ""
	}
	directive = strings.ToLower(strings.TrimSpace(strings.SplitN(directive, " ", 2)[0]))
	allowed := map[string]struct{}{
		"base-uri": {}, "child-src": {}, "connect-src": {}, "default-src": {}, "font-src": {},
		"form-action": {}, "frame-ancestors": {}, "frame-src": {}, "img-src": {}, "manifest-src": {},
		"media-src": {}, "object-src": {}, "prefetch-src": {}, "script-src": {}, "script-src-attr": {},
		"script-src-elem": {}, "style-src": {}, "style-src-attr": {}, "style-src-elem": {}, "worker-src": {},
		"report-to": {}, "report-uri": {}, "upgrade-insecure-requests": {}, "block-all-mixed-content": {},
	}
	if _, ok := allowed[directive]; !ok {
		return ""
	}
	return directive
}

func recordBrowserReportAudit(r *http.Request, name, mediaType string, count int, directive string) {
	rateLimitDatabaseMu.RLock()
	store := rateLimitDatabase
	rateLimitDatabaseMu.RUnlock()
	if store == nil {
		return
	}
	action := "security.browser_report"
	if name == "csp" {
		action = "security.csp_violation"
	}
	details := fmt.Sprintf(`{"route":%q,"media_type":%q,"report_count":%d}`, name, mediaType, count)
	if directive != "" {
		details = fmt.Sprintf(`{"route":%q,"media_type":%q,"report_count":%d,"violated_directive":%q}`, name, mediaType, count, directive)
	}
	if err := store.Write(r.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(r.Context(), `INSERT INTO audit_log(level,category,action,actor_ip,target_type,target_id,details,success) VALUES('info','security',? ,?,'browser_report',?,?,1)`, action, requestClientIP(r), name, details)
		return err
	}); err != nil {
		slog.Warn("record browser report audit event", "error", err)
	}
}

func setReportingHeaders(w http.ResponseWriter, r *http.Request) {
	defaultURL := BuildURL(r, APIBasePath()+"/server/reports/default")
	nelURL := BuildURL(r, APIBasePath()+"/server/reports/nel")
	w.Header().Set("Reporting-Endpoints", `default="`+defaultURL+`", nel="`+nelURL+`"`)
	defaultGroup, _ := json.Marshal(map[string]any{"group": "default", "max_age": 10886400, "endpoints": []map[string]string{{"url": defaultURL}}})
	nelGroup, _ := json.Marshal(map[string]any{"group": "nel", "max_age": 10886400, "endpoints": []map[string]string{{"url": nelURL}}})
	w.Header().Set("Report-To", string(defaultGroup)+", "+string(nelGroup))
	settings := config.Get().Web.Headers.NEL
	if !settings.Enabled {
		return
	}
	maxAge := settings.MaxAgeSeconds
	if maxAge <= 0 {
		maxAge = 2592000
	}
	sampleRate := settings.SampleRate
	if sampleRate < 0 || sampleRate > 1 {
		sampleRate = 1
	}
	nel := map[string]any{"report_to": "nel", "max_age": maxAge, "failure_fraction": sampleRate}
	if settings.IncludeSubdomains {
		nel["include_subdomains"] = true
	}
	encoded, _ := json.Marshal(nel)
	w.Header().Set("NEL", string(encoded))
}

func reportMediaTypeAllowed(name, mediaType string, parsed bool) bool {
	if !parsed {
		return false
	}
	if name == "csp" {
		return mediaType == "application/csp-report"
	}
	return mediaType == "application/reports+json"
}

func browserReportCount(name string, body []byte) (int, bool) {
	if name == "csp" {
		var report map[string]json.RawMessage
		if json.Unmarshal(body, &report) != nil || len(report["csp-report"]) == 0 {
			return 0, false
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(report["csp-report"], &fields) != nil || len(fields) == 0 {
			return 0, false
		}
		return 1, true
	}
	var reports []map[string]json.RawMessage
	if json.Unmarshal(body, &reports) != nil || len(reports) == 0 {
		return 0, false
	}
	for _, report := range reports {
		if len(report) == 0 || len(report["type"]) == 0 {
			return 0, false
		}
	}
	return len(reports), true
}

func browserReportRateLimited(r *http.Request) (bool, time.Duration) {
	ip := requestClientIP(r)
	minuteKey, minuteKeyed := rateLimitCounterKey("ip:"+ip, "reports_minute")
	burstKey, burstKeyed := rateLimitCounterKey("ip:"+ip, "reports_burst")
	if !minuteKeyed || !burstKeyed {
		return true, time.Minute
	}
	settings := config.Get().Web.Reports
	minuteLimit := settings.RateLimitPerMinute
	if minuteLimit <= 0 {
		minuteLimit = 60
	}
	burstLimit := settings.RateLimitPerIPBurst
	if burstLimit <= 0 {
		burstLimit = 10
	}
	counter := configuredRateLimitCounter()
	minuteAllowed, minuteRetry, minuteErr := incrementRateLimit(r, counter, minuteKey, minuteLimit, time.Minute)
	burstAllowed, burstRetry, burstErr := incrementRateLimit(r, counter, burstKey, burstLimit, 10*time.Second)
	if minuteErr != nil || burstErr != nil {
		return true, time.Minute
	}
	if !minuteAllowed || !burstAllowed {
		if burstRetry > minuteRetry {
			minuteRetry = burstRetry
		}
		return true, minuteRetry
	}
	return false, 0
}

func isBrowserReportPath(path string) bool {
	return strings.HasPrefix(path, APIBasePath()+"/server/reports/")
}
