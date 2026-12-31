package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/allisonhere/tidemail/internal/db"
)

// Mixed views (Unified Inbox, Needs You, Waiting on Them, Snoozed) gather mail
// from several folders. A row's account color says which account a message
// came to, but not which folder, so a message from a folder included in the
// Unified Inbox carries the folder's name in front of its date. The view's
// home folder (the Inbox, and in Waiting on Them also Sent) has no label, so
// with no folders included the rows look as they always did.

// maxFolderLabelWidth caps a folder label; longer names end in "…".
const maxFolderLabelWidth = 16

// minSubjectWithFolderLabel is the subject room a row must keep for the label
// to be shown; on a narrower pane the label is dropped, not the subject.
const minSubjectWithFolderLabel = 24

// mixedViewFolderLabel is the short name of the folder msg is in when that is
// not the current mixed view's home folder, or "".
func (m *Model) mixedViewFolderLabel(msg db.Message) string {
	mb := m.mailboxByID(msg.MailboxID)
	if mb == nil || isInboxMailbox(*mb) || (m.selectedWaiting() && db.IsSentMailbox(*mb)) {
		return ""
	}
	name := strings.TrimSpace(mb.DisplayName)
	if name == "" {
		name = strings.TrimSpace(mb.Name)
	}
	if mb.Delimiter != "" {
		if i := strings.LastIndex(name, mb.Delimiter); i >= 0 && i+len(mb.Delimiter) < len(name) {
			name = name[i+len(mb.Delimiter):]
		}
	}
	return truncate(messageListDisplayText(stripControls(name)), maxFolderLabelWidth)
}

// withFolderLabel puts a row's folder label in front of its date, in a muted
// color that stays readable on the row's background. It returns age unchanged
// when there is no label or the row is too narrow to keep the subject
// readable with it.
func (m *Model) withFolderLabel(label, age string, style lipgloss.Style, width, fixed int) string {
	if label == "" {
		return age
	}
	extra := lipgloss.Width(label) + 2
	if width-fixed-lipgloss.Width(age)-extra < minSubjectWithFolderLabel {
		return age
	}
	if m.styles.PlainUI {
		return label + "  " + age
	}
	bg := terminalColorAsColor(style.GetBackground())
	if bg == "" {
		bg = m.styles.Theme.Bg
	}
	muted := style.UnsetWidth().UnsetMaxWidth().UnsetPadding().Bold(false).
		Foreground(accentReadableOn(messageMutedColor(m.styles.Theme), bg, 3))
	return muted.Render(label) + style.UnsetWidth().UnsetMaxWidth().UnsetPadding().Render("  ") + age
}
