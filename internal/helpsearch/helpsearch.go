// Package helpsearch finds help by what a person wants to do. It does not need
// the exact words: word order, endings, everyday synonyms and small typing
// errors are all fine. The other Tide apps carry the same package.
package helpsearch

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Topic is one line of help.
type Topic struct{ App, Section, Key, Text string }

// Words that say nothing about what someone is looking for.
var helpFiller = helpSet("a an the to of in on at for from my me i we you it its is are be am do does did doing how can could would should will what where when which who why want need get got with this that these those and or if please way help some any into onto there here about using use someone something")

// Each line holds words that people use for the same thing.
var helpSynonyms = func() map[string][]int {
	groups := map[string][]int{}
	for i, line := range strings.Split(strings.TrimSpace(`
attach attachment file document pdf upload
image picture photo screenshot
delete remove trash erase bin discard rid
write compose new create add make draft
find search look locate filter
reply answer respond
exit quit close leave dismiss
undo revert restore unarchive
complete done finish tick check reopen
later snooze postpone delay defer remind reminder
remind reminder notify notification alert alarm
event meeting appointment
schedule plan book time
invite invitation rsvp guest attendee
contact person people address recipient
task todo chore
folder mailbox directory inbox
label tag category
move reschedule transfer drag
color colour theme appearance dark light
setting preference option configure config setup
account login signin password
open view show see read display
star favorite favourite flag pin
spam junk phishing
block mute ban
email mail message letter
save download export
import load bring
sync refresh reload fetch update
shortcut key keyboard hotkey
link url web browser website
edit change modify rename
priority urgent important
repeat recurring recurrence every
copy clipboard yank
select mark choose pick
unread seen
print pdf
zoom bigger larger resize grow
hide collapse fold
private secure security encrypt encrypted
subscription unsubscribe newsletter
day today date
busy free available availability
company organization organisation business`), "\n") {
		for _, w := range strings.Fields(line) {
			w = helpStem(w)
			groups[w] = append(groups[w], i)
		}
	}
	return groups
}()

func helpSet(words string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(words) {
		set[w] = true
	}
	return set
}

// Pairs that mean one thing only together.
var helpJoin = strings.NewReplacer("'", "", "’", "", "how to do", "how", "want to do", "want", "to do", "todo", "to-do", "todo", "e-mail", "email", "sign in", "signin", "log in", "login", "set up", "setup")

