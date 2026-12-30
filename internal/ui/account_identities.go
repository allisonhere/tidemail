package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/mailapp"
)

// Sending identities: extra From addresses on one account, each with its own
// signatures (config.IdentityConfig). The account form's Identities row opens
// a list (amIdentities) with an editor (amIdentityEdit) and a delete prompt
// (amIdentityConfirmDelete). Every change stays in am.identities, which is
// form state: it is written to the config only when the account is saved,
// and Esc on the account form discards it with everything else.

// idField is a row of the identity editor.
type idField int

const (
	idFieldFrom idField = iota
	idFieldSignature
	idFieldSignatureHTML
	idFieldCount
)

// accountIdentityHitField marks an identity editor row for mouse clicks.
const accountIdentityHitField = "amidfield:"

// inForm reports whether the account form is open, including the identity
// screens opened from it. Async form results (server lookup, the password
// dialog) still apply while the user is in those screens.
func (am AccountManager) inForm() bool {
	switch am.mode {
	case amAdd, amEdit, amIdentities, amIdentityEdit, amIdentityConfirmDelete:
		return true
	}
	return false
}

// sigPickerInput is the field the HTML signature browser fills: the identity
// editor's when it was opened from there, otherwise the account's.
func (am *AccountManager) sigPickerInput() *textinput.Model {
	if am.pickReturn == amIdentityEdit {
		return &am.idSigHTMLInput
	}
	return &am.sigHTMLInput
}

// identitiesSummary is the account form's Identities row value.
func (am AccountManager) identitiesSummary() string {
	switch n := len(am.identities); n {
	case 0:
		return "None · enter to add"
	case 1:
		return "1 identity · enter to manage"
	default:
		return fmt.Sprintf("%d identities · enter to manage", n)
	}
}

// identitySignatureSummary says which signatures an identity sets itself.
func identitySignatureSummary(identity config.IdentityConfig) string {
	text := strings.TrimSpace(identity.Signature) != ""
	html := strings.TrimSpace(identity.SignatureHTMLFile) != ""
	switch {
	case text && html:
		return "own text + HTML signature"
	case text:
		return "own text signature"
	case html:
		return "own HTML signature"
	default:
		return "account signatures"
	}
}

func (am AccountManager) openIdentities() (AccountManager, tea.Cmd, bool) {
	am.identityReturn = am.mode
	am.mode = amIdentities
	am.identityCursor = clamp(am.identityCursor, 0, max(0, len(am.identities)-1))
	am.statusMsg = ""
	return am, nil, false
}

func (am AccountManager) closeIdentities() (AccountManager, tea.Cmd, bool) {
	am.mode = am.identityReturn
	am.statusMsg = ""
	am.focusField(amFieldIdentities)
	return am, nil, false
}

func (am AccountManager) updateIdentities(msg tea.Msg, keys KeyMap) (AccountManager, tea.Cmd, bool) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return am, nil, false
	}
	am.statusMsg = ""
	n := len(am.identities)
	switch {
	case keyMatches(km, keys.Cancel), keyMatches(km, keys.Back):
		return am.closeIdentities()
	case keyMatches(km, keys.Up):
		if am.identityCursor > 0 {
			am.identityCursor--
		}
	case keyMatches(km, keys.Down):
		if am.identityCursor < n-1 {
			am.identityCursor++
		}
	case keyMatches(km, keys.MoveAccountUp):
		am.moveIdentity(-1)
	case keyMatches(km, keys.MoveAccountDown):
		am.moveIdentity(1)
	case keyMatches(km, keys.Add):
		am.startIdentityEdit(-1)
	case keyMatches(km, keys.Edit), keyMatches(km, keys.Confirm):
		if n > 0 {
			am.startIdentityEdit(am.identityCursor)
		}
	case keyMatches(km, keys.Delete):
		if n > 0 {
			am.mode = amIdentityConfirmDelete
		}
	}
	return am, nil, false
}

// moveIdentity swaps the selected identity with its neighbour. The order is
// the order the compose From picker lists them in.
func (am *AccountManager) moveIdentity(delta int) {
	to := am.identityCursor + delta
	if to < 0 || to >= len(am.identities) {
		return
	}
	// A fresh slice: AccountManager is copied by value, and an earlier copy
	// must not see this one's edits through a shared backing array.
	next := slices.Clone(am.identities)
	next[am.identityCursor], next[to] = next[to], next[am.identityCursor]
	am.identities = next
	am.identityCursor = to
}

