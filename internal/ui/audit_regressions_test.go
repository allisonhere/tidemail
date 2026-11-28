package ui

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/allisonhere/tidemail/internal/mailapp"
	"github.com/allisonhere/tidemail/internal/plugin"
	"github.com/allisonhere/tidemail/internal/smtp"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

func TestDraftAutosavesSenderAliasAndPGP(t *testing.T) {
	m, database, _ := newAnnotationDBModel(t, t.TempDir(), 0)
	t.Cleanup(m.sessions.Close)
	account := config.AccountConfig{ID: "one", Name: "One", User: "one@example.com", Aliases: "alias@example.com"}
	m.cfg.Accounts = []config.AccountConfig{account}
	m.compose = NewCompose(account, m.cfg.Accounts, nil)
	m.compose.bodyInput.SetValue("draft body")
	m.overlay = overlayCompose
	initial := m.saveDraftCmd()
	next, _ := m.Update(initial())
	m = next.(Model)

	m.compose.senderPickerOpen = true
	m.compose.senderCursor = 1
	next, save := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if save == nil {
		t.Fatal("changing only the From alias must autosave")
	}
	next, _ = m.Update(save())
	m = next.(Model)

	root := t.TempDir()
	installPrepPlugin(t, root, "{}")
	manager, err := plugin.Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	m.SetPlugins(manager, root, nil)
	for _, key := range []rune{'e', 's'} {
		next, save = m.Update(altKey(key))
		m = next.(Model)
		if save == nil {
			t.Fatalf("changing only PGP %c must autosave", key)
		}
		next, _ = m.Update(save())
		m = next.(Model)
	}

	saved, err := database.GetDraft(m.compose.draftID)
	if err != nil {
		t.Fatal(err)
	}
	reopened := NewComposeFromDraft(saved, m.cfg.Accounts, nil)
	if reopened.senderFrom != "alias@example.com" || !reopened.pgpEncrypt || !reopened.pgpSign {
		t.Fatalf("reopened with From=%q, sign=%v, encrypt=%v", reopened.senderFrom, reopened.pgpSign, reopened.pgpEncrypt)
	}
}

func TestEditOutboxKeepsSigningInsideEncryption(t *testing.T) {
	m, database, _ := newAnnotationDBModel(t, t.TempDir(), 0)
	t.Cleanup(m.sessions.Close)
	account := config.AccountConfig{ID: "one", Name: "One", User: "ann@example.com"}
	m.cfg.Accounts = []config.AccountConfig{account}
	protected, err := mailapp.Protect(context.Background(), func(_ context.Context, req plugin.PrepareRequest) (plugin.PrepareResult, error) {
		if !req.Sign || !req.Encrypt {
			t.Fatal("expected signing and encryption")
		}
		return plugin.PrepareResult{Encrypted: []byte(armoredForTest)}, nil
	}, smtp.OutgoingMessage{From: account.User, To: []string{"bob@example.com"}, Body: "hello"}, true, true)
	if err != nil {
		t.Fatal(err)
	}
	id, err := mailapp.Enqueue(database, m.cfg, account, protected, db.Draft{To: "bob@example.com", BodyText: "hello"}, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	item, err := database.GetOutbox(id)
	if err != nil {
		t.Fatal(err)
	}
	next, _ := m.editOutboxItem(item)
	m = next.(Model)
	if m.overlay != overlayCompose || !m.compose.pgpSign || !m.compose.pgpEncrypt {
		t.Fatal("opening the outbox item must keep both toggles")
	}
	draft, err := database.GetDraft(m.compose.draftID)
	if err != nil {
		t.Fatal(err)
	}
	if !draft.PGPSign || !draft.PGPEncrypt {
		t.Fatal("the atomic Outbox-to-Drafts edit must persist both toggles")
	}
}

func TestClosingBccOnlyComposePromptsToSave(t *testing.T) {
	m := mouseTestModel(t)
	m.compose = NewCompose(config.AccountConfig{}, nil, nil)
	m.compose.bccInput.SetValue("recipient@example.com")
	m.overlay = overlayCompose
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if next.(Model).overlay != overlayDraftCloseConfirm {
		t.Fatal("a draft with a Bcc recipient must be offered for saving")
	}
}

func TestComposeFooterClickRunsActions(t *testing.T) {
	m := mouseTestModel(t)
	m.compose = NewCompose(config.AccountConfig{}, nil, nil)
	m.overlay = overlayCompose
	view := m.View()
	for _, action := range []string{"Maximize", "Cancel"} {
		t.Run(action, func(t *testing.T) {
			for y, line := range strings.Split(ansi.Strip(view), "\n") {
				if offset := strings.Index(line, action); offset >= 0 {
					next, _ := m.Update(leftClick(ansi.StringWidth(line[:offset]), y))
					n := next.(Model)
					if action == "Maximize" && !n.compose.maximized || action == "Cancel" && n.overlay != overlayNone {
						t.Fatalf("clicking %s did not run its action", action)
					}
					return
				}
			}
			t.Fatalf("missing visible %s hint", action)
		})
	}
}

func TestStatusBarRemainsVisibleAndClickableInShortTerminal(t *testing.T) {
	m := mouseTestModel(t)
	for _, height := range []int{4, 8, 10, 12} {
		next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: height})
		m = next.(Model)
		click := clickStatusHit(t, m, "hint:S")
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		if click.Y != height-1 || len(lines) != height || !strings.Contains(lines[height-1], "settings") {
			t.Fatalf("at height %d, Settings should be visible on its click row", height)
		}
		next, _ = m.Update(click)
		if next.(Model).overlay != overlaySettings {
			t.Fatalf("at height %d, clicking visible Settings did not open it", height)
		}
	}
}

