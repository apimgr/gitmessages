package web

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/apimgr/gitmessages/src/auth"
	"github.com/apimgr/gitmessages/src/common/i18n"
	"github.com/apimgr/gitmessages/src/config"
	"github.com/apimgr/gitmessages/src/contact"
	"github.com/apimgr/gitmessages/src/database"
)

const (
	ownerCookieName       = "gitmessages_owner_token_wtoavxex"
	legacyOwnerCookieName = "gitmessages_owner_token_7gT2qA"
	csrfCookieName        = "csrf_token"
	tokenFlashCookieName  = "gitmessages_token_view"
)

var (
	authStoreMu                           sync.RWMutex
	authStore                             *auth.Store
	tokenRateMu                           sync.Mutex
	tokenStrictCount, tokenFailureCount   = 10, 5
	tokenStrictWindow, tokenFailureWindow = 15 * time.Minute, 15 * time.Minute
)

type tokenFlash struct {
	card  string
	toast string
}

func tokenText(r *http.Request, key string) string {
	lang := "en"
	if r != nil {
		lang = r.Header.Get("X-GitMessages-Language")
	}
	return i18n.T(lang, "tokens."+key)
}

func tokenPageTitle(r *http.Request) string {
	lang := "en"
	if r != nil {
		lang = r.Header.Get("X-GitMessages-Language")
	}
	return i18n.T(lang, "preferences.tokens.title")
}

func tokenStatusText(r *http.Request, status string) string {
	switch strings.ToLower(status) {
	case "active":
		return tokenText(r, "active")
	case "expired":
		return tokenText(r, "expired")
	case "revoked":
		return tokenText(r, "revoked")
	default:
		return status
	}
}

// ConfigureAuth installs the shared token store used by token pages and MCP.
func ConfigureAuth(store *auth.Store) {
	if store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := store.EnsureOwnerCookieLegacyWindow(ctx)
		secret, secretErr := contact.InstallationSecret(ctx, store.Database())
		cancel()
		if err != nil {
			log.Printf("initialize owner cookie migration window: %v", err)
		}
		if secretErr != nil {
			log.Printf("initialize rate limit key: %v", secretErr)
			ConfigurePersistentRateLimit(store.Database(), nil)
		} else {
			ConfigurePersistentRateLimit(store.Database(), secret)
		}
	} else {
		rateLimitDatabaseMu.RLock()
		secret := append([]byte(nil), rateLimitSecret...)
		rateLimitDatabaseMu.RUnlock()
		ConfigurePersistentRateLimit(nil, secret)
	}
	authStoreMu.Lock()
	authStore = store
	authStoreMu.Unlock()
}

func ConfigureOwnerTokenMetrics(store *auth.Store) {
	metricsExporterMu.RLock()
	exporter := activeMetricsExporter
	metricsExporterMu.RUnlock()
	if exporter == nil || store == nil {
		return
	}
	exporter.SetOwnerTokenProvider(func() (int, int) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		rows, err := store.Database().Read().QueryContext(ctx, `SELECT kind, COUNT(*) FROM api_tokens WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?) GROUP BY kind`, time.Now().Unix())
		if err != nil {
			return 0, 0
		}
		defer func() { _ = rows.Close() }()
		var primary, linked int
		for rows.Next() {
			var kind string
			var count int
			if err := rows.Scan(&kind, &count); err != nil {
				return 0, 0
			}
			switch kind {
			case "primary":
				primary = count
			case "linked":
				linked = count
			}
		}
		if err := rows.Err(); err != nil {
			return 0, 0
		}
		return primary, linked
	})
}

func ConfigureAuthMetrics(store *auth.Store) {
	metricsExporterMu.RLock()
	exporter := activeMetricsExporter
	metricsExporterMu.RUnlock()
	if exporter == nil || store == nil {
		return
	}
	store.SetAuthObserver(exporter.RecordAuthMethod)
}

// ConfigureTokenRateLimits applies the server.rate_limit strict and auth_failures settings.
func ConfigureTokenRateLimits(strictCount int, strictWindow time.Duration, failureCount int, failureWindow time.Duration) {
	tokenRateMu.Lock()
	defer tokenRateMu.Unlock()
	if strictCount > 0 {
		tokenStrictCount = strictCount
	}
	if strictWindow > 0 {
		tokenStrictWindow = strictWindow
	}
	if failureCount > 0 {
		tokenFailureCount = failureCount
	}
	if failureWindow > 0 {
		tokenFailureWindow = failureWindow
	}
}

func currentAuthStore() *auth.Store {
	authStoreMu.RLock()
	defer authStoreMu.RUnlock()
	return authStore
}

func registerTokenRoutes(mux routeRegistrar) {
	mux.HandleFunc("/server/preferences/tokens", frontendPage(tokenPageOrAction, tokenAPI, "/server/preferences/tokens"))
	mux.HandleFunc("/server/preferences/token/create", tokenWebAction("create"))
	mux.HandleFunc("/server/preferences/token/restore", tokenWebAction("restore"))
	mux.HandleFunc("/server/preferences/token/forget", tokenWebAction("forget"))
	mux.HandleFunc("/server/preferences/token/reveal", tokenWebAction("primary-reveal"))
	mux.HandleFunc("/server/preferences/token/rotate", tokenWebAction("primary-rotate"))
	mux.HandleFunc("/server/preferences/token/revoke", tokenWebAction("primary-revoke"))
	mux.HandleFunc("/server/preferences/tokens/", tokenLinkedWebAction)
	mux.HandleFunc("/tokens.js", tokenCopyScript)
}

