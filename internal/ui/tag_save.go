package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/allisonhere/tidemail/internal/db"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	"github.com/allisonhere/tidemail/internal/mailtag"
)

const (
	// tagSaveTimeout bounds saving one tag on one account's messages, including
	// the wait for a sync that is using the account's connection.
	tagSaveTimeout = 60 * time.Second
	// tagSaveRetry is how often an archive, move or delete whose undo time is up
	// looks again whether its messages' tags are saved.
	tagSaveRetry = 200 * time.Millisecond
)

// tagSaves tracks the tag changes on their way to the server.
type tagSaves struct {
	lastID  uint64
	pending []*tagSave
	// last is each account's latest change. The next one runs after it, so adding
	// a tag and then removing it ends without the tag.
	last map[int64]func() tagSaveResult
}

// tagSave is one tag being added to messages, or removed from them.
type tagSave struct {
	id       uint64
	name     string
	enabled  bool
	messages map[int64]bool
	parts    []func() tagSaveResult // one per account
	// run saves the parts and returns the outcome. It does the work once, however
	// often it is called, so quitting can wait for a save or start it itself.
	run func() tagSaveResult
}

type tagSaveResult struct {
	saved  int
	failed []MessageRef
	err    error // the first one
}

func (r *tagSaveResult) fail(msgs []db.Message, err error) {
	for _, msg := range msgs {
		r.failed = append(r.failed, MessageRef{ID: msg.ID, MailboxID: msg.MailboxID})
	}
	if r.err == nil {
		r.err = err
	}
}

type tagSaveMsg struct {
	id     uint64
	result tagSaveResult
}

// startTagSave queues save and returns the command that carries it out.
func (m *Model) startTagSave(save *tagSave) tea.Cmd {
	m.mailTags.saves.lastID++
	save.id = m.mailTags.saves.lastID
	save.run = sync.OnceValue(func() tagSaveResult {
		results := make([]tagSaveResult, len(save.parts))
		var wg sync.WaitGroup
		for i, part := range save.parts {
			wg.Go(func() { results[i] = part() })
		}
		wg.Wait()
		var all tagSaveResult
		for _, r := range results {
			all.saved += r.saved
			all.failed = append(all.failed, r.failed...)
			if all.err == nil {
				all.err = r.err
			}
		}
		return all
	})
	m.mailTags.saves.pending = append(slices.Clone(m.mailTags.saves.pending), save)
	m.mailTags.searchVersion++
	verb := "Adding"
	if !save.enabled {
		verb = "Removing"
	}
	m.setStatus(verb+" #"+sanitizePluginLine(save.name)+"…", false)
	return func() tea.Msg { return tagSaveMsg{id: save.id, result: save.run()} }
}

// tagSavePart prepares one account's share of a tag change. msgs are all in the
// account, in any of its folders.
func (m *Model) tagSavePart(accountID int64, msgs []db.Message, keywords []string, enabled bool) func() tagSaveResult {
	database, sessions := m.db, m.sessions
	account, cfgErr := m.accountCfgForMailbox(msgs[0].MailboxID)
	type folder struct {
		id   int64
		name string
		msgs []db.Message
	}
	var folders []folder
	for _, msg := range msgs {
		i := slices.IndexFunc(folders, func(f folder) bool { return f.id == msg.MailboxID })
		if i < 0 {
			f := folder{id: msg.MailboxID}
			if mailbox := m.mailboxByID(msg.MailboxID); mailbox != nil {
				f.name = mailbox.Name
			}
			i, folders = len(folders), append(folders, f)
		}
		folders[i].msgs = append(folders[i].msgs, msg)
	}
	previous := m.mailTags.saves.last[accountID]
	part := sync.OnceValue(func() (result tagSaveResult) {
		if previous != nil {
			previous()
		}
		if cfgErr != nil {
			result.fail(msgs, cfgErr)
			return result
		}
		if sessions == nil || account.IMAPHost == "" {
			result.fail(msgs, errors.New("a connected IMAP account is required to change tags"))
			return result
		}
		ctx, cancel := context.WithTimeout(context.Background(), tagSaveTimeout)
		defer cancel()
		for _, f := range folders {
			outcome := tagSaveResult{}
			err := sessions.Do(ctx, account, func(client *imapClient.Client) error {
				var err error
				outcome, err = saveFolderTags(ctx, database, client, f.id, f.name, f.msgs, keywords, enabled)
				return err
			})
			if err != nil {
				outcome = tagSaveResult{}
				outcome.fail(f.msgs, err)
			}
			result.saved += outcome.saved
			result.failed = append(result.failed, outcome.failed...)
			if result.err == nil {
				result.err = outcome.err
			}
		}
		return result
	})
	if m.mailTags.saves.last == nil {
		m.mailTags.saves.last = map[int64]func() tagSaveResult{}
	}
	m.mailTags.saves.last[accountID] = part
	return part
}

