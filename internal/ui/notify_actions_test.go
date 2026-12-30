package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/notify"
	tea "github.com/charmbracelet/bubbletea"
)

type fakeNotifyConn struct {
	events    chan notify.Event
	notifyID  uint32
	notifyErr error
	actions   []string
	closedIDs []uint32
	closed    bool
}

func newFakeNotifyConn() *fakeNotifyConn {
	return &fakeNotifyConn{events: make(chan notify.Event, 8), notifyID: 41}
}

func (f *fakeNotifyConn) Notify(_, _, _, _ string, actions []string) (uint32, error) {
	f.actions = append([]string(nil), actions...)
	return f.notifyID, f.notifyErr
}

func (f *fakeNotifyConn) CloseNotification(id uint32) error {
	f.closedIDs = append(f.closedIDs, id)
	return nil
}

func (f *fakeNotifyConn) Events() <-chan notify.Event { return f.events }

func (f *fakeNotifyConn) Close() error {
	if !f.closed {
		f.closed = true
		close(f.events)
	}
	return nil
}

func TestUseActionableNotify(t *testing.T) {
	conn := newFakeNotifyConn()
	for _, tc := range []struct {
		name  string
		goos  string
		count int
		conn  notify.Conn
		want  bool
	}{
		{name: "one on Linux", goos: "linux", count: 1, conn: conn, want: true},
		{name: "batch", goos: "linux", count: 2, conn: conn, want: true},
		{name: "no connection", goos: "linux", count: 1},
		{name: "zero", goos: "linux", count: 0, conn: conn},
		{name: "macOS", goos: "darwin", count: 1, conn: conn},
		{name: "Windows", goos: "windows", count: 1, conn: conn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := useActionableNotify(tc.goos, tc.count, tc.conn); got != tc.want {
				t.Fatalf("useActionableNotify(%q, %d, conn=%t) = %t, want %t", tc.goos, tc.count, tc.conn != nil, got, tc.want)
			}
		})
	}
}

func TestActionableNotificationRegistersMessageAndActions(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	conn := newFakeNotifyConn()
	m.notifier = conn

	got := m.notifyActionableCmd(f.source.ID, []db.Message{f.messages[0]})()
	sent, ok := got.(notifySentMsg)
	if !ok {
		t.Fatalf("command returned %T, want notifySentMsg", got)
	}
	if sent.notifyID != conn.notifyID || !reflect.DeepEqual(sent.messageIDs, []int64{f.messages[0].ID}) {
		t.Fatalf("sent = %#v", sent)
	}
	wantActions := []string{"default", "Open", "mark-read", "Mark Read", "delete", "Delete", "read", "Read"}
	if !reflect.DeepEqual(conn.actions, wantActions) {
		t.Fatalf("actions = %#v, want %#v", conn.actions, wantActions)
	}

	next, _ := m.handleNotifySent(sent)
	m = next.(Model)
	if !reflect.DeepEqual(m.pendingNotifyActions[conn.notifyID], []int64{f.messages[0].ID}) {
		t.Fatalf("notification map = %#v", m.pendingNotifyActions)
	}
}

func TestNotificationActionsDispatch(t *testing.T) {
	for _, action := range []string{"mark-read", "delete", "unknown"} {
		t.Run(action, func(t *testing.T) {
			f := newUndoTestFixture(t, 1)
			m := f.model
			conn := newFakeNotifyConn()
			m.notifier = conn
			m.pendingNotifyActions[9] = []int64{f.messages[0].ID}

			next, _ := m.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: 9, ActionKey: action}})
			m = next.(Model)

			if _, ok := m.pendingNotifyActions[9]; ok {
				t.Fatal("handled notification stayed pending")
			}
			if !reflect.DeepEqual(conn.closedIDs, []uint32{9}) {
				t.Fatalf("closed IDs = %#v, want [9]", conn.closedIDs)
			}
			switch action {
			case "mark-read":
				if pending, ok := m.pendingReads[f.messages[0].ID]; !ok || !pending.Read {
					t.Fatalf("mark-read did not reserve a read update: %#v", m.pendingReads)
				}
				if len(m.pendingDestructiveActions) != 0 {
					t.Fatal("mark-read scheduled a delete")
				}
			case "delete":
				if len(m.pendingDestructiveActions) != 1 || m.pendingDestructiveActions[0].Kind != destructiveDelete {
					t.Fatalf("delete action = %#v", m.pendingDestructiveActions)
				}
			case "unknown":
				if len(m.pendingReads) != 0 || len(m.pendingDestructiveActions) != 0 {
					t.Fatalf("%s changed message state", action)
				}
			}
		})
	}
}

