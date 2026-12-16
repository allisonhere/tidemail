package filter

import (
	"fmt"
	"slices"
	"strings"

	"github.com/allisonhere/tidemail/internal/attention"
	"github.com/allisonhere/tidemail/internal/db"
	"github.com/allisonhere/tidemail/internal/mailtag"
)

// TagKind says where a tag comes from.
type TagKind int

const (
	// TagAttention is one of the built-in attention tags: reply, urgent, important.
	TagAttention TagKind = iota
	// TagCategory is a category from plugin annotations or the user's corrections.
	TagCategory
	// TagMail is an IMAP keyword tag, such as Thunderbird's Work or To Do.
	TagMail
)

// Tag is a tag a rule can test for. Keyword is set only for TagMail.
type Tag struct {
	Name    string
	Keyword string
	Kind    TagKind
}

// Attention tag names, as shown on message rows and accepted by search.
const (
	TagNameReply     = "reply"
	TagNameUrgent    = "urgent"
	TagNameImportant = "important"
)

// keywordIdentity is how an IMAP keyword appears in Message.Tags. Names and
// keywords share one list, so keywords carry a prefix no tag name can have: tag
// names reject control characters.
const keywordIdentity = "\x00kw:"

// tagOp reports whether op may be used on a tag condition before resolution.
// Besides has / not_has it tolerates the operators a model reaches for.
func tagOp(op string) bool {
	switch op {
	case OpHas, OpNotHas, OpEquals, OpContains, OpNotContains:
		return true
	}
	return false
}

// tagWanted reports whether a tag condition asks for the tag (true) or for
// its absence (false).
func tagWanted(op string) bool {
	return op != OpNotHas && op != OpNotContains
}

func tagSummary(c Condition) string {
	if tagWanted(c.Op) {
		return fmt.Sprintf("tagged %q", c.Value)
	}
	return fmt.Sprintf("not tagged %q", c.Value)
}

// UsesTags reports whether any condition tests a tag, so callers load tags only
// when a rule needs them.
func (r Rule) UsesTags() bool {
	for _, c := range r.Conditions {
		if c.Field == FieldTag {
			return true
		}
	}
	return false
}

// WaitsForPluginTags reports whether the rule asks for the absence of a tag a
// plugin can set (anything but an IMAP keyword tag). Such a rule is true of
// mail no plugin has looked at yet, so it must not act on a new arrival before
// the plugins have had their turn.
func (r Rule) WaitsForPluginTags() bool {
	for _, c := range r.Conditions {
		if c.Field == FieldTag && !tagWanted(c.Op) && strings.TrimSpace(c.Key) == "" {
			return true
		}
	}
	return false
}

// matchesTag tests a tag condition against Message.Tags. With a Key it matches
// that IMAP keyword exactly; otherwise it matches the tag name exactly, and
// never a prefix of it: a rule that moves or deletes mail must not widen from
// "git" to "github".
func (c Condition) matchesTag(m db.Message) bool {
	identity := strings.ToLower(strings.TrimSpace(c.Value))
	if key := strings.ToLower(strings.TrimSpace(c.Key)); key != "" {
		identity = keywordIdentity + key
	}
	return slices.Contains(m.Tags, identity) == tagWanted(c.Op)
}

// FindTag resolves ref to one of known by name or keyword, ignoring case.
// With prefix, a ref that matches no name exactly may match the start of
// exactly one name, for tags typed by hand.
func FindTag(known []Tag, ref string, prefix bool) (Tag, error) {
	ref = strings.ToLower(strings.TrimSpace(ref))
	if ref == "" {
		return Tag{}, fmt.Errorf("empty tag name")
	}
	for _, t := range known {
		if strings.ToLower(t.Name) == ref || (t.Keyword != "" && strings.ToLower(t.Keyword) == ref) {
			return t, nil
		}
	}
	if prefix {
		var found []Tag
		for _, t := range known {
			if strings.HasPrefix(strings.ToLower(t.Name), ref) {
				found = append(found, t)
			}
		}
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			return Tag{}, fmt.Errorf("tag %q is ambiguous", ref)
		}
	}
	return Tag{}, fmt.Errorf("unknown tag %q (known tags: %s)", ref, tagNames(known))
}

func tagNames(known []Tag) string {
	if len(known) == 0 {
		return "none"
	}
	names := make([]string, len(known))
	for i, t := range known {
		names[i] = t.Name
	}
	return strings.Join(names, ", ")
}

