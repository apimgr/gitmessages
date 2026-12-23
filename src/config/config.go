package config

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	cryptorand "crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math/rand/v2"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/apimgr/gitmessages/src/common/i18n"
	"github.com/apimgr/gitmessages/src/paths"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

// Config represents the complete server configuration
type Config struct {
	Server ServerConfig `yaml:"server"`
	Web    WebConfig    `yaml:"web"`
	Data   DataConfig   `yaml:"data"`
	CLI    CLIConfig    `yaml:"cli"`
	Output OutputConfig `yaml:"output"`
}

// OutputConfig stores explicit output preferences; nil retains automatic detection.
type OutputConfig struct {
	Color *bool `yaml:"color,omitempty"`
	Emoji *bool `yaml:"emoji,omitempty"`
}

// DefaultAPIVersion is the canonical API prefix used when no version is configured.
const DefaultAPIVersion = "v1"

// ServerConfig contains server-related settings
type ServerConfig struct {
	Port           string               `yaml:"port"`
	Daemonize      bool                 `yaml:"daemonize"`
	PIDFile        bool                 `yaml:"pidfile"`
	APIVersion     string               `yaml:"api_version"`
	SSL            SSLConfig            `yaml:"ssl"`
	Database       DatabaseConfig       `yaml:"database"`
	Cache          CacheConfig          `yaml:"cache"`
	Token          string               `yaml:"token"`
	FQDN           string               `yaml:"fqdn"`
	Address        string               `yaml:"address"`
	Mode           string               `yaml:"mode"`
	Debug          DebugConfig          `yaml:"debug"`
	Update         UpdateConfig         `yaml:"update"`
	CORS           CORSConfig           `yaml:"cors"`
	CSRF           CSRFConfig           `yaml:"csrf"`
	Metrics        MetricsConfig        `yaml:"metrics"`
	Logging        LoggingConfig        `yaml:"logs"`
	Maintenance    MaintenanceConfig    `yaml:"maintenance"`
	Tor            TorConfig            `yaml:"tor"`
	I2P            I2PConfig            `yaml:"i2p"`
	Contact        ContactConfig        `yaml:"contact"`
	Notifications  NotificationsConfig  `yaml:"notifications"`
	I18N           I18NConfig           `yaml:"i18n"`
	Security       SecurityConfig       `yaml:"security"`
	GeoIP          GeoIPConfig          `yaml:"geoip"`
	Scheduler      SchedulerConfig      `yaml:"scheduler"`
	Backup         BackupConfig         `yaml:"backup"`
	Restore        RestoreConfig        `yaml:"restore"`
	Import         map[string]any       `yaml:"import"`
	Compliance     ComplianceConfig     `yaml:"compliance"`
	Tokens         TokenConfig          `yaml:"tokens"`
	Pages          PagesConfig          `yaml:"pages"`
	BaseURL        string               `yaml:"baseurl"`
	TrustedProxies TrustedProxiesConfig `yaml:"trusted_proxies"`
	RateLimit      RateLimitConfig      `yaml:"rate_limit"`
	Privacy        PrivacyConfig        `yaml:"privacy"`
	Tracking       TrackingConfig       `yaml:"tracking"`
	Branding       BrandingConfig       `yaml:"branding"`
	SEO            SEOConfig            `yaml:"seo"`
	Healthz        HealthzConfig        `yaml:"healthz"`
	URLDetection   URLDetectionConfig   `yaml:"url_detection"`
}

type DebugConfig struct {
	Pprof                bool   `yaml:"pprof"`
	LogQueries           bool   `yaml:"log_queries"`
	LogCache             bool   `yaml:"log_cache"`
	LogBodies            bool   `yaml:"log_bodies"`
	MaxBodyLogSize       string `yaml:"max_body_log_size"`
	BlockProfileRate     int    `yaml:"block_profile_rate"`
	MutexProfileFraction int    `yaml:"mutex_profile_fraction"`
	RuntimeEndpoints     bool   `yaml:"runtime_endpoints"`
}

type DatabaseConfig struct {
	Driver string                   `yaml:"driver"`
	URL    string                   `yaml:"url"`
	Token  string                   `yaml:"token"`
	Pool   DatabasePoolConfig       `yaml:"pool"`
	Cache  LocalDatabaseCacheConfig `yaml:"cache"`
}

type DatabasePoolConfig struct {
	MaxOpen     int    `yaml:"max_open"`
	MaxIdle     int    `yaml:"max_idle"`
	MaxLifetime string `yaml:"max_lifetime"`
	MaxIdleTime string `yaml:"max_idle_time"`
}

type LocalDatabaseCacheConfig struct {
	Enabled      bool   `yaml:"enabled"`
	Path         string `yaml:"path"`
	SyncInterval string `yaml:"sync_interval"`
	OfflineMode  bool   `yaml:"offline_mode"`
	MaxAge       string `yaml:"max_age"`
}

type CacheConfig struct {
	Type          string `yaml:"type"`
	URL           string `yaml:"url"`
	Host          string `yaml:"host"`
	Port          int    `yaml:"port"`
	Username      string `yaml:"username"`
	Password      string `yaml:"password"`
	DB            int    `yaml:"db"`
	TLS           bool   `yaml:"tls"`
	TLSSkipVerify bool   `yaml:"tls_skip_verify"`
	TLSCA         string `yaml:"tls_ca"`
	TLSCert       string `yaml:"tls_cert"`
	TLSKey        string `yaml:"tls_key"`
	PoolSize      int    `yaml:"pool_size"`
	MinIdle       int    `yaml:"min_idle"`
	Timeout       string `yaml:"timeout"`
	Prefix        string `yaml:"prefix"`
	TTL           string `yaml:"ttl"`
}

type SSLConfig struct {
	Enabled     bool              `yaml:"enabled"`
	Cert        string            `yaml:"cert"`
	Key         string            `yaml:"key"`
	MinVersion  string            `yaml:"min_version"`
	LetsEncrypt LetsEncryptConfig `yaml:"letsencrypt"`
}

type LetsEncryptConfig struct {
	Enabled        bool              `yaml:"enabled"`
	Email          string            `yaml:"email"`
	Challenge      string            `yaml:"challenge"`
	Staging        bool              `yaml:"staging"`
	DNSProvider    string            `yaml:"dns_provider"`
	DNSCredentials map[string]string `yaml:"dns_credentials"`
}

type HealthzConfig struct {
	Root HealthzRootConfig `yaml:"root"`
}

type HealthzRootConfig struct {
	Enabled bool `yaml:"enabled"`
}

// BrandingConfig contains operator-provided public page content.
type BrandingConfig struct {
	Title       string                `yaml:"title"`
	Tagline     string                `yaml:"tagline"`
	Description string                `yaml:"description"`
	Favicon     string                `yaml:"favicon"`
	Logo        string                `yaml:"logo"`
	Content     BrandingContentConfig `yaml:"content"`
}

type SEOConfig struct {
	Keywords       []string              `yaml:"keywords"`
	Author         string                `yaml:"author"`
	OGImage        string                `yaml:"og_image"`
	TwitterHandle  string                `yaml:"twitter_handle"`
	TitleSeparator string                `yaml:"title_separator"`
	MetaTags       map[string]string     `yaml:"meta_tags"`
	Canonical      string                `yaml:"canonical"`
	NoIndex        bool                  `yaml:"noindex"`
	OpenGraph      SEOOpenGraphConfig    `yaml:"opengraph"`
	Twitter        SEOTwitterConfig      `yaml:"twitter"`
	Verification   SEOVerificationConfig `yaml:"verification"`
	Sitemap        SitemapConfig         `yaml:"sitemap"`
	Feed           FeedConfig            `yaml:"feed"`
}

type SEOOpenGraphConfig struct {
	Enabled  bool   `yaml:"enabled"`
	Type     string `yaml:"type"`
	SiteName string `yaml:"site_name"`
}

type SEOTwitterConfig struct {
	Enabled bool   `yaml:"enabled"`
	Card    string `yaml:"card"`
	Creator string `yaml:"creator"`
}

type SEOVerificationConfig struct {
	Google    string                `yaml:"google"`
	Bing      string                `yaml:"bing"`
	Yandex    string                `yaml:"yandex"`
	Baidu     string                `yaml:"baidu"`
	Pinterest string                `yaml:"pinterest"`
	Facebook  string                `yaml:"facebook"`
	Custom    []SEOCustomMetaConfig `yaml:"custom"`
}

type SEOCustomMetaConfig struct {
	Name     string `yaml:"name"`
	Property string `yaml:"property"`
	Content  string `yaml:"content"`
}

type SitemapConfig struct {
	MaxURLs       int  `yaml:"max_urls"`
	IncludeImages bool `yaml:"include_images"`
}

type FeedConfig struct {
	MaxItems int    `yaml:"max_items"`
	Title    string `yaml:"title"`
}

// BrandingContentConfig contains optional public page fragments.
type BrandingContentConfig struct {
	Header  OperatorContent `yaml:"header"`
	About   OperatorContent `yaml:"about"`
	Privacy OperatorContent `yaml:"privacy"`
	Footer  OperatorContent `yaml:"footer"`
	Terms   OperatorContent `yaml:"terms"`
}

// OperatorContent stores a format and either a shared body or language map.
type OperatorContent struct {
	Format string `yaml:"format"`
	Body   any    `yaml:"body"`
}

type URLDetectionConfig struct {
	Learning     bool   `yaml:"learning"`
	MinSamples   int    `yaml:"min_samples"`
	SampleWindow string `yaml:"sample_window"`
	LogChanges   bool   `yaml:"log_changes"`
	LiveReload   bool   `yaml:"live_reload"`
}

type TrackingConfig struct {
	Type string `yaml:"type"`
	ID   string `yaml:"id"`
	URL  string `yaml:"url"`
}

func ValidateTracking(cfg *TrackingConfig) error {
	if cfg == nil {
		return errors.New("tracking configuration is required")
	}
	cfg.Type = strings.ToLower(strings.TrimSpace(cfg.Type))
	cfg.ID = strings.TrimSpace(cfg.ID)
	cfg.URL = strings.TrimSpace(cfg.URL)
	if cfg.Type == "" || cfg.Type == "none" {
		return nil
	}
	validURL := func(value string) bool {
		parsed, err := url.Parse(value)
		return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == ""
	}
	switch cfg.Type {
	case "google":
		if !regexp.MustCompile(`^(UA-\d+-\d+|G-[A-Z0-9]+)$`).MatchString(cfg.ID) {
			return errors.New("invalid Google Analytics ID format")
		}
	case "matomo", "piwik":
		if _, err := strconv.Atoi(cfg.ID); err != nil {
			return fmt.Errorf("%s ID must be an integer", cfg.Type)
		}
		if !validURL(cfg.URL) {
			return fmt.Errorf("%s requires a valid URL", cfg.Type)
		}
	case "owa":
		if cfg.ID == "" || !validURL(cfg.URL) {
			return errors.New("OWA requires a site ID and valid URL")
		}
	case "fathom", "plausible":
		if cfg.ID == "" {
			return fmt.Errorf("%s requires an ID", cfg.Type)
		}
		if cfg.Type == "plausible" && !regexp.MustCompile(`(?i)^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$`).MatchString(cfg.ID) {
			return errors.New("plausible ID must be a domain")
		}
		if cfg.URL != "" && !validURL(cfg.URL) {
			return fmt.Errorf("invalid %s URL", cfg.Type)
		}
	case "umami":
		if !regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(cfg.ID) || !validURL(cfg.URL) {
			return errors.New("umami requires a valid UUID and URL")
		}
	case "simple":
	case "cloudflare":
		if cfg.ID == "" {
			return errors.New("cloudflare requires a beacon token")
		}
	default:
		return fmt.Errorf("unknown tracking type: %s", cfg.Type)
	}
	return nil
}

type PrivacyConfig struct {
	Data       PrivacyDataConfig       `yaml:"data"`
	Retention  PrivacyRetentionConfig  `yaml:"retention"`
	Consent    PrivacyConsentConfig    `yaml:"consent"`
	Cookies    PrivacyCookiesConfig    `yaml:"cookies"`
	ThirdParty PrivacyThirdPartyConfig `yaml:"third_party"`
}

type PrivacyDataConfig struct {
	Sold           bool                   `yaml:"sold"`
	StoredOnServer bool                   `yaml:"stored_on_server"`
	Sharing        []PrivacySharingConfig `yaml:"sharing"`
}

type PrivacySharingConfig struct {
	Condition string `yaml:"condition"`
	When      string `yaml:"when"`
	Data      string `yaml:"data"`
}

type PrivacyRetentionConfig struct {
	Period            any  `yaml:"period"`
	ExportAvailable   bool `yaml:"export_available"`
	DeletionAvailable bool `yaml:"deletion_available"`
}

// PeriodForLanguage resolves an operator-provided retention string or language map.
func (r PrivacyRetentionConfig) PeriodForLanguage(language string) string {
	values := make(map[string]any)
	switch value := r.Period.(type) {
	case string:
		if text := strings.TrimSpace(value); text != "" {
			return value
		}
	case map[string]any:
		values = value
	case map[string]string:
		for key, text := range value {
			values[key] = text
		}
	case map[any]any:
		for key, text := range value {
			if name, ok := key.(string); ok {
				values[name] = text
			}
		}
	}
	for _, key := range []string{language, "default"} {
		if text, ok := values[key].(string); ok && strings.TrimSpace(text) != "" {
			return text
		}
	}
	return i18n.T(language, "privacy.retention.period")
}

type PrivacyConsentConfig struct {
	ShowUntilAcknowledged bool   `yaml:"show_until_acknowledged"`
	Message               string `yaml:"message"`
	MessageIfSold         string `yaml:"message_if_sold"`
	Policy                struct {
		Text    string `yaml:"text"`
		URL     string `yaml:"url"`
		Version string `yaml:"version"`
	} `yaml:"policy"`
	Buttons struct {
		Decline string `yaml:"decline"`
		Accept  string `yaml:"accept"`
	} `yaml:"buttons"`
	ShowPreferences bool   `yaml:"show_preferences"`
	PreferencesText string `yaml:"preferences_text"`
}

type PrivacyCookieCategory struct {
	Enabled     bool   `yaml:"enabled"`
	Description string `yaml:"description"`
}

type PrivacyAnalyticsCookie struct {
	PrivacyCookieCategory    `yaml:",inline"`
	DescriptionSuffixNotSold string `yaml:"description_suffix_not_sold"`
	DescriptionSuffixSold    string `yaml:"description_suffix_sold"`
}

type PrivacyCookiesConfig struct {
	Essential   PrivacyCookieCategory  `yaml:"essential"`
	Preferences PrivacyCookieCategory  `yaml:"preferences"`
	Analytics   PrivacyAnalyticsCookie `yaml:"analytics"`
}

type PrivacyThirdPartyConfig struct {
	Services []PrivacyThirdPartyService `yaml:"services"`
}

type PrivacyThirdPartyService struct {
	Name      string `yaml:"name"`
	Purpose   string `yaml:"purpose"`
	DataSent  string `yaml:"data_sent"`
	PolicyURL string `yaml:"policy_url"`
}

func (p PrivacyConfig) GetConsentMessage() string {
	if p.Data.Sold {
		return p.Consent.MessageIfSold
	}
	return p.Consent.Message
}

func (p PrivacyConfig) GetAnalyticsDescription() string {
	base, suffix := p.Cookies.Analytics.Description, p.Cookies.Analytics.DescriptionSuffixNotSold
	if p.Data.Sold {
		suffix = p.Cookies.Analytics.DescriptionSuffixSold
	}
	return strings.TrimSpace(base + " " + suffix)
}

func (p PrivacyConfig) GetDataUsageContent() string {
	if p.Data.Sold {
		return textDataUsageIfSold
	}
	return textDataUsage
}

func (p PrivacyConfig) IsCCPAApplicable() bool { return p.Data.Sold }

const (
	textDataCollection  = "The catalog is embedded in the application and is not submitted by visitors. The service processes request metadata for operation and abuse prevention. Contact and security reports contain the information the sender provides."
	textDataUsage       = "Data is used to provide the service, protect it from abuse, and respond to reports. This service does not sell personal data or use it for targeted advertising."
	textDataUsageIfSold = "Data is used to provide the service, protect it from abuse, and respond to reports. Personal data may be shared or sold as described in the configured sharing policy."
	textDataSecurity    = "The service applies access controls and security protections to operational state and report data. Operators should use HTTPS, protect configuration and key material, and keep the server software current."
)

type TrustedProxiesConfig struct {
	Additional     []string `yaml:"additional"`
	ClientIPHeader string   `yaml:"client_ip_header"`
}

type RateLimitConfig struct {
	Read         RateLimitBucketConfig `yaml:"read"`
	Write        RateLimitBucketConfig `yaml:"write"`
	Health       RateLimitBucketConfig `yaml:"health"`
	Strict       RateLimitBucketConfig `yaml:"strict"`
	AuthFailures RateLimitBucketConfig `yaml:"auth_failures"`
	GlobalBurst  int                   `yaml:"global_burst"`
}

type RateLimitBucketConfig struct {
	Requests int `yaml:"requests"`
	Window   int `yaml:"window"`
}

type ContactConfig struct {
	Admin    ContactRecipientConfig `yaml:"admin"`
	Security ContactRecipientConfig `yaml:"security"`
	Abuse    ContactRecipientConfig `yaml:"abuse"`
	General  ContactRecipientConfig `yaml:"general"`
	DPO      DPOContactConfig       `yaml:"dpo"`
}

type ContactRecipientConfig struct {
	Email    string            `yaml:"email"`
	Webhooks map[string]string `yaml:"webhooks"`
}

type DPOContactConfig struct {
	Name  string `yaml:"name"`
	Email string `yaml:"email"`
}

type PagesConfig struct {
	Contact ContactPageConfig `yaml:"contact"`
	Help    HelpPageConfig    `yaml:"help"`
}

type HelpPageConfig struct {
	Content string `yaml:"content"`
	MCP     string `yaml:"mcp"`
}

type ContactPageConfig struct {
	Enabled          bool                  `yaml:"enabled"`
	Captcha          string                `yaml:"captcha"`
	CaptchaSiteKey   string                `yaml:"captcha_site_key"`
	CaptchaSecretKey string                `yaml:"captcha_secret_key"`
	Antispam         ContactAntispamConfig `yaml:"antispam"`
	SuccessMessage   string                `yaml:"success_message"`
}

type ContactAntispamConfig struct {
	Honeypot             bool     `yaml:"honeypot"`
	MinFillSeconds       int      `yaml:"min_fill_seconds"`
	MaxAgeSeconds        int      `yaml:"max_age_seconds"`
	PerIP                int      `yaml:"per_ip"`
	PerEmail             int      `yaml:"per_email"`
	Global               int      `yaml:"global"`
	Window               string   `yaml:"window"`
	MaxLinks             int      `yaml:"max_links"`
	RejectMarkup         bool     `yaml:"reject_markup"`
	BlockedWords         []string `yaml:"blocked_words"`
	BlockedEmailDomains  []string `yaml:"blocked_email_domains"`
	Strikes              int      `yaml:"strikes"`
	BanHours             int      `yaml:"ban_hours"`
	ReviewMinSeconds     int      `yaml:"review_min_seconds"`
	ReviewMaxSeconds     int      `yaml:"review_max_seconds"`
	DuplicateWindowHours int      `yaml:"duplicate_window_hours"`
}

type NotificationsConfig struct {
	WebUI   WebUINotificationConfig   `yaml:"webui"`
	Email   EmailNotificationConfig   `yaml:"email"`
	DiskLow DiskLowNotificationConfig `yaml:"disk_low"`
}

type WebUINotificationConfig struct {
	Position        string `yaml:"position"`
	Duration        int    `yaml:"duration"`
	WarningDuration int    `yaml:"warning_duration"`
}

type DiskLowNotificationConfig struct {
	Enabled          bool   `yaml:"enabled"`
	ThresholdPercent int    `yaml:"threshold_percent"`
	Repeat           string `yaml:"repeat"`
}

type EmailNotificationConfig struct {
	Enabled bool            `yaml:"enabled"`
	SMTP    SMTPConfig      `yaml:"smtp"`
	From    EmailFromConfig `yaml:"from"`
	ReplyTo string          `yaml:"reply_to"`
	Events  map[string]bool `yaml:"events"`
}

