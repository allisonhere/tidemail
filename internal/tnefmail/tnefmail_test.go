package tnefmail

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// The .tnef files in testdata come from github.com/teamwork/tnef's own test
// data (MIT, see testdata/LICENSE.teamwork-tnef).
func readFixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func u16(v int) []byte { return binary.LittleEndian.AppendUint16(nil, uint16(v)) }
func u32(v int) []byte { return binary.LittleEndian.AppendUint32(nil, uint32(v)) }

func join(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func attr(level byte, name int, data []byte) []byte {
	return join([]byte{level}, u16(name), u16(6), u32(len(data)), data, u16(0))
}

func tnefFile(attrs ...[]byte) []byte { return join(u32(signature), u16(1), join(attrs...)) }

// prop is a property of a variable-length type.
func prop(id, kind int, value []byte) []byte {
	return join(u16(kind), u16(id), u32(1), u32(len(value)), value, make([]byte, -len(value)&3))
}

func intProp(id, value int) []byte { return join(u16(3), u16(id), u32(value)) }

func props(list ...[]byte) []byte { return join(u32(len(list)), join(list...)) }

func utf16le(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s + "\x00")) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

func describe(res Result) string {
	var b strings.Builder
	for _, f := range res.Files {
		b.WriteString(f.Name + "=" + string(f.Data) + ";")
	}
	return b.String()
}

