package mailtag

import (
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Definition maps an IMAP keyword to a local name and color. The keyword is
// immutable; names and colors are not transmitted by IMAP.
type Definition struct {
	AccountID int64
	Keyword   string
	Name      string
	Color     string
	// Uses counts how often the user has put the tag on mail, fading over time,
	// and LastUsed is when that last happened (Unix seconds, 0 for never). They
	// order the quick tag list. See Used.
	Uses     float64
	LastUsed int64
}

// useHalfLife is how long it takes for past use of a tag to count half as much.
const useHalfLife = 30 * 24 * 60 * 60

// UsesAt is Uses as it stands at now.
func (d Definition) UsesAt(now int64) float64 {
	return d.Uses * math.Exp2(-float64(max(0, now-d.LastUsed))/useHalfLife)
}

// Used returns d after one more use at now.
func (d Definition) Used(now int64) Definition {
	d.Uses, d.LastUsed = d.UsesAt(now)+1, now
	return d
}

// ValidateKeyword accepts IMAP flag-keywords, excluding protocol status flags.
func ValidateKeyword(keyword string) error {
	if keyword == "" {
		return fmt.Errorf("enter an IMAP keyword")
	}
	for _, b := range []byte(keyword) {
		if b <= 32 || b >= 127 || strings.ContainsRune("(){%*\"\\]", rune(b)) {
			return fmt.Errorf("keyword must be an ASCII IMAP atom without spaces or special characters")
		}
	}
	if IsStatus(keyword) {
		return fmt.Errorf("%s is a mail status keyword, not a tag", keyword)
	}
	return nil
}

// statusKeywords are set by servers and clients to describe a message rather
// than to tag it, so they are never shown or offered as tags.
var statusKeywords = []string{
	"junk", "nonjunk", "notjunk", "$junk", "$notjunk", "$forwarded", "$mdnsent", "$phishing",
	"$seen", "$deleted", "$answered", "$draft", "$flagged",
	"$hasattachment", "$hasnoattachment", "$submitpending", "$submitted",
}

// IsStatus reports whether keyword is a mail status keyword, not a tag.
func IsStatus(keyword string) bool {
	return slices.Contains(statusKeywords, strings.ToLower(keyword))
}

// StatusKeywords returns the lowercase status keywords.
func StatusKeywords() []string { return slices.Clone(statusKeywords) }

func Keywords(flags []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, flag := range flags {
		key := strings.ToLower(flag)
		if ValidateKeyword(flag) == nil && !seen[key] {
			out = append(out, flag)
			seen[key] = true
		}
	}
	return out
}

func Has(flags []string, keyword string) bool {
	for _, f := range flags {
		if strings.EqualFold(f, keyword) {
			return true
		}
	}
	return false
}

func Default(accountID int64, keyword string) Definition {
	d := Definition{AccountID: accountID, Keyword: keyword, Name: keyword}
	switch strings.ToLower(keyword) {
	case "$label1":
		d.Name, d.Color = "Important", "#ff0000"
	case "$label2":
		d.Name, d.Color = "Work", "#ff9900"
	case "$label3":
		d.Name, d.Color = "Personal", "#009900"
	case "$label4":
		d.Name, d.Color = "To Do", "#3333ff"
	case "$label5":
		d.Name, d.Color = "Later", "#993399"
	}
	return d
}

// Defaults are the five tags Thunderbird ships with, as tags of an account.
func Defaults(accountID int64) []Definition {
	out := make([]Definition, 5)
	for i := range out {
		out[i] = Default(accountID, fmt.Sprintf("$label%d", i+1))
	}
	return out
}

// KeywordFor makes an IMAP keyword for a new tag called name, avoiding those
// taken reports as used. Characters a keyword cannot hold become underscores; a
// name with letters outside ASCII also gets a short hash, since otherwise
// different names would end up with the same keyword.
func KeywordFor(name string, taken func(keyword string) bool) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	ascii := true
	for _, r := range name {
		if r > 126 {
			ascii = false
		}
		if r <= 32 || r > 126 || strings.ContainsRune("(){%*\"\\]", r) {
			r = '_'
		}
		b.WriteRune(r)
	}
	keyword := b.String()
	if !ascii {
		h := fnv.New32a()
		h.Write([]byte(name)) //nolint:errcheck // never fails
		keyword = fmt.Sprintf("%s_%08x", strings.Trim(keyword, "_"), h.Sum32())
	}
	if ValidateKeyword(keyword) != nil { // empty, or a mail status keyword
		keyword = "tag_" + keyword
	}
	base := keyword
	for i := 2; taken(keyword); i++ {
		keyword = fmt.Sprintf("%s_%d", base, i)
	}
	return keyword
}

func ValidateName(name string) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 80 || !utf8.ValidString(name) {
		return fmt.Errorf("tag name must contain 1 to 80 characters")
	}
	for _, r := range name {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return fmt.Errorf("tag name cannot contain control characters")
		}
	}
	return nil
}
