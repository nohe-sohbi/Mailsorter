package config

import (
	"strings"
	"testing"

	"github.com/nohe-sohbi/mailsorter/backend/internal/provider"
)

func TestValidateEncryptionKey(t *testing.T) {
	strong := "this-is-a-sufficiently-long-random-key-123"

	tests := []struct {
		name    string
		key     string
		wantErr bool
	}{
		{"empty", "", true},
		{"compose default", "default-dev-key-change-in-production", true},
		{"env.example placeholder", "change-this-to-a-secure-random-string-32chars", true},
		{"README placeholder", "collez-ici-une-cle-aleatoire-de-32-caracteres-minimum", true},
		// An earlier README showed this one and boot accepted it: an instance
		// running on it must keep starting (with a warning, below).
		{"earlier README example", "une-chaine-aleatoire-de-32-caracteres-minimum", false},
		{"too short", "short-key", true},
		{"exactly minimum length", "0123456789012345678901234567890a", false},
		{"strong key", strong, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Everything but the key is valid: this case is about the key, and
			// Validate refuses a config that could not boot for any reason.
			c := &Config{EncryptionKey: tt.key, Edition: provider.EditionSelfHosted, UITheme: UIThemeHotel}
			err := c.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestWarningsNameThePublishedKey(t *testing.T) {
	if w := (&Config{EncryptionKey: "une-chaine-aleatoire-de-32-caracteres-minimum"}).Warnings(); len(w) != 1 {
		t.Errorf("Warnings() = %v, want one warning about the published example", w)
	}
	if w := (&Config{EncryptionKey: "this-is-a-sufficiently-long-random-key-123"}).Warnings(); len(w) != 0 {
		t.Errorf("Warnings() = %v, want none for a random key", w)
	}
}

func TestGetEnvListDefault(t *testing.T) {
	def := []string{"a", "b"}
	if got := getEnvList("MAILSORTER_NONEXISTENT_ENV", def); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("getEnvList fallback = %v, want %v", got, def)
	}
}

func TestGetEnvListParsing(t *testing.T) {
	t.Setenv("MAILSORTER_TEST_ORIGINS", " https://a.com , ,https://b.com ")
	got := getEnvList("MAILSORTER_TEST_ORIGINS", nil)
	want := []string{"https://a.com", "https://b.com"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("getEnvList = %v, want %v", got, want)
	}
}

// The edition decides which mailbox routes exist, so a typo must stop the boot
// rather than silently offer the wrong set of providers. A wrong EDITION shows
// up much later, as a connection the user cannot make and nobody can explain.
func TestValidateRejectsAnUnknownEdition(t *testing.T) {
	base := func() *Config {
		return &Config{EncryptionKey: strings.Repeat("k", minEncryptionKeyLen), UITheme: UIThemeHotel}
	}

	for _, good := range []provider.Edition{provider.EditionSelfHosted, provider.EditionHosted} {
		c := base()
		c.Edition = good
		if err := c.Validate(); err != nil {
			t.Errorf("Validate() with EDITION=%q = %v, want nil", good, err)
		}
	}

	for _, bad := range []provider.Edition{"", "selfhosted", "SELF-HOSTED", "saas", "hoted"} {
		c := base()
		c.Edition = bad
		err := c.Validate()
		if err == nil {
			t.Errorf("Validate() with EDITION=%q = nil, want an error", bad)
			continue
		}
		if !strings.Contains(err.Error(), "EDITION") {
			t.Errorf("Validate() with EDITION=%q said %q, want it to name EDITION so the operator knows what to fix", bad, err)
		}
	}
}

// Load must normalize what an operator actually types in a .env file.
func TestLoadNormalizesTheEdition(t *testing.T) {
	cases := map[string]provider.Edition{
		"":            provider.EditionSelfHosted, // unset: the safe default
		"hosted":      provider.EditionHosted,
		"  Hosted  ":  provider.EditionHosted,
		"SELF-HOSTED": provider.EditionSelfHosted,
	}
	for raw, want := range cases {
		t.Setenv("EDITION", raw)
		if got := Load().Edition; got != want {
			t.Errorf("Load() with EDITION=%q = %q, want %q", raw, got, want)
		}
	}
}

// The theme decides which landing every visitor gets, so a typo must stop the
// boot rather than silently serve the other one.
func TestValidateRejectsAnUnknownUITheme(t *testing.T) {
	base := func() *Config {
		return &Config{EncryptionKey: strings.Repeat("k", minEncryptionKeyLen), Edition: provider.EditionSelfHosted}
	}

	for _, good := range []UITheme{UIThemeHotel, UIThemeClassic, "riviera"} {
		c := base()
		c.UITheme = good
		if err := c.Validate(); err != nil {
			t.Errorf("Validate() with UI_THEME=%q = %v, want nil", good, err)
		}
	}

	for _, bad := range []UITheme{"", "Hotel", "grand-hotel", "clasic"} {
		c := base()
		c.UITheme = bad
		err := c.Validate()
		if err == nil {
			t.Errorf("Validate() with UI_THEME=%q = nil, want an error", bad)
			continue
		}
		if !strings.Contains(err.Error(), "UI_THEME") {
			t.Errorf("Validate() with UI_THEME=%q said %q, want it to name UI_THEME", bad, err)
		}
	}
}

func TestLoadUITheme(t *testing.T) {
	tests := []struct {
		name string
		env  string
		want UITheme
	}{
		{"unset defaults to hotel", "", UIThemeHotel},
		{"hotel", "hotel", UIThemeHotel},
		{"riviera", "  Riviera ", "riviera"},
		{"classic", "classic", UIThemeClassic},
		{"case and spaces are normalized", "  Classic ", UIThemeClassic},
		{"an unknown value is kept for Validate to refuse", "retro", UITheme("retro")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("UI_THEME", tc.env)
			if got := Load().UITheme; got != tc.want {
				t.Errorf("Load().UITheme with UI_THEME=%q = %q, want %q", tc.env, got, tc.want)
			}
		})
	}
}

// A sending server half configured would offer a link that never leaves, so
// boot refuses it; left empty, the feature is simply off.
func TestValidateTheResetMailServer(t *testing.T) {
	base := func() *Config {
		return &Config{EncryptionKey: strings.Repeat("k", minEncryptionKeyLen), Edition: provider.EditionSelfHosted, UITheme: UIThemeHotel}
	}
	cases := []struct {
		name    string
		host    string
		from    string
		tls     string
		wantErr bool
	}{
		{"off", "", "", "", false},
		{"complete", "smtp.example.com", "noreply@example.com", "", false},
		{"implicit", "smtp.example.com", "noreply@example.com", "implicit", false},
		{"starttls", "smtp.example.com", "noreply@example.com", "starttls", false},
		{"no sender", "smtp.example.com", "", "", true},
		{"unknown tls", "smtp.example.com", "noreply@example.com", "none", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := base()
			c.SMTPHost, c.SMTPFrom, c.SMTPTLS = tc.host, tc.from, tc.tls
			if err := c.Validate(); (err != nil) != tc.wantErr {
				t.Errorf("Validate() with SMTP_HOST=%q SMTP_FROM=%q SMTP_TLS=%q = %v, want error %v", tc.host, tc.from, tc.tls, err, tc.wantErr)
			}
		})
	}
}

