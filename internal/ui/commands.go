package ui

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/allisonhere/tidemail/internal/db"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) handleCommandPaletteKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	items := m.filteredCommandItems()
	switch {
	case keyMatches(msg, m.keys.Cancel):
		m.closeCommandPalette(false)
		return m, nil
	case keyMatches(msg, m.keys.Up):
		if len(items) > 0 {
			m.commandCursor = (m.commandCursor - 1 + len(items)) % len(items)
		}
		return m, nil
	case keyMatches(msg, m.keys.Down), keyMatches(msg, m.keys.Tab):
		if len(items) > 0 {
			m.commandCursor = (m.commandCursor + 1) % len(items)
		}
		return m, nil
	case keyMatches(msg, m.keys.Confirm):
		if len(items) == 0 {
			return m, nil
		}
		item := items[clamp(m.commandCursor, 0, len(items)-1)]
		if !item.enabled {
			return m, nil
		}
		m.closeCommandPalette(true)
		return m.executeCommand(item.id)
	default:
		var cmd tea.Cmd
		m.commandInput, cmd = m.commandInput.Update(msg)
		items = m.filteredCommandItems()
		m.commandCursor = clamp(m.commandCursor, 0, max(0, len(items)-1))
		return m, cmd
	}
}

func (m *Model) openCommandPalette(origin overlayMode, ctx commandPaletteContext) {
	m.commandPaletteOrigin = origin
	m.commandPaletteContext = ctx
	m.overlay = overlayCommandPalette
	m.commandInput.Reset()
	m.commandInput.Focus()
	m.commandCursor = 0
}

func (m *Model) closeCommandPalette(run bool) {
	m.commandInput.Blur()
	origin := m.commandPaletteOrigin
	m.commandPaletteOrigin = overlayNone
	m.commandPaletteContext = commandPaletteMain
	if run {
		m.overlay = origin
		return
	}
	if origin != overlayNone {
		m.overlay = origin
		return
	}
	m.overlay = overlayNone
}

func (m Model) commandItems() []commandItem {
	switch m.commandPaletteContext {
	case commandPaletteCompose:
		return m.composeCommandItems()
	case commandPaletteSummary:
		return m.summaryCommandItems()
	case commandPaletteSaveAttach:
		return m.saveAttachCommandItems()
	case commandPaletteLinks:
		return m.linkCommandItems()
	default:
		return m.mainCommandItems()
	}
}

