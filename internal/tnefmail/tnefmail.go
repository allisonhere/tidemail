// Package tnefmail unpacks the files Outlook and Exchange pack into a TNEF
// part (application/ms-tnef, usually named winmail.dat), so they can be listed
// like any other attachment.
package tnefmail

import (
	"errors"
	"fmt"
	"mime"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/allisonhere/tidemail/internal/db"
)

const (
	// maxFiles bounds how many files are taken out of one part.
	maxFiles = 1000
	// maxBodyBytes bounds the body, as the bodies of synced mail are.
	maxBodyBytes = 8 << 20
	// maxNameBytes bounds a file's name, type and Content-ID.
	maxNameBytes = 1024
)

// File is one file found inside a TNEF part.
type File struct {
	Name        string
	ContentType string
	// ContentID is what the HTML body calls the file, if it shows it.
	ContentID string
	// Data shares the memory of the part it came from.
	Data []byte
}

// Result is what a TNEF part holds that a reader can use.
type Result struct {
	Files []File
	// HTML and Text are the message body the TNEF part carries, if it has one
	// in that form.
	HTML, Text string
	// RichTextOnly reports a body that exists only as RTF, which is not
	// converted.
	RichTextOnly bool
	// Incomplete reports that the part holds something that is not in Files,
	// such as an embedded message or a file that was cut off. The caller should
	// keep the original part so nothing is lost.
	Incomplete bool
}

// ErrEmpty means the part decoded but held no files and no usable body.
var ErrEmpty = errors.New("TNEF part holds no files or readable body")

// IsTNEF reports whether a MIME content type is a TNEF part.
func IsTNEF(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = strings.ToLower(strings.TrimSpace(contentType))
	}
	return mediaType == "application/ms-tnef" || mediaType == "application/vnd.ms-tnef"
}

// Unpack decodes a TNEF part.
func Unpack(data []byte) (Result, error) {
	s, err := parse(data)
	if err != nil {
		return Result{}, fmt.Errorf("decode TNEF: %w", err)
	}
	res := Result{Incomplete: s.truncated}
	for i, f := range s.files {
		contents := f.data()
		if len(contents) == 0 {
			res.Incomplete = true
			continue
		}
		if len(res.Files) == maxFiles {
			res.Incomplete = true
			break
		}
		// The names come from the sender and are printed to the terminal.
		name := ""
		for _, p := range []property{f.longName, {kind: typeString8, value: f.title}, f.name} {
			if name = strings.TrimSpace(db.DecodeFilename(p.text(s.oem, maxNameBytes))); name != "" {
				break
			}
		}
		if name == "" {
			name = fmt.Sprintf("untitled-%d", i+1)
		}
		res.Files = append(res.Files, File{
			Name:        name,
			ContentType: contentType(f.mimeType.text(s.oem, maxNameBytes), name),
			ContentID:   strings.Trim(clean(f.cid.text(s.oem, maxNameBytes)), "<> "),
			Data:        contents,
		})
	}
	internet := s.internet
	if internet == 0 {
		internet = s.oem
	}
	res.HTML = clean(s.html.text(internet, maxBodyBytes))
	res.Text = strings.TrimSpace(clean(s.body.text(s.oem, maxBodyBytes)))
	res.RichTextOnly = s.richText && strings.TrimSpace(res.HTML) == "" && res.Text == ""
	if len(res.Files) == 0 && strings.TrimSpace(res.HTML) == "" && res.Text == "" {
		return Result{}, ErrEmpty
	}
	return res, nil
}

// clean drops control characters, which a terminal may act on.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' {
			return -1
		}
		return r
	}, s)
}

// contentType is the type the part gives for a file, or else a guess from the
// extension. A second TNEF part or a multipart is only a file here.
func contentType(declared, name string) string {
	for _, t := range []string{declared, mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))} {
		mediaType, _, err := mime.ParseMediaType(t)
		if err == nil && strings.Contains(mediaType, "/") && !strings.HasPrefix(mediaType, "multipart/") && !IsTNEF(mediaType) {
			return mediaType
		}
	}
	return "application/octet-stream"
}
