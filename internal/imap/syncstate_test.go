package imap

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

func TestPlanSync(t *testing.T) {
	now := time.Now()
	base := db.SyncToken{UIDValidity: 7, UIDNext: 11, Exists: 10, HighestModSeq: 50, FullAt: now.Add(-time.Minute)}
	same := base
	for _, tc := range []struct {
		name      string
		prev, cur db.SyncToken
		condStore bool
		force     bool
		want      statePlan
	}{
		{"no token", db.SyncToken{}, same, true, false, planFull},
		{"forced", base, same, true, true, planFull},
		{"uidvalidity changed", base, withTok(same, func(t *db.SyncToken) { t.UIDValidity = 8 }), true, false, planFull},
		{"uidnext went backwards", base, withTok(same, func(t *db.SyncToken) { t.UIDNext = 5 }), true, false, planFull},
		{"server reports no uidnext", base, withTok(same, func(t *db.SyncToken) { t.UIDNext = 0 }), true, false, planFull},
		{"unchanged with condstore", base, same, true, false, planSkip},
		{"flag change with condstore", base, withTok(same, func(t *db.SyncToken) { t.HighestModSeq = 51 }), true, false, planDelta},
		{"arrival with condstore", base, withTok(same, func(t *db.SyncToken) { t.UIDNext = 12; t.Exists = 11 }), true, false, planDelta},
		{"removal with condstore still checks counts", base, withTok(same, func(t *db.SyncToken) { t.Exists = 9; t.HighestModSeq = 51 }), true, false, planDelta},
		{"token without modseq falls back to counters", withTok(base, func(t *db.SyncToken) { t.HighestModSeq = 0 }), same, true, false, planSkip},
		{"unchanged without condstore", withTok(base, func(t *db.SyncToken) { t.HighestModSeq = 0 }), withTok(same, func(t *db.SyncToken) { t.HighestModSeq = 0 }), false, false, planSkip},
		{"arrival without condstore", withTok(base, func(t *db.SyncToken) { t.HighestModSeq = 0 }), withTok(same, func(t *db.SyncToken) { t.HighestModSeq = 0; t.UIDNext = 12; t.Exists = 11 }), false, false, planFull},
		{"removal without condstore", withTok(base, func(t *db.SyncToken) { t.HighestModSeq = 0 }), withTok(same, func(t *db.SyncToken) { t.HighestModSeq = 0; t.Exists = 9 }), false, false, planFull},
		{"periodic check due without condstore", withTok(base, func(t *db.SyncToken) { t.HighestModSeq = 0; t.FullAt = now.Add(-fullSnapshotInterval - time.Second) }), withTok(same, func(t *db.SyncToken) { t.HighestModSeq = 0 }), false, false, planFull},
		{"condstore tolerates the short interval", withTok(base, func(t *db.SyncToken) { t.FullAt = now.Add(-fullSnapshotInterval - time.Second) }), same, true, false, planSkip},
		{"safety check due with condstore", withTok(base, func(t *db.SyncToken) { t.FullAt = now.Add(-condStoreFullInterval - time.Second) }), same, true, false, planFull},
		{"never fully snapshotted", withTok(base, func(t *db.SyncToken) { t.FullAt = time.Time{} }), same, true, false, planFull},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := planSync(tc.prev, tc.cur, tc.condStore, tc.force, now); got != tc.want {
				t.Fatalf("planSync = %d, want %d", got, tc.want)
			}
		})
	}
}

func withTok(t db.SyncToken, mutate func(*db.SyncToken)) db.SyncToken {
	mutate(&t)
	return t
}

