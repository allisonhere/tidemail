package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/db"
)

// folderLabelModel is mixedAccountModel plus folders a user included in the
// Unified Inbox and a Sent folder.
func folderLabelModel(t *testing.T) Model {
	t.Helper()
	m := mixedAccountModel(t)
	m.width = 120
	m.mailboxes = append(m.mailboxes,
		db.Mailbox{ID: 30, AccountID: 10, Name: "Lists/golang", DisplayName: "Lists/golang", Delimiter: "/"},
		db.Mailbox{ID: 31, AccountID: 11, Name: "Unbekannt", DisplayName: "Unbekannt", Delimiter: "/"},
		db.Mailbox{ID: 32, AccountID: 10, Name: "Sent", DisplayName: "Sent", Delimiter: "/", Flags: []string{`\Sent`}},
	)
	m.filteredMessages = []db.Message{
		{ID: 1, MailboxID: 20, Subject: "Inbox mail", Date: time.Now()},
		{ID: 2, MailboxID: 30, Subject: "Generic constraints", Date: time.Now()},
		{ID: 3, MailboxID: 31, Subject: "Unknown sender", Date: time.Now()},
		{ID: 4, MailboxID: 32, Subject: "My question", Date: time.Now()},
	}
	m.messageCursor = 0
	return m
}

func listPane(m Model) string { return ansi.Strip(m.renderMessagesPane()) }

// Rows from folders included in the Unified Inbox name their folder (its last
// path segment) before the date; Inbox rows carry no label (#245).
func TestUnifiedInboxRowsNameTheirFolder(t *testing.T) {
	m := folderLabelModel(t)
	view := listPane(m)
	if line := lineContaining(t, view, "Generic constraints"); !strings.Contains(line, "golang ") || strings.Contains(line, "Lists/") {
		t.Fatalf("included folder row should end in its short name: %q", line)
	}
	if line := lineContaining(t, view, "Unknown sender"); !strings.Contains(line, "Unbekannt ") {
		t.Fatalf("included folder row lacks its label: %q", line)
	}
	if line := lineContaining(t, view, "Inbox mail"); strings.Contains(line, "INBOX") || strings.Count(line, "Inbox") != 1 {
		t.Fatalf("an Inbox row should have no folder label: %q", line)
	}
	// The cursor row (Inbox mail) and the others keep their label too.
	m.messageCursor = 1
	if line := lineContaining(t, listPane(m), "Generic constraints"); !strings.Contains(line, "golang ") {
		t.Fatalf("the cursor row lost its label: %q", line)
	}
}

// In Waiting on Them, your own sent mail is the view's home: no "Sent" label.
func TestWaitingViewHidesSentLabel(t *testing.T) {
	m := folderLabelModel(t)
	m.sidebarRows = []sidebarRow{{kind: rowKindWaiting}}
	if line := lineContaining(t, listPane(m), "My question"); strings.Contains(line, "Sent") {
		t.Fatalf("Waiting on Them should not label Sent mail: %q", line)
	}
	m.sidebarRows = []sidebarRow{{kind: rowKindUnified}}
	if line := lineContaining(t, listPane(m), "My question"); !strings.Contains(line, "Sent ") {
		t.Fatalf("elsewhere a Sent row is labeled: %q", line)
	}
}

// A single folder's own pane never labels rows: every row is in that folder.
func TestFolderPaneHasNoFolderLabels(t *testing.T) {
	m := folderLabelModel(t)
	m.sidebarRows = []sidebarRow{{kind: rowKindMailbox, accountID: 10, mailboxID: 30}}
	if line := lineContaining(t, listPane(m), "Generic constraints"); strings.Contains(line, "golang ") {
		t.Fatalf("a folder's own pane labeled its rows: %q", line)
	}
}

// On a narrow pane the label goes before the subject does, and a long folder
// name is shortened.
func TestFolderLabelNarrowAndLong(t *testing.T) {
	m := folderLabelModel(t)
	m.mailboxes[2].DisplayName = "Lists/a-very-long-mailing-list-name"
	m.mailboxes[2].Name = m.mailboxes[2].DisplayName
	if line := lineContaining(t, listPane(m), "Generic constraints"); !strings.Contains(line, "a-very-long-mai…") {
		t.Fatalf("long folder name not shortened: %q", line)
	}
	m.width = 50
	if line := lineContaining(t, listPane(m), "Generic"); strings.Contains(line, "a-very") {
		t.Fatalf("narrow pane kept the label at the subject's expense: %q", line)
	}
}

// Search results already name each row's folder in the title
// ("Subject [account / folder]"), so the folder label is not repeated there.
func TestSearchResultsHaveNoFolderLabel(t *testing.T) {
	m := folderLabelModel(t)
	m.searchMode = true
	m.searchQuery = "constraints"
	if line := lineContaining(t, listPane(m), "Generic constraints"); strings.Contains(line, "golang  ") {
		t.Fatalf("search row repeats the folder as a label: %q", line)
	}
}
