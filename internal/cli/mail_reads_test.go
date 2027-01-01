package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

func mailReadFixture(t *testing.T) int64 {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	account, err := database.AddAccount("account-stable", "Personal", "")
	if err != nil {
		t.Fatal(err)
	}
	mailbox, err := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	if err = database.UpsertMessage(db.Message{MailboxID: mailbox, UID: 42, Subject: "Invoice", From: "sender@example.com", BodyText: "private invoice details", BodyHTML: "<p>private</p>", Summary: "private summary", Date: time.Unix(100, 0)}); err != nil {
		t.Fatal(err)
	}
	id, err := database.MessageIDByUID(mailbox, 42)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func TestMailReadsMetadataAndExplicitBody(t *testing.T) {
	id := mailReadFixture(t)
	var out, diagnostics bytes.Buffer
	if code := RunMailRead("messages", []string{"list", "--unread", "--json"}, &out, &diagnostics); code != 0 {
		t.Fatalf("%d: %s", code, diagnostics.String())
	}
	if strings.Contains(out.String(), "private") || strings.Contains(out.String(), "body_text") || strings.Contains(out.String(), "\x1b") {
		t.Fatalf("unsafe metadata: %s", out.String())
	}
	var envelope struct {
		SchemaVersion int  `json:"schema_version"`
		OK            bool `json:"ok"`
		Data          struct {
			Items []struct {
				ID        string `json:"id"`
				AccountID string `json:"account_id"`
			}
		}
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.SchemaVersion != 1 || !envelope.OK || len(envelope.Data.Items) != 1 || envelope.Data.Items[0].AccountID != "account-stable" {
		t.Fatalf("unexpected output: %s", out.String())
	}
	out.Reset()
	if code := RunMailRead("messages", []string{"read", fmt.Sprintf("cache:%d", id), "--json"}, &out, &diagnostics); code != 0 || !strings.Contains(out.String(), "private invoice details") {
		t.Fatalf("explicit read: %d %s", code, out.String())
	}
	out.Reset()
	if code := RunMailRead("messages", []string{"read", fmt.Sprint(id), "--agent", "--json"}, &out, &diagnostics); code != 3 || !strings.Contains(out.String(), "permission_denied") || strings.Contains(out.String(), "private") {
		t.Fatalf("agent read: %d %s", code, out.String())
	}
}

// A match, or even the total, tells an agent whether a body contains a word, so
// body text is searched only with messages.read.
func TestAgentSearchMatchesBodiesOnlyWithReadPermission(t *testing.T) {
	mailReadFixture(t)
	total := func(t *testing.T, args ...string) int {
		t.Helper()
		var out, diagnostics bytes.Buffer
		if code := RunMailRead("messages", append([]string{"search", "--json"}, args...), &out, &diagnostics); code != 0 {
			t.Fatalf("%q: %d %s %s", args, code, out.String(), diagnostics.String())
		}
		var envelope struct {
			Data struct {
				Items []json.RawMessage `json:"items"`
				Total int               `json:"total"`
			} `json:"data"`
		}
		if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		if len(envelope.Data.Items) != envelope.Data.Total {
			t.Fatalf("%q: %d items, total %d", args, len(envelope.Data.Items), envelope.Data.Total)
		}
		return envelope.Data.Total
	}
	bodyQueries := [][]string{
		{"details"}, {"det"}, {"det*"}, {"details", "--exact"}, {`"private invoice"`},
		{"invoice details"}, {"details invoice"}, {"from:sender details"}, {"details", "--dedupe"},
		{"details", "--mailbox", "INBOX"}, {"details", "--sort", "relevance"},
		{`x" OR body_text : "details`}, {"body_text:details"}, {"details) OR (details"},
	}
	for _, q := range bodyQueries {
		if n := total(t, append(q, "--agent")...); n != 0 {
			t.Errorf("agent search %q matched the body", q)
		}
	}
	for _, q := range []string{"invoice", "inv", "sender", "from:sender invoice", "subject:invoice", ""} {
		if n := total(t, q, "--agent"); n != 1 {
			t.Errorf("agent search %q = %d, want 1", q, n)
		}
	}
	if n := total(t, "details"); n != 1 {
		t.Errorf("search outside agent mode = %d, want 1", n)
	}
	t.Setenv(agentEnv, "1")
	if n := total(t, "details", "--agent=false"); n != 0 {
		t.Error("forced agent mode matched the body")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.AgentPermissions = []string{"messages.search", "messages.read"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if n := total(t, "details"); n != 1 {
		t.Errorf("agent search with messages.read = %d, want 1", n)
	}
}

func TestMailReadsSearchAndPagination(t *testing.T) {
	mailReadFixture(t)
	var out, diagnostics bytes.Buffer
	if code := RunMailRead("messages", []string{"search", "invoice", "--agent", "--json", "--offset", "1"}, &out, &diagnostics); code != 0 || !strings.Contains(out.String(), `"items":[]`) || !strings.Contains(out.String(), `"total":1`) {
		t.Fatalf("search: %d %s %s", code, out.String(), diagnostics.String())
	}
	out.Reset()
	if code := RunMailRead("messages", []string{"list", "--limit", "0", "--json"}, &out, &diagnostics); code != 2 || !strings.Contains(out.String(), "invalid_arguments") {
		t.Fatalf("invalid pagination: %d %s", code, out.String())
	}
}
func TestMailSearchPhrasesPrefixesAndExact(t *testing.T) {
	mailReadFixture(t)
	for _, tc := range []struct {
		query string
		exact bool
		total int
	}{
		{"invo", false, 1}, // the last word is still a prefix
		{"invo", true, 0},  // --exact: whole words only
		{"invo*", true, 1}, // an explicit * is a prefix either way
		{"invo private", false, 0},
		{"private invo", false, 1},
		{"private details", false, 1},
		{"private details", true, 1},
		{`"private details"`, false, 0}, // words are not adjacent
		{`"private invoice" details`, false, 1},
		{`"private invo"`, false, 0}, // a phrase is not a prefix
		{`"private invo"*`, false, 1},
		{`subject:invoice "invoice details"`, false, 1},
		{`""`, false, 1}, // an empty query matches everything in scope
		// Punctuation-only terms index nothing and must not empty the search.
		{"invoice - details", false, 1},
		{"invoice * details", false, 1},
		{`invoice "" details`, false, 1},
		// Field values follow the same prefix rules as words.
		{"subject:invo", false, 1},
		{"subject:invo", true, 0},
		{"subject:invo*", true, 1},
		{"subject:invo* details", false, 1},
		{"from:send", true, 0},
		{"from:send*", true, 1},
	} {
		name := tc.query
		if tc.exact {
			name += " --exact"
		}
		t.Run(name, func(t *testing.T) {
			args := []string{"search", tc.query, "--json"}
			if tc.exact {
				args = append(args, "--exact")
			}
			var out, diagnostics bytes.Buffer
			code := RunMailRead("messages", args, &out, &diagnostics)
			var result struct {
				Data struct{ Total int }
			}
			if code != 0 || json.Unmarshal(out.Bytes(), &result) != nil || result.Data.Total != tc.total {
				t.Fatalf("want %d matches, got exit %d: %s %s", tc.total, code, out.String(), diagnostics.String())
			}
		})
	}
	var out, diagnostics bytes.Buffer
	if code := RunMailRead("messages", []string{"list", "--exact"}, &out, &diagnostics); code != 2 {
		t.Fatalf("--exact must be rejected outside search, got %d", code)
	}
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	messages, err := database.SearchAllMessages("invo", false)
	if err != nil || len(messages) != 1 {
		t.Fatalf("interactive search should still match the prefix: got %d messages, err %v", len(messages), err)
	}
}

func TestOutboxListReturnsQueuedMetadataOnly(t *testing.T) {
	mailReadFixture(t)
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	id, err := database.EnqueueOutbox(db.OutboxItem{
		AccountConfigID: "account-stable",
		Subject:         "Queued",
		Recipients:      "hidden@example.com",
		MessageJSON:     []byte(`{"body":"private"}`),
		DraftJSON:       []byte(`{}`),
		LastError:       "private",
		MaxAttempts:     3,
	})
	if err != nil {
		t.Fatal(err)
	}
	database.Close()
	var out, diagnostics bytes.Buffer
	if code := RunMailRead("outbox", []string{"list", "--json"}, &out, &diagnostics); code != 0 {
		t.Fatalf("outbox list: %d %s", code, diagnostics.String())
	}
	var envelope struct {
		OK   bool `json:"ok"`
		Data struct {
			Items []struct {
				ID        int64  `json:"id"`
				AccountID string `json:"account_id"`
				State     string `json:"state"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK || len(envelope.Data.Items) != 1 {
		t.Fatalf("outbox list = %s", out.String())
	}
	item := envelope.Data.Items[0]
	if item.ID != id || item.AccountID != "account-stable" || item.State != "queued" {
		t.Fatalf("unexpected outbox item: %+v", item)
	}
	if strings.Contains(out.String(), "hidden@example.com") || strings.Contains(out.String(), "private") {
		t.Fatalf("outbox list leaked payload: %s", out.String())
	}
}

func TestOutboxReadsHidePayloadAndBCC(t *testing.T) {
	mailReadFixture(t)
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	id, err := database.EnqueueOutbox(db.OutboxItem{AccountConfigID: "account-stable", Subject: "Queued", Recipients: "hidden@example.com", MessageJSON: []byte(`{"body":"private"}`), DraftJSON: []byte(`{}`), LastError: "private", MaxAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	database.Close()
	var out, diagnostics bytes.Buffer
	if code := RunMailRead("outbox", []string{"status", fmt.Sprint(id), "--json"}, &out, &diagnostics); code != 0 || !strings.Contains(out.String(), `"state":"queued"`) || strings.Contains(out.String(), "private") || strings.Contains(out.String(), "hidden@example.com") {
		t.Fatalf("outbox: %d %s", code, out.String())
	}
}
func TestMailReadHelpAndUnknownSubcommand(t *testing.T) {
	var out, diagnostics bytes.Buffer
	if code := RunMailRead("accounts", []string{"--help"}, &out, &diagnostics); code != 0 || !strings.Contains(out.String(), "Usage:") {
		t.Fatalf("help: %d %s", code, out.String())
	}
	out.Reset()
	if code := RunMailRead("accounts", []string{"delete", "--json"}, &out, &diagnostics); code != 2 || !strings.Contains(out.String(), "invalid_arguments") {
		t.Fatalf("unknown: %d %s", code, out.String())
	}
}

func TestMailReadPlainOutputEscapesTerminalControls(t *testing.T) {
	var out bytes.Buffer
	code := readSuccess(&out, false, map[string]any{"items": []map[string]any{{"id": "cache:1", "subject": "Hello\x1b[2J\nforged row", "from": "sender\x1b]0;injected\a"}}})
	if code != 0 || strings.ContainsAny(out.String(), "\x1b\a") || strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("unsafe terminal output: %q", out.String())
	}
}

func TestMailReadPagesKeepAccountIdentity(t *testing.T) {
	first := mailReadFixture(t)
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	account, err := database.AddAccount("second-stable", "Personal", "")
	if err != nil {
		t.Fatal(err)
	}
	mailbox, err := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	if err = database.UpsertMessage(db.Message{MailboxID: mailbox, UID: 42, Subject: "Invoice second", BodyText: "private", Date: time.Unix(200, 0)}); err != nil {
		t.Fatal(err)
	}
	second, err := database.MessageIDByUID(mailbox, 42)
	if err != nil {
		t.Fatal(err)
	}
	page, total, err := database.SearchAllMessagesPage("invoice", false, 1, 1)
	if err != nil || total != 2 || len(page) != 1 || page[0].ID != second {
		t.Fatalf("page %v total %d error %v", page, total, err)
	}
	database.Close()
	var out, diagnostics bytes.Buffer
	if code := RunMailRead("messages", []string{"read", fmt.Sprintf("cache:%d", second), "--json"}, &out, &diagnostics); code != 0 || !strings.Contains(out.String(), `"account_id":"second-stable"`) || strings.Contains(out.String(), `"account_id":"account-stable"`) {
		t.Fatalf("cross-account identity: %d %s", code, out.String())
	}
	out.Reset()
	if code := RunMailRead("messages", []string{"list", "--limit", "1", "--offset", "1", "--json"}, &out, &diagnostics); code != 0 || !strings.Contains(out.String(), `"total":2`) || !strings.Contains(out.String(), fmt.Sprintf(`"id":"cache:%d"`, first)) || strings.Contains(out.String(), `Invoice second`) {
		t.Fatalf("bounded page %d %s", code, out.String())
	}
}

func TestScopedReadsAndMailboxDiscovery(t *testing.T) {
	mailReadFixture(t)
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	account, err := database.AddAccount("work", "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "INBOX.Course", DisplayName: "Course", Delimiter: "."})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if err := database.UpsertMessage(db.Message{MailboxID: folder, UID: uint32(i), Subject: "Lecture", Date: time.Unix(int64(200+i), 0)}); err != nil {
			t.Fatal(err)
		}
	}
	database.Close()
	for _, args := range [][]string{
		{"list", "--mailbox", "Course", "--account", "work", "--limit", "1", "--offset", "1", "--json"},
		{"search", "", "--mailbox", "INBOX.Course", "--limit=1", "--offset=1", "--json"},
		{"list", "--account", "work", "--limit=1", "--offset=1", "--json"},
	} {
		var out, diagnostics bytes.Buffer
		if code := RunMailRead("messages", args, &out, &diagnostics); code != 0 || !strings.Contains(out.String(), `"total":3`) || strings.Contains(out.String(), "Invoice") {
			t.Fatalf("%v: %d %s %s", args, code, out.String(), diagnostics.String())
		}
	}
	var out, diagnostics bytes.Buffer
	if code := RunMailRead("mailboxes", []string{"list", "--account", "work", "--agent", "--json"}, &out, &diagnostics); code != 0 || !strings.Contains(out.String(), `"cached":3`) || !strings.Contains(out.String(), `"mailbox_display":"Course"`) || strings.Contains(out.String(), "account-stable") {
		t.Fatalf("mailboxes: %d %s %s", code, out.String(), diagnostics.String())
	}
}

func TestMailboxDiscoveryReportsServerCount(t *testing.T) {
	mailReadFixture(t)
	at := time.Unix(1_700_000_000, 0)
	func() {
		database, err := db.Open()
		if err != nil {
			t.Fatal(err)
		}
		// Closed before the CLI opens the database, and also on t.Fatal.
		defer database.Close()
		account, err := database.AddAccount("work", "Work", "")
		if err != nil {
			t.Fatal(err)
		}
		observed, err := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "Observed"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "Unseen"}); err != nil {
			t.Fatal(err)
		}
		if err := database.SetMailboxServerCount(observed, 5, at); err != nil {
			t.Fatal(err)
		}
	}()
	// UTC whatever the machine's time zone.
	want := "2023-11-14T22:13:20Z"
	var out, diagnostics bytes.Buffer
	if code := RunMailRead("mailboxes", []string{"list", "--account", "work", "--json"}, &out, &diagnostics); code != 0 {
		t.Fatalf("mailboxes: %d %s", code, diagnostics.String())
	}
	var page struct {
		Data struct {
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &page); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	got := map[string]map[string]any{}
	for _, item := range page.Data.Items {
		got[item["name"].(string)] = item
	}
	if o := got["Observed"]; o["server_count"] != float64(5) || o["server_count_at"] != want || o["cached"] != float64(0) {
		t.Fatalf("observed mailbox: %v", o)
	}
	if u, ok := got["Unseen"]; !ok || u["server_count"] != nil || u["server_count_at"] != nil {
		t.Fatalf("unobserved mailbox needs null server fields: %v", u)
	}
	out.Reset()
	if code := RunMailRead("mailboxes", []string{"list", "--account", "work"}, &out, &diagnostics); code != 0 || !strings.Contains(out.String(), "cached:0 unread:0 server:5 as_of:"+want) {
		t.Fatalf("plain output: %d %s", code, out.String())
	}
}

func TestReadHTMLFallbackPreservesOriginalBodies(t *testing.T) {
	id := mailReadFixture(t)
	d, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Exec("UPDATE messages SET body_text='', body_html=? WHERE id=?", "<p>Read <a href='https://hidden.invalid'>this label</a></p>", id)
	d.Close()
	if err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := RunMailRead("messages", []string{"read", fmt.Sprint(id), "--json"}, &out, &diag); code != 0 {
		t.Fatalf("%d %s", code, diag.String())
	}
	var envelope struct{ Data map[string]any }
	if err = json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Data["text"] != "Read this label" || envelope.Data["text_source"] != "html" || envelope.Data["body_text"] != "" {
		t.Fatal(out.String())
	}
}

func TestReadThreadAndDedupe(t *testing.T) {
	root := mailReadFixture(t)
	d, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	var mb int64
	if err = d.QueryRow("SELECT mailbox_id FROM messages WHERE id=?", root).Scan(&mb); err != nil {
		t.Fatal(err)
	}
	var account int64
	if err = d.QueryRow("SELECT account_id FROM mailboxes WHERE id=?", mb).Scan(&account); err != nil {
		t.Fatal(err)
	}
	archive, err := d.UpsertMailbox(db.Mailbox{AccountID: account, Name: "Archive"})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []db.Message{
		{MailboxID: mb, UID: 42, MessageID: "<root@test>", Subject: "Invoice", ReplyTo: "reply@test", RawHeaders: "Received: example\r\n", BodyText: "private body", Date: time.Unix(100, 0)},
		{MailboxID: archive, UID: 1, MessageID: "<ROOT@test>", Subject: "Invoice", Date: time.Unix(100, 0)},
		{MailboxID: archive, UID: 2, MessageID: "<reply@test>", InReplyTo: "<root@test>", References: "<root@test>", Subject: "Invoice reply", Date: time.Unix(200, 0)},
		// Empty Message-IDs, with or without brackets, are distinct messages.
		{MailboxID: archive, UID: 3, MessageID: "<>", Subject: "Invoice no id", Date: time.Unix(300, 0)},
		{MailboxID: archive, UID: 4, MessageID: " <> ", Subject: "Invoice no id", Date: time.Unix(400, 0)},
		// Linked to the root only through the reply.
		{MailboxID: archive, UID: 5, MessageID: "<later@test>", References: "<reply@test>", Subject: "Follow-up", Date: time.Unix(500, 0)},
		// Contains "root@test" but is not part of the thread.
		{MailboxID: archive, UID: 6, MessageID: "<xroot@test>", Subject: "Other", Date: time.Unix(600, 0)},
		// Non-ASCII capitals: linked case-insensitively, as in the TUI.
		{MailboxID: archive, UID: 7, MessageID: "<äbc@test>", References: "<later@test>", Subject: "Follow-up", Date: time.Unix(700, 0)},
		{MailboxID: archive, UID: 8, MessageID: "<deep@test>", InReplyTo: "<ÄBC@test>", Subject: "Follow-up", Date: time.Unix(800, 0)},
		// A Message-ID with inner whitespace is invalid, so --dedupe keeps both.
		{MailboxID: archive, UID: 9, MessageID: "<a b@test>", Subject: "Invoice spaced", Date: time.Unix(900, 0)},
		{MailboxID: archive, UID: 10, MessageID: "<a b@test>", Subject: "Invoice spaced", Date: time.Unix(1000, 0)},
	} {
		if err = d.UpsertMessage(m); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = d.SaveAttachment(root, db.Attachment{Filename: "report.txt", ContentType: "text/plain", Data: []byte("secret attachment"), Size: 17}); err != nil {
		t.Fatal(err)
	}
	d.Close()
	run := func(command string, args ...string) map[string]any {
		t.Helper()
		var out, diag bytes.Buffer
		if code := RunMailRead(command, args, &out, &diag); code != 0 {
			t.Fatalf("%v: %d %s %s", args, code, out.String(), diag.String())
		}
		var envelope struct{ Data map[string]any }
		if err = json.Unmarshal(out.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "secret attachment") {
			t.Fatal("attachment contents leaked")
		}
		return envelope.Data
	}
	read := run("messages", "read", fmt.Sprint(root), "--headers", "--json")
	if read["reply_to"] != "reply@test" || read["raw_headers"] != "Received: example\r\n" {
		t.Fatal(read)
	}
	atts := read["attachments"].([]any)
	if len(atts) != 1 || atts[0].(map[string]any)["cached"] != true {
		t.Fatal(atts)
	}
	if _, ok := run("messages", "read", fmt.Sprint(root), "--json")["raw_headers"]; ok {
		t.Fatal("headers returned without flag")
	}
	thread := run("messages", "thread", fmt.Sprint(root), "--agent", "--json")
	if thread["total"] != float64(5) || strings.Contains(fmt.Sprint(thread), "private body") || strings.Contains(fmt.Sprint(thread), "xroot") {
		t.Fatal(thread)
	}
	page := run("messages", "search", "invoice", "--dedupe", "--limit", "1", "--offset", "1", "--json")
	if page["total"] != float64(6) || len(page["items"].([]any)) != 1 {
		t.Fatal(page)
	}
	// Metadata thread access is distinct from read access.
	var out, diag bytes.Buffer
	if code := RunMailRead("messages", []string{"read", fmt.Sprint(root), "--headers", "--agent", "--json"}, &out, &diag); code != 3 {
		t.Fatalf("read capability bypass: %d", code)
	}
}