func tokenPageOrAction(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if !strictTokenAllowed(w, r) {
			return
		}
		if !validCSRF(r) {
			writeHTTPError(w, r, "CSRF token validation failed", http.StatusForbidden)
			return
		}
		store := currentAuthStore()
		identity, ok := ownerCookieIdentity(w, r, store)
		if !ok || identity.Kind != "primary" {
			writeHTTPError(w, r, "Primary token required", http.StatusForbidden)
			return
		}
		expires, err := parseFormTokenExpiry(r)
		if err != nil {
			writeHTTPError(w, r, err.Error(), http.StatusBadRequest)
			return
		}
		_, token, err := store.CreateLinkedWithScope(r.Context(), identity.OwnerID, r.FormValue("name"), r.FormValue("scope"), expires)
		if err != nil {
			writeHTTPError(w, r, "Unable to create linked token", http.StatusBadRequest)
			return
		}
		if !setTokenFlash(w, r, token.ID, "tokens.toast_created") {
			writeHTTPError(w, r, "Token view is unavailable", http.StatusServiceUnavailable)
			return
		}
		http.Redirect(w, r, "/server/preferences/tokens#primary", http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET, POST")
		writeHTTPError(w, r, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	store := currentAuthStore()
	if store == nil {
		writeHTTPError(w, r, "Token management is unavailable", http.StatusServiceUnavailable)
		return
	}
	identity, ok := ownerCookieIdentity(w, r, store)
	flash, foundFlash := takeTokenFlash(w, r)
	if foundFlash && ok {
		tokens, listErr := store.List(r.Context(), identity.OwnerID)
		if listErr != nil {
			writeHTTPError(w, r, "Unable to load tokens", http.StatusInternalServerError)
			return
		}
		var tokenID string
		if flash.card == "primary" {
			tokenID = primaryToken(tokens).ID
		} else {
			tokenID = flash.card
		}
		if tokenID != "" {
			if token, revealErr := store.Reveal(r.Context(), identity.OwnerID, tokenID); revealErr == nil {
				toast := strings.TrimPrefix(flash.toast, "tokens.")
				w.Header().Set("Cache-Control", "no-store")
				tokenResultPage(w, r, token.Value, toast)
				return
			}
		}
	}
	csrf := ensureCSRFCookie(w, r)
	var tokens []auth.Token
	if ok {
		var err error
		tokens, err = store.List(r.Context(), identity.OwnerID)
		if err != nil {
			writeHTTPError(w, r, "Unable to load tokens", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	var body strings.Builder
	if foundFlash && flash.toast != "" {
		body.WriteString(`<p role="status" class="alert alert-success toast toast-visible">` + html.EscapeString(tokenText(r, strings.TrimPrefix(flash.toast, "tokens."))) + `</p>`)
	}
	if !ok {
		body.WriteString(tokenSection("token-create", tokenText(r, "new"), `<form method="post" action="/server/preferences/token/create"><input type="hidden" name="csrf_token" value="`+html.EscapeString(csrf)+`"><button type="submit">`+html.EscapeString(tokenText(r, "create"))+`</button></form>`))
		body.WriteString(tokenSection("token-restore", tokenText(r, "existing"), `<form method="post" action="/server/preferences/token/restore"><input type="hidden" name="csrf_token" value="`+html.EscapeString(csrf)+`"><label>`+html.EscapeString(tokenText(r, "primary_label"))+`<input name="token" autocomplete="off" placeholder="`+html.EscapeString(tokenText(r, "paste_hint"))+`" required></label><button type="submit">`+html.EscapeString(tokenText(r, "restore"))+`</button></form>`))
		page(w, r, tokenPageTitle(r), templateHTML(body.String()))
		return
	}
	primary := primaryToken(tokens)
	primaryMasked, _ := store.MaskedValue(r.Context(), identity.OwnerID, primary.ID)
	body.WriteString(`<section class="section-card" id="primary" aria-labelledby="primary-title"><h2 id="primary-title">` + html.EscapeString(tokenText(r, "primary")) + `</h2><p><span class="badge status-active">` + html.EscapeString(tokenText(r, "active")) + `</span></p><p class="copy-value"><code>` + html.EscapeString(primaryMasked) + `</code></p><p>` + html.EscapeString(i18n.Format(r.Header.Get("X-GitMessages-Language"), "tokens.access", map[string]string{"resources": "items"})) + `</p><form method="post" action="/server/preferences/token/reveal"><input type="hidden" name="csrf_token" value="` + html.EscapeString(csrf) + `"><button type="submit">` + html.EscapeString(tokenText(r, "reveal")) + `</button></form><form method="post" action="/server/preferences/token/rotate"><input type="hidden" name="csrf_token" value="` + html.EscapeString(csrf) + `"><button type="button" popovertarget="rotate-primary">` + html.EscapeString(tokenText(r, "rotate")) + `</button><div id="rotate-primary" popover><p>` + html.EscapeString(tokenText(r, "ask_rotate")) + `</p><button type="submit" popovertarget="rotate-primary" popovertargetaction="hide">` + html.EscapeString(tokenText(r, "confirm_rotate")) + `</button></div></form></section>`)
	linkedCount := 0
	for _, token := range tokens {
		if token.Kind == "linked" {
			linkedCount++
		}
	}
	body.WriteString(`<section class="section-card" aria-labelledby="linked-tokens-title"><h2 id="linked-tokens-title">` + html.EscapeString(i18n.Format(r.Header.Get("X-GitMessages-Language"), "tokens.linked_count", map[string]string{"count": strconv.Itoa(linkedCount)})) + `</h2><ul>`)
	for _, token := range tokens {
		if token.Kind != "linked" {
			continue
		}
		masked, _ := store.MaskedValue(r.Context(), identity.OwnerID, token.ID)
		expiryDate := ""
		if token.ExpiresAt != nil {
			expiryDate = token.ExpiresAt.Format("2006-01-02")
		}
		body.WriteString(`<li id="token-` + html.EscapeString(token.ID) + `"><h3>` + html.EscapeString(token.Name) + `</h3><p><span class="status-badge">` + html.EscapeString(tokenStatusText(r, token.Status)) + `</span> · <code>` + html.EscapeString(masked) + `</code></p><dl><dt>` + html.EscapeString(tokenText(r, "created")) + `</dt><dd>` + token.CreatedAt.Format(time.RFC3339) + `</dd><dt>` + html.EscapeString(tokenText(r, "last_used")) + `</dt><dd>` + tokenDate(r, token.LastUsedAt) + `</dd><dt>` + html.EscapeString(tokenText(r, "expires")) + `</dt><dd>` + tokenDate(r, token.ExpiresAt) + `</dd></dl><form method="post" action="/server/preferences/tokens/` + html.EscapeString(token.ID) + `/reveal"><input type="hidden" name="csrf_token" value="` + html.EscapeString(csrf) + `"><button>` + html.EscapeString(tokenText(r, "reveal")) + `</button></form><form method="post" id="rotate-form-` + html.EscapeString(token.ID) + `" action="/server/preferences/tokens/` + html.EscapeString(token.ID) + `/rotate"><input type="hidden" name="csrf_token" value="` + html.EscapeString(csrf) + `"><button type="button" popovertarget="rotate-linked-` + html.EscapeString(token.ID) + `">` + html.EscapeString(tokenText(r, "rotate")) + `</button><div id="rotate-linked-` + html.EscapeString(token.ID) + `" popover><p>` + html.EscapeString(tokenText(r, "ask_rotate")) + `</p><button type="submit" form="rotate-form-` + html.EscapeString(token.ID) + `">` + html.EscapeString(tokenText(r, "confirm_rotate")) + `</button></div></form><details><summary>` + html.EscapeString(tokenText(r, "edit")) + `</summary><form method="post" action="/server/preferences/tokens/` + html.EscapeString(token.ID) + `/update"><input type="hidden" name="csrf_token" value="` + html.EscapeString(csrf) + `"><label>` + html.EscapeString(tokenText(r, "name")) + `<input name="name" maxlength="64" value="` + html.EscapeString(token.Name) + `" required></label><label>` + html.EscapeString(tokenText(r, "expires_on")) + `<input type="date" name="expiry" value="` + expiryDate + `"></label><button>` + html.EscapeString(tokenText(r, "save")) + `</button></form></details><form method="post" action="/server/preferences/tokens/` + html.EscapeString(token.ID) + `/revoke"><input type="hidden" name="csrf_token" value="` + html.EscapeString(csrf) + `"><button type="button" popovertarget="revoke-linked-` + html.EscapeString(token.ID) + `">` + html.EscapeString(tokenText(r, "revoke")) + `</button><div id="revoke-linked-` + html.EscapeString(token.ID) + `" popover><p>` + html.EscapeString(tokenText(r, "ask_revoke")) + `</p><button type="submit">` + html.EscapeString(tokenText(r, "confirm_revoke")) + `</button></div></form></li>`)
	}
	body.WriteString(`</ul>`)
	if linkedCount == 0 {
		body.WriteString(`<div class="empty-state"><p class="empty-state-message">` + html.EscapeString(tokenText(r, "empty")) + `</p><a href="#linked-token-create">` + html.EscapeString(tokenText(r, "create_linked")) + `</a></div>`)
	}
	body.WriteString(`</section>`)
	body.WriteString(tokenSection("linked-token-create", tokenText(r, "create_linked"), `<form method="post" action="/server/preferences/tokens"><input type="hidden" name="csrf_token" value="`+html.EscapeString(csrf)+`"><label>`+html.EscapeString(tokenText(r, "name"))+`<input name="name" maxlength="64" required><small>`+html.EscapeString(tokenText(r, "example"))+`</small></label><label>`+html.EscapeString(tokenText(r, "scope"))+`<select name="scope"><option value="read-write">read-write</option><option value="read">read</option></select></label><label>`+html.EscapeString(tokenText(r, "expiry"))+`<select name="expiry"><option value="never">`+html.EscapeString(tokenText(r, "never"))+`</option><option value="7d">`+html.EscapeString(tokenText(r, "7d"))+`</option><option value="30d">`+html.EscapeString(tokenText(r, "30d"))+`</option><option value="90d">`+html.EscapeString(tokenText(r, "90d"))+`</option><option value="1y">`+html.EscapeString(tokenText(r, "1y"))+`</option><option value="custom">`+html.EscapeString(tokenText(r, "custom"))+`</option></select></label><details><summary>`+html.EscapeString(tokenText(r, "custom_expiry"))+`</summary><label>`+html.EscapeString(tokenText(r, "expires_on"))+`<input type="date" name="expiry_date"></label></details><button type="submit">`+html.EscapeString(tokenText(r, "create"))+`</button></form>`))
	body.WriteString(tokenSection("saved-token-browser", tokenText(r, "browser"), `<form method="post" action="/server/preferences/token/forget"><input type="hidden" name="csrf_token" value="`+html.EscapeString(csrf)+`"><button type="button" popovertarget="forget-token">`+html.EscapeString(tokenText(r, "forget"))+`</button><div id="forget-token" popover><p>`+html.EscapeString(tokenText(r, "ask_forget"))+`</p><button type="submit">`+html.EscapeString(tokenText(r, "confirm_forget"))+`</button></div></form><p>`+html.EscapeString(i18n.Format(r.Header.Get("X-GitMessages-Language"), "tokens.preserved", map[string]string{"resources": "items"}))+`</p>`))
	body.WriteString(`<section class="section-card" aria-labelledby="revoke-primary-title"><h2 id="revoke-primary-title">` + html.EscapeString(tokenText(r, "revoke_primary")) + `</h2><p>` + html.EscapeString(i18n.Format(r.Header.Get("X-GitMessages-Language"), "tokens.primary_revoke_summary", map[string]string{"linked": strconv.Itoa(linkedCount), "resources": "0 items"})) + `</p><button class="btn-danger" type="button" popovertarget="revoke-primary">` + html.EscapeString(tokenText(r, "revoke_primary")) + `</button><div id="revoke-primary" popover><p>` + html.EscapeString(i18n.Format(r.Header.Get("X-GitMessages-Language"), "tokens.confirm_last4", map[string]string{"last4": primary.Last4})) + `</p><form method="post" action="/server/preferences/token/revoke"><input type="hidden" name="csrf_token" value="` + html.EscapeString(csrf) + `"><label>` + html.EscapeString(tokenText(r, "confirm_last4_label")) + `<input name="confirm" inputmode="text" autocomplete="off" minlength="4" maxlength="4" required></label><button class="btn-danger" type="submit">` + html.EscapeString(tokenText(r, "delete_everything")) + `</button></form></div></section>`)
	page(w, r, tokenPageTitle(r), templateHTML(body.String()))
}

func templateHTML(value string) template.HTML { return template.HTML(value) }

func tokenSection(id, title, content string) string {
	return `<section class="section-card" id="` + html.EscapeString(id) + `" aria-labelledby="` + html.EscapeString(id) + `-title"><h2 id="` + html.EscapeString(id) + `-title">` + html.EscapeString(title) + `</h2>` + content + `</section>`
}

func tokenWebAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeHTTPError(w, r, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if action == "create" || action == "restore" || action == "primary-reveal" || action == "primary-rotate" || action == "primary-revoke" {
			if !strictTokenAllowed(w, r) {
				return
			}
		}
		if !validCSRF(r) {
			writeHTTPError(w, r, "CSRF token validation failed", http.StatusForbidden)
			return
		}
		store := currentAuthStore()
		if store == nil {
			writeHTTPError(w, r, "Token management is unavailable", http.StatusServiceUnavailable)
			return
		}
		switch action {
		case "create":
			if hasValidPresentedToken(w, r, store) {
				writeHTTPError(w, r, "A valid token is already present", http.StatusConflict)
				return
			}
			raw, _, err := store.IssueOwner(r.Context())
			if err != nil {
				writeHTTPError(w, r, "Unable to create token", 500)
				return
			}
			setOwnerCookie(w, r, raw, store.CookieMaxAge())
			if !setTokenFlash(w, r, "primary", "tokens.toast_created") {
				writeHTTPError(w, r, "Token view is unavailable", http.StatusServiceUnavailable)
				return
			}
			http.Redirect(w, r, "/server/preferences/tokens#primary", http.StatusSeeOther)
		case "restore":
			if err := r.ParseForm(); err != nil {
				writeHTTPError(w, r, "Invalid form", 400)
				return
			}
			raw := strings.TrimSpace(r.FormValue("token"))
			_, err := store.Restore(r.Context(), raw)
			if err != nil {
				if !tokenAuthFailureAllowed(w, r) {
					return
				}
				writeHTTPError(w, r, "Invalid primary token", http.StatusUnauthorized)
				return
			}
			setOwnerCookie(w, r, raw, store.CookieMaxAge())
			http.Redirect(w, r, "/server/preferences/tokens", http.StatusSeeOther)
		case "forget":
			clearOwnerCookie(w, r)
			w.Header().Set("Clear-Site-Data", `"storage"`)
			http.Redirect(w, r, "/server/preferences/tokens", http.StatusSeeOther)
		case "primary-reveal", "primary-rotate":
			identity, ok := ownerCookieIdentity(w, r, store)
			if !ok || identity.Kind != "primary" {
				writeHTTPError(w, r, "Primary token required", http.StatusForbidden)
				return
			}
			if action == "primary-rotate" {
				tokens, listErr := store.List(r.Context(), identity.OwnerID)
				if listErr != nil {
					writeHTTPError(w, r, "Unable to load tokens", 500)
					return
				}
				primary := primaryToken(tokens)
				raw, _, err := store.Rotate(r.Context(), identity.OwnerID, primary.ID)
				if err != nil {
					writeHTTPError(w, r, "Unable to access token", http.StatusInternalServerError)
					return
				}
				setOwnerCookie(w, r, raw, store.CookieMaxAge())
				if rotateErr := store.Database().RotateAppSecret(r.Context(), "csrf_token_secret"); rotateErr != nil {
					writeHTTPError(w, r, "Unable to rotate CSRF secret", http.StatusInternalServerError)
					return
				}
				if !setTokenFlash(w, r, "primary", "tokens.toast_rotated") {
					writeHTTPError(w, r, "Token view is unavailable", http.StatusServiceUnavailable)
					return
				}
				http.Redirect(w, r, "/server/preferences/tokens#primary", http.StatusSeeOther)
				return
			}
			if !setTokenFlash(w, r, "primary", "") {
				writeHTTPError(w, r, "Token view is unavailable", http.StatusServiceUnavailable)
				return
			}
			http.Redirect(w, r, "/server/preferences/tokens#primary", http.StatusSeeOther)
		case "primary-revoke":
			identity, ok := ownerCookieIdentity(w, r, store)
			if !ok || identity.Kind != "primary" {
				writeHTTPError(w, r, "Primary token required", http.StatusForbidden)
				return
			}
			if err := r.ParseForm(); err != nil {
				writeHTTPError(w, r, "Invalid form", http.StatusBadRequest)
				return
			}
			tokens, err := store.List(r.Context(), identity.OwnerID)
			if err != nil {
				writeHTTPError(w, r, tokenText(r, "load_failed"), http.StatusInternalServerError)
				return
			}
			primary := primaryToken(tokens)
			confirmation := r.FormValue("confirm")
			if len(confirmation) != 4 || subtle.ConstantTimeCompare([]byte(primary.Last4), []byte(confirmation)) != 1 {
				writeHTTPError(w, r, tokenText(r, "confirm_invalid"), http.StatusBadRequest)
				return
			}
			if _, _, err := store.DeleteOwner(r.Context(), identity.OwnerID, "web"); err != nil {
				writeHTTPError(w, r, tokenText(r, "revoke_failed"), http.StatusInternalServerError)
				return
			}
			clearOwnerCookie(w, r)
			clearCSRFCookie(w, r)
			w.Header().Set("Clear-Site-Data", `"storage"`)
			http.Redirect(w, r, "/server/preferences/tokens", http.StatusSeeOther)
		}
	}
}

func tokenLinkedWebAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeHTTPError(w, r, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !strictTokenAllowed(w, r) {
		return
	}
	if !validCSRF(r) {
		writeHTTPError(w, r, "CSRF token validation failed", http.StatusForbidden)
		return
	}
	store := currentAuthStore()
	identity, ok := ownerCookieIdentity(w, r, store)
	if !ok || identity.Kind != "primary" {
		writeHTTPError(w, r, "Primary token required", http.StatusForbidden)
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/server/preferences/tokens/"), "/"), "/")
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	if !validTokenID(id) {
		http.NotFound(w, r)
		return
	}
	if !isLinkedToken(r.Context(), store, identity.OwnerID, id) {
		http.NotFound(w, r)
		return
	}
	switch parts[1] {
	case "reveal":
		if !setTokenFlash(w, r, id, "") {
			writeHTTPError(w, r, "Token view is unavailable", http.StatusServiceUnavailable)
			return
		}
		http.Redirect(w, r, "/server/preferences/tokens#token-"+id, http.StatusSeeOther)
	case "rotate":
		_, _, err := store.Rotate(r.Context(), identity.OwnerID, id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if err := store.Database().RotateAppSecret(r.Context(), "csrf_token_secret"); err != nil {
			writeHTTPError(w, r, "Unable to rotate CSRF secret", http.StatusInternalServerError)
			return
		}
		if !setTokenFlash(w, r, id, "tokens.toast_rotated") {
			writeHTTPError(w, r, "Token view is unavailable", http.StatusServiceUnavailable)
			return
		}
		http.Redirect(w, r, "/server/preferences/tokens#token-"+id, http.StatusSeeOther)
	case "revoke":
		if err := store.RevokeLinked(r.Context(), identity.OwnerID, id); err != nil {
			http.NotFound(w, r)
			return
		}
		setTokenFlash(w, r, id, "tokens.toast_revoked")
		clearCSRFCookie(w, r)
		http.Redirect(w, r, "/server/preferences/tokens#token-"+id, http.StatusSeeOther)
	case "update":
		if err := r.ParseForm(); err != nil {
			writeHTTPError(w, r, "Invalid form", 400)
			return
		}
		expires, err := parseFormTokenExpiry(r)
		if err != nil {
			writeHTTPError(w, r, err.Error(), 400)
			return
		}
		if err := store.UpdateLinked(r.Context(), identity.OwnerID, id, r.FormValue("name"), expires); err != nil {
			http.NotFound(w, r)
			return
		}
		setTokenFlash(w, r, id, "tokens.toast_renamed")
		http.Redirect(w, r, "/server/preferences/tokens#token-"+id, http.StatusSeeOther)
	default:
		http.NotFound(w, r)
	}
}

func tokenAPI(w http.ResponseWriter, r *http.Request) {
	store := currentAuthStore()
	if store == nil {
		tokenJSONError(w, r, 503, "UNAVAILABLE", "Token management is unavailable")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, APIBasePath()+"/server/preferences/tokens")
	if (r.Method == http.MethodPost || r.Method == http.MethodPatch || r.Method == http.MethodDelete) && !strictTokenAllowed(w, r) {
		return
	}
	if path == "" || path == "/" {
		if r.Method == http.MethodGet {
			identity, err := bearerIdentity(r.Context(), r, store, true)
			if err != nil {
				tokenAuthError(w, r, err)
				return
			}
			tokens, err := store.List(r.Context(), identity.OwnerID)
			if err != nil {
				tokenJSONError(w, r, 500, "INTERNAL_ERROR", "Unable to load tokens")
				return
			}
			primary := primaryToken(tokens)
			linked := make([]map[string]any, 0, len(tokens)-1)
			for _, token := range tokens {
				if token.Kind == "linked" {
					linked = append(linked, publicTokenData(token))
				}
			}
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "data": map[string]any{"primary": publicTokenData(primary), "linked": linked, "max_linked": config.Get().Server.Tokens.MaxLinked}})
			return
		}
		if r.Method == http.MethodPost {
			identity, err := bearerIdentity(r.Context(), r, store, true)
			if err != nil {
				tokenAuthError(w, r, err)
				return
			}
			var input struct {
				Name      string `json:"name"`
				Scope     string `json:"scope"`
				Expires   string `json:"expires"`
				ExpiresOn string `json:"expires_on"`
			}
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&input) != nil {
				tokenJSONError(w, r, 400, "VALIDATION_FAILED", "Invalid request body")
				return
			}
			expires, err := parseAPITokenExpiry(input.Expires, input.ExpiresOn)
			if err != nil {
				tokenJSONError(w, r, 400, "VALIDATION_FAILED", err.Error())
				return
			}
			raw, token, err := store.CreateLinkedWithScope(r.Context(), identity.OwnerID, input.Name, input.Scope, expires)
			if err != nil {
				if errors.Is(err, auth.ErrTokenLimit) || strings.Contains(strings.ToLower(err.Error()), "unique") {
					tokenJSONError(w, r, http.StatusConflict, "CONFLICT", err.Error())
					return
				}
				tokenJSONError(w, r, 400, "VALIDATION_FAILED", err.Error())
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, r, http.StatusCreated, map[string]any{"ok": true, "data": map[string]any{"token": publicTokenData(token), "linked_token": raw}})
			return
		}
		w.Header().Set("Allow", "GET, POST")
		tokenJSONError(w, r, 405, "METHOD_NOT_ALLOWED", "Method not allowed")
		return
	}
	if path == "/primary" && r.Method == http.MethodPost {
		if hasValidBearer(r.Context(), r, store) {
			tokenJSONError(w, r, 409, "CONFLICT", "A valid token is already present")
			return
		}
		raw, _, err := store.IssueOwner(r.Context())
		if err != nil {
			tokenJSONError(w, r, 500, "INTERNAL_ERROR", "Unable to create token")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, r, http.StatusCreated, map[string]any{"ok": true, "data": map[string]string{"owner_token": raw}})
		return
	}
	if path == "/primary" && r.Method == http.MethodDelete {
		identity, err := bearerIdentity(r.Context(), r, store, true)
		if err != nil {
			tokenAuthError(w, r, err)
			return
		}
		var input struct {
			Confirm string `json:"confirm"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&input) != nil {
			tokenJSONError(w, r, http.StatusBadRequest, "VALIDATION_FAILED", "Invalid request body")
			return
		}
		tokens, err := store.List(r.Context(), identity.OwnerID)
		if err != nil {
			tokenJSONError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load tokens")
			return
		}
		primary := primaryToken(tokens)
		if len(input.Confirm) != 4 || subtle.ConstantTimeCompare([]byte(primary.Last4), []byte(input.Confirm)) != 1 {
			tokenJSONError(w, r, http.StatusBadRequest, "VALIDATION_FAILED", tokenText(r, "confirm_invalid"))
			return
		}
		deletedTokens, deletedResources, err := store.DeleteOwner(r.Context(), identity.OwnerID, "api")
		if err != nil {
			tokenJSONError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", tokenText(r, "revoke_failed"))
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "data": map[string]int64{"tokens": deletedTokens, "resources": deletedResources}})
		return
	}
	if path == "/primary/reveal" || path == "/primary/rotate" {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			tokenJSONError(w, r, 405, "METHOD_NOT_ALLOWED", "Method not allowed")
			return
		}
		identity, err := bearerIdentity(r.Context(), r, store, true)
		if err != nil {
			tokenAuthError(w, r, err)
			return
		}
		tokens, err := store.List(r.Context(), identity.OwnerID)
		if err != nil {
			tokenJSONError(w, r, 500, "INTERNAL_ERROR", "Unable to load token")
			return
		}
		primary := primaryToken(tokens)
		var raw string
		if path == "/primary/reveal" {
			token, revealErr := store.Reveal(r.Context(), identity.OwnerID, primary.ID)
			raw, err = token.Value, revealErr
		} else {
			raw, _, err = store.Rotate(r.Context(), identity.OwnerID, primary.ID)
			if err == nil {
				if rotateErr := store.Database().RotateAppSecret(r.Context(), "csrf_token_secret"); rotateErr != nil {
					tokenJSONError(w, r, 500, "INTERNAL_ERROR", "Unable to rotate CSRF secret")
					return
				}
			}
		}
		if err != nil {
			tokenJSONError(w, r, 500, "INTERNAL_ERROR", "Unable to access token")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "data": map[string]string{"owner_token": raw}})
		return
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	identity, err := bearerIdentity(r.Context(), r, store, true)
	if err != nil {
		tokenAuthError(w, r, err)
		return
	}
	id := parts[0]
	if !validTokenID(id) {
		http.NotFound(w, r)
		return
	}
	if !isLinkedToken(r.Context(), store, identity.OwnerID, id) {
		http.NotFound(w, r)
		return
	}
	if len(parts) == 1 && r.Method == http.MethodDelete {
		if err := store.RevokeLinked(r.Context(), identity.OwnerID, id); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "data": map[string]string{"id": id, "status": "revoked"}})
		return
	}
	if len(parts) == 1 && r.Method == http.MethodPatch {
		var input struct {
			Name      *string `json:"name"`
			Expires   *string `json:"expires"`
			ExpiresOn *string `json:"expires_on"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil {
			tokenJSONError(w, r, http.StatusBadRequest, "VALIDATION_FAILED", "Invalid request body")
			return
		}
		if input.Name == nil && input.Expires == nil && input.ExpiresOn == nil {
			tokenJSONError(w, r, http.StatusBadRequest, "VALIDATION_FAILED", "At least one token field is required")
			return
		}
		if input.Expires != nil && *input.Expires == "" || input.ExpiresOn != nil && *input.ExpiresOn == "" {
			tokenJSONError(w, r, http.StatusBadRequest, "VALIDATION_FAILED", "Expiry must not be empty")
			return
		}
		if input.Expires != nil && input.ExpiresOn != nil {
			tokenJSONError(w, r, http.StatusBadRequest, "VALIDATION_FAILED", "expires and expires_on cannot both be set")
			return
		}
		tokens, err := store.List(r.Context(), identity.OwnerID)
		if err != nil {
			tokenJSONError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load token")
			return
		}
		var current auth.Token
		for _, token := range tokens {
			if token.ID == id {
				current = token
				break
			}
		}
		name := current.Name
		if input.Name != nil {
			name = *input.Name
		}
		expires := current.ExpiresAt
		if input.Expires != nil || input.ExpiresOn != nil {
			expiresValue, expiresOnValue := "", ""
			if input.Expires != nil {
				expiresValue = *input.Expires
			}
			if input.ExpiresOn != nil {
				expiresOnValue = *input.ExpiresOn
			}
			expires, err = parseAPITokenExpiry(expiresValue, expiresOnValue)
			if err != nil {
				tokenJSONError(w, r, http.StatusBadRequest, "VALIDATION_FAILED", err.Error())
				return
			}
		}
		if err := store.UpdateLinked(r.Context(), identity.OwnerID, id, name, expires); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				tokenJSONError(w, r, http.StatusConflict, "CONFLICT", err.Error())
				return
			}
			tokenJSONError(w, r, http.StatusBadRequest, "VALIDATION_FAILED", err.Error())
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		updated := current
		updated.Name, updated.ExpiresAt = name, expires
		writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "data": publicTokenData(updated)})
		return
	}
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	switch parts[1] {
	case "reveal":
		if r.Method != http.MethodPost {
			break
		}
		token, err := store.Reveal(r.Context(), identity.OwnerID, id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "data": map[string]any{"token": publicTokenData(token), "linked_token": token.Value}})
	case "rotate":
		if r.Method != http.MethodPost {
			break
		}
		raw, token, err := store.Rotate(r.Context(), identity.OwnerID, id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if err := store.Database().RotateAppSecret(r.Context(), "csrf_token_secret"); err != nil {
			tokenJSONError(w, r, 500, "INTERNAL_ERROR", "Unable to rotate CSRF secret")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "data": map[string]any{"token": publicTokenData(token), "linked_token": raw}})
	case "revoke":
		if r.Method != http.MethodDelete {
			break
		}
		if err := store.RevokeLinked(r.Context(), identity.OwnerID, id); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "data": map[string]bool{"revoked": true}})
	default:
		http.NotFound(w, r)
	}
}

