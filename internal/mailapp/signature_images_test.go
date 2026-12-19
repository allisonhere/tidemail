package mailapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allisonhere/tidemail/internal/config"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/smtp"
)

func TestSignatureImagesMIME(t *testing.T) {
	for _, ext := range []string{"png", "jpeg", "gif"} {
		t.Run(ext, func(t *testing.T) {
			// Include a regular attachment on the CLI path to exercise both the
			// standalone alternative and the alternative nested inside mixed.
			name := "logo." + ext
			path := writeSig(t, `<img src="`+name+`" alt="Logo"><img src="./`+name+`">`)
			file := filepath.Join(filepath.Dir(path), name)
			data := signatureTestImage(t, ext)
			if err := os.WriteFile(file, data, 0o600); err != nil {
				t.Fatal(err)
			}
			acct := config.AccountConfig{User: "sender@example.com", SignatureHTMLFile: path, EmbedSignatureImages: true}
			draft := db.Draft{To: "reader@example.com", BodyText: "Hi\n\n⁂\n"}
			withAttachment := ext == "jpeg"
			var msg smtp.OutgoingMessage
			var err error
			if withAttachment {
				draft.BodyText = "Hi"
				draft.Attachments = []db.DraftAttachment{{Filename: "note.txt", Data: []byte("note")}}
				msg, err = Prepare(acct, draft, true)
			} else {
				msg, err = PrepareCompose(acct, draft)
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(msg.InlineImages) != 1 {
				t.Fatalf("expected one image for both references, got %d", len(msg.InlineImages))
			}
			id := msg.InlineImages[0].ContentID
			msg.EnsureIdentity(msg.From)
			raw := smtp.BuildRaw(acct, msg)

			// Outbox serializes the prepared message. A retry must produce the
			// same bytes even when the original image file is gone.
			payload, err := json.Marshal(msg)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			var queued smtp.OutgoingMessage
			if err := json.Unmarshal(payload, &queued); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(raw, smtp.BuildRaw(acct, queued)) {
				t.Fatal("rebuilding the queued message changed the wire bytes")
			}

			parsed, err := mail.ReadMessage(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			ct, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
			if err != nil {
				t.Fatal(err)
			}
			alt := multipart.NewReader(parsed.Body, params["boundary"])
			var mixed *multipart.Reader
			if withAttachment {
				if ct != "multipart/mixed" {
					t.Fatalf("expected mixed, got %s", ct)
				}
				mixed = alt
				part := signatureMIMEPart(t, mixed, "multipart/alternative")
				_, params, _ = mime.ParseMediaType(part.Header.Get("Content-Type"))
				alt = multipart.NewReader(part, params["boundary"])
			} else if ct != "multipart/alternative" {
				t.Fatalf("expected alternative, got %s", ct)
			}
			plain := signatureMIMEPart(t, alt, "text/plain")
			if body, err := io.ReadAll(plain); err != nil || strings.TrimSpace(string(body)) != "Hi" {
				t.Fatalf("plain body = %q, %v", body, err)
			}
			part := signatureMIMEPart(t, alt, "multipart/related")
			_, relatedParams, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
			if relatedParams["type"] != "text/html" || relatedParams["boundary"] == params["boundary"] {
				t.Fatalf("wrong related parameters: %v", relatedParams)
			}
			related := multipart.NewReader(part, relatedParams["boundary"])
			body, err := io.ReadAll(signatureMIMEPart(t, related, "text/html"))
			if err != nil || strings.Count(string(body), `src="cid:`+id+`"`) != 2 || !bytes.Contains(body, []byte(`alt="Logo"`)) {
				t.Fatalf("HTML = %q, %v", body, err)
			}
			img := signatureMIMEPart(t, related, "image/"+ext)
			if img.Header.Get("Content-ID") != "<"+id+">" || img.Header.Get("Content-Disposition") != "inline" || img.Header.Get("Content-Transfer-Encoding") != "base64" {
				t.Fatalf("inline header = %v", img.Header)
			}
			got, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, img))
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("wrong image payload: %v", err)
			}
			if _, err := related.NextPart(); err != io.EOF {
				t.Fatalf("unexpected extra related part: %v", err)
			}
			if _, err := alt.NextPart(); err != io.EOF {
				t.Fatalf("unexpected extra alternative: %v", err)
			}
			if mixed != nil {
				att := signatureMIMEPart(t, mixed, "application/octet-stream")
				if att.FileName() != "note.txt" {
					t.Fatalf("attachment filename = %q", att.FileName())
				}
			}
		})
	}
}

