package filename

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestMessageNamesSavedEmail(t *testing.T) {
	day := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	for _, tc := range []struct {
		date          time.Time
		subject, want string
	}{
		{day, "Your order #1234", "2026-12-20-your-order-1234.eml"},
		{day, "Invoice 12/2026", "2026-12-20-invoice-12-2026.eml"},
		{day, "Release notes v1.2", "2026-12-20-release-notes-v1.2.eml"},
		{day, "Hello!!! ...", "2026-12-20-hello.eml"},
		{day, "", "2026-12-20.eml"},
		{time.Time{}, "Re: 会议", "re-会议.eml"},
		{time.Time{}, "", "message.eml"},
		{time.Time{}, "!!! 🎉", "message.eml"},
	} {
		if got := Message(tc.date, tc.subject); got != tc.want {
			t.Errorf("Message(%v, %q) = %q, want %q", tc.date.IsZero(), tc.subject, got, tc.want)
		}
	}
	got := Message(day, strings.Repeat("long subject ", 20))
	if len(got) > 100 || !strings.HasSuffix(got, ".eml") || strings.HasSuffix(got, "-.eml") {
		t.Errorf("long subject named %q (%d bytes)", got, len(got))
	}
}

func TestSafeKeepsUnicode(t *testing.T) {
	for in, want := range map[string]string{
		"报告 最终版.pdf":       "报告-最终版.pdf",
		"Élodie CV.docx":   "élodie-cv.docx",
		"Report 2026.PDF":  "report-2026.pdf",
		"../../etc/passwd": "passwd",
		`C:\Mail\a b.txt`:  "a-b.txt",
		"dir/":             "attachment",
		".zshenv":          "zshenv",
		". - .bashrc":      "bashrc",
		"..":               "attachment",
		"?":                "attachment",
		"CON":              "_con",
		"nul.tar.gz":       "_nul.tar.gz",
		"Com1.txt":         "_com1.txt",
		"lpt9":             "_lpt9",
		"com0.txt":         "com0.txt",
		"console.txt":      "console.txt",
		"report.pdf...":    "report.pdf",
		"notes. . .":       "notes",
	} {
		if got := Safe(in); got != want {
			t.Errorf("Safe(%q) = %q, want %q", in, got, want)
		}
	}
	got := Safe(strings.Repeat("张", 80) + ".pdf")
	if !utf8.ValidString(got) || !strings.HasSuffix(got, ".pdf") || len(got) > 100 {
		t.Errorf("long name truncated badly: %q (%d bytes)", got, len(got))
	}
}
