package ui

import (
	"bytes"
	"strings"
	"sync/atomic"

	"github.com/charmbracelet/x/ansi"
)

// Terminal caret. TideMail draws its own cursor block and Bubble Tea keeps the
// real terminal cursor hidden, parked wherever the last frame ended. Input
// methods (Mozc, fcitx, ibus) place their uncommitted text and candidate popup
// at that real cursor, so without help they show up in the bottom-left corner.
//
// Text fields mark the cell under their drawn cursor with caretMarker, a
// zero-width CSI sequence that layout code passes through untouched (as with
// the overlay hit markers). View strips it from the finished frame and records
// where it landed, and the stdout writer moves the hidden cursor there after
// each frame.

const caretMarker = "\x1b[7793z"

// caretCell is the screen cell of the latest frame's caret, stored as
// (row+1)<<32 | (col+1); zero means the frame has no caret.
var caretCell atomic.Uint64

// markCaret marks s as starting at the caret.
func markCaret(s string) string { return caretMarker + s }

// extractCaret strips caret markers from a full frame and records the screen
// cell of the last one for the stdout writer.
func extractCaret(view string) string {
	i := strings.LastIndex(view, caretMarker)
	if i < 0 {
		caretCell.Store(0)
		return view
	}
	before := view[:i]
	row := strings.Count(before, "\n")
	col := ansi.StringWidth(before[strings.LastIndexByte(before, '\n')+1:])
	caretCell.Store(uint64(row+1)<<32 | uint64(col+1))
	return strings.ReplaceAll(view, caretMarker, "")
}

// caretSuffix returns the sequence that moves the hidden cursor to the caret
// after frame p, or nil. Only full alt-screen frames qualify: Bubble Tea
// starts each one at the home position, so moving the cursor afterwards never
// shifts what it draws next. Other writes (entering or leaving the alt screen)
// are left alone.
func caretSuffix(p []byte) []byte {
	cell := caretCell.Load()
	if cell == 0 || !bytes.HasPrefix(p, []byte(ansi.CursorHomePosition)) {
		return nil
	}
	return []byte(ansi.CursorPosition(int(cell&0xffffffff), int(cell>>32)))
}
