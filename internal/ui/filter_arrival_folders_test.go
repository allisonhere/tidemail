package ui

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// Moving an unread message gives it a new UID, so the folder it lands in sees
// it as new. Filters must not take that for arriving mail: a rule would undo the
// reader's filing.
func TestFiltersLeaveFiledMailAlone(t *testing.T) {
	folders := []string{"INBOX", "Trash", "Archive", "Sent", "Drafts", "Junk", "Lists", "Target"}
	for _, tt := range []struct {
		name   string
		action filter.Action
		folder string // where the message turns up
		want   string // where it is after that folder has synced
		// noTrash starts the account without a Trash folder.
		noTrash bool
	}{
		{"delete rule, mail in Trash", filter.Action{Type: filter.ActionDelete}, "Trash", "Trash", false},
		{"move rule, mail in Trash", filter.Action{Type: filter.ActionMove, Target: "Target"}, "Trash", "Trash", false},
		{"move rule, archived mail", filter.Action{Type: filter.ActionMove, Target: "Target"}, "Archive", "Archive", false},
		{"delete rule, sent mail", filter.Action{Type: filter.ActionDelete}, "Sent", "Sent", false},
		{"delete rule, draft", filter.Action{Type: filter.ActionDelete}, "Drafts", "Drafts", false},
		{"archive rule, spam", filter.Action{Type: filter.ActionArchive}, "Junk", "Junk", false},
		{"move rule, new mail", filter.Action{Type: filter.ActionMove, Target: "Target"}, "INBOX", "Target", false},
		{"delete rule, new mail", filter.Action{Type: filter.ActionDelete}, "INBOX", "Trash", false},
		{"delete rule, no Trash folder", filter.Action{Type: filter.ActionDelete}, "INBOX", "Trash", true},
		{"move rule, own folder", filter.Action{Type: filter.ActionMove, Target: "Target"}, "Lists", "Target", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			backend := imapmemserver.New()
			user := imapmemserver.NewUser("test", "password")
			backend.AddUser(user)
			for _, name := range folders {
				if tt.noTrash && name == "Trash" {
					continue
				}
				if err := user.Create(name, nil); err != nil {
					t.Fatal(err)
				}
			}
			server := imapserver.New(&imapserver.Options{InsecureAuth: true, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
				return backend.NewSession(), nil, nil
			}})
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			go func() { _ = server.Serve(listener) }()
			t.Cleanup(func() { _ = server.Close(); _ = listener.Close() })

			m, database, _ := newAnnotationDBModel(t, t.TempDir(), 0)
			t.Cleanup(m.sessions.Close)
			inbox := m.mailboxes[0]
			cfg := config.AccountConfig{Name: "Personal", IMAPHost: "127.0.0.1", IMAPPort: listener.Addr().(*net.TCPAddr).Port, User: "test", Password: "password"}
			m.cfg.Accounts = []config.AccountConfig{cfg}
			m.cfg.Display.FiltersEnabled = true
			ids := map[string]int64{"INBOX": inbox.ID}
			for _, name := range folders[1:] {
				if tt.noTrash && name == "Trash" {
					continue
				}
				if ids[name], err = database.UpsertMailbox(db.Mailbox{AccountID: inbox.AccountID, Name: name, DisplayName: name, Delimiter: "/"}); err != nil {
					t.Fatal(err)
				}
			}
			rule, err := json.Marshal(filter.Rule{
				Match:      filter.MatchAll,
				Conditions: []filter.Condition{{Field: filter.FieldFrom, Op: filter.OpContains, Value: "news@example.com"}},
				Action:     tt.action,
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := database.UpsertRule(db.RuleRecord{Enabled: true, Name: "news", JSON: string(rule)}); err != nil {
				t.Fatal(err)
			}

			client := imapClient.New(cfg)
			if err := client.Connect(context.Background()); err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			now := time.Now()
			raw := []byte("From: news@example.com\r\nTo: b@example.com\r\nSubject: weekly\r\nMessage-ID: <1@example.com>\r\nDate: " + now.Format(time.RFC1123Z) + "\r\n\r\nbody\r\n")
			if err := client.AppendWithFlags(context.Background(), tt.folder, raw, now); err != nil {
				t.Fatal(err)
			}

			// The folder it is in, then the one a rule may have moved it to.
			for _, name := range []string{tt.folder, "Trash", "Target"} {
				if ids[name] == 0 {
					trash, err := database.FindTrashMailbox(inbox.AccountID)
					if err != nil {
						t.Fatalf("the rule made no Trash folder: %v", err)
					}
					ids[name] = trash.ID
				}
				m.syncing[ids[name]] = false
				if result := syncResultOf(t, m.syncMailboxCmd(ids[name], false)); result.Err != nil || result.Warning != nil {
					t.Fatalf("sync %s: %v / %v", name, result.Err, result.Warning)
				}
			}

			var found []string
			for _, name := range folders {
				state, _, err := client.ServerState(context.Background(), name)
				if err != nil {
					t.Fatal(err)
				}
				for range state {
					found = append(found, name)
				}
			}
			if len(found) != 1 || found[0] != tt.want {
				t.Errorf("the server has it in %v, want [%s]", found, tt.want)
			}
		})
	}
}
