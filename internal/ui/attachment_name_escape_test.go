package ui

import (
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/imap"
)

const clipboardEscape = "\x1b]52;c;aGFja2Vk\x07"

// hasClipboardEscape reports a terminal command from a name reaching s. Styled
// output holds color sequences of its own, so ESC alone proves nothing.
func hasClipboardEscape(s string) bool {
	return strings.Contains(s, "\x1b]") || strings.ContainsAny(s, "\x07\u009d")
}

func nestedWord(s string, depth int) string {
	for range depth {
		s = "=?utf-8?B?" + base64.StdEncoding.EncodeToString([]byte(s)) + "?="
	}
	return s
}

// A crafted attachment name must not reach the terminal as a command, however
// deeply it is encoded, once it has been parsed, cached and read back.
func TestEmailedAttachmentNameCannotDriveTerminal(t *testing.T) {
	name := "bill" + clipboardEscape + ".pdf"
	percent := func(s string) string {
		return strings.NewReplacer("=", "%3D", "?", "%3F", "/", "%2F", "+", "%2B").Replace(s)
	}
	for label, header := range map[string]string{
		"encoded once":        `attachment; filename="` + nestedWord(name, 1) + `"`,
		"encoded twice":       `attachment; filename="` + nestedWord(name, 2) + `"`,
		"encoded three times": `attachment; filename="` + nestedWord(name, 3) + `"`,
		"past the limit":      `attachment; filename="` + nestedWord(name, 9) + `"`,
		"rfc 2231":            `attachment; filename*=utf-8''` + percent(nestedWord(name, 2)),
		"c1 control":          `attachment; filename="` + nestedWord("bill\u009d52;c;aGFja2Vk\u009c.pdf", 2) + `"`,
	} {
		t.Run(label, func(t *testing.T) {
			raw := "From: a@example.com\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n" +
				"--b\r\nContent-Type: text/plain\r\n\r\nhi\r\n--b\r\nContent-Type: application/pdf\r\n" +
				"Content-Disposition: " + header + "\r\n\r\ndata\r\n--b--\r\n"
			parsed := imap.DecodeBody([]byte(raw)).AttachmentData
			if len(parsed) != 1 {
				t.Fatalf("parsed %d attachments", len(parsed))
			}
			m, _ := attachModel(t, "", parsed...)
			if len(m.contentAttachments) != 1 {
				t.Fatalf("cached %d attachments", len(m.contentAttachments))
			}
			if got := m.contentAttachments[0].Filename; hasClipboardEscape(got) || strings.Contains(got, "\x1b") {
				t.Errorf("name read from the cache = %q", got)
			}
			if out := m.renderAttachmentList(400); hasClipboardEscape(out) {
				t.Errorf("attachment list = %q", out)
			}
		})
	}
}

// Names also come from drafts saved before names were cleaned, so every place
// that prints one cleans it.
func TestScreensCleanAttachmentNames(t *testing.T) {
	name := "bill" + clipboardEscape + ".pdf"
	m := NewModel(nil, config.DefaultConfig(), "dev", false)
	m.width, m.height = 120, 40
	m.contentAttachments = []db.Attachment{{Filename: name, Size: 4}}
	draft := db.Draft{ID: 1, BodyText: "hi", Attachments: []db.DraftAttachment{{Filename: name, Data: []byte("data")}}}

	readOnly := t.TempDir()
	if err := os.Chmod(readOnly, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(readOnly, 0o700) })

	screens := map[string]string{
		"attachment list": m.renderAttachmentList(80),
		"draft preview":   m.renderDraftContent(draft),
		"compose":         NewComposeFromDraft(draft, nil, nil).View(100, 40, m.styles),
	}
	if os.Geteuid() != 0 {
		saved, ok := saveAttachmentsCmdTo(nil, []db.Attachment{{Filename: name, Data: []byte("data")}}, readOnly)().(AttachmentsSavedMsg)
		if !ok || !errors.Is(saved.Err, os.ErrPermission) {
			t.Fatalf("save into a read-only folder = %+v", saved)
		}
		screens["save error"] = saved.Err.Error()
	}
	for where, out := range screens {
		if hasClipboardEscape(out) {
			t.Errorf("%s printed the escape: %q", where, out)
		}
		if !strings.Contains(out, "bill") {
			t.Errorf("%s does not show the name: %q", where, out)
		}
	}
}
