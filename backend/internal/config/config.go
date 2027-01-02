package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/nohe-sohbi/mailsorter/backend/internal/ai"
	"github.com/nohe-sohbi/mailsorter/backend/internal/provider"
)

// defaultAllowedOrigins is the CORS allow-list used when ALLOWED_ORIGINS is not
// set: local dev (CRA on :3000, nginx on :80) plus the public deployment.
var defaultAllowedOrigins = []string{
	"http://localhost:3000",
	"http://localhost",
	"https://mailsorter.sohbi.dev",
}

// insecureEncryptionKeys are placeholder values shipped in the repo (compose
// fallback, .env.example). Booting with one of these would make every secret
// stored at rest trivially decryptable, so startup must refuse them.
var insecureEncryptionKeys = map[string]bool{
	"default-dev-key-change-in-production":          true,
	"change-this-to-a-secure-random-string-32chars": true,
	// The placeholder the README shows.
	"collez-ici-une-cle-aleatoire-de-32-caracteres-minimum": true,
}

// publishedEncryptionKeys are examples an earlier README showed, which boot
// accepted. An instance may well run on one, and refusing it now would stop
// that instance with no good way out: a new key logs everyone out and makes
// every stored secret unreadable. Boot accepts it and says so loudly.
var publishedEncryptionKeys = map[string]bool{
	"une-chaine-aleatoire-de-32-caracteres-minimum": true,
}

// minEncryptionKeyLen is the minimum master-key length we accept. The key is
// SHA-256-derived to 32 bytes, but a short input means low entropy.
const minEncryptionKeyLen = 32

// UITheme is which look Mailsorter wears: the SPA (landing and dashboard),
// which learns it from GET /api/config/status at boot, and the one thing the
// server renders itself, the HTML of the daily digest email. It is validated
// so that a typo stops the boot instead of silently serving the other look.
// Switching needs a backend restart, never a frontend rebuild.
type UITheme string

const (
	// UIThemeHotel is the "Grand Hotel" design system: landing, dashboard and
	// digest email.
	UIThemeHotel UITheme = "hotel"
	// UIThemeRiviera uses the seaside illustration and the Grand Hotel digest.
	UIThemeRiviera UITheme = "riviera"
	// UIThemeClassic is the look that predates it, kept so the opinionated
	// theme can be unplugged without touching the code.
	UIThemeClassic UITheme = "classic"
)

type Config struct {
	MongoDBURI          string
	Port                string
	GmailClientID       string
	GmailClientSecret   string
	GmailRedirectURL    string
	EncryptionKey       string
	MistralAPIKey       string
	MistralModel        string
	MistralMaxRetries   int
	OpenAIAPIKey        string
	OpenAIModel         string
	OpenAIBaseURL       string
	AnthropicAPIKey     string
	AnthropicModel      string
	OllamaModel         string
	OllamaBaseURL       string
	AIFallbackProvider  string
	StripeSecretKey     string
	StripePriceID       string
	StripeWebhookSecret string
	AppBaseURL          string
	BuildVersion        string
	DigestHourUTC       int
	AllowedOrigins      []string
	// Edition decides which providers this instance may offer. It is not a
	// packaging label: the self-hosted edition can reach the Gmail API through
	// the operator's own Cloud project and Proton through a local Bridge, and
	// the hosted one can do neither. See internal/provider.
	Edition provider.Edition
	// UITheme picks the landing the SPA renders on /. See UITheme.
	UITheme UITheme
	// The instance's own sending server, for the forgotten-password link. Left
	// empty, the link is not offered. SMTPTLS is "implicit" or "starttls";
	// empty means implicit on port 465, STARTTLS otherwise.
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	SMTPTLS      string
}

