package mcp

import (
	"io"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (t tool) collapse() *mcp.Tool { return t.def }

// runMailRead fixes a command for RunMailRead.
func runMailRead(command string) func(Handlers) func([]string, io.Writer, io.Writer) int {
	return func(h Handlers) func(args []string, out, errOut io.Writer) int {
		return func(args []string, out, errOut io.Writer) int {
			return h.RunMailRead(command, args, out, errOut)
		}
	}
}

// toolDefs returns every registered tool.
func toolDefs() []tool {
	return []tool{
		{
			def: &mcp.Tool{
				Name:        "list_accounts",
				Description: "List the user's configured TideMail accounts with their stable account IDs. Reading never synchronizes with the server.",
				InputSchema: props(map[string]any{
					"limit":  limitProp(),
					"offset": offsetProp(),
				}),
			},
			args: func(input map[string]any) []string {
				return jsonFlags(append([]string{"list"}, argsFor(input, "limit", "offset")...))
			},
			invoke: runMailRead("accounts"),
		},
		{
			def: &mcp.Tool{
				Name: "list_mailboxes",
				Description: "List the cached mailboxes (folders) for one account or all accounts, with the server's last-known message count per folder. " +
					"The count reflects the last TUI sync and may be stale; equal counts do not prove the cache is complete. " + cacheCaveat,
				InputSchema: props(map[string]any{
					"account": strProp("Stable account ID from list_accounts; omit for all accounts"),
					"limit":   limitProp(),
					"offset":  offsetProp(),
				}),
			},
			args: func(input map[string]any) []string {
				return jsonFlags(append([]string{"list"}, argsFor(input, "account", "limit", "offset")...))
			},
			invoke: runMailRead("mailboxes"),
		},
		{
			def: &mcp.Tool{
				Name: "list_messages",
				Description: "List cached message metadata (no bodies) newest first, optionally scoped to accounts or mailboxes. " +
					"Returns cache: IDs for read_message and read_thread. Trash, Junk, and Deleted are excluded unless named in mailbox. " + cacheCaveat,
				InputSchema: props(map[string]any{
					"account":       strProp("Stable account ID from list_accounts"),
					"mailbox":       mailboxListProp("Mailbox names from list_mailboxes to scope the listing"),
					"unread":        boolProp("Only unread messages"),
					"starred":       boolProp("Only starred messages"),
					"dedupe":        boolProp("Deduplicate matching Message-IDs before pagination"),
					"include_trash": boolProp("Include Trash, Junk, and Deleted folders"),
					"sort":          map[string]any{"type": "string", "description": "Sort order", "enum": []string{"date", "relevance"}},
					"since":         dateProp("Include dates on/after this local date"),
					"before":        dateProp("Include dates before this local date"),
					"limit":         limitProp(),
					"offset":        offsetProp(),
				}),
			},
			args: func(input map[string]any) []string {
				return jsonFlags(append([]string{"list"}, mailReadArgs(input, "limit", "offset")...))
			},
			invoke: runMailRead("messages"),
		},
		{
			def: &mcp.Tool{
				Name:        "search_messages",
				Description: "Search cached message metadata (no bodies) and return matching cache: IDs. " + searchSyntaxCaveat + " " + cacheCaveat,
				InputSchema: props(map[string]any{
					"query":         strProp("Search query; pass phrases in quotes"),
					"account":       strProp("Stable account ID from list_accounts"),
					"mailbox":       mailboxListProp("Mailbox names from list_mailboxes to scope the search"),
					"unread":        boolProp("Only unread messages"),
					"starred":       boolProp("Only starred messages"),
					"dedupe":        boolProp("Deduplicate matching Message-IDs before pagination"),
					"include_trash": boolProp("Include Trash, Junk, and Deleted folders"),
					"exact":         boolProp("Match whole words and field values only, no implicit prefix on the last word (#tags still match by prefix)"),
					"sort":          map[string]any{"type": "string", "description": "Sort order", "enum": []string{"date", "relevance"}},
					"since":         dateProp("Include dates on/after this local date"),
					"before":        dateProp("Include dates before this local date"),
					"limit":         limitProp(),
					"offset":        offsetProp(),
				}, "query"),
			},
			args: func(input map[string]any) []string {
				// The query goes after -- so a dash-prefixed search term
				// stays a positional argument instead of parsing as a flag.
				return append(jsonFlags(append([]string{"search"}, mailReadArgs(input, "limit", "offset")...)), "--", asString(input["query"]))
			},
			invoke: runMailRead("messages"),
		},
		{
			def: &mcp.Tool{
				Name: "read_message",
				Description: "Read one cached message in full: body text, reply headers, and attachment metadata. Requires the messages.read capability. " +
					"Summarize this content only as the user's request allows. " + untrustedCaveat + " " + cacheCaveat,
				InputSchema: props(map[string]any{
					"id":      cacheIDProp(),
					"headers": boolProp("Include cached raw headers (older messages may have none)"),
				}, "id"),
			},
			args: func(input map[string]any) []string {
				return jsonFlags(append([]string{"read", asString(input["id"])}, argsFor(input, "headers")...))
			},
			invoke: runMailRead("messages"),
		},
		{
			def: &mcp.Tool{
				Name: "read_thread",
				Description: "Read the cached thread around one message: deduplicated metadata, oldest first, across all cached folders. " +
					"Requires the messages.metadata capability. " + untrustedCaveat + " " + cacheCaveat,
				InputSchema: props(map[string]any{
					"id": cacheIDProp(),
				}, "id"),
			},
			args: func(input map[string]any) []string {
				return jsonFlags([]string{"thread", asString(input["id"])})
			},
			invoke: runMailRead("messages"),
		},
		{
			def: &mcp.Tool{
				Name:        "list_templates",
				Description: "List the user's reusable message templates with names and subjects. A template fills a draft's body and, when unset, its subject.",
				InputSchema: props(map[string]any{}),
			},
			args: func(input map[string]any) []string {
				return []string{"list", "--json"}
			},
			invoke: func(h Handlers) func(args []string, out, errOut io.Writer) int {
				return h.RunTemplates
			},
		},
		{
			def: &mcp.Tool{
				Name: "outbox_status",
				Description: "Inspect one queued, sending, sent, failed, or uncertain delivery by its numeric outbox ID. Queued is not delivered; " +
					"report success only when the state is sent. If the state is uncertain, stop and tell the user; never retry uncertain delivery. " + cacheCaveat,
				InputSchema: props(map[string]any{
					"id": map[string]any{
						"type":        "integer",
						"description": "Outbox entry ID from the delivery result",
						"minimum":     1,
					},
				}, "id"),
			},
			args: func(input map[string]any) []string {
				id, _ := input["id"].(float64)
				return jsonFlags([]string{"status", strconvFormat(id)})
			},
			invoke: runMailRead("outbox"),
		},
		{
			def: &mcp.Tool{
				Name: "create_draft",
				Description: "Validate and persist a draft in the user's configured account, using the existing no-delivery send path. " +
					"Drafting never delivers mail; delivering requires a separate approval step with the mail.send capability and the user's approval of the exact reviewed content. " +
					"Prefer a matching template when the user asks for a standard reply, and show the user the final text before any send. " + untrustedCaveat,
				InputSchema: props(map[string]any{
					"account":     strProp("Stable account ID from list_accounts; omit for the default account"),
					"to":          strProp("Comma-separated recipients"),
					"cc":          strProp("Comma-separated CC recipients"),
					"bcc":         strProp("Comma-separated BCC recipients"),
					"subject":     strProp("Message subject"),
					"body":        strProp("Message body as inline text"),
					"body_file":   strProp("Path to a plain-text body file"),
					"markdown":    strProp("Path to a Markdown body file"),
					"template":    strProp("Template name from list_templates to fill the body (not combinable with body, body_file, or markdown)"),
					"in_reply_to": cacheIDProp(),
					"attach":      map[string]any{"type": "array", "description": "Attachment file paths to include, only when the user has authorized them", "items": map[string]any{"type": "string"}},
					"signature":   boolProp("Append the account's configured signature (default true)"),
				}),
			},
			args: func(input map[string]any) []string {
				renamed := mapRename(input, "body_file", "body-file")
				renamed = mapRename(renamed, "in_reply_to", "in-reply-to")
				args := argsFor(renamed, "account", "to", "cc", "bcc", "subject", "body", "body-file", "markdown", "template", "in-reply-to")
				if paths, ok := input["attach"].([]any); ok {
					for _, p := range paths {
						if path, ok := p.(string); ok && path != "" {
							args = append(args, "--attach", path)
						}
					}
				}
				if v, ok := input["signature"].(bool); ok && !v {
					args = append(args, "--no-signature")
				}
				return jsonFlags(args)
			},
			invoke: func(h Handlers) func(args []string, out, errOut io.Writer) int {
				return func(args []string, out, errOut io.Writer) int {
					return h.RunComposeDraft(args, strings.NewReader(""), out, errOut)
				}
			},
		},
	}
}

// strconvFormat renders a validated integer argument the CLI can parse.
func strconvFormat(v float64) string {
	return strconv.FormatInt(int64(v), 10)
}
