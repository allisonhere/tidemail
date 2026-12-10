package db

import (
	"regexp"
	"strings"
)

// Tag search: "#tag" terms in a search match the tags TideMail shows on
// message rows, using the effective classification (plugin annotations with
// the user's corrections applied), so a search agrees with the tags on
// screen. Terms match by prefix, so "#git" already finds #github while
// typing; several tags must all match.

// Field operators: "from:", "to:", "cc:" and "subject:" limit a term to one
// header, as in "to:work@example.com". "to:" means anyone the message was
// addressed to, so it covers Cc as well; "cc:" is Cc alone. Operator names are
// case-insensitive; a value with spaces is quoted: from:"Jo Smith".
var searchFieldColumns = map[string][]string{
	"from":    {"from_addr"},
	"to":      {"to_addr", "cc_addr"},
	"cc":      {"cc_addr"},
	"subject": {"subject"},
}

// FieldTerm is one operator's value and the full-text columns it searches.
type FieldTerm struct {
	Columns []string
	Value   string
	// Prefix matches the value as a prefix, so a name matches while it is still
	// being typed. It is set only on the last term and never for something that
	// reads as a complete address: "to:work@example.com" must not also find
	// work@example.company.
	Prefix bool
}

// SearchTerms is a search split into full-text words, field operators and
// #tags.
type SearchTerms struct {
	Text   string
	Fields []FieldTerm
	Tags   []string
	// LastIsField reports that the search ends with an operator, so the free
	// words are complete and only that operator's value is still being typed.
	LastIsField bool
}

// completeAddress reports a value shaped like a whole address (name@host.tld).
func completeAddress(v string) bool {
	_, host, ok := strings.Cut(v, "@")
	return ok && strings.Contains(host, ".") && !strings.HasSuffix(host, ".")
}

// parseFieldOperator splits a "name:value" token into its columns and value;
// known reports whether the token starts with an operator at all. A quoted value
// loses its quotes. The value is empty while the user is still typing it.
func parseFieldOperator(token string) (columns []string, value string, known bool) {
	name, rest, found := strings.Cut(token, ":")
	if !found {
		return nil, "", false
	}
	columns, known = searchFieldColumns[strings.ToLower(name)]
	if !known {
		return nil, "", false
	}
	if strings.HasPrefix(rest, "\"") {
		rest = strings.TrimSuffix(strings.TrimPrefix(rest, "\""), "\"")
		rest = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(rest)
	}
	return columns, strings.TrimSpace(rest), true
}

// ParseSearch splits a search into free text, field operators and lowercase
// #tag names. A lone "#" or a tag with no usable characters is ignored, and so
// is an operator that has no value yet.
func ParseSearch(query string) SearchTerms {
	terms, words := parseSearch(query, searchInteractive)
	terms.Text = strings.Join(words, " ")
	return terms
}

// searchMode selects the search grammar. The interactive search matches the
// last thing typed as a prefix. The CLI grammar also keeps "double quoted"
// phrases as one word and reads a trailing * on a word or an operator value as
// a prefix; its exact form drops the implicit prefix on the last term.
type searchMode int

const (
	searchInteractive searchMode = iota
	searchCLI
	searchCLIExact
)

// parseSearch is ParseSearch in the given grammar; the free words are returned
// one per token instead of joined.
func parseSearch(query string, mode searchMode) (SearchTerms, []string) {
	var words []string
	var terms SearchTerms
	pattern := searchTokenPattern
	if mode != searchInteractive {
		pattern = cliSearchTokenPattern
	}
	tokens := pattern.FindAllString(query, -1)
	for i, f := range tokens {
		if !strings.HasPrefix(f, "#") {
			token, star := f, false
			if mode != searchInteractive {
				token, star = strings.CutSuffix(f, "*")
			}
			if columns, value, known := parseFieldOperator(token); known {
				if value == "" {
					continue // "to:" with nothing after it yet
				}
				last := i == len(tokens)-1
				prefix := star || (mode != searchCLIExact && last && !completeAddress(value))
				terms.Fields = append(terms.Fields, FieldTerm{Columns: columns, Value: value, Prefix: prefix})
				terms.LastIsField = last
				continue
			}
			words = append(words, f)
			continue
		}
		raw := strings.TrimLeft(f, "#")
		if strings.HasPrefix(raw, "\"") {
			tag := strings.TrimSuffix(strings.TrimPrefix(raw, "\""), "\"")
			tag = strings.ToLower(strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(tag))
			if tag != "" {
				terms.Tags = append(terms.Tags, tag)
			}
			continue
		}
		tag := strings.Map(func(r rune) rune {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-', r == '.', r == '$', r == '+':
				return r
			}
			return -1
		}, strings.ToLower(strings.TrimLeft(f, "#")))
		if tag != "" {
			terms.Tags = append(terms.Tags, tag)
		}
	}
	return terms, words
}

const (
	searchTagToken   = `#+"(?:[^"\\\n]|\\.)*(?:"|$)`
	searchFieldToken = `(?i:from|to|cc|subject):"(?:[^"\\\n]|\\.)*(?:"|$)`
)