func Load() *Config {
	return &Config{
		MongoDBURI:          getEnv("MONGODB_URI", "mongodb://admin:password@localhost:27017/mailsorter?authSource=admin"),
		Port:                getEnv("PORT", "8080"),
		GmailClientID:       getEnv("GMAIL_CLIENT_ID", ""),
		GmailClientSecret:   getEnv("GMAIL_CLIENT_SECRET", ""),
		GmailRedirectURL:    getEnv("GMAIL_REDIRECT_URL", "http://localhost:3000/auth/callback"),
		EncryptionKey:       getEnv("ENCRYPTION_KEY", ""),
		MistralAPIKey:       getEnv("MISTRAL_API_KEY", ""),
		MistralModel:        getEnv("MISTRAL_MODEL", "mistral-small-latest"),
		MistralMaxRetries:   getEnvInt("MISTRAL_MAX_RETRIES", 2),
		OpenAIAPIKey:        getEnv("OPENAI_API_KEY", ""),
		OpenAIModel:         getEnv("OPENAI_MODEL", "gpt-6-luna"),
		OpenAIBaseURL:       getEnv("OPENAI_BASE_URL", ""),
		AnthropicAPIKey:     getEnv("ANTHROPIC_API_KEY", ""),
		AnthropicModel:      getEnv("ANTHROPIC_MODEL", "claude-haiku-5-5"),
		OllamaModel:         getEnv("OLLAMA_MODEL", ""),
		OllamaBaseURL:       getEnv("OLLAMA_BASE_URL", "http://localhost:11434"),
		AIFallbackProvider:  getEnv("AI_FALLBACK_PROVIDER", ""),
		StripeSecretKey:     getEnv("STRIPE_SECRET_KEY", ""),
		StripePriceID:       getEnv("STRIPE_PRICE_ID", ""),
		StripeWebhookSecret: getEnv("STRIPE_WEBHOOK_SECRET", ""),
		AppBaseURL:          getEnv("APP_BASE_URL", defaultAppBaseURL),
		SMTPHost:            getEnv("SMTP_HOST", ""),
		SMTPPort:            getEnvInt("SMTP_PORT", 587),
		SMTPUsername:        getEnv("SMTP_USERNAME", ""),
		SMTPPassword:        getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:            getEnv("SMTP_FROM", ""),
		SMTPTLS:             getEnv("SMTP_TLS", ""),
		BuildVersion:        getEnv("BUILD_VERSION", "dev"),
		DigestHourUTC:       getEnvInt("DIGEST_HOUR_UTC", 7),
		AllowedOrigins:      getEnvList("ALLOWED_ORIGINS", defaultAllowedOrigins),
		// Self-hosted is the default because it is the safe one to get wrong:
		// an instance that wrongly believes it is self-hosted offers routes its
		// operator can simply not configure, while one that wrongly believes it
		// is hosted would hide them.
		Edition: provider.Edition(strings.ToLower(strings.TrimSpace(
			getEnv("EDITION", string(provider.EditionSelfHosted))))),
		UITheme: UITheme(strings.ToLower(strings.TrimSpace(
			getEnv("UI_THEME", string(UIThemeHotel))))),
	}
}

// Warnings lists what boot accepts but the operator should fix.
// defaultAppBaseURL is the address of the app when APP_BASE_URL is not set: a
// local development one, never right for a link sent by mail.
const defaultAppBaseURL = "http://localhost:3000"

func (c *Config) Warnings() []string {
	var w []string
	if c.SMTPHost != "" && c.AppBaseURL == defaultAppBaseURL {
		w = append(w, "SMTP_HOST is set but APP_BASE_URL is still "+defaultAppBaseURL+": every password reset mail will link to that address. Set APP_BASE_URL to the address people open the app at")
	}
	if publishedEncryptionKeys[c.EncryptionKey] {
		w = append(w, "ENCRYPTION_KEY is an example published in an earlier README: anyone who reads it can decrypt the secrets stored here. Changing it logs everyone out and makes the stored secrets unreadable (mailbox passwords, Google tokens, personal AI keys), so plan it: reconnect the mailboxes and re-enter the keys afterwards")
	}
	return w
}

