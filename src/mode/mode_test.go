package mode

import (
	"errors"
	"os"
	"testing"
)

// resetMode restores the package-level mode to AppModeProduction after a test, so
// tests do not leak state into each other via the shared global.
func resetMode(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		SetAppMode(AppModeProduction.String())
		SetDebugEnabled(false)
	})
}

// TestParseAppMode covers every recognized alias plus the fallback for
// unrecognized/empty input.
func TestParseAppMode(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want AppMode
	}{
		{"dev short", "dev", AppModeDevelopment},
		{"devel short", "devel", AppModeDevelopment},
		{"dev long", "development", AppModeDevelopment},
		{"debug", "debug", AppModeDebug},
		{"prod short", "prod", AppModeProduction},
		{"prod long", "production", AppModeProduction},
		{"empty defaults to production", "", AppModeProduction},
		{"unknown defaults to production", "bogus", AppModeProduction},
		{"case insensitive", "DEV", AppModeDevelopment},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseAppMode(tt.in); got != tt.want {
				t.Errorf("ParseAppMode(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

// TestGetSet verifies the basic getter/setter round trip.
func TestGetSetAppMode(t *testing.T) {
	resetMode(t)

	SetAppMode(AppModeDevelopment.String())
	if GetCurrentAppMode() != AppModeDevelopment {
		t.Fatalf("GetCurrentAppMode() = %v, want %v", GetCurrentAppMode(), AppModeDevelopment)
	}

	SetAppMode(AppModeProduction.String())
	if GetCurrentAppMode() != AppModeProduction {
		t.Fatalf("GetCurrentAppMode() = %v, want %v", GetCurrentAppMode(), AppModeProduction)
	}
}

// TestIsAppModeDevIsAppModeProd checks the two convenience predicates agree
// with GetCurrentAppMode() and are mutually exclusive.
func TestIsAppModeDevIsAppModeProd(t *testing.T) {
	resetMode(t)

	SetAppMode(AppModeDevelopment.String())
	if !IsAppModeDev() {
		t.Error("IsAppModeDev() = false, want true after SetAppMode(AppModeDevelopment.String())")
	}
	if IsAppModeProd() {
		t.Error("IsAppModeProd() = true, want false after SetAppMode(AppModeDevelopment.String())")
	}

	SetAppMode(AppModeProduction.String())
	if IsAppModeDev() {
		t.Error("IsAppModeDev() = true, want false after SetAppMode(AppModeProduction.String())")
	}
	if !IsAppModeProd() {
		t.Error("IsAppModeProd() = false, want true after SetAppMode(AppModeProduction.String())")
	}
}

// TestInitialize_Priority verifies the documented precedence: explicit
// flag > MODE env var > default AppModeProduction.
func TestInitialize_Priority(t *testing.T) {
	resetMode(t)

	t.Run("flag wins over env", func(t *testing.T) {
		t.Setenv("MODE", "production")
		InitializeAppMode("development")
		if GetCurrentAppMode() != AppModeDevelopment {
			t.Fatalf("GetCurrentAppMode() = %v, want %v (flag should win)", GetCurrentAppMode(), AppModeDevelopment)
		}
	})

	t.Run("env used when flag empty", func(t *testing.T) {
		t.Setenv("MODE", "development")
		InitializeAppMode("")
		if GetCurrentAppMode() != AppModeDevelopment {
			t.Fatalf("GetCurrentAppMode() = %v, want %v (env should apply)", GetCurrentAppMode(), AppModeDevelopment)
		}
	})

	t.Run("default production when neither set", func(t *testing.T) {
		_ = os.Unsetenv("MODE")
		InitializeAppMode("")
		if GetCurrentAppMode() != AppModeProduction {
			t.Fatalf("GetCurrentAppMode() = %v, want %v (default)", GetCurrentAppMode(), AppModeProduction)
		}
	})
}

// TestGetErrorDetail verifies development mode leaks the raw error while
// production mode returns a generic message, and nil errors are handled.
func TestGetErrorDetail(t *testing.T) {
	resetMode(t)

	if got := GetErrorDetail(nil); got != "" {
		t.Errorf("GetErrorDetail(nil) = %q, want empty string", got)
	}

	err := errors.New("boom: disk full")

	SetAppMode(AppModeDevelopment.String())
	if got := GetErrorDetail(err); got != "boom: disk full" {
		t.Errorf("GetErrorDetail() in dev = %q, want raw error text", got)
	}

	SetAppMode(AppModeProduction.String())
	if got := GetErrorDetail(err); got != "An internal error occurred" {
		t.Errorf("GetErrorDetail() in prod = %q, want generic message", got)
	}
}

// TestModeGatedBehaviors is table-driven across every simple mode-gated
// function to catch any accidental inversion of dev/prod behavior.
func TestModeGatedBehaviors(t *testing.T) {
	resetMode(t)

	tests := []struct {
		name string
		fn   func() bool
		dev  bool
		prod bool
	}{
		{"ShouldShowDebugEndpoints", ShouldShowDebugEndpoints, false, false},
		{"ShouldCacheTemplates", ShouldCacheTemplates, false, true},
		{"ShouldCacheStaticFiles", ShouldCacheStaticFiles, false, true},
		{"ShouldEnableAutoReload", ShouldEnableAutoReload, true, false},
		{"ShouldEnableProfiling", ShouldEnableProfiling, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			SetAppMode(AppModeDevelopment.String())
			if got := tt.fn(); got != tt.dev {
				t.Errorf("%s() in dev = %v, want %v", tt.name, got, tt.dev)
			}
			SetAppMode(AppModeProduction.String())
			if got := tt.fn(); got != tt.prod {
				t.Errorf("%s() in prod = %v, want %v", tt.name, got, tt.prod)
			}
		})
	}
}

func TestInitializeAppModeWithConfigPriority(t *testing.T) {
	resetMode(t)
	t.Setenv("MODE", "")
	previousDebug, hadDebug := os.LookupEnv("DEBUG")
	_ = os.Unsetenv("DEBUG")
	t.Cleanup(func() {
		if hadDebug {
			_ = os.Setenv("DEBUG", previousDebug)
		} else {
			_ = os.Unsetenv("DEBUG")
		}
	})
	InitializeAppModeWithConfig("", "development", nil)
	if GetCurrentAppMode() != AppModeDevelopment || IsDebugEnabled() {
		t.Fatalf("config mode initialization = %s, debug=%v", GetCurrentAppMode(), IsDebugEnabled())
	}
	InitializeAppModeWithConfig("debug", "production", nil)
	if GetCurrentAppMode() != AppModeDebug || !IsDebugEnabled() {
		t.Fatalf("CLI mode initialization = %s, debug=%v", GetCurrentAppMode(), IsDebugEnabled())
	}
	if !IsAppModeDev() || GetAppModeString() != "debug [debugging]" {
		t.Fatalf("debug mode behavior = development:%v, string:%q", IsAppModeDev(), GetAppModeString())
	}
	t.Setenv("DEBUG", "false")
	InitializeAppModeWithConfig("debug", "production", nil)
	if GetCurrentAppMode() != AppModeDebug || IsDebugEnabled() {
		t.Fatalf("explicit DEBUG=false initialization = %s, debug=%v", GetCurrentAppMode(), IsDebugEnabled())
	}
	if GetAppModeString() != "debug" {
		t.Fatalf("mode string with diagnostics disabled = %q, want debug", GetAppModeString())
	}
	t.Setenv("DEBUG", "")
	InitializeAppModeWithConfig("debug", "production", nil)
	if GetCurrentAppMode() != AppModeDebug || !IsDebugEnabled() {
		t.Fatalf("empty DEBUG did not preserve the debug-mode default = %s, debug=%v", GetCurrentAppMode(), IsDebugEnabled())
	}
	debugFlag := true
	InitializeAppModeWithConfig("production", "development", &debugFlag)
	if GetCurrentAppMode() != AppModeProduction || !IsDebugEnabled() {
		t.Fatalf("explicit CLI values = %s, debug=%v", GetCurrentAppMode(), IsDebugEnabled())
	}
}

func TestDebugFlagIsIndependentOfMode(t *testing.T) {
	resetMode(t)
	SetAppMode(AppModeDevelopment.String())
	if ShouldShowDebugEndpoints() {
		t.Fatal("development mode enabled debug endpoints without the debug flag")
	}
	SetDebugEnabled(true)
	if !ShouldShowDebugEndpoints() || !ShouldEnableProfiling() {
		t.Fatal("explicit debug flag did not enable diagnostic routes")
	}
	SetAppMode(AppModeProduction.String())
	if !ShouldShowDebugEndpoints() {
		t.Fatal("debug flag should enable diagnostics independently of app mode")
	}
	if GetLogLevel() != "info" {
		t.Fatalf("production log level with debug flag = %q, want info", GetLogLevel())
	}
}

// TestGetCacheHeaders checks the two distinct header sets returned per mode.
func TestGetCacheHeaders(t *testing.T) {
	resetMode(t)

	SetAppMode(AppModeDevelopment.String())
	dev := GetCacheHeaders()
	if dev["Cache-Control"] != "no-cache, no-store, must-revalidate" {
		t.Errorf("dev Cache-Control = %q", dev["Cache-Control"])
	}
	if dev["Pragma"] != "no-cache" {
		t.Errorf("dev Pragma = %q", dev["Pragma"])
	}

	SetAppMode(AppModeProduction.String())
	prod := GetCacheHeaders()
	if prod["Cache-Control"] != "public, max-age=31536000, immutable" {
		t.Errorf("prod Cache-Control = %q", prod["Cache-Control"])
	}
	if _, ok := prod["Pragma"]; ok {
		t.Error("prod headers should not include Pragma")
	}
}

// TestGetLogLevel and TestGetPanicRecoveryMode check the remaining
// mode-gated string getters.
func TestGetLogLevel(t *testing.T) {
	resetMode(t)

	SetAppMode(AppModeDevelopment.String())
	if got := GetLogLevel(); got != "debug" {
		t.Errorf("GetLogLevel() dev = %q, want debug", got)
	}
	SetAppMode(AppModeProduction.String())
	if got := GetLogLevel(); got != "info" {
		t.Errorf("GetLogLevel() prod = %q, want info", got)
	}
}

func TestGetPanicRecoveryMode(t *testing.T) {
	resetMode(t)

	SetAppMode(AppModeDevelopment.String())
	if got := GetPanicRecoveryMode(); got != "verbose" {
		t.Errorf("GetPanicRecoveryMode() dev = %q, want verbose", got)
	}
	SetAppMode(AppModeProduction.String())
	if got := GetPanicRecoveryMode(); got != "graceful" {
		t.Errorf("GetPanicRecoveryMode() prod = %q, want graceful", got)
	}
}

// TestModeString verifies String() and MarshalText/UnmarshalText round-trip.
func TestModeString(t *testing.T) {
	if AppModeDevelopment.String() != "development" {
		t.Errorf("AppModeDevelopment.String() = %q", AppModeDevelopment.String())
	}
	if AppModeProduction.String() != "production" {
		t.Errorf("AppModeProduction.String() = %q", AppModeProduction.String())
	}
}

func TestMarshalUnmarshalText(t *testing.T) {
	b, err := AppModeDevelopment.MarshalText()
	if err != nil {
		t.Fatalf("MarshalText() error: %v", err)
	}
	if string(b) != "development" {
		t.Fatalf("MarshalText() = %q, want development", string(b))
	}

	var m AppMode
	if err := m.UnmarshalText([]byte("dev")); err != nil {
		t.Fatalf("UnmarshalText() error: %v", err)
	}
	if m != AppModeDevelopment {
		t.Fatalf("UnmarshalText(\"dev\") = %v, want %v", m, AppModeDevelopment)
	}

	// Unrecognized text falls back to AppModeProduction per ParseAppMode's contract.
	var m2 AppMode
	if err := m2.UnmarshalText([]byte("nonsense")); err != nil {
		t.Fatalf("UnmarshalText() error: %v", err)
	}
	if m2 != AppModeProduction {
		t.Fatalf("UnmarshalText(\"nonsense\") = %v, want %v", m2, AppModeProduction)
	}
}

// TestGetModeInfo is a light smoke test: it must include the current mode
// and not panic while formatting every field.
func TestGetModeInfo(t *testing.T) {
	resetMode(t)

	SetAppMode(AppModeDevelopment.String())
	info := GetModeInfo()
	if info == "" {
		t.Fatal("GetModeInfo() returned empty string")
	}
	if !contains(info, "development") {
		t.Errorf("GetModeInfo() = %q, expected to mention development", info)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && func() bool {
		for i := 0; i+len(substr) <= len(s); i++ {
			if s[i:i+len(substr)] == substr {
				return true
			}
		}
		return false
	}()
}