// saveFolderTags changes the keywords of messages in one folder with a single
// server command, then caches the flags the server reports. An error means none
// of them can be counted as saved.
func saveFolderTags(ctx context.Context, database *db.DB, client *imapClient.Client, mailboxID int64, mailboxName string, msgs []db.Message, keywords []string, enabled bool) (tagSaveResult, error) {
	var result tagSaveResult
	// The rows are read again now that sync cannot run: a folder reset or a move
	// must not turn an old UID into a different message.
	var current []db.Message
	var uids []uint32
	for _, msg := range msgs {
		row, err := database.GetMessage(msg.ID)
		switch {
		case err != nil:
			result.fail([]db.Message{msg}, imapClient.ErrMessageGone)
		case row.MailboxID != msg.MailboxID || row.UID != msg.UID || msg.UID == 0:
			result.fail([]db.Message{msg}, errors.New("message changed; sync and try again"))
		default:
			current = append(current, msg)
			uids = append(uids, msg.UID)
		}
	}
	if len(current) == 0 {
		return result, nil
	}
	validity, err := database.MailboxUIDValidity(mailboxID)
	if err != nil {
		return result, err
	}
	found, err := client.SetKeywords(ctx, mailboxName, uids, validity, keywords, enabled)
	if err != nil {
		return result, err
	}
	for _, msg := range current {
		flags, ok := found[msg.UID]
		wrong := func(k string) bool { return mailtag.Has(flags, k) != enabled }
		switch {
		case !ok:
			result.fail([]db.Message{msg}, imapClient.ErrMessageGone)
		case slices.ContainsFunc(keywords, wrong):
			result.fail([]db.Message{msg}, imapClient.ErrTagNotSaved)
		default:
			result.saved++
		}
	}
	if err := database.ApplyServerFlags(mailboxID, found); err != nil {
		return result, fmt.Errorf("tag changed on server, but its local cache could not be saved: %w", err)
	}
	return result, nil
}

func (m Model) handleTagSaved(msg tagSaveMsg) (tea.Model, tea.Cmd) {
	i := slices.IndexFunc(m.mailTags.saves.pending, func(s *tagSave) bool { return s.id == msg.id })
	if i < 0 {
		return m, nil
	}
	save := m.mailTags.saves.pending[i]
	m.mailTags.saves.pending = slices.Delete(slices.Clone(m.mailTags.saves.pending), i, i+1)
	if len(m.mailTags.saves.pending) == 0 {
		m.mailTags.saves.last = nil
	}
	m.mailTags.searchVersion++
	m.reloadMailTags()
	cmds := []tea.Cmd{m.visibleTagMessagesCmd(), m.needsYouRefreshCmd()}
	m.setStatus(tagSaveStatus(save, msg.result), len(msg.result.failed) > 0)
	// A sync shows what the server really has for the messages that failed.
	synced := map[int64]bool{}
	for _, ref := range msg.result.failed {
		if m.overlay == overlayQuickTag {
			m.tagPicker.setTagged(tagKey(save.name), ref.ID, !save.enabled)
		}
		if !synced[ref.MailboxID] {
			synced[ref.MailboxID] = true
			cmds = append(cmds, m.syncMailboxCmd(ref.MailboxID, false))
		}
	}
	return m, tea.Batch(append(cmds, m.clearStatusCmd())...)
}

func tagSaveStatus(save *tagSave, result tagSaveResult) string {
	verb, preposition := "Added", "to"
	if !save.enabled {
		verb, preposition = "Removed", "from"
	}
	tag := "#" + sanitizePluginLine(save.name)
	done := verb + " " + tag
	if len(save.messages) > 1 {
		done += fmt.Sprintf(" %s %s", preposition, countOf(result.saved, "email"))
	}
	if len(result.failed) == 0 {
		return done
	}
	reason := "unknown error"
	if result.err != nil {
		reason = sanitizePluginLine(result.err.Error())
	}
	if result.saved == 0 {
		return fmt.Sprintf("%s was not %s: %s", tag, map[bool]string{true: "added", false: "removed"}[save.enabled], reason)
	}
	return fmt.Sprintf("%s; %d failed: %s", done, len(result.failed), reason)
}

// destructiveWaitsForTags reports whether an archive, move or delete has to wait
// because a tag is still being saved on one of its messages. Once a message has
// left its folder, the tag would no longer find it.
func (m Model) destructiveWaitsForTags(id uint64) bool {
	for _, action := range m.pendingDestructiveActions {
		if action.ID != id {
			continue
		}
		for _, entry := range action.Entries {
			for _, save := range m.mailTags.saves.pending {
				if save.messages[entry.Message.ID] {
					return true
				}
			}
		}
	}
	return false
}

func (m Model) HasPendingTags() bool { return len(m.mailTags.saves.pending) > 0 }

// FlushPendingTags finishes the tag changes still being saved. It runs on exit,
// before pending archives and before the sessions close.
func (m Model) FlushPendingTags() error {
	var errs []error
	for _, save := range m.mailTags.saves.pending {
		if result := save.run(); len(result.failed) > 0 {
			errs = append(errs, errors.New(tagSaveStatus(save, result)))
		}
	}
	return errors.Join(errs...)
}
