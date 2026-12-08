package ecosystem

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/allisonhere/tidemail/internal/db"
)

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:12])
}

func timeAt(unix int64) time.Time { return time.Unix(unix, 0) }

func answeredKey(msgRef, part string) string {
	return "ecosystem.invitation.answered." + hash(msgRef+"\x00"+part)
}

// MarkAnswered records, in TideMail's own cache, that the user answered the
// invitation in a message part. The record never leaves TideMail; it keeps
// mail.invitations.list and the invitation card from offering the same
// invitation again.
func MarkAnswered(database *db.DB, msgRef, part, response string, at time.Time) error {
	return database.SetSetting(answeredKey(msgRef, part), response+"|"+at.UTC().Format(time.RFC3339))
}

// Answered reports whether the invitation was answered, and how and when.
func Answered(database *db.DB, msgRef, part string) (response string, at time.Time, ok bool) {
	v, err := database.GetSetting(answeredKey(msgRef, part))
	if err != nil || v == "" {
		return "", time.Time{}, false
	}
	r, ts, _ := strings.Cut(v, "|")
	t, _ := time.Parse(time.RFC3339, ts)
	return r, t, r != ""
}
