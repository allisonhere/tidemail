package ui

import (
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

// sanitizeEmailHTML returns src with remote content removed so a browser makes
// no network requests when it opens the export. Links are preserved. blocked
// counts the remote images that were dropped.
func sanitizeEmailHTML(src string, allowImages bool) (out string, blocked int, err error) {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return "", 0, err
	}
	var head *html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == html.ElementNode {
				switch c.DataAtom {
				case atom.Head:
					head = c
				case atom.Script, atom.Iframe, atom.Frame, atom.Frameset, atom.Object,
					atom.Embed, atom.Applet, atom.Link, atom.Base, atom.Video, atom.Audio,
					atom.Source, atom.Track:
					n.RemoveChild(c)
					c = next
					continue
				case atom.Meta:
					if isMetaRefresh(c) {
						n.RemoveChild(c)
						c = next
						continue
					}
				case atom.Style:
					for t := c.FirstChild; t != nil; t = t.NextSibling {
						if t.Type == html.TextNode {
							t.Data = stripCSSRemote(t.Data, allowImages)
						}
					}
				}
				blocked += stripRemoteAttrs(c, allowImages)
			}
			walk(c)
			c = next
		}
	}
	walk(doc)
	csp := emailExportCSP
	if allowImages {
		csp = emailExportCSPImages
	}
	if head != nil {
		meta := &html.Node{Type: html.ElementNode, DataAtom: atom.Meta, Data: "meta", Attr: []html.Attribute{
			{Key: "http-equiv", Val: "Content-Security-Policy"},
			{Key: "content", Val: csp},
		}}
		head.InsertBefore(meta, head.FirstChild)
	}
	var sb strings.Builder
	if err := html.Render(&sb, doc); err != nil {
		return "", 0, err
	}
	return sb.String(), blocked, nil
}

func isMetaRefresh(n *html.Node) bool {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, "http-equiv") && strings.EqualFold(strings.TrimSpace(a.Val), "refresh") {
			return true
		}
	}
	return false
}

// stripRemoteAttrs drops attributes that would load or phone home from n and
// returns 1 when a remote image was removed.
func stripRemoteAttrs(n *html.Node, allowImages bool) (blocked int) {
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
			a.Val = stripCSSRemote(a.Val, allowImages)
		}
		kept = append(kept, a)
	}
	n.Attr = kept
	if removedImage {
		return 1
	}
	return 0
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

func stripCSSRemote(css string, allowImages bool) string {
	// CSS that spells a loading keyword with escapes is hiding it from the
	// patterns below. No genuine mail does that, so drop all of it.
	if strings.Contains(css, `\`) && len(cssLoads.FindAllString(unescapeCSS(css), -1)) > len(cssLoads.FindAllString(css, -1)) {
		return ""
	}
	css = cssImport.ReplaceAllString(css, "")
	return cssURL.ReplaceAllStringFunc(css, func(m string) string {
		inner := strings.TrimSpace(m[strings.Index(m, "(")+1 : len(m)-1])
		inner = strings.Trim(inner, `"'`)
		if inner != "" && (isInlineSource(inner) || allowImages) {
			return m
		}
		return "none"
	})
}