func bearerIdentity(ctx context.Context, r *http.Request, store *auth.Store, primary bool) (auth.Identity, error) {
	value := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(value) < 7 || !strings.EqualFold(value[:7], "Bearer ") {
		return auth.Identity{}, auth.ErrInvalidToken
	}
	identity, err := store.AuthenticateBearer(ctx, strings.TrimSpace(value[7:]))
	if err != nil {
		return identity, err
	}
	if identity.Admin || (primary && identity.Kind != "primary") {
		return auth.Identity{}, auth.ErrPrimaryOnly
	}
	return identity, nil
}

func ownerCookieIdentity(w http.ResponseWriter, r *http.Request, store *auth.Store) (auth.Identity, bool) {
	if r == nil || store == nil || hasAuthorizationHeader(r) {
		return auth.Identity{}, false
	}
	cookie := ownerCookieFromRequest(r, store)
	if cookie == nil {
		if _, err := r.Cookie(legacyOwnerCookieName); err == nil {
			clearLegacyOwnerCookie(w, r)
		}
		return auth.Identity{}, false
	}
	return authenticateOwnerCookie(w, r, store, cookie)
}

func authenticateOwnerCookie(w http.ResponseWriter, r *http.Request, store *auth.Store, cookie *http.Cookie) (auth.Identity, bool) {
	identity, err := store.Authenticate(r.Context(), cookie.Value)
	if err != nil || identity.Kind != "primary" {
		clearOwnerCookie(w, r)
		return auth.Identity{}, false
	}
	setOwnerCookie(w, r, cookie.Value, store.CookieMaxAge())
	return identity, true
}

