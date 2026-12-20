package mode

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/apimgr/gitmessages/src/config"
)

// AppMode represents the application execution mode
type AppMode int

const (
	AppModeProduction AppMode = iota
	AppModeDevelopment
	AppModeDebug
)

var (
	currentMode          AppMode = AppModeProduction
	debugEnabled         bool
	debugExplicit        bool
	blockProfileRate     = 1
	mutexProfileFraction = 1
	mu                   sync.RWMutex
)

// GetCurrentAppMode returns the current application mode.
func GetCurrentAppMode() AppMode {
	mu.RLock()
	defer mu.RUnlock()
	return currentMode
}

// SetAppMode sets the application mode and applies its debug default.
func SetAppMode(value string) {
	m := ParseAppMode(value)
	mu.Lock()
	currentMode = m
	mu.Unlock()
	setDebugDefault(m == AppModeDebug)
}

// SetDebugEnabled sets the independent debug diagnostics switch.
func SetDebugEnabled(enabled bool) {
	mu.Lock()
	debugEnabled = enabled
	debugExplicit = true
	blockRate := blockProfileRate
	mutexFraction := mutexProfileFraction
	mu.Unlock()
	applyProfiling(enabled, blockRate, mutexFraction)
}

// SetProfilingRates configures runtime profiling rates used while debug diagnostics are enabled.
func SetProfilingRates(blockRate, mutexFraction int) {
	if blockRate < 0 {
		blockRate = 0
	}
	if mutexFraction < 0 {
		mutexFraction = 0
	}
	mu.Lock()
	blockProfileRate = blockRate
	mutexProfileFraction = mutexFraction
	enabled := debugEnabled
	mu.Unlock()
	applyProfiling(enabled, blockRate, mutexFraction)
}

func applyProfiling(enabled bool, blockRate, mutexFraction int) {
	if !enabled {
		runtime.SetBlockProfileRate(0)
		runtime.SetMutexProfileFraction(0)
		return
	}
	runtime.SetBlockProfileRate(blockRate)
	runtime.SetMutexProfileFraction(mutexFraction)
}

// IsDebugEnabled reports whether debug diagnostics were explicitly enabled.
func IsDebugEnabled() bool {
	mu.RLock()
	defer mu.RUnlock()
	return debugEnabled
}

// ParseAppMode converts a string to a AppMode constant
// Accepts: "dev", "development", "prod", "production"
// Returns AppModeProduction mode for unrecognized values
func ParseAppMode(s string) AppMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "dev", "devel", "development":
		return AppModeDevelopment
	case "debug":
		return AppModeDebug
	case "prod", "production":
		return AppModeProduction
	default:
		return AppModeProduction
	}
}

// String returns the canonical mode name.
func (m AppMode) String() string {
	switch m {
	case AppModeDevelopment:
		return "development"
	case AppModeDebug:
		return "debug"
	default:
		return "production"
	}
}

// IsAppModeDev returns true if running in development mode
func IsAppModeDev() bool {
	m := GetCurrentAppMode()
	return m == AppModeDevelopment || m == AppModeDebug
}

// IsAppModeProd returns true if running in production mode
func IsAppModeProd() bool {
	return GetCurrentAppMode() == AppModeProduction
}

// InitializeAppMode sets up the mode based on priority:
// 1. Explicitly set via SetAppMode() (e.g., from --mode flag)
// 2. MODE environment variable
// 3. Default to AppModeProduction
func InitializeAppMode(flagMode string) {
	initializeAppMode(flagMode, "", nil)
}

// InitializeAppModeWithConfig applies the documented CLI, environment, config, default priority.
func InitializeAppModeWithConfig(flagMode, configMode string, debugFlag *bool) {
	initializeAppMode(flagMode, configMode, debugFlag)
}

func initializeAppMode(flagMode, configMode string, debugFlag *bool) {
	mu.Lock()
	debugExplicit = false
	mu.Unlock()
	selected := flagMode
	if selected == "" {
		selected = os.Getenv("MODE")
	}
	if selected == "" {
		selected = configMode
	}
	if selected == "" {
		selected = AppModeProduction.String()
	}
	m := ParseAppMode(selected)
	SetAppMode(m.String())
	if debugFlag != nil {
		SetDebugEnabled(*debugFlag)
		return
	}
	if value, exists := os.LookupEnv("DEBUG"); exists && value != "" {
		SetDebugEnabled(isTruthy(value))
		return
	}
	setDebugDefault(m == AppModeDebug)
}

