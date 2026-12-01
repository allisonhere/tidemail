// Command demoseed builds a throwaway TideMail sandbox full of made-up mail, so a
// README demo can be recorded without touching a real inbox.
//
//	go run ./cmd/demoseed /tmp/tidemail-demo
//	XDG_CONFIG_HOME=/tmp/tidemail-demo/config XDG_DATA_HOME=/tmp/tidemail-demo/data tidemail
//
// Pass -single to seed only the first account, for checking how the app behaves
// for someone with exactly one.
//
// Pass -showcase for the screenshot dataset: a fuller, triaged mailbox whose rows
// carry reply, urgent, important and category tags, drawn in the theme named by
// -theme. -now (RFC 3339) pins the clock the message dates are counted back from,
// so the same command gives the same absolute dates every time.
//
// Nothing here talks to a mail server: the accounts have no IMAP host, so the app
// shows the seeded messages and never syncs.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

type seedMessage struct {
	from, to, subject, text, html string
	ago                           time.Duration
	read, starred, attachment     bool
	flags                         []string // IMAP keywords, e.g. $label1 (Important)

	// Triage marks, stored as local classification overrides (what a user's own
	// "mark as" choices look like), so rows show reply, urgent, important and
	// category tags without a plugin.
	needsReply, urgent, important bool
	category                      string
}

// seedOptions are the flags of one run.
type seedOptions struct {
	single, showcase bool
	theme            string
	now              time.Time
}

func main() {
	single := flag.Bool("single", false, "seed only one account")
	showcase := flag.Bool("showcase", false, "seed the triaged screenshot mailbox")
	theme := flag.String("theme", "catppuccin-mocha", "theme name written to the sandbox config")
	nowFlag := flag.String("now", "", "RFC 3339 time the message ages are counted from (default: now)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: demoseed [-single] [-showcase] [-theme name] [-now time] <sandbox-dir>")
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	dir := flag.Arg(0)
	now := time.Now()
	if *nowFlag != "" {
		t, err := time.Parse(time.RFC3339, *nowFlag)
		if err != nil {
			fmt.Fprintln(os.Stderr, "demoseed: -now:", err)
			os.Exit(2)
		}
		now = t
	}
	if err := seedWith(dir, seedOptions{single: *single, showcase: *showcase, theme: *theme, now: now}); err != nil {
		fmt.Fprintln(os.Stderr, "demoseed:", err)
		os.Exit(1)
	}
	fmt.Println("sandbox ready:", dir)
}

func seed(dir string, single bool) error {
	return seedWith(dir, seedOptions{single: single, theme: "catppuccin-mocha", now: time.Now()})
}

func seedWith(dir string, opt seedOptions) error {
	single := opt.single
	cfgDir := filepath.Join(dir, "config")
	dataDir := filepath.Join(dir, "data")
	for _, d := range []string{cfgDir, dataDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	// Point the app's path helpers at the sandbox for this process only.
	if err := os.Setenv("XDG_CONFIG_HOME", cfgDir); err != nil {
		return err
	}
	if err := os.Setenv("XDG_DATA_HOME", dataDir); err != nil {
		return err
	}
	if err := os.Setenv("HOME", dir); err != nil {
		return err
	}

	cfg := config.DefaultConfig()
	cfg.Theme = opt.theme
	cfg.Display.ActionableLinks = true
	if opt.showcase {
		cfg.Display.DateFormat = "absolute"
		cfg.Display.PaneCorners = "round"
		cfg.Display.TagEnds = config.TagEndsRound
	}
	cfg.Accounts = []config.AccountConfig{
		{ID: "demo-personal", Name: "Personal", Provider: "custom", User: "alex@example.com", From: "Alex Rivera <alex@example.com>", SyncMinutes: -1},
		{ID: "demo-work", Name: "Work", Provider: "custom", User: "alex@acme.example", From: "Alex Rivera <alex@acme.example>", SyncMinutes: -1},
	}
	if single {
		cfg.Accounts = cfg.Accounts[:1]
	}
	if err := config.Save(cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}

	database, err := db.Open()
	if err != nil {
		return err
	}
	defer database.Close()

	now := opt.now
	personal, work := personalMessages(), workMessages()
	if opt.showcase {
		personal, work = showcasePersonal(), showcaseWork()
	}
	seeds := []struct {
		id, name, color string
		msgs            []seedMessage
	}{
		{"demo-personal", "Personal", "", personal},
		{"demo-work", "Work", "", work},
	}
	if single {
		seeds = seeds[:1]
	}
	for _, acc := range seeds {
		aid, err := database.AddAccount(acc.id, acc.name, acc.color)
		if err != nil {
			return err
		}
		for _, name := range []string{"Sent", "Drafts", "Archive"} {
			if _, err := database.UpsertMailbox(db.Mailbox{AccountID: aid, Name: name, Delimiter: "/"}); err != nil {
				return err
			}
		}
		inbox, err := database.UpsertMailbox(db.Mailbox{AccountID: aid, Name: "INBOX", Delimiter: "/"})
		if err != nil {
			return err
		}
		for i, m := range acc.msgs {
			err := database.UpsertMessage(db.Message{
				MailboxID: inbox, UID: uint32(i + 1),
				MessageID: fmt.Sprintf("<demo-%s-%d@example.invalid>", acc.id, i+1),
				Subject:   m.subject, From: m.from, To: m.to,
				Date: now.Add(-m.ago), BodyText: m.text, BodyHTML: m.html,
				Read: m.read, Starred: m.starred, HasAttachment: m.attachment, Flags: m.flags,
			})
			if err != nil {
				return err
			}
		}
		if err := markTriage(database, inbox, acc.msgs); err != nil {
			return err
		}
	}
	return nil
}

// markTriage stores each seeded message's triage marks as classification
// overrides. Messages without marks are left alone.
func markTriage(database *db.DB, mailbox int64, msgs []seedMessage) error {
	stored, err := database.ListMessages(mailbox)
	if err != nil {
		return err
	}
	idByUID := make(map[uint32]int64, len(stored))
	for _, m := range stored {
		idByUID[m.UID] = m.ID
	}
	for i, m := range msgs {
		id := idByUID[uint32(i+1)]
		marks := []struct{ key, value string }{
			{db.ClassificationCategory, m.category},
		}
		if m.needsReply {
			marks = append(marks, struct{ key, value string }{db.ClassificationNeedsReply, "true"})
		}
		if m.urgent {
			marks = append(marks, struct{ key, value string }{db.ClassificationUrgency, "high"})
		}
		if m.important {
			marks = append(marks, struct{ key, value string }{db.ClassificationImportance, "high"})
		}
		for _, mark := range marks {
			if mark.value == "" {
				continue
			}
			if err := database.SetClassificationOverride(id, mark.key, mark.value); err != nil {
				return err
			}
		}
	}
	return nil
}