type I18NConfig struct {
	DefaultLanguage    string   `yaml:"default_language"`
	AvailableLanguages []string `yaml:"available_languages"`
}

type SMTPConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	TLS      string `yaml:"tls"`
}

func (s *SMTPConfig) UnmarshalYAML(node *yaml.Node) error {
	var raw struct {
		Host     string `yaml:"host"`
		Port     any    `yaml:"port"`
		Username string `yaml:"username"`
		Password string `yaml:"password"`
		TLS      string `yaml:"tls"`
	}
	if err := node.Decode(&raw); err != nil {
		return err
	}
	tlsMode := raw.TLS
	if tlsMode == "" {
		tlsMode = "auto"
	}
	*s = SMTPConfig{Host: raw.Host, Port: 587, Username: raw.Username, Password: raw.Password, TLS: tlsMode}
	if raw.Port != nil {
		port, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(raw.Port)))
		if err != nil || port < 1 || port > 65535 {
			warnInvalid("server.notifications.email.smtp.port")
		} else {
			s.Port = port
		}
	}
	return nil
}

type EmailFromConfig struct {
	Name  string `yaml:"name"`
	Email string `yaml:"email"`
}

type SecurityConfig struct {
	EncryptionKey        string                `yaml:"encryption_key"`
	EncryptionKeyVersion int                   `yaml:"encryption_key_version"`
	Reports              SecurityReportsConfig `yaml:"reports"`
	Allowlist            []AllowlistEntry      `yaml:"allowlist"`
	BlockedIPs           []BlockedIPEntry      `yaml:"blocked_ips"`
	Blocklists           BlocklistsConfig      `yaml:"blocklists"`
}

type SecurityReportsConfig struct {
	RetentionDays int `yaml:"retention_days"`
}

type AllowlistEntry struct {
	CIDR        string `yaml:"cidr" json:"cidr"`
	Description string `yaml:"description" json:"description"`
}

