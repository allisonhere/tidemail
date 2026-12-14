package db

import "testing"

func TestFileAttachmentFlags(t *testing.T) {
	d := newTestDB(t)
	acct, err := d.AddAccount("", "A", "")
	if err != nil {
		t.Fatal(err)
	}
	box, err := d.UpsertMailbox(Mailbox{AccountID: acct, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for uid, name := range []string{"pdf", "inline", "signed", "noparts"} {
		if err := d.UpsertMessage(Message{MailboxID: box, UID: uint32(uid + 1), Subject: name, HasAttachment: true}); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := d.QueryRow(`SELECT id FROM messages WHERE mailbox_id = ? AND uid = ?`, box, uid+1).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	save := func(name string, a Attachment) {
		if _, err := d.SaveAttachment(ids[name], a); err != nil {
			t.Fatal(err)
		}
	}
	save("pdf", Attachment{Filename: "invoice.pdf", ContentType: "application/pdf", Data: []byte("x")})
	save("pdf", Attachment{Filename: "logo.png", ContentType: "image/png", Inline: true, Data: []byte("x")})
	save("inline", Attachment{Filename: "logo.png", ContentType: "image/png", Inline: true, Data: []byte("x")})
	save("signed", Attachment{Filename: "signature.asc", ContentType: "application/pgp-signature", Data: []byte("x")})

	got, err := d.FileAttachmentFlags([]int64{ids["pdf"], ids["inline"], ids["signed"], ids["noparts"]})
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]bool{ids["pdf"]: true, ids["inline"]: false, ids["signed"]: false, ids["noparts"]: true}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("message %d: got %v, want %v", id, got[id], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d entries, want %d", len(got), len(want))
	}
}
