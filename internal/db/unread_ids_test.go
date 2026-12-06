package db

import (
	"reflect"
	"testing"
	"time"
)

func TestUnreadMessageIDs(t *testing.T) {
	d := newTestDB(t)
	accountID, err := d.AddAccount("", "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	mailboxID, err := d.UpsertMailbox(Mailbox{AccountID: accountID, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	for uid := uint32(1); uid <= 3; uid++ {
		if err := d.UpsertMessage(Message{MailboxID: mailboxID, UID: uid, Subject: "s", Date: time.Unix(int64(uid), 0)}); err != nil {
			t.Fatal(err)
		}
	}
	msgs, err := d.ListMessages(mailboxID)
	if err != nil || len(msgs) != 3 {
		t.Fatalf("ListMessages = %d, %v", len(msgs), err)
	}
	unread, read, missing := msgs[0].ID, msgs[1].ID, msgs[2].ID
	if err := d.MarkReadBatch([]int64{read}, []int64{unread, missing}); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteMessage(missing); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		ids  []int64
		want map[int64]bool
	}{
		{name: "none", want: map[int64]bool{}},
		{name: "mixed", ids: []int64{unread, read, missing}, want: map[int64]bool{unread: true}},
		{name: "only handled", ids: []int64{read, missing}, want: map[int64]bool{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := d.UnreadMessageIDs(tc.ids)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("UnreadMessageIDs(%v) = %v, want %v", tc.ids, got, tc.want)
			}
		})
	}
}
