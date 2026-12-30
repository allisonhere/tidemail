package tnefmail

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"

	"github.com/emersion/go-message/charset"
)

// The format is described in Microsoft's [MS-OXTNEF]. A TNEF stream is a list
// of attributes; some of them hold a list of MAPI properties.
//
// The bytes come from the sender. Every count and length in them is checked
// against the bytes that are left before it is used, and every loop step
// consumes input, so the work is linear in the size of the part.

const (
	signature    = 0x223e9f78
	headerLength = 6
	maxPadding   = 16 // zeros or line ends after the last attribute

	levelAttachment = 2

	attrBody           = 0x800c
	attrAttachData     = 0x800f
	attrAttachTitle    = 0x8010
	attrAttachRendData = 0x9002
	attrMessageProps   = 0x9003
	attrAttachProps    = 0x9005
	attrOEMCodepage    = 0x9007

	propBody             = 0x1000
	propHTML             = 0x1013
	propRichText         = 0x1009
	propInternetCodepage = 0x3fde
	propMessageCodepage  = 0x3ffd
	propAttachData       = 0x3701
	propAttachFilename   = 0x3704
	propAttachMethod     = 0x3705
	propAttachLongName   = 0x3707
	propAttachMIMEType   = 0x370e
	propAttachContentID  = 0x3712

	typeString8 = 0x001e
	typeUnicode = 0x001f
	typeObject  = 0x000d
	typeBinary  = 0x0102
	multiValue  = 0x1000

	// attachByValue is the attach method of an ordinary file. Others are links,
	// embedded messages and OLE objects.
	attachByValue = 1
)

var (
	errNotTNEF   = errors.New("not a TNEF stream")
	errTruncated = errors.New("TNEF data ends too early")
)

// reader takes values off the front of a buffer. After the first read past the
// end it is spent: bad is set and every later read returns zero.
type reader struct {
	buf []byte
	bad bool
}

// take returns the next n bytes without copying them.
func (r *reader) take(n uint32) []byte {
	if r.bad || uint64(n) > uint64(len(r.buf)) {
		r.bad, r.buf = true, nil
		return nil
	}
	b := r.buf[:n:n]
	r.buf = r.buf[n:]
	return b
}