// TokenCookieMiddleware refreshes a valid owner cookie on frontend requests and
// clears invalid cookies. API and MCP requests intentionally ignore cookies.
func TokenCookieMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cookieAuthAllowedRoute(r) && !hasAuthorizationHeader(r) {
			if cookie := ownerCookieFromRequest(r, currentAuthStore()); cookie != nil {
				store := currentAuthStore()
				identity, authErr := auth.Identity{}, errors.New("unavailable")
				if store != nil {
					identity, authErr = store.Authenticate(r.Context(), cookie.Value)
				}
				if authErr != nil || identity.Kind != "primary" {
					clearOwnerCookie(w, r)
				} else {
					setOwnerCookie(w, r, cookie.Value, store.CookieMaxAge())
				}
			} else if _, err := r.Cookie(legacyOwnerCookieName); err == nil {
				clearLegacyOwnerCookie(w, r)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func setTokenFlash(w http.ResponseWriter, r *http.Request, card, toast string) bool {
	keys, err := loadSigningKeys(r.Context(), "cookie_signing_key")
	if err != nil || len(keys) == 0 || !validTokenViewCard(card) || !validTokenToast(toast) {
		return false
	}
	expires := time.Now().Add(time.Minute).Unix()
	payload := card + "|" + strconv.FormatInt(expires, 10) + "|" + toast
	encoded := base64.RawURLEncoding.EncodeToString([]byte(payload))
	value := encoded + "." + signValue(keys[0], "token-view|"+encoded)
	http.SetCookie(w, &http.Cookie{Name: tokenFlashCookieName, Value: value, Path: "/server/preferences/tokens", HttpOnly: true, Secure: secureOwnerCookie(r), SameSite: http.SameSiteStrictMode, MaxAge: 60})
	return true
}

func takeTokenFlash(w http.ResponseWriter, r *http.Request) (tokenFlash, bool) {
	cookie, err := r.Cookie(tokenFlashCookieName)
	if err != nil {
		return tokenFlash{}, false
	}
	http.SetCookie(w, &http.Cookie{Name: tokenFlashCookieName, Value: "", Path: "/server/preferences/tokens", HttpOnly: true, Secure: secureOwnerCookie(r), SameSite: http.SameSiteStrictMode, MaxAge: -1})
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 2 {
		return tokenFlash{}, false
	}
	keys, err := loadSigningKeys(r.Context(), "cookie_signing_key")
	if err != nil {
		return tokenFlash{}, false
	}
	supplied, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(supplied) != sha256.Size {
		return tokenFlash{}, false
	}
	valid := 0
	for _, key := range keys {
		mac := hmac.New(sha256.New, key)
		_, _ = mac.Write([]byte("token-view|" + parts[0]))
		valid |= subtle.ConstantTimeCompare(supplied, mac.Sum(nil))
	}
	if valid == 0 {
		return tokenFlash{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return tokenFlash{}, false
	}
	fields := strings.Split(string(payload), "|")
	if len(fields) != 3 || !validTokenViewCard(fields[0]) || !validTokenToast(fields[2]) {
		return tokenFlash{}, false
	}
	expires, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || expires <= time.Now().Unix() || expires > time.Now().Add(2*time.Minute).Unix() {
		return tokenFlash{}, false
	}
	return tokenFlash{card: fields[0], toast: fields[2]}, true
}

func validTokenViewCard(card string) bool {
	if card == "primary" {
		return true
	}
	return validTokenID(card)
}

func validTokenID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' || value[14] != '7' {
		return false
	}
	for index, character := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			continue
		}
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
			return false
		}
		if index == 19 && character != '8' && character != '9' && character != 'a' && character != 'b' {
			return false
		}
	}
	return true
}

