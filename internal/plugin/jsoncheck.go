package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// MaxScreenDepth is the deepest JSON nesting a screen response may have.
const MaxScreenDepth = 32

// checkJSON rejects JSON that a strict decoder would quietly accept but that
// a plugin has no business sending: invalid UTF-8, nesting deeper than
// MaxScreenDepth, and an object that repeats a key (compared case-insensitively,
// because encoding/json matches field names that way). Errors describe the
// problem and never repeat plugin-supplied text.
func checkJSON(raw []byte) error {
	if !utf8.Valid(raw) {
		return errors.New("response is not valid UTF-8")
	}
	type frame struct {
		object    bool
		expectKey bool
		keys      map[string]struct{}
	}
	var stack []frame
	// valueDone records that a complete value ended inside the top container.
	valueDone := func() {
		if n := len(stack); n > 0 && stack[n-1].object {
			stack[n-1].expectKey = true
		}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return errors.New("response is not valid JSON")
		}
		switch t := tok.(type) {
		case json.Delim:
			switch t {
			case '{', '[':
				if len(stack) >= MaxScreenDepth {
					return fmt.Errorf("response is nested deeper than %d levels", MaxScreenDepth)
				}
				f := frame{object: t == '{', expectKey: t == '{'}
				if f.object {
					f.keys = map[string]struct{}{}
				}
				stack = append(stack, f)
			default:
				stack = stack[:len(stack)-1]
				valueDone()
			}
		case string:
			if n := len(stack); n > 0 && stack[n-1].object && stack[n-1].expectKey {
				key := strings.ToLower(t)
				if _, dup := stack[n-1].keys[key]; dup {
					return errors.New("response repeats a JSON key")
				}
				stack[n-1].keys[key] = struct{}{}
				stack[n-1].expectKey = false
				continue
			}
			valueDone()
		default:
			valueDone()
		}
	}
}
