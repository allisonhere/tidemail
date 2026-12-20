package cli

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filename"
	"github.com/allisonhere/tidemail/internal/mailapp"
)

// runMessageExport saves one cached message as an .eml file: its exact
// RFC 822 bytes, fetched from IMAP because the cache keeps no original copy.
func runMessageExport(args []string, out, errOut io.Writer, jsonMode bool) int {
	fail := func(code, message string, status int) int {
		return readFailure(out, errOut, jsonMode, code, message, status)
	}
	fs := flag.NewFlagSet("messages export", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.BoolVar(&jsonMode, "json", jsonMode, "Print a versioned JSON envelope")
	agent := fs.Bool("agent", false, "Enforce messages.read and attachments.read (also forced by "+agentEnv+"=1)")
	dir := fs.String("out", "", "Required output directory (created if absent)")
	fs.Usage = func() {
		w := errOut
		if hasHelpFlag(args) {
			w = out
		}
		_, _ = fmt.Fprint(w, "Usage: tidemail messages export cache:ID --out DIR [--agent] [--json]\nSave one message as an .eml file, exactly as the server stores it. Fetches from IMAP\nwithout marking it read. Existing files are preserved; duplicate names receive numeric\nsuffixes. Options may precede or follow the ID.\n")
		fs.SetOutput(w)
		fs.PrintDefaults()
	}
	pos, err := parseReadFlags(fs, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return fail("invalid_arguments", err.Error(), 2)
	}
	if len(pos) != 1 || strings.TrimSpace(*dir) == "" {
		return fail("invalid_arguments", "Provide one message ID and --out DIR.", 2)
	}
	id, err := readID(pos[0])
	if err != nil {
		return fail("invalid_arguments", "Invalid message ID; use cache:ID from messages list.", 2)
	}
	cfg, err := config.Load()
	if err != nil {
		return fail("config_error", "Cannot load configuration.", 1)
	}
	// The file holds the body and every attachment, so it needs both grants.
	if agentMode(*agent) && (!mailapp.Allowed(cfg, "messages.read") || !mailapp.Allowed(cfg, "attachments.read")) {
		return fail("permission_denied", "Agent capabilities messages.read and attachments.read must both be enabled in agent_permissions.", 3)
	}
	database, err := db.Open()
	if err != nil {
		return fail("database_error", "Cannot open the mail cache.", 1)
	}
	defer database.Close()
	m, err := database.GetMessage(id)
	if errors.Is(err, sql.ErrNoRows) {
		return fail("not_found", "Cached message not found.", 1)
	}
	if err != nil {
		return fail("database_error", "Cannot read cached message.", 1)
	}
	// Fetch before creating anything, so a failure leaves no output behind.
	raw, err := fetchMessageRaw(database, cfg, m)
	if err != nil {
		return fail("message_fetch_failed", "Cannot fetch the message from IMAP; check the account connection and sync the message before retrying.", 1)
	}
	abs, err := filepath.Abs(*dir)
	if err != nil {
		return fail("output_error", "Cannot resolve output directory.", 1)
	}
	if err = os.MkdirAll(abs, 0700); err != nil {
		return fail("output_error", "Cannot create output directory.", 1)
	}
	name := filename.Message(m.Date, m.Subject)
	path, err := writeExportAttachment(abs, name, raw)
	if err != nil {
		return fail("output_error", "Cannot write the message file.", 1)
	}
	item := map[string]any{"name": name, "path": path, "size": len(raw), "type": "message/rfc822"}
	return readSuccess(out, jsonMode, map[string]any{"id": fmt.Sprintf("cache:%d", id), "items": []map[string]any{item}})
}
