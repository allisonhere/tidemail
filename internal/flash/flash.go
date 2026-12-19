// Package flash lights up the selected row for a moment when focus moves to
// another pane, so the eye finds it. The other Tide apps carry the same package.
package flash

import (
	"fmt"
	"math"
	"time"
)

// Steps is how many frames a flash lasts, Every apart.
const (
	Steps = 5
	Every = 50 * time.Millisecond
)

// Tick is the message that asks for the next frame.
type Tick int

// Flash counts down the frames. The zero value is at rest.
type Flash struct{ left, run int }

// On reports whether a flash is showing.
func (f Flash) On() bool { return f.left > 0 }

// Moved starts a flash when focus went from one pane to another. An empty
// name means that no pane has the keyboard, as while a dialog is open. When ok,
// send tick after Every.
func (f *Flash) Moved(was, now string) (tick Tick, ok bool) {
	if was == "" || now == "" || was == now {
		return 0, false
	}
	f.left = Steps
	f.run++
	return Tick(f.run), true
}

// Next draws the next frame. When ok, send t again after Every. Ticks of a
// flash that a newer one replaced are dropped.
func (f *Flash) Next(t Tick) (ok bool) {
	if int(t) != f.run || f.left == 0 {
		return false
	}
	f.left--
	return f.left > 0
}

// Colors returns the background and text color of a row during the flash: the
// accent color at first, then back to base. A row that already has the accent
// color flashes toward text instead. ok is false at rest, and for colors that
// are not #rrggbb.
func (f Flash) Colors(base, accent, text string) (bg, ink string, ok bool) {
	from, ok1 := rgb(base)
	to, ok2 := rgb(accent)
	other, ok3 := rgb(text)
	if f.left <= 0 || !ok1 || !ok2 || !ok3 {
		return "", "", false
	}
	near := 0.0
	for i := range from {
		near += math.Abs(from[i] - to[i])
	}
	if near < 120 {
		to = other
	}
	amount := 0.9 * float64(f.left) / Steps
	for i := range from {
		from[i] = math.Round(from[i]*(1-amount) + to[i]*amount)
	}
	ink = "#000000"
	if luminance(from) < 0.179 {
		ink = "#ffffff"
	}
	return fmt.Sprintf("#%02x%02x%02x", int(from[0]), int(from[1]), int(from[2])), ink, true
}

func rgb(hex string) (c [3]float64, ok bool) {
	var r, g, b uint8
	if len(hex) != 7 {
		return c, false
	}
	n, _ := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b)
	return [3]float64{float64(r), float64(g), float64(b)}, n == 3
}

func luminance(c [3]float64) float64 {
	linear := func(v float64) float64 {
		v /= 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c[0]) + 0.7152*linear(c[1]) + 0.0722*linear(c[2])
}
