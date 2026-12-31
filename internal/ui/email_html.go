package ui

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// emailExportCSP forbids every network fetch from an exported message while
// leaving link navigation alone. It is the enforcement; the element, attribute
// and CSS stripping below keeps the file tidy and lets us count what was
// blocked, and is not a complete CSS parser.
const emailExportCSP = "default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:; base-uri 'none'; form-action 'none'"

// emailExportCSPImages is the same policy with remote images allowed, for the
// explicit "load images" reopen.
const emailExportCSPImages = "default-src 'none'; img-src data: https: http:; style-src 'unsafe-inline'; font-src data:; base-uri 'none'; form-action 'none'"

var (
	cssURL    = regexp.MustCompile(`(?i)url\(\s*(?:"[^"]*"|'[^']*'|[^)]*)\)`)
	cssImport = regexp.MustCompile(`(?i)@import[^;{]*;?`)
	cssLoads  = regexp.MustCompile(`(?i)url\(|@import|image-set\(`)
	cssEscape = regexp.MustCompile(`\\(?:([0-9a-fA-F]{1,6})(?:\r\n|[ \t\r\n\f])?|([^\r\n\f]))`)
)

// maxSanitizePasses bounds the filtering in sanitizeEmailHTML. Ordinary mail
// needs two passes: one that filters and one that finds nothing left to do.
const maxSanitizePasses = 5

var errUnstableHTML = errors.New("the message HTML could not be made safe")

// sanitizeEmailHTML returns src with remote content removed so a browser makes
// no network requests when it opens the export. Links are preserved. blocked
// counts the remote images that were dropped.
//
// Writing a filtered tree out can give text that parses into a different tree,
// with elements the filter never saw. So the written text is parsed and
// filtered again, and only text that needed no further change is returned.
func sanitizeEmailHTML(src string, allowImages bool) (out string, blocked int, err error) {
	for pass := range maxSanitizePasses {
		doc, err := html.Parse(strings.NewReader(src))
		if err != nil {
			return "", 0, err
		}
		dropped, changed := filterEmailTree(doc, allowImages)
		blocked += dropped
		if pass == 0 {
			insertExportCSP(doc, allowImages)
		} else if !changed {
			return src, blocked, nil
		}
		var sb strings.Builder
		if err := html.Render(&sb, doc); err != nil {
			return "", 0, err
		}
		src = sb.String()
	}
	return "", 0, errUnstableHTML
}

// filterEmailTree removes active and remote content from doc. It reports how
// many remote images it dropped and whether it changed anything at all.
func filterEmailTree(doc *html.Node, allowImages bool) (blocked int, changed bool) {
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == html.ElementNode {
				remove := false
				switch c.DataAtom {
				// The parser keeps the content of noscript, noembed and noframes
				// as text, so this walk can't check the markup in it. Browsers
				// don't show it, but one with scripts off reads noscript as markup.
				case atom.Script, atom.Iframe, atom.Frame, atom.Frameset, atom.Object,
					atom.Embed, atom.Applet, atom.Link, atom.Base, atom.Video, atom.Audio,
					atom.Source, atom.Track, atom.Noscript, atom.Noembed, atom.Noframes:
					remove = true
				case atom.Meta:
					remove = isMetaRefresh(c)
				case atom.Style:
					keep, edited := filterStyle(c, allowImages)
					remove = !keep
					changed = changed || edited
				}
				if remove {
					n.RemoveChild(c)
					changed = true
					c = next
					continue
				}
				dropped, edited := stripRemoteAttrs(c, allowImages)
				blocked += dropped
				changed = changed || edited
			}
			walk(c)
			c = next
		}
	}
	walk(doc)
	return blocked, changed
}

// filterStyle removes remote loads from a style element. keep is false when the
// element has to go: its text is written out as it is, so a "</" left in it, or
// joined together by the filter, could end the element early and turn the rest
// into markup.
func filterStyle(style *html.Node, allowImages bool) (keep, changed bool) {
	for t := style.FirstChild; t != nil; t = t.NextSibling {
		if t.Type != html.TextNode {
			continue
		}
		css := stripCSSRemote(t.Data, allowImages)
		if strings.Contains(css, "</") {
			return false, true
		}
		changed = changed || css != t.Data
		t.Data = css
	}
	return true, changed
}

// insertExportCSP makes the export policy the first element in doc's head,
// which the parser always creates.
func insertExportCSP(doc *html.Node, allowImages bool) {
	csp := emailExportCSP
	if allowImages {
		csp = emailExportCSPImages
	}
	for root := doc.FirstChild; root != nil; root = root.NextSibling {
		if root.DataAtom != atom.Html {
			continue
		}
		for head := root.FirstChild; head != nil; head = head.NextSibling {
			if head.DataAtom != atom.Head {
				continue
			}
			head.InsertBefore(&html.Node{Type: html.ElementNode, DataAtom: atom.Meta, Data: "meta", Attr: []html.Attribute{
				{Key: "http-equiv", Val: "Content-Security-Policy"},
				{Key: "content", Val: csp},
			}}, head.FirstChild)
			return
		}
	}
}

