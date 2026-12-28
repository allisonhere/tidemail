package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

func TestSyncRevokedTokenShowsStickyStatus(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatalf("Open DB: %v", err)
	}
	defer database.Close()

	accountID, _ := database.AddAccount("", "gmail", "")
	inboxID, _ := database.UpsertMailbox(db.Mailbox{AccountID: accountID, Name: "INBOX"})

	m := NewModel(database, config.DefaultConfig(), "dev", false)
	next, _ := m.Update(AccountsLoadedMsg{
		Accounts:  []db.Account{{ID: accountID, Name: "gmail"}},
		Mailboxes: []db.Mailbox{{ID: inboxID, AccountID: accountID, Name: "INBOX"}},
	})
	m = next.(Model)

	revoked := errors.New(`oauth2 refresh: auth: refresh token: oauth2: "invalid_grant" "Token has been expired or revoked."`)
	next, cmd := m.Update(MailboxSyncedMsg{MailboxID: inboxID, Err: revoked})
	m = next.(Model)

	if !m.statusErr {
		t.Fatalf("expected statusErr true")
	}
	if !strings.Contains(m.statusMsg, "re-authenticate") || !strings.Contains(m.statusMsg, "gmail") {
		t.Fatalf("unexpected status message: %q", m.statusMsg)
	}
	if cmd != nil {
		t.Fatalf("expected nil cmd (sticky status, no auto-clear)")
	}
}

// "Re-authenticate" is a dead end while Google sign-in is off, and wrong for an
// account that signs in with a password.
func TestSignInFailureSaysWhatToDo(t *testing.T) {
	for name, tc := range map[string]struct {
		account  config.AccountConfig
		disabled bool
		err      string
		want     string
	}{
		"Google sign-in, turned off": {
			account:  config.AccountConfig{Provider: "Gmail", AuthMethod: config.AuthOAuth2},
			disabled: true,
			err:      `oauth2: "invalid_grant" "Token has been expired or revoked."`,
			want:     "work: Google sign-in ended. Press M, then e, and enter an App Password",
		},
		"Google sign-in, available": {
			account: config.AccountConfig{Provider: "Gmail", AuthMethod: config.AuthOAuth2},
			err:     `oauth2: "invalid_grant"`,
			want:    "work sign-in expired — press M to re-authenticate",
		},
		"Outlook": {
			account:  config.AccountConfig{Provider: "Outlook", AuthMethod: config.AuthOAuth2},
			disabled: true,
			err:      "AADSTS700082: The refresh token has expired",
			want:     "work sign-in expired — press M to re-authenticate",
		},
		"password": {
			account:  config.AccountConfig{Provider: "Gmail", AuthMethod: config.AuthPassword},
			disabled: true,
			err:      "imap: NO [AUTHENTICATIONFAILED] Invalid credentials (Failure)",
			want:     "work: password refused. Press M, then e, to enter it again",
		},
	} {
		t.Run(name, func(t *testing.T) {
			tc.account.ID, tc.account.Name = "work-id", "work"
			cfg := config.DefaultConfig()
			cfg.Accounts = []config.AccountConfig{tc.account}
			cfg.OAuth.GoogleDisabled = tc.disabled
			m := NewModel(nil, cfg, "dev", false)
			m.accounts = []db.Account{{ID: 1, Name: "work", ConfigID: "work-id"}}
			m.mailboxes = []db.Mailbox{{ID: 2, AccountID: 1, Name: "INBOX"}}

			next, _ := m.Update(MailboxSyncedMsg{MailboxID: 2, Err: errors.New(tc.err)})
			m = next.(Model)
			if !m.statusErr || m.statusMsg != tc.want {
				t.Fatalf("status = %q, want %q", m.statusMsg, tc.want)
			}
		})
	}
}

func TestSyncGenericErrorStillClears(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatalf("Open DB: %v", err)
	}
	defer database.Close()

	accountID, _ := database.AddAccount("", "gmail", "")
	inboxID, _ := database.UpsertMailbox(db.Mailbox{AccountID: accountID, Name: "INBOX"})
	m := NewModel(database, config.DefaultConfig(), "dev", false)
	next, _ := m.Update(AccountsLoadedMsg{
		Accounts:  []db.Account{{ID: accountID, Name: "gmail"}},
		Mailboxes: []db.Mailbox{{ID: inboxID, AccountID: accountID, Name: "INBOX"}},
	})
	m = next.(Model)

	next, cmd := m.Update(MailboxSyncedMsg{MailboxID: inboxID, Err: errors.New("connection refused")})
	m = next.(Model)

	if cmd == nil {
		t.Fatalf("expected a clear-status command for a transient error")
	}
	if !strings.Contains(m.statusMsg, "sync failed") {
		t.Fatalf("unexpected status message: %q", m.statusMsg)
	}
}
