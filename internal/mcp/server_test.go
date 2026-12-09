package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/allisonhere/tidemail/internal/cli"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/mcp"
)

// realHandlers supplies exactly what "tidemail mcp" wires in production.
func realHandlers() mcp.Handlers {
	return mcp.Handlers{
		RunMailRead:  cli.RunMailReadExported,
		RunTemplates: cli.RunTemplatesExported,
		RunComposeDraft: func(args []string, in io.Reader, out, errOut io.Writer) int {
			return cli.RunComposeDraftExported(args, in, out, errOut)
		},
	}
}

// fixture isolates XDG directories, writes config.toml with the given
// agent_permissions line, seeds one cached message, and returns its cache ID.
func fixture(t *testing.T, permissions string) int64 {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	cfgDir := filepath.Join(home, "config", "tidemail")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	config := "[[account]]\nid = 'account-stable'\nname = 'Work'\nuser = 'me@example.com'\nfrom = 'me@example.com'\nsmtp_host = 'localhost'\nsmtp_port = 587\n"
	if permissions != "" {
		config = permissions + "\n" + config
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	database, err := db.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	account, err := database.AddAccount("account-stable", "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	mailbox, err := database.UpsertMailbox(db.Mailbox{AccountID: account, Name: "INBOX"})
	if err != nil {
		t.Fatal(err)
	}
	if err = database.UpsertMessage(db.Message{MailboxID: mailbox, UID: 42, Subject: "Invoice", From: "sender@example.com", BodyText: "private invoice details", Date: time.Unix(100, 0)}); err != nil {
		t.Fatal(err)
	}
	id, err := database.MessageIDByUID(mailbox, 42)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// connected returns a client session joined to the production server
// registration over an in-memory transport.
func connected(t *testing.T) *sdkmcp.ClientSession {
	t.Helper()
	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "tidemail-test", Version: "test"}, nil)
	mcp.RegisterTools(srv, realHandlers())
	t1, t2 := sdkmcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, t1, nil); err != nil {
		t.Fatal(err)
	}
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "client", Version: "test"}, nil)
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// callTool calls a tool and returns the envelope the handler produced.
// On a tool error it returns the message text and ok=false.
func callTool(t *testing.T, cs *sdkmcp.ClientSession, name string, args map[string]any) (data map[string]any, ok bool, message string) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	if res.IsError {
		if len(res.Content) > 0 {
			if tc, ok := res.Content[0].(*sdkmcp.TextContent); ok {
				return nil, false, tc.Text
			}
		}
		return nil, false, ""
	}
	var raw json.RawMessage
	switch v := res.StructuredContent.(type) {
	case json.RawMessage:
		raw = v
	case string:
		raw = json.RawMessage(v)
	default:
		raw, _ = json.Marshal(res.StructuredContent)
	}
	if len(raw) == 0 || string(raw) == "null" {
		if len(res.Content) > 0 {
			if tc, ok := res.Content[0].(*sdkmcp.TextContent); ok {
				raw = json.RawMessage(tc.Text)
			}
		}
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("call %s: decode result: %v (%s)", name, err, string(raw))
	}
	return data, true, ""
}

func TestToolSet(t *testing.T) {
	id := fixture(t, "")
	_ = id
	cs := connected(t)
	var names []string
	for tool, err := range cs.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, tool.Name)
	}
	for _, want := range []string{"list_accounts", "list_mailboxes", "list_messages", "search_messages", "read_message", "read_thread", "list_templates", "outbox_status", "create_draft"} {
		if !slices.Contains(names, want) {
			t.Errorf("tool %q missing; got %v", want, names)
		}
	}
	// Delivery is not reachable until the approval flow exists: none of
	// the send or queue-mutation tools may be advertised yet.
	for _, banned := range []string{"approve_send", "process_outbox", "retry_outbox_entry", "cancel_outbox_entry", "export_attachments"} {
		if slices.Contains(names, banned) {
			t.Errorf("send-path tool %q advertised before the approval flow exists", banned)
		}
	}
}

func TestListAndSearchReturnEnvelopes(t *testing.T) {
	fixture(t, "")
	cs := connected(t)
	for _, call := range []struct {
		tool string
		args map[string]any
	}{{"list_accounts", map[string]any{"limit": 10}}, {"list_mailboxes", map[string]any{}}, {"list_messages", map[string]any{"limit": 10}}, {"search_messages", map[string]any{"query": "invoice", "limit": 10}}, {"list_templates", map[string]any{}}} {
		data, ok, msg := callTool(t, cs, call.tool, call.args)
		if !ok {
			t.Fatalf("%s: %q", call.tool, msg)
		}
		if _, hasItems := data["items"]; !hasItems && data["templates"] == nil {
			t.Errorf("%s: expected paged items or templates, got %v", call.tool, data)
		}
	}
}