func TestEditingSearchShowsOnlyApplicableStatusActions(t *testing.T) {
	m := mouseTestModel(t)
	m.searchMode, m.searchEditing = true, true
	m.searchQuery = "invoice"
	m.searchInput.SetValue(m.searchQuery)
	view := m.View()
	if strings.Contains(ansi.Strip(view), "S settings") {
		t.Fatal("search editing must hide the Settings hint")
	}
	for _, hit := range m.statusHits.hits {
		if hit.id == "hint:S" {
			t.Fatal("search editing must clear the Settings click target")
		}
	}
	click := clickStatusHit(t, m, "hint:enter")
	next, _ := m.Update(click)
	if n := next.(Model); n.searchEditing || n.searchQuery != "invoice" {
		t.Fatal("clicking Enter must finish editing without changing the query")
	}
}

func TestSearchWaitsForCurrentQueryBeforeShowingNoResults(t *testing.T) {
	m, _, _ := newAnnotationDBModel(t, t.TempDir(), 0)
	t.Cleanup(m.sessions.Close)
	m.initialLoading = false
	m.searchMode, m.searchEditing = true, true
	next, first := m.handleSearchCharacter("invoice")
	next, _ = next.(Model).handleSearchCharacter("other")
	next, recent := next.(Model).handleSearchCharacter("invoice")
	next, _ = next.(Model).Update(first())
	pending := ansi.Strip(next.(Model).View())
	if !strings.Contains(pending, "Searching mail") || strings.Contains(pending, "no results") {
		t.Fatal("stale results must not replace the loading state of the current query")
	}
	next, _ = next.(Model).Update(recent())
	if !strings.Contains(ansi.Strip(next.(Model).View()), "no results") {
		t.Fatal("expected the completed empty state")
	}
}

func TestServerSearchFindsAndCachesUncachedMail(t *testing.T) {
	backend := imapmemserver.New()
	user := imapmemserver.NewUser("test", "password")
	backend.AddUser(user)
	for _, folder := range []string{"INBOX", "Archive"} {
		if err := user.Create(folder, nil); err != nil {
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
	m.initialLoading = false
	account := config.AccountConfig{Name: "Personal", IMAPHost: "127.0.0.1", IMAPPort: listener.Addr().(*net.TCPAddr).Port, User: "test", Password: "password"}
	m.cfg.Accounts = []config.AccountConfig{account}
	archive := db.Mailbox{AccountID: m.accounts[0].ID, Name: "Archive", Delimiter: "/"}
	archive.ID, err = database.UpsertMailbox(archive)
	if err != nil {
		t.Fatal(err)
	}
	m.mailboxes = append(m.mailboxes, archive)
	client := imapClient.New(account)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	raw := []byte("From: a@example.com\r\nSubject: archival invoice\r\nMessage-ID: <old@example.com>\r\n\r\nold body\r\n")
	if err := client.AppendWithFlags(ctx, "Archive", raw, time.Unix(1000, 0)); err != nil {
		t.Fatal(err)
	}

	m.searchMode, m.searchEditing = true, true
	m.cfg.Display.MouseSupport = true
	next, load := m.handleSearchCharacter("archival invoice")
	next, _ = next.(Model).Update(load())
	m = next.(Model)
	if len(m.messages) != 0 {
		t.Fatal("mail should start uncached")
	}

	next, search := m.Update(clickStatusHit(t, m, "hint:ctrl+g"))
	m = next.(Model)
	if search == nil || m.serverSearchCancel == nil {
		t.Fatal("server search did not start from its clickable hint")
	}
	for _, cmd := range search().(tea.BatchMsg) {
		if result, ok := cmd().(serverSearchDone); ok {
			next, load = m.Update(result)
			m = next.(Model)
		}
	}
	if load == nil {
		t.Fatal("server search did not reload results")
	}
	next, _ = m.Update(load())
	m = next.(Model)
	if len(m.messages) != 1 || m.messages[0].Subject != "archival invoice" || m.messages[0].MailboxID != archive.ID || m.messages[0].Read {
		t.Fatalf("unexpected server search results: %+v, status %q", m.messages, m.statusMsg)
	}
	if _, err := database.GetMessage(m.messages[0].ID); err != nil {
		t.Fatal(err)
	}
	if floor, err := database.OldestMessageUID(archive.ID); err != nil || floor != 0 {
		t.Fatalf("a search result became the backfill cursor: uid=%d err=%v", floor, err)
	}

	for i := 1; i <= serverSearchLimit+1; i++ {
		raw := []byte(fmt.Sprintf("From: a@example.com\r\nSubject: archival invoice %d\r\nMessage-ID: <extra-%d@example.com>\r\n\r\nbody\r\n", i, i))
		if err := client.AppendWithFlags(ctx, "Archive", raw, time.Unix(int64(1000+i), 0)); err != nil {
			t.Fatal(err)
		}
	}
	matches, capped, err := searchServerFolder(ctx, database, m.sessions, serverSearchFolder{archive, account}, "archival invoice")
	if err != nil || !capped || len(matches) != serverSearchLimit {
		t.Fatalf("limited server search returned %d matches, capped=%v, err=%v", len(matches), capped, err)
	}
	latest, err := database.GetMessage(matches[0].id)
	if err != nil || latest.Subject != fmt.Sprintf("archival invoice %d", serverSearchLimit+1) {
		t.Fatalf("expected the newest match first, got %q, err=%v", latest.Subject, err)
	}
}