type BlockedIPEntry struct {
	CIDR        string `yaml:"cidr" json:"cidr"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
}

type BlocklistsConfig struct {
	Enabled      bool                    `yaml:"enabled"`
	ExtraSources []BlocklistSourceConfig `yaml:"extra_sources"`
}

type BlocklistSourceConfig struct {
	ID         string `yaml:"id"`
	Type       string `yaml:"type"`
	URL        string `yaml:"url"`
	Enabled    bool   `yaml:"enabled"`
	enabledSet bool
}

func (source *BlocklistSourceConfig) UnmarshalYAML(node *yaml.Node) error {
	type plain BlocklistSourceConfig
	var decoded plain
	if err := node.Decode(&decoded); err != nil {
		return err
	}
	*source = BlocklistSourceConfig(decoded)
	for index := 0; index+1 < len(node.Content); index += 2 {
		if node.Content[index].Value == "enabled" {
			source.enabledSet = true
			break
		}
	}
	return nil
}

type GeoIPConfig struct {
	Enabled        bool                `yaml:"enabled"`
	DenyCountries  []string            `yaml:"deny_countries"`
	AllowCountries []string            `yaml:"allow_countries"`
	Presets        map[string][]string `yaml:"presets"`
}

type SchedulerConfig struct {
	Timezone      string                         `yaml:"timezone"`
	CatchUpWindow string                         `yaml:"catch_up_window"`
	Tasks         map[string]ScheduledTaskConfig `yaml:"tasks"`
}

type ScheduledTaskConfig struct {
	Enabled     bool   `yaml:"enabled"`
	Schedule    string `yaml:"schedule"`
	RetryOnFail bool   `yaml:"retry_on_fail"`
	RetryDelay  string `yaml:"retry_delay"`
	Timeout     string `yaml:"timeout"`
}

type MaintenanceConfig struct {
	SelfHealing MaintenanceSelfHealingConfig `yaml:"self_healing"`
	Cleanup     MaintenanceCleanupConfig     `yaml:"cleanup"`
	Notify      MaintenanceNotifyConfig      `yaml:"notify"`
}

type MaintenanceSelfHealingConfig struct {
	RetryInterval string `yaml:"retry_interval"`
	MaxAttempts   int    `yaml:"max_attempts"`
}

type MaintenanceCleanupConfig struct {
	DiskThreshold    int `yaml:"disk_threshold"`
	LogRetentionDays int `yaml:"log_retention_days"`
}

type MaintenanceNotifyConfig struct {
	OnEnter bool `yaml:"on_enter"`
	OnExit  bool `yaml:"on_exit"`
}

type BackupConfig struct {
	Encryption         BackupEncryptionConfig `yaml:"encryption"`
	EncryptionPassword string                 `yaml:"encryption_password"`
	Retention          BackupRetentionConfig  `yaml:"retention"`
	DiskThreshold      int                    `yaml:"disk_threshold"`
}

type BackupEncryptionConfig struct {
	Enabled bool `yaml:"enabled"`
}

type BackupRetentionConfig struct {
	MaxBackups   int    `yaml:"max_backups"`
	KeepWeekly   int    `yaml:"keep_weekly"`
	KeepMonthly  int    `yaml:"keep_monthly"`
	KeepYearly   int    `yaml:"keep_yearly"`
	MaxTotalSize string `yaml:"max_total_size"`
}

type RestoreConfig struct {
	MaxArchiveSize  string `yaml:"max_archive_size"`
	MaxExpandedSize string `yaml:"max_expanded_size"`
	MaxFiles        int    `yaml:"max_files"`
	MaxPathLength   int    `yaml:"max_path_length"`
}

type ComplianceConfig struct {
	GDPR     bool `yaml:"gdpr"`
	CCPA     bool `yaml:"ccpa"`
	HIPAA    bool `yaml:"hipaa"`
	SOC2     bool `yaml:"soc2"`
	PCIDSS   bool `yaml:"pci_dss"`
	ISO27001 bool `yaml:"iso27001"`
	FedRAMP  bool `yaml:"fedramp"`
	LGPD     bool `yaml:"lgpd"`
	PIPEDA   bool `yaml:"pipeda"`
	APPI     bool `yaml:"appi"`
	PDPA     bool `yaml:"pdpa"`
}

func (c ComplianceConfig) AnyEnabled() bool {
	return c.GDPR || c.CCPA || c.HIPAA || c.SOC2 || c.PCIDSS || c.ISO27001 || c.FedRAMP || c.LGPD || c.PIPEDA || c.APPI || c.PDPA
}

type DataConfig struct {
	SecurityDir string      `yaml:"security_dir"`
	CVE         CVEConfig   `yaml:"cve"`
	Trivy       TrivyConfig `yaml:"trivy"`
}

type CVEConfig struct {
	Source      string `yaml:"source"`
	FilterByCPE bool   `yaml:"filter_by_cpe"`
	APIKey      string `yaml:"api_key"`
}

type TrivyConfig struct {
	Enabled bool   `yaml:"enabled"`
	Source  string `yaml:"source"`
}

type TokenConfig struct {
	MaxLinked     int    `yaml:"max_linked"`
	CookieMaxAge  string `yaml:"cookie_max_age"`
	IdlePurgeDays int    `yaml:"idle_purge_days"`
}

type UpdateConfig struct {
	Branch        string `yaml:"branch"`
	AutoInstall   bool   `yaml:"auto_install"`
	DeferDays     int    `yaml:"defer_days"`
	CLIMinVersion string `yaml:"cli_min_version"`
}

type CLIConfig struct {
	BinaryDownload CLIBinaryDownloadConfig `yaml:"binary_download"`
}

type CLIBinaryDownloadConfig struct {
	Dir         string `yaml:"dir"`
	RequireAuth bool   `yaml:"require_auth"`
}

type TorConfig struct {
	OnionAddress              string `yaml:"onion_address"`
	Expose                    bool   `yaml:"expose"`
	Binary                    string `yaml:"binary"`
	UseNetwork                bool   `yaml:"use_network"`
	MaxCircuits               int    `yaml:"max_circuits"`
	StartupTimeout            int    `yaml:"startup_timeout"`
	CircuitTimeout            int    `yaml:"circuit_timeout"`
	BootstrapTimeout          int    `yaml:"bootstrap_timeout"`
	SafeLogging               bool   `yaml:"safe_logging"`
	MaxStreamsPerCircuit      int    `yaml:"max_streams_per_circuit"`
	CloseCircuitOnStreamLimit bool   `yaml:"close_circuit_on_stream_limit"`
	BandwidthRate             string `yaml:"bandwidth_rate"`
	BandwidthBurst            string `yaml:"bandwidth_burst"`
	MaxMonthlyBandwidth       string `yaml:"max_monthly_bandwidth"`
	NumIntroPoints            int    `yaml:"num_intro_points"`
	VirtualPort               int    `yaml:"virtual_port"`
}

type I2PConfig struct {
	Enabled          bool   `yaml:"enabled"`
	B32Address       string `yaml:"b32_address"`
	Expose           bool   `yaml:"expose"`
	Binary           string `yaml:"binary"`
	SAMAddress       string `yaml:"sam_address"`
	VirtualPort      int    `yaml:"virtual_port"`
	InboundLength    int    `yaml:"inbound_length"`
	OutboundLength   int    `yaml:"outbound_length"`
	InboundQuantity  int    `yaml:"inbound_quantity"`
	OutboundQuantity int    `yaml:"outbound_quantity"`
	SignatureType    int    `yaml:"signature_type"`
	BootstrapTimeout int    `yaml:"bootstrap_timeout"`
}

// MetricsConfig contains metrics settings
type MetricsConfig struct {
	Enabled         bool              `yaml:"enabled"`
	Root            MetricsRootConfig `yaml:"root"`
	Auth            MetricsAuthConfig `yaml:"auth"`
	IncludeSystem   bool              `yaml:"include_system"`
	IncludeRuntime  bool              `yaml:"include_runtime"`
	IncludeApp      bool              `yaml:"include_app"`
	Loki            MetricsLokiConfig `yaml:"loki"`
	DurationBuckets []float64         `yaml:"duration_buckets"`
	SizeBuckets     []float64         `yaml:"size_buckets"`
}

type MetricsRootConfig struct {
	Enabled bool `yaml:"enabled"`
}

type MetricsAuthConfig struct {
	AllowUnauthenticated bool               `yaml:"allow_unauthenticated"`
	Tokens               MetricsTokenConfig `yaml:"tokens"`
}

type MetricsTokenConfig struct {
	Prometheus string `yaml:"prometheus"`
	Grafana    string `yaml:"grafana"`
	Loki       string `yaml:"loki"`
}

type MetricsLokiConfig struct {
	URL        string `yaml:"url"`
	Tenant     string `yaml:"tenant"`
	PushToken  string `yaml:"push_token"`
	Username   string `yaml:"username"`
	Password   string `yaml:"password"`
	MaxEntries int    `yaml:"max_entries"`
	MaxAge     string `yaml:"max_age"`
}

// LoggingConfig contains logging settings
type LoggingConfig struct {
	AccessFormat string            `yaml:"access_format"`
	Level        string            `yaml:"level"`
	Defaults     LogDefaultsConfig `yaml:"defaults"`
	Access       LogKindConfig     `yaml:"access"`
	Server       LogKindConfig     `yaml:"server"`
	Error        LogKindConfig     `yaml:"error"`
	App          LogKindConfig     `yaml:"app"`
	Auth         LogKindConfig     `yaml:"auth"`
	Audit        LogKindConfig     `yaml:"audit"`
	Security     LogKindConfig     `yaml:"security"`
	Debug        LogKindConfig     `yaml:"debug"`
}

type LogDefaultsConfig struct {
	Custom string `yaml:"custom"`
	Rotate string `yaml:"rotate"`
	Keep   string `yaml:"keep"`
}

type LogKindConfig struct {
	Enabled  bool            `yaml:"enabled"`
	Filename string          `yaml:"filename"`
	Format   string          `yaml:"format"`
	Rotate   string          `yaml:"rotate"`
	Keep     string          `yaml:"keep"`
	Compress bool            `yaml:"compress"`
	Events   map[string]bool `yaml:"events"`
}

// WebUIConfig contains web UI settings
type WebUIConfig struct {
	Theme  string `yaml:"theme"`
	Accent string `yaml:"accent"`
}

type WebConfig struct {
	UI       WebUIConfig       `yaml:"ui"`
	Robots   WebRobotsConfig   `yaml:"robots"`
	Security WebSecurityConfig `yaml:"security"`
	Reports  WebReportsConfig  `yaml:"reports"`
	Headers  WebHeadersConfig  `yaml:"headers"`
}

type WebReportsConfig struct {
	RateLimitPerMinute  int `yaml:"rate_limit_per_minute"`
	RateLimitPerIPBurst int `yaml:"rate_limit_per_ip_burst"`
}

type WebHeadersConfig struct {
	HonorDNT bool      `yaml:"honor_dnt"`
	NEL      NELConfig `yaml:"nel"`
}

type NELConfig struct {
	Enabled           bool    `yaml:"enabled"`
	MaxAgeSeconds     int     `yaml:"max_age_seconds"`
	IncludeSubdomains bool    `yaml:"include_subdomains"`
	SampleRate        float64 `yaml:"sample_rate"`
}

// WebRobotsConfig contains robots.txt settings
type WebRobotsConfig struct {
	Allow []string `yaml:"allow"`
	Deny  []string `yaml:"deny"`
}

// WebSecurityConfig contains security settings
type WebSecurityConfig struct {
	Contact       string   `yaml:"contact"`
	Policy        string   `yaml:"policy"`
	ReportURL     string   `yaml:"report_url"`
	PublishPGPKey bool     `yaml:"publish_pgp_key"`
	Keyservers    []string `yaml:"keyservers"`
}

type CORSConfig struct {
	AllowedOrigins []string `yaml:"allowed_origins"`
}

type CSRFConfig struct {
	Enabled     bool     `yaml:"enabled"`
	TokenLength int      `yaml:"token_length"`
	CookieName  string   `yaml:"cookie_name"`
	HeaderName  string   `yaml:"header_name"`
	Secure      string   `yaml:"secure"`
	ExemptPaths []string `yaml:"exempt_paths"`
}

var (
	current               *Config
	mu                    sync.RWMutex
	configPath            string
	generatedSecretMu     sync.Mutex
	generatedSecretNames  []string
	configMigrationMu     sync.RWMutex
	configMigrationState  = make(map[string]struct{})
	configMigrationLogs   = make(map[string]struct{})
	legacySecretMu        sync.Mutex
	legacyDatabaseSecrets = make(map[string]string)
)

func markConfigMigrationDegraded(reason string) {
	configMigrationMu.Lock()
	defer configMigrationMu.Unlock()
	configMigrationState[reason] = struct{}{}
}

func ResetConfigMigrationHealth() {
	configMigrationMu.Lock()
	defer configMigrationMu.Unlock()
	configMigrationState = make(map[string]struct{})
	configMigrationLogs = make(map[string]struct{})
}

func logConfigMigrationOnce(key, format string, values ...any) {
	configMigrationMu.Lock()
	if _, logged := configMigrationLogs[key]; logged {
		configMigrationMu.Unlock()
		return
	}
	configMigrationLogs[key] = struct{}{}
	configMigrationMu.Unlock()
	fmt.Fprintf(os.Stderr, format, values...)
}

func ConfigMigrationDegradedReasons() []string {
	configMigrationMu.RLock()
	defer configMigrationMu.RUnlock()
	reasons := make([]string, 0, len(configMigrationState))
	for reason := range configMigrationState {
		reasons = append(reasons, reason)
	}
	sort.Strings(reasons)
	return reasons
}

func LegacyDatabaseSecrets() map[string]string {
	legacySecretMu.Lock()
	defer legacySecretMu.Unlock()
	secrets := make(map[string]string, len(legacyDatabaseSecrets))
	for name, value := range legacyDatabaseSecrets {
		secrets[name] = value
	}
	return secrets
}

func CompleteLegacyDatabaseSecretMigration(names []string) error {
	legacySecretMu.Lock()
	defer legacySecretMu.Unlock()
	if len(names) == 0 {
		return nil
	}
	if err := removeImportedLegacyDatabaseSecrets(configPath, names); err != nil {
		return err
	}
	for _, name := range names {
		delete(legacyDatabaseSecrets, name)
	}
	return nil
}

// DefaultConfig returns the default configuration
func DefaultConfig() *Config {
	return &Config{
		CLI: CLIConfig{BinaryDownload: CLIBinaryDownloadConfig{Dir: "{data_dir}/cli"}},
		Server: ServerConfig{
			Port:       initialPort(),
			PIDFile:    true,
			APIVersion: DefaultAPIVersion,
			SSL:        SSLConfig{MinVersion: "TLS1.2", LetsEncrypt: LetsEncryptConfig{Challenge: "http-01"}},
			Database:   DatabaseConfig{Driver: "sqlite", Pool: DatabasePoolConfig{MaxOpen: 5, MaxIdle: 2, MaxLifetime: "5m", MaxIdleTime: "1m"}, Cache: LocalDatabaseCacheConfig{SyncInterval: "30s", OfflineMode: true, MaxAge: "1h"}},
			Cache:      CacheConfig{Type: "memory", Host: "localhost", Port: 6379, TLSSkipVerify: true, PoolSize: 10, MinIdle: 2, Timeout: "5s", Prefix: "gitmessages:", TTL: "1h"},
			FQDN:       "",
			Address:    initialAddress(),
			Mode:       "production",
			Debug:      DebugConfig{Pprof: true, LogQueries: true, LogCache: true, MaxBodyLogSize: "10KB", BlockProfileRate: 1, MutexProfileFraction: 1, RuntimeEndpoints: true},
			Branding: BrandingConfig{
				Title:       "Git Messages",
				Tagline:     "A curated reference for git commit message conventions.",
				Description: "Gitmessages is a full-stack Go web application serving a curated reference for git commit message conventions, with an interactive message builder, REST and GraphQL APIs, and a companion CLI.",
			},
			I18N: I18NConfig{DefaultLanguage: "en", AvailableLanguages: []string{"en", "es", "fr", "de", "it", "ar"}},
			SEO: SEOConfig{
				TitleSeparator: " - ",
				OpenGraph:      SEOOpenGraphConfig{Enabled: true, Type: "website"},
				Twitter:        SEOTwitterConfig{Enabled: true, Card: "summary_large_image"},
				Sitemap:        SitemapConfig{MaxURLs: 50000},
				Feed:           FeedConfig{MaxItems: 50},
			},
			Tokens:    TokenConfig{MaxLinked: 25, CookieMaxAge: "1y", IdlePurgeDays: 0},
			GeoIP:     GeoIPConfig{Enabled: true, DenyCountries: []string{}, AllowCountries: []string{}, Presets: map[string][]string{}},
			Scheduler: defaultSchedulerConfig(),
			Backup: BackupConfig{
				Retention:     BackupRetentionConfig{MaxBackups: 1, MaxTotalSize: "10%"},
				DiskThreshold: 90,
			},
			Restore:  RestoreConfig{MaxArchiveSize: "20GB", MaxExpandedSize: "50GB", MaxFiles: 1000000, MaxPathLength: 4096},
			Security: SecurityConfig{Reports: SecurityReportsConfig{RetentionDays: 365}, Blocklists: BlocklistsConfig{Enabled: true, ExtraSources: []BlocklistSourceConfig{}}},
			RateLimit: RateLimitConfig{
				Read:         RateLimitBucketConfig{Requests: 120, Window: 60},
				Write:        RateLimitBucketConfig{Requests: 10, Window: 60},
				Health:       RateLimitBucketConfig{Requests: 120, Window: 60},
				Strict:       RateLimitBucketConfig{Requests: 10, Window: 900},
				AuthFailures: RateLimitBucketConfig{Requests: 5, Window: 900}, GlobalBurst: 240,
			},
			Privacy:      defaultPrivacyConfig(),
			URLDetection: URLDetectionConfig{Learning: true, MinSamples: 3, SampleWindow: "5m", LogChanges: true, LiveReload: true},
			Update:       UpdateConfig{Branch: "stable", AutoInstall: false, DeferDays: 0},
			CORS:         CORSConfig{AllowedOrigins: []string{"*"}},
			CSRF:         CSRFConfig{Enabled: true, TokenLength: 32, CookieName: "csrf_token", HeaderName: "X-CSRF-Token", Secure: "auto", ExemptPaths: []string{}},
			Metrics: MetricsConfig{
				Enabled:         false,
				Root:            MetricsRootConfig{Enabled: true},
				IncludeSystem:   true,
				IncludeRuntime:  true,
				IncludeApp:      true,
				Loki:            MetricsLokiConfig{MaxEntries: 1000, MaxAge: "1h"},
				DurationBuckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
				SizeBuckets:     []float64{100, 1000, 10000, 100000, 1000000, 10000000},
			},
			Logging: LoggingConfig{
				AccessFormat: "apache",
				Level:        "",
				Defaults:     LogDefaultsConfig{Rotate: "weekly,50MB", Keep: "none"},
				Access:       LogKindConfig{Format: "apache", Rotate: "monthly"},
				Server:       LogKindConfig{Format: "text"},
				Error:        LogKindConfig{Format: "text"},
				App:          LogKindConfig{Format: "logfmt"},
				Auth:         LogKindConfig{Format: "syslog"},
				Audit:        LogKindConfig{Enabled: true, Format: "json", Rotate: "daily"},
				Security:     LogKindConfig{Format: "fail2ban"},
				Debug:        LogKindConfig{Format: "text"},
			},
			Maintenance: MaintenanceConfig{
				SelfHealing: MaintenanceSelfHealingConfig{RetryInterval: "30s", MaxAttempts: 0},
				Cleanup:     MaintenanceCleanupConfig{DiskThreshold: 90, LogRetentionDays: 7},
				Notify:      MaintenanceNotifyConfig{OnEnter: true, OnExit: true},
			},
			Tor: TorConfig{
				MaxCircuits: 32, StartupTimeout: 60, CircuitTimeout: 60, BootstrapTimeout: 180,
				SafeLogging: true, MaxStreamsPerCircuit: 100, CloseCircuitOnStreamLimit: true,
				BandwidthRate: "1 MB", BandwidthBurst: "2 MB", MaxMonthlyBandwidth: "100 GB",
				NumIntroPoints: 3, VirtualPort: 80,
			},
			I2P: I2PConfig{
				Enabled: runningInContainer(), SAMAddress: "127.0.0.1:7656", VirtualPort: 80,
				InboundLength: 3, OutboundLength: 3, InboundQuantity: 5, OutboundQuantity: 5,
				SignatureType: 7, BootstrapTimeout: 300,
			},
			Contact: ContactConfig{
				Security: ContactRecipientConfig{Email: ""},
			},
			Notifications: NotificationsConfig{
				WebUI: WebUINotificationConfig{Position: "top-right", Duration: 3, WarningDuration: 5},
				Email: EmailNotificationConfig{
					SMTP: SMTPConfig{Port: 587, TLS: "auto"},
					Events: map[string]bool{
						"startup": false, "shutdown": false, "backup_complete": false, "backup_failed": true,
						"ssl_expiring": true, "ssl_renewed": false, "ssl_renewal_failed": true, "security_alert": true,
						"scheduler_error": true, "update_available": false, "update_installed": true, "update_failed": true,
						"update_staged": true, "database_error": true,
						"maintenance_entered": true, "maintenance_exited": true, "self_healing_exhausted": true,
					},
				},
				DiskLow: DiskLowNotificationConfig{Enabled: true, ThresholdPercent: 85, Repeat: "24h"},
			},
			Pages: PagesConfig{
				Contact: ContactPageConfig{
					Enabled: true, Captcha: "simple", SuccessMessage: "Thank you for your report.",
					Antispam: ContactAntispamConfig{
						Honeypot: true, MinFillSeconds: 3, MaxAgeSeconds: 43200,
						PerIP: 5, PerEmail: 3, Global: 60, Window: "1h", MaxLinks: 10,
						RejectMarkup: true, Strikes: 3, BanHours: 24,
						ReviewMinSeconds: 2, ReviewMaxSeconds: 900, DuplicateWindowHours: 24,
					},
				},
				Help: HelpPageConfig{
					Content: "Git Messages provides a curated catalog of commit types, conventions and templates, plus random examples and a stateless message builder. Read-only catalog endpoints are public; the message builder validates and formats input without storing it.",
					MCP:     "Use `list_commit_types`, `list_conventions`, `list_templates` and `get_random_example` to browse the curated catalog. Use `build_commit_message` to validate and format a commit message. For example, ask: **Build a Conventional Commit message of type `feat`, scope `api`, and description `add message search`.** The MCP tools do not accept catalog submissions or manage tokens.",
				},
			},
		},
		Data: DataConfig{CVE: CVEConfig{Source: "https://services.nvd.nist.gov/rest/json/cves/2.0"}, Trivy: TrivyConfig{Enabled: false, Source: "ghcr.io/aquasecurity/trivy-db:2"}},
		Web: WebConfig{
			UI:      WebUIConfig{Theme: "dark", Accent: "#bd93f9"},
			Reports: WebReportsConfig{RateLimitPerMinute: 60, RateLimitPerIPBurst: 10},
			Headers: WebHeadersConfig{NEL: NELConfig{Enabled: true, MaxAgeSeconds: 2592000, IncludeSubdomains: true, SampleRate: 1}},
			Robots: WebRobotsConfig{
				Allow: []string{"/", "/api"},
				Deny:  []string{"/debug"},
			},
			Security: WebSecurityConfig{Contact: "", PublishPGPKey: true, Keyservers: []string{}},
		},
	}
}

func defaultSchedulerConfig() SchedulerConfig {
	configuration := SchedulerConfig{
		Timezone: "America/New_York", CatchUpWindow: "1h",
		Tasks: map[string]ScheduledTaskConfig{
			"ssl_renewal":        {Enabled: true, Schedule: "0 3 * * *"},
			"geoip_update":       {Enabled: true, Schedule: "0 3 * * 0"},
			"blocklist_update":   {Enabled: true, Schedule: "0 4 * * *", RetryOnFail: true, RetryDelay: "1h"},
			"security_cleanup":   {Enabled: true, Schedule: "30 3 * * *"},
			"keyserver_retry":    {Enabled: true, Schedule: "@every 15m"},
			"cve_update":         {Enabled: true, Schedule: "0 5 * * *", RetryOnFail: true, RetryDelay: "1h"},
			"update_check":       {Enabled: true, Schedule: "0 6 * * *"},
			"token_cleanup":      {Enabled: true, Schedule: "@every 15m"},
			"log_rotation":       {Enabled: true, Schedule: "0 0 * * *"},
			"backup_daily":       {Enabled: true, Schedule: "0 2 * * *"},
			"backup_hourly":      {Enabled: false, Schedule: "@hourly"},
			"disk_check":         {Enabled: true, Schedule: "@every 5m"},
			"database_check":     {Enabled: true, Schedule: "@every 1m"},
			"health_stats_flush": {Enabled: true, Schedule: "@every 30s"},
			"healthcheck_self":   {Enabled: true, Schedule: "@every 5m"},
			"tor_health":         {Enabled: true, Schedule: "@every 10m"},
			"i2p_health":         {Enabled: true, Schedule: "@every 10m"},
		},
	}
	for id, task := range configuration.Tasks {
		task.Timeout = "1h"
		configuration.Tasks[id] = task
	}
	return configuration
}

func defaultPrivacyConfig() PrivacyConfig {
	privacy := PrivacyConfig{
		Data: PrivacyDataConfig{
			Sold: false, StoredOnServer: true,
			Sharing: []PrivacySharingConfig{{Condition: "email", When: "SMTP is configured for sending contact or security-report email", Data: "Sender email address and report content"}},
		},
		Retention: PrivacyRetentionConfig{Period: "", ExportAvailable: true, DeletionAvailable: true},
		Cookies: PrivacyCookiesConfig{
			Essential:   PrivacyCookieCategory{Enabled: true, Description: "Required for the site to function. Includes the owner cookie, security tokens (CSRF) and the consent cookie itself. The theme and language preferences are not essential and require consent."},
			Preferences: PrivacyCookieCategory{Enabled: true, Description: "Remember settings such as theme, language and interface preferences after consent."},
			Analytics:   PrivacyAnalyticsCookie{PrivacyCookieCategory: PrivacyCookieCategory{Enabled: true, Description: "Help understand how visitors use the site."}, DescriptionSuffixNotSold: "Analytics data is anonymized and never sold.", DescriptionSuffixSold: "Analytics data may be shared with third parties."},
		},
		ThirdParty: PrivacyThirdPartyConfig{Services: []PrivacyThirdPartyService{}},
	}
	privacy.Consent.ShowUntilAcknowledged = true
	privacy.Consent.Message = "In accordance with the EU GDPR law this message is being displayed. We use cookies for essential site functionality and, with your consent, for preferences and analytics. Your data is stored on our servers and is never sold."
	privacy.Consent.MessageIfSold = "In accordance with the EU GDPR law this message is being displayed. We use cookies for essential site functionality and, with your consent, for preferences and analytics. Your data may be shared with or sold to third parties as described in our Privacy Policy."
	privacy.Consent.Policy.Text = "Privacy Policy"
	privacy.Consent.Policy.URL = "/server/privacy"
	privacy.Consent.Policy.Version = "1"
	privacy.Consent.Buttons.Decline = "Decline"
	privacy.Consent.Buttons.Accept = "I Agree"
	privacy.Consent.ShowPreferences = true
	privacy.Consent.PreferencesText = "Manage Preferences"
	return privacy
}

func initialPort() string {
	if port := strings.TrimSpace(os.Getenv("PORT")); validPort(port) {
		return port
	}
	if runningInContainer() {
		return "80"
	}
	for attempt := 0; attempt < 100; attempt++ {
		port := 64000 + rand.IntN(1000)
		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			continue
		}
		_ = listener.Close()
		return fmt.Sprintf("%d", port)
	}
	return "64000"
}

func initialAddress() string {
	if address := strings.TrimSpace(os.Getenv("LISTEN")); address != "" {
		return address
	}
	return "[::]"
}

func validPort(port string) bool {
	if port == "" {
		return false
	}
	parts := strings.Split(port, ",")
	if len(parts) > 2 {
		return false
	}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || len(part) > 5 {
			return false
		}
		for _, char := range part {
			if char < '0' || char > '9' {
				return false
			}
		}
		value, err := strconv.Atoi(part)
		if err != nil || value < 1 || value > 65535 {
			return false
		}
	}
	return true
}

func runningInContainer() bool {
	return paths.IsRunningInContainer()
}

// migrateYamlToYml migrates old .yaml files to .yml
func migrateYamlToYml(path string) {
	if !strings.HasSuffix(path, ".yml") {
		return
	}

	// Check if .yaml version exists
	oldPath := strings.TrimSuffix(path, ".yml") + ".yaml"
	if _, err := os.Stat(oldPath); err == nil {
		// Old .yaml file exists, check if new .yml doesn't
		if _, err := os.Stat(path); os.IsNotExist(err) {
			// Rename .yaml to .yml
			if err := os.Rename(oldPath, path); err == nil {
				fmt.Printf("Migrated config: %s -> %s\n", oldPath, path)
			}
		}
	}
}

// Load loads configuration from a YAML file
func Load(path string) (*Config, error) {
	mu.Lock()
	defer mu.Unlock()
	ResetConfigMigrationHealth()
	legacySecretMu.Lock()
	legacyDatabaseSecrets = make(map[string]string)
	legacySecretMu.Unlock()

	// Migrate old .yaml to .yml if needed
	migrateYamlToYml(path)
	_, statErr := os.Stat(path)
	firstRun := errors.Is(statErr, os.ErrNotExist)

	configPath = path
	if err := migrateLegacyDropIns(path); err != nil {
		fmt.Fprintf(os.Stderr, "warning: legacy configuration drop-ins remain active: %v\n", err)
	}
	if err := migrateLegacyConfigFiles(path); err != nil {
		fmt.Fprintf(os.Stderr, "warning: legacy configuration settings remain active: %v\n", err)
	}
	if err := migrateSecretsFromServer(path); err != nil {
		return nil, fmt.Errorf("failed to migrate server secrets: %w", err)
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		cfg := DefaultConfig()
		if err := saveConfig(cfg, path); err != nil {
			return nil, fmt.Errorf("failed to create default config: %w", err)
		}
	}
	if err := seedConnectionEnvironment(path, firstRun); err != nil {
		return nil, fmt.Errorf("seed connection configuration: %w", err)
	}
	if err := ensureGeneratedSecrets(filepath.Join(filepath.Dir(path), "secrets.yml")); err != nil {
		return nil, fmt.Errorf("failed to initialize server credentials: %w", err)
	}
	if err := encryptDNSCredentials(filepath.Join(filepath.Dir(path), "secrets.yml")); err != nil {
		return nil, fmt.Errorf("failed to secure DNS credentials: %w", err)
	}
	cfg, err := loadMergedConfig(path)
	if err != nil {
		return nil, err
	}
	if err := applySMTPEnvironment(cfg); err != nil {
		return nil, err
	}
	warnConnectionEnvironmentMismatch(cfg)
	validateSEOSettings(cfg)
	current = cfg
	return cfg, nil
}

func migrateLegacyConfigFiles(configPath string) error {
	var failures []error
	if err := migrateLegacyConfigFile(configPath); err != nil {
		failures = append(failures, fmt.Errorf("migrate server.yml: %w", err))
	}
	directory := filepath.Join(filepath.Dir(configPath), "server.d")
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return errors.Join(failures...)
	}
	if err != nil {
		return errors.Join(append(failures, fmt.Errorf("read config drop-ins: %w", err))...)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		extension := filepath.Ext(entry.Name())
		if entry.IsDir() || (extension != ".yml" && extension != ".yaml") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if err := migrateLegacyConfigFile(path); err != nil {
			failures = append(failures, fmt.Errorf("migrate %s: %w", entry.Name(), err))
		}
	}
	return errors.Join(failures...)
}

func removeImportedLegacyDatabaseSecrets(configPath string, names []string) error {
	if configPath == "" || len(names) == 0 {
		return nil
	}
	sources := []string{configPath}
	dropInDir := filepath.Join(filepath.Dir(configPath), "server.d")
	entries, err := os.ReadDir(dropInDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		ext := filepath.Ext(entry.Name())
		if entry.IsDir() || (ext != ".yml" && ext != ".yaml") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		sources = append(sources, filepath.Join(dropInDir, entry.Name()))
	}
	legacyNames := make([]string, 0, len(names))
	for _, name := range names {
		if strings.HasSuffix(name, "_previous_until") {
			legacyNames = append(legacyNames, strings.TrimSuffix(name, "_previous_until")+"_previous_expires")
		} else {
			legacyNames = append(legacyNames, name)
		}
	}
	for _, path := range sources {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var document yaml.Node
		if err := yaml.Unmarshal(data, &document); err != nil || len(document.Content) == 0 {
			if err == nil {
				err = errors.New("configuration document is empty")
			}
			return err
		}
		root := document.Content[0]
		changed := false
		for _, name := range legacyNames {
			for _, prefix := range [][]string{{"security"}, {"server", "security"}} {
				if deleteYAMLPath(root, append(append([]string(nil), prefix...), name)) {
					changed = true
				}
			}
		}
		if !changed {
			continue
		}
		if err := writePrivateAtomic(path+".bak", data); err != nil {
			return fmt.Errorf("back up imported legacy secrets from %s: %w", filepath.Base(path), err)
		}
		updated, err := yaml.Marshal(&document)
		if err != nil {
			return err
		}
		if path == configPath && bytes.HasPrefix(data, []byte(configHeader)) {
			updated = append([]byte(configHeader), updated...)
		}
		if err := writePrivateAtomic(path, updated); err != nil {
			return fmt.Errorf("remove imported legacy secrets from %s: %w", filepath.Base(path), err)
		}
	}
	return nil
}

func migrateLegacyConfigFile(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil || len(document.Content) == 0 {
		return err
	}
	root := document.Content[0]
	if !migrateLegacyConfigNode(root) {
		return nil
	}
	if err := writePrivateAtomic(path+".bak", data); err != nil {
		return fmt.Errorf("back up %s: %w", filepath.Base(path), err)
	}
	updated, err := yaml.Marshal(&document)
	if err != nil {
		return err
	}
	if err := writePrivateAtomic(path, updated); err != nil {
		return fmt.Errorf("rewrite %s: %w", filepath.Base(path), err)
	}
	return nil
}

func migrateLegacyConfigNode(root *yaml.Node) bool {
	if root == nil || root.Kind != yaml.MappingNode {
		return false
	}
	serverIndex := mappingValueIndex(root, "server")
	var server *yaml.Node
	if serverIndex >= 0 && root.Content[serverIndex+1].Kind == yaml.MappingNode {
		server = root.Content[serverIndex+1]
	}
	sectionNames := map[string]string{
		"database": "db", "cache": "cache", "ssl": "ssl", "logs": "log", "logging": "log", "metrics": "metrics", "web": "web", "cli": "cli", "email": "notify",
		"maintenance": "maintenance", "tor": "tor", "i2p": "i2p", "contact": "contact", "notifications": "notify",
		"i18n": "i18n", "security": "security", "geoip": "geoip", "scheduler": "scheduler", "schedule": "scheduler", "backup": "backup",
		"restore": "restore", "import": "import", "compliance": "compliance", "tokens": "token", "pages": "page",
		"users": "user", "orgs": "org",
		"privacy": "privacy", "tracking": "tracking", "branding": "branding", "seo": "seo", "healthz": "healthz",
		"url_detection": "url_detection", "debug": "debug", "update": "update", "trusted_proxies": "proxy",
		"rate_limit": "limit", "limits": "limit",
	}
	changed := false
	legacySections := []string{}
	for index := 0; server != nil && index+1 < len(server.Content); index += 2 {
		key := server.Content[index].Value
		if key == "cors" || key == "csrf" {
			webIndex := mappingValueIndex(root, "web")
			if webIndex < 0 {
				root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "web"}, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"})
				webIndex = len(root.Content) - 2
			}
			web := root.Content[webIndex+1]
			if web.Kind != yaml.MappingNode {
				fmt.Fprintf(os.Stderr, "warning: cannot migrate server.%s because web has a conflicting YAML type\n", key)
				continue
			}
			if mappingValueIndex(web, key) < 0 {
				web.Content = append(web.Content, server.Content[index], server.Content[index+1])
			}
			legacySections = append(legacySections, "web")
			server.Content = append(server.Content[:index], server.Content[index+2:]...)
			index -= 2
			changed = true
			continue
		}
		publicName, move := sectionNames[key]
		if key == "pidfile" {
			server.Content[index].Value = "pid"
			changed = true
			continue
		}
		if !move {
			continue
		}
		if mappingValueIndex(root, publicName) >= 0 {
			destinationIndex := mappingValueIndex(root, publicName)
			if !mergeYAMLNodes(root.Content[destinationIndex+1], server.Content[index+1]) {
				fmt.Fprintf(os.Stderr, "warning: cannot migrate server.%s because %s has a conflicting YAML type\n", key, publicName)
				continue
			}
			legacySections = append(legacySections, publicName)
			server.Content = append(server.Content[:index], server.Content[index+2:]...)
			index -= 2
			changed = true
			continue
		}
		server.Content[index].Value = publicName
		legacySections = append(legacySections, publicName)
		root.Content = append(root.Content, server.Content[index], server.Content[index+1])
		server.Content = append(server.Content[:index], server.Content[index+2:]...)
		index -= 2
		changed = true
	}
	if migrateLegacySMTPNodes(root) {
		changed = true
	}
	if migrateLegacyAliases(root) {
		changed = true
	}
	if migrateLegacyDNSProvider(root) {
		changed = true
	}
	if migrateLegacyDNSCredentialKeys(root) {
		changed = true
	}
	if migrateEncryptedLegacyDNSCredentials(root) {
		changed = true
	}
	if normalizeLegacyTailKeys(root, legacySections) {
		changed = true
	}
	if !changed {
		return false
	}
	if server != nil && len(server.Content) == 0 {
		root.Content = append(root.Content[:serverIndex], root.Content[serverIndex+2:]...)
	}
	return true
}

func migrateEncryptedLegacyDNSCredentials(root *yaml.Node) bool {
	legacyPaths := [][]string{
		{"ssl", "dns01", "credentials_encrypted"}, {"ssl", "letsencrypt", "credentials_encrypted"},
		{"server", "ssl", "dns01", "credentials_encrypted"}, {"server", "ssl", "letsencrypt", "credentials_encrypted"},
	}
	provider, providerSet := yamlValueNode(root, []string{"ssl", "letsencrypt", "dns_provider"})
	if !providerSet {
		provider, providerSet = yamlValueNode(root, []string{"server", "ssl", "letsencrypt", "dns_provider"})
	}
	keyNode, keySet := yamlValueNode(root, []string{"security", "encryption_key"})
	if !keySet {
		keyNode, keySet = yamlValueNode(root, []string{"server", "security", "encryption_key"})
	}
	changed := false
	for _, path := range legacyPaths {
		legacy, ok := yamlNodePath(root, path[:len(path)-1])
		if !ok {
			continue
		}
		index := mappingValueIndex(legacy, path[len(path)-1])
		if index < 0 {
			continue
		}
		value := legacy.Content[index+1]
		if !providerSet || strings.TrimSpace(provider.Value) == "" {
			markConfigMigrationDegraded("config_migration_failed")
			logConfigMigrationOnce("dns_credentials_provider", "error: cannot migrate server.ssl.letsencrypt.credentials_encrypted; DNS provider is unavailable\n")
			changed = true
			continue
		}
		if !keySet {
			markConfigMigrationDegraded("config_migration_failed")
			logConfigMigrationOnce("dns_credentials_key_missing", "error: cannot migrate server.ssl.letsencrypt.credentials_encrypted; security.encryption_key is unavailable\n")
			changed = true
			continue
		}
		if value.Kind != yaml.ScalarNode || !strings.HasPrefix(value.Value, "enc:v1:") {
			markConfigMigrationDegraded("config_migration_failed")
			logConfigMigrationOnce("dns_credentials_format", "error: cannot migrate server.ssl.letsencrypt.credentials_encrypted; value is not enc:v1 ciphertext\n")
			changed = true
			continue
		}
		key, err := decodeConfigEncryptionKey(keyNode.Value)
		if err != nil {
			markConfigMigrationDegraded("config_migration_failed")
			logConfigMigrationOnce("dns_credentials_key_invalid", "error: cannot migrate encrypted legacy DNS credentials; encryption key is invalid\n")
			changed = true
			continue
		}
		plain, err := openDNSCredential(key, strings.TrimPrefix(value.Value, "enc:v1:"))
		if err != nil {
			markConfigMigrationDegraded("config_migration_failed")
			logConfigMigrationOnce("dns_credentials_decrypt", "error: cannot migrate encrypted legacy DNS credentials; decryption failed\n")
			changed = true
			continue
		}
		var decoded map[string]string
		if err := json.Unmarshal([]byte(plain), &decoded); err != nil || decoded == nil {
			markConfigMigrationDegraded("config_migration_failed")
			logConfigMigrationOnce("dns_credentials_payload", "error: cannot migrate encrypted legacy DNS credentials; payload is invalid\n")
			changed = true
			continue
		}
		credentials, credentialsExist := yamlNodePath(root, []string{"ssl", "letsencrypt", "dns_credentials"})
		valid := true
		for name, secret := range decoded {
			if !regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`).MatchString(name) || secret == "" || credentialsExist && mappingValueIndex(credentials, name) >= 0 {
				valid = false
				break
			}
		}
		if !valid {
			markConfigMigrationDegraded("config_migration_failed")
			logConfigMigrationOnce("dns_credentials_collision", "error: cannot migrate encrypted legacy DNS credentials; credentials are invalid or collide\n")
			changed = true
			continue
		}
		sealedValues := make(map[string]string, len(decoded))
		for name, secret := range decoded {
			sealed, sealErr := sealDNSCredential(key, secret)
			if sealErr != nil {
				valid = false
				break
			}
			sealedValues[name] = sealed
		}
		if !valid {
			markConfigMigrationDegraded("config_migration_failed")
			logConfigMigrationOnce("dns_credentials_encrypt", "error: cannot migrate encrypted legacy DNS credentials; encryption failed\n")
			changed = true
			continue
		}
		if !credentialsExist {
			credentials = yamlNodePathOrCreate(root, []string{"ssl", "letsencrypt", "dns_credentials"})
		}
		for name, sealed := range sealedValues {
			credentials.Content = append(credentials.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: sealed})
		}
		legacy.Content = append(legacy.Content[:index], legacy.Content[index+2:]...)
		changed = true
	}
	return changed
}

