package mailapp

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/allisonhere/tidemail/internal/smtp"
)

// DraftSyncRecentWindow is how far back a sweep looks for drafts that still need uploading. Older
// local drafts stay on this computer until they are edited again.
const DraftSyncRecentWindow = 14 * 24 * time.Hour

func isGmail(acfg config.AccountConfig) bool {
	return strings.EqualFold(strings.TrimSpace(acfg.Provider), "Gmail") ||
		strings.EqualFold(strings.TrimSpace(acfg.IMAPHost), "imap.gmail.com")
}

// DraftSyncEligible reports whether a draft may be uploaded to the account's Drafts folder. Drafts
// that will be signed or encrypted with PGP never are: their plain text stays on this computer.
func DraftSyncEligible(acfg config.AccountConfig, d db.Draft) bool {
	if strings.TrimSpace(acfg.IMAPHost) == "" || d.PGPSign || d.PGPEncrypt {
		return false
	}
	return strings.TrimSpace(d.To+d.CC+d.BCC+d.Subject+d.BodyText) != "" || len(d.Attachments) > 0
}

// recipients keeps what the user typed, one entry per address when it parses and the raw text when
// it does not: a half-typed address must not stop a draft from being saved.
func recipients(value string) []string {
	value = strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.TrimSpace(value))
	if value == "" {
		return nil
	}
	if list, err := mail.ParseAddressList(value); err == nil {
		out := make([]string, 0, len(list))
		for _, a := range list {
			out = append(out, a.String())
		}
		return out
	}
	return []string{value}
}

// BuildDraftMessage turns a stored draft into the message that is uploaded as its server copy.
func BuildDraftMessage(acfg config.AccountConfig, d db.Draft) smtp.OutgoingMessage {
	from := strings.TrimSpace(d.SenderFrom)
	if from == "" {
		from = smtp.AccountSender(acfg)
	}
	msg := smtp.OutgoingMessage{
		From:       from,
		To:         recipients(d.To),
		CC:         recipients(d.CC),
		BCC:        recipients(d.BCC),
		Subject:    strings.NewReplacer("\r", " ", "\n", " ").Replace(d.Subject),
		Body:       d.BodyText,
		InReplyTo:  strings.NewReplacer("\r", "", "\n", "").Replace(d.InReplyTo),
		References: strings.NewReplacer("\r", "", "\n", "").Replace(d.References),
		Draft:      true,
	}
	if !sendsPlain(acfg, d) {
		msg.HTMLBody = smtp.MarkdownToHTML(d.BodyText)
	}
	for _, a := range d.Attachments {
		msg.Attachments = append(msg.Attachments, smtp.Attachment{Name: strings.NewReplacer("\r", "", "\n", "").Replace(a.Filename), Data: a.Data})
	}
	return msg
}

// PushDraft uploads a draft to the account's Drafts folder, replacing the copy uploaded last time,
// and records where it now lives. It does nothing, and reports false, when the draft is not dirty or
// cannot be uploaded (see DraftSyncEligible). On error the draft stays dirty, so the next call retries.
func PushDraft(ctx context.Context, database *db.DB, sessions *imapClient.SessionPool, acfg config.AccountConfig, draftID int64) (bool, error) {
	if database == nil || sessions == nil {
		return false, nil
	}
	d, err := database.GetDraft(draftID)
	if err != nil {
		return false, err
	}
	if !d.Dirty || !DraftSyncEligible(acfg, d) {
		return false, nil
	}
	if queued, err := database.DraftQueued(d.ID); err != nil || queued {
		return false, err
	}
	accountID, err := database.AccountIDByConfigID(acfg.ID)
	if err != nil {
		return false, err
	}
	drafts, err := database.FindDraftsMailbox(accountID)
	if err != nil {
		return false, err
	}
	msg := BuildDraftMessage(acfg, d)
	msg.EnsureIdentity(msg.From) // a new Message-ID per upload; the previous copy is removed below
	raw := smtp.BuildRaw(acfg, msg)

	oldUID, oldMessageID := d.RemoteUID, d.RemoteMessageID
	oldMailbox := drafts
	if d.MailboxID != 0 && d.MailboxID != drafts.ID {
		// The previous copy lives in another folder (the draft was mirrored from there): look it up.
		if mb, err := database.GetMailbox(d.MailboxID); err == nil {
			oldMailbox = mb
		}
	}
	var newUID uint32
	var removeErr error
	err = sessions.Do(ctx, acfg, func(client *imapClient.Client) error {
		var err error
		newUID, err = client.AppendDraft(ctx, drafts.Name, raw, msg.Date, msg.MessageID)
		if err != nil {
			return err
		}
		if oldUID != 0 {
			removeErr = removeRemote(ctx, database, client, acfg, oldMailbox, oldUID, oldMessageID)
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if err := database.MarkDraftPushed(d.ID, drafts.ID, newUID, msg.MessageID, d.UpdatedAt); err != nil {
		return true, err
	}
	if oldUID != 0 && removeErr == nil {
		_ = database.DeleteMessageByUID(oldMailbox.ID, oldUID)
	}
	if removeErr != nil {
		return true, fmt.Errorf("draft uploaded, but the previous copy could not be removed: %w", removeErr)
	}
	return true, nil
}

// removeRemote deletes one draft copy from the server. On Gmail, expunging from a folder only removes
// that folder's label, so the copy is moved to Trash and expunged there instead (see PurgeViaTrash).
func removeRemote(ctx context.Context, database *db.DB, client *imapClient.Client, acfg config.AccountConfig, mailbox db.Mailbox, uid uint32, messageID string) error {
	// A UID is only meaningful for the mailbox state it was cached from; refuse if the server renumbered.
	if validity, err := database.MailboxUIDValidity(mailbox.ID); err == nil && validity != 0 {
		ctx = imapClient.WithUIDValidity(ctx, mailbox.Name, validity)
	}
	if isGmail(acfg) && strings.TrimSpace(messageID) != "" {
		if trash, err := database.FindTrashMailbox(mailbox.AccountID); err == nil && trash.ID != mailbox.ID {
			return client.PurgeViaTrash(ctx, mailbox.Name, trash.Name, []imapClient.PurgeMessage{{UID: uid, MessageID: messageID}})
		}
	}
	return client.DeleteMessages(ctx, mailbox.Name, []uint32{uid})
}

// RemoveRemoteDraft deletes the server copy of a draft, if it has one, and its cached row. It is used
// when a draft is discarded or sent.
func RemoveRemoteDraft(ctx context.Context, database *db.DB, sessions *imapClient.SessionPool, acfg config.AccountConfig, d db.Draft) error {
	if d.RemoteUID == 0 || d.MailboxID == 0 || strings.TrimSpace(acfg.IMAPHost) == "" || sessions == nil {
		return nil
	}
	mailbox, err := database.GetMailbox(d.MailboxID)
	if err != nil {
		return err
	}
	if err := sessions.Do(ctx, acfg, func(client *imapClient.Client) error {
		return removeRemote(ctx, database, client, acfg, mailbox, d.RemoteUID, d.RemoteMessageID)
	}); err != nil {
		return err
	}
	return database.DeleteMessageByUID(mailbox.ID, d.RemoteUID)
}

// smtpRaw renders a draft's server copy; it exists so tests can inspect the bytes that are uploaded.
func smtpRaw(acfg config.AccountConfig, d db.Draft) []byte {
	msg := BuildDraftMessage(acfg, d)
	msg.EnsureIdentity(msg.From)
	return smtp.BuildRaw(acfg, msg)
}