// TestBatchNotificationCoversEveryNewMessage guards the fix for a sync that
// pulls in more than one new message: previously useActionableNotify refused
// anything but a single message, so a 2+ message batch silently fell back to
// a plain, button-less notify-send every time. One notification should now
// cover the whole batch, and Mark Read/Delete should apply to all of it.
func TestBatchNotificationCoversEveryNewMessage(t *testing.T) {
	f := newUndoTestFixture(t, 3)
	m := f.model
	conn := newFakeNotifyConn()
	m.notifier = conn

	if !useActionableNotify("linux", len(f.messages), conn) {
		t.Fatal("expected a 3-message batch to still use the actionable path")
	}

	got := m.notifyActionableCmd(f.source.ID, f.messages)()
	sent, ok := got.(notifySentMsg)
	if !ok {
		t.Fatalf("command returned %T, want notifySentMsg", got)
	}
	wantIDs := []int64{f.messages[0].ID, f.messages[1].ID, f.messages[2].ID}
	if !reflect.DeepEqual(sent.messageIDs, wantIDs) {
		t.Fatalf("sent.messageIDs = %#v, want %#v", sent.messageIDs, wantIDs)
	}

	next, _ := m.handleNotifySent(sent)
	m = next.(Model)

	next, _ = m.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: sent.notifyID, ActionKey: "delete"}})
	m = next.(Model)
	if len(m.pendingDestructiveActions) != 1 || len(m.pendingDestructiveActions[0].Entries) != 3 {
		t.Fatalf("expected one delete action covering all 3 messages: %#v", m.pendingDestructiveActions)
	}
}

func TestClosedAndStaleNotificationEventsAreHarmless(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	conn := newFakeNotifyConn()
	m.notifier = conn
	m.pendingNotifyActions[4] = []int64{f.messages[0].ID}

	next, _ := m.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: 4, Closed: true}})
	m = next.(Model)
	if _, ok := m.pendingNotifyActions[4]; ok {
		t.Fatal("closed notification stayed pending")
	}
	if len(m.pendingReads) != 0 || len(m.pendingDestructiveActions) != 0 {
		t.Fatal("closed notification changed message state")
	}

	next, _ = m.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: 99, ActionKey: "unknown"}})
	m = next.(Model)
	if len(m.earlyNotifyActions) != 0 {
		t.Fatalf("unknown stale event was buffered: %#v", m.earlyNotifyActions)
	}
}

func TestEarlyNotificationActionRunsAfterIDRegistration(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	conn := newFakeNotifyConn()
	m.notifier = conn

	next, _ := m.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: 12, ActionKey: "delete"}})
	m = next.(Model)
	if _, ok := m.earlyNotifyActions[12]; !ok {
		t.Fatal("early action was not buffered")
	}

	next, _ = m.handleNotifySent(notifySentMsg{notifyID: 12, messageIDs: []int64{f.messages[0].ID}})
	m = next.(Model)
	if len(m.pendingDestructiveActions) != 1 || m.pendingDestructiveActions[0].Kind != destructiveDelete {
		t.Fatalf("buffered delete was not dispatched: %#v", m.pendingDestructiveActions)
	}
}

func TestActionableNotificationFailureReturnsNoTrackingMessage(t *testing.T) {
	// The failure path falls back to notify-send. Keep this test from
	// launching the real desktop notifier on the developer's machine.
	t.Setenv("PATH", t.TempDir())
	f := newUndoTestFixture(t, 1)
	m := f.model
	conn := newFakeNotifyConn()
	conn.notifyErr = errors.New("send failed")
	m.notifier = conn

	if got := m.notifyActionableCmd(f.source.ID, []db.Message{f.messages[0]})(); got != nil {
		t.Fatalf("failed notification returned %T, want nil fallback", got)
	}
}

// TestLogNotifyWritesToFetchLog guards the fix for a notifier that failed to
// open: previously the error from notify.Open was silently discarded, so a
// daemon without the "actions" capability (or any other D-Bus hiccup) turned
// off actionable notifications for the whole session with no way to tell
// why. logNotify is what openNotifierCmd now calls on that error path.
func TestLogNotifyWritesToFetchLog(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.LogPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	logNotify("notify\terror=%q", errors.New("daemon has no actions capability"))

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(data), "daemon has no actions capability") {
		t.Fatalf("fetch.log doesn't contain the notifier error: %q", data)
	}
}

