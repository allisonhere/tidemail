package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/allisonhere/tidemail/internal/mailapp"
	tea "github.com/charmbracelet/bubbletea"
)

// draftPushDelay is how long a draft must stay unchanged before it is uploaded to the server's
// Drafts folder while its compose window is still open. Closing the compose window uploads at once.
const draftPushDelay = 10 * time.Second

// scheduleDraftPush arranges the upload of a just-saved draft. Each save supersedes the previous
// schedule, so a burst of autosaves causes one upload.
func (m *Model) scheduleDraftPush(draftID int64, immediate bool) tea.Cmd {
	if !m.cfg.Display.SyncDrafts || draftID == 0 {
		return nil
	}
	if m.draftPushGen == nil {
		m.draftPushGen = make(map[int64]uint64)
	}
	m.draftPushGen[draftID]++
	due := DraftPushDueMsg{DraftID: draftID, Gen: m.draftPushGen[draftID]}
	if immediate {
		return func() tea.Msg { return due }
	}
	return m.backgroundBuilder(func() tea.Cmd {
		return tea.Tick(draftPushDelay, func(time.Time) tea.Msg { return due })
	})
}

// pushDraftCmd uploads one draft to its account's Drafts folder.
func (m Model) pushDraftCmd(draftID int64) tea.Cmd {
	database, sessions, cfg := m.db, m.sessions, m.cfg
	return func() tea.Msg {
		if database == nil || !cfg.Display.SyncDrafts {
			return DraftPushedMsg{DraftID: draftID}
		}
		d, err := database.GetDraft(draftID)
		if err != nil {
			return DraftPushedMsg{DraftID: draftID} // discarded or sent since it was scheduled
		}
		acfg, ok := cfg.AccountByID(d.AccountConfigID)
		if !ok {
			return DraftPushedMsg{DraftID: draftID}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		pushed, err := mailapp.PushDraft(ctx, database, sessions, acfg, draftID)
		count := 0
		if pushed {
			count = 1
		}
		return DraftPushedMsg{DraftID: draftID, Count: count, Err: err}
	}
}

// sweepDraftsCmd uploads the account's recently edited drafts that never reached the server or
// failed to: drafts written by the command line, edits made offline, and retries after an error.
// A draft whose server copy was deleted elsewhere is not brought back. The draft open in compose is
// left to its own schedule.
func (m Model) sweepDraftsCmd(mailboxID int64) tea.Cmd {
	if !m.cfg.Display.SyncDrafts || m.db == nil {
		return nil
	}
	database, sessions, cfg := m.db, m.sessions, m.cfg
	openDraft := int64(0)
	if m.overlay == overlayCompose {
		openDraft = m.compose.draftID
	}
	configID, name, user := m.draftAccountIdentity(mailboxID)
	return func() tea.Msg {
		drafts, err := database.ListDrafts(configID, name, user)
		if err != nil {
			return DraftPushedMsg{Err: err}
		}
		pushed := 0
		var firstErr error
		for _, d := range drafts {
			if !d.Dirty || d.ID == openDraft || time.Since(d.UpdatedAt) > mailapp.DraftSyncRecentWindow {
				continue
			}
			acfg, ok := cfg.AccountByID(d.AccountConfigID)
			if !ok {
				continue
			}
			if d.RemoteUID != 0 {
				// Its server copy is gone from the last sync: it was deleted elsewhere. Leave it alone rather than
				// bringing a deleted draft back; editing it in compose still uploads it.
				if cached, err := database.DraftRemoteCopyCached(d); err != nil || !cached {
					continue
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			did, err := mailapp.PushDraft(ctx, database, sessions, acfg, d.ID)
			cancel()
			if did {
				pushed++
			}
			if err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if pushed == 0 && firstErr == nil {
			return nil
		}
		return DraftPushedMsg{Count: pushed, Err: firstErr}
	}
}

func (m Model) handleDraftPushed(msg DraftPushedMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.Err != nil:
		m.addToLog(fmt.Sprintf("draft sync failed: %v", msg.Err), true)
		if m.overlay != overlayCompose {
			m.setStatus(fmt.Sprintf("draft sync failed: %v", msg.Err), true)
			return m, m.clearStatusCmd()
		}
	case msg.Count > 0:
		m.addToLog(fmt.Sprintf("draft sync: uploaded %d draft(s) to the server", msg.Count), false)
	}
	return m, nil
}
