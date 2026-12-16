package filter

import (
	"fmt"
	"slices"
	"strings"
)

// Prompt builds the instruction sent to an AI provider to turn an English filter
// description into a JSON rule matching this package's schema. The caller passes
// the account's folder names so the model can reuse a real folder for moves,
// while still allowing an explicitly requested new destination, the tags a rule
// may test for, and the IMAP tags it may add. An entry of targets without a Keyword
// is a tag the user is creating with this rule.
func Prompt(english string, folders []string, tags, targets []Tag) string {
	folderList := "(none)"
	if len(folders) > 0 {
		folderList = strings.Join(folders, ", ")
	}
	tagList := "(none)"
	if len(tags) > 0 {
		tagList = tagNames(tags)
	}
	var settable, created []Tag
	for _, t := range targets {
		if t.Keyword == "" {
			created = append(created, t)
		} else {
			settable = append(settable, t)
		}
	}
	namedTags, namedFolders := "", ""
	var existing, added []Tag
	for _, t := range ReferencedTags(english, slices.Concat(tags, created)) {
		if slices.Contains(created, t) {
			added = append(added, t)
		} else {
			existing = append(existing, t)
		}
	}
	if len(existing) > 0 {
		namedTags = "\nThe description names these tags; use these exact values: " + tagNames(existing)
	}
	if len(added) > 0 {
		namedTags += "\nThe description names these new tags, which only \"add_tag\" may use; use these exact values: " + tagNames(added)
	}
	if referenced := ReferencedFolders(english, folders); len(referenced) > 0 {
		namedFolders = "\nThe description names these existing folders; use these exact names as the move target: " + strings.Join(referenced, ", ")
	}
	return fmt.Sprintf(`You convert an email filter described in English into a JSON rule.

Return ONLY a JSON object (no prose, no code fences) with this exact shape:
{
  "match": "all" | "any",
  "conditions": [ { "field": <field>, "op": <op>, "value": <string> } ],
  "action": { "type": <action>, "target": <folder name for "move", tag name for "add_tag", otherwise omit> }
}

Allowed field: %s
Allowed op: %s
"has_attachment" is a boolean field: op must be "is_true" or "equals", and
value must be "true" or "false" ("is_true" with no value also means "true").
No other op works on "has_attachment" — e.g. for "no attachment", use
{"field": "has_attachment", "op": "is_true", "value": "false"}, not
"not_contains".
"tag" tests whether a message carries a tag: op must be "has" or "not_has", and
value must be exactly one of the existing tags. A word starting with # in the
description (#billing, or #"To Do" when the name has spaces) names a tag when it
matches an existing tag; otherwise read it as ordinary text, unless the
description asks to add it to mail (see "add_tag"). Never test for a tag that does
not exist.
Existing tags: %s%s
Allowed action.type: %s
Existing folders: %s%s
A word starting with ! in the description (!Receipts, or !"My Folder" when the
name has spaces) names a folder. If it matches an existing folder, use that
folder; otherwise it is the name of a new folder to create.
For action "move", use the destination folder named by the user exactly. The
target may be an existing folder or a new folder that TideMail will create when
the rule is saved.
Use action "add_tag" when the description asks to tag or label mail ("tag mail from
x@example.com with #servers"). The target is the tag's name without the #. It may be
one of the tags that can be added, or a new name, which TideMail creates when the
rule is saved. The tag being added is not a condition.
Tags that can be added: %s

Use "all" when every condition must hold, "any" when one is enough.
Keep values minimal (e.g. a domain like "substack.com", not a full address).

English description:
%s`, strings.Join(fieldNames(), ", "), strings.Join(operatorNames(), ", "), tagList, namedTags, strings.Join(actionNames(), ", "), folderList, namedFolders, tagNames(settable), english)
}