func (am AccountManager) updateIdentityConfirmDelete(msg tea.Msg, keys KeyMap) (AccountManager, tea.Cmd, bool) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return am, nil, false
	}
	switch {
	case keyMatches(km, keys.Yes), keyMatches(km, keys.Confirm):
		if am.identityCursor >= 0 && am.identityCursor < len(am.identities) {
			am.identities = slices.Delete(slices.Clone(am.identities), am.identityCursor, am.identityCursor+1)
			am.identityCursor = clamp(am.identityCursor, 0, max(0, len(am.identities)-1))
		}
		am.mode = amIdentities
	case keyMatches(km, keys.No), keyMatches(km, keys.Cancel):
		am.mode = amIdentities
	}
	return am, nil, false
}

// startIdentityEdit opens the editor on identity index, or on a blank one
// when index is -1.
func (am *AccountManager) startIdentityEdit(index int) {
	var identity config.IdentityConfig
	if index >= 0 && index < len(am.identities) {
		identity = am.identities[index]
	} else {
		index = -1
	}
	am.identityEditIndex = index
	am.idFromInput.SetValue(identity.From)
	am.idFromInput.CursorEnd()
	am.idSigArea.SetValue(identity.Signature)
	am.idSigHTMLInput.SetValue(identity.SignatureHTMLFile)
	am.idSigHTMLInput.CursorEnd()
	am.hasIdentityInvalid = false
	am.statusMsg = ""
	am.mode = amIdentityEdit
	am.focusIdentityField(idFieldFrom)
}

func (am *AccountManager) focusIdentityField(f idField) {
	am.identityField = f
	am.idFromInput.Blur()
	am.idSigArea.Blur()
	am.idSigHTMLInput.Blur()
	switch f {
	case idFieldFrom:
		am.idFromInput.Focus()
	case idFieldSignature:
		_ = am.idSigArea.Focus()
	case idFieldSignatureHTML:
		am.idSigHTMLInput.Focus()
	}
}

func (am *AccountManager) advanceIdentityField(delta int) {
	if next := int(am.identityField) + delta; next >= 0 && next < int(idFieldCount) {
		am.focusIdentityField(idField(next))
	}
}

func (am *AccountManager) updateFocusedIdentityInput(msg tea.Msg) tea.Cmd {
	if am.hasIdentityInvalid && am.identityInvalid == am.identityField {
		am.hasIdentityInvalid = false
	}
	var cmd tea.Cmd
	switch am.identityField {
	case idFieldFrom:
		am.idFromInput, cmd = am.idFromInput.Update(msg)
	case idFieldSignature:
		am.idSigArea, cmd = am.idSigArea.Update(msg)
	case idFieldSignatureHTML:
		am.idSigHTMLInput, cmd = am.idSigHTMLInput.Update(msg)
	}
	return cmd
}

// identityNavMatches is formNavMatches for the editor: every row is text, so
// a letter (j, k) is typing, never navigation.
func identityNavMatches(km tea.KeyMsg, b key.Binding) bool {
	return km.Type != tea.KeyRunes && keyMatches(km, b)
}

// identitySigCanMove reports whether the signature box still has a line to
// move to, so up and down stay inside it until its edges.
func (am AccountManager) identitySigCanMove(delta int) bool {
	if am.identityField != idFieldSignature {
		return false
	}
	if delta < 0 {
		return am.idSigArea.Line() > 0
	}
	return am.idSigArea.Line() < am.idSigArea.LineCount()-1
}

func (am AccountManager) updateIdentityEdit(msg tea.Msg, keys KeyMap) (AccountManager, tea.Cmd, bool) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return am, am.updateFocusedIdentityInput(msg), false
	}
	switch {
	case keyMatches(km, keys.Cancel):
		// Esc discards this identity's edits; the list keeps what it had.
		am.mode = amIdentities
		am.statusMsg = ""
		am.hasIdentityInvalid = false
	case keyMatches(km, keys.Save):
		return am.commitIdentity()
	case keyMatches(km, keys.AttachFile) && am.identityField == idFieldSignatureHTML:
		return am.openSigPicker()
	case keyMatches(km, keys.Tab):
		am.advanceIdentityField(1)
	case identityNavMatches(km, keys.Down):
		if am.identitySigCanMove(1) {
			return am, am.updateFocusedIdentityInput(msg), false
		}
		am.advanceIdentityField(1)
	case identityNavMatches(km, keys.Up):
		if am.identitySigCanMove(-1) {
			return am, am.updateFocusedIdentityInput(msg), false
		}
		am.advanceIdentityField(-1)
	case keyMatches(km, keys.Confirm):
		switch am.identityField {
		case idFieldSignature:
			return am, am.updateFocusedIdentityInput(msg), false
		case idFieldSignatureHTML:
			return am.commitIdentity()
		}
		am.advanceIdentityField(1)
	default:
		return am, am.updateFocusedIdentityInput(msg), false
	}
	return am, nil, false
}

