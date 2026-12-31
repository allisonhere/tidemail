package imap

import (
	"context"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/emersion/go-imap/v2"
)

// The refusal comes before the password command runs and before any connection.
func TestConnectRefusesUnencryptedLogin(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	cfg := config.AccountConfig{IMAPHost: "192.0.2.1", IMAPPort: 143, User: "u", PasswordCommand: "touch '" + ran + "'; echo secret"}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := New(cfg).Connect(ctx)
	if err == nil || !strings.Contains(err.Error(), "IMAP TLS is off") {
		t.Fatalf("Connect error = %v", err)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("the password command ran")
	}
}

func TestIMAPLoginExposed(t *testing.T) {
	for _, tc := range []struct {
		host       string
		tls, allow bool
		want       bool
	}{
		{"mail.example.com", false, false, true},
		{"192.168.1.5", false, false, true},
		{"localhost.example.com", false, false, true},
		{"127.0.0.1.example.com", false, false, true},
		{"", false, false, true},
		{"mail.example.com", true, false, false},
		{"mail.example.com", false, true, false},
		{"LOCALHOST", false, false, false},
		{"127.0.0.1", false, false, false},
		{"::1", false, false, false},
	} {
		cfg := config.AccountConfig{IMAPHost: tc.host, IMAPTLS: tc.tls, IMAPAllowUnencrypted: tc.allow}
		if got := cfg.IMAPLoginExposed(); got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}

func TestAddressListNamesAddNoAddresses(t *testing.T) {
	for _, a := range []imap.Address{
		{Name: "Bob <evil@attacker.test>, Bob", Mailbox: "bob", Host: "friend.test"},
		{Name: "evil@attacker.test, Bob", Mailbox: "bob", Host: "friend.test"},
		{Name: "Merk, Philipp", Mailbox: "bob", Host: "friend.test"},
		{Mailbox: "evil@attacker.test, bob", Host: "friend.test"},
	} {
		got := addressList([]imap.Address{a})
		list, err := mail.ParseAddressList(got)
		if err != nil || len(list) != 1 || !strings.HasSuffix(list[0].Address, "bob@friend.test") {
			t.Errorf("%+v stored as %q: %v, %v", a, got, list, err)
		}
	}
}

func TestWithHeaderAddresses(t *testing.T) {
	raw := "From: =?utf-8?q?Bob_=3Cevil=40attacker.test=3E=2C_Bob?= <bob@friend.test>\nTo: me@x.test,\n other@x.test\n"
	old := db.Message{From: "Bob <evil@attacker.test>, Bob <bob@friend.test>", ReplyTo: "Bob <evil@attacker.test>, Bob <bob@friend.test>", CC: "kept@x.test", RawHeaders: raw}
	got := WithHeaderAddresses(old)
	want := `"Bob <evil@attacker.test>, Bob" <bob@friend.test>`
	if got.From != want || got.ReplyTo != want || got.To != "me@x.test, other@x.test" || got.CC != "kept@x.test" {
		t.Errorf("got %+v", got)
	}
	old.RawHeaders = raw + "Reply-To: Desk <desk@friend.test>\n\n"
	if got := WithHeaderAddresses(old); got.ReplyTo != "Desk <desk@friend.test>" || got.From != want {
		t.Errorf("Reply-To: got %+v", got)
	}
	for _, raw := range []string{"", "Subject: x\n", "From: broken <\n", raw + strings.Repeat("X: y\n", maxRawHeaders)} {
		old.RawHeaders = raw
		if got := WithHeaderAddresses(old); got.From != old.From || got.ReplyTo != old.ReplyTo || got.To != old.To {
			t.Errorf("addresses changed for %.30q: %+v", raw, got)
		}
	}
}