func validTokenToast(toast string) bool {
	switch toast {
	case "", "tokens.toast_created", "tokens.toast_rotated", "tokens.toast_renamed", "tokens.toast_revoked":
		return true
	default:
		return false
	}
}

func hasValidPresentedToken(w http.ResponseWriter, r *http.Request, store *auth.Store) bool {
	if r == nil || store == nil {
		return false
	}
	if hasAuthorizationHeader(r) {
		value := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(value) < 7 || !strings.EqualFold(value[:7], "Bearer ") {
			return false
		}
		_, err := store.AuthenticateBearer(r.Context(), strings.TrimSpace(value[7:]))
		return err == nil
	}
	identity, ok := ownerCookieIdentity(w, r, store)
	return ok && identity.Kind == "primary"
}

func ownerCookieFromRequest(r *http.Request, store *auth.Store) *http.Cookie {
	if r == nil {
		return nil
	}
	if cookie, err := r.Cookie(ownerCookieName); err == nil {
		return cookie
	}
	if cookie, err := r.Cookie(legacyOwnerCookieName); err == nil {
		if store == nil {
			return nil
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		active, stateErr := store.OwnerCookieLegacyActive(ctx)
		cancel()
		if stateErr == nil && active {
			return cookie
		}
	}
	return nil
}

func hasAuthorizationHeader(r *http.Request) bool {
	return r != nil && len(r.Header.Values("Authorization")) > 0
}

func cookieAuthAllowedRoute(r *http.Request) bool {
	if r == nil || r.URL == nil {
		return false
	}
	path := r.URL.Path
	for _, apiBase := range []string{strings.TrimRight(APIBasePath(), "/"), "/api"} {
		if path == apiBase || strings.HasPrefix(path, apiBase+"/") {
			return false
		}
	}
	if path == "/server/metrics" || strings.HasPrefix(path, "/server/metrics/") {
		return false
	}
	return path != "/mcp" && path != "/api/mcp"
}

func hasValidBearer(ctx context.Context, r *http.Request, store *auth.Store) bool {
	if store == nil || r == nil {
		return false
	}
	value := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(value) < 7 || !strings.EqualFold(value[:7], "Bearer ") {
		return false
	}
	_, err := store.AuthenticateBearer(ctx, strings.TrimSpace(value[7:]))
	return err == nil
}

func ensureCSRFCookie(w http.ResponseWriter, r *http.Request) string {
	cookieName := configuredCSRFCookieName()
	if cookie, err := r.Cookie(cookieName); err == nil && validSignedCSRF(r.Context(), cookie.Value) {
		return cookie.Value
	}
	keys, err := loadSigningKeys(r.Context(), "csrf_token_secret")
	if err != nil || len(keys) == 0 {
		return ""
	}
	length := config.Get().Server.CSRF.TokenLength
	if length < 16 || length > 128 {
		length = 32
	}
	raw := make([]byte, length)
	if _, err := rand.Read(raw); err != nil {
		return ""
	}
	nonce := base64.RawURLEncoding.EncodeToString(raw)
	value := nonce + "." + signValue(keys[0], "csrf|"+nonce)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", SameSite: http.SameSiteStrictMode, Secure: csrfCookieSecure(r), HttpOnly: false, MaxAge: 86400})
	return value
}

func csrfTokenForPage(w http.ResponseWriter, r *http.Request) string {
	value := ensureCSRFCookie(w, r)
	cookieName := configuredCSRFCookieName()
	if _, err := r.Cookie(cookieName); err != nil && value != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: value})
	}
	return value
}

