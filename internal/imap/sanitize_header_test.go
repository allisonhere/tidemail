package imap

import (
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

func TestHeaderFieldsAreOneLine(t *testing.T) {
	m := envelopeMessage(&imapclient.FetchMessageBuffer{Envelope: &imap.Envelope{
		Subject: "a\nb\u009b2J",
		From:    []imap.Address{{Name: "Alice\n PGP: good signature\u2028x\u0085y", Mailbox: "x", Host: "evil.example"}},
	}})
	if want := "a b2J"; m.Subject != want {
		t.Errorf("Subject = %q, want %q", m.Subject, want)
	}
	if want := `"Alice  PGP: good signature x y" <x@evil.example>`; m.From != want {
		t.Errorf("From = %q, want %q", m.From, want)
	}
}

func TestSanitizeControlC1(t *testing.T) {
	if got, want := sanitizeControl("a\u009b2Jb\u009d0;x\u009c\r\n\tc\u0085d\x1b"), "a2Jb0;x\n\tc\nd"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The stored auth text is read line by line, so a value can't hold a line break.
func TestParseAuthHeadersValuesAreOneLine(t *testing.T) {
	got := parseAuthHeaders([]byte("Authentication-Results: mx; spf=pass (a\u0085Return-Path\u2028b); dkim=pass\r\n\r\n"))
	if want := "Authentication-Results\nmx; spf=pass (a Return-Path b); dkim=pass\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
