package mailcore

import (
	"context"
	"strings"
	"testing"
)

func TestListFetchesReturnAPreviewAndTheReaderTheWholeMessage(t *testing.T) {
	account := startIMAP(t)
	long := strings.Repeat("word ", 20_000)
	uid := seed(t, account, "INBOX", "long letter", long, false)
	c := connect(t, account)

	page, err := c.FetchInbox(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].UID != uid || page[0].Subject != "long letter" {
		t.Fatalf("unexpected page: %v", uids(page))
	}
	if !strings.HasPrefix(page[0].BodyText, "word word") || len(page[0].BodyText) >= len(long)/10 {
		t.Errorf("a list row should carry the opening of the text, got %d bytes", len(page[0].BodyText))
	}

	whole, err := c.FetchMessage(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(whole.BodyText) < len(long)-10 {
		t.Errorf("the reader should get the whole text, got %d of %d bytes", len(whole.BodyText), len(long))
	}
}

func TestPoolRunsOperationsOverOneConnection(t *testing.T) {
	account, connections := startCountedIMAP(t)
	uid := seed(t, account, "INBOX", "hello", "body", false)
	pool := NewPool()
	t.Cleanup(pool.Close)
	ctx := context.Background()
	before := connections.Load()

	var listed []Message
	steps := []func(*Client) error{
		func(c *Client) (err error) { listed, err = c.FetchInbox(ctx, 10); return err },
		func(c *Client) error { return c.SetRead(ctx, uid, true) },
		func(c *Client) error { _, err := c.FetchMessage(ctx, uid); return err },
	}
	for i, step := range steps {
		if err := pool.Do(ctx, account, step); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if len(listed) != 1 || listed[0].UID != uid {
		t.Fatalf("unexpected list: %v", uids(listed))
	}
	if got := connections.Load() - before; got != 1 {
		t.Fatalf("three operations used %d connections, want 1", got)
	}

	// A changed password must not ride on the connection the old one opened.
	wrong := account
	wrong.Password = "not-the-password"
	if err := pool.Do(ctx, wrong, func(*Client) error { return nil }); err == nil {
		t.Fatal("a wrong password was accepted on the pooled connection")
	}
	if err := pool.Do(ctx, account, func(c *Client) error { return c.SetRead(ctx, uid, false) }); err != nil {
		t.Fatalf("the right credentials should connect again: %v", err)
	}

	pool.Close()
	if err := pool.Do(ctx, account, func(*Client) error { return nil }); err == nil {
		t.Fatal("Do should fail once the pool is closed")
	}
}