func isMetaRefresh(n *html.Node) bool {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, "http-equiv") && strings.EqualFold(strings.TrimSpace(a.Val), "refresh") {
			return true
		}
	}
	return false
}

// stripRemoteAttrs drops attributes that would load or phone home from n. It
// returns 1 when a remote image was removed, and whether n changed.
func stripRemoteAttrs(n *html.Node, allowImages bool) (blocked int, changed bool) {
	before := len(n.Attr)
	kept := n.Attr[:0]
	removedImage := false
	for _, a := range n.Attr {
		key := strings.ToLower(a.Key)
		switch {
		case strings.HasPrefix(key, "on"):
			continue
		case key == "action" || key == "formaction":
			continue
		case key == "href":
			if n.DataAtom == atom.A || n.DataAtom == atom.Area {
				if !safeExportLink(a.Val) {
					continue
				}
			} else if !isInlineSource(a.Val) && !strings.HasPrefix(strings.TrimSpace(a.Val), "#") {
				continue // an SVG image or use element loads its href
			}
		case key == "srcset" || key == "imagesrcset":
			if !isInlineSource(a.Val) && (!allowImages || n.DataAtom != atom.Img) {
				removedImage = removedImage || n.DataAtom == atom.Img
				continue
			}
		case key == "src" || key == "background" || key == "poster" || key == "data" ||
			key == "lowsrc" || key == "dynsrc" || key == "longdesc" || key == "ping":
			if !isInlineSource(a.Val) && (!allowImages || !imageAttr(n, key)) {
				removedImage = removedImage || n.DataAtom == atom.Img
				continue
			}
		case key == "style":
			css := stripCSSRemote(a.Val, allowImages)
			changed = changed || css != a.Val
			a.Val = css
		}
		kept = append(kept, a)
	}
	n.Attr = kept
	changed = changed || len(kept) != before
	if removedImage {
		return 1, changed
	}
	return 0, changed
}

// imageAttr reports whether key on n loads an image (not a script, frame or
// tracking ping), so it can be kept when the user chose to load images.
func imageAttr(n *html.Node, key string) bool {
	switch key {
	case "src", "lowsrc", "dynsrc":
		return n.DataAtom == atom.Img || n.DataAtom == atom.Input
	case "background":
		return true
	}
	return false
}

// isInlineSource reports whether v carries its own data (or is empty or a
// cid: reference that cannot hit the network).
func isInlineSource(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "" || strings.HasPrefix(v, "data:") || strings.HasPrefix(v, "cid:")
}

// safeExportLink reports whether a link in an exported message goes to the web,
// an email address or a place in the message itself. Browsers ignore tabs and
// line breaks inside a link and control characters before it, so those are
// dropped before its scheme is read.
func safeExportLink(v string) bool {
	v = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(v)
	v = strings.ToLower(strings.TrimLeftFunc(v, func(r rune) bool { return r <= ' ' }))
	for _, prefix := range []string{"https://", "http://", "mailto:", "#"} {
		if strings.HasPrefix(v, prefix) {
			return true
		}
	}
	return false
}

// unescapeCSS replaces CSS escapes such as \75 with the characters they mean.
func unescapeCSS(css string) string {
	return cssEscape.ReplaceAllStringFunc(css, func(m string) string {
		g := cssEscape.FindStringSubmatch(m)
		if g[1] == "" {
			return g[2]
		}
		n, err := strconv.ParseUint(g[1], 16, 32)
		if err != nil {
			return ""
		}
		return string(rune(n))
	})
}

// stripCSSRemote removes remote loads from css. Removing one can bring another
// together from the pieces around it, so it repeats until nothing changes.
func stripCSSRemote(css string, allowImages bool) string {
	for {
		next := stripCSSRemoteOnce(css, allowImages)
		if next == css {
			return css
		}
		css = next
	}
}

func stripCSSRemoteOnce(css string, allowImages bool) string {
	// CSS that spells a loading keyword with escapes is hiding it from the
	// patterns below. No genuine mail does that, so drop all of it.
	if strings.Contains(css, `\`) && len(cssLoads.FindAllString(unescapeCSS(css), -1)) > len(cssLoads.FindAllString(css, -1)) {
		return ""
	}
	// The space keeps the text on both sides apart. Without it, nested imports
	// would come back one layer at a time and need a pass for each layer.
	css = cssImport.ReplaceAllString(css, " ")
	return cssURL.ReplaceAllStringFunc(css, func(m string) string {
		inner := strings.TrimSpace(m[strings.Index(m, "(")+1 : len(m)-1])
		inner = strings.Trim(inner, `"'`)
		if inner != "" && (isInlineSource(inner) || allowImages) {
			return m
		}
		return "none"
	})
}