func uidsOf(msgs []ServerMessage) []uint32 {
	uids := make([]uint32, 0, len(msgs))
	for _, m := range msgs {
		uids = append(uids, m.UID)
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
	return uids
}

func sameUIDs(got []ServerMessage, want ...uint32) bool {
	g := uidsOf(got)
	if len(g) != len(want) {
		return false
	}
	for i := range g {
		if g[i] != want[i] {
			return false
		}
	}
	return true
}

// TestSyncStateWithoutCondStore uses the in-memory server, which has no
// CONDSTORE: counters alone can skip the snapshot, and anything they cannot
// explain takes the full one.
func TestSyncStateWithoutCondStore(t *testing.T) {
	port, cleanup := startTestServer(t)
	defer cleanup()
	first := appendTestMessage(t, port, "INBOX", true)
	appendTestMessage(t, port, "INBOX", false)

	client := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "testuser", Password: "testpass"})
	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	defer client.Close()

	res, err := client.SyncState(ctx, "INBOX", db.SyncToken{}, false)
	if err != nil || !res.Full || len(res.Msgs) != 2 || res.Count != 2 {
		t.Fatalf("first sync = %+v, %v; want a full snapshot of 2", res, err)
	}
	token := res.Token
	if token.UIDNext == 0 || token.FullAt.IsZero() {
		t.Fatalf("token not recorded: %+v", token)
	}

	res, err = client.SyncState(ctx, "INBOX", token, false)
	if err != nil || res.Full || len(res.Msgs) != 0 || res.Count != 2 {
		t.Fatalf("unchanged sync = %+v, %v; want nothing fetched", res, err)
	}

	res, err = client.SyncState(ctx, "INBOX", token, true)
	if err != nil || !res.Full || len(res.Msgs) != 2 {
		t.Fatalf("forced sync = %+v, %v; want a full snapshot", res, err)
	}

	appendTestMessage(t, port, "INBOX", false)
	res, err = client.SyncState(ctx, "INBOX", token, false)
	if err != nil || !res.Full || len(res.Msgs) != 3 {
		t.Fatalf("sync after arrival = %+v, %v; want a full snapshot of 3", res, err)
	}

	if err := client.DeleteMessage(ctx, "INBOX", first); err != nil {
		t.Fatalf("delete: %v", err)
	}
	res, err = client.SyncState(ctx, "INBOX", res.Token, false)
	if err != nil || !res.Full || len(res.Msgs) != 2 {
		t.Fatalf("sync after removal = %+v, %v; want a full snapshot of 2", res, err)
	}
	for _, m := range res.Msgs {
		if m.UID == first {
			t.Fatalf("removed UID %d still in snapshot", first)
		}
	}
}

// condStoreServer is a minimal CONDSTORE IMAP server over a mutable mailbox.
// It records every FETCH it receives.
type condStoreServer struct {
	mu      sync.Mutex
	uids    []uint32 // ascending
	flags   map[uint32]string
	modseq  map[uint32]uint64
	next    uint32
	highest uint64
	fetches []string
}

func newCondStoreServer(flagsByUID map[uint32]string) *condStoreServer {
	s := &condStoreServer{flags: map[uint32]string{}, modseq: map[uint32]uint64{}, next: 1, highest: 1}
	for uid := uint32(1); uid <= uint32(len(flagsByUID)); uid++ {
		s.add(flagsByUID[uid])
	}
	return s
}

// add appends a message and returns its UID.
func (s *condStoreServer) add(flags string) uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	uid := s.next
	s.next++
	s.highest++
	s.uids = append(s.uids, uid)
	s.flags[uid] = flags
	s.modseq[uid] = s.highest
	return uid
}

func (s *condStoreServer) setFlags(uid uint32, flags string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.highest++
	s.flags[uid] = flags
	s.modseq[uid] = s.highest
}

func (s *condStoreServer) expunge(uid uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.highest++
	for i, u := range s.uids {
		if u == uid {
			s.uids = append(s.uids[:i], s.uids[i+1:]...)
			break
		}
	}
}

func (s *condStoreServer) fetchLog() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.fetches...)
}

func (s *condStoreServer) resetFetchLog() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fetches = nil
}

func (s *condStoreServer) handleFetch(conn net.Conn, tag string, fields []string, line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fetches = append(s.fetches, line)
	byUID := strings.EqualFold(fields[1], "UID")
	set := fields[2]
	if byUID {
		set = fields[3]
	}
	var changedSince uint64
	if i := strings.Index(strings.ToUpper(line), "CHANGEDSINCE "); i >= 0 {
		rest := line[i+len("CHANGEDSINCE "):]
		rest = rest[:strings.IndexAny(rest, ") ")]
		changedSince, _ = strconv.ParseUint(rest, 10, 64)
	}
	start, _ := strconv.ParseUint(strings.SplitN(set, ":", 2)[0], 10, 32)
	var picked []int
	for i, uid := range s.uids {
		if byUID && uint64(uid) < start {
			continue
		}
		if changedSince != 0 && s.modseq[uid] <= changedSince {
			continue
		}
		picked = append(picked, i)
	}
	if byUID && len(picked) == 0 && len(s.uids) > 0 {
		// A range ending in "*" always yields the last message.
		picked = append(picked, len(s.uids)-1)
	}
	for _, i := range picked {
		uid := s.uids[i]
		fmt.Fprintf(conn, "* %d FETCH (UID %d FLAGS (%s) MODSEQ (%d))\r\n", i+1, uid, s.flags[uid], s.modseq[uid]) //nolint:errcheck
	}
	fmt.Fprintf(conn, "%s OK FETCH done\r\n", tag) //nolint:errcheck
}

