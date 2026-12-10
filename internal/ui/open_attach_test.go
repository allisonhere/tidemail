package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/tidemail/internal/attachopen"
	"github.com/allisonhere/tidemail/internal/db"
	tea "github.com/charmbracelet/bubbletea"
)

type openedFile struct {
	path string
	data string
}

// attachModel shows one message with the given attachments, and stubs the
// launcher so no program starts and every file that would open is recorded.
func attachModel(t *testing.T, bodyText string, atts ...db.Attachment) (Model, *[]openedFile) {
	t.Helper()
	m, database, alerts, _ := retentionModel(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	msgs, _ := database.ListMessages(alerts)
	msg := msgs[0]
	if bodyText != "" {
		msg.BodyText = bodyText
		if err := database.UpsertMessage(msg); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range atts {
		if _, err := database.SaveAttachment(msg.ID, a); err != nil {
			t.Fatal(err)
		}
	}
	list, err := database.GetAttachmentsMeta(msg.ID)
	if err != nil {
		t.Fatal(err)
	}
	m.contentMessageID, m.contentAttachments = msg.ID, list
	m.overlay = overlayNone

	var opened []openedFile
	prev := attachopen.Launcher
	attachopen.Launcher = func(path string) error {
		data, _ := os.ReadFile(path)
		opened = append(opened, openedFile{path, string(data)})
		return nil
	}
	t.Cleanup(func() { attachopen.Launcher = prev })
	return m, &opened
}

// settleOpen delivers a command's message, and the commands that follow, to the
// model. A command that waits (the status line's clear timer) is not followed.
func settleOpen(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for i := 0; i < 6 && cmd != nil; i++ {
		done := make(chan tea.Msg, 1)
		go func() { done <- cmd() }()
		select {
		case msg := <-done:
			next, c := m.Update(msg)
			m, cmd = next.(Model), c
		case <-time.After(300 * time.Millisecond):
			return m
		}
	}
	return m
}

// flat collapses the layout's spacing so a wrapped sentence can be searched.
func flat(s string) string {
	return strings.Join(strings.Fields(ansiEscapes.ReplaceAllString(s, "")), " ")
}

func TestOrdinaryAttachmentOpensAtOnce(t *testing.T) {
	m, opened := attachModel(t, "", db.Attachment{Filename: "Report.PDF", ContentType: "application/pdf", Data: []byte("%PDF-1.7 hello")})
	next, cmd := m.startOpenAttachment()
	m = settleOpen(t, next.(Model), cmd)
	if len(*opened) != 1 || (*opened)[0].data != "%PDF-1.7 hello" {
		t.Fatalf("opened = %+v", *opened)
	}
	if !strings.HasSuffix((*opened)[0].path, "report.pdf") {
		t.Fatalf("path = %q, want the safe name", (*opened)[0].path)
	}
	if !strings.Contains(m.statusMsg, "opened Report.PDF") {
		t.Fatalf("status = %q, want it to say what opened", m.statusMsg)
	}
}

func TestRiskyAttachmentAsksAndOnlyYConfirms(t *testing.T) {
	m, opened := attachModel(t, "", db.Attachment{Filename: "setup.exe", ContentType: "application/x-msdownload", Data: []byte("MZ\x90\x00 payload")})

	next, cmd := m.startOpenAttachment()
	m = settleOpen(t, next.(Model), cmd)
	if m.overlay != overlayOpenAttach || m.openAttach.phase != openAttachConfirm {
		t.Fatalf("overlay %v, phase %v; want the confirmation", m.overlay, m.openAttach.phase)
	}
	chrome := newManagerChrome(74, m.styles.Theme, m.styles.PlainUI)
	view := m.renderOpenAttach(74, 16, chrome)
	for _, want := range []string{"Open this file?", "setup.exe", "Opening it can run code on your computer", "y open anyway"} {
		if !strings.Contains(flat(view), want) {
			t.Errorf("confirmation missing %q:\n%s", want, view)
		}
	}
	if len(*opened) != 0 {
		t.Fatal("nothing may open before the user confirms")
	}

	// Enter, Space, n and Esc all decline.
	for _, k := range []tea.KeyMsg{{Type: tea.KeyEnter}, {Type: tea.KeySpace}, {Type: tea.KeyEsc}, {Type: tea.KeyRunes, Runes: []rune{'n'}}} {
		next, cmd = m.startOpenAttachment()
		m = settleOpen(t, next.(Model), cmd)
		next, cmd = m.Update(k)
		m = next.(Model)
		if cmd != nil || m.overlay != overlayNone || len(*opened) != 0 {
			t.Fatalf("key %q must cancel without opening (overlay %v, opened %d)", k.String(), m.overlay, len(*opened))
		}
	}

	next, cmd = m.startOpenAttachment()
	m = settleOpen(t, next.(Model), cmd)
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = settleOpen(t, next.(Model), cmd)
	if len(*opened) != 1 || !strings.HasPrefix((*opened)[0].data, "MZ") {
		t.Fatalf("y should open it: %+v", *opened)
	}
}

func TestDisguisedAndSpoofedNamesAreCalledOut(t *testing.T) {
	m, opened := attachModel(t, "", db.Attachment{Filename: "photo\u202Efdp.pdf", ContentType: "application/pdf", Data: []byte("%PDF fine")})
	next, cmd := m.startOpenAttachment()
	m = settleOpen(t, next.(Model), cmd)
	view := m.renderOpenAttach(74, 16, newManagerChrome(74, m.styles.Theme, m.styles.PlainUI))
	if !strings.Contains(view, `\u202E`) || !strings.Contains(flat(view), "hidden characters") {
		t.Fatalf("a hidden character must be shown for what it is:\n%s", view)
	}
	if len(*opened) != 0 {
		t.Fatal("a spoofed name must ask first")
	}

	m, opened = attachModel(t, "", db.Attachment{Filename: "resume.pdf", ContentType: "application/pdf", Data: []byte("\x7fELF\x02\x01\x01")})
	next, cmd = m.startOpenAttachment()
	m = settleOpen(t, next.(Model), cmd)
	if m.openAttach.phase != openAttachConfirm || m.openAttach.assess.Kind != attachopen.KindDisguised || len(*opened) != 0 {
		t.Fatalf("a program named .pdf must ask, phase %v kind %v", m.openAttach.phase, m.openAttach.assess.Kind)
	}
}

func TestPickerChoosesOneOfSeveral(t *testing.T) {
	m, opened := attachModel(t, "",
		db.Attachment{Filename: "a.png", ContentType: "image/png", Data: []byte("PNG-A")},
		db.Attachment{Filename: "b.txt", ContentType: "text/plain", Data: []byte("text B")},
	)
	next, _ := m.startOpenAttachment()
	m = next.(Model)
	if m.overlay != overlayOpenAttach || m.openAttach.phase != openAttachPick || len(m.openAttach.atts) != 2 {
		t.Fatalf("overlay %v phase %v", m.overlay, m.openAttach.phase)
	}
	view := m.renderOpenAttach(74, 16, newManagerChrome(74, m.styles.Theme, m.styles.PlainUI))
	if !strings.Contains(view, "a.png") || !strings.Contains(view, "b.txt") {
		t.Fatalf("picker:\n%s", view)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = settleOpen(t, next.(Model), cmd)
	if len(*opened) != 1 || (*opened)[0].data != "text B" {
		t.Fatalf("opened = %+v, want only the second attachment", *opened)
	}
}

func TestEncryptedMailIsNeverOpened(t *testing.T) {
	att := db.Attachment{Filename: "contract.pdf", ContentType: "application/pdf", Data: []byte("%PDF secret")}

	// Inline PGP armor in the text.
	m, opened := attachModel(t, "-----BEGIN PGP MESSAGE-----\nhQEM", att)
	next, cmd := m.startOpenAttachment()
	m = settleOpen(t, next.(Model), cmd)
	if len(*opened) != 0 || !strings.Contains(m.statusMsg, "encrypted") {
		t.Fatalf("armored mail: opened %d, status %q", len(*opened), m.statusMsg)
	}

	// PGP/MIME: the encrypted part is itself an attachment.
	m, opened = attachModel(t, "", att, db.Attachment{Filename: "encrypted.asc", ContentType: "application/pgp-encrypted", Data: []byte("Version: 1")})
	next, cmd = m.startOpenAttachment()
	m = next.(Model)
	m.overlay = overlayNone
	next, cmd = m.beginOpenAttachment(m.contentAttachments[0])
	m = settleOpen(t, next.(Model), cmd)
	if len(*opened) != 0 {
		t.Fatalf("PGP/MIME mail opened %d files", len(*opened))
	}

	// Mail the user decrypted in memory.
	m, opened = attachModel(t, "", att)
	m.pgp.entries = map[int64]*pgpEntry{m.contentMessageID: {}}
	next, cmd = m.startOpenAttachment()
	m = settleOpen(t, next.(Model), cmd)
	if len(*opened) != 0 {
		t.Fatal("decrypted mail must not be written to disk")
	}

	// Nothing was staged for any of them.
	cache, _ := os.UserCacheDir()
	if entries, _ := os.ReadDir(cache + "/tidemail/open"); len(entries) != 0 {
		t.Fatalf("staging directory has %d entries; encrypted mail must never reach disk", len(entries))
	}

	// A signature alone hides nothing, so signed mail still opens.
	m, opened = attachModel(t, "-----BEGIN PGP SIGNED MESSAGE-----\nHash: SHA256\n\nhello", att, db.Attachment{Filename: "signature.asc", ContentType: "application/pgp-signature", Data: []byte("sig")})
	next, cmd = m.beginOpenAttachment(m.contentAttachments[0])
	m = settleOpen(t, next.(Model), cmd)
	if len(*opened) != 1 {
		t.Fatalf("signed mail should open, opened %d", len(*opened))
	}
}

func TestAttachmentWithoutContentsIsReported(t *testing.T) {
	m, opened := attachModel(t, "", db.Attachment{Filename: "big.pdf", ContentType: "application/pdf", Data: []byte{}, Size: 5_000_000})
	next, cmd := m.startOpenAttachment()
	m = settleOpen(t, next.(Model), cmd)
	if len(*opened) != 0 || !strings.Contains(m.statusMsg, "not downloaded") {
		t.Fatalf("opened %d, status %q", len(*opened), m.statusMsg)
	}
}

func TestOpenAttachmentKeyAndPalette(t *testing.T) {
	m, _ := attachModel(t, "", db.Attachment{Filename: "a.png", ContentType: "image/png", Data: []byte("x")}, db.Attachment{Filename: "b.png", ContentType: "image/png", Data: []byte("y")})
	m.focused = paneContent
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}, Alt: true})
	if got := next.(Model); got.overlay != overlayOpenAttach {
		t.Fatalf("alt+o opened overlay %v", got.overlay)
	}
	var found bool
	for _, item := range m.mainCommandItems() {
		if item.id == "open-attachment" && item.enabled {
			found = true
		}
	}
	if !found {
		t.Fatal("the palette should offer Open attachment… when the message has some")
	}
	m.contentAttachments = nil
	for _, item := range m.mainCommandItems() {
		if item.id == "open-attachment" && item.enabled {
			t.Fatal("no attachments: the palette item must be disabled")
		}
	}
}