// The reset mail never goes in cleartext: implicit TLS on 465 or when asked,
// STARTTLS otherwise.
func TestSMTPEndpointPicksTLS(t *testing.T) {
	cases := []struct {
		port int
		tls  string
		want provider.TLSMode
	}{
		{465, "", provider.TLSImplicit},
		{587, "", provider.TLSSTARTTLS},
		{25, "", provider.TLSSTARTTLS},
		{2525, "implicit", provider.TLSImplicit},
		{465, "starttls", provider.TLSSTARTTLS},
	}
	for _, tc := range cases {
		c := &Config{SMTPHost: "smtp.example.com", SMTPPort: tc.port, SMTPTLS: tc.tls}
		if got := c.SMTPEndpoint().TLS; got != tc.want {
			t.Errorf("SMTPEndpoint() with port %d, SMTP_TLS=%q: TLS = %q, want %q", tc.port, tc.tls, got, tc.want)
		}
	}
}

// A reset mail links to APP_BASE_URL: left at its local default with a sending
// server configured, every link would point at localhost. Boot says so.
func TestWarningsNameALocalResetLink(t *testing.T) {
	c := &Config{SMTPHost: "smtp.example.com", AppBaseURL: defaultAppBaseURL}
	found := false
	for _, w := range c.Warnings() {
		if strings.Contains(w, "APP_BASE_URL") {
			found = true
		}
	}
	if !found {
		t.Errorf("Warnings() with SMTP_HOST set and APP_BASE_URL=%q = %v, want one naming APP_BASE_URL", defaultAppBaseURL, c.Warnings())
	}
	c.AppBaseURL = "https://mailsorter.example.com"
	for _, w := range c.Warnings() {
		if strings.Contains(w, "APP_BASE_URL") {
			t.Errorf("Warnings() with a real APP_BASE_URL = %v, want none about it", c.Warnings())
		}
	}
}