func (s *condStoreServer) serve(t *testing.T) (port int, cleanup func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				const caps = "IMAP4rev1 CONDSTORE"
				fmt.Fprintf(conn, "* OK [CAPABILITY %s] ready\r\n", caps) //nolint:errcheck
				scanner := bufio.NewScanner(conn)
				for scanner.Scan() {
					line := scanner.Text()
					fields := strings.Fields(line)
					if len(fields) < 2 {
						continue
					}
					tag, command := fields[0], strings.ToUpper(fields[1])
					switch command {
					case "CAPABILITY":
						fmt.Fprintf(conn, "* CAPABILITY %s\r\n%s OK done\r\n", caps, tag) //nolint:errcheck
					case "EXAMINE", "SELECT":
						s.mu.Lock()
						fmt.Fprintf(conn, "* %d EXISTS\r\n* OK [UIDVALIDITY 9] v\r\n* OK [UIDNEXT %d] n\r\n* OK [HIGHESTMODSEQ %d] h\r\n%s OK [READ-ONLY] done\r\n",
							len(s.uids), s.next, s.highest, tag) //nolint:errcheck
						s.mu.Unlock()
					case "FETCH", "UID":
						s.handleFetch(conn, tag, fields, line)
					default:
						fmt.Fprintf(conn, "%s OK done\r\n", tag) //nolint:errcheck
					}
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, func() { ln.Close() }
}

func TestSyncStateWithCondStore(t *testing.T) {
	srv := newCondStoreServer(map[uint32]string{1: `\Seen`, 2: ``, 3: `\Flagged`})
	port, cleanup := srv.serve(t)
	defer cleanup()

	client := New(config.AccountConfig{IMAPHost: "127.0.0.1", IMAPPort: port, User: "u", Password: "p"})
	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	defer client.Close()

	res, err := client.SyncState(ctx, "INBOX", db.SyncToken{}, false)
	if err != nil || !res.Full || !sameUIDs(res.Msgs, 1, 2, 3) {
		t.Fatalf("first sync = %+v, %v; want full snapshot of 1,2,3", res, err)
	}
	if res.Token.HighestModSeq == 0 {
		t.Fatalf("token lacks HIGHESTMODSEQ: %+v", res.Token)
	}
	token := res.Token
	srv.resetFetchLog()

	// Unchanged: SELECT only.
	res, err = client.SyncState(ctx, "INBOX", token, false)
	if err != nil || res.Full || len(res.Msgs) != 0 || len(srv.fetchLog()) != 0 {
		t.Fatalf("unchanged sync = %+v, %v, fetches %v; want nothing fetched", res, err, srv.fetchLog())
	}

	// A flag change in another client comes back alone.
	srv.setFlags(2, `\Seen`)
	res, err = client.SyncState(ctx, "INBOX", token, false)
	if err != nil || res.Full || !sameUIDs(res.Msgs, 2) || !res.Msgs[0].Seen {
		t.Fatalf("flag-change sync = %+v, %v; want only UID 2, seen", res, err)
	}
	if log := srv.fetchLog(); len(log) != 1 || !strings.Contains(strings.ToUpper(log[0]), "CHANGEDSINCE") {
		t.Fatalf("fetches = %v; want one CHANGEDSINCE fetch", log)
	}
	if res.Token.HighestModSeq <= token.HighestModSeq || !res.Token.FullAt.Equal(token.FullAt) {
		t.Fatalf("token = %+v after %+v; want a newer modseq and the same FullAt", res.Token, token)
	}
	token = res.Token
	srv.resetFetchLog()

	// An arrival plus a flag change: both come back, the arrival once.
	uid4 := srv.add(``)
	srv.setFlags(1, ``)
	res, err = client.SyncState(ctx, "INBOX", token, false)
	if err != nil || res.Full || !sameUIDs(res.Msgs, 1, uid4) || res.Count != 4 {
		t.Fatalf("arrival sync = %+v, %v; want UIDs 1 and %d, count 4", res, err, uid4)
	}
	if log := srv.fetchLog(); len(log) != 1 || !strings.Contains(strings.ToUpper(log[0]), "CHANGEDSINCE") {
		t.Fatalf("fetches = %v; want one CHANGEDSINCE fetch for arrivals and flag changes", log)
	}
	token = res.Token
	srv.resetFetchLog()

	// A removal cannot be named, so it takes the full snapshot.
	srv.expunge(3)
	res, err = client.SyncState(ctx, "INBOX", token, false)
	if err != nil || !res.Full || !sameUIDs(res.Msgs, 1, 2, uid4) {
		t.Fatalf("removal sync = %+v, %v; want a full snapshot of 1,2,%d", res, err, uid4)
	}
	token = res.Token
	srv.resetFetchLog()

	// An arrival and a removal leave EXISTS unchanged but still add up wrong.
	srv.add(``)
	srv.expunge(1)
	res, err = client.SyncState(ctx, "INBOX", token, false)
	if err != nil || !res.Full || !sameUIDs(res.Msgs, 2, uid4, uid4+1) {
		t.Fatalf("arrival+removal sync = %+v, %v; want a full snapshot of 2,%d,%d", res, err, uid4, uid4+1)
	}
}