func (r *reader) u8() byte {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u16() uint16 {
	if b := r.take(2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}

func (r *reader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

// padded takes n bytes and the padding that brings them to a multiple of 4.
// Some writers leave out the padding at the very end.
func (r *reader) padded(n uint32) []byte {
	b := r.take(n)
	if pad := -n & 3; !r.bad {
		r.take(min(pad, uint32(min(len(r.buf), 3))))
	}
	return b
}

// property is one MAPI property. Its value is not decoded yet: the code page
// can come after it. For a property with several values it is the first.
type property struct {
	id, kind uint16
	value    []byte
}

func (p property) u32() uint32 {
	if len(p.value) < 4 {
		return 0
	}
	return binary.LittleEndian.Uint32(p.value)
}

// fixedSize is the length of a value of a fixed-size type, or 0.
func fixedSize(kind uint16) uint32 {
	switch kind {
	case 0x0002, 0x000b: // short, boolean
		return 2
	case 0x0003, 0x0004, 0x000a: // integer, float, error
		return 4
	case 0x0005, 0x0006, 0x0007, 0x0014, 0x0040: // double, currency, times, int64
		return 8
	case 0x0048: // GUID
		return 16
	}
	return 0
}

// eachProperty calls fn for the properties in data, until data ends or stops
// making sense.
func eachProperty(data []byte, fn func(property)) {
	r := reader{buf: data}
	for count := r.u32(); count > 0 && len(r.buf) > 0; count-- {
		kind, id := r.u16(), r.u16()
		if id >= 0x8000 { // a named property carries its name
			r.take(16)
			if r.u32() == 0 {
				r.take(4)
			} else {
				r.padded(r.u32())
			}
		}
		multiple := kind&multiValue != 0
		p := property{id: id, kind: kind &^ multiValue}
		size := fixedSize(p.kind)
		variable := p.kind == typeString8 || p.kind == typeUnicode || p.kind == typeObject || p.kind == typeBinary
		if size == 0 && !variable {
			return // the length of an unknown type is unknown too
		}
		values := uint32(1)
		if multiple || variable {
			values = r.u32()
		}
		for i := uint32(0); i < values && !r.bad; i++ {
			n := size
			if variable {
				n = r.u32()
			}
			if v := r.padded(n); i == 0 {
				p.value = v
			}
		}
		if r.bad {
			return
		}
		fn(p)
	}
}

// stream is what a TNEF part holds, with text not decoded yet.
type stream struct {
	files []rawFile
	// oem is the code page of names and other text in the part.
	oem uint32
	// body and html are the message's text in the two forms it can have.
	body, html property
	// internet is the code page of html.
	internet uint32
	// richText reports a body in compressed RTF.
	richText bool
	// truncated reports that the part ends in the middle of an attribute.
	truncated bool
}

type rawFile struct {
	title                         []byte
	longName, name, mimeType, cid property
	attribute, object             []byte
	method                        uint32
}

// data is the file's contents, or nil if it is not an ordinary file.
func (f rawFile) data() []byte {
	if f.method > attachByValue {
		return nil
	}
	if len(f.attribute) > 0 {
		return f.attribute
	}
	return f.object
}

func parse(data []byte) (stream, error) {
	var s stream
	r := reader{buf: data}
	if r.u32() != signature {
		return s, errNotTNEF
	}
	r.take(headerLength - 4)
	for len(r.buf) > 0 {
		if len(r.buf) <= maxPadding && len(bytes.Trim(r.buf, "\x00\r\n")) == 0 {
			break
		}
		level, name := r.u8(), r.u16()
		r.take(2) // type
		value := r.take(r.u32())
		if r.bad {
			s.truncated = true
			break
		}
		r.take(min(2, uint32(min(len(r.buf), 2)))) // checksum
		s.add(level, name, value)
	}
	if s.truncated && len(s.files) == 0 && len(s.html.value) == 0 && len(s.body.value) == 0 {
		return s, errTruncated
	}
	return s, nil
}

func (s *stream) add(level byte, name uint16, value []byte) {
	if name == attrAttachRendData {
		s.files = append(s.files, rawFile{})
		return
	}
	if level != levelAttachment {
		switch name {
		case attrOEMCodepage:
			s.oem = property{value: value}.u32()
		case attrBody:
			if len(s.body.value) == 0 {
				s.body = property{kind: typeString8, value: value}
			}
		case attrMessageProps:
			eachProperty(value, s.messageProperty)
		}
		return
	}
	if len(s.files) == 0 {
		return
	}
	f := &s.files[len(s.files)-1]
	switch name {
	case attrAttachTitle:
		f.title = value
	case attrAttachData:
		f.attribute = value
	case attrAttachProps:
		eachProperty(value, f.property)
	}
}

func (s *stream) messageProperty(p property) {
	switch p.id {
	case propBody:
		s.body = p
	case propHTML:
		s.html = p
	case propRichText:
		s.richText = len(p.value) > 0
	case propInternetCodepage:
		s.internet = p.u32()
	case propMessageCodepage:
		if s.oem == 0 {
			s.oem = p.u32()
		}
	}
}

func (f *rawFile) property(p property) {
	switch p.id {
	case propAttachLongName:
		f.longName = p
	case propAttachFilename:
		f.name = p
	case propAttachMIMEType:
		f.mimeType = p
	case propAttachContentID:
		f.cid = p
	case propAttachMethod:
		f.method = p.u32()
	case propAttachData:
		if p.kind == typeBinary {
			f.object = p.value
		}
	}
}

// text decodes at most limit bytes of a string value.
func (p property) text(codepage uint32, limit int) string {
	b := p.value[:min(len(p.value), limit)]
	if p.kind == typeUnicode {
		units := make([]uint16, len(b)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(b[2*i:])
		}
		return strings.TrimRight(string(utf16.Decode(units)), "\x00")
	}
	return strings.TrimRight(decodeCodepage(b, codepage), "\x00")
}

// decodeCodepage converts text in a Windows code page to UTF-8. Text in a code
// page that is missing or unknown is read as UTF-8 if it is valid, and as
// Windows-1252, the usual one, if not.
func decodeCodepage(b []byte, codepage uint32) string {
	name := charsetName(codepage)
	if name == "" {
		if s := strings.ToValidUTF8(string(b), ""); len(s) == len(b) {
			return s
		}
		name = "windows-1252"
	}
	r, err := charset.Reader(name, strings.NewReader(string(b)))
	if err == nil {
		if out, err := io.ReadAll(r); err == nil {
			return strings.ToValidUTF8(string(out), "")
		}
	}
	return strings.ToValidUTF8(string(b), "")
}

func charsetName(codepage uint32) string {
	switch codepage {
	case 65001:
		return "utf-8"
	case 932:
		return "shift_jis"
	case 936:
		return "gbk"
	case 949:
		return "euc-kr"
	case 950:
		return "big5"
	case 10000:
		return "macintosh"
	case 20866:
		return "koi8-r"
	case 21866:
		return "koi8-u"
	case 50220, 50221, 50222:
		return "iso-2022-jp"
	case 51932:
		return "euc-jp"
	case 54936:
		return "gb18030"
	case 437, 850, 852, 855, 858, 860, 862, 863, 865, 866:
		return fmt.Sprintf("ibm%d", codepage)
	}
	switch {
	case codepage == 874 || codepage >= 1250 && codepage <= 1258:
		return fmt.Sprintf("windows-%d", codepage)
	case codepage >= 28591 && codepage <= 28606:
		return fmt.Sprintf("iso-8859-%d", codepage-28590)
	}
	return ""
}
