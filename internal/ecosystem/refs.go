package ecosystem

import (
	"github.com/allisonhere/tidewire"
)

// MessageRef returns the stable reference of a message: tide://mail/message/
// <account>~<Message-ID>. It uses the account's stable config ID and the
// RFC 5322 Message-ID, never a cache row ID, so it survives a cache rebuild
// and means the same thing to every application. ok is false for a message
// that has no usable Message-ID or an account without a valid ID.
func MessageRef(accountConfigID, messageID string) (ref string, ok bool) {
	id, err := tidewire.MailMessageID(accountConfigID, messageID)
	if err != nil {
		return "", false
	}
	s, err := tidewire.Ref{App: "mail", Type: "message", ID: id}.Format()
	return s, err == nil
}

// ThreadRef returns the reference of the conversation whose first message has
// the given Message-ID.
func ThreadRef(accountConfigID, rootMessageID string) (string, bool) {
	id, err := tidewire.MailMessageID(accountConfigID, rootMessageID)
	if err != nil {
		return "", false
	}
	s, err := tidewire.Ref{App: "mail", Type: "thread", ID: id}.Format()
	return s, err == nil
}

// DraftRef returns the reference of a local draft.
func DraftRef(id int64) string {
	return tidewire.Ref{App: "mail", Type: "draft", ID: itoa(id)}.String()
}

// ParseMessageRef validates a message or thread reference and returns the
// account ID and Message-ID it names. Any other kind of reference, including
// valid references to other applications, is rejected.
func ParseMessageRef(s string, allowThread bool) (account, messageID string, err error) {
	r, err := tidewire.ParseRef(s)
	if err != nil {
		return "", "", err
	}
	if r.App != "mail" || (r.Type != "message" && (!allowThread || r.Type != "thread")) {
		return "", "", tidewire.Errorf(tidewire.CodeInvalid, "expected a mail message reference")
	}
	return tidewire.SplitMailMessageID(r.ID)
}

// ParseDraftRef returns the local draft ID a mail/draft reference names.
func ParseDraftRef(s string) (int64, error) {
	r, err := tidewire.ParseRef(s)
	if err != nil {
		return 0, err
	}
	if r.App != "mail" || r.Type != "draft" {
		return 0, tidewire.Errorf(tidewire.CodeInvalid, "expected a mail draft reference")
	}
	var n int64
	for _, c := range r.ID {
		if c < '0' || c > '9' || n > 1<<50 {
			return 0, tidewire.Errorf(tidewire.CodeInvalid, "invalid draft ID")
		}
		n = n*10 + int64(c-'0')
	}
	if n == 0 {
		return 0, tidewire.Errorf(tidewire.CodeInvalid, "invalid draft ID")
	}
	return n, nil
}
