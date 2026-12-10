// Package attachopen decides whether an attachment may be opened with the
// system's default application, stages it in a private temporary file, and
// launches it. Opening a file that came in the mail is how many attacks start,
// so only a short list of document, image and media types opens without
// asking; anything else, and anything whose name or contents look wrong, needs
// an explicit yes from the user.
package attachopen

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/allisonhere/tidemail/internal/browser"
	"github.com/allisonhere/tidemail/internal/filename"
)

// Kind says why an attachment needs a warning.
type Kind int

const (
	// KindOK needs none: a type on the short list of ordinary documents,
	// images and media, with nothing odd about it.
	KindOK Kind = iota
	// KindUnknown is a type TideMail does not recognize as ordinary.
	KindUnknown
	// KindArchive holds other files that are not looked at.
	KindArchive
	// KindActive is a web page or image format that can run scripts.
	KindActive
	// KindMacro is an Office file that can carry macros.
	KindMacro
	// KindSpoofed has hidden characters in its name that disguise its type.
	KindSpoofed
	// KindDisguised looks like a program though its name says otherwise.
	KindDisguised
	// KindProgram is a program, script, installer or shortcut.
	KindProgram
)

// Assessment is the verdict on one attachment.
type Assessment struct {
	Kind Kind
	// Warning explains the risk in a sentence or two, for the confirmation.
	Warning string
}

// Ask reports whether the user must confirm before the file opens.
func (a Assessment) Ask() bool { return a.Kind != KindOK }

var warnings = map[Kind]string{
	KindProgram:   "This is a program, script, installer or shortcut. Opening it can run code on your computer.",
	KindDisguised: "The contents look like a program, not what the name says. This is a common way to hide malware.",
	KindSpoofed:   "The file name contains hidden characters that can disguise what kind of file it is.",
	KindMacro:     "This Office file can contain macros that run code when it is opened.",
	KindActive:    "This file can contain scripts and load content from the internet when it is opened.",
	KindArchive:   "This archive holds other files, which are not checked before they are unpacked.",
	KindUnknown:   "TideMail does not recognize this file type, so it cannot say what opening it will do.",
}

// safeExts open without asking. Anything not listed asks.
var safeExts = setOf(
	"pdf", "png", "jpg", "jpeg", "jpe", "gif", "webp", "bmp", "tif", "tiff", "heic", "heif", "avif",
	"txt", "text", "log", "md", "csv", "tsv",
	"docx", "xlsx", "pptx", "odt", "ods", "odp", "odg", "epub",
	"ics", "vcf",
	"mp3", "m4a", "wav", "flac", "ogg", "opus", "mp4", "m4v", "mov", "mkv", "webm", "avi",
)

// programExts are files an operating system will run, or that start something
// that runs, when opened.
var programExts = setOf(
	"exe", "msi", "msp", "mst", "bat", "cmd", "com", "scr", "pif", "cpl", "lnk", "url", "inf", "reg", "hta", "gadget",
	"vbs", "vbe", "js", "jse", "wsf", "wsh", "ws", "wsc", "ps1", "ps1xml", "psm1", "psd1", "msc", "msh", "diagcab",
	"sh", "bash", "zsh", "fish", "csh", "ksh", "run", "bin", "appimage", "desktop", "command", "workflow", "action", "app",
	"jar", "jnlp", "class", "apk", "pkg", "dmg", "deb", "rpm", "snap", "flatpakref", "msix", "appx", "appxbundle",
	"py", "pyw", "pl", "rb", "php", "lua", "tcl", "scpt", "applescript", "cgi",
	"ade", "adp", "mde", "mdb", "accdb", "settingcontent-ms", "chm", "swf",
)

// macroExts are Office formats that carry macros, and the older binary
// formats, which can too.
var macroExts = setOf(
	"docm", "dotm", "xlsm", "xltm", "xlam", "xlsb", "pptm", "potm", "ppam", "ppsm", "sldm",
	"doc", "dot", "xls", "xlt", "ppt", "pps", "pot", "rtf",
)

var activeExts = setOf("html", "htm", "xhtml", "xht", "shtml", "svg", "svgz", "mht", "mhtml", "xml", "xsl", "xslt")

var archiveExts = setOf("zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz", "zst", "lz", "cab", "iso", "img", "vhd", "vhdx")

// riskyTypes are declared content types of programs and active content.
var riskyTypes = []string{
	"application/x-msdownload", "application/x-msdos-program", "application/x-dosexec", "application/x-executable",
	"application/vnd.microsoft.portable-executable", "application/x-ms-installer", "application/x-msi",
	"application/x-sh", "application/x-shellscript", "text/x-shellscript", "application/x-csh", "application/x-perl",
	"application/x-python", "text/x-python", "application/x-bat", "application/hta", "application/x-ms-shortcut",
	"application/javascript", "text/javascript", "application/x-javascript", "application/java-archive",
	"application/x-java-archive", "application/x-apple-diskimage", "application/vnd.android.package-archive",
	"application/x-httpd-php",
}

func setOf(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[s] = true
	}
	return m
}

// extension is the file's last extension, lowercase, with the trailing dots and
// spaces Windows ignores removed, so "invoice.exe ." is still an exe.
func extension(name string) string {
	name = strings.TrimRight(strings.TrimSpace(name), ". \t")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	i := strings.LastIndexByte(name, '.')
	if i < 0 || i == len(name)-1 {
		return ""
	}
	return strings.ToLower(name[i+1:])
}