func (m Model) mainCommandItems() []commandItem {
	// The Drafts pane lists m.drafts, indexed by the same cursor that indexes
	// cached messages elsewhere, so message actions would hit an unrelated row.
	inDrafts := m.selectedDraftsMailbox()
	hasMessage := m.activeMessageRowCount() > 0 && m.focused != paneAccounts && !inDrafts
	hasContent := m.contentMessageID != 0 && !inDrafts
	hasMailbox := m.selectedMailbox() != nil
	items := []commandItem{
		{id: "outbox", label: "Open Outbox (queued, failed, and sent mail)", enabled: true},
		{id: "compose", label: "Compose new message", enabled: len(m.cfg.Accounts) > 0},
		{id: "reply", label: "Reply to current message", enabled: hasContent || hasMessage},
		{id: "reply-all", label: "Reply all to current message", enabled: hasContent || hasMessage},
		{id: "forward", label: "Forward current message", enabled: hasContent || hasMessage},
		{id: "archive", label: "Archive current message", enabled: hasMessage},
		{id: "move", label: "Move current message", enabled: hasMessage},
		{id: "quick-tag", label: "Tag current message", enabled: hasMessage},
		{id: "goto-folder", label: "Go to folder (fuzzy filter)", enabled: len(m.mailboxes) > 0},
		{id: "delete", label: "Delete current message", enabled: hasMessage},
		{id: "delete-forever", label: "Delete current message forever (skips Trash)", enabled: hasMessage},
		{id: "toggle-read", label: "Toggle read/unread", enabled: hasMessage},
		{id: "new-folder", label: "New folder (select a folder or account first)", enabled: len(m.accounts) > 0},
		{id: "rename-folder", label: "Rename selected folder", enabled: hasMailbox},
		{id: "delete-folder", label: "Delete selected folder", enabled: hasMailbox},
		{id: "empty-folder", label: "Empty Trash or Junk (deletes every message on the server)", enabled: m.emptyFolderLabel() != ""},
		{id: "hide-folder", label: "Hide or unhide selected folder", enabled: hasMailbox},
		{id: "unified-folder", label: "Include or remove selected folder in Unified Inbox", enabled: hasMailbox},
		{id: "show-hidden-folders", label: m.showHiddenFoldersLabel(), enabled: len(m.mailboxes) > 0},
		{id: "sync", label: "Sync current mailbox", enabled: hasMailbox},
		{id: "sync-all", label: "Sync all mailboxes", enabled: len(m.mailboxes) > 0},
		{id: "background-sync", label: "Start or stop background sync of selected folder", enabled: hasMailbox},
		{id: "accounts", label: "Manage accounts", enabled: true},
		{id: "filters", label: "Manage filters (AI rules)", enabled: true},
		{id: "clear-search-history", label: "Clear search history", enabled: m.db != nil},
		{id: "settings", label: "Open settings", enabled: true},
		{id: "shortcuts", label: "Change keyboard shortcuts", enabled: true},
		{id: "keyboard-settings", label: "Keyboard settings (keymap, Vim style)", enabled: true},
		{id: "support", label: "Support Tidemail", enabled: true},
	}
	for _, jump := range jumpTitles {
		items = append(items, commandItem{id: jump.id, label: jump.title, enabled: true})
	}
	if m.serverSearchAvailable() && m.serverSearchCancel == nil {
		items = append(items, commandItem{id: "search-servers", label: "Search mail servers for the current query", enabled: true})
	}
	items = append(items, m.needsYouCommandItems()...)
	items = append(items, m.waitingCommandItems()...)
	items = append(items, m.snoozeCommandItems()...)
	layout := "Switch to the 2.0 email layout (preview)"
	if m.cfg.Display.HTMLLayout {
		layout = "Switch to the classic email layout"
	}
	items = append(items, commandItem{id: "email-layout", label: layout, enabled: true})
	items = append(items, commandItem{id: "view-source", label: "View message source", enabled: hasMessage || hasContent})
	items = append(items, commandItem{id: "save-eml", label: "Save message as .eml file…", enabled: hasMessage || hasContent})
	items = append(items, commandItem{id: "open-attachment", label: "Open attachment…", enabled: hasContent && len(m.contentAttachments) > 0})
	items = append(items, commandItem{id: "plugin-catalog", label: "Browse available plugins…", enabled: true})
	if _, ok := m.pgpPlugin(); ok {
		items = append(items, commandItem{id: "pgp-decode", label: "Decrypt / verify (PGP)", enabled: hasMessage || hasContent})
	}
	return append(items, m.pluginCommandItems(hasMessage)...)
}

func (m Model) composeCommandItems() []commandItem {
	canRemove := len(m.compose.attachments) > 0
	canCycleSender := len(m.compose.accounts) > 1
	_, hasPGP := m.pgpComposePlugin()
	formatLabel := "Send as plain text"
	if m.compose.plainText() {
		formatLabel = "Send as HTML"
	}
	items := []commandItem{
		{id: "compose-send", label: "Send message", enabled: true},
		{id: "compose-schedule", label: "Schedule send", enabled: true},
		{id: "compose-spell", label: "Spell check (offline)", enabled: editorSpell != nil},
		{id: "compose-grammar", label: "Run grammar check", enabled: true},
		{id: "compose-template", label: "Insert template…", enabled: true},
		{id: "compose-attach", label: "Attach file", enabled: true},
		{id: "compose-remove-attach", label: "Remove last attachment", enabled: canRemove},
		{id: "compose-format", label: formatLabel, enabled: true},
		{id: "compose-cycle-sender", label: "Change sender", enabled: canCycleSender},
		{id: "compose-close", label: "Close compose", enabled: true},
	}
	if hasPGP {
		items = append(items,
			commandItem{id: "compose-pgp-sign", label: pgpToggleLabel("Sign message (PGP)", m.compose.pgpSign), enabled: true},
			commandItem{id: "compose-pgp-encrypt", label: pgpToggleLabel("Encrypt message (PGP)", m.compose.pgpEncrypt), enabled: true})
	}
	return items
}