// ReferencedTags returns the known tags a description names with #tag or
// #"quoted tag", in order of first mention. Words that name no known tag are
// left for the model to read as plain text.
func ReferencedTags(english string, known []Tag) []Tag {
	var out []Tag
	for _, ref := range db.ParseSearch(english).Tags {
		t, err := FindTag(known, ref, true)
		if err != nil || slices.Contains(out, t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// ResolveTags checks every tag condition of r against known and rewrites it to
// the canonical form: op has / not_has, Value the tag's current name, and Key
// the IMAP keyword for keyword tags. A tag that does not exist is an error: a
// rule does not create tags.
func ResolveTags(r *Rule, known []Tag) error {
	for i := range r.Conditions {
		c := &r.Conditions[i]
		if c.Field != FieldTag {
			continue
		}
		if !tagOp(c.Op) {
			return fmt.Errorf("tag only accepts op %q or %q", OpHas, OpNotHas)
		}
		ref := c.Value
		if c.Key != "" {
			ref = c.Key
		}
		t, err := FindTag(known, ref, false)
		if err != nil {
			return err
		}
		if tagWanted(c.Op) {
			c.Op = OpHas
		} else {
			c.Op = OpNotHas
		}
		c.Value, c.Key = t.Name, ""
		if t.Kind == TagMail {
			c.Key = t.Keyword
		}
	}
	return nil
}

// cleanTagName drops the # and quotes a tag may be written with.
func cleanTagName(name string) string {
	name = strings.TrimSpace(name)
	if rest, ok := strings.CutPrefix(name, "#"); ok {
		name = strings.Trim(rest, `"`)
	}
	return strings.TrimSpace(name)
}

// ResolveActionTag points an add-tag action at one of targets, the IMAP tags a
// rule can set. A name that matches none is a new tag, left without a Key until
// the rule is saved. Only whole names match, so a rule never sets a tag other than
// the one it names.
func ResolveActionTag(r *Rule, targets []Tag) error {
	if r.Action.Type != ActionTag {
		return nil
	}
	ref := cleanTagName(r.Action.Target)
	if r.Action.Key != "" {
		ref = r.Action.Key
	}
	if t, err := FindTag(targets, ref, false); err == nil {
		r.Action.Target, r.Action.Key = t.Name, t.Keyword
		return nil
	}
	r.Action.Target, r.Action.Key = cleanTagName(r.Action.Target), ""
	return mailtag.ValidateName(r.Action.Target)
}

// WithAddedTag returns m as it will be once action has tagged it, so the rules
// after it can test for the tag.
func WithAddedTag(m db.Message, action Action) db.Message {
	m.Tags = append(slices.Clone(m.Tags), keywordIdentity+strings.ToLower(action.Key), strings.ToLower(action.Target))
	return m
}

// LoadTags fills msgs[i].Tags for rule matching: the attention tags and the
// category that apply after the user's corrections, every IMAP keyword tag by
// keyword (prefixed) and by its local name. All of them are lowercase. accountID
// names the account whose tag names apply.
func LoadTags(database *db.DB, accountID int64, msgs []db.Message) error {
	if len(msgs) == 0 {
		return nil
	}
	ids := make([]int64, len(msgs))
	for i, m := range msgs {
		ids[i] = m.ID
	}
	annotations, err := database.ListPluginAnnotationsForMessages(ids)
	if err != nil {
		return err
	}
	overrides, err := database.GetClassificationOverridesForMessages(ids)
	if err != nil {
		return err
	}
	definitions, err := database.ListMailTags()
	if err != nil {
		return err
	}
	names := map[string]string{}
	for _, d := range definitions {
		if d.AccountID == accountID {
			names[strings.ToLower(d.Keyword)] = d.Name
		}
	}
	for i := range msgs {
		eff := attention.FromDB(annotations[msgs[i].ID], overrides[msgs[i].ID])
		var tags []string
		if eff.NeedsReply {
			tags = append(tags, TagNameReply)
		}
		if eff.Urgent {
			tags = append(tags, TagNameUrgent)
		}
		if eff.Important {
			tags = append(tags, TagNameImportant)
		}
		if eff.Category != "" {
			tags = append(tags, strings.ToLower(eff.Category))
		}
		for _, keyword := range mailtag.Keywords(msgs[i].Flags) {
			lower := strings.ToLower(keyword)
			name, ok := names[lower]
			if !ok {
				name = mailtag.Default(accountID, keyword).Name
			}
			tags = append(tags, keywordIdentity+lower, strings.ToLower(name))
		}
		msgs[i].Tags = tags
	}
	return nil
}
