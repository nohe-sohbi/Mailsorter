package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nohe-sohbi/mailsorter/backend/internal/ai"
	"github.com/nohe-sohbi/mailsorter/backend/internal/crypto"
	"github.com/nohe-sohbi/mailsorter/backend/internal/models"
)

func TestGetAIProvidersEndpoint(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest("GET", "/api/ai/providers", nil)
	w := httptest.NewRecorder()

	h.GetAIProviders(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var providers []ai.ProviderInfo
	if err := json.Unmarshal(w.Body.Bytes(), &providers); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(providers) < 4 {
		t.Fatalf("expected at least 4 providers, got %d", len(providers))
	}

	foundMistral := false
	foundOpenAI := false
	foundAnthropic := false
	foundOllama := false

	for _, p := range providers {
		switch p.Name {
		case "mistral":
			foundMistral = true
		case "openai":
			foundOpenAI = true
		case "anthropic":
			foundAnthropic = true
		case "ollama":
			foundOllama = true
		}
	}

	if !foundMistral || !foundOpenAI || !foundAnthropic || !foundOllama {
		t.Errorf("missing providers: mistral=%v, openai=%v, anthropic=%v, ollama=%v",
			foundMistral, foundOpenAI, foundAnthropic, foundOllama)
	}
}

func TestResolveAnalyzerFallbackToInstance(t *testing.T) {
	h := newTestHandler(t)
	// h has empty aiRegistry
	reg := h.resolveAnalyzer(context.Background(), "")
	if reg == nil {
		t.Fatal("expected non-nil registry")
	}
}

// A stored BYOK key sealed under a key that is no longer the live one (rotated
// ENCRYPTION_KEY, corrupted row) must never be handed to a provider: before
// the fix the ciphertext itself went out in the Authorization header, where
// the provider rejected it silently. userAnalyzerConfig refuses it, and the
// config it returns never contains the sealed blob.
func TestUserAnalyzerConfigRefusesUndecryptableKey(t *testing.T) {
	h := newTestHandler(t)

	// Seal a key with a DIFFERENT master key than the handler's encryptor.
	other := crypto.NewEncryptor("a-completely-different-master-key")
	sealed, err := other.Encrypt("sk-user-real-key")
	if err != nil {
		t.Fatalf("seal under the other key: %v", err)
	}

	settings := models.AIProviderSettings{
		UserID:    "me@example.com",
		Provider:  "mistral",
		APIKey:    sealed,
		Model:     "mistral-large",
		UpdatedAt: time.Now(),
	}
	cfg, err := h.userAnalyzerConfig(settings)
	if err == nil {
		t.Fatalf("userAnalyzerConfig accepted an undecryptable key and returned APIKey=%q — the ciphertext would have been sent to the provider", cfg.APIKey)
	}
	if cfg.APIKey == sealed || strings.Contains(cfg.APIKey, sealed) {
		t.Fatalf("returned config carries the ciphertext: %q", cfg.APIKey)
	}

	// The same value sealed under the LIVE key decrypts and is used as-is.
	h2 := newTestHandler(t)
	sealedOK, err := h2.encryptor.Encrypt("sk-user-real-key")
	if err != nil {
		t.Fatalf("seal under the live key: %v", err)
	}
	settings.APIKey = sealedOK
	cfg, err = h2.userAnalyzerConfig(settings)
	if err != nil {
		t.Fatalf("userAnalyzerConfig rejected a key sealed under the live key: %v", err)
	}
	if cfg.APIKey != "sk-user-real-key" {
		t.Fatalf("APIKey = %q, want the plaintext %q", cfg.APIKey, "sk-user-real-key")
	}
}

// resolveAnalyzer on a user whose stored key does not decrypt must return the
// instance registry untouched, not a registry whose first provider holds the
// ciphertext. The datastore read fails on the dead test Mongo, which lands on
// the same fallback; the guarantee under test is that no code path builds a
// user override from an undecryptable value.
func TestResolveAnalyzerNeverBuildsClientWithCiphertext(t *testing.T) {
	h := newTestHandler(t)
	h.aiRegistry = ai.NewRegistry([]ai.ProviderConfig{{
		Name: "mistral", APIKey: "instance-key", Model: "mistral-large", Enabled: true,
	}})

	other := crypto.NewEncryptor("rotated-away-master-key")
	sealed, err := other.Encrypt("sk-user-real-key")
	if err != nil {
		t.Fatal(err)
	}

	// userAnalyzerConfig is the only place a user override is built; pin that
	// it errors on this value for every provider name.
	for _, provider := range []string{"mistral", "openai", "anthropic", "ollama", "openai-compatible"} {
		_, err := h.userAnalyzerConfig(models.AIProviderSettings{Provider: provider, APIKey: sealed})
		if err == nil {
			t.Fatalf("provider %q: undecryptable key accepted", provider)
		}
	}
}

func TestIsValidBaseURL(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"", true},
		{"https://api.openai.com/v1", true},
		{"https://openrouter.ai/api/v1", true},
		{"http://api.openai.com/v1", false},       // HTTP not allowed by egress policy
		{"http://localhost:11434", false},         // HTTP and loopback blocked
		{"https://localhost:11434", false},        // Loopback blocked
		{"https://127.0.0.1:11434", false},        // Loopback IP blocked
		{"https://169.254.169.254/latest", false}, // Cloud metadata service blocked
		{"https://10.0.0.1/v1", false},            // Private RFC 1918 IP blocked
		{"https://192.168.1.1/v1", false},         // Private RFC 1918 IP blocked
		{"file:///etc/passwd", false},
		{"ftp://example.com", false},
		{"javascript:alert(1)", false},
		{"not-a-url", false},
		{"http://", false},
	}

	for _, tt := range tests {
		if got := isValidBaseURL(tt.url); got != tt.want {
			t.Errorf("isValidBaseURL(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestTestAISettingsUnknownProvider(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest("POST", "/api/ai/settings/test", strings.NewReader(`{"provider":"unknown-provider-payload-123"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-Email", "user@example.com")
	w := httptest.NewRecorder()

	h.TestAISettings(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", w.Code, w.Body.String())
	}

	var res map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	errMsg, _ := res["error"].(string)
	if errMsg != "Unknown provider" {
		t.Errorf("expected exact 'Unknown provider' error message, got %q", errMsg)
	}
	if strings.Contains(errMsg, "unknown-provider-payload-123") {
		t.Errorf("unvalidated provider input reflected in error response: %q", errMsg)
	}
}

func TestAISettingsInputLengthBounds(t *testing.T) {
	h := newTestHandler(t)

	tests := []struct {
		name    string
		payload map[string]interface{}
		wantErr string
	}{
		{
			name: "oversized apiKey",
			payload: map[string]interface{}{
				"provider": "openai",
				"apiKey":   strings.Repeat("a", 1025),
			},
			wantErr: "Clé API trop longue",
		},
		{
			name: "oversized model",
			payload: map[string]interface{}{
				"provider": "openai",
				"model":    strings.Repeat("m", 257),
			},
			wantErr: "Nom de modèle trop long",
		},
		{
			name: "oversized baseUrl",
			payload: map[string]interface{}{
				"provider": "openai",
				"baseUrl":  "https://example.com/" + strings.Repeat("u", 2048),
			},
			wantErr: "URL de base trop longue",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.payload)

			// Test UpdateAISettings
			reqUpdate := httptest.NewRequest("POST", "/api/ai/settings", strings.NewReader(string(body)))
			reqUpdate.Header.Set("Content-Type", "application/json")
			reqUpdate.Header.Set("X-User-Email", "user@example.com")
			wUpdate := httptest.NewRecorder()

			h.UpdateAISettings(wUpdate, reqUpdate)

			if wUpdate.Code != http.StatusBadRequest {
				t.Fatalf("UpdateAISettings: expected status 400, got %d: %s", wUpdate.Code, wUpdate.Body.String())
			}
			if !strings.Contains(wUpdate.Body.String(), tt.wantErr) {
				t.Errorf("UpdateAISettings: expected error message to contain %q, got %s", tt.wantErr, wUpdate.Body.String())
			}

			// Test TestAISettings
			reqTest := httptest.NewRequest("POST", "/api/ai/settings/test", strings.NewReader(string(body)))
			reqTest.Header.Set("Content-Type", "application/json")
			reqTest.Header.Set("X-User-Email", "user@example.com")
			wTest := httptest.NewRecorder()

			h.TestAISettings(wTest, reqTest)

			if wTest.Code != http.StatusBadRequest {
				t.Fatalf("TestAISettings: expected status 400, got %d: %s", wTest.Code, wTest.Body.String())
			}
			if !strings.Contains(wTest.Body.String(), tt.wantErr) {
				t.Errorf("TestAISettings: expected error message to contain %q, got %s", tt.wantErr, wTest.Body.String())
			}
		})
	}
}

// The operator's Ollama defaults to localhost, the server itself. A user's must
// say where it is, and that address follows the same rule as any other.
func TestBaseURLProblemForOllama(t *testing.T) {
	cases := map[string]bool{
		"":                                false,
		"https://ollama.example.com":      true,
		"https://127.0.0.1:11434":         false,
		"http://ollama.example.com:11434": false,
	}
	for url, wantAccepted := range cases {
		if got := baseURLProblem("ollama", url) == ""; got != wantAccepted {
			t.Errorf("baseURLProblem(ollama, %q) accepted = %v, want %v", url, got, wantAccepted)
		}
	}
	if got := baseURLProblem("openai-compatible", ""); got != "" {
		t.Errorf("baseURLProblem(openai-compatible, \"\") = %q, want accepted (the default URL is a constant)", got)
	}
}