// commitIdentity validates the editor and, if it passes, puts the identity
// into the form's list. Nothing reaches the config until the account is saved.
func (am AccountManager) commitIdentity() (AccountManager, tea.Cmd, bool) {
	identity := config.IdentityConfig{
		From:              strings.TrimSpace(am.idFromInput.Value()),
		Signature:         strings.TrimSpace(am.idSigArea.Value()),
		SignatureHTMLFile: strings.TrimSpace(am.idSigHTMLInput.Value()),
	}
	if field, msg := am.identityProblem(identity, am.identityEditIndex, am.identities); msg != "" {
		am.statusMsg = msg
		am.identityInvalid, am.hasIdentityInvalid = field, true
		am.focusIdentityField(field)
		return am, nil, false
	}
	// Store the canonical form, as the aliases row does.
	identity.From, _, _ = config.ParseSendingAddress(identity.From)
	next := slices.Clone(am.identities)
	if am.identityEditIndex >= 0 && am.identityEditIndex < len(next) {
		next[am.identityEditIndex] = identity
		am.identityCursor = am.identityEditIndex
	} else {
		next = append(next, identity)
		am.identityCursor = len(next) - 1
	}
	am.identities = next
	am.hasIdentityInvalid = false
	am.statusMsg = ""
	am.mode = amIdentities
	return am, nil, false
}

// identityProblem checks one identity against the account as the form now
// stands: its From must be one address that the account does not already send
// as, and its HTML file must pass the same checks as the account's. index is
// the identity's own position in list, or -1 for a new one.
func (am AccountManager) identityProblem(identity config.IdentityConfig, index int, list []config.IdentityConfig) (idField, string) {
	from := strings.TrimSpace(identity.From)
	if from == "" {
		return idFieldFrom, "FROM IS REQUIRED"
	}
	if status := hashForAtError("FROM", from); status != "" {
		return idFieldFrom, status
	}
	_, bare, err := config.ParseSendingAddress(from)
	if err != nil {
		return idFieldFrom, "FROM NEEDS AN EMAIL ADDRESS, LIKE NAME <YOU@EXAMPLE.COM>"
	}
	accountFrom := strings.TrimSpace(am.fromInput.Value())
	if accountFrom == "" {
		accountFrom = strings.TrimSpace(am.userInput.Value())
	}
	if _, accountBare, err := config.ParseSendingAddress(accountFrom); err == nil && accountBare == bare {
		return idFieldFrom, "THAT IS THE ACCOUNT'S OWN FROM ADDRESS"
	}
	for _, alias := range config.SplitAddressList(am.aliasesInput.Value()) {
		if _, aliasBare, err := config.ParseSendingAddress(alias); err == nil && aliasBare == bare {
			return idFieldFrom, "THAT ADDRESS IS ALREADY AN EMAIL ALIAS"
		}
	}
	for i, other := range list {
		if i == index {
			continue
		}
		if _, otherBare, err := config.ParseSendingAddress(other.From); err == nil && otherBare == bare {
			return idFieldFrom, "ANOTHER IDENTITY ALREADY USES THAT ADDRESS"
		}
	}
	if path := strings.TrimSpace(identity.SignatureHTMLFile); path != "" {
		if err := mailapp.CheckSignatureHTMLFile(path); err != nil {
			return idFieldSignatureHTML, "HTML SIGNATURE: " + strings.ToUpper(mailapp.SignatureHTMLReason(err))
		}
	}
	return idFieldFrom, ""
}

func (am AccountManager) identityLabelFg(field idField, chrome managerChrome) lipgloss.Color {
	switch {
	case am.hasIdentityInvalid && am.identityInvalid == field:
		return chrome.errorFg
	case am.identityField == field:
		return chrome.text
	default:
		return chrome.muted
	}
}

