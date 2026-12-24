package db

import "testing"

func TestReceivesMail(t *testing.T) {
	for _, tt := range []struct {
		mb   Mailbox
		want bool
	}{
		{Mailbox{Name: "INBOX", Delimiter: "/"}, true},
		{Mailbox{Name: "INBOX.Lists", DisplayName: "Lists", Delimiter: "."}, true},
		{Mailbox{Name: "Work/Trashy novels", Delimiter: "/"}, true},
		{Mailbox{Name: "Sentry", Delimiter: "/"}, true},
		{Mailbox{Name: "[Gmail]/All Mail", Delimiter: "/", Flags: []string{`\HasNoChildren`, `\All`}}, false},
		{Mailbox{Name: "[Gmail]/Starred", Delimiter: "/", Flags: []string{`\Flagged`}}, false},
		{Mailbox{Name: "[Gmail]/Papierkorb", Delimiter: "/", Flags: []string{`\Trash`}}, false},
		{Mailbox{Name: "Sent Items", Delimiter: "/"}, false},
		{Mailbox{Name: "INBOX.Drafts", Delimiter: "."}, false},
		{Mailbox{Name: "INBOX.Trash", Delimiter: "."}, false},
		{Mailbox{Name: "INBOX.Spam", Delimiter: "."}, false},
		{Mailbox{Name: "Archive/2026", Delimiter: "/"}, false},
		{Mailbox{Name: "INBOX.Archives.2026", Delimiter: "."}, false},
		{Mailbox{Name: "Trash"}, false},
	} {
		if got := ReceivesMail(tt.mb); got != tt.want {
			t.Errorf("ReceivesMail(%q, %v) = %v, want %v", tt.mb.Name, tt.mb.Flags, got, tt.want)
		}
	}
}

func TestInTrash(t *testing.T) {
	for _, tt := range []struct {
		mb   Mailbox
		want bool
	}{
		{Mailbox{Name: "Trash"}, true},
		{Mailbox{Name: "INBOX.Trash", DisplayName: "Trash", Delimiter: "."}, true},
		{Mailbox{Name: "Trash/Old", DisplayName: "Old", Delimiter: "/"}, true},
		{Mailbox{Name: "Deleted Items", Delimiter: "/"}, true},
		{Mailbox{Name: "[Gmail]/Papierkorb", Delimiter: "/", Flags: []string{`\HasNoChildren`, `\Trash`}}, true},
		{Mailbox{Name: "INBOX", Delimiter: "/"}, false},
		{Mailbox{Name: "Archive", Delimiter: "/", Flags: []string{`\Archive`}}, false},
		{Mailbox{Name: "Work/Trashy novels", Delimiter: "/"}, false},
	} {
		if got := InTrash(tt.mb); got != tt.want {
			t.Errorf("InTrash(%q, %v) = %v, want %v", tt.mb.Name, tt.mb.Flags, got, tt.want)
		}
	}
}