var (
	searchTokenPattern = regexp.MustCompile(searchTagToken + `|` + searchFieldToken + `|\S+`)
	// cliSearchTokenPattern also keeps a double-quoted phrase as one token, and
	// lets a quoted phrase or operator value end in a prefix *.
	cliSearchTokenPattern = regexp.MustCompile(searchTagToken + `|` + searchFieldToken + `\*?|"(?:[^"\\\n]|\\.)*"\*?|\S+`)
)

// Attention tags as they appear on rows, with accepted spellings.
var attentionTagNames = []struct {
	names  []string
	key    string
	values []string // plugin values that count
	user   []string // correction values that count
}{
	{[]string{"reply", "needs_reply", "needs-reply", "needsreply"}, AttentionNeedsReply, NeedsReplyValues, []string{"true"}},
	{[]string{"urgent", "urgency"}, AttentionUrgency, UrgencyValues, []string{"high"}},
	{[]string{"important", "importance"}, AttentionImportance, ImportanceValues, []string{"high"}},
}

// tagPredicate is the SQL condition (on messages.id) for one #tag: any
// attention tag whose name starts with it, or an effective category that
// starts with it.
func tagPredicate(tag string) (string, []any) {
	var parts []string
	var args []any
	for _, a := range attentionTagNames {
		for _, name := range a.names {
			if strings.HasPrefix(name, tag) {
				expr, exprArgs := userAwareSignal(a.key, a.values, a.user)
				parts = append(parts, expr)
				args = append(args, exprArgs...)
				break
			}
		}
	}
	// Category: the user's correction wins; otherwise any plugin category.
	// "_" is a LIKE wildcard, so it is escaped.
	like := strings.NewReplacer(`\`, `\\`, `_`, `\_`, `%`, `\%`).Replace(tag) + "%"
	parts = append(parts, `(EXISTS (SELECT 1 FROM classification_overrides co
			WHERE co.message_id = messages.id AND co.key = 'category'
			AND co.value NOT IN ('plugin', 'none') AND co.value LIKE ? ESCAPE '\')
		OR (NOT EXISTS (SELECT 1 FROM classification_overrides co
				WHERE co.message_id = messages.id AND co.key = 'category' AND co.value != 'plugin')
			AND EXISTS (SELECT 1 FROM plugin_annotations pa
				WHERE pa.message_id = messages.id AND pa.key = 'category'
				AND lower(trim(pa.value)) LIKE ? ESCAPE '\')))`)
	args = append(args, like, like)
	parts = append(parts, `(EXISTS (SELECT 1 FROM json_each(messages.flags) mf
 JOIN mailboxes mtmb ON mtmb.id = messages.mailbox_id
 JOIN mail_tags mt ON mt.account_id = mtmb.account_id AND mt.keyword = mf.value COLLATE NOCASE
 WHERE lower(mt.keyword) LIKE ? ESCAPE '\' OR mt.name_search LIKE ? ESCAPE '\'))`)
	args = append(args, like, like)
	return "(" + strings.Join(parts, " OR ") + ")", args
}

// userAwareSignal is effectiveSignalExists, treating a stored "plugin"
// correction as no correction, as the effective classification does.
func userAwareSignal(key string, values, user []string) (string, []any) {
	pluginExpr, pluginArgs := signalExists(key, values)
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(user)), ",")
	args := []any{key}
	for _, v := range user {
		args = append(args, v)
	}
	args = append(args, key)
	args = append(args, pluginArgs...)
	return `(EXISTS (SELECT 1 FROM classification_overrides co
		WHERE co.message_id = messages.id AND co.key = ? AND co.value IN (` + placeholders + `))
		OR (NOT EXISTS (SELECT 1 FROM classification_overrides co
			WHERE co.message_id = messages.id AND co.key = ? AND co.value != 'plugin')
			AND ` + pluginExpr + `))`, args
}

// tagsWhere ANDs the predicates for every tag.
func tagsWhere(tags []string) (string, []any) {
	var parts []string
	var args []any
	for _, t := range tags {
		expr, exprArgs := tagPredicate(t)
		parts = append(parts, expr)
		args = append(args, exprArgs...)
	}
	return strings.Join(parts, " AND "), args
}

// TagCategories lists the category names in use, lowercase and sorted: those
// plugins have annotated and those the user chose, excluding "plugin" and "none",
// which are choices rather than categories.
func (db *DB) TagCategories() ([]string, error) {
	rows, err := db.Query(`SELECT v FROM (
		SELECT lower(trim(value)) AS v FROM plugin_annotations WHERE key = 'category'
		UNION
		SELECT lower(trim(value)) FROM classification_overrides WHERE key = 'category')
		WHERE v != '' AND v NOT IN ('plugin', 'none') ORDER BY v`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SearchTokenSpans returns the byte range [start, end) of every token of an
// interactive search, in the grammar ParseSearch reads: a #tag (quoted or not),
// a field operator with a quoted value, or any other run of non-space text.
func SearchTokenSpans(query string) [][]int {
	return searchTokenPattern.FindAllStringIndex(query, -1)
}
