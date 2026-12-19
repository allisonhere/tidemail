package flash

import "testing"

func TestFlashRunsOnceAndSettles(t *testing.T) {
	var f Flash
	for _, move := range [][2]string{{"list", "list"}, {"", "list"}, {"list", ""}} {
		if _, ok := f.Moved(move[0], move[1]); ok || f.On() {
			t.Errorf("%v must not flash", move)
		}
	}
	old, _ := f.Moved("list", "reader")
	tick, ok := f.Moved("reader", "list")
	if !ok || !f.On() {
		t.Fatal("moving focus must flash")
	}
	if f.Next(old) {
		t.Error("the flash that was replaced still runs")
	}
	seen := map[string]bool{}
	for i := 0; f.On(); i++ {
		if i > Steps {
			t.Fatal("the flash does not end")
		}
		bg, _, ok := f.Colors("#222233", "#89b4fa", "#ffffff")
		if !ok {
			t.Fatal("no color during the flash")
		}
		seen[bg] = true
		f.Next(tick)
	}
	if len(seen) != Steps {
		t.Errorf("%d colors, want %d", len(seen), Steps)
	}
	if _, _, ok := f.Colors("#222233", "#89b4fa", "#ffffff"); ok {
		t.Error("a color is left after the flash")
	}
}

func TestFlashShowsAndReads(t *testing.T) {
	f := Flash{left: Steps}
	for _, c := range [][3]string{{"#222233", "#89b4fa", "#ffffff"}, {"#eeeeee", "#1e66f5", "#111111"}, {"#89b4fa", "#89b4fa", "#11111b"}} {
		bg, ink, ok := f.Colors(c[0], c[1], c[2])
		if !ok || bg == c[0] {
			t.Fatalf("%v does not flash", c)
		}
		b, _ := rgb(bg)
		i, _ := rgb(ink)
		hi, lo := max(luminance(b), luminance(i)), min(luminance(b), luminance(i))
		if (hi+.05)/(lo+.05) < 4.5 {
			t.Errorf("%s on %s is hard to read", ink, bg)
		}
	}
	if _, _, ok := f.Colors("4", "#89b4fa", "#ffffff"); ok {
		t.Error("terminal palette colors cannot be mixed")
	}
}