func setDebugDefault(enabled bool) {
	mu.Lock()
	if debugExplicit {
		mu.Unlock()
		return
	}
	debugEnabled = enabled
	blockRate := blockProfileRate
	mutexFraction := mutexProfileFraction
	mu.Unlock()
	applyProfiling(enabled, blockRate, mutexFraction)
}

func isTruthy(value string) bool {
	return config.IsTruthy(value)
}

// GetErrorDetail returns error details based on the current mode
// AppModeDevelopment: full error details with stack traces
// AppModeProduction: generic error message without internal details
func GetErrorDetail(err error) string {
	if err == nil {
		return ""
	}

	if IsAppModeDev() {
		// In development, return full error details
		return err.Error()
	}

	// In production, return generic error message
	return "An internal error occurred"
}

// ShouldShowDebugEndpoints returns whether the explicit debug flag is enabled.
func ShouldShowDebugEndpoints() bool {
	return IsDebugEnabled()
}

// GetCacheHeaders returns appropriate cache control headers based on mode
// AppModeDevelopment: no-cache headers to ensure fresh content
// AppModeProduction: cache headers for optimal performance
func GetCacheHeaders() map[string]string {
	if IsAppModeDev() {
		return map[string]string{
			"Cache-Control": "no-cache, no-store, must-revalidate",
			"Pragma":        "no-cache",
			"Expires":       "0",
		}
	}

	// AppModeProduction: cache static files for 1 year
	return map[string]string{
		"Cache-Control": "public, max-age=31536000, immutable",
	}
}

// ShouldCacheTemplates returns whether templates should be cached
// AppModeDevelopment: false (reload templates on each request)
// AppModeProduction: true (cache parsed templates)
func ShouldCacheTemplates() bool {
	return IsAppModeProd()
}

// ShouldCacheStaticFiles returns whether static files should be cached
// AppModeDevelopment: false (always serve fresh files)
// AppModeProduction: true (cache static file content)
func ShouldCacheStaticFiles() bool {
	return IsAppModeProd()
}

// GetLogLevel returns the appropriate log level for the current mode
// AppModeDevelopment: "debug"
// AppModeProduction: "info"
func GetLogLevel() string {
	if IsAppModeDev() {
		return "debug"
	}
	return "info"
}

// ShouldEnableAutoReload returns whether auto-reload should be enabled
// AppModeDevelopment: true (watch for file changes)
// AppModeProduction: false (no file watching)
func ShouldEnableAutoReload() bool {
	return IsAppModeDev()
}

// ShouldEnableProfiling returns whether profiling is explicitly enabled.
func ShouldEnableProfiling() bool {
	return IsDebugEnabled()
}

// GetPanicRecoveryMode returns how panics should be handled
// AppModeDevelopment: "verbose" (full stack trace in response)
// AppModeProduction: "graceful" (log error, return 500, continue)
func GetPanicRecoveryMode() string {
	if IsAppModeDev() {
		return "verbose"
	}
	return "graceful"
}

// MarshalText implements encoding.TextMarshaler
func (m AppMode) MarshalText() ([]byte, error) {
	return []byte(m.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler
func (m *AppMode) UnmarshalText(text []byte) error {
	parsed := ParseAppMode(string(text))
	*m = parsed
	return nil
}

// GetModeInfo returns detailed information about the current mode configuration
func GetModeInfo() string {
	mode := GetCurrentAppMode()
	return fmt.Sprintf(`Application mode: %s
Logging Level: %s
Debug endpoints: %v
Template Caching: %v
Static File Caching: %v
Auto-reload: %v
Profiling: %v
Panic Recovery: %s`,
		mode,
		GetLogLevel(),
		ShouldShowDebugEndpoints(),
		ShouldCacheTemplates(),
		ShouldCacheStaticFiles(),
		ShouldEnableAutoReload(),
		ShouldEnableProfiling(),
		GetPanicRecoveryMode(),
	)
}

// GetAppModeString returns the configured mode with the effective debug state.
func GetAppModeString() string {
	value := GetCurrentAppMode().String()
	if IsDebugEnabled() {
		return value + " [debugging]"
	}
	return value
}