func TestCloseSessionsClosesNotifier(t *testing.T) {
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	conn := newFakeNotifyConn()
	m.notifier = conn
	m.CloseSessions()
	if !conn.closed {
		t.Fatal("CloseSessions left notifier open")
	}
}

func TestNotificationClickOpensExactMessage(t *testing.T) {
	for _, action := range []string{"default", "read"} {
		t.Run(action, func(t *testing.T) { testNotificationOpensExactMessage(t, action) })
	}
}

func testNotificationOpensExactMessage(t *testing.T, action string) {
	t.Helper()
	for _, markRead := range []bool{false, true} {
		t.Run(fmt.Sprint(markRead), func(t *testing.T) {
			f := newUndoTestFixture(t, 3)
			m := f.model
			target := f.messages[1]
			if err := f.database.MarkRead(target.ID, false); err != nil {
				t.Fatal(err)
			}
			m.cfg.Display.MarkReadOnOpen = markRead
			m.searchMode = true
			m.searchQuery = "does not match"
			m.showUnreadOnly = true
			m.collapsedAccounts[f.source.AccountID] = true
			m.rebuildSidebar()
			m.pendingNotifyActions[7] = []int64{target.ID, f.messages[0].ID}
			next, _ := m.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: 7, ActionKey: action}})
			m = next.(Model)
			if m.contentMessageID != target.ID || m.focused != paneContent {
				t.Fatalf("reader = %d focus = %v, want %d in reader", m.contentMessageID, m.focused, target.ID)
			}
			if cur := m.currentRowMessage(); cur == nil || cur.ID != target.ID {
				t.Fatalf("selected = %+v", cur)
			}
			if selected := m.selectedMailbox(); selected == nil || selected.ID != target.MailboxID {
				t.Fatalf("mailbox = %+v", selected)
			}
			if m.searchActive() || m.showUnreadOnly {
				t.Fatal("old filters retained")
			}
			_, pending := m.pendingReads[target.ID]
			if pending != markRead {
				t.Fatalf("mark-read pending = %v, want %v", pending, markRead)
			}
			if len(m.pendingReads) > 1 {
				t.Fatal("opening batch marked other messages read")
			}
		})
	}
}

func TestNotificationClickWaitsForCompose(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	m.compose = NewComposeFromDraft(db.Draft{BodyText: "keep this draft"}, m.cfg.Accounts, nil)
	m.overlay = overlayCompose
	m.pendingNotifyActions[7] = []int64{f.messages[0].ID}
	next, _ := m.Update(notifyActionEventMsg{event: notify.Event{ID: 7, ActionKey: "default"}})
	m = next.(Model)
	if m.overlay != overlayCompose || m.compose.bodyInput.Value() != "keep this draft" || m.pendingNotificationMessage != f.messages[0].ID {
		t.Fatal("notification disrupted compose or lost pending message")
	}
	m.overlay = overlayNone
	next, _ = m.Update(struct{}{})
	m = next.(Model)
	if m.contentMessageID != f.messages[0].ID || m.focused != paneContent || m.pendingNotificationMessage != 0 {
		t.Fatal("message did not open after dialog closed")
	}
	if strings.Contains(m.statusMsg, "Close the current dialog") {
		t.Fatal("stale dialog instruction remained after opening")
	}
}

func TestNotificationClickEarlyAndMissing(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	next, _ := m.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: 7, ActionKey: "default"}})
	m = next.(Model)
	next, _ = m.handleNotifySent(notifySentMsg{notifyID: 7, messageIDs: []int64{f.messages[0].ID}})
	m = next.(Model)
	if m.contentMessageID != f.messages[0].ID {
		t.Fatal("early click lost")
	}
	m.pendingNotifyActions[8] = []int64{999999, f.messages[0].ID}
	next, _ = m.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: 8, ActionKey: "default"}})
	m = next.(Model)
	if !strings.Contains(m.statusMsg, "no longer available") {
		t.Fatalf("missing message status = %q", m.statusMsg)
	}
}