func requestUsesHTTPS(r *http.Request) bool {
	return requestIsSecure(r)
}

func clearCSRFCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: configuredCSRFCookieName(), Value: "", Path: "/", SameSite: http.SameSiteStrictMode, Secure: csrfCookieSecure(r), HttpOnly: false, MaxAge: -1})
}

func validCSRF(r *http.Request) bool {
	csrf := config.Get().Server.CSRF
	if !csrf.Enabled || csrfPathExempt(r.URL.Path, csrf.ExemptPaths) {
		return true
	}
	if value := strings.TrimSpace(r.Header.Get("Authorization")); len(value) > 7 && strings.EqualFold(value[:7], "Bearer ") {
		if store := currentAuthStore(); store != nil {
			if identity, err := store.AuthenticateBearer(r.Context(), strings.TrimSpace(value[7:])); err == nil && identity.Kind == "primary" {
				return true
			}
		}
	}
	if err := r.ParseForm(); err != nil {
		return false
	}
	cookie, err := r.Cookie(configuredCSRFCookieName())
	if err != nil {
		return false
	}
	got := r.FormValue("csrf_token")
	if got == "" {
		got = r.Header.Get(configuredCSRFHeaderName())
	}
	return got != "" && len(got) == len(cookie.Value) && subtle.ConstantTimeCompare([]byte(got), []byte(cookie.Value)) == 1 && validSignedCSRF(r.Context(), cookie.Value)
}

