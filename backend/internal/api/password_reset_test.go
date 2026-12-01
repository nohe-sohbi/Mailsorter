package api

import (
	"bufio"
	"bytes"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

// The Message-ID is logged by every relay: the mail built for a link must not
// carry any of its token in its headers, only in its text.
func TestResetMailHeadersCarryNoneOfTheToken(t *testing.T) {
	const token = "Zq8vK3mN0pR7sT2uW5xY9aB4cD6eF1gH"
	link := "https://mailsorter.example.test/reinitialiser?jeton=" + token
	raw := resetMail("noreply@example.test", "anne@exemple.fr", link, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))

	headers, err := textproto.NewReader(bufio.NewReader(bytes.NewReader(raw))).ReadMIMEHeader()
	if err != nil {
		t.Fatalf("reading the headers of resetMail(): %v", err)
	}
	if headers.Get("Message-Id") == "" {
		t.Fatal("resetMail() has no Message-ID")
	}
	for name, values := range headers {
		for _, v := range values {
			for i := 0; i+6 <= len(token); i++ {
				if strings.Contains(v, token[i:i+6]) {
					t.Errorf("resetMail() header %s = %q carries part of the token (%q)", name, v, token[i:i+6])
				}
			}
		}
	}
	// The text is quoted-printable: the = of ?jeton= reads =3D, and a long line
	// is cut by soft breaks (=CRLF), so the token is looked for once those are
	// taken out.
	if !bytes.Contains(bytes.ReplaceAll(raw, []byte("=\r\n"), nil), []byte(token)) {
		t.Error("resetMail() does not carry the link's token in its text")
	}
}

// Two requests for the same address share a lock, so their count, insert
// and spending never interleave.
func TestResetLockIsPerAddress(t *testing.T) {
	if resetLockFor("anne@exemple.fr") != resetLockFor("anne@exemple.fr") {
		t.Error("resetLockFor(same address) returned two different locks")
	}
}