func TestNotificationClickFollowsMovedMessage(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	id := f.messages[0].ID
	if err := f.database.MoveMessage(id, f.target.ID); err != nil {
		t.Fatal(err)
	}
	m.collapsedSections[fmt.Sprintf("personal:%d", f.target.AccountID)] = true
	m.pendingNotifyActions[7] = []int64{id}
	next, _ := m.Update(notifyActionEventMsg{event: notify.Event{ID: 7, ActionKey: "default"}})
	m = next.(Model)
	if mailbox := m.selectedMailbox(); mailbox == nil || mailbox.ID != f.target.ID {
		t.Fatalf("wrong destination: %+v", mailbox)
	}
	if m.contentMessageID != id || m.focused != paneContent {
		t.Fatal("moved message not opened")
	}
}

func TestNotificationClickRevealsThreadChild(t *testing.T) {
	f := newUndoTestFixture(t, 2)
	m := f.model
	m.cfg.Display.ThreadedConversations = true
	root, reply := f.messages[0], f.messages[1]
	root.MessageID = "<notification-root@example.com>"
	reply.MessageID = "<notification-reply@example.com>"
	reply.InReplyTo = root.MessageID
	root.Date, reply.Date = time.Unix(100, 0), time.Unix(200, 0)
	for _, msg := range []db.Message{root, reply} {
		if err := f.database.UpsertMessage(msg); err != nil {
			t.Fatal(err)
		}
	}
	m.pendingNotifyActions[7] = []int64{root.ID}
	next, _ := m.Update(notifyActionEventMsg{event: notify.Event{ID: 7, ActionKey: "default"}})
	m = next.(Model)
	if m.contentMessageID != root.ID {
		t.Fatalf("opened %d instead of notified child %d", m.contentMessageID, root.ID)
	}
	if current := m.currentRowMessage(); current == nil || current.ID != root.ID {
		t.Fatalf("wrong row: %+v", current)
	}
}

// reconcileNotificationsNow runs one notification check to completion. The
// command a trigger batches also carries unrelated work (syncs, reloads), so
// tests start the check directly instead of draining that batch.
func reconcileNotificationsNow(t *testing.T, m Model) Model {
	t.Helper()
	m.notifyReconcileRunning = false
	cmd := m.dismissHandledNotifications()
	if cmd == nil {
		return m
	}
	next, _ := m.Update(cmd())
	return next.(Model)
}

func TestNotificationReconcileTriggers(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  tea.Msg
		want bool
	}{
		{name: "read completed", msg: readRemoteCompletedMsg{}, want: true},
		{name: "mailbox marked read", msg: MailboxReadUpdatedMsg{}, want: true},
		{name: "destructive result", msg: DestructiveActionResultMsg{}, want: true},
		{name: "sync", msg: MailboxSyncedMsg{}, want: true},
		{name: "list reload", msg: MessagesLoadedMsg{}, want: true},
		{name: "unrelated", msg: struct{}{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUndoTestFixture(t, 1)
			m := f.model
			m.notifier = newFakeNotifyConn()
			m.pendingNotifyActions[7] = []int64{f.messages[0].ID}
			next, _ := m.Update(tc.msg)
			if got := next.(Model).notifyReconcileRunning; got != tc.want {
				t.Fatalf("check started = %t, want %t", got, tc.want)
			}
		})
	}
}

// Reading or removing mail should take its desktop notification down; a batch
// notification stays while any message is unread, and then covers only those.
func TestHandledMailDismissesNotification(t *testing.T) {
	const (
		unread = iota
		read
		deleted
		confirmedDelete
		undoWindow
	)
	for _, tc := range []struct {
		name       string
		states     []int
		wantClosed bool
		wantLeft   []int // indexes still tracked when not closed
	}{
		{name: "unread stays", states: []int{unread}, wantLeft: []int{0}},
		{name: "read closes", states: []int{read}, wantClosed: true},
		{name: "deleted closes", states: []int{deleted}, wantClosed: true},
		{name: "confirmed remote delete closes", states: []int{confirmedDelete}, wantClosed: true},
		{name: "undo window stays", states: []int{undoWindow}, wantLeft: []int{0}},
		{name: "batch partly handled narrows", states: []int{read, unread, deleted}, wantLeft: []int{1}},
		{name: "batch fully handled closes", states: []int{read, deleted, read}, wantClosed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUndoTestFixture(t, len(tc.states))
			m := f.model
			conn := newFakeNotifyConn()
			m.notifier = conn
			ids := messageIDs(f.messages)
			for i, state := range tc.states {
				msg := f.messages[i]
				if err := f.database.MarkRead(msg.ID, state == read); err != nil {
					t.Fatal(err)
				}
				switch state {
				case deleted:
					if err := f.database.DeleteMessage(msg.ID); err != nil {
						t.Fatal(err)
					}
				case confirmedDelete:
					m.confirmedDeleteCache = map[int64]MessageRef{msg.ID: {ID: msg.ID, MailboxID: msg.MailboxID}}
				case undoWindow:
					_ = m.scheduleDelete([]db.Message{msg})
				}
			}
			m.pendingNotifyActions[7] = ids

			m = reconcileNotificationsNow(t, m)

			if tc.wantClosed {
				if !reflect.DeepEqual(conn.closedIDs, []uint32{7}) || len(m.pendingNotifyActions) != 0 {
					t.Fatalf("closed = %#v, pending = %#v; want notification 7 closed", conn.closedIDs, m.pendingNotifyActions)
				}
				return
			}
			var want []int64
			for _, i := range tc.wantLeft {
				want = append(want, ids[i])
			}
			if len(conn.closedIDs) != 0 || !reflect.DeepEqual(m.pendingNotifyActions[7], want) {
				t.Fatalf("closed = %#v, tracked = %#v; want open with %#v", conn.closedIDs, m.pendingNotifyActions[7], want)
			}
		})
	}
}