func configuredCSRFCookieName() string {
	if value := strings.TrimSpace(config.Get().Server.CSRF.CookieName); value != "" {
		return value
	}
	return csrfCookieName
}

func configuredCSRFHeaderName() string {
	if value := strings.TrimSpace(config.Get().Server.CSRF.HeaderName); value != "" {
		return value
	}
	return "X-CSRF-Token"
}

func csrfCookieSecure(r *http.Request) bool {
	if !secureOwnerCookie(r) {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(r.Host)), ".")
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if strings.HasSuffix(host, ".onion") {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(config.Get().Server.CSRF.Secure)) {
	case "true":
		return true
	case "false":
		return false
	default:
		return requestUsesHTTPS(r)
	}
}

func csrfPathExempt(requestPath string, patterns []string) bool {
	for _, pattern := range patterns {
		if matched, err := path.Match(pattern, requestPath); err == nil && matched {
			return true
		}
	}
	return false
}

func validSignedCSRF(ctx context.Context, value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	nonce, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || len(nonce) != config.Get().Server.CSRF.TokenLength {
		return false
	}
	supplied, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(supplied) != sha256.Size {
		return false
	}
	keys, err := loadSigningKeys(ctx, "csrf_token_secret")
	if err != nil {
		return false
	}
	valid := 0
	for _, key := range keys {
		mac := hmac.New(sha256.New, key)
		_, _ = mac.Write([]byte("csrf|" + parts[0]))
		valid |= subtle.ConstantTimeCompare(supplied, mac.Sum(nil))
	}
	return valid != 0
}

func loadSigningKeys(ctx context.Context, name string) ([][]byte, error) {
	db := signingDatabase()
	if db == nil {
		return nil, errors.New("application secret database is unavailable")
	}
	var encoded string
	if err := db.Read().QueryRowContext(ctx, `SELECT value FROM app_secrets WHERE name = ?`, name).Scan(&encoded); err != nil {
		return nil, fmt.Errorf("load %s: %w", name, err)
	}
	current, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(current) != 32 {
		return nil, fmt.Errorf("stored %s is invalid", name)
	}
	keys := [][]byte{current}
	var previous string
	var until string
	if err := db.Read().QueryRowContext(ctx, `SELECT value FROM app_secrets WHERE name = ?`, name+"_previous").Scan(&previous); err == nil {
		if err := db.Read().QueryRowContext(ctx, `SELECT value FROM app_secrets WHERE name = ?`, name+"_previous_until").Scan(&until); err == nil {
			expires, parseErr := time.Parse(time.RFC3339Nano, until)
			old, decodeErr := base64.StdEncoding.DecodeString(previous)
			if parseErr == nil && time.Now().Before(expires) && decodeErr == nil && len(old) == 32 {
				keys = append(keys, old)
			}
		}
	}
	return keys, nil
}

func signingDatabase() *database.Store {
	if store := currentAuthStore(); store != nil {
		return store.Database()
	}
	contactStoreMu.RLock()
	defer contactStoreMu.RUnlock()
	return contactStore
}

func signValue(key []byte, value string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func setOwnerCookie(w http.ResponseWriter, r *http.Request, raw string, age time.Duration) {
	if age <= 0 {
		age = 365 * 24 * time.Hour
	}
	http.SetCookie(w, &http.Cookie{Name: ownerCookieName, Value: raw, Path: "/", HttpOnly: true, Secure: secureOwnerCookie(r), SameSite: http.SameSiteStrictMode, MaxAge: int(age.Seconds())})
	clearLegacyOwnerCookie(w, r)
}

func clearOwnerCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: ownerCookieName, Value: "", Path: "/", HttpOnly: true, Secure: secureOwnerCookie(r), SameSite: http.SameSiteStrictMode, MaxAge: -1})
	clearLegacyOwnerCookie(w, r)
}

func clearLegacyOwnerCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: legacyOwnerCookieName, Value: "", Path: "/", HttpOnly: true, Secure: secureOwnerCookie(r), SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

func primaryToken(tokens []auth.Token) auth.Token {
	for _, token := range tokens {
		if token.Kind == "primary" {
			return token
		}
	}
	return auth.Token{}
}

func isLinkedToken(ctx context.Context, store *auth.Store, ownerID, id string) bool {
	tokens, err := store.List(ctx, ownerID)
	if err != nil {
		return false
	}
	for _, token := range tokens {
		if token.ID == id {
			return token.Kind == "linked"
		}
	}
	return false
}

func requireWriteScope(w http.ResponseWriter, r *http.Request, route Route) bool {
	if route.Method == http.MethodGet || route.Method == http.MethodHead || route.Method == http.MethodOptions || strings.HasSuffix(route.Path, "/graphql") {
		return true
	}
	if r == nil || !hasAuthorizationHeader(r) {
		return true
	}
	store := currentAuthStore()
	if store == nil {
		return true
	}
	value := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(value) < 7 || !strings.EqualFold(value[:7], "Bearer ") {
		return true
	}
	identity, err := store.AuthenticateBearer(r.Context(), strings.TrimSpace(value[7:]))
	if err != nil || identity.Admin || identity.Scope != "read" {
		return true
	}
	w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope"`)
	tokenJSONError(w, r, http.StatusForbidden, "FORBIDDEN", "Token scope does not permit this operation")
	return false
}

func parseFormTokenExpiry(r *http.Request) (*time.Time, error) {
	value := r.FormValue("expiry")
	if value == "custom" {
		value = r.FormValue("expiry_date")
	}
	return parseTokenExpiry(value)
}

func tokenDate(r *http.Request, value *time.Time) string {
	if value == nil {
		return tokenText(r, "never")
	}
	return value.Format(time.RFC3339)
}

