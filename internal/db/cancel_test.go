package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Loads are stopped while the cursor moves through folders, on the one
// connection that sync also writes with. A write must never be the one stopped.
func TestStoppedLoadsNeverDisturbOtherWork(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	database, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	account, err := database.AddAccount("a", "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	box, err := database.UpsertMailbox(Mailbox{AccountID: account, Name: "Big", Delimiter: "/"})
	if err != nil {
		t.Fatal(err)
	}
	insert := func(uid int) error {
		return database.UpsertMessage(Message{MailboxID: box, UID: uint32(uid), MessageID: fmt.Sprintf("<%d@x>", uid), Subject: "s", BodyText: strings.Repeat("words ", 200), Date: time.Unix(int64(uid)+1, 0)})
	}
	const start = 400
	for uid := 1; uid <= start; uid++ {
		if err := insert(uid); err != nil {
			t.Fatal(err)
		}
	}
	began := time.Now()
	if _, err := database.ListMessages(box); err != nil {
		t.Fatal(err)
	}
	full := time.Since(began)
	stopped := 0
	const rounds = 150
	for i := range rounds {
		ctx, cancel := context.WithCancel(context.Background())
		loaded := make(chan error, 1)
		go func() {
			msgs, err := database.ListMessagesContext(ctx, box)
			if err == nil && len(msgs) < start {
				err = fmt.Errorf("a short list of %d was returned as complete", len(msgs))
			}
			loaded <- err
		}()
		time.Sleep(full * time.Duration(i%15) / 10) // from at once to after the load ended
		cancel()
		if err := insert(start + 1 + i); err != nil {
			t.Fatalf("round %d: a write failed: %v", i, err)
		}
		switch err := <-loaded; {
		case err == nil:
		case ctx.Err() != nil && (errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "interrupted")):
			stopped++
		default:
			t.Fatalf("round %d: %v", i, err)
		}
	}
	if stopped == 0 || stopped == rounds {
		t.Fatalf("%d of %d loads were stopped; the test needs both kinds", stopped, rounds)
	}
	msgs, err := database.ListMessages(box)
	if err != nil || len(msgs) != start+rounds {
		t.Fatalf("%d messages after the test, want %d (err %v)", len(msgs), start+rounds, err)
	}
	t.Logf("%d of %d loads were stopped", stopped, rounds)
}