// Narrowing a batch also changes what Read opens: the first unhandled message.
func TestNarrowedNotificationOpensFirstUnhandled(t *testing.T) {
	f := newUndoTestFixture(t, 2)
	m := f.model
	m.notifier = newFakeNotifyConn()
	first, second := f.messages[0], f.messages[1]
	if err := f.database.MarkRead(first.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := f.database.MarkRead(second.ID, false); err != nil {
		t.Fatal(err)
	}
	m.pendingNotifyActions[7] = []int64{first.ID, second.ID}
	m = reconcileNotificationsNow(t, m)
	next, _ := m.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: 7, ActionKey: "read"}})
	if got := next.(Model).contentMessageID; got != second.ID {
		t.Fatalf("Read opened %d, want first unhandled message %d", got, second.ID)
	}
}

// A cache error is not proof the mail was handled: keep the notification.
func TestNotificationReconcileErrorKeepsNotification(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	conn := newFakeNotifyConn()
	m.notifier = conn
	closed, err := db.OpenPath(t.TempDir() + "/closed.db")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	m.db = closed
	m.pendingNotifyActions[7] = []int64{f.messages[0].ID}
	m = reconcileNotificationsNow(t, m)
	if len(conn.closedIDs) != 0 || len(m.pendingNotifyActions[7]) != 1 || m.notifyReconcileRunning {
		t.Fatalf("closed = %#v, pending = %#v, running = %t", conn.closedIDs, m.pendingNotifyActions, m.notifyReconcileRunning)
	}
}

// Mail handled while Notify was still in flight is caught at registration.
func TestNotificationRegisteredAfterMailHandledCloses(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	conn := newFakeNotifyConn()
	m.notifier = conn
	if err := f.database.MarkRead(f.messages[0].ID, true); err != nil {
		t.Fatal(err)
	}
	next, cmd := m.handleNotifySent(notifySentMsg{notifyID: 7, messageIDs: []int64{f.messages[0].ID}})
	if cmd == nil {
		t.Fatal("registration started no check")
	}
	next.(Model).Update(cmd())
	if !reflect.DeepEqual(conn.closedIDs, []uint32{7}) {
		t.Fatalf("closed = %#v, want [7]", conn.closedIDs)
	}
}

// Triggers during a running check coalesce into one follow-up check.
func TestNotificationReconcileCoalesces(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	m.notifier = newFakeNotifyConn()
	m.pendingNotifyActions[7] = []int64{f.messages[0].ID}
	first := m.dismissHandledNotifications()
	if first == nil || m.dismissHandledNotifications() != nil || !m.notifyReconcileDirty {
		t.Fatal("second trigger should mark the running check dirty, not start another")
	}
	next, follow := m.Update(first())
	m = next.(Model)
	if follow == nil || !m.notifyReconcileRunning || m.notifyReconcileDirty {
		t.Fatal("dirty check did not schedule exactly one follow-up")
	}
}