func tokenResultPage(w http.ResponseWriter, r *http.Request, value string, toast ...string) {
	message := ""
	if len(toast) > 0 && toast[0] != "" {
		message = `<p role="status" class="toast toast-visible">` + html.EscapeString(tokenText(r, toast[0])) + `</p>`
	}
	copyLabel := html.EscapeString(tokenText(r, "copy"))
	copiedLabel := html.EscapeString(i18n.T(r.Header.Get("X-GitMessages-Language"), "copied"))
	page(w, r, tokenPageTitle(r), templateHTML(message+`<p>`+html.EscapeString(tokenText(r, "your_token"))+`</p><p class="copy-value"><code id="revealed-token">`+html.EscapeString(value)+`</code></p><button class="copy-btn" type="button" data-copy-target="revealed-token" data-copy-label="`+copyLabel+`" data-copy-icon="📋" data-copied-label="`+copiedLabel+`" aria-label="`+copyLabel+`"><span class="copy-icon" aria-hidden="true">📋</span><span class="copy-text" aria-live="polite">`+copyLabel+`</span></button><p>`+html.EscapeString(tokenText(r, "shown_once"))+`</p><p><a href="/server/preferences/tokens">`+html.EscapeString(tokenText(r, "return"))+`</a></p>`))
}

func tokenCopyScript(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = io.WriteString(w, `document.addEventListener("click",async(e)=>{const b=e.target.closest("[data-copy-token]");if(!b)return;const n=document.getElementById(b.dataset.copyToken);if(n)await navigator.clipboard.writeText(n.textContent.trim())});`)
}

func parseAPITokenExpiry(expires, expiresOn string) (*time.Time, error) {
	if expires != "" && expiresOn != "" {
		return nil, errors.New("expires and expires_on cannot both be set")
	}
	if expiresOn != "" {
		if _, err := time.Parse("2006-01-02", expiresOn); err != nil {
			return nil, errors.New("expires_on must be an ISO date")
		}
		return parseTokenExpiry(expiresOn)
	}
	switch expires {
	case "", "never", "7d", "30d", "90d", "1y":
		return parseTokenExpiry(expires)
	default:
		return nil, errors.New("expires must be never, 7d, 30d, 90d, or 1y")
	}
}

func parseTokenExpiry(value string) (*time.Time, error) {
	switch value {
	case "", "never":
		return nil, nil
	case "7d":
		v := time.Now().UTC().Add(7 * 24 * time.Hour)
		return &v, nil
	case "30d":
		v := time.Now().UTC().Add(30 * 24 * time.Hour)
		return &v, nil
	case "90d":
		v := time.Now().UTC().Add(90 * 24 * time.Hour)
		return &v, nil
	case "1y":
		v := time.Now().UTC().AddDate(1, 0, 0)
		return &v, nil
	default:
		v, err := time.Parse("2006-01-02", value)
		if err != nil {
			return nil, errors.New("expiry must be never, 7d, 30d, 90d, 1y, or an ISO date")
		}
		v = v.UTC().AddDate(0, 0, 1)
		if !v.After(time.Now()) {
			return nil, errors.New("expiry must be in the future")
		}
		return &v, nil
	}
}

func publicTokenData(token auth.Token) map[string]any {
	var lastUsed, expires any
	if token.LastUsedAt != nil {
		lastUsed = token.LastUsedAt.UTC().Format(time.RFC3339)
	}
	if token.ExpiresAt != nil {
		expires = token.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return map[string]any{
		"id": token.ID, "name": token.Name, "kind": token.Kind,
		"token_masked": "own_••••" + token.Last4,
		"created_at":   token.CreatedAt.UTC().Format(time.RFC3339),
		"last_used_at": lastUsed, "expires_at": expires, "status": token.Status,
	}
}

func tokenJSONError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	if wantsText(r) {
		writeText(w, status, "ERROR: "+code+": "+message)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": code, "message": message, "details": map[string]any{}, "request_id": w.Header().Get("X-Request-ID")})
}

func strictTokenAllowed(w http.ResponseWriter, r *http.Request) bool {
	ip := requestClientIP(r)
	key, keyed := rateLimitCounterKey(strictRateIdentity(r, ip), "strict")
	if !keyed {
		w.Header().Set("Retry-After", "1")
		tokenJSONError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Token action rate limit is unavailable")
		return false
	}
	allowed, retry, err := incrementRateLimit(r, configuredRateLimitCounter(), key, tokenStrictCount, tokenStrictWindow)
	if err != nil || !allowed {
		w.Header().Set("Retry-After", database.RetryAfterSeconds(retry))
		tokenJSONError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Token action rate limit exceeded")
		return false
	}
	return true
}

func strictRateIdentity(r *http.Request, ip string) string {
	if r == nil {
		return "ip:" + ip
	}
	if store := currentAuthStore(); store != nil {
		if value := strings.TrimSpace(r.Header.Get("Authorization")); len(value) > 7 && strings.EqualFold(value[:7], "Bearer ") {
			if identity, err := store.AuthenticateBearer(r.Context(), strings.TrimSpace(value[7:])); err == nil {
				if identity.Admin {
					return "operator"
				}
				return "owner:" + identity.OwnerID
			}
		}
		if cookieAuthAllowedRoute(r) && !hasAuthorizationHeader(r) {
			if cookie := ownerCookieFromRequest(r, store); cookie != nil {
				if identity, err := store.Authenticate(r.Context(), cookie.Value); err == nil && identity.Kind == "primary" {
					return "owner:" + identity.OwnerID
				}
			}
		}
	}
	return "ip:" + ip
}

func tokenAuthError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, auth.ErrPrimaryOnly) {
		w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope"`)
		tokenJSONError(w, r, http.StatusForbidden, "FORBIDDEN", "A primary token is required")
		return
	}
	if !tokenAuthFailureAllowed(w, r) {
		return
	}
	recordRejectedCLIToken(r)
	w.Header().Set("WWW-Authenticate", `Bearer realm="gitmessages", error="invalid_token"`)
	tokenJSONError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "A valid primary token is required")
}

// TokenAuthFailure records invalid or expired bearer credentials for the shared auth-failure limit.
func TokenAuthFailure(w http.ResponseWriter, r *http.Request) bool {
	return tokenAuthFailureAllowed(w, r)
}

func tokenAuthFailureAllowed(w http.ResponseWriter, r *http.Request) bool {
	ip := "unknown"
	if r != nil {
		ip = requestClientIP(r)
	}
	key, keyed := rateLimitCounterKey("ip:"+ip, "auth_failures")
	if !keyed {
		w.Header().Set("Retry-After", "1")
		tokenJSONError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Authentication failure limit is unavailable")
		return false
	}
	allowed, retry, err := incrementRateLimit(r, configuredRateLimitCounter(), key, tokenFailureCount, tokenFailureWindow)
	if err != nil || !allowed {
		w.Header().Set("Retry-After", database.RetryAfterSeconds(retry))
		tokenJSONError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Authentication failure limit exceeded")
		return false
	}
	return true
}

func rateIdentity(r *http.Request, ip string) string {
	if r == nil {
		return "ip:" + ip
	}
	if store := currentAuthStore(); store != nil {
		if value := strings.TrimSpace(r.Header.Get("Authorization")); len(value) > 7 && strings.EqualFold(value[:7], "Bearer ") {
			token := strings.TrimSpace(value[7:])
			if _, err := store.AuthenticateBearer(r.Context(), token); err == nil {
				return "token:" + token
			}
		}
		if cookieAuthAllowedRoute(r) && !hasAuthorizationHeader(r) {
			cookie := ownerCookieFromRequest(r, store)
			if cookie != nil {
				if identity, authErr := store.Authenticate(r.Context(), cookie.Value); authErr == nil {
					if identity.Kind == "primary" {
						return "token:" + cookie.Value
					}
				}
			}
		}
	}
	return "ip:" + ip
}