// hiddenChars reports control or format characters in a name: the bidirectional
// overrides that make "photo\u202Egpj.exe" read as "photoexe.jpg", and the like.
func hiddenChars(name string) bool {
	for _, r := range name {
		if unicode.Is(unicode.Cf, r) || unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return true
		}
	}
	return false
}

// looksExecutable recognizes programs and scripts by their first bytes, whatever
// the file is called.
func looksExecutable(data []byte) bool {
	head := data[:min(len(data), 8)]
	switch {
	case bytes.HasPrefix(head, []byte("MZ")): // Windows PE, DOS
		return true
	case bytes.HasPrefix(head, []byte("\x7fELF")):
		return true
	case bytes.HasPrefix(head, []byte("#!")):
		return true
	}
	if len(head) >= 4 {
		switch [4]byte(head[:4]) {
		case [4]byte{0xFE, 0xED, 0xFA, 0xCE}, [4]byte{0xFE, 0xED, 0xFA, 0xCF},
			[4]byte{0xCE, 0xFA, 0xED, 0xFE}, [4]byte{0xCF, 0xFA, 0xED, 0xFE},
			[4]byte{0xCA, 0xFE, 0xBA, 0xBE}: // Mach-O, universal binary, Java class
			return true
		}
	}
	return false
}

// Assess judges an attachment from its name, declared type and contents. The
// worst thing found decides; the list of types that open without asking is
// short on purpose, so a type nobody thought of asks.
func Assess(name, contentType string, data []byte) Assessment {
	ext := extension(name)
	kind := KindOK
	raise := func(k Kind) {
		if k > kind {
			kind = k
		}
	}

	switch {
	case programExts[ext]:
		raise(KindProgram)
	case macroExts[ext]:
		raise(KindMacro)
	case activeExts[ext]:
		raise(KindActive)
	case archiveExts[ext]:
		raise(KindArchive)
	case !safeExts[ext]:
		raise(KindUnknown)
	}
	if hiddenChars(name) {
		raise(KindSpoofed)
	}
	declared := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if slices.Contains(riskyTypes, declared) {
		raise(KindProgram)
	}
	if looksExecutable(data) && kind < KindProgram {
		raise(KindDisguised)
	}
	return Assessment{Kind: kind, Warning: warnings[kind]}
}

// LooksEncrypted reports a message whose content is encrypted: PGP armor in
// the text, or an encrypted part (PGP/MIME or S/MIME) among its attachments.
// Opening one of its attachments would write what the sender meant to protect
// to disk in the clear, so it is never done.
func LooksEncrypted(bodyText string, contentTypes []string) bool {
	if strings.Contains(bodyText, "-----BEGIN PGP MESSAGE-----") {
		return true
	}
	for _, ct := range contentTypes {
		switch strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0])) {
		case "application/pgp-encrypted", "application/pkcs7-mime", "application/x-pkcs7-mime":
			return true
		}
	}
	return false
}

// ── Staging ───────────────────────────────────────────────────────────────────

// staging is the private directory this run's opened files live in, under the
// user cache directory: <cache>/tidemail/open/<pid>/<random>/<name>.
func stagingRoot() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "tidemail", "open"), nil
}

func ownDir() (string, error) {
	root, err := stagingRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, strconv.Itoa(os.Getpid())), nil
}

// Stage writes data to a new file in a private directory and returns its path.
// The directory is readable by the user alone, the name has nothing in it that
// can climb out of the directory or hide the file, a name is never reused, and
// the file is not executable.
func Stage(name string, data []byte) (string, error) {
	base, err := ownDir()
	if err != nil {
		return "", fmt.Errorf("no cache directory: %w", err)
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(base, 0o700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(base, "a")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, filename.Safe(name))
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return path, nil
}

// Cleanup removes the files this run staged. Call it when TideMail exits.
func Cleanup() error {
	dir, err := ownDir()
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// Sweep removes staging directories left by earlier runs, which crashed or
// were killed before they could clean up, once they are older than maxAge.
func Sweep(maxAge time.Duration) {
	root, err := stagingRoot()
	if err != nil {
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	own := strconv.Itoa(os.Getpid())
	for _, e := range entries {
		if e.Name() == own {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < maxAge {
			continue
		}
		_ = os.RemoveAll(filepath.Join(root, e.Name()))
	}
}

// ── Launching ─────────────────────────────────────────────────────────────────

// Launcher opens a staged file with the system's default application. It is a
// variable so tests do not start real programs.
var Launcher = launch

func launch(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("refusing to open a relative path")
	}
	// Without a graphical session, xdg-open falls back to terminal programs that
	// would take over the screen TideMail is drawing on.
	if runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return fmt.Errorf("no graphical session here (for example over SSH); save the attachment with ctrl+d instead")
	}
	// The platform's default opener, never the browser command from Settings.
	return browser.OpenLocalFile("", path)
}

// Open stages data and opens it. The caller has already assessed the file and,
// when it asked, got a yes.
func Open(name string, data []byte) (string, error) {
	path, err := Stage(name, data)
	if err != nil {
		return "", err
	}
	if err := Launcher(path); err != nil {
		return path, err
	}
	return path, nil
}
