package imap

import (
	"context"
	"fmt"
	"time"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/emersion/go-imap/v2"
)

const (
	// Without CONDSTORE a flag change made in another client moves none of the
	// counters SELECT reports, so only a periodic full snapshot finds it.
	fullSnapshotInterval = 5 * time.Minute
	// With CONDSTORE a changed flag is found through HIGHESTMODSEQ; the full
	// snapshot is only a safety net against a server that miscounts.
	condStoreFullInterval = 6 * time.Hour
)

// StateResult is what SyncState learned about a mailbox.
type StateResult struct {
	// Msgs is the state of every message when Full, otherwise only the
	// messages that arrived or changed since the previous token. It is empty
	// when the mailbox is unchanged.
	Msgs []ServerMessage
	// Full reports Msgs is the complete message set, so any cached message
	// missing from it was removed on the server.
	Full        bool
	UIDValidity uint32
	// Count is how many messages the server holds.
	Count int
	// Token is the server state to record once Msgs has been applied.
	Token db.SyncToken
}

type statePlan int

const (
	planFull statePlan = iota
	planSkip
	planDelta
)

// planSync decides how much of the mailbox state to download, given the token
// recorded by the last applied sync and the counters SELECT just reported.
func planSync(prev, cur db.SyncToken, condStore, force bool, now time.Time) statePlan {
	if force || prev.UIDNext == 0 || cur.UIDNext == 0 || prev.UIDValidity != cur.UIDValidity || cur.UIDNext < prev.UIDNext {
		return planFull
	}
	useModSeq := condStore && cur.HighestModSeq != 0 && prev.HighestModSeq != 0
	interval := fullSnapshotInterval
	if useModSeq {
		interval = condStoreFullInterval
	}
	if prev.FullAt.IsZero() || now.Sub(prev.FullAt) >= interval {
		return planFull
	}
	countersSame := prev.UIDNext == cur.UIDNext && prev.Exists == cur.Exists
	if !useModSeq {
		if countersSame {
			return planSkip
		}
		return planFull
	}
	if countersSame && prev.HighestModSeq == cur.HighestModSeq {
		return planSkip
	}
	return planDelta
}

func serverMessage(uid uint32, flags []imap.Flag) ServerMessage {
	sm := ServerMessage{UID: uid}
	for _, f := range flags {
		sm.Flags = append(sm.Flags, string(f))
		if f == imap.FlagSeen {
			sm.Seen = true
		}
		if f == imap.FlagFlagged {
			sm.Flagged = true
		}
	}
	return sm
}

// SyncState selects mailboxName and returns as much of its message state as
// the caller must apply to bring its cache in step, given the token recorded
// after the last sync that applied one.
//
// A mailbox whose UIDNEXT, EXISTS and (with CONDSTORE) HIGHESTMODSEQ match the
// token costs one SELECT. With CONDSTORE, a changed mailbox costs a FETCH of
// the arrivals plus a FETCH ... (CHANGEDSINCE) of the flag changes. Anything
// else — no token, a UIDVALIDITY change, a count that arrivals do not explain
// (a removal), a due periodic check, or force — takes the full
// FETCH 1:* (UID FLAGS) snapshot.
func (c *Client) SyncState(ctx context.Context, mailboxName string, prev db.SyncToken, force bool) (StateResult, error) {
	if c.conn == nil {
		return StateResult{}, fmt.Errorf("not connected")
	}
	defer c.applyDeadline(ctx)()
	condStore := c.conn.Caps().Has(imap.CapCondStore)
	selectData, err := c.conn.Select(mailboxName, &imap.SelectOptions{ReadOnly: true, CondStore: condStore}).Wait()
	if err != nil {
		return StateResult{}, fmt.Errorf("select %s: %w", mailboxName, err)
	}
	cur := db.SyncToken{
		UIDValidity:   selectData.UIDValidity,
		UIDNext:       uint32(selectData.UIDNext),
		Exists:        selectData.NumMessages,
		HighestModSeq: selectData.HighestModSeq,
	}
	res := StateResult{UIDValidity: cur.UIDValidity, Count: int(cur.Exists), Token: cur}
	res.Token.FullAt = prev.FullAt

	now := time.Now()
	plan := planSync(prev, cur, condStore, force, now)
	if plan == planDelta {
		msgs, ok, err := c.fetchStateDelta(prev, cur)
		if err != nil {
			return res, err
		}
		if ok {
			res.Msgs = msgs
			return res, nil
		}
		plan = planFull
	}
	if plan == planSkip {
		return res, nil
	}

	res.Full = true
	res.Token.FullAt = now
	if cur.Exists == 0 {
		return res, nil
	}
	seqSet := imap.SeqSetNum()
	seqSet.AddRange(1, 0) // 1:* — 0 means "*"
	fetched, err := c.conn.Fetch(seqSet, &imap.FetchOptions{UID: true, Flags: true}).Collect()
	if err != nil {
		return res, fmt.Errorf("fetch state: %w", err)
	}
	res.Msgs = make([]ServerMessage, 0, len(fetched))
	for _, m := range fetched {
		res.Msgs = append(res.Msgs, serverMessage(uint32(m.UID), m.Flags))
	}
	res.Count = len(res.Msgs)
	return res, nil
}

// fetchStateDelta downloads the arrivals since prev and, when HIGHESTMODSEQ
// moved, the messages whose flags changed. ok is false when the mailbox shrank
// or the counts do not add up — a removal CONDSTORE cannot name — so the caller
// must take a full snapshot instead.
func (c *Client) fetchStateDelta(prev, cur db.SyncToken) (msgs []ServerMessage, ok bool, err error) {
	byUID := make(map[uint32]int)
	add := func(sm ServerMessage) {
		if i, seen := byUID[sm.UID]; seen {
			msgs[i] = sm
			return
		}
		byUID[sm.UID] = len(msgs)
		msgs = append(msgs, sm)
	}

	arrivals := uint32(0)
	if cur.UIDNext > prev.UIDNext {
		uids := imap.UIDSetNum()
		uids.AddRange(imap.UID(prev.UIDNext), 0)
		fetched, err := c.conn.Fetch(uids, &imap.FetchOptions{UID: true, Flags: true}).Collect()
		if err != nil {
			return nil, false, fmt.Errorf("fetch arrivals: %w", err)
		}
		for _, m := range fetched {
			// A range ending in "*" always includes the last message, even
			// when it is older than the range start.
			if uint32(m.UID) < prev.UIDNext {
				continue
			}
			arrivals++
			add(serverMessage(uint32(m.UID), m.Flags))
		}
	}
	if cur.Exists != prev.Exists+arrivals {
		return nil, false, nil
	}

	if cur.HighestModSeq != prev.HighestModSeq {
		seqSet := imap.SeqSetNum()
		seqSet.AddRange(1, 0)
		changed, err := c.conn.Fetch(seqSet, &imap.FetchOptions{UID: true, Flags: true, ChangedSince: prev.HighestModSeq}).Collect()
		if err != nil {
			return nil, false, fmt.Errorf("fetch changes: %w", err)
		}
		for _, m := range changed {
			add(serverMessage(uint32(m.UID), m.Flags))
		}
	}
	return msgs, true, nil
}