func migrateLegacyDNSCredentialKeys(root *yaml.Node) bool {
	letsencrypt, ok := yamlNodePath(root, []string{"ssl", "letsencrypt"})
	if !ok || letsencrypt.Kind != yaml.MappingNode {
		return false
	}
	credentials, credentialsExist := yamlNodePath(root, []string{"ssl", "letsencrypt", "dns_credentials"})
	changed := false
	for index := 0; index+1 < len(letsencrypt.Content); index += 2 {
		name := letsencrypt.Content[index].Value
		const prefix = "dns_credentials_"
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		credentialName := strings.TrimPrefix(name, prefix)
		if credentialName == "" {
			continue
		}
		if !credentialsExist {
			credentials = yamlNodePathOrCreate(root, []string{"ssl", "letsencrypt", "dns_credentials"})
			credentialsExist = true
		}
		if mappingValueIndex(credentials, credentialName) < 0 {
			credentials.Content = append(credentials.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: credentialName}, letsencrypt.Content[index+1])
		} else {
			logConfigMigrationOnce("dns_credential_collision_"+credentialName, "warning: canonical DNS credential %s wins over its legacy flat key\n", credentialName)
		}
		letsencrypt.Content = append(letsencrypt.Content[:index], letsencrypt.Content[index+2:]...)
		index -= 2
		changed = true
	}
	return changed
}

func migrateLegacyDNSProvider(root *yaml.Node) bool {
	canonical := []string{"ssl", "letsencrypt", "dns_provider"}
	aliases := [][]string{{"ssl", "dns01", "provider"}, {"ssl", "letsencrypt", "provider"}}
	changed := false
	canonicalExists := yamlNodeExists(root, canonical)
	var first *yaml.Node
	conflict := false
	for _, alias := range aliases {
		parent, ok := yamlNodePath(root, alias[:len(alias)-1])
		if !ok {
			continue
		}
		index := mappingValueIndex(parent, alias[len(alias)-1])
		if index < 0 {
			continue
		}
		value := parent.Content[index+1]
		if first == nil {
			first = value
		} else if first.Value != value.Value {
			conflict = true
		}
	}
	footerBody := []string{"branding", "content", "footer", "body"}
	footerBodyExists := yamlNodeExists(root, footerBody)
	if moveYAMLPath(root, []string{"branding", "footer_text"}, footerBody) {
		if body, ok := yamlNodePath(root, footerBody); ok && body.Kind == yaml.ScalarNode && !footerBodyExists {
			body.Value = "<p>" + html.EscapeString(body.Value) + "</p>"
			body.Tag = "!!str"
		}
		changed = true
	}
	if !canonicalExists && conflict {
		markConfigMigrationDegraded("config_conflict")
		logConfigMigrationOnce("dns_provider_conflict", "error: conflicting legacy DNS provider aliases server.ssl.dns01.provider and server.ssl.letsencrypt.provider; preserving both keys\n")
		return true
	}
	for _, alias := range aliases {
		if !canonicalExists && first != nil {
			moveYAMLPath(root, alias, canonical)
			canonicalExists = true
		} else if deleteYAMLPath(root, alias) {
			changed = true
		}
	}
	for _, parentPath := range [][]string{{"ssl", "dns01"}, {"server", "ssl", "dns01"}} {
		if parent, ok := yamlNodePath(root, parentPath); ok && len(parent.Content) == 0 {
			deleteYAMLPath(root, parentPath)
		}
	}
	return changed || canonicalExists && first != nil
}

func normalizeLegacyTailKeys(root *yaml.Node, sections []string) bool {
	changed := false
	var visit func(*yaml.Node, []string)
	visit = func(node *yaml.Node, path []string) {
		if node == nil || node.Kind != yaml.MappingNode {
			return
		}
		for index := 0; index+1 < len(node.Content); index += 2 {
			key := node.Content[index].Value
			nextPath := append(append([]string(nil), path...), key)
			if isLegacyLanguageMapPath(nextPath) {
				continue
			}
			if len(nextPath) > 4 {
				tail := strings.Join(nextPath[3:], "_")
				parent, ok := yamlNodePath(root, nextPath[:3])
				if ok && mappingValueIndex(parent, tail) < 0 {
					parent.Content = append(parent.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: tail}, node.Content[index+1])
				}
				node.Content = append(node.Content[:index], node.Content[index+2:]...)
				index -= 2
				changed = true
				continue
			}
			visit(node.Content[index+1], nextPath)
		}
	}
	for _, section := range sections {
		if value, ok := yamlNodePath(root, []string{section}); ok {
			visit(value, []string{section})
		}
	}
	return changed
}

func isLegacyLanguageMapPath(path []string) bool {
	if len(path) < 2 {
		return false
	}
	if path[0] == "branding" && (path[1] == "tagline" || path[1] == "description") {
		return true
	}
	return len(path) >= 5 && path[0] == "branding" && path[1] == "content" && path[len(path)-2] == "body"
}

func migrateLegacyAliases(root *yaml.Node) bool {
	changed := false
	removed := [][]string{
		{"log", "include_debug"}, {"web", "llms", "enabled"}, {"privacy", "content"}, {"mcp"},
		{"limit", "enabled"}, {"limit", "requests"}, {"limit", "window"}, {"limit", "auth"},
		{"scheduler", "enabled"}, {"server", "maintenance_mode"}, {"server", "secret_key"},
		{"i18n", "auto_detect"}, {"i18n", "rtl_languages"}, {"i18n", "show_selector"}, {"i18n", "translations_dir"},
		{"geoip", "enabled"}, {"geoip", "dir"}, {"geoip", "databases"}, {"geoip", "country_mode"},
		{"db", "sqlite"}, {"db", "cache", "enabled"}, {"db", "cache", "offline_mode"}, {"metrics", "endpoint"},
		{"notify", "email_enabled"}, {"notify", "webhook_enabled"}, {"web", "permissions_policy"},
		{"web", "honor_dnt"}, {"web", "robots", "ai_bots"}, {"web", "cookie_consent", "enabled"}, {"seo", "enabled"},
		{"seo", "sitemap", "enabled"}, {"seo", "feed", "enabled"}, {"branding", "theme_color"},
		{"branding", "source_code_url"}, {"server", "admin", "path"}, {"server", "admin", "password"},
		{"server", "admin", "token"}, {"server", "admin", "username"}, {"server", "admin", "two_factor"},
		{"seo", "opengraph", "description"},
	}
	for _, path := range removed {
		if deleteYAMLPath(root, path) {
			changed = true
		}
	}
	aliases := [][2][]string{
		{{"server", "title"}, {"branding", "title"}},
		{{"server", "description"}, {"branding", "description"}},
		{{"server", "admin", "email"}, {"contact", "admin", "email"}},
		{{"server", "security_headers", "hsts"}, {"web", "hsts", "enabled"}},
		{{"server", "security_headers", "hsts_max_age"}, {"web", "hsts", "max_age_seconds"}},
		{{"security", "hsts"}, {"web", "hsts"}},
		{{"security", "csrf"}, {"web", "csrf"}},
		{{"web", "cookie_consent", "message"}, {"privacy", "consent", "message"}},
		{{"web", "cookie_consent", "policy_url"}, {"privacy", "consent", "policy_url"}},
		{{"seo", "opengraph", "image"}, {"seo", "og_image"}},
		{{"seo", "twitter", "site"}, {"seo", "twitter_handle"}},
		{{"branding", "logo_url"}, {"branding", "logo"}},
		{{"branding", "favicon_url"}, {"branding", "favicon"}},
		{{"branding", "primary_color"}, {"web", "ui", "accent"}},
		{{"web", "favicon_url"}, {"branding", "favicon"}},
		{{"web", "ui", "favicon"}, {"branding", "favicon"}},
		{{"web", "ui", "logo"}, {"branding", "logo"}},
		{{"web", "footer", "custom_html"}, {"branding", "content", "footer", "body"}},
	}
	for _, alias := range aliases {
		if moveYAMLPath(root, alias[0], alias[1]) {
			changed = true
		}
	}
	if footer, ok := yamlNodePath(root, []string{"branding", "content", "footer"}); ok && footer.Kind == yaml.MappingNode && mappingValueIndex(footer, "format") < 0 && mappingValueIndex(footer, "body") >= 0 {
		footer.Content = append(footer.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "format"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "html"})
	}
	for _, alias := range [][2][]string{
		{{"security", "headers", "clear_site_data"}, {"web", "headers", "clear_site_data"}},
		{{"security", "nel"}, {"web", "headers", "nel"}},
	} {
		if moveYAMLSubtree(root, alias[0], alias[1]) {
			changed = true
		}
	}
	if deleteYAMLPath(root, []string{"security", "headers"}) {
		changed = true
	}
	if deleteYAMLPath(root, []string{"server", "security_headers"}) {
		changed = true
	}
	footerBodyExists := yamlNodeExists(root, []string{"branding", "content", "footer", "body"})
	if moveYAMLPath(root, []string{"server", "branding", "footer_text"}, []string{"branding", "content", "footer", "body"}) {
		if footer, ok := yamlNodePath(root, []string{"branding", "content", "footer"}); ok && footer.Kind == yaml.MappingNode {
			if body, found := yamlValueNode(root, []string{"branding", "content", "footer", "body"}); found && body.Kind == yaml.ScalarNode && !footerBodyExists {
				body.Value = "<p>" + html.EscapeString(body.Value) + "</p>"
				body.Tag = "!!str"
			}
			if mappingValueIndex(footer, "format") < 0 {
				footer.Content = append(footer.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "format"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "html"})
			}
		}
		changed = true
	}
	footerBodyExists = yamlNodeExists(root, []string{"branding", "content", "footer", "body"})
	if moveYAMLPath(root, []string{"branding", "footer_text"}, []string{"branding", "content", "footer", "body"}) {
		if body, found := yamlValueNode(root, []string{"branding", "content", "footer", "body"}); found && body.Kind == yaml.ScalarNode && !footerBodyExists {
			body.Value = "<p>" + html.EscapeString(body.Value) + "</p>"
			body.Tag = "!!str"
		}
		if footer, ok := yamlNodePath(root, []string{"branding", "content", "footer"}); ok && footer.Kind == yaml.MappingNode && mappingValueIndex(footer, "format") < 0 {
			footer.Content = append(footer.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "format"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "html"})
		}
		changed = true
	}
	for _, name := range []string{"about", "privacy", "terms"} {
		if moveYAMLPath(root, []string{"page", name, "content"}, []string{"branding", "content", name, "body"}) {
			if page, ok := yamlNodePath(root, []string{"branding", "content", name}); ok && page.Kind == yaml.MappingNode && mappingValueIndex(page, "format") < 0 {
				page.Content = append(page.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "format"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "md"})
			}
			changed = true
		}
	}
	for _, alias := range [][2][]string{
		{{"seo", "default_title"}, {"branding", "title"}},
		{{"seo", "default_description"}, {"branding", "description"}},
	} {
		if moveYAMLPathIfEmpty(root, alias[0], alias[1]) {
			changed = true
		}
	}
	if server, ok := yamlNodePath(root, []string{"server"}); ok && server.Kind == yaml.MappingNode {
		if portIndex := mappingValueIndex(server, "https_port"); portIndex >= 0 {
			legacyHTTPS := server.Content[portIndex+1]
			portIndexCurrent := mappingValueIndex(server, "port")
			if legacyHTTPS.Kind == yaml.ScalarNode && portIndexCurrent >= 0 && server.Content[portIndexCurrent+1].Kind == yaml.ScalarNode {
				httpsPort, httpsErr := strconv.Atoi(legacyHTTPS.Value)
				port := server.Content[portIndexCurrent+1]
				if httpsErr == nil && httpsPort > 0 && httpsPort <= 65535 && !strings.Contains(port.Value, ",") {
					if httpPort, httpErr := strconv.Atoi(port.Value); httpErr == nil && httpPort > 0 && httpPort <= 65535 {
						port.Value = fmt.Sprintf("%s,%d", port.Value, httpsPort)
						port.Tag = "!!str"
					}
				}
			}
			server.Content = append(server.Content[:portIndex], server.Content[portIndex+2:]...)
			changed = true
		}
	}
	if loki, ok := yamlNodePath(root, []string{"metrics", "loki"}); ok && loki.Kind == yaml.MappingNode {
		if tokenIndex := mappingValueIndex(loki, "token"); tokenIndex >= 0 && loki.Content[tokenIndex+1].Kind != yaml.MappingNode {
			value := loki.Content[tokenIndex+1]
			loki.Content[tokenIndex+1] = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: "push"}, value}}
			changed = true
		}
	}
	if scheduler, ok := yamlNodePath(root, []string{"scheduler"}); ok && scheduler.Kind == yaml.MappingNode {
		if logRotationIndex := mappingValueIndex(scheduler, "log_rotation"); logRotationIndex >= 0 && scheduler.Content[logRotationIndex+1].Kind == yaml.MappingNode {
			logRotation := scheduler.Content[logRotationIndex+1]
			if mappingValueIndex(logRotation, "compress") >= 0 {
				logNode := yamlNodePathOrCreate(root, []string{"log"})
				if mappingValueIndex(logNode, "compress") < 0 && !yamlNodeExists(root, []string{"log", "audit", "compress"}) {
					moveYAMLValue(logRotation, logNode, "compress", "compress")
				} else {
					deleteYAMLPath(root, []string{"scheduler", "log_rotation", "compress"})
				}
				changed = true
			}
			if len(logRotation.Content) == 0 {
				deleteYAMLPath(root, []string{"scheduler", "log_rotation"})
			}
		}
		knownTasks := DefaultConfig().Server.Scheduler.Tasks
		allowed := map[string]struct{}{"enabled": {}, "schedule": {}, "retry_on_fail": {}, "retry_delay": {}, "timeout": {}}
		for index := 0; index+1 < len(scheduler.Content); index += 2 {
			id := scheduler.Content[index].Value
			if id == "timezone" || id == "catch_up_window" || id == "tasks" {
				continue
			}
			if _, known := knownTasks[id]; !known {
				scheduler.Content = append(scheduler.Content[:index], scheduler.Content[index+2:]...)
				index -= 2
				changed = true
				fmt.Fprintf(os.Stderr, "warning: removed unknown legacy scheduler task %s; original value remains in the configuration backup\n", id)
				continue
			}
			task := scheduler.Content[index+1]
			if task.Kind == yaml.ScalarNode {
				if task.Tag != "!!str" || strings.TrimSpace(task.Value) == "" {
					scheduler.Content = append(scheduler.Content[:index], scheduler.Content[index+2:]...)
					index -= 2
					changed = true
					fmt.Fprintf(os.Stderr, "warning: removed malformed legacy schedule for task %s; original value remains in the configuration backup\n", id)
					continue
				}
				scheduler.Content[index+1] = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: "schedule"}, task}}
				changed = true
				task = scheduler.Content[index+1]
			}
			if task.Kind != yaml.MappingNode {
				continue
			}
			for taskIndex := 0; taskIndex+1 < len(task.Content); taskIndex += 2 {
				if _, ok := allowed[task.Content[taskIndex].Value]; !ok {
					task.Content = append(task.Content[:taskIndex], task.Content[taskIndex+2:]...)
					taskIndex -= 2
					changed = true
				}
			}
		}
	}
	if db, ok := yamlNodePath(root, []string{"db"}); ok && db.Kind == yaml.MappingNode {
		if moveYAMLValue(db, db, "type", "driver") {
			changed = true
		}
		if primaryIndex := mappingValueIndex(db, "primary"); primaryIndex >= 0 && db.Content[primaryIndex+1].Kind == yaml.MappingNode {
			primary := db.Content[primaryIndex+1]
			for index := 0; index+1 < len(primary.Content); index += 2 {
				key := primary.Content[index].Value
				if mappingValueIndex(db, key) < 0 {
					db.Content = append(db.Content, primary.Content[index], primary.Content[index+1])
				}
			}
			db.Content = append(db.Content[:primaryIndex], db.Content[primaryIndex+2:]...)
			changed = true
		}
	}
	if logNode, ok := yamlNodePath(root, []string{"log"}); ok && logNode.Kind == yaml.MappingNode {
		if oldIndex := mappingValueIndex(logNode, "access_format"); oldIndex >= 0 {
			access := yamlNodePathOrCreate(logNode, []string{"access"})
			if moveYAMLValue(logNode, access, "access_format", "type") {
				changed = true
			}
		}
		for index := 0; index+1 < len(logNode.Content); index += 2 {
			value := logNode.Content[index+1]
			if value.Kind != yaml.MappingNode {
				continue
			}
			for oldKey, newKey := range map[string]string{"filename": "file", "format": "type"} {
				if moveYAMLValue(value, value, oldKey, newKey) {
					changed = true
				}
			}
		}
	}
	if migrateLegacyLogMetrics(root) {
		changed = true
	}
	return changed
}

