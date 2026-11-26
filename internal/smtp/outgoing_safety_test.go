package smtp

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
)

func TestMarkdownToHTMLKeepsAngleBracketText(t *testing.T) {
	for source, want := range map[string]string{
		"replace <name> with yours":     "replace &lt;name&gt; with yours",
		"<div>\nstill here\n</div>":     "&lt;div&gt;<br>\nstill here<br>\n&lt;/div&gt;",
		"> use <br> here":               "use &lt;br&gt; here",
		"<script>alert(1)</script>":     "&lt;script&gt;alert(1)&lt;/script&gt;",
		"before <!-- note --> after":    "before &lt;!-- note --&gt; after",
		"see <https://example.com> now": `<a href="https://example.com">`,
	} {
		got := MarkdownToHTML(source)
		if !strings.Contains(got, want) || strings.Contains(got, "raw HTML omitted") || strings.Contains(got, "<script>") {
			t.Errorf("MarkdownToHTML(%q) = %q, want it to contain %q", source, got, want)
		}
	}
}

func TestBuildRawKeepsLinesShortAndDecodable(t *testing.T) {
	long := strings.Repeat("héllo wörld ", 200)
	for name, msg := range map[string]OutgoingMessage{
		"plain":       {Body: long},
		"alternative": {Body: long, HTMLBody: "<p>" + long + "</p>"},
		"mixed":       {Body: long, HTMLBody: "<p>" + long + "</p>", Attachments: []Attachment{{Name: "a.txt", Data: []byte("x")}}},
		"attachment":  {Body: long, Attachments: []Attachment{{Name: "a.txt", Data: []byte("x")}}},
	} {
		msg.To = []string{"to@example.com"}
		raw := BuildEntity(msg)
		for _, line := range bytes.Split(raw, []byte("\r\n")) {
			if len(line) > 998 {
				t.Fatalf("%s: line of %d bytes", name, len(line))
			}
		}
		parsed, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		texts := decodedTexts(t, parsed.Header.Get("Content-Type"), parsed.Header.Get("Content-Transfer-Encoding"), parsed.Body)
		if len(texts) == 0 {
			t.Fatalf("%s: no text parts", name)
		}
		for _, text := range texts {
			if !strings.Contains(text, long[:len(long)-1]) {
				t.Fatalf("%s: text did not survive decoding", name)
			}
		}
	}
}

// decodedTexts returns the decoded text parts. multipart.Reader decodes
// quoted-printable itself and removes the header.
func decodedTexts(t *testing.T, contentType, encoding string, body io.Reader) []string {
	t.Helper()
	media, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(media, "multipart/") {
		var out []string
		reader := multipart.NewReader(body, params["boundary"])
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				return out
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(part.Header.Get("Content-Type"), "application/") {
				continue
			}
			out = append(out, decodedTexts(t, part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"), part)...)
		}
	}
	if encoding == "quoted-printable" {
		body = quotedprintable.NewReader(body)
	}
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	return []string{string(data)}
}