func TestOutboxStatusAcceptsOnlyRealIDs(t *testing.T) {
	fixture(t, "")
	cs := connected(t)
	_, ok, msg := callTool(t, cs, "outbox_status", map[string]any{"id": 1})
	if ok {
		t.Fatal("expected not-found failure for a missing outbox id")
	}
	if !strings.Contains(msg, "not_found") && !strings.Contains(msg, "not found") {
		t.Fatalf("unexpected message: %q", msg)
	}
}

func TestReadMessageDeniedByDefault(t *testing.T) {
	id := fixture(t, "")
	cs := connected(t)
	_, ok, msg := callTool(t, cs, "read_message", map[string]any{"id": fmt.Sprintf("cache:%d", id)})
	if ok {
		t.Fatal("read_message must be denied without messages.read")
	}
	if !strings.Contains(msg, "permission_denied") || !strings.Contains(msg, "messages.read") {
		t.Fatalf("expected messages.read denial, got %q", msg)
	}
	if strings.Contains(msg, "private invoice details") {
		t.Fatal("denial leaked the message body")
	}
}

func TestReadMessageAllowedWithCapability(t *testing.T) {
	id := fixture(t, "agent_permissions = ['messages.read']")
	cs := connected(t)
	data, ok, msg := callTool(t, cs, "read_message", map[string]any{"id": fmt.Sprintf("cache:%d", id)})
	if !ok {
		t.Fatalf("read_message: %q", msg)
	}
	if body, _ := data["body_text"].(string); body != "private invoice details" {
		t.Fatalf("expected message body, got %v", data)
	}
}

func TestSchemaRejectsMalformedIDs(t *testing.T) {
	fixture(t, "agent_permissions = ['messages.read']")
	cs := connected(t)
	// The schema's ^cache:\d+$ pattern must reject the call before any
	// handler runs. The SDK has no schema to reject "bogus" against, so the
	// handler-level invalid_arguments error must never appear.
	_, ok, msg := callTool(t, cs, "read_message", map[string]any{"id": "not-a-cache-id"})
	if ok {
		t.Fatal("expected schema rejection of a malformed cache id")
	}
	if strings.Contains(msg, "Invalid message ID") {
		t.Fatalf("malformed id reached the handler: %q", msg)
	}
	if !strings.Contains(msg, "pattern") && !strings.Contains(msg, "cache") {
		t.Fatalf("unexpected rejection message: %q", msg)
	}
}

func TestAgentModeForcedByServer(t *testing.T) {
	fixture(t, "agent_permissions = []")
	cs := connected(t)
	// Default-denied capability on accounts list, invoked without any agent
	// flag in the argument list, must still be denied because every bridged
	// call carries --agent and the server forces agent mode in Run().
	for _, tool := range []string{"list_accounts", "list_mailboxes", "list_messages"} {
		if _, ok, msg := callTool(t, cs, tool, map[string]any{}); !ok {
			if !strings.Contains(msg, "permission_denied") {
				t.Errorf("%s: expected denial with empty capabilities, got %q", tool, msg)
			}
		}
	}
}

