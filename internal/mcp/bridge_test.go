package mcp

import (
	"io"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestRunCLIForwardsHandlerWarnings checks that a handler which emits both a
// success envelope and a warning on stderr has the warning attached to the
// tool result, where the client can see it. Process stderr reaches no one.
func TestRunCLIForwardsHandlerWarnings(t *testing.T) {
	invoke := func(args []string, out, errOut io.Writer) int {
		_, _ = io.WriteString(out, `{"schema_version":1,"ok":true,"data":{"items":[]}}`)
		_, _ = io.WriteString(errOut, "warning: delivery recorded; Sent copy failed")
		return 0
	}
	result, err := runCLI([]string{"list", "--json", "--agent"}, invoke)
	if err != nil {
		t.Fatalf("runCLI: %v", err)
	}
	if result.IsError {
		t.Fatal("envelope was ok:true; result must not be an error")
	}
	if len(result.Content) != 2 {
		t.Fatalf("expected data block plus warning block, got %d blocks: %#v", len(result.Content), result.Content)
	}
	block, ok := result.Content[1].(*mcp.TextContent)
	if !ok {
		t.Fatalf("second content block must be text, got %#v", result.Content[1])
	}
	if !strings.Contains(block.Text, "Sent copy failed") {
		t.Fatalf("second content block must carry the warning, got %q", block.Text)
	}
	if !strings.Contains(result.Content[0].(*mcp.TextContent).Text, `"items"`) {
		t.Fatalf("first content block must still carry the data, got %#v", result.Content[0])
	}
}

// TestRunCLIKeepsErrorEnvelopeAlone checks that an ok:false envelope does not
// grow a second warning block: the error result is the diagnosis.
func TestRunCLIKeepsErrorEnvelopeAlone(t *testing.T) {
	invoke := func(args []string, out, errOut io.Writer) int {
		_, _ = io.WriteString(out, `{"schema_version":1,"ok":false,"error":{"code":"not_found","message":"Outbox item not found."}}`)
		_, _ = io.WriteString(errOut, "unrelated stderr noise")
		return 1
	}
	result, err := runCLI([]string{"status", "1", "--json", "--agent"}, invoke)
	if err != nil {
		t.Fatalf("runCLI: %v", err)
	}
	if !result.IsError {
		t.Fatal("ok:false envelope must map to a tool error")
	}
	if len(result.Content) != 1 {
		t.Fatalf("error result must carry only the diagnosis, got %#v", result.Content)
	}
}