func (m Model) summaryCommandItems() []commandItem {
	ready := !m.summaryGenerating && m.summaryErr == "" && m.summaryMessage.Summary != ""
	return []commandItem{
		{id: "summary-copy", label: "Copy summary", enabled: ready},
		{id: "summary-save", label: "Save summary as .md", enabled: ready},
		{id: "summary-close", label: "Close summary", enabled: true},
	}
}

const openLinkCommand = "open-link:"

// linkCommandItems lists the links on the focused line, each with the host it
// really opens.
func (m Model) linkCommandItems() []commandItem {
	items := make([]commandItem, len(m.commandPaletteLinks))
	room := min(m.width-6, 72) - 12 // the row's width after its margins and "Open "
	withHost := func(label, link string) string {
		host := linkDestinationSuffix(link)
		return truncate(label, max(8, room-lipgloss.Width(host))) + host // never cut the host
	}
	for i, link := range m.commandPaletteLinks {
		label := m.contentLinkLabels[link]
		switch {
		case label == "" || label == link:
			label = link
		case linkLabelMismatch(label, link):
			label = withHost("! "+label, link)
		default:
			label = withHost(label, link)
		}
		items[i] = commandItem{id: openLinkCommand + strconv.Itoa(i), label: "Open " + label, enabled: true}
	}
	return items
}

func (m Model) saveAttachCommandItems() []commandItem {
	canSave := m.saveAttachPicker.currentDir != "" && (m.saveAttachPickerKind != saveAttachKindAttachments || len(m.contentAttachments) > 0)
	canUp := m.saveAttachPicker.currentDir != "" && filepath.Dir(m.saveAttachPicker.currentDir) != m.saveAttachPicker.currentDir
	return []commandItem{
		{id: "save-attach-save", label: "Save to current folder", enabled: canSave},
		{id: "save-attach-up", label: "Go to parent folder", enabled: canUp},
		{id: "save-attach-cancel", label: "Cancel", enabled: true},
	}
}

