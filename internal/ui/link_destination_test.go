package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/allisonhere/tidemail/internal/db"
)

func TestLinkLabelMismatch(t *testing.T) {
	for _, tc := range []struct {
		label, link string
		want        bool
	}{
		{"Verify your account at paypal.com", "https://evil.example/login", true},
		{"https://www.paypal.com/security", "https://paypal.com.evil.example/x", true},
		{"paypal.com", "https://www.paypal.com/login", false},
		{"Sign in at accounts.example.com", "https://example.com/signin", false},
		{"example.com", "https://accounts.example.com/signin", false},
		{"View the UNO Events Calendar", "https://track.example/click?id=1", false},
		{"Unsubscribe", "https://list.example/u/123", false},
		{"see v1.2 notes", "https://example.com/notes", false},
	} {
		if got := linkLabelMismatch(tc.label, tc.link); got != tc.want {
			t.Errorf("linkLabelMismatch(%q, %q) = %v, want %v", tc.label, tc.link, got, tc.want)
		}
	}
}

func TestLinkDestinationSuffix(t *testing.T) {
	if got := linkDestinationSuffix("https://www.Example.com/a?b=1"); got != " (example.com)" {
		t.Fatalf("suffix = %q", got)
	}
	if got := linkDestinationSuffix("mailto:a@example.com"); got != "" {
		t.Fatalf("mailto suffix = %q", got)
	}
}

func TestReaderLinksShowDestinationAndFlagMismatch(t *testing.T) {
	source := `<p><a href="https://evil.example/login">Sign in at paypal.com</a></p>` +
		`<p><a href="https://track.example/c?id=1">Read the report</a></p>`
	m := readerLinksModel(t, source, "")
	footer := ansi.Strip(m.renderContentLinks(m.contentBodyWidth()))
	if !strings.Contains(footer, "! Sign in at paypal.com (evil.example)") {
		t.Fatalf("mismatched label not flagged with its real host: %q", footer)
	}
	if !strings.Contains(footer, "Read the report (track.example)") || strings.Contains(footer, "! Read the report") {
		t.Fatalf("ordinary label should show host without a warning: %q", footer)
	}
	// A narrow pane keeps the destination host and shortens the label instead.
	narrow := ansi.Strip(m.renderContentLinks(32))
	if !strings.Contains(narrow, "(evil.example)") {
		t.Fatalf("narrow row lost its destination: %q", narrow)
	}
}

func TestUnparseableLinkKeepsItsHost(t *testing.T) {
	for _, link := range []string{
		"https://evil.example/%zz",
		" https://EVIL.example/%ZZ ",
		"http://www.evil.example/100%-off",
		"https://evil.example/#%zz",
		"https://evil.example?q=%zz#%",
		`https://evil.example\@www.paypal.com/`,
		"https://www.paypal.com@evil.example/%zz",
	} {
		if got := linkHost(link); got != "evil.example" {
			t.Errorf("linkHost(%q) = %q", link, got)
		}
		if !linkLabelMismatch("https://www.paypal.com", link) {
			t.Errorf("%q is not marked as a mismatch", link)
		}
		if got := linkDestinationSuffix(link); got != " (evil.example)" {
			t.Errorf("linkDestinationSuffix(%q) = %q", link, got)
		}
		if got := cleanAnchorDestination(link); got != strings.TrimSpace(link) {
			t.Errorf("cleanAnchorDestination(%q) = %q, want it kept", link, got)
		}
	}
	m := readerLinksModel(t, `<p><a href="https://evil.example/%zz">https://www.paypal.com</a></p>`, "")
	if footer := ansi.Strip(m.renderContentLinks(m.contentBodyWidth())); !strings.Contains(footer, "! https://www.paypal.com (evil.example)") {
		t.Errorf("real host missing: %q", footer)
	}
}

func TestLinkWithoutReadableHostIsRejected(t *testing.T) {
	for _, link := range []string{
		"https://",
		"https:///evil.example/",
		`https://\evil.example/`,
		"https://evil.example%zz/",
		"https://evil.example%2F.paypal.com/",
		"https://evil.example:port/",
		"https://x%C2%9B2J.example/",
		"https://x%c2%9b2J.example/%zz",
		"https://%E2%80%AEmoc.example/",
		"https://x%C2%AD.example/",
		"https://x%9B2J.example/",
		"https://x\u202e.example/",
	} {
		if got := cleanAnchorDestination(link); got != "" {
			t.Errorf("cleanAnchorDestination(%q) = %q, want it rejected", link, got)
		}
	}
	// A redirect target that is no link must not replace the link around it.
	const outer = "https://track.example/c?url=https://"
	if got := cleanAnchorDestination(outer); got != outer {
		t.Errorf("redirect link became %q", got)
	}
	for _, link := range []string{"https://b%C3%BCcher.example/", "https://bücher.example/", "http://127.0.0.1:8080/a", "http://[::1]/a"} {
		if got := cleanAnchorDestination(link); got != link {
			t.Errorf("ordinary link %q became %q", link, got)
		}
	}
}

func TestDisplayedHostHasNoHiddenCharacters(t *testing.T) {
	for link, want := range map[string]string{
		"https://x%C2%9B2J.example/":          "x2J.example",
		"HTTPS://x%c2%9b2J.example/":          "x2J.example",
		"https://x%E2%80%AE.example:8443/":    "x.example:8443",
		"https://x%E2%80%8B%C2%AD.example/":   "x.example",
		"https://x%E2%80%A8.example/":         "x.example",
		"https://x%C2%A0%E3%80%80.example/":   "x.example",
		"https://x%9B.example/":               "x\ufffd.example",
		"https://b%C3%BCcher.example/leave?a": "bücher.example",
	} {
		host, _, _ := strings.Cut(want, ":")
		if got := linkHost(link); got != strings.ToLower(host) {
			t.Errorf("linkHost(%q) = %q, want %q", link, got, strings.ToLower(host))
		}
		msg := db.Message{Headers: "List-Unsubscribe\n<" + link + ">\n"}
		if got := unsubscribeHost(msg); got != want {
			t.Errorf("unsubscribeHost(%q) = %q, want %q", link, got, want)
		}
		msg = db.Message{BodyHTML: `<a href="` + link + `">Unsubscribe</a>`}
		if got := unsubscribeHost(msg); got != want {
			t.Errorf("unsubscribeHost for a body link %q = %q, want %q", link, got, want)
		}
	}
}

// A long host must keep the end that names the real site.
func TestLongLinkHostKeepsItsEnd(t *testing.T) {
	link := "https://paypal.com." + strings.Repeat("a", 60) + ".evil.example/login"
	m := Model{contentLinks: []string{link}, contentLinkLabels: map[string]string{link: "https://www.paypal.com"}}
	for _, width := range []int{24, 30, 50, 80} {
		got := m.contentLinkText(0, width, false)
		if !strings.HasSuffix(got, ".evil.example)") || !strings.Contains(got, "! ") || ansi.StringWidth(got) > width {
			t.Errorf("width %d: %q", width, got)
		}
	}
}