// Validate enforces the invariants that must hold before the server starts.
// It fails fast on insecure defaults rather than booting in a vulnerable state.
func (c *Config) Validate() error {
	key := c.EncryptionKey
	if key == "" {
		return errors.New("ENCRYPTION_KEY is required")
	}
	if insecureEncryptionKeys[key] {
		return errors.New("ENCRYPTION_KEY is set to a known insecure default. Generate a random one (e.g. `openssl rand -base64 32`)")
	}
	if len(key) < minEncryptionKeyLen {
		return fmt.Errorf("ENCRYPTION_KEY is too short (%d chars); use at least %d", len(key), minEncryptionKeyLen)
	}
	// An unrecognised edition must not fall back to a default: it decides which
	// mailbox routes exist, so booting on a typo would silently offer the wrong
	// set of providers and only show up as a connection that cannot be made.
	switch c.Edition {
	case provider.EditionSelfHosted, provider.EditionHosted:
	default:
		return fmt.Errorf("EDITION is %q; use %q or %q",
			c.Edition, provider.EditionSelfHosted, provider.EditionHosted)
	}
	// Like EDITION, an unrecognised theme must not fall back to a default: the
	// operator asked for something, and serving the other landing would look
	// like the switch simply does not work.
	switch c.UITheme {
	case UIThemeHotel, UIThemeClassic, UIThemeRiviera:
	default:
		return fmt.Errorf("UI_THEME is %q; use %q, %q or %q", c.UITheme, UIThemeHotel, UIThemeClassic, UIThemeRiviera)
	}
	// A sending server half configured would offer a link that never leaves.
	if c.SMTPHost != "" {
		if c.SMTPFrom == "" {
			return errors.New("SMTP_HOST is set but SMTP_FROM is empty: the reset mail needs a sender address")
		}
		switch c.SMTPTLS {
		case "", "implicit", "starttls":
		default:
			return fmt.Errorf("SMTP_TLS is %q; use \"implicit\", \"starttls\" or leave it empty", c.SMTPTLS)
		}
	}
	return nil
}

// SMTPEndpoint is where the reset mail is sent through: SMTP_TLS when set,
// else implicit TLS on 465 and STARTTLS on any other port. Never cleartext.
func (c *Config) SMTPEndpoint() provider.Endpoint {
	mode := provider.TLSSTARTTLS
	switch c.SMTPTLS {
	case "implicit":
		mode = provider.TLSImplicit
	case "starttls":
		mode = provider.TLSSTARTTLS
	default:
		if c.SMTPPort == 465 {
			mode = provider.TLSImplicit
		}
	}
	return provider.Endpoint{Host: c.SMTPHost, Port: c.SMTPPort, TLS: mode}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvInt reads an integer env var, falling back to defaultValue when unset or
// unparseable.
func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if n, err := strconv.Atoi(value); err == nil {
			return n
		}
	}
	return defaultValue
}

// getEnvList reads a comma-separated env var into a slice, trimming whitespace
// and dropping empties. Falls back to defaultValue when unset or all-empty.
func getEnvList(key string, defaultValue []string) []string {
	raw := os.Getenv(key)
	if raw == "" {
		return defaultValue
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return defaultValue
	}
	return out
}

// AIProviderConfigs builds the AI provider configs from environment
// variables, each with its priority: Mistral first (backward-compatible),
// then OpenAI, Anthropic and Ollama, and AI_FALLBACK_PROVIDER moves the one it
// names right after the primary. ai.NewRegistry orders them by priority.
func (c *Config) AIProviderConfigs() []ai.ProviderConfig {
	type pc = ai.ProviderConfig
	var configs []pc

	// Primary: Mistral (backward-compatible, priority 0)
	if c.MistralAPIKey != "" {
		configs = append(configs, pc{
			Name: "mistral", APIKey: c.MistralAPIKey, Model: c.MistralModel,
			MaxRetries: c.MistralMaxRetries, Priority: 0, Enabled: true,
		})
	}

	// Secondary providers (priority 10+)
	if c.OpenAIAPIKey != "" {
		configs = append(configs, pc{
			Name: "openai", APIKey: c.OpenAIAPIKey, Model: c.OpenAIModel,
			BaseURL: c.OpenAIBaseURL, MaxRetries: 2, Priority: 10, Enabled: true,
		})
	}
	if c.AnthropicAPIKey != "" {
		configs = append(configs, pc{
			Name: "anthropic", APIKey: c.AnthropicAPIKey, Model: c.AnthropicModel,
			MaxRetries: 2, Priority: 20, Enabled: true,
		})
	}
	if c.OllamaModel != "" {
		configs = append(configs, pc{
			Name: "ollama", Model: c.OllamaModel, BaseURL: c.OllamaBaseURL,
			Priority: 30, Enabled: true,
		})
	}

	// If a fallback is named but not already primary, bump it up
	if c.AIFallbackProvider != "" {
		for i := range configs {
			if configs[i].Name == c.AIFallbackProvider && configs[i].Priority > 5 {
				configs[i].Priority = 5
			}
		}
	}

	return configs
}
