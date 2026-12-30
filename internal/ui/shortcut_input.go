package ui

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"
)

// Terminals normally say nothing when Shift, Ctrl or Alt is pressed alone. Those
// with the kitty keyboard protocol will if asked, but then send every key in a
// form Bubble Tea doesn't read. KeyboardInput turns that back into the usual
// bytes and reports the lone keys as messages.
const (
	scKeysOn  = "\x1b[>31u\x1b[?u"
	scKeysOff = "\x1b[<u"
)

// scHeld says which layer's key is held down: 0 for none.
type scHeld struct{ layer int }

// scReportsHeld says the terminal agreed to report lone keys.
type scReportsHeld struct{}

// KeyboardInput wraps the terminal's input. It passes everything through
// untouched except while the shortcut editor is open.
type KeyboardInput struct {
	*os.File
	Send func(tea.Msg) // set before reading
	on   atomic.Bool
	part []byte // a sequence cut off by the end of a read
	mods int    // Shift 1, Alt 2, Ctrl 4
}

func (in *KeyboardInput) Read(p []byte) (int, error) {
	if !in.on.Load() && len(in.part) == 0 {
		return in.File.Read(p)
	}
	// The translation is never longer than what it came from, so leaving room
	// for the kept part is enough.
	n, err := in.File.Read(p[:len(p)-min(len(in.part), len(p)/2)])
	out := in.translate(p[:n])
	return copy(p, out), err
}

func (in *KeyboardInput) translate(b []byte) []byte {
	b = append(in.part, b...)
	in.part = nil
	var out []byte
	for i := 0; i < len(b); {
		if b[i] != 0x1b || i+1 >= len(b) || b[i+1] != '[' {
			out = append(out, b[i])
			i++
			continue
		}
		end := i + 2
		for end < len(b) && (b[end] < 0x40 || b[end] > 0x7e) {
			end++
		}
		if end == len(b) {
			if end-i < 64 {
				in.part = append(in.part, b[i:]...)
				return out
			}
			return append(out, b[i:]...)
		}
		seq := string(b[i+2 : end])
		out = append(out, in.sequence(seq, b[end], b[i:end+1])...)
		i = end + 1
	}
	return out
}

// sequence translates one "ESC [ body final" sequence.
func (in *KeyboardInput) sequence(body string, final byte, raw []byte) []byte {
	if final == 'u' && strings.HasPrefix(body, "?") {
		if flags, _ := strconv.Atoi(body[1:]); flags&8 != 0 {
			in.Send(scReportsHeld{})
		}
		return nil
	}
	if !strings.ContainsRune("u~ABCDEFHPQRS", rune(final)) || body != "" && (body[0] < '0' || body[0] > '9') {
		return raw
	}
	fields := strings.Split(body, ";")
	field := func(i, sub, missing int) int {
		if i < len(fields) {
			if parts := strings.Split(fields[i], ":"); sub < len(parts) {
				if n, err := strconv.Atoi(parts[sub]); err == nil {
					return n
				}
			}
		}
		return missing
	}
	code, mods, released := field(0, 0, 1), field(1, 0, 1)-1, field(1, 1, 1) == 3
	mods &= 7 // ignore Super and the locks
	if final == 'u' {
		if bit := map[int]int{57441: 1, 57447: 1, 57443: 2, 57449: 2, 57442: 4, 57448: 4}[code]; bit != 0 {
			in.hold(bit, !released)
			return nil
		}
	}
	if released {
		return nil
	}
	if final != 'u' {
		if final == '~' {
			if mods == 0 {
				return []byte("\x1b[" + strconv.Itoa(code) + "~")
			}
			return []byte("\x1b[" + strconv.Itoa(code) + ";" + strconv.Itoa(mods+1) + "~")
		}
		if mods == 0 {
			if final >= 'P' && final <= 'S' {
				return []byte{0x1b, 'O', final}
			}
			return []byte{0x1b, '[', final}
		}
		return []byte("\x1b[1;" + strconv.Itoa(mods+1) + string(rune(final)))
	}
	shift, alt, ctrl := mods&1 != 0, mods&2 != 0, mods&4 != 0
	var key []byte
	switch {
	case code == 9 && shift:
		return []byte("\x1b[Z")
	case code == 9 || code == 13 || code == 27 || code == 127:
		key = []byte{byte(code)}
	case code >= 57344 && code <= 63743 && field(2, 0, 0) == 0:
		return nil // media keys and the like
	case ctrl && (code >= 'a' && code <= 'z' || code == ' ' || code >= '[' && code <= '_'):
		key = []byte{byte(code) & 0x1f}
	case ctrl:
		return nil // the usual form has no way to say it
	case alt:
		if shift {
			code = field(0, 1, code)
		}
		key = utf8.AppendRune(nil, rune(code))
	default:
		for _, t := range strings.Split(strings.Join(fields[min(2, len(fields)):], ""), ":") {
			if n, err := strconv.Atoi(t); err == nil {
				key = utf8.AppendRune(key, rune(n))
			}
		}
		if len(key) == 0 {
			if shift {
				code = field(0, 1, code)
			}
			key = utf8.AppendRune(nil, rune(code))
		}
	}
	if alt {
		key = append([]byte{0x1b}, key...)
	}
	return key
}

func (in *KeyboardInput) hold(bit int, down bool) {
	if down {
		in.mods |= bit
	} else {
		in.mods &^= bit
	}
	layer := 0
	switch {
	case in.mods&4 != 0:
		layer = 2
	case in.mods&2 != 0:
		layer = 3
	case in.mods&1 != 0:
		layer = 1
	}
	in.Send(scHeld{layer})
}

// keyboardInput is the running program's input, or nil when it isn't wrapped.
var keyboardInput *KeyboardInput

// WrapKeyboard returns the input to give Bubble Tea, or nil to leave its own:
// on Windows, which reads keys another way, and when stdin is not a terminal.
func WrapKeyboard() *KeyboardInput {
	if runtime.GOOS == "windows" || !term.IsTerminal(int(os.Stdin.Fd())) {
		return nil
	}
	keyboardInput = &KeyboardInput{File: os.Stdin}
	return keyboardInput
}

// reportHeldKeys asks the terminal to say when Shift, Ctrl or Alt is down, or
// to go back to normal. One that can't ignores it.
func reportHeldKeys(on bool) tea.Cmd {
	in := keyboardInput
	if in == nil {
		return nil
	}
	return func() tea.Msg {
		if on {
			in.on.Store(true)
			_, _ = SerializedStdout().Write([]byte(scKeysOn))
			return nil
		}
		_, _ = SerializedStdout().Write([]byte(scKeysOff))
		// Keys already on their way still come in the long form.
		time.Sleep(300 * time.Millisecond)
		in.on.Store(false)
		return nil
	}
}
