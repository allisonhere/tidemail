package ui

import "testing"

func TestSpellLangIndex(t *testing.T) {
	for id, want := range map[string]int{"en": 0, "es": 1, "fr": 2, "": 0, "de": 0} {
		if got := spellLangIndex(id); got != want {
			t.Errorf("spellLangIndex(%q) = %d; want %d", id, got, want)
		}
	}
}

func TestSetEditorSpellLanguage(t *testing.T) {
	t.Cleanup(func() { setEditorSpell(false, "", nil) })

	setEditorSpell(true, "es", nil)
	if !editorSpell.Known("información") || editorSpell.Known("information") {
		t.Error("es should accept Spanish and reject English-only words")
	}
	setEditorSpell(true, "", nil)
	if !editorSpell.Known("information") || editorSpell.Known("información") {
		t.Error("an empty language should mean English")
	}
}

// French accepts elided words ("l'ami", "qu'il") whose remainder is a word,
// flags a typo after the prefix, and offers the correction with the prefix kept.
func TestSetEditorSpellFrench(t *testing.T) {
	t.Cleanup(func() { setEditorSpell(false, "", nil) })

	setEditorSpell(true, "fr", nil)
	for _, w := range []string{"bonjour", "l'ami", "qu'il", "jusqu'à", "aujourd'hui", "l'information"} {
		if !editorSpell.Known(w) {
			t.Errorf("fr should accept %q", w)
		}
	}
	spans := editorSpell.Check("J'ai vu l'ordinatuer hier")
	if len(spans) != 1 || spans[0].Word != "l'ordinatuer" {
		t.Fatalf("Check = %v; want only l'ordinatuer", spans)
	}
	if got := editorSpell.Suggest("l'ordinatuer", 3); len(got) == 0 || got[0] != "l'ordinateur" {
		t.Errorf("Suggest(l'ordinatuer) = %v; want l'ordinateur first", got)
	}
}
