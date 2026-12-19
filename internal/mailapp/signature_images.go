package mailapp

import (
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/allisonhere/tidemail/internal/richmail"
	"github.com/allisonhere/tidemail/internal/smtp"
	"golang.org/x/net/html"
)

const maxSignatureImageBytes = 1 << 20 // total before MIME encoding

// embedSignatureImages rewrites only local img sources in the signature.
// Remote and data URLs are left alone, and no resource is fetched over HTTP.
func embedSignatureImages(src, dir string) (string, []smtp.InlineImage, error) {
	var root *os.Root
	defer func() {
		if root != nil {
			_ = root.Close()
		}
	}()
	var images []smtp.InlineImage
	ids := make(map[string]string)
	remaining := maxSignatureImageBytes
	cidForPath := func(path string) (string, error) {
		if id, ok := ids[path]; ok {
			return id, nil
		}
		if root == nil {
			var err error
			root, err = os.OpenRoot(dir)
			if err != nil {
				return "", err
			}
		}
		img, err := loadSignatureImage(root, path, remaining)
		if err != nil {
			return "", err
		}
		ids[path] = img.ContentID
		if img.ContentID != "" {
			images = append(images, img)
			remaining -= len(img.Data)
		}
		return img.ContentID, nil
	}

	var out strings.Builder
	z := html.NewTokenizer(strings.NewReader(src))
	for {
		switch z.Next() {
		case html.ErrorToken:
			if z.Err() != io.EOF {
				return "", nil, z.Err()
			}
			return out.String(), images, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			// Token can unescape entities in the raw buffer. Save the original
			// markup so only tags with rewritten sources are changed.
			raw := string(z.Raw())
			tag := z.Token()
			if tag.Data == "img" {
				changed, err := rewriteSignatureImage(&tag, cidForPath)
				if err != nil {
					return "", nil, err
				}
				if changed {
					raw = tag.String()
				}
			}
			out.WriteString(raw)
		default:
			out.Write(z.Raw())
		}
	}
}

func rewriteSignatureImage(tag *html.Token, cidForPath func(string) (string, error)) (bool, error) {
	src, fallback := -1, -1
	for i, a := range tag.Attr {
		if a.Key == "src" && src < 0 {
			src = i
		}
		if a.Key == "data-remote-src" && fallback < 0 {
			fallback = i
		}
	}
	if src < 0 {
		return false, nil
	}
	source := tag.Attr[src].Val
	u, err := url.Parse(strings.TrimSpace(source))
	if err != nil || u.IsAbs() || u.Host != "" || u.Path == "" || strings.HasPrefix(u.Path, "/") {
		return false, nil // not a relative file path
	}
	var replacement string
	switch strings.ToLower(filepath.Ext(u.Path)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		path, err := filepath.Localize(strings.TrimPrefix(u.Path, "./"))
		if err != nil || strings.Contains(u.Path, "\\") {
			return false, fmt.Errorf("image %q must be inside the signature directory", source)
		}
		id, err := cidForPath(path)
		if err != nil {
			return false, fmt.Errorf("image %q: %w", source, err)
		}
		if id != "" {
			replacement = "cid:" + id
		}
	}
	if replacement == "" {
		if fallback < 0 {
			return false, nil
		}
		remote := strings.TrimSpace(tag.Attr[fallback].Val)
		u, err := url.Parse(remote)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return false, fmt.Errorf("data-remote-src for image %q must be an HTTP or HTTPS URL", source)
		}
		replacement = remote
	}
	tag.Attr[src].Val = replacement
	if fallback >= 0 {
		tag.Attr = append(tag.Attr[:fallback], tag.Attr[fallback+1:]...)
	}
	return true, nil
}

// loadSignatureImage returns an empty image for formats that should use the
// remote fallback. Read through os.Root so symlinks cannot escape the directory.
func loadSignatureImage(root *os.Root, path string, remaining int) (smtp.InlineImage, error) {
	var img smtp.InlineImage
	info, err := root.Stat(path)
	if err != nil {
		return img, err
	}
	if !info.Mode().IsRegular() {
		return img, fmt.Errorf("not a regular file")
	}
	sizeError := fmt.Errorf("signature images exceed %d KiB in total", maxSignatureImageBytes/1024)
	if info.Size() > int64(remaining) {
		return img, sizeError
	}
	f, err := root.Open(path)
	if err != nil {
		return img, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(remaining)+1))
	if err != nil {
		return img, err
	}
	if len(data) > remaining {
		return img, sizeError
	}
	ct := http.DetectContentType(data)
	switch ct {
	case "image/png", "image/jpeg", "image/gif":
		if _, err := richmail.Decode(data, richmail.DefaultLimits()); err != nil {
			return img, err
		}
		return smtp.InlineImage{ContentType: ct, ContentID: rand.Text() + "@tidemail.invalid", Data: data}, nil
	default:
		return img, nil
	}
}
