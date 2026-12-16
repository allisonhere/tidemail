package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/filter"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/allisonhere/tidemail/internal/mailtag"
)

// applyFilterAction performs a rule's action on msg, mutating both the IMAP
// server (when client != nil and the message has a UID) and the local database.
// It resolves — and for move/spam creates — the destination folder as needed.
// client may be nil for local-only accounts (no IMAPHost) and dry tests.
//
// It returns acted=true when the message was actually changed (moved, deleted,
// marked, ...). acted=false with a nil error means the action was a no-op.
func applyFilterAction(ctx context.Context, database *db.DB, client *imapClient.Client, source db.Mailbox, msg db.Message, action filter.Action) (bool, error) {
	// Every remote write below acts on msg.UID in source.
	ctx = uidWriteContext(ctx, database, source.ID, source.Name)
	switch action.Type {
	case filter.ActionMarkRead:
		if client != nil && msg.UID != 0 {
			if err := client.MarkSeen(ctx, source.Name, msg.UID, true); err != nil {
				return false, err
			}
		}
		if err := database.MarkRead(msg.ID, true); err != nil {
			return false, err
		}
		return true, nil

	case filter.ActionTag:
		return addTag(ctx, database, client, source, msg, action.Key)

	case filter.ActionArchive:
		target, err := database.FindArchiveMailbox(source.AccountID)
		if err != nil {
			return false, err
		}
		return moveMessage(ctx, database, client, source, msg, target)

	case filter.ActionSpam:
		target, err := database.FindJunkMailbox(source.AccountID)
		if err != nil {
			target, err = resolveOrCreateFolder(ctx, database, client, source.AccountID, "Junk")
			if err != nil {
				return false, err
			}
		}
		return moveMessage(ctx, database, client, source, msg, target)

	case filter.ActionMove:
		target, err := resolveOrCreateFolder(ctx, database, client, source.AccountID, action.Target)
		if err != nil {
			return false, err
		}
		return moveMessage(ctx, database, client, source, msg, target)

	case filter.ActionDelete:
		var trash *db.Mailbox
		if t, err := database.FindTrashMailbox(source.AccountID); err == nil {
			trash = &t
		}
		if client != nil && msg.UID != 0 {
			plan, target := remoteDeletePlan(source, trash)
			if plan == remoteDeleteMoveToTrash {
				if err := client.MoveMessage(ctx, source.Name, msg.UID, target.Name); err != nil {
					return false, err
				}
			} else if err := client.DeleteMessage(ctx, source.Name, msg.UID); err != nil {
				return false, err
			}
		}
		if err := database.DeleteMessage(msg.ID); err != nil {
			return false, err
		}
		return true, nil

	default:
		return false, fmt.Errorf("unknown filter action %q", action.Type)
	}
}

// addTag sets an IMAP keyword on msg, on the server first. A message that already
// has it is left alone (acted=false), so running a rule again costs nothing.
func addTag(ctx context.Context, database *db.DB, client *imapClient.Client, source db.Mailbox, msg db.Message, keyword string) (bool, error) {
	if err := mailtag.ValidateKeyword(keyword); err != nil {
		return false, err
	}
	if mailtag.Has(msg.Flags, keyword) {
		return false, nil
	}
	flags := append(slices.Clone(msg.Flags), keyword)
	if client != nil && msg.UID != 0 {
		validity, err := database.MailboxUIDValidity(source.ID)
		if err != nil {
			return false, err
		}
		if flags, err = client.SetKeyword(ctx, source.Name, msg.UID, validity, keyword, true); err != nil {
			return false, err
		}
	}
	if err := database.ApplyServerFlags(source.ID, map[uint32][]string{msg.UID: flags}); err != nil {
		return false, err
	}
	return true, nil
}

// applyMatchedRules performs the actions of rules, as matchRules returned them, on
// msg. acted says whether anything changed; handled whether an action other than
// adding a tag did, so the message no longer counts as new. It stops at the first
// error: a later rule may depend on the tag that could not be set.
func applyMatchedRules(ctx context.Context, database *db.DB, client *imapClient.Client, source db.Mailbox, msg db.Message, rules []compiledRule) (acted, handled bool, err error) {
	for _, cr := range rules {
		did, err := applyFilterAction(ctx, database, client, source, msg, cr.rule.Action)
		if err != nil {
			return acted, handled, err
		}
		acted = acted || did
		handled = handled || (did && cr.rule.Action.Type != filter.ActionTag)
	}
	return acted, handled, nil
}

// moveMessage moves msg from source to target. It returns acted=true when a move
// actually happened (false when target == source, a no-op).
func moveMessage(ctx context.Context, database *db.DB, client *imapClient.Client, source db.Mailbox, msg db.Message, target db.Mailbox) (bool, error) {
	if target.ID == source.ID {
		return false, nil
	}
	if client != nil && msg.UID != 0 {
		if err := client.MoveMessage(ctx, source.Name, msg.UID, target.Name); err != nil {
			return false, err
		}
	}
	if client != nil && msg.UID != 0 {
		return true, database.EvictMessage(msg.ID)
	}
	if err := database.MoveMessage(msg.ID, target.ID); err != nil {
		return false, err
	}
	return true, nil
}

// resolveFolder returns the account's mailbox named name (case insensitive)
// without creating it. found is false when no such folder exists.
func resolveFolder(database *db.DB, accountID int64, name string) (db.Mailbox, bool, error) {
	mbs, err := database.ListMailboxes(accountID)
	if err != nil {
		return db.Mailbox{}, false, err
	}
	for _, mb := range mbs {
		if strings.EqualFold(mb.Name, name) || strings.EqualFold(mb.DisplayName, name) {
			return mb, true, nil
		}
	}
	return db.Mailbox{}, false, nil
}

// resolveOrCreateFolder returns the account's mailbox named name (case
// insensitive), creating it on the server (when client != nil) and locally when
// it does not yet exist.
func resolveOrCreateFolder(ctx context.Context, database *db.DB, client *imapClient.Client, accountID int64, name string) (db.Mailbox, error) {
	if mb, found, err := resolveFolder(database, accountID, name); err != nil || found {
		return mb, err
	}
	mbs, err := database.ListMailboxes(accountID)
	if err != nil {
		return db.Mailbox{}, err
	}
	// Servers with an "INBOX." personal namespace (Dovecot, Courier) reject a
	// bare top-level CREATE, so qualify the name before asking for it.
	fullName, delimiter := qualifyFolderName(name, mbs)
	if client != nil {
		if err := client.CreateMailbox(ctx, fullName); err != nil {
			return db.Mailbox{}, err
		}
	}
	mailbox := db.Mailbox{
		AccountID:   accountID,
		Name:        fullName,
		DisplayName: displayNameForDelimiter(fullName, delimiter),
		Delimiter:   delimiter,
	}
	id, err := database.UpsertMailbox(mailbox)
	if err != nil {
		return db.Mailbox{}, err
	}
	mailbox.ID = id
	return mailbox, nil
}
