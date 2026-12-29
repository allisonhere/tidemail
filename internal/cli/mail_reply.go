package cli

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/allisonhere/tidemail/internal/db"
)

// replyHeaders resolves a cached message ID (as printed by messages list, for
// example cache:123) to that message and the References value for a reply to
// it, built as the interactive reply does: the original's References plus its
// Message-ID. On
// failure it returns the exit code, error ID and message for mailResult.
func replyHeaders(value string) (original db.Message, references string, code int, id, msg string) {
	cacheID, err := readID(value)
	if err != nil {
		return db.Message{}, "", 2, "invalid_arguments", "invalid --in-reply-to; use an ID from messages list, such as cache:123"
	}
	database, err := db.Open()
	if err != nil {
		return db.Message{}, "", 1, "database_error", "cannot open mail cache"
	}
	defer database.Close()
	m, err := database.GetMessage(cacheID)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Message{}, "", 1, "not_found", "cached message for --in-reply-to not found"
	}
	if err != nil {
		return db.Message{}, "", 1, "database_error", "cannot read cached message"
	}
	if strings.TrimSpace(m.MessageID) == "" {
		return db.Message{}, "", 2, "invalid_arguments", "that message has no Message-ID to reply to"
	}
	return m, strings.TrimSpace(m.References + " " + m.MessageID), 0, "", ""
}
