package db

import (
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/mailtag"
)

// A cache from before tags were counted gains the columns, keeps its tags, and
// renaming a tag keeps its count.
func TestMailTagUseOnAnOlderDatabase(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	account, err := database.AddAccount("", "Personal", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SaveMailTag(mailtag.Definition{AccountID: account, Keyword: "order", Name: "order"}); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"uses", "last_used"} {
		if _, err := database.Exec(`ALTER TABLE mail_tags DROP COLUMN ` + column); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	if database, err = Open(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	now := time.Now()
	for _, at := range []time.Time{now.Add(-30 * 24 * time.Hour), now} {
		if err := database.NoteMailTagUse(account, "ORDER", at); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.SaveMailTag(mailtag.Definition{AccountID: account, Keyword: "order", Name: "purchases"}); err != nil {
		t.Fatal(err)
	}
	tags, err := database.ListMailTags()
	if err != nil || len(tags) != 1 {
		t.Fatalf("tags = %+v, %v", tags, err)
	}
	// The use a month ago counts half.
	if d := tags[0]; d.Name != "purchases" || d.LastUsed != now.Unix() || d.Uses < 1.49 || d.Uses > 1.51 {
		t.Fatalf("tag = %+v", d)
	}
}