func (m Model) filteredCommandItems() []commandItem {
	q := strings.ToLower(strings.TrimSpace(m.commandInput.Value()))
	items := m.commandItems()
	if q == "" {
		return items
	}
	filtered := make([]commandItem, 0, len(items))
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.label), q) || strings.Contains(strings.ToLower(item.id), q) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func (m Model) executeCommand(id string) (tea.Model, tea.Cmd) {
	if n, ok := strings.CutPrefix(id, openLinkCommand); ok {
		if i, err := strconv.Atoi(n); err == nil && i < len(m.commandPaletteLinks) {
			return m, m.openReaderLink(m.commandPaletteLinks[i])
		}
		return m, nil
	}
	if isJump(id) {
		return m.jump(id)
	}
	switch id {
	case "email-layout":
		m.cfg.Display.HTMLLayout = !m.cfg.Display.HTMLLayout
		if m.saveConfig() != nil {
			return m, m.clearStatusCmd() // saveConfig said why
		}
		m.refreshContentAfterPaneResize()
		name := "classic"
		if m.cfg.Display.HTMLLayout {
			name = "2.0 preview"
		}
		m.setStatus("email layout: "+name, false)
		return m, m.clearStatusCmd()
	case "outbox":
		m.openOutbox()
		return m, nil
	case "open-attachment":
		return m.startOpenAttachment()
	case "compose":
		acfg, _ := m.cfg.DefaultAccount()
		m.compose = NewCompose(acfg, m.cfg.Accounts, m.addressBook)
		m.overlay = overlayCompose
		return m, nil
	case "hide-folder":
		m.focused = paneAccounts
		return m.toggleHideSelectedFolder()
	case "unified-folder":
		m.focused = paneAccounts
		return m.toggleUnifiedSelectedFolder()
	case "background-sync":
		m.focused = paneAccounts
		return m.toggleBackgroundSyncSelectedFolder()
	case "show-hidden-folders":
		return m.toggleShowHiddenFolders()
	case "new-folder":
		m.focused = paneAccounts
		return m.startNewFolder()
	case "rename-folder":
		m.focused = paneAccounts
		return m.startRenameFolder()
	case "delete-folder":
		m.focused = paneAccounts
		return m.startDeleteFolder()
	case "empty-folder":
		m.focused = paneAccounts
		return m.startEmptyFolder()
	case "reply":
		msg := m.commandMessage()
		if msg == nil {
			return m, nil
		}
		acfg, err := m.accountCfgForMailbox(msg.MailboxID)
		if err != nil {
			m.setStatus("reply failed: "+err.Error(), true)
			return m, m.clearStatusCmd()
		}
		m.compose = m.protectReply(focusReplyBody(NewReply(*msg, acfg, m.cfg.Accounts, m.addressBook), m.cfg.Display.ReplyFocusBody), *msg)
		m.overlay = overlayCompose
		return m, nil
	case "reply-all":
		msg := m.commandMessage()
		if msg == nil {
			return m, nil
		}
		acfg, err := m.accountCfgForMailbox(msg.MailboxID)
		if err != nil {
			m.setStatus("reply all failed: "+err.Error(), true)
			return m, m.clearStatusCmd()
		}
		m.compose = m.protectReply(focusReplyBody(NewReplyAll(*msg, acfg, m.cfg.Accounts, m.addressBook), m.cfg.Display.ReplyFocusBody), *msg)
		m.overlay = overlayCompose
		return m, nil
	case "forward":
		msg := m.commandMessage()
		if msg == nil {
			return m, nil
		}
		acfg, err := m.accountCfgForMailbox(msg.MailboxID)
		if err != nil {
			m.setStatus("forward failed: "+err.Error(), true)
			return m, m.clearStatusCmd()
		}
		m.compose = NewForward(m.forwardSource(*msg), acfg, m.cfg.Accounts, m.addressBook)
		m.overlay = overlayCompose
		return m, nil
	case "archive":
		if msg := m.commandMessage(); msg != nil {
			return m, m.scheduleArchive(m.withMixedViewCopies(m.commandRemovalMessages(*msg)))
		}
	case "move":
		m.openMovePicker(m.lineMessages())
		return m, nil
	case "quick-tag":
		return m, m.openTagPicker(m.lineMessages())
	case "goto-folder":
		m.openGotoFolder()
		return m, nil
	case "delete":
		if msg := m.commandMessage(); msg != nil {
			return m, m.deleteLine(m.commandRemovalMessages(*msg))
		}
	case "delete-forever":
		if msg := m.commandMessage(); msg != nil {
			m.pendingPermanentDelete = []db.Message{*msg}
			m.pendingNoTrashAccounts = nil
			m.overlay = overlayPermanentDeleteConfirm
			return m, nil
		}
	case "toggle-read":
		if msg := m.commandMessage(); msg != nil {
			cmd := m.setMessageReadCmd(*msg, !msg.Read, !msg.Read)
			return m, cmd
		}
	case "sync":
		if selected := m.selectedMailbox(); selected != nil {
			return m, m.syncMailboxCmd(selected.ID, true)
		}
		// Same latent silent no-op as the Sync key: say why nothing happened.
		m.setStatus("no folder selected — pick one in the sidebar first", false)
		return m, m.clearStatusCmd()
	case "sync-all":
		return m.requestSyncAll()
	case "accounts":
		m.overlay = overlayAccountManager
		m.accountManager = m.newAccountManager()
		return m, nil
	case "search-servers":
		return m.startServerSearch()
	case "clear-search-history":
		m.clearSearchHistory()
		m.setStatus("search history cleared", false)
		return m, m.clearStatusCmd()
	case "filters":
		m.filterManager = m.newFilterManager()
		m.overlay = overlayFilterManager
		return m, nil
	case "settings", "keyboard-settings":
		cmd := m.rescanCustomThemes()
		m.settings = m.newSettingsPanel()
		m.settings.pluginsAvailable = m.pluginsVisible()
		m.loadSettingsFilters()
		if id == "keyboard-settings" {
			m.settings.setActiveSection(ssKeyboard)
			m.settings.setFocusedPane(settingsPaneDetail)
			m.settings.setFocusedField(sfKeymap)
		}
		m.overlay = overlaySettings
		return m, cmd
	case "shortcuts":
		return m.openShortcuts(overlayNone, m.cfg.Keymap)
	case "support":
		if !showSupportPage {
			return m, m.openBrowserCmd(sponsorOnceURL)
		}
		cmd := m.rescanCustomThemes()
		m.settings = m.newSettingsPanel()
		m.settings.pluginsAvailable = m.pluginsVisible()
		m.loadSettingsFilters()
		m.settings.setActiveSection(ssSupport)
		m.settings.setFocusedPane(settingsPaneDetail)
		if len(supportLinks) > 0 {
			m.settings.setFocusedField(supportOpenField(0))
		}
		m.overlay = overlaySettings
		return m, tea.Batch(cmd, m.settings.supportPulseCmd())
	case "plugin-catalog":
		cmd := m.openPluginCatalog(overlayNone)
		return m, cmd
	case "view-source":
		if cur := m.commandMessage(); cur != nil {
			return m.openSource(*cur)
		}
		return m, nil
	case "save-eml":
		if cur := m.commandMessage(); cur != nil {
			return m.startSaveMessage(*cur)
		}
		return m, nil
	case "pgp-decode":
		if cur := m.commandMessage(); cur != nil {
			return m.startPGPDecode(*cur)
		}
		return m, nil
	case "plugins", "plugin-run", "plugin-reclassify-view", "plugin-cancel", "plugin-annotations", "classification-correct", "classification-reset":
		return m.executePluginCommand(id)
	case "needs-you-why", "needs-you-dismiss", "needs-you-restore":
		return m.executeNeedsYouCommand(id)
	case "waiting-why", "waiting-stop", "waiting-resume":
		return m.executeWaitingCommand(id)
	case "snooze", "snooze-unsnooze", "snooze-why":
		return m.executeSnoozeCommand(id)
	case "compose-send":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyCtrlS}, DefaultKeys)
	case "compose-schedule":
		m.openScheduleSend()
		return m, nil
	case "compose-spell":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyF7}, DefaultKeys)
	case "compose-format":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("t"), Alt: true}, DefaultKeys)
	case "compose-pgp-sign":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s"), Alt: true}, DefaultKeys)
	case "compose-pgp-encrypt":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e"), Alt: true}, DefaultKeys)
	case "compose-grammar":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyCtrlG}, DefaultKeys)
	case "compose-template":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyF6}, DefaultKeys)
	case "compose-attach":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f"), Alt: true}, DefaultKeys)
	case "compose-remove-attach":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyCtrlR}, DefaultKeys)
	case "compose-cycle-sender":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyCtrlU}, DefaultKeys)
	case "compose-close":
		return m.handleComposeWith(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
	case "summary-copy":
		return m.handleSummaryKeyWith(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'C'}}, DefaultKeys)
	case "summary-save":
		return m.handleSummaryKeyWith(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'M'}}, DefaultKeys)
	case "summary-close":
		return m.handleSummaryKeyWith(tea.KeyMsg{Type: tea.KeyEsc}, DefaultKeys)
	case "save-attach-save":
		return m.saveToPickerFolder()
	case "save-attach-up":
		m.saveAttachPickerUpDir()
		return m, nil
	case "save-attach-cancel":
		m.closeSaveAttachPicker()
		return m, nil
	}
	return m, nil
}

// forwardSource returns msg with its stored attachments loaded, so they travel
// with the forward. AttachmentData is transient, so a message read from the
// cache has none; this loads the contents (embedded images included).
func (m *Model) forwardSource(msg db.Message) db.Message {
	if msg.HasAttachment && len(msg.AttachmentData) == 0 && m.db != nil {
		atts, err := m.db.GetAttachments(msg.ID)
		if err != nil {
			m.setStatus("couldn't load attachments to forward: "+err.Error(), true)
		}
		msg.AttachmentData = atts
	}
	return msg
}