func signatureMIMEPart(t *testing.T, r *multipart.Reader, want string) *multipart.Part {
	t.Helper()
	part, err := r.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if ct, _, err := mime.ParseMediaType(part.Header.Get("Content-Type")); err != nil || ct != want {
		t.Fatalf("part type = %s, %v; want %s", ct, err, want)
	}
	return part
}

func signatureTestImage(t *testing.T, ext string) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var err error
	switch ext {
	case "png":
		err = png.Encode(&buf, img)
	case "jpeg":
		err = jpeg.Encode(&buf, img, nil)
	case "gif":
		err = gif.Encode(&buf, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSignatureImageOptInAndFallback(t *testing.T) {
	const original = `<img src="logo.svg" data-remote-src="https://example.com/logo.svg?x=1&amp;y=2"><img src="https://example.com/other.png"><img src="data:image/png;base64,AAAA"><img src="no-remote.webp">`
	acct := config.AccountConfig{User: "sender@example.com", SignatureHTMLFile: writeSig(t, original)}
	draft := db.Draft{To: "reader@example.com", BodyText: "Hi"}
	msg, err := Prepare(acct, draft, true)
	if err != nil || !strings.HasSuffix(msg.HTMLBody, original) || len(msg.InlineImages) != 0 {
		t.Fatalf("default changed the signature: %#v, %v", msg, err)
	}
	acct.EmbedSignatureImages = true
	msg, err = Prepare(acct, draft, true)
	want := strings.Replace(original, `src="logo.svg" data-remote-src=`, `src=`, 1)
	if err != nil || !strings.HasSuffix(msg.HTMLBody, want) || len(msg.InlineImages) != 0 {
		t.Fatalf("wrong fallback: %#v, %v", msg, err)
	}
}

func TestSignatureImagesRejectInvalidFilesAndFallback(t *testing.T) {
	for _, tc := range []struct {
		name, markup string
	}{
		{"missing", `<img src="missing.png">`},
		{"parent path", `<img src="%2e%2e/outside.png">`},
		{"symlink escape", `<img src="link.png">`},
		{"oversize", `<img src="big.png">`},
		{"corrupt", `<img src="corrupt.png">`},
		{"unsafe fallback", `<img src="logo.svg" data-remote-src="javascript:alert(1)">`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeSig(t, tc.markup)
			dir := filepath.Dir(path)
			switch tc.name {
			case "symlink escape":
				outside := filepath.Join(t.TempDir(), "outside.png")
				if err := os.WriteFile(outside, signatureTestImage(t, "png"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(dir, "link.png")); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			case "oversize":
				if err := os.WriteFile(filepath.Join(dir, "big.png"), make([]byte, maxSignatureImageBytes+1), 0o600); err != nil {
					t.Fatal(err)
				}
			case "corrupt":
				if err := os.WriteFile(filepath.Join(dir, "corrupt.png"), []byte("\x89PNG\r\n\x1a\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			acct := config.AccountConfig{User: "sender@example.com", SignatureHTMLFile: path, EmbedSignatureImages: true}
			draft := db.Draft{To: "reader@example.com", BodyText: "Hi"}
			if _, err := PrepareCompose(acct, draft); err != nil {
				t.Fatalf("no marker means no image processing: %v", err)
			}
			draft.BodyText += "\n\n⁂\n"
			if _, err := PrepareCompose(acct, draft); err == nil {
				t.Fatal("expected an error before queueing the message")
			}
		})
	}
}
