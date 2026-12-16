package ui

import (
	"unicode/utf8"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
)

// refreshFileAttachments looks up, once per message, whether listed messages
// flagged HasAttachment carry a real file. It runs whenever the list is
// rebuilt; IDs already known are not queried again.
func (m *Model) refreshFileAttachments() {
	if m.db == nil {
		return
	}
	if m.fileAttachments == nil {
		m.fileAttachments = map[int64]bool{}
	}
	var missing []int64
	for _, msg := range m.filteredMessages {
		if !msg.HasAttachment {
			continue
		}
		if _, ok := m.fileAttachments[msg.ID]; !ok {
			missing = append(missing, msg.ID)
		}
	}
	if len(missing) == 0 {
		return
	}
	flags, err := m.db.FileAttachmentFlags(missing)
	if err != nil {
		return // rows fall back to HasAttachment
	}
	for id, has := range flags {
		m.fileAttachments[id] = has
	}
}

// messageHasFileAttachment is the cached answer, or HasAttachment when the
// message has not been looked up (no database, or the query failed).
func (m *Model) messageHasFileAttachment(msg db.Message) bool {
	if !msg.HasAttachment {
		return false
	}
	if has, ok := m.fileAttachments[msg.ID]; ok {
		return has
	}
	return true
}

// rowHasFileAttachment is what a row's marker shows: for a collapsed
// conversation, whether any of its messages has a file attachment.
func (m *Model) rowHasFileAttachment(msg db.Message, thread messageThread) bool {
	if thread.Count > 1 && !m.threadExpanded(thread) {
		for _, t := range thread.Messages {
			if m.messageHasFileAttachment(t) {
				return true
			}
		}
		return false
	}
	return m.messageHasFileAttachment(msg)
}

// attachmentMarker is the one-cell attachment column. The paperclip is a
// Nerd Font glyph, so it is used only when the user already runs a Nerd Font
// tag style; everyone else gets @, which every font has.
func (m *Model) attachmentMarker(has bool) string {
	switch {
	case !has:
		return " "
	case !m.styles.PlainUI && m.iconsEnabled() && m.nerdFontStyle():
		return "\uf0c6"
	default:
		return "@"
	}
}

// conversationIcon marks the row of a conversation. It is a Nerd Font glyph, so
// like the paperclip it needs a Nerd Font tag style; other setups have the arrow.
const conversationIcon = "\uf086"

// withConversationIcon puts the icon in front of a conversation row's sender, or of
// its subject when senders are hidden. The columns keep their place and width.
func (m *Model) withConversationIcon(conversation bool, subject, sender string) (string, string) {
	if !conversation || m.styles.PlainUI || !m.iconsEnabled() || !m.nerdFontStyle() {
		return subject, sender
	}
	if m.cfg.Display.ShowSender {
		return subject, conversationIcon + " " + sender
	}
	return conversationIcon + " " + subject, sender
}

// withAttachmentMarker puts marker right after the star's own cell, ahead of
// the star column's trailing cell (a space, or the conversation chevron), so
// rows read "★@ Subject" and "★@▸Subject".
func withAttachmentMarker(star, marker string) string {
	_, size := utf8.DecodeRuneInString(star)
	return star[:size] + marker + star[size:]
}

// nerdFontStyle reports whether the user picked a tag look that already
// needs a Nerd Font.
func (m *Model) nerdFontStyle() bool {
	return config.NormalizeTagStyle(m.cfg.Display.TagStyle) == config.TagStyleIcons ||
		m.tagEnds() == config.TagEndsRound
}
