package egress

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// The guarded transport judges the address it actually dials: a server on
// loopback is refused before a byte is sent, whatever name or URL led there.
func TestGuardedTransportRefusesAnInternalAddress(t *testing.T) {
	reached := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
	}))
	defer srv.Close()

	client := NewClient(5*time.Second, 3)
	_, err := client.Get(srv.URL)
	if !errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("NewClient().Get(%q) error = %v, want ErrPrivateAddress", srv.URL, err)
	}
	if reached {
		t.Fatal("the internal server was reached despite the refusal")
	}
}

// Every redirect hop is judged again: a public endpoint that answers with a
// 302 to the internal network must not be followed, and the chain stops after
// maxRedirects hops even when every hop is allowed.
func TestNewClientJudgesEveryRedirectHop(t *testing.T) {
	check := NewClient(5*time.Second, 3).CheckRedirect
	hop := func(raw string) *http.Request {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", raw, err)
		}
		return &http.Request{URL: u}
	}

	if err := check(hop("https://api.example.com/v2"), []*http.Request{hop("https://api.example.com/v1")}); err != nil {
		t.Errorf("redirect to a public https URL refused: %v", err)
	}
	cases := map[string]error{
		"https://127.0.0.1/admin":      ErrPrivateAddress,
		"https://169.254.169.254/":     ErrPrivateAddress,
		"https://localhost/":           ErrPrivateAddress,
		"http://api.example.com/plain": ErrNotHTTPS,
	}
	for target, want := range cases {
		if err := check(hop(target), []*http.Request{hop("https://api.example.com/v1")}); !errors.Is(err, want) {
			t.Errorf("redirect to %q: error = %v, want %v", target, err, want)
		}
	}

	via := []*http.Request{hop("https://a.example.com/"), hop("https://b.example.com/"), hop("https://c.example.com/")}
	if err := check(hop("https://d.example.com/"), via); err == nil {
		t.Error("a fourth redirect was allowed; want the chain stopped after 3")
	}
}
