package db

import (
	"database/sql"
	"net/mail"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func newTestDB(t *testing.T) *DB {
	t.Helper()
	database, err := openSQLite(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if err := database.init(); err != nil {
		t.Fatal(err)
	}
	return database
}

func TestAddContactUpsertAndNormalize(t *testing.T) {
	d := newTestDB(t)
	id, err := d.AddContact("Bob <BOB@Example.com>", "", "manual")
	if err != nil || id == 0 {
		t.Fatalf("AddContact: id=%d err=%v", id, err)
	}
	got, err := d.ListContacts()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Addr != "bob@example.com" || got[0].DisplayName != "Bob" || got[0].Source != "manual" {
		t.Fatalf("expected normalized bob, got %+v", got)
	}

	again, err := d.AddContact("bob@example.com", "Bobby", "vcard")
	if err != nil {
		t.Fatal(err)
	}
	if again != id {
		t.Fatalf("expected upsert to return same id %d, got %d", id, again)
	}
	got, _ = d.ListContacts()
	if len(got) != 1 || got[0].DisplayName != "Bobby" || got[0].Source != "vcard" {
		t.Fatalf("expected single updated row, got %+v", got)
	}
}

func TestListContactsOrderAndContactAddressesFormat(t *testing.T) {
	d := newTestDB(t)
	_, _ = d.AddContact("zed@example.com", "", "manual")
	_, _ = d.AddContact("Amy <amy@example.com>", "", "manual")
	_, _ = d.AddContact("bob@example.com", "Bob", "manual")

	got, err := d.ListContacts()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 contacts, got %+v", got)
	}
	if got[0].Addr != "amy@example.com" || got[1].Addr != "bob@example.com" || got[2].Addr != "zed@example.com" {
		t.Fatalf("unexpected order: %+v", got)
	}

	addrs, err := d.ContactAddresses()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Amy <amy@example.com>", "Bob <bob@example.com>", "zed@example.com"}
	for i := range want {
		if addrs[i] != want[i] {
			t.Fatalf("addresses[%d] = %q, want %q; all=%v", i, addrs[i], want[i], addrs)
		}
	}
}

func TestUpdateAndDeleteContact(t *testing.T) {
	d := newTestDB(t)
	id, _ := d.AddContact("temp@example.com", "Temp", "manual")
	if err := d.UpdateContact(id, "Perm <PERM@example.com>", ""); err != nil {
		t.Fatal(err)
	}
	got, _ := d.ListContacts()
	if len(got) != 1 || got[0].Addr != "perm@example.com" || got[0].DisplayName != "Perm" {
		t.Fatalf("update failed: %+v", got)
	}
	if err := d.DeleteContact(id); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.ListContacts(); len(got) != 0 {
		t.Fatalf("delete failed: %+v", got)
	}
}

func TestContactMetadataPersistsThroughAddAndUpdate(t *testing.T) {
	d := newTestDB(t)
	id, err := d.AddContactWithMetadata("alex@example.com", "Alex", "manual", ContactMetadata{
		Phone:        "555-0100",
		Organization: "Example Co",
		Title:        "Engineer",
		Note:         "Met at conf",
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := d.ListContacts()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Phone != "555-0100" || got[0].Organization != "Example Co" || got[0].Title != "Engineer" || got[0].Note != "Met at conf" {
		t.Fatalf("metadata not saved: %+v", got)
	}

	if err := d.UpdateContactWithMetadata(id, "Alex <alex@example.com>", "Alex Updated", ContactMetadata{
		Phone:        "555-0101",
		Organization: "New Co",
		Title:        "Lead",
		Note:         "Updated note",
	}); err != nil {
		t.Fatal(err)
	}
	got, _ = d.ListContacts()
	if len(got) != 1 || got[0].DisplayName != "Alex Updated" || got[0].Phone != "555-0101" || got[0].Organization != "New Co" || got[0].Title != "Lead" || got[0].Note != "Updated note" {
		t.Fatalf("metadata not updated: %+v", got)
	}
}

func TestUpdateContactPreservesMetadata(t *testing.T) {
	d := newTestDB(t)
	id, err := d.AddContactWithMetadata("meta@example.com", "Meta", "manual", ContactMetadata{
		Phone:        "555-0100",
		Organization: "Example Co",
		Title:        "Engineer",
		Note:         "Met at conf",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateContact(id, "Renamed <renamed@example.com>", ""); err != nil {
		t.Fatal(err)
	}
	got, err := d.ListContacts()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Addr != "renamed@example.com" || got[0].DisplayName != "Renamed" {
		t.Fatalf("basic update failed: %+v", got)
	}
	if got[0].Phone != "555-0100" || got[0].Organization != "Example Co" || got[0].Title != "Engineer" || got[0].Note != "Met at conf" {
		t.Fatalf("metadata was not preserved: %+v", got[0])
	}
}

func TestSeenAddressesDedupesAndExcludesContacts(t *testing.T) {
	d := newTestDB(t)
	accountID, _ := d.AddAccount("", "Acct", "")
	mailboxID, _ := d.UpsertMailbox(Mailbox{AccountID: accountID, Name: "INBOX"})
	_ = d.UpsertMessage(Message{
		MailboxID: mailboxID,
		UID:       1,
		From:      "Carol <CAROL@example.com>",
		To:        "Alice <alice@example.com>, bob@example.com",
		CC:        "carol@example.com",
	})
	_ = d.UpsertMessage(Message{
		MailboxID: mailboxID,
		UID:       2,
		From:      "Bob <BOB@example.com>",
		To:        "dave@example.com",
	})
	_, _ = d.AddContact("alice@example.com", "Alice", "manual")

	seen, err := d.SeenAddresses()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range seen {
		got = append(got, c.Addr+"|"+c.DisplayName)
	}
	want := map[string]bool{
		"bob@example.com|Bob":     true,
		"carol@example.com|Carol": true,
		"dave@example.com|":       true,
	}
	if len(got) != len(want) {
		t.Fatalf("unexpected seen addresses: %v", got)
	}
	for _, item := range got {
		if !want[item] {
			t.Fatalf("unexpected seen address %q in %v", item, got)
		}
	}
}

func TestAutocompleteAddressesContactsFirstThenSeenNoDupes(t *testing.T) {
	d := newTestDB(t)
	accountID, _ := d.AddAccount("", "Acct", "")
	mailboxID, _ := d.UpsertMailbox(Mailbox{AccountID: accountID, Name: "INBOX"})
	_ = d.UpsertMessage(Message{
		MailboxID: mailboxID,
		UID:       1,
		From:      "Carol <carol@example.com>",
		To:        "Alice <alice@example.com>",
	})
	_, _ = d.AddContact("alice@example.com", "Alice", "manual")

	got, err := d.AutocompleteAddresses()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Alice <alice@example.com>", "Carol <carol@example.com>"}
	if len(got) != len(want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected %v, got %v", want, got)
		}
	}
}

func TestInitMigratesLegacyAutoContactsToCuratedSchema(t *testing.T) {
	database, err := openSQLite(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	if _, err := database.Exec(`
		CREATE TABLE contacts (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			addr         TEXT    NOT NULL UNIQUE,
			display_name TEXT    NOT NULL DEFAULT '',
			status       TEXT    NOT NULL DEFAULT 'pending',
			source       TEXT    NOT NULL DEFAULT 'auto',
			use_count    INTEGER NOT NULL DEFAULT 0,
			last_used    INTEGER NOT NULL DEFAULT 0,
			created_at   INTEGER NOT NULL DEFAULT 0
		);
		INSERT INTO contacts (addr, display_name, status, source, created_at) VALUES
			('auto@example.com', 'Auto', 'pending', 'auto', 100),
			('manual@example.com', 'Manual', 'approved', 'manual', 200),
			('vcard@example.com', 'VCard', 'approved', 'vcard', 300);
	`); err != nil {
		t.Fatal(err)
	}

	if err := database.init(); err != nil {
		t.Fatal(err)
	}

	cols := contactTestColumns(t, database)
	for _, legacy := range []string{"status", "use_count", "last_used"} {
		if cols[legacy] {
			t.Fatalf("legacy column %q still exists after migration: %v", legacy, cols)
		}
	}
	for _, added := range []string{"phone", "organization", "title", "note"} {
		if !cols[added] {
			t.Fatalf("metadata column %q missing after migration: %v", added, cols)
		}
	}

	got, err := database.ListContacts()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected only curated contacts, got %+v", got)
	}
	for _, c := range got {
		if c.Addr == "auto@example.com" {
			t.Fatalf("auto-captured contact survived migration: %+v", got)
		}
	}
}

func contactTestColumns(t *testing.T, database *DB) map[string]bool {
	t.Helper()
	rows, err := database.Query(`PRAGMA table_info(contacts)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var defaultValue sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk); err != nil {
			t.Fatal(err)
		}
		cols[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return cols
}

// Adding an address that is already saved, without a name, must not erase the
// saved name; a new nonempty name still replaces it.
func TestAddContactKeepsSavedNameWhenNoneGiven(t *testing.T) {
	d := newTestDB(t)
	id, _ := d.AddContact("ann@example.com", "Ann Lee", "manual")
	if _, err := d.AddContact("ann@example.com", "", "manual"); err != nil {
		t.Fatal(err)
	}
	if got := contactName(t, d, id); got != "Ann Lee" {
		t.Fatalf("unnamed re-add erased the name: got %q", got)
	}
	if _, err := d.AddContactWithMetadata("ann@example.com", "  ", "manual", ContactMetadata{Phone: "555"}); err != nil {
		t.Fatal(err)
	}
	if got := contactName(t, d, id); got != "Ann Lee" {
		t.Fatalf("blank name with metadata erased the name: got %q", got)
	}
	if _, err := d.AddContact("ann@example.com", "Ann Smith", "manual"); err != nil {
		t.Fatal(err)
	}
	if got := contactName(t, d, id); got != "Ann Smith" {
		t.Fatalf("explicit new name not applied: got %q", got)
	}
}

// Clearing a name is an explicit edit, separate from the additive upsert.
func TestUpdateContactCanStillClearName(t *testing.T) {
	d := newTestDB(t)
	id, _ := d.AddContact("ann@example.com", "Ann Lee", "manual")
	if err := d.UpdateContact(id, "ann@example.com", ""); err != nil {
		t.Fatal(err)
	}
	if got := contactName(t, d, id); got != "" {
		t.Fatalf("explicit edit should clear the name, got %q", got)
	}
}

func contactName(t *testing.T, d *DB, id int64) string {
	t.Helper()
	var name string
	if err := d.QueryRow(`SELECT display_name FROM contacts WHERE id = ?`, id).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestFormatMailboxIsAlwaysOneAddress(t *testing.T) {
	for _, name := range []string{"", "Bob", "Bob <evil@a.test>, Bob", `Bob" <evil@a.test>, "Bob`, `a\`, "evil@a.test, Bob"} {
		for _, addr := range []string{"bob@friend.test", "evil@a.test, bob@friend.test", "x> , <evil@a.test>, <bob@friend.test",
			`a"b@friend.test`, `a\@friend.test`, `"a" <evil@a.test>, "b"@friend.test`, "bob@friend.test, evil", "bob@friend.test> <evil"} {
			got := FormatMailbox(name, addr)
			if list, err := mail.ParseAddressList(got); err != nil || len(list) != 1 {
				t.Errorf("FormatMailbox(%q, %q) = %q: %d addresses, %v", name, addr, got, len(list), err)
			}
		}
	}
	for _, addr := range []string{"bob@friend.test", `"a b"@friend.test`, "bob@[127.0.0.1]", "DOMAIN\\bob", "a..b@friend.test", "@"} {
		if got := FormatMailbox("", addr); got != addr {
			t.Errorf("FormatMailbox changed %q to %q", addr, got)
		}
	}
}

func TestFormatMailboxQuotesSpecials(t *testing.T) {
	cases := []struct{ name, want string }{
		{"", "j@example.com"},
		{"John Doe", "John Doe <j@example.com>"},
		{"José Müller", "José Müller <j@example.com>"},
		{"Doe, John", `"Doe, John" <j@example.com>`},
		{`Say "hi"`, `"Say \"hi\"" <j@example.com>`},
	}
	for _, tc := range cases {
		got := FormatMailbox(tc.name, "j@example.com")
		if got != tc.want {
			t.Errorf("FormatMailbox(%q) = %q, want %q", tc.name, got, tc.want)
		}
		parsed, err := mail.ParseAddress(got)
		if err != nil {
			t.Errorf("FormatMailbox(%q) = %q does not parse: %v", tc.name, got, err)
		} else if parsed.Name != tc.name || parsed.Address != "j@example.com" {
			t.Errorf("round trip of %q gave %+v", tc.name, parsed)
		}
	}
}