func helpWords(s string) []string {
	return strings.FieldsFunc(helpJoin.Replace(strings.ToLower(s)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// helpStem cuts common endings, so "attachments", "attached" and "attach" agree.
func helpStem(w string) string {
	cut := func(end, with string, least int) bool {
		if base, ok := strings.CutSuffix(w, end); ok && len(base) >= least {
			w = base + with
			return true
		}
		return false
	}
	_ = cut("ies", "y", 2) || cut("ied", "y", 2) || !strings.HasSuffix(w, "ss") && cut("s", "", 3)
	_ = cut("ment", "", 4) || cut("ing", "", 3) || cut("ed", "", 3)
	if n := len(w); n > 3 && w[n-1] == w[n-2] && !strings.ContainsRune("sl", rune(w[n-1])) {
		w = w[:n-1] // tagging, tagg, tag
	}
	cut("e", "", 3)
	return w
}

// How well one typed word fits one word of help.
const (
	helpTypo     = 3
	helpInside   = 4
	helpSynonym  = 6
	helpSameStem = 8
	helpPrefix   = 8
	helpExact    = 10
)

func helpFit(q, word string) int {
	switch {
	case q == word:
		return helpExact
	case strings.HasPrefix(word, q):
		return helpPrefix
	}
	if utf8.RuneCountInString(q) < 2 {
		return 0
	}
	qs, ws := helpStem(q), helpStem(word)
	if qs == ws || len(qs) >= 4 && strings.HasPrefix(ws, qs) {
		return helpSameStem
	}
	for _, g := range helpSynonyms[qs] {
		if slices.Contains(helpSynonyms[ws], g) {
			return helpSynonym
		}
	}
	if len(q) >= 4 && strings.Contains(word, q) {
		return helpInside
	}
	// One slip in a short word, two in a long one. The end may still be missing.
	slips := 0
	if n := len(q); n >= 8 {
		slips = 2
	} else if n >= 4 {
		slips = 1
	}
	if slips > 0 && len(word) >= 4 && q[0] == word[0] && helpSlips(q, word) <= slips {
		return helpTypo
	}
	return 0
}

// helpSlips counts wrong, missing, extra and swapped letters between q and the
// closest beginning of word.
func helpSlips(q, word string) int {
	a, b := []rune(q), []rune(word)
	var before []int
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		next := make([]int, len(b)+1)
		next[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			next[j] = min(row[j]+1, next[j-1]+1, row[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				next[j] = min(next[j], before[j-2]+1)
			}
		}
		before, row = row, next
	}
	best := row[len(b)]
	for j := len(a) - 1; j < len(b); j++ {
		best = min(best, row[max(0, j)])
	}
	return best
}

// helpKeyName writes a key the way people may type it: "Control S" is ctrl+s.
// A single letter keeps its case, because a and A are different keys.
func helpKeyName(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) == 1 {
		return s
	}
	s = strings.NewReplacer("control", "ctrl", "escape", "esc", "return", "enter", "spacebar", "space", "option", "alt", " + ", "+", "-", "+").Replace(strings.ToLower(s))
	for _, mod := range []string{"ctrl", "alt", "shift"} {
		s = strings.ReplaceAll(s, mod+" ", mod+"+")
	}
	return s
}

var helpNamedKeys = helpSet("enter esc tab space backspace pgup pgdown")

func helpIsKey(query, key string) bool {
	want := helpKeyName(query)
	number, isF := strings.CutPrefix(want, "f")
	isF = isF && number != "" && strings.Trim(number, "0123456789") == ""
	if !isF && utf8.RuneCountInString(want) != 1 && !strings.Contains(want, "+") && !helpNamedKeys[want] {
		return false // a word, not a key
	}
	if want == helpKeyName(key) {
		return true
	}
	for _, part := range strings.FieldsFunc(strings.ReplaceAll(key, " or ", "  "), func(r rune) bool { return r == '/' || r == ',' || r == ' ' }) {
		if want == helpKeyName(part) {
			return true
		}
	}
	return false
}

// helpLength is what a line loses for being long: a short one is mostly about
// the match. Many lines say it first and explain after, so that part counts most.
func helpLength(text string) int {
	lead := len(text)
	for _, end := range []string{": ", "; ", ", ", ". ", " ("} {
		if i := strings.Index(text, end); i >= 0 {
			lead = min(lead, i)
		}
	}
	return min(40, lead/3) + min(12, len(text)/20)
}

// Find returns the topics for query, best first. all is false when no topic
// has every word, and the ones with the most words are returned instead.
func Find(topics []Topic, query string) (found []int, all bool) {
	var words []string
	typed := helpWords(query)
	for _, w := range typed {
		if !helpFiller[w] && !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		// Nothing to look for yet, as in "how do I". It may still be a key.
		for i, t := range topics {
			if helpIsKey(query, t.Key) {
				found = append(found, i)
			}
		}
		if len(found) == 0 && len(typed) > 0 {
			for i := range topics {
				found = append(found, i)
			}
		}
		return found, true
	}
	type result struct{ at, hits, score int }
	var results []result
	fits := make([][]int, len(topics)) // per topic and word: the best fit
	marks := make([][]int, len(topics))
	best := make([]int, len(words))
	for i, t := range topics {
		fits[i], marks[i] = make([]int, len(words)), make([]int, len(words))
		text, key, place := helpWords(t.Text), helpWords(t.Key), helpWords(t.Section)
		for n, q := range words {
			fit := func(w string) int {
				f := helpFit(q, w)
				if f < helpSameStem && slices.Contains(words, w) {
					return 0 // that word answers to itself
				}
				return f
			}
			try := func(fit, bonus int) {
				if fit > 0 && 4*fit+bonus > marks[i][n] {
					marks[i][n] = 4*fit + bonus
				}
				fits[i][n] = max(fits[i][n], fit)
			}
			for at, w := range text {
				try(fit(w), max(-12, 8-2*at))
			}
			for at, w := range key {
				try(fit(w), max(-12, 8-2*at))
			}
			for _, w := range place {
				// The heading says what the topic is about only in general.
				if fit := fit(w); fit >= helpSynonym {
					try(fit, 3-4*fit)
				}
			}
			for _, w := range helpWords(t.App) {
				if helpStem(q) == helpStem(w) { // "calendar", but not "email" for Mail
					try(helpSameStem, 3-4*helpSameStem)
				}
			}
			best[n] = max(best[n], fits[i][n])
		}
	}
	// A rare word says more than a common one: in "repeat event" it is repeat.
	weight := make([]int, len(words))
	for n := range words {
		count := 0
		for i := range topics {
			if fits[i][n] >= helpInside {
				count++
			}
		}
		weight[n] = 2
		if count <= 12 {
			weight[n] = 3
		}
	}
	most := 0
	for i, t := range topics {
		r := result{at: i}
		for n := range words {
			// A guess at a typing error counts only if the word is nowhere.
			if fits[i][n] == 0 || fits[i][n] == helpTypo && best[n] > helpTypo {
				continue
			}
			r.hits++
			r.score += marks[i][n] * weight[n] / 2
		}
		if helpIsKey(query, t.Key) {
			r.hits, r.score = len(words), r.score+1000
		} else if r.hits == 0 {
			continue
		}
		r.score -= helpLength(t.Text)
		most = max(most, r.hits)
		results = append(results, r)
	}
	results = slices.DeleteFunc(results, func(r result) bool { return r.hits < most })
	slices.SortStableFunc(results, func(a, b result) int { return b.score - a.score })
	for _, r := range results {
		found = append(found, r.at)
	}
	return found, most == len(words)
}

// Page is one heading of help with its lines.
type Page struct {
	Name   string
	Topics []Topic
}

// Pages is the help to show for query. A search puts everything it found on
// one page first, best match at the top, then the same lines under their own
// headings. It returns nil when nothing fits.
func Pages(topics []Topic, query string) []Page {
	found, all := Find(topics, query)
	if strings.TrimSpace(query) == "" || len(found) == len(topics) {
		return bySection(topics, nil)
	}
	if len(found) == 0 {
		return nil
	}
	best := Page{Name: "Best matches"}
	if !all {
		best.Name = "Closest matches"
	}
	kept := map[int]bool{}
	for _, at := range found {
		kept[at] = true
		t := topics[at]
		t.Text += "  · " + t.Section
		best.Topics = append(best.Topics, t)
	}
	rest := bySection(topics, kept)
	if len(rest) == 1 {
		return []Page{best} // it says it all already
	}
	return append([]Page{best}, rest...)
}

// bySection groups topics under their headings. A nil kept keeps them all.
func bySection(topics []Topic, kept map[int]bool) (out []Page) {
	for i, t := range topics {
		if kept != nil && !kept[i] {
			continue
		}
		if n := len(out); n == 0 || out[n-1].Name != t.Section {
			out = append(out, Page{Name: t.Section})
		}
		last := &out[len(out)-1]
		last.Topics = append(last.Topics, t)
	}
	return out
}
