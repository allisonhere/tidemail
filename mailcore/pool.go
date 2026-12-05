package mailcore

import (
	"context"

	"github.com/allisonhere/tidemail/internal/imap"
)

// Pool keeps one signed-in IMAP connection per account and reuses it, so an operation does not pay for
// a new connection, TLS handshake and sign-in each time. A connection is checked before reuse and
// replaced when it has gone away, when the account's settings or credentials changed, or after it has
// sat idle for a few minutes.
//
// Operations on one account run one at a time; a slow one holds up the next. Use a second Pool for work
// that must not wait behind another kind (background downloads behind what the user is looking at).
type Pool struct {
	inner *imap.SessionPool
}

func NewPool() *Pool {
	return &Pool{inner: imap.NewSessionPool()}
}

// Do runs fn with the account's connection, connecting first if there is none to reuse. ctx bounds the
// wait for the connection as well as connecting; fn bounds its own calls. fn must not Close the client
// or keep it after returning.
func (p *Pool) Do(ctx context.Context, account Account, fn func(*Client) error) error {
	return p.inner.Do(ctx, account.config(), func(c *imap.Client) error {
		return fn(&Client{inner: c})
	})
}

// Close drops every connection. Do fails afterwards.
func (p *Pool) Close() {
	p.inner.Close()
}