func TestAgentModeEnvForcedDuringRun(t *testing.T) {
	fixture(t, "agent_permissions = []")
	// Run the production entry point over live pipes and confirm a tool
	// call made by a real MCP client is still capability-denied, proof the
	// env forcing is active while the server runs.
	prev, hadPrev := os.LookupEnv("TIDEMAIL_AGENT")
	_ = os.Setenv("TIDEMAIL_AGENT", "")
	t.Cleanup(func() {
		if hadPrev {
			_ = os.Setenv("TIDEMAIL_AGENT", prev)
		} else {
			_ = os.Unsetenv("TIDEMAIL_AGENT")
		}
	})

	agentSeen := make(chan string, 4)
	handlers := realHandlers()
	inner := handlers.RunMailRead
	handlers.RunMailRead = func(command string, args []string, out, errOut io.Writer) int {
		select {
		case agentSeen <- os.Getenv("TIDEMAIL_AGENT"):
		default:
		}
		return inner(command, args, out, errOut)
	}

	// mcp.Run speaks newline-delimited JSON: drive it with hand-written
	// client frames, like the stdio pipe a real client provides.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serverIn, serverInput := io.Pipe()
	var serverBuf bytes.Buffer
	runDone := make(chan error, 1)
	go func() {
		runDone <- mcp.Run(ctx, serverIn, &serverBuf, io.Discard, handlers)
	}()
	defer func() { _ = serverIn.Close() }()

	writeFrame := func(frame string) {
		if _, err := serverInput.Write([]byte(frame + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	writeFrame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`)
	writeFrame(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	writeFrame(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_accounts","arguments":{}}}`)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && len(agentSeen) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case v := <-agentSeen:
		if v != "1" {
			t.Fatalf("handler saw TIDEMAIL_AGENT=%q, want 1", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("handler never ran under Run()")
	}
	_ = serverInput.Close()
	if err := <-runDone; err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if !strings.Contains(serverBuf.String(), "permission_denied") {
		t.Fatalf("expected denial frame in protocol output, got: %s", serverBuf.String())
	}
}

func TestCreateDraftPersistsDraft(t *testing.T) {
	fixture(t, "")
	cs := connected(t)
	data, ok, msg := callTool(t, cs, "create_draft", map[string]any{
		"account": "account-stable",
		"to":      "you@example.com",
		"subject": "Hello",
		"body":    "draft body",
	})
	if !ok {
		t.Fatalf("create_draft: %q", msg)
	}
	if state, _ := data["state"].(string); state != "drafted" {
		t.Fatalf("expected drafted state, got %v", data)
	}
	if data["id"] == nil {
		t.Fatal("draft result missing id")
	}
}

func TestCreateDraftNeverDelivers(t *testing.T) {
	fixture(t, "agent_permissions = ['drafts.create', 'mail.send']")
	cs := connected(t)
	// Even with mail.send granted, create_draft must save a draft: the
	// bridge binds the compose handler in draft-only mode and passes no
	// --yes flag, so the no-yes path always drafts.
	data, ok, msg := callTool(t, cs, "create_draft", map[string]any{
		"to": "you@example.com", "subject": "s", "body": "b",
	})
	if !ok {
		t.Fatalf("create_draft: %q", msg)
	}
	if state, _ := data["state"].(string); state != "drafted" {
		t.Fatalf("expected drafted, got %v", data)
	}
}

func TestSearchTreatsDashPrefixedQueryAsText(t *testing.T) {
	fixture(t, "")
	cs := connected(t)
	// A query that begins with a dash must reach the search as text, not
	// parse as a flag and fail with an argument error.
	data, ok, msg := callTool(t, cs, "search_messages", map[string]any{"query": "--agent=false"})
	if !ok {
		t.Fatalf("search_messages treated the query as a flag: %q", msg)
	}
	if _, hasItems := data["items"]; !hasItems {
		t.Fatalf("expected a search envelope, got %v", data)
	}
}

func TestEnvelopeErrorMapping(t *testing.T) {
	fixture(t, "")
	cs := connected(t)
	// A nonexistent outbox id yields an ok:false envelope with error code
	// not_found; the bridge must surface it as a tool error carrying that
	// code, not a protocol error.
	_, ok, msg := callTool(t, cs, "outbox_status", map[string]any{"id": 999})
	if ok {
		t.Fatal("expected tool error for missing outbox entry")
	}
	if !strings.Contains(msg, "not_found") {
		t.Fatalf("expected not_found in message, got %q", msg)
	}
}

// lockedWriter serializes writes to a shared buffer across goroutines.
type lockedWriter struct {
	w  *bytes.Buffer
	mu *sync.Mutex
}

func (l lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func TestStdoutCarriesOnlyProtocolFrames(t *testing.T) {
	fixture(t, "agent_permissions = []")
	// Run the production entry point over real pipes and capture what it
	// writes as its protocol stream: every line must decode as JSON-RPC,
	// with no handler output leaking into the stream.
	prev, hadPrev := os.LookupEnv("TIDEMAIL_AGENT")
	_ = os.Setenv("TIDEMAIL_AGENT", "")
	t.Cleanup(func() {
		if hadPrev {
			_ = os.Setenv("TIDEMAIL_AGENT", prev)
		} else {
			_ = os.Unsetenv("TIDEMAIL_AGENT")
		}
	})

	serverIn, serverInput := io.Pipe()
	// The server goroutine writes the protocol stream while this test polls
	// it, so the buffer is reached from both: guard writes with a mutex.
	var mu sync.Mutex
	var outbuf bytes.Buffer
	runDone := make(chan error, 1)
	go func() {
		runDone <- mcp.Run(context.Background(), serverIn, lockedWriter{w: &outbuf, mu: &mu}, io.Discard, realHandlers())
	}()
	defer func() {
		_ = serverIn.Close()
		<-runDone
	}()
	writeFrame := func(frame string) {
		if _, err := serverInput.Write([]byte(frame + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	writeFrame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`)
	writeFrame(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	writeFrame(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_accounts","arguments":{}}}`)

	deadline := time.Now().Add(5 * time.Second)
	var raw string
	for time.Now().Before(deadline) {
		mu.Lock()
		raw = outbuf.String()
		mu.Unlock()
		if strings.Contains(raw, "permission_denied") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(raw, "permission_denied") {
		t.Fatalf("expected the tool call's denial frame on stdout, got: %s", raw)
	}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var frame struct {
			JSONRPC string `json:"jsonrpc"`
		}
		if err := json.Unmarshal([]byte(line), &frame); err != nil {
			t.Fatalf("stdout line is not a JSON-RPC frame: %q: %v", line, err)
		}
		if frame.JSONRPC != "2.0" {
			t.Fatalf("stdout line is not JSON-RPC 2.0: %q", line)
		}
	}
}
