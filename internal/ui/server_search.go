package ui

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	imapClient "github.com/allisonhere/tidemail/internal/imap"
	tea "github.com/charmbracelet/bubbletea"
)

const serverSearchLimit = 25

type serverSearchFolder struct {
	mailbox db.Mailbox
	account config.AccountConfig
}

type serverSearchMatch struct {
	id                                          int64
	accountID, account, mailbox, mailboxDisplay string
}

type serverSearchDone struct {
	generation               uint64
	matches                  []serverSearchMatch
	searched, failed, capped int
	firstFailure             string
}

func (m Model) serverSearchQuery() string {
	if entry, ok := m.highlightedSearch(); ok && m.searchEditing {
		return strings.TrimSpace(entry)
	}
	return m.searchQuery
}

func (m Model) serverSearchAvailable() bool {
	return m.searchMode && m.serverSearchQuery() != "" && m.db != nil && m.sessions != nil && len(m.cfg.Accounts) > 0
}

func (m *Model) resetServerSearch() {
	if m.serverSearchCancel != nil {
		m.serverSearchCancel()
		m.serverSearchCancel = nil
	}
	m.serverSearchMatches = nil
	m.serverSearchNote = ""
}

func (m Model) startServerSearch() (tea.Model, tea.Cmd) {
	if !m.serverSearchAvailable() || m.serverSearchCancel != nil {
		return m, nil
	}
	var folders []serverSearchFolder
	for _, mailbox := range m.mailboxes {
		if hasFlag(mailbox.Flags, "\\Noselect") || m.isDraftsMailbox(mailbox) {
			continue
		}
		account, err := m.accountCfgForMailbox(mailbox.ID)
		if err == nil && account.IMAPHost != "" {
			folders = append(folders, serverSearchFolder{mailbox, account})
		}
	}
	if len(folders) == 0 {
		m.setStatus("No server folders available. Sync your accounts and try again.", true)
		return m, m.clearStatusCmd()
	}

	query := m.serverSearchQuery()
	if query != m.searchQuery {
		m.clearMessages()
		m.searchInput.SetValue(query)
		m.searchQuery = query
	}
	m, record := m.commitSearch()
	m.resetServerSearch()
	m.searchGeneration++
	generation := m.searchGeneration
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	m.serverSearchCancel = cancel
	m.searchPending = false
	m.focused = paneMessages
	database, sessions := m.db, m.sessions
	search := func() tea.Msg {
		defer cancel()
		result := serverSearchDone{generation: generation, matches: make([]serverSearchMatch, 0)}
		for i, folder := range folders {
			if ctx.Err() != nil {
				result.failed += len(folders) - i
				if result.firstFailure == "" {
					result.firstFailure = "server search timed out"
				}
				break
			}
			matches, capped, err := searchServerFolder(ctx, database, sessions, folder, query)
			if err != nil {
				result.failed++
				if result.firstFailure == "" {
					result.firstFailure = config.RedactSecrets(err.Error(), config.Config{Accounts: []config.AccountConfig{folder.account}})
				}
				continue
			}
			result.searched++
			if capped {
				result.capped++
			}
			result.matches = append(result.matches, matches...)
		}
		return result
	}
	return m, tea.Batch(record, search)
}

func searchServerFolder(ctx context.Context, database *db.DB, sessions *imapClient.SessionPool, folder serverSearchFolder, query string) ([]serverSearchMatch, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	mailbox := folder.mailbox
	var ids []int64
	var capped bool
	err := sessions.Do(ctx, folder.account, func(client *imapClient.Client) error {
		ctx := uidWriteContext(ctx, database, mailbox.ID, mailbox.Name)
		messages, validity, err := client.SearchTextWithValidity(ctx, mailbox.Name, query, serverSearchLimit+1)
		if errors.Is(err, imapClient.ErrUIDValidityChanged) {
			return fmt.Errorf("sync %s before searching it again: %w", mailbox.Name, err)
		}
		if err != nil {
			return err
		}
		capped = len(messages) > serverSearchLimit
		ids, err = database.CacheServerSearchMatches(ctx, mailbox.ID, validity, messages[:min(len(messages), serverSearchLimit)])
		return err
	})
	if err != nil {
		return nil, false, err
	}
	display := displayNameForDelimiter(mailbox.Name, mailbox.Delimiter)
	matches := make([]serverSearchMatch, 0, len(ids))
	for _, id := range ids {
		matches = append(matches, serverSearchMatch{id, folder.account.ID, folder.account.Name, mailbox.Name, display})
	}
	return matches, capped, nil
}

func (m Model) finishServerSearch(result serverSearchDone) (tea.Model, tea.Cmd) {
	if !m.searchMode || m.serverSearchCancel == nil || result.generation != m.searchGeneration {
		return m, nil
	}
	m.serverSearchCancel = nil
	m.serverSearchNote = "Server search"
	if result.failed > 0 {
		m.serverSearchNote += fmt.Sprintf(" · %d unavailable", result.failed)
	}
	if result.capped > 0 {
		m.serverSearchNote += fmt.Sprintf(" · %d limited to %d", result.capped, serverSearchLimit)
	}
	m.searchPending = true
	if result.searched == 0 {
		m.serverSearchNote = "Cached search · servers unavailable"
		m.setStatus("Server search failed: "+result.firstFailure, true)
		return m, m.searchAllMessagesCmd(m.searchQuery)
	}
	m.serverSearchMatches = result.matches
	return m, m.searchAllMessagesCmd(m.searchQuery)
}

func loadServerSearchMessages(database *db.DB, matches []serverSearchMatch, unreadFirst bool) ([]db.Message, error) {
	messages := make([]db.Message, 0, len(matches))
	for _, match := range matches {
		msg, err := database.GetMessage(match.id)
		if errors.Is(err, sql.ErrNoRows) {
			continue // Deleted or moved after the results were cached.
		}
		if err != nil {
			return nil, err
		}
		msg.AccountConfigID, msg.AccountName = match.accountID, match.account
		msg.MailboxRawName, msg.MailboxName = match.mailbox, match.mailboxDisplay
		messages = append(messages, msg)
	}
	sort.Slice(messages, func(i, j int) bool {
		a, b := messages[i], messages[j]
		if unreadFirst && a.Read != b.Read {
			return !a.Read
		}
		if !a.Date.Equal(b.Date) {
			return a.Date.After(b.Date)
		}
		return a.ID > b.ID
	})
	return messages, nil
}

func (m Model) searchScopeText() string {
	switch {
	case m.serverSearchCancel != nil:
		return "Searching servers…"
	case m.serverSearchNote != "":
		return m.serverSearchNote
	case strings.TrimSpace(m.searchQuery) == "":
		return "Search cached mail"
	default:
		return "Cached search"
	}
}
