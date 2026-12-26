package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSanitizeEmailHTMLBlocksRemoteContent(t *testing.T) {
	src := `<html><head>
<link rel="stylesheet" href="https://evil.example/a.css">
<meta http-equiv="refresh" content="0;url=https://evil.example">
<style>@import url(https://evil.example/i.css); p{background:url("https://evil.example/bg.png")} b{background:url(data:image/png;base64,AAAA)}</style>
<script src="https://evil.example/x.js"></script>
</head><body onload="steal()" background="https://evil.example/b.gif">
<img src="https://evil.example/pixel.gif" width=1>
<img srcset="https://evil.example/a.png 1x" src="cid:logo">
<img src="data:image/gif;base64,R0lGOD">
<p style="background:url(//evil.example/p.png);color:red">hi</p>
<iframe src="https://evil.example"></iframe>
<a href="https://example.com/?a=1&amp;b=2">Go</a>
</body></html>`
	out, blocked, err := sanitizeEmailHTML(src, false)
	if err != nil {
		t.Fatal(err)
	}
	if blocked != 2 {
		t.Fatalf("blocked = %d, want 2 (pixel and srcset image)", blocked)
	}
	for _, bad := range []string{"evil.example", "onload", "<script", "<iframe", "<link", "refresh", "@import"} {
		// The CSP header names no hosts, so any hit is leaked remote content.
		if strings.Contains(out, bad) {
			t.Errorf("export still contains %q:\n%s", bad, out)
		}
	}
	for _, want := range []string{
		`<a href="https://example.com/?a=1&amp;b=2">Go</a>`,
		`src="cid:logo"`,
		`data:image/gif;base64,R0lGOD`,
		`data:image/png;base64,AAAA`,
		"color:red",
		"Content-Security-Policy",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("export lost %q:\n%s", want, out)
		}
	}
	if !strings.HasPrefix(out[strings.Index(out, "<head>"):], `<head><meta http-equiv="Content-Security-Policy"`) {
		t.Errorf("CSP must be the first element in head:\n%s", out)
	}
}

func TestSanitizeEmailHTMLFragment(t *testing.T) {
	out, blocked, err := sanitizeEmailHTML(`<p>hello <img src="http://t.example/p.gif"></p>`, false)
	if err != nil {
		t.Fatal(err)
	}
	if blocked != 1 || strings.Contains(out, "t.example") || !strings.Contains(out, "Content-Security-Policy") {
		t.Fatalf("blocked=%d out=%s", blocked, out)
	}
}

func TestSanitizeEmailHTMLKeepsOnlyWebAndMailLinks(t *testing.T) {
	for href, keep := range map[string]bool{
		"https://example.com/a":       true,
		"HTTP://example.com":          true,
		"mailto:a@example.com":        true,
		"#top":                        true,
		"javascript:alert(1)":         false,
		"java&#9;script:alert(1)":     false,
		"&#1; javascript:alert(1)":    false,
		"file:///etc/passwd":          false,
		"data:text/html,<b>x</b>":     false,
		"//evil.example/x":            false,
		"vbscript:x":                  false,
		"ht&#10;tps://example.com/nl": true,
	} {
		out, _, err := sanitizeEmailHTML(`<a href="`+href+`">Go</a>`, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(out, "href="); got != keep || !strings.Contains(out, ">Go</a>") {
			t.Errorf("href %q kept = %v, want %v: %s", href, got, keep, out)
		}
	}
	out, _, err := sanitizeEmailHTML(`<form action="https://evil.example/f"><button formaction="https://evil.example/g">x</button></form><svg><image href="https://evil.example/i.png"/><image xlink:href="https://evil.example/j.png"/></svg>`, false)
	if err != nil || strings.Contains(out, "evil.example") {
		t.Fatalf("remote address survived: %v\n%s", err, out)
	}
}

func TestSanitizeEmailHTMLDropsEscapedCSS(t *testing.T) {
	for _, css := range []string{
		`background:u\72l(https://evil.example/a.png)`,
		`background:\75 rl(https://evil.example/a.png)`,
		`background:\000075\000072\00006c(https://evil.example/a.png)`,
		`@\69mport "https://evil.example/a.css";`,
		`background:u\rl(https://evil.example/a.png)`,
	} {
		if out := stripCSSRemote(css, false); strings.Contains(out, "evil.example") {
			t.Errorf("%s survived as %s", css, out)
		}
	}
	// Escapes that hide nothing are left alone.
	const plain = `p{content:"\201C";background:url(data:image/png;base64,AAAA)}`
	if out := stripCSSRemote(plain, false); out != plain {
		t.Errorf("harmless CSS changed to %s", out)
	}
}

func TestPruneEmailExports(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name string, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := write("tidemail-email-old.html", 2*time.Hour)
	fresh := write("tidemail-email-new.html", time.Minute)
	other := write("keep-me.html", 5*time.Hour)
	pruneEmailExports(dir, now, time.Hour)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("stale export was not pruned")
	}
	for _, p := range []string{fresh, other} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s should be kept: %v", p, err)
		}
	}
}

func TestOpenEmailHTMLUsesConfiguredBrowser(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	original := openEmailBrowser
	t.Cleanup(func() { openEmailBrowser = original })
	var got string
	openEmailBrowser = func(configured, _ string) error { got = configured; return nil }
	blocked, err := openEmailHTML([]byte("Content-Type: text/html\r\n\r\n<img src='https://t.example/p.gif'>"), "firefox --new-tab", false)
	if err != nil || got != "firefox --new-tab" || blocked != 1 {
		t.Fatalf("configured=%q blocked=%d err=%v", got, blocked, err)
	}
}

func TestEmailExportDirIsPrivate(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	shared := t.TempDir()
	t.Setenv("TMPDIR", shared)
	for _, loosened := range []bool{false, true} {
		dir, err := emailExportDir()
		if err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("loosened=%v: dir mode = %v, err %v", loosened, info, err)
		}
		if strings.HasPrefix(dir, shared) {
			t.Fatalf("exports go to the shared temporary directory: %s", dir)
		}
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSanitizeEmailHTMLAllowImages(t *testing.T) {
	src := `<html><head><link rel="stylesheet" href="https://evil.example/a.css">
<meta http-equiv="refresh" content="0;url=https://evil.example">
<style>@import url(https://evil.example/i.css); p{background:url("https://img.example/bg.png")}</style>
<script src="https://evil.example/x.js"></script></head>
<body><img src="https://img.example/pixel.gif"><img srcset="https://img.example/a.png 1x">
<iframe src="https://evil.example/f"></iframe><a href="https://example.com/">Go</a></body></html>`
	out, blocked, err := sanitizeEmailHTML(src, true)
	if err != nil {
		t.Fatal(err)
	}
	if blocked != 0 {
		t.Fatalf("blocked = %d, want 0 when images are allowed", blocked)
	}
	for _, want := range []string{"https://img.example/pixel.gif", "https://img.example/a.png 1x", "https://img.example/bg.png", "img-src data: https: http:", `href="https://example.com/"`} {
		if !strings.Contains(out, want) {
			t.Errorf("export lost %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"evil.example", "<script", "<iframe", "<link", "refresh", "@import"} {
		if strings.Contains(out, bad) {
			t.Errorf("export still contains %q:\n%s", bad, out)
		}
	}
}