func (am AccountManager) viewIdentities(width, height int, chrome managerChrome) string {
	blank := lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render("")
	intro := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).Width(width).Padding(0, 2).
		Render("Extra From addresses for this account. Each can have its own signatures; a blank one uses the account's. Changes are kept when you save the account.")
	rows := []string{blank, intro, blank}
	selectedLine := 0
	for i, identity := range am.identities {
		selected := i == am.identityCursor
		if selected {
			selectedLine = viewLineCount(rows)
		}
		bg := chrome.baseBg
		fromFg := chrome.text
		if selected {
			bg = chrome.surfaceBg
		}
		gutter := lipgloss.NewStyle().Background(bg).Width(2).Render("")
		rail := gutter + softRail(chrome, selected, bg)
		fromLine := rail + lipgloss.NewStyle().Background(bg).Foreground(fromFg).Bold(true).Render(truncate(identity.From, max(1, width-6)))
		sigLine := rail + lipgloss.NewStyle().Background(bg).Foreground(chrome.muted).Render(identitySignatureSummary(identity))
		card := clampView(padStyled(fromLine, width, bg)+"\n"+padStyled(sigLine, width, bg), width, 2, bg)
		rows = append(rows, listRowHit(i, am.identityCursor, card), blank)
	}
	if len(am.identities) == 0 {
		rows = append(rows, lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).Width(width).Padding(0, 2).
			Render("No identities. "+sentence(pressText(shownKeys.Add))+" to add one."))
	}

	bodyH := max(1, height-2)
	lines := strings.Split(strings.Join(rows, "\n"), "\n")
	offset := settingsScrollOffset(len(lines), selectedLine+1, bodyH)
	end := min(len(lines), offset+bodyH)
	body := clampView(lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render(strings.Join(lines[offset:end], "\n")), width, bodyH, chrome.baseBg)

	actionPairs := []string{hintKey(shownKeys.Add), "add", "esc", "back"}
	if len(am.identities) > 0 {
		actionPairs = []string{hintKey(shownKeys.Add), "add", hintKey(shownKeys.Edit), "edit", hintKey(shownKeys.Delete), "delete", hintKeys(shownKeys.MoveAccountDown, shownKeys.MoveAccountUp), "move", "esc", "back"}
	}
	parts := []string{body}
	if status := am.renderStatusBar(width, chrome); status != "" {
		parts = append(parts, status)
	}
	parts = append(parts, renderSoftHints(width, chrome, actionPairs...))
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (am AccountManager) viewIdentityEdit(width, height int, chrome managerChrome) string {
	fieldW := accountFormFieldWidth(width)
	labelW := max(10, width-fieldW-2)
	blank := lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render("")
	rows := []string{blank}
	anchors := map[idField]int{}
	addControl := func(field idField, line string) {
		anchors[field] = viewLineCount(rows)
		rows = append(rows, markHit(accountIdentityHitField+strconv.Itoa(int(field)), line))
	}
	addHint := func(hint string, focused bool) {
		hintFg := chrome.muted
		if focused {
			hintFg = chrome.text
		}
		left := lipgloss.NewStyle().Background(chrome.baseBg).Width(max(1, labelW)).Render("")
		right := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(hintFg).Faint(!focused).Width(max(1, fieldW-2)).Padding(0, 1).Render(hint)
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Left, left, right))
	}
	focused := func(f idField) bool { return am.identityField == f }

	addControl(idFieldFrom, formInputRow(chrome, labelW, fieldW, "From", am.idFromInput, focused(idFieldFrom), am.identityLabelFg(idFieldFrom, chrome)))
	addHint("The address this identity sends as", focused(idFieldFrom))
	addControl(idFieldSignature, formTextareaRow(chrome, labelW, fieldW, "Signature", am.idSigArea, focused(idFieldSignature), am.identityLabelFg(idFieldSignature, chrome)))
	addHint("Blank uses the account's signature", focused(idFieldSignature))
	addControl(idFieldSignatureHTML, formInputRow(chrome, labelW, fieldW, "HTML Signature", am.idSigHTMLInput, focused(idFieldSignatureHTML), am.identityLabelFg(idFieldSignatureHTML, chrome)))
	addHint(htmlSignatureHint(), focused(idFieldSignatureHTML))

	bodyH := max(1, height-3)
	offset := settingsScrollOffset(viewLineCount(rows), anchors[am.identityField], bodyH)
	end := min(len(rows), offset+bodyH)
	content := strings.Join(rows[offset:end], "\n")
	contentH := min(bodyH, strings.Count(content, "\n")+1)
	body := clampView(lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render(content), width, contentH, chrome.baseBg)

	// Same layout as the account form: a fixed status row, spare space, keys.
	spacer := clampView("", width, 1, chrome.baseBg)
	status := am.renderStatusBar(width, chrome)
	if status == "" {
		status = spacer
	}
	parts := []string{body, spacer, status}
	if spare := bodyH - contentH; spare > 0 {
		parts = append(parts, clampView("", width, spare, chrome.baseBg))
	}
	parts = append(parts, renderSoftHints(width, chrome, "↑↓", "move", hintKey(shownKeys.Save), "done", "esc", "cancel"))
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (am AccountManager) viewIdentityConfirmDelete(width int, chrome managerChrome) string {
	from := "this identity"
	if am.identityCursor >= 0 && am.identityCursor < len(am.identities) {
		from = am.identities[am.identityCursor].From
	}
	body := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text).Width(width).Padding(1, 2).
		Render(fmt.Sprintf("Remove the identity %q? It is removed when you save the account.", from))
	return lipgloss.JoinVertical(lipgloss.Left, body, renderSoftHints(width, chrome, "y", "remove", "esc", "cancel"))
}