// A click racing our own close is dropped, not parked as an early action.
func TestAutoClosedNotificationEventsAreDropped(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	m.notifier = newFakeNotifyConn()
	if err := f.database.MarkRead(f.messages[0].ID, true); err != nil {
		t.Fatal(err)
	}
	m.pendingNotifyActions[7] = []int64{f.messages[0].ID}
	m = reconcileNotificationsNow(t, m)

	for _, tc := range []struct {
		name       string
		event      notify.Event
		wantMarked bool
	}{
		{name: "racing click", event: notify.Event{ID: 7, ActionKey: "delete"}, wantMarked: true},
		{name: "daemon close", event: notify.Event{ID: 7, Closed: true}, wantMarked: false},
	} {
		next, _ := m.handleNotifyActionEvent(notifyActionEventMsg{event: tc.event})
		m = next.(Model)
		if len(m.earlyNotifyActions) != 0 || len(m.pendingDestructiveActions) != 0 {
			t.Fatalf("%s: event acted on: early = %#v", tc.name, m.earlyNotifyActions)
		}
		if _, marked := m.autoClosedNotifyIDs[7]; marked != tc.wantMarked {
			t.Fatalf("%s: auto-closed marker = %t, want %t", tc.name, marked, tc.wantMarked)
		}
	}
}

// A restarted daemon can hand out an ID we auto-closed earlier; the new
// notification's clicks must still work.
func TestReusedNotificationIDIsNotDropped(t *testing.T) {
	f := newUndoTestFixture(t, 1)
	m := f.model
	m.notifier = newFakeNotifyConn()
	m.rememberAutoClosedNotification(7)
	next, _ := m.handleNotifySent(notifySentMsg{notifyID: 7, messageIDs: []int64{f.messages[0].ID}})
	next, _ = next.(Model).handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: 7, ActionKey: "delete"}})
	if got := next.(Model).pendingDestructiveActions; len(got) != 1 {
		t.Fatalf("click on reused ID was dropped: %#v", got)
	}
}

// An early click is replayed first; the check that follows must not undo it.
func TestEarlyClickReplayThenReconcile(t *testing.T) {
	f := newUndoTestFixture(t, 2)
	m := f.model
	conn := newFakeNotifyConn()
	m.notifier = conn
	for _, msg := range f.messages {
		if err := f.database.MarkRead(msg.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	m.pendingNotifyActions[3] = []int64{f.messages[1].ID}
	next, _ := m.handleNotifyActionEvent(notifyActionEventMsg{event: notify.Event{ID: 12, ActionKey: "delete"}})
	next, cmd := next.(Model).handleNotifySent(notifySentMsg{notifyID: 12, messageIDs: []int64{f.messages[0].ID}})
	m = next.(Model)
	if len(m.pendingDestructiveActions) != 1 || !m.notifyReconcileRunning || cmd == nil {
		t.Fatalf("replay = %#v, check running = %t", m.pendingDestructiveActions, m.notifyReconcileRunning)
	}
	m = reconcileNotificationsNow(t, m)
	if len(conn.closedIDs) != 1 || conn.closedIDs[0] != 12 || len(m.pendingNotifyActions[3]) != 1 {
		t.Fatalf("closed = %#v, pending = %#v; want only the replayed notification closed", conn.closedIDs, m.pendingNotifyActions)
	}
}

// A folder kept current by background sync alone stays quiet (#332).
func TestBackgroundSyncedFolderSendsNoNotification(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux sends through the notifier")
	}
	for name, tc := range map[string]struct {
		pref db.MailboxPref
		want bool
	}{
		"ordinary folder":  {db.MailboxPref{}, true},
		"background sync":  {db.MailboxPref{BackgroundSync: true}, false},
		"in Unified Inbox": {db.MailboxPref{BackgroundSync: true, Unified: true}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", t.TempDir()) // never the real notify-send
			f := newUndoTestFixture(t, 1)
			m := f.model
			conn := newFakeNotifyConn()
			m.notifier = conn
			m.cfg.Display.Notifications = true
			for i := range m.mailboxes {
				if m.mailboxes[i].ID == f.source.ID {
					m.mailboxes[i].Name = "Lists"
					m.setPref(m.mailboxes[i].AccountID, "Lists", func(p *db.MailboxPref) { *p = tc.pref })
				}
			}
			_, cmd := m.Update(MailboxSyncedMsg{MailboxID: f.source.ID, NewCount: 1, NewMessages: f.messages[:1]})
			runCmd(cmd)
			if got := conn.actions != nil; got != tc.want {
				t.Fatalf("notified = %v, want %v", got, tc.want)
			}
		})
	}
}