func migrateLegacyLogMetrics(root *yaml.Node) bool {
	changed := false
	if loki, ok := yamlNodePath(root, []string{"log", "loki"}); ok && loki.Kind == yaml.MappingNode {
		for source, destination := range map[string][]string{
			"push_url": {"url"}, "tenant_id": {"tenant"}, "auth_bearer_token": {"token", "push"},
		} {
			if moveYAMLPath(root, []string{"log", "loki", source}, append([]string{"metrics", "loki"}, destination...)) {
				changed = true
			}
		}
		if len(loki.Content) == 0 {
			deleteYAMLPath(root, []string{"log", "loki"})
		}
	}
	if tokens, ok := yamlNodePath(root, []string{"metrics", "auth", "tokens"}); ok && tokens.Kind == yaml.MappingNode {
		for index := 0; index+1 < len(tokens.Content); index += 2 {
			service := tokens.Content[index].Value
			destination := []string{"metrics", service, "token"}
			if service == "loki" {
				destination = []string{"metrics", "loki", "token", "pull"}
			}
			if moveYAMLPath(root, []string{"metrics", "auth", "tokens", service}, destination) {
				changed = true
				index -= 2
			}
		}
		if len(tokens.Content) == 0 {
			deleteYAMLPath(root, []string{"metrics", "auth", "tokens"})
		}
	}
	return changed
}

func yamlNodeExists(root *yaml.Node, path []string) bool {
	if len(path) == 0 {
		return false
	}
	parent, ok := yamlNodePath(root, path[:len(path)-1])
	return ok && mappingValueIndex(parent, path[len(path)-1]) >= 0
}

func yamlValueNode(root *yaml.Node, path []string) (*yaml.Node, bool) {
	if len(path) == 0 {
		return nil, false
	}
	parent, ok := yamlNodePath(root, path[:len(path)-1])
	if !ok || parent.Kind != yaml.MappingNode {
		return nil, false
	}
	index := mappingValueIndex(parent, path[len(path)-1])
	if index < 0 {
		return nil, false
	}
	return parent.Content[index+1], true
}

func moveYAMLSubtree(root *yaml.Node, from, to []string) bool {
	sourceParent, ok := yamlNodePath(root, from[:len(from)-1])
	if !ok || sourceParent.Kind != yaml.MappingNode {
		return false
	}
	index := mappingValueIndex(sourceParent, from[len(from)-1])
	if index < 0 || sourceParent.Content[index+1].Kind != yaml.MappingNode {
		return false
	}
	source := sourceParent.Content[index+1]
	destination := yamlNodePathOrCreate(root, to[:len(to)-1])
	changed := false
	for childIndex := 0; childIndex+1 < len(source.Content); childIndex += 2 {
		key := to[len(to)-1] + "_" + source.Content[childIndex].Value
		if mappingValueIndex(destination, key) < 0 {
			destination.Content = append(destination.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, source.Content[childIndex+1])
		}
		changed = true
	}
	if changed {
		sourceParent.Content = append(sourceParent.Content[:index], sourceParent.Content[index+2:]...)
	}
	return changed
}

func moveYAMLPathIfEmpty(root *yaml.Node, from, to []string) bool {
	sourceParent, ok := yamlNodePath(root, from[:len(from)-1])
	if !ok {
		return false
	}
	sourceIndex := mappingValueIndex(sourceParent, from[len(from)-1])
	if sourceIndex < 0 {
		return false
	}
	destinationParent := yamlNodePathOrCreate(root, to[:len(to)-1])
	destinationIndex := mappingValueIndex(destinationParent, to[len(to)-1])
	if destinationIndex < 0 || destinationParent.Content[destinationIndex+1].Kind == yaml.ScalarNode && strings.TrimSpace(destinationParent.Content[destinationIndex+1].Value) == "" {
		if destinationIndex >= 0 {
			destinationParent.Content[destinationIndex+1] = sourceParent.Content[sourceIndex+1]
		} else {
			destinationParent.Content = append(destinationParent.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: to[len(to)-1]}, sourceParent.Content[sourceIndex+1])
		}
	}
	sourceParent.Content = append(sourceParent.Content[:sourceIndex], sourceParent.Content[sourceIndex+2:]...)
	return true
}

func deleteYAMLPath(root *yaml.Node, path []string) bool {
	if len(path) == 0 {
		return false
	}
	parent, ok := yamlNodePath(root, path[:len(path)-1])
	if !ok {
		return false
	}
	index := mappingValueIndex(parent, path[len(path)-1])
	if index < 0 {
		return false
	}
	parent.Content = append(parent.Content[:index], parent.Content[index+2:]...)
	for length := len(path) - 1; length > 1; length-- {
		childPath := path[:length]
		child, ok := yamlNodePath(root, childPath)
		if !ok || child.Kind != yaml.MappingNode || len(child.Content) != 0 {
			break
		}
		owner, ok := yamlNodePath(root, childPath[:len(childPath)-1])
		if !ok {
			break
		}
		childIndex := mappingValueIndex(owner, childPath[len(childPath)-1])
		if childIndex < 0 {
			break
		}
		owner.Content = append(owner.Content[:childIndex], owner.Content[childIndex+2:]...)
	}
	return true
}

func yamlNodePath(root *yaml.Node, path []string) (*yaml.Node, bool) {
	current := root
	for _, key := range path {
		index := mappingValueIndex(current, key)
		if index < 0 || current.Content[index+1].Kind != yaml.MappingNode {
			return nil, false
		}
		current = current.Content[index+1]
	}
	return current, true
}

func yamlNodePathOrCreate(root *yaml.Node, path []string) *yaml.Node {
	current := root
	for _, key := range path {
		index := mappingValueIndex(current, key)
		if index < 0 {
			current.Content = append(current.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"})
			index = len(current.Content) - 2
		}
		if current.Content[index+1].Kind != yaml.MappingNode {
			current.Content[index+1] = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		}
		current = current.Content[index+1]
	}
	return current
}

func moveYAMLPath(root *yaml.Node, from, to []string) bool {
	if len(from) == 0 || len(to) == 0 {
		return false
	}
	sourceParent, ok := yamlNodePath(root, from[:len(from)-1])
	if !ok {
		return false
	}
	sourceIndex := mappingValueIndex(sourceParent, from[len(from)-1])
	if sourceIndex < 0 {
		return false
	}
	destinationParent := yamlNodePathOrCreate(root, to[:len(to)-1])
	destinationIndex := mappingValueIndex(destinationParent, to[len(to)-1])
	if destinationIndex < 0 {
		destinationParent.Content = append(destinationParent.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: to[len(to)-1]}, sourceParent.Content[sourceIndex+1])
	} else if destinationParent.Content[destinationIndex+1].Kind == yaml.MappingNode && sourceParent.Content[sourceIndex+1].Kind == yaml.MappingNode {
		mergeYAMLNodes(destinationParent.Content[destinationIndex+1], sourceParent.Content[sourceIndex+1])
	}
	sourceParent.Content = append(sourceParent.Content[:sourceIndex], sourceParent.Content[sourceIndex+2:]...)
	return true
}

func migrateLegacySMTPNodes(root *yaml.Node) bool {
	notifyIndex := mappingValueIndex(root, "notify")
	if notifyIndex < 0 || root.Content[notifyIndex+1].Kind != yaml.MappingNode {
		return false
	}
	notify := root.Content[notifyIndex+1]
	emailIndex := mappingValueIndex(notify, "email")
	if emailIndex < 0 {
		legacyEmail := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: notify.Content}
		notify.Content = []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: "email"}, legacyEmail}
		emailIndex = 0
	}
	if notify.Content[emailIndex+1].Kind != yaml.MappingNode {
		return false
	}
	email := notify.Content[emailIndex+1]
	changed := false
	if smtpIndex := mappingValueIndex(email, "smtp"); smtpIndex >= 0 && email.Content[smtpIndex+1].Kind == yaml.MappingNode {
		smtp := email.Content[smtpIndex+1]
		for source, destination := range map[string]string{"host": "smtp_host", "port": "smtp_port", "username": "smtp_username", "password": "smtp_password", "tls": "smtp_tls"} {
			if moveYAMLValue(smtp, email, source, destination) {
				changed = true
			}
		}
		if len(smtp.Content) == 0 {
			email.Content = append(email.Content[:smtpIndex], email.Content[smtpIndex+2:]...)
		}
	}
	if fromIndex := mappingValueIndex(email, "from"); fromIndex >= 0 && email.Content[fromIndex+1].Kind == yaml.MappingNode {
		from := email.Content[fromIndex+1]
		for source, destination := range map[string]string{"name": "from_name", "email": "from_email"} {
			if moveYAMLValue(from, email, source, destination) {
				changed = true
			}
		}
		if len(from.Content) == 0 {
			email.Content = append(email.Content[:fromIndex], email.Content[fromIndex+2:]...)
		}
	}
	return changed
}

func moveYAMLValue(source, destination *yaml.Node, sourceKey, destinationKey string) bool {
	sourceIndex := mappingValueIndex(source, sourceKey)
	if sourceIndex < 0 {
		return false
	}
	if mappingValueIndex(destination, destinationKey) < 0 {
		destination.Content = append(destination.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: destinationKey}, source.Content[sourceIndex+1])
	}
	source.Content = append(source.Content[:sourceIndex], source.Content[sourceIndex+2:]...)
	return true
}

func mergeYAMLNodes(preferred, fallback *yaml.Node) bool {
	if preferred == nil || fallback == nil || preferred.Kind != yaml.MappingNode || fallback.Kind != yaml.MappingNode {
		return false
	}
	for index := 0; index+1 < len(fallback.Content); index += 2 {
		key := fallback.Content[index].Value
		preferredIndex := mappingValueIndex(preferred, key)
		if preferredIndex < 0 {
			preferred.Content = append(preferred.Content, fallback.Content[index], fallback.Content[index+1])
			continue
		}
		if preferred.Content[preferredIndex+1].Kind == yaml.MappingNode && fallback.Content[index+1].Kind == yaml.MappingNode {
			if !mergeYAMLNodes(preferred.Content[preferredIndex+1], fallback.Content[index+1]) {
				return false
			}
		}
	}
	return true
}

func mappingValueIndex(mapping *yaml.Node, key string) int {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return -1
	}
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			return index
		}
	}
	return -1
}