func TestUnpackSamples(t *testing.T) {
	for name, tc := range map[string]struct {
		files      string // names
		html       bool
		incomplete bool
	}{
		"two-files.tnef":     {files: "AUTHORS,README"},
		"long-filename.tnef": {files: "allproductsmar2000.dat"},
		"body.tnef":          {html: true},
		// Two of its three files are empty.
		"data-before-name.tnef": {files: "boot.ini", incomplete: true},
		"cut-off.tnef":          {files: "image001.jpg,image002.jpg,image003.png", html: true, incomplete: true},
	} {
		res, err := Unpack(readFixture(t, name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var names []string
		for _, f := range res.Files {
			names = append(names, f.Name)
		}
		if got := strings.Join(names, ","); got != tc.files || res.Incomplete != tc.incomplete ||
			strings.Contains(strings.ToLower(res.HTML), "<html") != tc.html {
			t.Errorf("%s: files %s, incomplete %v, html %.40q", name, got, res.Incomplete, res.HTML)
		}
	}
}

func TestUnpackNamesTypesAndMethods(t *testing.T) {
	start := attr(2, attrAttachRendData, make([]byte, 14))
	title := func(s string) []byte { return attr(2, attrAttachTitle, []byte(s+"\x00")) }
	contents := attr(2, attrAttachData, []byte("x"))
	attach := func(list ...[]byte) []byte { return attr(2, attrAttachProps, props(list...)) }
	oem := func(page int) []byte { return attr(1, attrOEMCodepage, join(u32(page), u32(0))) }

	for name, tc := range map[string]struct {
		data       []byte
		want       string
		incomplete bool
	}{
		"long name wins":       {tnefFile(start, title("REPORT~1.PDF"), contents, attach(prop(propAttachLongName, typeUnicode, utf16le("Résumé 履歴.pdf")))), "Résumé 履歴.pdf=x;", false},
		"name in a code page":  {tnefFile(oem(1252), start, title("R\xe9sum\xe9.pdf"), contents), "Résumé.pdf=x;", false},
		"no code page":         {tnefFile(start, title("R\xe9sum\xe9.pdf"), contents), "Résumé.pdf=x;", false},
		"DOS code page":        {tnefFile(oem(437), start, title("R\x82sum\x82.pdf"), contents), "Résumé.pdf=x;", false},
		"Japanese code page":   {tnefFile(oem(932), start, title("\x97\x9a\x97\xf0.pdf"), contents), "履歴.pdf=x;", false},
		"escape in name":       {tnefFile(start, title("a\x1b]b"), contents), "a]b=x;", false},
		"no name":              {tnefFile(start, contents), "untitled-1=x;", false},
		"contents in property": {tnefFile(start, title("a"), attach(intProp(propAttachMethod, 1), prop(propAttachData, typeBinary, []byte("y")))), "a=y;", false},
		"embedded message":     {tnefFile(start, title("a"), contents, start, title("msg"), contents, attach(intProp(propAttachMethod, 5))), "a=x;", true},
		"cut off":              {tnefFile(start, title("a"), contents, start, title("b"), contents[:9]), "a=x;", true},
		"padding at the end":   {tnefFile(start, title("a"), contents, []byte("\r\n\x00")), "a=x;", false},
		"named property first": {tnefFile(start, contents, attach(
			join(u16(3), u16(0x8001), make([]byte, 16), u32(1), u32(6), utf16le("ab"), u16(0), u32(7)),
			join(u16(typeUnicode|multiValue), u16(0x3a58), u32(2), u32(4), utf16le("a"), u32(4), utf16le("b")),
			prop(propAttachLongName, typeUnicode, utf16le("after")))), "after=x;", false},
	} {
		res, err := Unpack(tc.data)
		if got := describe(res); err != nil || got != tc.want || res.Incomplete != tc.incomplete {
			t.Errorf("%s: %q, incomplete %v, %v; want %q", name, got, res.Incomplete, err, tc.want)
		}
	}
}

func TestUnpackBody(t *testing.T) {
	message := func(list ...[]byte) []byte { return tnefFile(attr(1, attrMessageProps, props(list...))) }
	for name, tc := range map[string]struct {
		data       []byte
		html, text string
	}{
		"html in its code page": {message(prop(propHTML, typeBinary, []byte("<p>\xcf\xf0\xe8</p>")), intProp(propInternetCodepage, 1251)), "<p>При</p>", ""},
		"html without one":      {message(prop(propHTML, typeBinary, []byte("<p>caf\xe9</p>"))), "<p>café</p>", ""},
		"utf-8 html":            {message(prop(propHTML, typeBinary, []byte("<p>café</p>")), intProp(propInternetCodepage, 65001)), "<p>café</p>", ""},
		"plain text":            {message(prop(propBody, typeUnicode, utf16le("héllo\r\n"))), "", "héllo"},
		"body attribute":        {tnefFile(attr(1, attrBody, []byte("hello\x00"))), "", "hello"},
		"control characters":    {message(prop(propHTML, typeBinary, []byte("<p>a\x1b[2J\tb</p>\x00\x00"))), "<p>a[2J\tb</p>", ""},
	} {
		if res, err := Unpack(tc.data); err != nil || res.HTML != tc.html || res.Text != tc.text {
			t.Errorf("%s: html %q, text %q, %v", name, res.HTML, res.Text, err)
		}
	}
	res, err := Unpack(message(prop(propHTML, typeBinary, bytes.Repeat([]byte("a"), maxBodyBytes+5))))
	if err != nil || len(res.HTML) != maxBodyBytes {
		t.Errorf("kept %d bytes of the body, want %d (%v)", len(res.HTML), maxBodyBytes, err)
	}
}

func TestUnpackRejectsBadInput(t *testing.T) {
	for name, data := range map[string][]byte{
		"empty":      nil,
		"short":      {0x78, 0x9f},
		"not TNEF":   []byte("plain text, not a TNEF stream"),
		"length lie": join(u32(signature), u16(1), []byte{1}, u16(attrBody), u16(6), u32(0xffffffff), []byte("x")),
	} {
		if _, err := Unpack(data); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	for _, name := range []string{"multi-name-property.tnef", "garbage-at-end.tnef"} {
		if _, err := Unpack(readFixture(t, name)); !errors.Is(err, ErrEmpty) {
			t.Errorf("%s: err = %v, want ErrEmpty", name, err)
		}
	}
}

// Counts are the sender's claim. A decoder that loops up to them spends a
// second on each of these small records, and hours on the whole part.
func TestUnpackTimeDoesNotDependOnClaimedCounts(t *testing.T) {
	const huge = 0xffffffff
	for name, record := range map[string][]byte{
		"property count":         u32(huge),
		"value count":            join(u32(1), u16(3|multiValue), u16(1), u32(huge)),
		"variable value count":   join(u32(1), u16(typeBinary), u16(1), u32(huge)),
		"values without a size":  join(u32(huge), u16(1|multiValue), u16(1), u32(huge)),
		"zero-length properties": join(u32(huge), bytes.Repeat(join(u16(typeBinary), u16(1), u32(0)), 1000)),
	} {
		one := attr(1, attrMessageProps, record)
		data := tnefFile(bytes.Repeat(one, 1<<20/len(one)))
		start := time.Now()
		_, _ = Unpack(data)
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s: 1 MB took %v", name, took)
		}
	}
}

func TestContentType(t *testing.T) {
	for _, tc := range [][3]string{
		{"", "Report.PDF", "application/pdf"},
		{"", "AUTHORS", "application/octet-stream"},
		{"image/png; x=1", "a.pdf", "image/png"},
		{"nonsense\x1b", "a.pdf", "application/pdf"},
		{"application/ms-tnef", "winmail.dat", "application/octet-stream"},
		{"multipart/mixed", "AUTHORS", "application/octet-stream"},
	} {
		if got := contentType(tc[0], tc[1]); got != tc[2] {
			t.Errorf("contentType(%q, %q) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
}

func TestIsTNEF(t *testing.T) {
	for ct, want := range map[string]bool{
		"Application/MS-TNEF; name=\"winmail.dat\"": true,
		"application/vnd.ms-tnef":                   true,
		"application/octet-stream":                  false,
		"":                                          false,
	} {
		if got := IsTNEF(ct); got != want {
			t.Errorf("IsTNEF(%q) = %v, want %v", ct, got, want)
		}
	}
}

func FuzzUnpack(f *testing.F) {
	samples, _ := filepath.Glob("testdata/*.tnef")
	for _, path := range samples {
		f.Add(readFixture(f, filepath.Base(path)))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		res, err := Unpack(data)
		total := 0
		for _, file := range res.Files {
			total += len(file.Data)
		}
		if err == nil && total > len(data) {
			t.Fatalf("%d bytes of files from a part of %d", total, len(data))
		}
	})
}