func validateSEOSettings(configuration *Config) {
	if configuration == nil {
		return
	}
	seo := &configuration.Server.SEO
	if len(seo.TitleSeparator) > 8 {
		seo.TitleSeparator = " - "
		fmt.Fprintln(os.Stderr, "warning: invalid configuration value for server.seo.title_separator; using the default")
	}
	if canonical := strings.TrimSpace(seo.Canonical); canonical != "" {
		parsed, err := url.Parse(canonical)
		if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			seo.Canonical = ""
			fmt.Fprintln(os.Stderr, "warning: invalid configuration value for server.seo.canonical; using the default")
		}
	}
	if seo.Twitter.Card != "summary" && seo.Twitter.Card != "summary_large_image" {
		seo.Twitter.Card = "summary_large_image"
		fmt.Fprintln(os.Stderr, "warning: invalid configuration value for server.seo.twitter.card; using the default")
	}
	reserved := map[string]struct{}{"description": {}, "keywords": {}, "author": {}, "robots": {}, "viewport": {}}
	metaTags := make(map[string]string)
	metaName := regexp.MustCompile(`^[a-z0-9:_.-]+$`)
	metaKeys := make([]string, 0, len(seo.MetaTags))
	for key := range seo.MetaTags {
		metaKeys = append(metaKeys, key)
	}
	sort.Strings(metaKeys)
	for _, key := range metaKeys {
		if len(metaTags) >= 20 {
			fmt.Fprintln(os.Stderr, "warning: server.seo.meta_tags has more than 20 entries; ignoring additional entries")
			break
		}
		value := strings.TrimSpace(seo.MetaTags[key])
		_, isReserved := reserved[key]
		if !metaName.MatchString(key) || isReserved || value == "" {
			fmt.Fprintln(os.Stderr, "warning: invalid configuration entry server.seo.meta_tags; skipping")
			continue
		}
		metaTags[key] = value
	}
	seo.MetaTags = metaTags
	verification := &seo.Verification
	patterns := map[string]*regexp.Regexp{
		"google": regexp.MustCompile(`^[A-Za-z0-9_-]{1,43}$`), "bing": regexp.MustCompile(`^[A-F0-9]{1,32}$`),
		"yandex": regexp.MustCompile(`^[a-f0-9]{1,32}$`), "baidu": regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`),
		"pinterest": regexp.MustCompile(`^[a-f0-9]{1,32}$`), "facebook": regexp.MustCompile(`^[a-z0-9]{1,64}$`),
	}
	providers := []struct {
		key   string
		value *string
	}{{"google", &verification.Google}, {"bing", &verification.Bing}, {"yandex", &verification.Yandex}, {"baidu", &verification.Baidu}, {"pinterest", &verification.Pinterest}, {"facebook", &verification.Facebook}}
	for _, provider := range providers {
		if value := strings.TrimSpace(*provider.value); value != "" && !patterns[provider.key].MatchString(value) {
			*provider.value = ""
			fmt.Fprintf(os.Stderr, "warning: invalid configuration value for server.seo.verification.%s; using the default\n", provider.key)
		}
	}
	customTags := make([]SEOCustomMetaConfig, 0, len(verification.Custom))
	customName := regexp.MustCompile(`^[A-Za-z0-9_:-]+$`)
	for _, tag := range verification.Custom {
		name, property, content := strings.TrimSpace(tag.Name), strings.TrimSpace(tag.Property), strings.TrimSpace(tag.Content)
		if content == "" || len(content) > 256 || (name == "") == (property == "") || name != "" && !customName.MatchString(name) || property != "" && !customName.MatchString(property) {
			fmt.Fprintln(os.Stderr, "warning: invalid configuration entry server.seo.verification.custom; skipping")
			continue
		}
		tag.Name, tag.Property, tag.Content = name, property, content
		customTags = append(customTags, tag)
	}
	verification.Custom = customTags
}

func loadMergedConfig(path string) (*Config, error) {
	defaults, err := configMap(DefaultConfig())
	if err != nil {
		return nil, err
	}
	merged := defaults
	base, err := readConfigMap(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "warning: ignoring invalid config file %s: %v\n", path, err)
		}
	} else {
		mergeMaps(merged, normalizeConfigMap(base))
		if err := os.Chmod(path, 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not secure config file %s: %v\n", path, err)
		}
	}
	directory := filepath.Join(filepath.Dir(path), "server.d")
	if info, err := os.Stat(directory); errors.Is(err, os.ErrNotExist) || err == nil && !info.IsDir() {
		legacyDirectory := filepath.Join(filepath.Dir(path), "yaml.d")
		if info, legacyErr := os.Stat(legacyDirectory); legacyErr == nil && info.IsDir() {
			directory = legacyDirectory
			fmt.Fprintln(os.Stderr, "warning: reading legacy yaml.d/ as server.d/ because the configuration directory is read-only")
		}
	}
	if info, err := os.Stat(directory); err == nil && info.IsDir() {
		if chmodErr := os.Chmod(directory, 0o700); chmodErr != nil {
			fmt.Fprintf(os.Stderr, "warning: could not secure config drop-in directory %s: %v\n", directory, chmodErr)
		}
		entries, err := os.ReadDir(directory)
		if err == nil {
			sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
			for _, entry := range entries {
				extension := filepath.Ext(entry.Name())
				if extension != ".yml" && extension != ".yaml" || strings.HasPrefix(entry.Name(), ".") {
					continue
				}
				file := filepath.Join(directory, entry.Name())
				resolved, resolveErr := filepath.EvalSymlinks(file)
				if resolveErr != nil {
					continue
				}
				resolved, _ = filepath.Abs(resolved)
				root, _ := filepath.Abs(directory)
				relative, relErr := filepath.Rel(root, resolved)
				if relErr != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
					fmt.Fprintf(os.Stderr, "warning: ignoring config drop-in outside server.d: %s\n", entry.Name())
					continue
				}
				info, statErr := os.Stat(resolved)
				if statErr != nil || !info.Mode().IsRegular() {
					continue
				}
				if chmodErr := os.Chmod(resolved, 0o600); chmodErr != nil {
					fmt.Fprintf(os.Stderr, "warning: ignoring insecure config drop-in %s: %v\n", entry.Name(), chmodErr)
					continue
				}
				area, readErr := readConfigMap(resolved)
				if readErr != nil {
					fmt.Fprintf(os.Stderr, "warning: ignoring invalid config drop-in %s: %v\n", entry.Name(), readErr)
					continue
				}
				mergeMaps(merged, normalizeConfigMap(area))
			}
		}
	}
	secrets := filepath.Join(filepath.Dir(path), "secrets.yml")
	if secretMap, err := readConfigMap(secrets); err == nil {
		if chmodErr := os.Chmod(secrets, 0o600); chmodErr != nil {
			fmt.Fprintf(os.Stderr, "warning: could not secure secrets file: %v\n", chmodErr)
		}
		mergeMaps(merged, normalizeConfigMap(secretMap))
	} else if !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "warning: ignoring invalid secrets file: %v\n", err)
	}
	migrateLegacyConfig(merged)
	expandEnvironmentReferences(merged)
	encoded, err := yaml.Marshal(merged)
	if err != nil {
		return nil, fmt.Errorf("encode merged configuration: %w", err)
	}
	cfg := DefaultConfig()
	decoder := yaml.NewDecoder(bytes.NewReader(encoded))
	decoder.KnownFields(true)
	if err := decoder.Decode(cfg); err != nil {
		return nil, fmt.Errorf("decode merged configuration: %w", err)
	}
	if err := validate(cfg); err != nil {
		return nil, err
	}
	if err := decryptDNSCredentials(cfg); err != nil {
		return nil, fmt.Errorf("decrypt DNS credentials: %w", err)
	}
	return cfg, nil
}

// normalizeConfigMap maps the public configuration schema to the existing runtime model.
func normalizeConfigMap(values map[string]any) map[string]any {
	if values == nil {
		return nil
	}
	root := cloneConfigMap(values)
	if legacyNode, ok := legacyConfigNode(root); ok && migrateLegacyConfigNode(legacyNode) {
		stripFailedLegacyDNSRuntimeKeys(legacyNode)
		if encoded, err := yaml.Marshal(legacyNode); err == nil {
			var normalized map[string]any
			if yaml.Unmarshal(encoded, &normalized) == nil {
				root = normalized
			}
		}
	}
	captureLegacyDatabaseSecrets(root)
	normalizeMetricsConfigMap(root)
	server := nestedMap(root, "server")
	if legacyEmail, ok := server["email"].(map[string]any); ok {
		notifications := nestedMap(server, "notifications")
		email := nestedMap(notifications, "email")
		if smtp, ok := legacyEmail["smtp"].(map[string]any); ok {
			for key, value := range smtp {
				if _, exists := email["smtp_"+key]; !exists {
					email["smtp_"+key] = value
				}
			}
		}
		for _, key := range []string{"from_name", "from_email"} {
			if value, exists := legacyEmail[key]; exists {
				if _, present := email[key]; !present {
					email[key] = value
				}
			}
		}
		delete(server, "email")
	}
	sections := map[string]string{
		"db": "database", "cache": "cache", "ssl": "ssl", "log": "logs", "metrics": "metrics",
		"maintenance": "maintenance", "tor": "tor", "i2p": "i2p", "contact": "contact", "notify": "notifications",
		"i18n": "i18n", "security": "security", "geoip": "geoip", "scheduler": "scheduler", "backup": "backup",
		"restore": "restore", "import": "import", "compliance": "compliance", "token": "tokens", "page": "pages",
		"privacy": "privacy", "tracking": "tracking", "branding": "branding", "seo": "seo", "healthz": "healthz",
		"url_detection": "url_detection", "debug": "debug", "update": "update", "proxy": "trusted_proxies",
		"limit": "rate_limit", "cli": "cli",
	}
	for publicName, runtimeName := range sections {
		value, exists := root[publicName]
		if !exists {
			continue
		}
		incoming, ok := value.(map[string]any)
		if !ok {
			continue
		}
		if publicName == "scheduler" {
			incoming = normalizeSchedulerMap(incoming)
		}
		current, _ := server[runtimeName].(map[string]any)
		if current == nil {
			current = make(map[string]any)
		}
		mergeMaps(current, incoming)
		server[runtimeName] = current
		delete(root, publicName)
	}
	if notifications, ok := server["notifications"].(map[string]any); ok {
		if email, ok := notifications["email"].(map[string]any); ok {
			smtp := nestedMap(email, "smtp")
			for publicName, runtimeName := range map[string]string{"smtp_host": "host", "smtp_port": "port", "smtp_username": "username", "smtp_password": "password", "smtp_tls": "tls"} {
				if value, exists := email[publicName]; exists {
					smtp[runtimeName] = value
					delete(email, publicName)
				}
			}
			from := nestedMap(email, "from")
			for publicName, runtimeName := range map[string]string{"from_name": "name", "from_email": "email"} {
				if value, exists := email[publicName]; exists {
					from[runtimeName] = value
					delete(email, publicName)
				}
			}
		}
	}
	web, _ := root["web"].(map[string]any)
	if web != nil {
		for publicName, runtimeName := range map[string]string{"cors": "cors", "csrf": "csrf"} {
			if value, exists := web[publicName]; exists {
				server[runtimeName] = value
				delete(web, publicName)
			}
		}
		if len(web) == 0 {
			delete(root, "web")
		} else {
			root["web"] = web
		}
	}
	if len(server) > 0 {
		if value, exists := server["pid"]; exists {
			if _, hasLegacyValue := server["pidfile"]; !hasLegacyValue {
				server["pidfile"] = value
			}
			delete(server, "pid")
		}
		root["server"] = server
	} else {
		delete(root, "server")
	}
	return root
}

func stripFailedLegacyDNSRuntimeKeys(root *yaml.Node) {
	for _, path := range [][]string{
		{"ssl", "dns01", "provider"},
		{"ssl", "letsencrypt", "provider"},
		{"ssl", "dns01", "credentials_encrypted"},
		{"ssl", "letsencrypt", "credentials_encrypted"},
	} {
		deleteYAMLPath(root, path)
	}
}

func captureLegacyDatabaseSecrets(root map[string]any) {
	securityNames := map[string]string{
		"installation_secret":                  "installation_secret",
		"installation_secret_previous":         "installation_secret_previous",
		"installation_secret_previous_expires": "installation_secret_previous_until",
		"encryption_key_previous":              "encryption_key_previous",
		"encryption_key_previous_expires":      "encryption_key_previous_until",
	}
	securityMaps := []map[string]any{}
	if security, ok := root["security"].(map[string]any); ok {
		securityMaps = append(securityMaps, security)
	}
	if server, ok := root["server"].(map[string]any); ok {
		if security, ok := server["security"].(map[string]any); ok {
			securityMaps = append(securityMaps, security)
		}
	}
	for _, source := range securityMaps {
		for oldName, name := range securityNames {
			value, exists := source[oldName]
			if !exists {
				continue
			}
			legacySecretMu.Lock()
			if _, present := legacyDatabaseSecrets[name]; !present {
				if timestamp, ok := value.(time.Time); ok {
					legacyDatabaseSecrets[name] = timestamp.UTC().Format(time.RFC3339Nano)
				} else {
					legacyDatabaseSecrets[name] = fmt.Sprint(value)
				}
			}
			legacySecretMu.Unlock()
			delete(source, oldName)
		}
	}
}

func legacyConfigNode(values map[string]any) (*yaml.Node, bool) {
	encoded, err := yaml.Marshal(values)
	if err != nil {
		return nil, false
	}
	var document yaml.Node
	if err := yaml.Unmarshal(encoded, &document); err != nil || len(document.Content) == 0 {
		return nil, false
	}
	return document.Content[0], true
}

// canonicalConfigMap maps the runtime model back to the public configuration schema.
func normalizeMetricsConfigMap(root map[string]any) {
	metrics, ok := root["metrics"].(map[string]any)
	if !ok {
		return
	}
	var tokens map[string]any
	setToken := func(service string, value any) {
		if tokens == nil {
			auth := nestedMap(metrics, "auth")
			tokens = nestedMap(auth, "tokens")
		}
		if _, exists := tokens[service]; !exists {
			tokens[service] = value
		}
	}
	for _, service := range []string{"prometheus", "grafana"} {
		serviceConfig, ok := metrics[service].(map[string]any)
		if !ok {
			continue
		}
		if value, exists := serviceConfig["token"]; exists {
			setToken(service, value)
			delete(serviceConfig, "token")
		}
		if len(serviceConfig) == 0 {
			delete(metrics, service)
		}
	}
	if loki, ok := metrics["loki"].(map[string]any); ok {
		if token, ok := loki["token"].(map[string]any); ok {
			if value, exists := token["pull"]; exists {
				setToken("loki", value)
			}
			if value, exists := token["push"]; exists {
				if _, present := loki["push_token"]; !present {
					loki["push_token"] = value
				}
			}
			delete(loki, "token")
		}
	}
}

func canonicalizeMetricsConfigMap(root map[string]any) {
	metrics, ok := root["metrics"].(map[string]any)
	if !ok {
		return
	}
	auth, _ := metrics["auth"].(map[string]any)
	tokens, _ := auth["tokens"].(map[string]any)
	for _, service := range []string{"prometheus", "grafana"} {
		if value, exists := tokens[service]; exists {
			serviceConfig := nestedMap(metrics, service)
			if _, present := serviceConfig["token"]; !present {
				serviceConfig["token"] = value
			}
			delete(tokens, service)
		}
	}
	if value, exists := tokens["loki"]; exists {
		loki := nestedMap(metrics, "loki")
		token := nestedMap(loki, "token")
		if _, present := token["pull"]; !present {
			token["pull"] = value
		}
		delete(tokens, "loki")
	}
	if loki, ok := metrics["loki"].(map[string]any); ok {
		if value, exists := loki["push_token"]; exists {
			token := nestedMap(loki, "token")
			if _, present := token["push"]; !present {
				token["push"] = value
			}
			delete(loki, "push_token")
		}
	}
	if len(tokens) == 0 {
		delete(auth, "tokens")
	}
	if len(auth) == 0 {
		delete(metrics, "auth")
	}
}

func canonicalConfigMap(values map[string]any) map[string]any {
	if values == nil {
		return nil
	}
	root := cloneConfigMap(values)
	server, _ := root["server"].(map[string]any)
	if server == nil {
		return root
	}
	sections := map[string]string{
		"database": "db", "cache": "cache", "ssl": "ssl", "logs": "log", "metrics": "metrics",
		"maintenance": "maintenance", "tor": "tor", "i2p": "i2p", "contact": "contact", "notifications": "notify",
		"i18n": "i18n", "security": "security", "geoip": "geoip", "scheduler": "scheduler", "backup": "backup",
		"restore": "restore", "import": "import", "compliance": "compliance", "tokens": "token", "pages": "page",
		"privacy": "privacy", "tracking": "tracking", "branding": "branding", "seo": "seo", "healthz": "healthz",
		"url_detection": "url_detection", "debug": "debug", "update": "update", "trusted_proxies": "proxy",
		"rate_limit": "limit", "cors": "web.cors", "csrf": "web.csrf",
	}
	for runtimeName, publicName := range sections {
		value, exists := server[runtimeName]
		if !exists {
			continue
		}
		if strings.HasPrefix(publicName, "web.") {
			web := nestedMap(root, "web")
			web[strings.TrimPrefix(publicName, "web.")] = value
		} else {
			root[publicName] = value
		}
		delete(server, runtimeName)
	}
	canonicalizeMetricsConfigMap(root)
	if notifications, ok := root["notify"].(map[string]any); ok {
		if email, ok := notifications["email"].(map[string]any); ok {
			if smtp, ok := email["smtp"].(map[string]any); ok {
				for runtimeName, publicName := range map[string]string{"host": "smtp_host", "port": "smtp_port", "username": "smtp_username", "password": "smtp_password", "tls": "smtp_tls"} {
					if value, exists := smtp[runtimeName]; exists {
						email[publicName] = value
					}
				}
				delete(email, "smtp")
			}
			if from, ok := email["from"].(map[string]any); ok {
				if value, exists := from["name"]; exists {
					email["from_name"] = value
				}
				if value, exists := from["email"]; exists {
					email["from_email"] = value
				}
				delete(email, "from")
			}
		}
	}
	if scheduler, ok := root["scheduler"].(map[string]any); ok {
		if tasks, ok := scheduler["tasks"].(map[string]any); ok {
			delete(scheduler, "tasks")
			for id, task := range tasks {
				scheduler[id] = task
			}
		}
	}
	if value, exists := server["pidfile"]; exists {
		server["pid"] = value
		delete(server, "pidfile")
	}
	if len(server) == 0 {
		delete(root, "server")
	} else {
		root["server"] = server
	}
	return root
}

func normalizeSchedulerMap(values map[string]any) map[string]any {
	root := cloneConfigMap(values)
	tasks, _ := root["tasks"].(map[string]any)
	if tasks == nil {
		tasks = make(map[string]any)
	}
	known := DefaultConfig().Server.Scheduler.Tasks
	for id := range known {
		if task, exists := root[id]; exists {
			if _, already := tasks[id]; !already {
				tasks[id] = task
			}
			delete(root, id)
		}
	}
	if len(tasks) > 0 {
		root["tasks"] = tasks
	}
	return root
}

func cloneConfigMap(values map[string]any) map[string]any {
	copy := make(map[string]any, len(values))
	for key, value := range values {
		if nested, ok := value.(map[string]any); ok {
			copy[key] = cloneConfigMap(nested)
		} else {
			copy[key] = value
		}
	}
	return copy
}

func migrateLegacyDropIns(configPath string) error {
	legacyDirectory := filepath.Join(filepath.Dir(configPath), "yaml.d")
	newDirectory := filepath.Join(filepath.Dir(configPath), "server.d")
	if _, err := os.Stat(legacyDirectory); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if info, err := os.Stat(newDirectory); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("configuration drop-in path %s is not a directory", newDirectory)
		}
		fmt.Fprintln(os.Stderr, "warning: both server.d/ and legacy yaml.d/ exist; ignoring yaml.d/")
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(legacyDirectory, newDirectory); err != nil {
		fmt.Fprintf(os.Stderr, "warning: using legacy yaml.d/ as server.d/: %v\n", err)
		return nil
	}
	return nil
}

func migrateLegacyConfig(root map[string]any) {
	web := nestedMap(root, "web")
	for legacy, destination := range map[string]string{"web-ui": "ui", "web-robots": "robots", "web-security": "security"} {
		value, ok := root[legacy].(map[string]any)
		if !ok {
			continue
		}
		if _, exists := web[destination]; !exists {
			web[destination] = value
		}
		delete(root, legacy)
	}
	if len(web) > 0 {
		root["web"] = web
	}
	server := nestedMap(root, "server")
	if legacyCLI, ok := server["cli"]; ok {
		if legacyCLIMap, ok := legacyCLI.(map[string]any); ok {
			cli := nestedMap(root, "cli")
			mergeMaps(cli, legacyCLIMap)
			root["cli"] = cli
		} else {
			root["cli"] = legacyCLI
		}
		delete(server, "cli")
	}
	if oldLogs, ok := server["logging"]; ok {
		if _, exists := server["logs"]; !exists {
			server["logs"] = oldLogs
		}
		delete(server, "logging")
	}
	if oldBranch, ok := server["update_branch"]; ok {
		update := nestedMap(server, "update")
		if _, exists := update["branch"]; !exists {
			update["branch"] = oldBranch
		}
		server["update"] = update
		delete(server, "update_branch")
	}
	if legacySecurity, ok := web["security"].(map[string]any); ok {
		if oldCORS, ok := legacySecurity["cors"]; ok {
			cors := nestedMap(server, "cors")
			if _, exists := cors["allowed_origins"]; !exists {
				switch value := oldCORS.(type) {
				case string:
					cors["allowed_origins"] = []any{value}
				case []any:
					cors["allowed_origins"] = value
				}
			}
			server["cors"] = cors
			delete(legacySecurity, "cors")
		}
	}
	if len(server) > 0 {
		root["server"] = server
	}
}

func nestedMap(root map[string]any, key string) map[string]any {
	if current, ok := root[key].(map[string]any); ok {
		return current
	}
	current := make(map[string]any)
	root[key] = current
	return current
}

func configMap(value any) (map[string]any, error) {
	data, err := yaml.Marshal(value)
	if err != nil {
		return nil, err
	}
	result := make(map[string]any)
	if err := yaml.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func readConfigMap(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	result := make(map[string]any)
	if err := yaml.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func mergeMaps(destination, source map[string]any) {
	for key, value := range source {
		if value == nil {
			delete(destination, key)
			continue
		}
		sourceMap, sourceIsMap := value.(map[string]any)
		if !sourceIsMap {
			destination[key] = value
			continue
		}
		destinationMap, destinationIsMap := destination[key].(map[string]any)
		if !destinationIsMap {
			destinationMap = make(map[string]any)
			destination[key] = destinationMap
		}
		mergeMaps(destinationMap, sourceMap)
	}
}

// Get returns the current configuration
func Get() *Config {
	mu.RLock()
	defer mu.RUnlock()
	if current == nil {
		return DefaultConfig()
	}
	return current
}

// ConfigDirectory returns the directory containing the loaded server config.
func ConfigDirectory() string {
	mu.RLock()
	defer mu.RUnlock()
	if configPath == "" {
		return ""
	}
	return filepath.Dir(configPath)
}

// Save saves the current configuration to file
func Save() error {
	mu.Lock()
	defer mu.Unlock()
	if current == nil || configPath == "" {
		return fmt.Errorf("no configuration loaded")
	}
	return saveSettings(configPath, map[string]any{"server": map[string]any{"mode": current.Server.Mode}})
}

func SaveUpdate() error {
	mu.RLock()
	defer mu.RUnlock()
	if current == nil || configPath == "" {
		return fmt.Errorf("no configuration loaded")
	}
	return saveSettings(configPath, map[string]any{"update": map[string]any{"branch": current.Server.Update.Branch}})
}

// SaveWebSecurity persists the web security area without rewriting unrelated configuration.
func SaveWebSecurity() error {
	mu.RLock()
	defer mu.RUnlock()
	if current == nil || configPath == "" {
		return fmt.Errorf("no configuration loaded")
	}
	settings, err := configMap(current.Web.Security)
	if err != nil {
		return fmt.Errorf("encode web security settings: %w", err)
	}
	return saveSettings(configPath, map[string]any{"web": map[string]any{"security": settings}})
}

// SaveEncryptionKey persists a rotated encryption key and version in secrets.yml.
func SaveEncryptionKey(value string) error {
	mu.Lock()
	defer mu.Unlock()
	if current == nil || configPath == "" || strings.TrimSpace(value) == "" {
		return fmt.Errorf("loaded configuration and encryption key are required")
	}
	secretPath := filepath.Join(filepath.Dir(configPath), "secrets.yml")
	secrets, err := readConfigMap(secretPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read secrets configuration: %w", err)
	}
	if secrets == nil {
		secrets = make(map[string]any)
	}
	secrets = normalizeConfigMap(secrets)
	oldKey, err := decodeConfigEncryptionKey(current.Server.Security.EncryptionKey)
	if err != nil {
		return fmt.Errorf("decode current encryption key: %w", err)
	}
	newKey, err := decodeConfigEncryptionKey(value)
	if err != nil {
		return fmt.Errorf("decode replacement encryption key: %w", err)
	}
	if err := reencryptDNSCredentialsMap(secrets, oldKey, newKey); err != nil {
		return fmt.Errorf("re-encrypt DNS credentials: %w", err)
	}
	version := current.Server.Security.EncryptionKeyVersion + 1
	putConfigPath(secrets, []string{"server", "security", "encryption_key"}, value)
	putConfigPath(secrets, []string{"server", "security", "encryption_key_version"}, version)
	encoded, err := yaml.Marshal(canonicalConfigMap(secrets))
	if err != nil {
		return fmt.Errorf("encode secrets configuration: %w", err)
	}
	if err := writePrivateAtomic(secretPath, encoded); err != nil {
		return fmt.Errorf("persist encryption key: %w", err)
	}
	current.Server.Security.EncryptionKey = value
	current.Server.Security.EncryptionKeyVersion = version
	return nil
}

func reencryptDNSCredentialsMap(secrets map[string]any, oldKey, newKey []byte) error {
	value, ok := getConfigPath(secrets, []string{"server", "ssl", "letsencrypt", "dns_credentials"})
	if !ok {
		return nil
	}
	credentials, ok := value.(map[string]any)
	if !ok {
		return errors.New("server.ssl.letsencrypt.dns_credentials must be a flat mapping")
	}
	for name, value := range credentials {
		credential, ok := value.(string)
		if !ok {
			return fmt.Errorf("DNS credential %s must be a string", name)
		}
		plain := credential
		if strings.HasPrefix(credential, "enc:v1:") {
			var err error
			plain, err = openDNSCredential(oldKey, strings.TrimPrefix(credential, "enc:v1:"))
			if err != nil {
				return fmt.Errorf("decrypt DNS credential %s", name)
			}
		}
		sealed, err := sealDNSCredential(newKey, plain)
		if err != nil {
			return fmt.Errorf("encrypt DNS credential %s: %w", name, err)
		}
		credentials[name] = sealed
	}
	putConfigPath(secrets, []string{"server", "ssl", "letsencrypt", "dns_credentials"}, credentials)
	return nil
}

// SaveSMTPDetection persists a detected relay in the notifications area.
func SaveSMTPDetection(host string, port int) error {
	mu.Lock()
	defer mu.Unlock()
	if current == nil || configPath == "" || strings.TrimSpace(host) == "" || port < 1 || port > 65535 {
		return errors.New("valid SMTP detection and loaded configuration are required")
	}
	values := map[string]any{"notify": map[string]any{"email": map[string]any{"enabled": true, "smtp_host": host, "smtp_port": port}}}
	if err := saveSettings(configPath, values); err != nil {
		return err
	}
	current.Server.Notifications.Email.SMTP.Host = host
	current.Server.Notifications.Email.SMTP.Port = port
	current.Server.Notifications.Email.Enabled = true
	return nil
}

// saveConfig writes configuration to a YAML file
func saveConfig(cfg *Config, path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	content := generateConfigYAML(cfg)
	file, err := os.CreateTemp(dir, ".server.yml-*")
	if err != nil {
		return fmt.Errorf("failed to create temporary config file: %w", err)
	}
	tmpPath := file.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to secure temporary config file: %w", err)
	}
	if _, err := file.WriteString(content); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to write config file: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to sync config file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close config file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("failed to replace config file: %w", err)
	}

	return nil
}

// generateConfigYAML generates YAML content with comments
func generateConfigYAML(cfg *Config) string {
	server := map[string]any{"port": cfg.Server.Port, "address": cfg.Server.Address, "fqdn": cfg.Server.FQDN, "mode": cfg.Server.Mode, "daemonize": cfg.Server.Daemonize, "pidfile": cfg.Server.PIDFile, "ssl": cfg.Server.SSL, "database": cfg.Server.Database, "cache": cfg.Server.Cache, "baseurl": cfg.Server.BaseURL, "trusted_proxies": cfg.Server.TrustedProxies, "rate_limit": cfg.Server.RateLimit, "url_detection": cfg.Server.URLDetection}
	data, err := yaml.Marshal(canonicalConfigMap(map[string]any{"server": server}))
	if err != nil {
		return "# Git Messages Server Configuration\n"
	}
	return "# Base configuration. Files in server.d/ override it, credentials are in secrets.yml; see docs/configuration.md.\n" + string(data)
}

func saveSettings(configFile string, values map[string]any) error {
	paths := []string{configFile}
	areaDir := filepath.Join(filepath.Dir(configFile), "server.d")
	entries, err := os.ReadDir(areaDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read configuration drop-ins: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		ext := filepath.Ext(entry.Name())
		if entry.IsDir() || (ext != ".yml" && ext != ".yaml") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		candidate := filepath.Join(areaDir, entry.Name())
		info, err := os.Lstat(candidate)
		if err == nil && info.Mode().IsRegular() {
			paths = append(paths, candidate)
		}
	}
	updates := make(map[string]map[string]any)
	collectSettingUpdates(values, nil, configFile, paths, updates)
	for path, patch := range updates {
		if err := updateConfigFile(path, patch); err != nil {
			return fmt.Errorf("update configuration file %s: %w", path, err)
		}
	}
	return nil
}

func collectSettingUpdates(values map[string]any, prefix []string, fallback string, paths []string, updates map[string]map[string]any) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		path := append(append([]string(nil), prefix...), key)
		if child, ok := values[key].(map[string]any); ok {
			collectSettingUpdates(child, path, fallback, paths, updates)
			continue
		}
		destination := fallback
		for _, candidate := range paths {
			fileValues, err := readConfigMap(candidate)
			if err != nil {
				continue
			}
			if value, found := getConfigPath(canonicalConfigMap(normalizeConfigMap(fileValues)), path); found && usableConfigSource(path, value) {
				destination = candidate
			}
		}
		if updates[destination] == nil {
			updates[destination] = make(map[string]any)
		}
		putConfigPath(updates[destination], path, values[key])
	}
}

func usableConfigSource(path []string, value any) bool {
	if value == nil {
		return false
	}
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			switch strings.Join(path, ".") {
			case "server.baseurl", "db.url", "cache.url", "log.level", "web.cors", "web.security.contact":
				return true
			default:
				return false
			}
		}
		key := strings.Join(path, ".")
		switch key {
		case "server.mode":
			return typed == "production" || typed == "development" || typed == "debug"
		case "update.branch":
			return typed == "stable" || typed == "beta" || typed == "devel"
		}
	case []any:
		return len(typed) > 0
	case map[string]any:
		return len(typed) > 0
	}
	return true
}

func updateConfigFile(path string, values map[string]any) error {
	var document yaml.Node
	data, err := os.ReadFile(path)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil {
		if err := yaml.Unmarshal(data, &document); err != nil {
			return err
		}
	}
	if len(document.Content) == 0 {
		document.Content = []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}
	}
	if document.Content[0].Kind != yaml.MappingNode {
		return errors.New("configuration root must be a mapping")
	}
	patchYAMLNode(document.Content[0], values)
	encoded, err := yaml.Marshal(&document)
	if err != nil {
		return err
	}
	if path == configPath && missing {
		encoded = append([]byte(configHeader), encoded...)
	}
	return writePrivateAtomic(path, encoded)
}

func patchYAMLNode(node *yaml.Node, values map[string]any) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := values[key]
		index := mappingValueIndex(node, key)
		if child, ok := value.(map[string]any); ok {
			if index < 0 {
				node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"})
				index = len(node.Content) - 2
			}
			if node.Content[index+1].Kind != yaml.MappingNode {
				node.Content[index+1] = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			}
			patchYAMLNode(node.Content[index+1], child)
			continue
		}
		encoded, err := yaml.Marshal(value)
		if err != nil {
			continue
		}
		var replacement yaml.Node
		if yaml.Unmarshal(encoded, &replacement) != nil || len(replacement.Content) == 0 {
			continue
		}
		if index < 0 {
			node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, replacement.Content[0])
		} else {
			replacement.Content[0].HeadComment = node.Content[index+1].HeadComment
			replacement.Content[0].LineComment = node.Content[index+1].LineComment
			replacement.Content[0].FootComment = node.Content[index+1].FootComment
			node.Content[index+1] = replacement.Content[0]
		}
	}
}

func writePrivateAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

func ensureGeneratedSecrets(path string) error {
	secrets, err := readConfigMap(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read secrets file: %w", err)
	}
	if secrets == nil {
		secrets = make(map[string]any)
	}
	secrets = normalizeConfigMap(secrets)
	changed := false
	var generated []string
	contactSettings, err := readWebhookSettings(configPath)
	if err != nil {
		return fmt.Errorf("read webhook settings: %w", err)
	}
	for role, transports := range contactSettings {
		for transport, endpoint := range transports {
			if strings.TrimSpace(endpoint) == "" {
				continue
			}
			secretPath := []string{"server", "contact", role, "webhooks", transport + "_secret"}
			if value, exists := getConfigPath(secrets, secretPath); exists && strings.TrimSpace(fmt.Sprint(value)) != "" {
				continue
			}
			raw := make([]byte, 32)
			if _, err := cryptorand.Read(raw); err != nil {
				return fmt.Errorf("generate %s webhook secret: %w", role+"."+transport, err)
			}
			putConfigPath(secrets, secretPath, base64.RawURLEncoding.EncodeToString(raw))
			changed = true
			generated = append(generated, strings.Join(secretPath, "."))
		}
	}
	operator, ok := getConfigPath(secrets, []string{"server", "token"})
	if !ok || strings.TrimSpace(fmt.Sprint(operator)) == "" {
		token, err := generatedToken("adm_")
		if err != nil {
			return fmt.Errorf("generate operator token: %w", err)
		}
		putConfigPath(secrets, []string{"server", "token"}, token)
		changed = true
		generated = append(generated, "server.token")
		fmt.Fprintln(os.Stderr, "Operator token generated and stored in secrets configuration.")
	}
	encryptionKey, ok := getConfigPath(secrets, []string{"server", "security", "encryption_key"})
	if !ok || strings.TrimSpace(fmt.Sprint(encryptionKey)) == "" {
		raw := make([]byte, 32)
		if _, err := cryptorand.Read(raw); err != nil {
			return fmt.Errorf("generate encryption key: %w", err)
		}
		putConfigPath(secrets, []string{"server", "security", "encryption_key"}, base64.RawURLEncoding.EncodeToString(raw))
		putConfigPath(secrets, []string{"server", "security", "encryption_key_version"}, 1)
		changed = true
		generated = append(generated, "server.security.encryption_key")
	} else if version, ok := getConfigPath(secrets, []string{"server", "security", "encryption_key_version"}); !ok || strings.TrimSpace(fmt.Sprint(version)) == "" {
		putConfigPath(secrets, []string{"server", "security", "encryption_key_version"}, 1)
		changed = true
	}
	for _, service := range []string{"prometheus", "grafana", "loki"} {
		value, ok := getConfigPath(secrets, []string{"server", "metrics", "auth", "tokens", service})
		if ok && strings.TrimSpace(fmt.Sprint(value)) != "" {
			continue
		}
		token, err := generatedToken("mtr_")
		if err != nil {
			return fmt.Errorf("generate %s token: %w", service, err)
		}
		putConfigPath(secrets, []string{"server", "metrics", "auth", "tokens", service}, token)
		changed = true
		generated = append(generated, "server.metrics.auth.tokens."+service)
	}
	if !changed {
		return nil
	}
	encoded, err := yaml.Marshal(canonicalConfigMap(secrets))
	if err != nil {
		return fmt.Errorf("encode secrets file: %w", err)
	}
	if err := writePrivateAtomic(path, encoded); err != nil {
		return err
	}
	generatedSecretMu.Lock()
	generatedSecretNames = append(generatedSecretNames, generated...)
	generatedSecretMu.Unlock()
	return nil
}

func readWebhookSettings(path string) (map[string]map[string]string, error) {
	root := make(map[string]any)
	for _, candidate := range []string{path, filepath.Join(filepath.Dir(path), "server.d", "contact.yml")} {
		values, err := readConfigMap(candidate)
		if err != nil {
			continue
		}
		mergeMaps(root, normalizeConfigMap(values))
	}
	server := nestedMap(root, "server")
	contact := nestedMap(server, "contact")
	result := make(map[string]map[string]string)
	for _, role := range []string{"admin", "security", "abuse", "general"} {
		roleConfig := nestedMap(contact, role)
		webhooks := nestedMap(roleConfig, "webhooks")
		if len(webhooks) == 0 {
			continue
		}
		result[role] = make(map[string]string)
		for transport, value := range webhooks {
			if strings.HasSuffix(transport, "_secret") {
				continue
			}
			if endpoint, ok := value.(string); ok {
				result[role][transport] = endpoint
			}
		}
	}
	return result, nil
}

func encryptDNSCredentials(path string) error {
	secrets, err := readConfigMap(path)
	if err != nil {
		return fmt.Errorf("read secrets file: %w", err)
	}
	secrets = normalizeConfigMap(secrets)
	changed, err := encryptDNSCredentialMap(secrets)
	if err != nil || !changed {
		return err
	}
	encoded, err := yaml.Marshal(canonicalConfigMap(secrets))
	if err != nil {
		return fmt.Errorf("encode secrets file: %w", err)
	}
	return writePrivateAtomic(path, encoded)
}

func encryptDNSCredentialMap(secrets map[string]any) (bool, error) {
	credentialsValue, ok := getConfigPath(secrets, []string{"server", "ssl", "letsencrypt", "dns_credentials"})
	if !ok {
		return false, nil
	}
	credentials, ok := credentialsValue.(map[string]any)
	if !ok {
		return false, errors.New("server.ssl.letsencrypt.dns_credentials must be a flat mapping")
	}
	keyValue, ok := getConfigPath(secrets, []string{"server", "security", "encryption_key"})
	if !ok {
		hasPlaintext := false
		hasEncrypted := false
		for _, value := range credentials {
			text, isString := value.(string)
			if isString && text != "" && !strings.HasPrefix(text, "enc:v1:") {
				hasPlaintext = true
				break
			}
			if isString && strings.HasPrefix(text, "enc:v1:") {
				hasEncrypted = true
			}
		}
		if !hasPlaintext {
			if !hasEncrypted {
				return false, nil
			}
			return false, errors.New("server.security.encryption_key is required for encrypted DNS credentials")
		}
		key := make([]byte, 32)
		if _, err := cryptorand.Read(key); err != nil {
			return false, fmt.Errorf("generate encryption key: %w", err)
		}
		keyValue = base64.RawURLEncoding.EncodeToString(key)
		putConfigPath(secrets, []string{"server", "security", "encryption_key"}, keyValue)
		putConfigPath(secrets, []string{"server", "security", "encryption_key_version"}, 1)
		generatedSecretMu.Lock()
		generatedSecretNames = append(generatedSecretNames, "server.security.encryption_key")
		generatedSecretMu.Unlock()
	}
	key, err := decodeConfigEncryptionKey(fmt.Sprint(keyValue))
	if err != nil {
		return false, err
	}
	changed := false
	for name, value := range credentials {
		plain, ok := value.(string)
		if !ok || strings.HasPrefix(plain, "enc:v1:") {
			continue
		}
		sealed, err := sealDNSCredential(key, plain)
		if err != nil {
			return false, fmt.Errorf("encrypt DNS credential %s: %w", name, err)
		}
		credentials[name] = sealed
		changed = true
	}
	if !changed {
		return false, nil
	}
	putConfigPath(secrets, []string{"server", "ssl", "letsencrypt", "dns_credentials"}, credentials)
	return true, nil
}

func decryptDNSCredentials(configuration *Config) error {
	if configuration == nil {
		return nil
	}
	var key []byte
	for name, value := range configuration.Server.SSL.LetsEncrypt.DNSCredentials {
		if !strings.HasPrefix(value, "enc:v1:") {
			continue
		}
		if key == nil {
			var err error
			key, err = decodeConfigEncryptionKey(configuration.Server.Security.EncryptionKey)
			if err != nil {
				return err
			}
		}
		plain, err := openDNSCredential(key, strings.TrimPrefix(value, "enc:v1:"))
		if err != nil {
			return fmt.Errorf("invalid encrypted DNS credential %s", name)
		}
		configuration.Server.SSL.LetsEncrypt.DNSCredentials[name] = plain
	}
	return nil
}

func decodeConfigEncryptionKey(value string) ([]byte, error) {
	key, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(value))
	if err != nil {
		key, err = base64.StdEncoding.DecodeString(strings.TrimSpace(value))
	}
	if err != nil || len(key) != 32 {
		return nil, errors.New("server.security.encryption_key must contain 32 encoded bytes")
	}
	return key, nil
}

func sealDNSCredential(key []byte, value string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := cryptorand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(value), nil)
	return "enc:v1:" + base64.RawURLEncoding.EncodeToString(sealed), nil
}

func openDNSCredential(key []byte, value string) (string, error) {
	sealed, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(sealed) < gcm.NonceSize() {
		return "", errors.New("invalid DNS credential ciphertext")
	}
	plain, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
	return string(plain), err
}

// ConsumeGeneratedSecrets returns names created since the previous call; secret values are never returned.
func ConsumeGeneratedSecrets() []string {
	generatedSecretMu.Lock()
	defer generatedSecretMu.Unlock()
	names := append([]string(nil), generatedSecretNames...)
	generatedSecretNames = nil
	return names
}

func generatedToken(prefix string) (string, error) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	var token strings.Builder
	token.WriteString(prefix)
	for token.Len() < len(prefix)+32 {
		var value [1]byte
		if _, err := cryptorand.Read(value[:]); err != nil {
			return "", err
		}
		if value[0] < 248 {
			token.WriteByte(alphabet[int(value[0])%len(alphabet)])
		}
	}
	return token.String(), nil
}

func migrateSecretsFromServer(configPath string) error {
	type sourceFile struct {
		path    string
		values  map[string]any
		header  bool
		changed bool
	}
	sources := []sourceFile{}
	original, err := readConfigMap(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || original == nil {
		return nil
	}
	original = normalizeConfigMap(original)
	sources = append(sources, sourceFile{path: configPath, values: original, header: true})
	areaDir := filepath.Join(filepath.Dir(configPath), "server.d")
	if entries, readErr := os.ReadDir(areaDir); readErr == nil {
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, entry := range entries {
			ext := filepath.Ext(entry.Name())
			if entry.IsDir() || (ext != ".yml" && ext != ".yaml") || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			path := filepath.Join(areaDir, entry.Name())
			info, statErr := os.Lstat(path)
			if statErr != nil || !info.Mode().IsRegular() {
				continue
			}
			values, readErr := readConfigMap(path)
			if readErr == nil && values != nil {
				sources = append(sources, sourceFile{path: path, values: normalizeConfigMap(values)})
			}
		}
	}
	secrets := make(map[string]any)
	secretPaths := [][]string{
		{"server", "token"},
		{"server", "security", "encryption_key"},
		{"server", "security", "encryption_key_version"},
		{"server", "cache", "password"},
		{"server", "database", "token"},
		{"server", "notifications", "email", "smtp", "password"},
		{"server", "pages", "contact", "captcha_secret_key"},
		{"server", "ssl", "letsencrypt", "dns_credentials"},
		{"server", "backup", "encryption_password"},
		{"server", "metrics", "auth", "tokens"},
		{"server", "metrics", "loki", "push_token"},
		{"server", "metrics", "loki", "username"},
		{"server", "metrics", "loki", "password"},
		{"server", "contact", "admin", "webhooks"},
		{"server", "contact", "security", "webhooks"},
		{"server", "contact", "abuse", "webhooks"},
		{"server", "contact", "general", "webhooks"},
		{"data", "cve", "api_key"},
	}
	changed := false
	for i := range sources {
		for _, keyPath := range secretPaths {
			if value, ok := takeConfigPath(sources[i].values, keyPath); ok {
				putConfigPath(secrets, keyPath, value)
				sources[i].changed = true
				changed = true
			}
		}
		for _, keyPath := range connectionURLSecretPaths {
			if value, ok := getConfigPath(sources[i].values, keyPath); ok && connectionURLHasCredentials(fmt.Sprint(value)) {
				if value, ok := takeConfigPath(sources[i].values, keyPath); ok {
					putConfigPath(secrets, keyPath, value)
					sources[i].changed = true
					changed = true
				}
			}
		}
	}
	if !changed {
		return nil
	}
	secretPath := filepath.Join(filepath.Dir(configPath), "secrets.yml")
	existing, err := readConfigMap(secretPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if existing == nil {
		existing = make(map[string]any)
	}
	existing = normalizeConfigMap(existing)
	mergeMapsPreferExisting(existing, secrets)
	if _, err := encryptDNSCredentialMap(existing); err != nil {
		return fmt.Errorf("encrypt migrated DNS credentials: %w", err)
	}
	encodedSecrets, err := yaml.Marshal(canonicalConfigMap(existing))
	if err != nil {
		return err
	}
	for _, source := range sources {
		if !source.changed {
			continue
		}
		if originalBytes, readErr := os.ReadFile(source.path); readErr == nil {
			if err := writePrivateAtomic(source.path+".bak", originalBytes); err != nil {
				return err
			}
		}
	}
	if err := writePrivateAtomic(secretPath, encodedSecrets); err != nil {
		return err
	}
	for _, source := range sources {
		if !source.changed {
			continue
		}
		encodedConfig, err := yaml.Marshal(canonicalConfigMap(source.values))
		if err != nil {
			return err
		}
		if source.header {
			err = writePrivateAtomic(source.path, []byte(configHeader+string(encodedConfig)))
		} else {
			err = writePrivateAtomic(source.path, encodedConfig)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func takeConfigPath(root map[string]any, path []string) (any, bool) {
	if len(path) == 0 {
		return nil, false
	}
	if len(path) == 1 {
		value, exists := root[path[0]]
		delete(root, path[0])
		return value, exists
	}
	current, ok := root[path[0]].(map[string]any)
	if !ok {
		return nil, false
	}
	value, exists := takeConfigPath(current, path[1:])
	if len(current) == 0 {
		delete(root, path[0])
	}
	return value, exists
}

func getConfigPath(root map[string]any, path []string) (any, bool) {
	current := root
	for _, key := range path[:len(path)-1] {
		next, ok := current[key].(map[string]any)
		if !ok {
			return nil, false
		}
		current = next
	}
	value, ok := current[path[len(path)-1]]
	return value, ok
}

func putConfigPath(root map[string]any, path []string, value any) {
	if len(path) == 0 {
		return
	}
	if len(path) == 1 {
		root[path[0]] = value
		return
	}
	child, ok := root[path[0]].(map[string]any)
	if !ok {
		child = make(map[string]any)
		root[path[0]] = child
	}
	putConfigPath(child, path[1:], value)
}

func mergeMapsPreferExisting(existing, incoming map[string]any) {
	for key, value := range incoming {
		old, found := existing[key]
		oldMap, oldIsMap := old.(map[string]any)
		newMap, newIsMap := value.(map[string]any)
		if found && oldIsMap && newIsMap {
			mergeMapsPreferExisting(oldMap, newMap)
			continue
		}
		if !found {
			existing[key] = value
		}
	}
}

const configHeader = "# Base configuration. Files in server.d/ override it, credentials are in secrets.yml; see docs/configuration.md.\n"

func rateLimitDefaultBucket(settings RateLimitConfig, name string) *RateLimitBucketConfig {
	switch name {
	case "read":
		return &settings.Read
	case "write":
		return &settings.Write
	case "health":
		return &settings.Health
	case "strict":
		return &settings.Strict
	default:
		return &settings.AuthFailures
	}
}

func validate(cfg *Config) error {
	defaults := DefaultConfig()
	for name, bucket := range map[string]*RateLimitBucketConfig{
		"read":          &cfg.Server.RateLimit.Read,
		"write":         &cfg.Server.RateLimit.Write,
		"health":        &cfg.Server.RateLimit.Health,
		"strict":        &cfg.Server.RateLimit.Strict,
		"auth_failures": &cfg.Server.RateLimit.AuthFailures,
	} {
		if bucket.Requests <= 0 {
			warnInvalid("server.rate_limit." + name + ".requests")
			*bucket = *rateLimitDefaultBucket(defaults.Server.RateLimit, name)
		}
		if bucket.Window < 1 || bucket.Window > 86400 {
			warnInvalid("server.rate_limit." + name + ".window")
			bucket.Window = rateLimitDefaultBucket(defaults.Server.RateLimit, name).Window
		}
	}
	if cfg.Server.RateLimit.GlobalBurst <= 0 {
		warnInvalid("server.rate_limit.global_burst")
		cfg.Server.RateLimit.GlobalBurst = defaults.Server.RateLimit.GlobalBurst
	}
	if cfg.Web.Reports.RateLimitPerMinute <= 0 {
		cfg.Web.Reports.RateLimitPerMinute = defaults.Web.Reports.RateLimitPerMinute
	}
	if cfg.Web.Reports.RateLimitPerIPBurst <= 0 {
		cfg.Web.Reports.RateLimitPerIPBurst = defaults.Web.Reports.RateLimitPerIPBurst
	}
	if cfg.Web.Headers.NEL.MaxAgeSeconds <= 0 {
		cfg.Web.Headers.NEL.MaxAgeSeconds = defaults.Web.Headers.NEL.MaxAgeSeconds
	}
	if cfg.Web.Headers.NEL.SampleRate < 0 || cfg.Web.Headers.NEL.SampleRate > 1 {
		cfg.Web.Headers.NEL.SampleRate = defaults.Web.Headers.NEL.SampleRate
	}
	if cfg.Server.CSRF.TokenLength < 16 || cfg.Server.CSRF.TokenLength > 128 {
		warnInvalid("server.csrf.token_length")
		cfg.Server.CSRF.TokenLength = defaults.Server.CSRF.TokenLength
	}
	if cfg.Server.CSRF.CookieName == "" || strings.ContainsAny(cfg.Server.CSRF.CookieName, " ;,=\r\n\t") {
		warnInvalid("server.csrf.cookie_name")
		cfg.Server.CSRF.CookieName = defaults.Server.CSRF.CookieName
	}
	if cfg.Server.CSRF.HeaderName == "" || strings.ContainsAny(cfg.Server.CSRF.HeaderName, " :\r\n\t") {
		warnInvalid("server.csrf.header_name")
		cfg.Server.CSRF.HeaderName = defaults.Server.CSRF.HeaderName
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Server.CSRF.Secure)) {
	case "auto", "true", "false":
		cfg.Server.CSRF.Secure = strings.ToLower(strings.TrimSpace(cfg.Server.CSRF.Secure))
	default:
		warnInvalid("server.csrf.secure")
		cfg.Server.CSRF.Secure = defaults.Server.CSRF.Secure
	}
	if !validAPIVersion(cfg.Server.APIVersion) {
		warnInvalid("server.api_version")
		cfg.Server.APIVersion = defaults.Server.APIVersion
	}
	if !validPort(cfg.Server.Port) {
		warnInvalid("server.port")
		cfg.Server.Port = defaults.Server.Port
	}
	if cfg.Server.SSL.MinVersion == "" {
		cfg.Server.SSL.MinVersion = defaults.Server.SSL.MinVersion
	}
	if cfg.Server.SSL.MinVersion != "TLS1.2" && cfg.Server.SSL.MinVersion != "TLS1.3" {
		warnInvalid("server.ssl.min_version")
		cfg.Server.SSL.MinVersion = defaults.Server.SSL.MinVersion
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Server.SSL.LetsEncrypt.Challenge)) {
	case "", "http-01", "tls-alpn-01", "dns-01":
	default:
		warnInvalid("server.ssl.letsencrypt.challenge")
		cfg.Server.SSL.LetsEncrypt.Challenge = defaults.Server.SSL.LetsEncrypt.Challenge
	}
	if prefix, err := NormalizeBaseURL(cfg.Server.BaseURL); err != nil {
		warnInvalid("server.baseurl")
		cfg.Server.BaseURL = defaults.Server.BaseURL
	} else {
		cfg.Server.BaseURL = prefix
	}
	address := strings.Trim(strings.TrimSpace(cfg.Server.Address), "[]")
	if net.ParseIP(address) == nil {
		warnInvalid("server.address")
		cfg.Server.Address = defaults.Server.Address
	}
	switch cfg.Server.Mode {
	case "production", "development", "debug":
	default:
		warnInvalid("server.mode")
		cfg.Server.Mode = defaults.Server.Mode
	}
	if cfg.Server.Update.Branch != "stable" && cfg.Server.Update.Branch != "beta" && cfg.Server.Update.Branch != "devel" {
		warnInvalid("server.update.branch")
		cfg.Server.Update.Branch = defaults.Server.Update.Branch
	}
	if cfg.Server.Update.DeferDays < 0 || cfg.Server.Update.DeferDays > 365 {
		warnInvalid("server.update.defer_days")
		cfg.Server.Update.DeferDays = defaults.Server.Update.DeferDays
	}
	if err := ValidateTracking(&cfg.Server.Tracking); err != nil {
		return fmt.Errorf("invalid server.tracking configuration: %w", err)
	}
	validatePrivacyRetention(&cfg.Server.Privacy.Retention, defaults.Server.Privacy.Retention)
	if cfg.Web.UI.Theme != "dark" && cfg.Web.UI.Theme != "light" && cfg.Web.UI.Theme != "auto" {
		warnInvalid("web.ui.theme")
		cfg.Web.UI.Theme = defaults.Web.UI.Theme
	}
	for _, origin := range cfg.Server.CORS.AllowedOrigins {
		if origin == "*" || origin == "" {
			continue
		}
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			warnInvalid("server.cors.allowed_origins")
			cfg.Server.CORS = defaults.Server.CORS
			break
		}
	}
	validateSecurityEntries(&cfg.Server.Security)
	validateGeoIP(&cfg.Server.GeoIP)
	validateBlocklistSources(&cfg.Server.Security.Blocklists)
	catchUpWindow, catchUpErr := time.ParseDuration(cfg.Server.Scheduler.CatchUpWindow)
	if catchUpErr != nil || catchUpWindow <= 0 {
		warnInvalid("server.scheduler.catch_up_window")
		cfg.Server.Scheduler.CatchUpWindow = defaults.Server.Scheduler.CatchUpWindow
	}
	if cfg.Server.Scheduler.Tasks == nil {
		cfg.Server.Scheduler.Tasks = make(map[string]ScheduledTaskConfig)
	}
	for _, taskID := range []string{"ssl_renewal", "security_cleanup", "keyserver_retry", "token_cleanup", "log_rotation", "healthcheck_self", "database_check", "health_stats_flush"} {
		task, exists := cfg.Server.Scheduler.Tasks[taskID]
		if !exists {
			task = defaults.Server.Scheduler.Tasks[taskID]
		}
		if !task.Enabled {
			warnInvalid("server.scheduler.tasks." + taskID + ".enabled")
			task.Enabled = true
		}
		if task.Schedule == "" {
			task.Schedule = defaults.Server.Scheduler.Tasks[taskID].Schedule
		}
		cfg.Server.Scheduler.Tasks[taskID] = task
	}
	if cfg.Server.Tor.MaxCircuits < 1 || cfg.Server.Tor.StartupTimeout < 10 || cfg.Server.Tor.StartupTimeout > 300 || cfg.Server.Tor.BootstrapTimeout < 10 || cfg.Server.Tor.BootstrapTimeout > 3600 || cfg.Server.Tor.VirtualPort < 1 || cfg.Server.Tor.VirtualPort > 65535 || cfg.Server.Tor.NumIntroPoints < 3 || cfg.Server.Tor.NumIntroPoints > 10 {
		warnInvalid("server.tor")
		cfg.Server.Tor = defaults.Server.Tor
	}
	if cfg.Server.I2P.VirtualPort < 1 || cfg.Server.I2P.VirtualPort > 65535 || cfg.Server.I2P.InboundLength < 0 || cfg.Server.I2P.InboundLength > 7 || cfg.Server.I2P.OutboundLength < 0 || cfg.Server.I2P.OutboundLength > 7 || cfg.Server.I2P.InboundQuantity < 1 || cfg.Server.I2P.InboundQuantity > 16 || cfg.Server.I2P.OutboundQuantity < 1 || cfg.Server.I2P.OutboundQuantity > 16 || cfg.Server.I2P.SignatureType != 7 || cfg.Server.I2P.BootstrapTimeout < 30 || cfg.Server.I2P.BootstrapTimeout > 600 {
		warnInvalid("server.i2p")
		cfg.Server.I2P = defaults.Server.I2P
	}
	if cfg.Server.Notifications.Email.SMTP.Port < 1 || cfg.Server.Notifications.Email.SMTP.Port > 65535 {
		warnInvalid("server.notifications.email.smtp.port")
		cfg.Server.Notifications.Email.SMTP.Port = defaults.Server.Notifications.Email.SMTP.Port
	}
	if cfg.Server.Notifications.WebUI.Position == "" {
		cfg.Server.Notifications.WebUI.Position = defaults.Server.Notifications.WebUI.Position
	}
	switch cfg.Server.Notifications.WebUI.Position {
	case "top-right", "top-left", "bottom-right", "bottom-left":
	default:
		warnInvalid("server.notifications.webui.position")
		cfg.Server.Notifications.WebUI.Position = defaults.Server.Notifications.WebUI.Position
	}
	if cfg.Server.Notifications.WebUI.Duration < 0 {
		warnInvalid("server.notifications.webui.duration")
		cfg.Server.Notifications.WebUI.Duration = defaults.Server.Notifications.WebUI.Duration
	}
	if cfg.Server.Notifications.WebUI.WarningDuration < 0 {
		warnInvalid("server.notifications.webui.warning_duration")
		cfg.Server.Notifications.WebUI.WarningDuration = defaults.Server.Notifications.WebUI.WarningDuration
	}
	if replyTo := strings.TrimSpace(cfg.Server.Notifications.Email.ReplyTo); replyTo != "" {
		if strings.ContainsAny(replyTo, "\r\n") {
			warnInvalid("server.notifications.email.reply_to")
			cfg.Server.Notifications.Email.ReplyTo = ""
		} else if _, err := mail.ParseAddress(replyTo); err != nil {
			warnInvalid("server.notifications.email.reply_to")
			cfg.Server.Notifications.Email.ReplyTo = ""
		} else {
			cfg.Server.Notifications.Email.ReplyTo = replyTo
		}
	}
	if !i18n.IsSupported(cfg.Server.I18N.DefaultLanguage) {
		warnInvalid("server.i18n.default_language")
		cfg.Server.I18N.DefaultLanguage = defaults.Server.I18N.DefaultLanguage
	}
	if len(cfg.Server.I18N.AvailableLanguages) == 0 {
		cfg.Server.I18N.AvailableLanguages = append([]string(nil), defaults.Server.I18N.AvailableLanguages...)
	}
	availableLanguages := make([]string, 0, len(cfg.Server.I18N.AvailableLanguages))
	seenLanguages := make(map[string]struct{}, len(cfg.Server.I18N.AvailableLanguages))
	for _, code := range cfg.Server.I18N.AvailableLanguages {
		code = strings.ToLower(strings.TrimSpace(code))
		if !i18n.IsSupported(code) {
			warnInvalid("server.i18n.available_languages")
			continue
		}
		if _, duplicate := seenLanguages[code]; duplicate {
			continue
		}
		seenLanguages[code] = struct{}{}
		availableLanguages = append(availableLanguages, code)
	}
	if len(availableLanguages) == 0 {
		availableLanguages = append([]string(nil), defaults.Server.I18N.AvailableLanguages...)
	}
	cfg.Server.I18N.AvailableLanguages = availableLanguages
	if _, ok := seenLanguages[cfg.Server.I18N.DefaultLanguage]; !ok {
		cfg.Server.I18N.DefaultLanguage = "en"
	}
	if cfg.Server.Notifications.Email.Events == nil {
		cfg.Server.Notifications.Email.Events = make(map[string]bool)
	}
	for event, enabled := range defaults.Server.Notifications.Email.Events {
		if _, exists := cfg.Server.Notifications.Email.Events[event]; !exists {
			cfg.Server.Notifications.Email.Events[event] = enabled
		}
	}
	switch cfg.Server.Notifications.Email.SMTP.TLS {
	case "", "auto", "starttls", "tls", "none":
	default:
		warnInvalid("server.notifications.email.smtp.tls")
		cfg.Server.Notifications.Email.SMTP.TLS = defaults.Server.Notifications.Email.SMTP.TLS
	}
	switch cfg.Server.Pages.Contact.Captcha {
	case "", "simple":
	case "recaptcha", "hcaptcha":
		if cfg.Server.Pages.Contact.CaptchaSiteKey == "" || cfg.Server.Pages.Contact.CaptchaSecretKey == "" {
			return errors.New("configured contact CAPTCHA provider requires site and secret keys")
		}
	default:
		return errors.New("server.pages.contact.captcha must be simple, recaptcha, or hcaptcha")
	}
	if cfg.Server.Notifications.Email.SMTP.Host != "" {
		cfg.Server.Notifications.Email.Enabled = true
	} else {
		cfg.Server.Notifications.Email.Enabled = false
	}
	return validateConnections(cfg)
}

func validateSecurityEntries(security *SecurityConfig) {
	allowlist := make([]AllowlistEntry, 0, len(security.Allowlist))
	for index, entry := range security.Allowlist {
		prefix, ok := normalizeIPPrefix(entry.CIDR)
		if !ok || (prefix.Addr().Is4() && prefix.Bits() < 8) || (prefix.Addr().Is6() && prefix.Bits() < 16) {
			warnInvalidEntry("server.security.allowlist", index, "cidr")
			continue
		}
		entry.CIDR = prefix.String()
		allowlist = append(allowlist, entry)
	}
	security.Allowlist = allowlist
	blocked := make([]BlockedIPEntry, 0, len(security.BlockedIPs))
	for index, entry := range security.BlockedIPs {
		prefix, ok := normalizeIPPrefix(entry.CIDR)
		if !ok {
			warnInvalidEntry("server.security.blocked_ips", index, "cidr")
			continue
		}
		entry.CIDR = prefix.String()
		if strings.TrimSpace(entry.Description) == "" {
			entry.Description = "(no description)"
		}
		blocked = append(blocked, entry)
	}
	security.BlockedIPs = blocked
}

func normalizeIPPrefix(value string) (netip.Prefix, bool) {
	value = strings.TrimSpace(value)
	if prefix, err := netip.ParsePrefix(value); err == nil {
		return prefix.Masked(), true
	}
	address, err := netip.ParseAddr(value)
	if err != nil {
		return netip.Prefix{}, false
	}
	address = address.Unmap()
	return netip.PrefixFrom(address, address.BitLen()), true
}

func validateBlocklistSources(blocklists *BlocklistsConfig) {
	valid := make([]BlocklistSourceConfig, 0, len(blocklists.ExtraSources))
	seen := map[string]struct{}{"firehol_level1": {}}
	for index, source := range blocklists.ExtraSources {
		if !source.enabledSet {
			source.Enabled = true
		}
		field := "id"
		_, duplicate := seen[source.ID]
		ok := validBlocklistID(source.ID) && !duplicate
		if ok {
			field = "type"
			ok = source.Type == "ip" || source.Type == "domain"
		}
		if ok {
			field = "url"
			parsed, err := url.Parse(strings.TrimSpace(source.URL))
			ok = err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil
		}
		if !ok {
			warnInvalidEntry("server.security.blocklists.extra_sources", index, field)
			continue
		}
		seen[source.ID] = struct{}{}
		valid = append(valid, source)
	}
	blocklists.ExtraSources = valid
}

func validBlocklistID(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range value {
		if character < 'a' || character > 'z' {
			if character < '0' || character > '9' {
				if character != '_' {
					return false
				}
			}
		}
	}
	return value != "firehol_level1"
}

func validateGeoIP(geoIP *GeoIPConfig) {
	geoIP.DenyCountries = validCountryCodes(geoIP.DenyCountries, "server.geoip.deny_countries")
	geoIP.AllowCountries = validCountryCodes(geoIP.AllowCountries, "server.geoip.allow_countries")
	if geoIP.Presets == nil {
		geoIP.Presets = map[string][]string{}
	}
	for name, codes := range geoIP.Presets {
		validName := name != "" && len(name) <= 64
		for _, character := range name {
			switch {
			case character >= 'a' && character <= 'z':
			case character >= 'A' && character <= 'Z':
			case character >= '0' && character <= '9':
			case character == '_' || character == '-':
			default:
				validName = false
			}
		}
		if !validName {
			warnInvalid("server.geoip.presets")
			delete(geoIP.Presets, name)
			continue
		}
		geoIP.Presets[name] = validCountryCodes(codes, "server.geoip.presets."+name)
	}
}

func validCountryCodes(values []string, key string) []string {
	valid := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for index, value := range values {
		code := strings.ToUpper(strings.TrimSpace(value))
		region, err := language.ParseRegion(code)
		if len(code) != 2 || err != nil || !region.IsCountry() || region.ISO3() == "ZZZ" {
			warnInvalidEntry(key, index, "country_code")
			continue
		}
		if _, ok := seen[code]; !ok {
			valid = append(valid, code)
			seen[code] = struct{}{}
		}
	}
	return valid
}

func warnInvalidEntry(key string, index int, field string) {
	fmt.Fprintf(os.Stderr, "warning: invalid configuration entry %s[%d].%s; skipping\n", key, index, field)
}

func validAPIVersion(value string) bool {
	if len(value) < 2 || value[0] != 'v' {
		return false
	}
	for _, digit := range value[1:] {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// NormalizeBaseURL validates and canonicalizes the configured URL path prefix.
func NormalizeBaseURL(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "/" {
		return "", nil
	}
	if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") || strings.ContainsAny(value, "?#\\") {
		return "", fmt.Errorf("base URL must be a same-origin absolute path")
	}
	const allowed = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._~!$&'()*+,;=:@%/-"
	for _, character := range value {
		if !strings.ContainsRune(allowed, character) {
			return "", fmt.Errorf("base URL contains an invalid character")
		}
	}
	parsed, err := url.ParseRequestURI(value)
	if err != nil || parsed.IsAbs() || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("base URL must be a same-origin absolute path")
	}
	for _, segment := range strings.Split(value, "/") {
		if segment == "." || segment == ".." {
			return "", fmt.Errorf("base URL cannot contain dot segments")
		}
	}
	return strings.TrimRight(value, "/"), nil
}

func applySMTPEnvironment(cfg *Config) error {
	smtp := &cfg.Server.Notifications.Email.SMTP
	for name, target := range map[string]*string{"SMTP_HOST": &smtp.Host, "SMTP_USERNAME": &smtp.Username, "SMTP_PASSWORD": &smtp.Password, "SMTP_TLS": &smtp.TLS, "SMTP_FROM_NAME": &cfg.Server.Notifications.Email.From.Name, "SMTP_FROM_EMAIL": &cfg.Server.Notifications.Email.From.Email} {
		if value, ok := os.LookupEnv(name); ok {
			*target = value
		}
	}
	if value, ok := os.LookupEnv("SMTP_PORT"); ok {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			warnInvalid("SMTP_PORT")
			smtp.Port = 587
		} else {
			smtp.Port = port
		}
	}
	return nil
}

func validatePrivacyRetention(retention *PrivacyRetentionConfig, defaults PrivacyRetentionConfig) {
	switch value := retention.Period.(type) {
	case string:
	case map[string]any:
		for key, text := range value {
			if key != "default" && !i18n.IsSupported(key) {
				warnInvalid("server.privacy.retention.period")
				retention.Period = defaults.Period
				return
			}
			if _, ok := text.(string); !ok {
				warnInvalid("server.privacy.retention.period")
				retention.Period = defaults.Period
				return
			}
		}
	default:
		warnInvalid("server.privacy.retention.period")
		retention.Period = defaults.Period
	}
}

func warnInvalid(key string) {
	fmt.Fprintf(os.Stderr, "warning: invalid configuration value for %s; using the default\n", key)
}

func formatStringSlice(s []string) string {
	if len(s) == 0 {
		return "[]"
	}
	result := "["
	for i, v := range s {
		if i > 0 {
			result += ", "
		}
		result += fmt.Sprintf("\"%s\"", v)
	}
	result += "]"
	return result
}

// GetTheme returns the current theme
func GetTheme() string {
	cfg := Get()
	return cfg.Web.UI.Theme
}

// GetCORS returns the CORS setting
func GetCORS() string {
	cfg := Get()
	if len(cfg.Server.CORS.AllowedOrigins) == 0 {
		return "*"
	}
	return strings.Join(cfg.Server.CORS.AllowedOrigins, ",")
}
