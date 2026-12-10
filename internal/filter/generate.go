package filter

import (
	"fmt"
	"strings"
)

// Prompt builds the instruction sent to an AI provider to turn an English filter
// description into a JSON rule matching this package's schema. The caller passes
// the account's folder names so the model can reuse a real folder for moves,
// while still allowing an explicitly requested new destination, and the tags a
// rule may test for.
func Prompt(english string, folders []string, tags []Tag) string {
	folderList := "(none)"
	if len(folders) > 0 {
		folderList = strings.Join(folders, ", ")
	}
	tagList := "(none)"
	if len(tags) > 0 {
		tagList = tagNames(tags)
	}
	namedTags, namedFolders := "", ""
	if referenced := ReferencedTags(english, tags); len(referenced) > 0 {
		namedTags = "\nThe description names these tags; use these exact values: " + tagNames(referenced)
	}
	if referenced := ReferencedFolders(english, folders); len(referenced) > 0 {
		namedFolders = "\nThe description names these existing folders; use these exact names as the move target: " + strings.Join(referenced, ", ")
	}
	return fmt.Sprintf(`You convert an email filter described in English into a JSON rule.

Return ONLY a JSON object (no prose, no code fences) with this exact shape:
{
  "match": "all" | "any",
  "conditions": [ { "field": <field>, "op": <op>, "value": <string> } ],
  "action": { "type": <action>, "target": <folder name, only for "move"> }
}

Allowed field: from, to, cc, subject, body, has_attachment, tag
Allowed op: contains, not_contains, equals, starts_with, ends_with, is_true, has, not_has
"has_attachment" is a boolean field: op must be "is_true" or "equals", and
value must be "true" or "false" ("is_true" with no value also means "true").
No other op works on "has_attachment" — e.g. for "no attachment", use
{"field": "has_attachment", "op": "is_true", "value": "false"}, not
"not_contains".
"tag" tests whether a message carries a tag: op must be "has" or "not_has", and
value must be exactly one of the existing tags. A word starting with # in the
description (#billing, or #"To Do" when the name has spaces) names a tag when it
matches an existing tag; otherwise read it as ordinary text. Never invent a tag.
Existing tags: %s%s
Allowed action.type: move, mark_read, archive, delete, spam
Existing folders: %s%s
A word starting with ! in the description (!Receipts, or !"My Folder" when the
name has spaces) names a folder. If it matches an existing folder, use that
folder; otherwise it is the name of a new folder to create.
For action "move", use the destination folder named by the user exactly. The
target may be an existing folder or a new folder that TideMail will create when
the rule is saved.

Use "all" when every condition must hold, "any" when one is enough.
Keep values minimal (e.g. a domain like "substack.com", not a full address).

English description:
%s`, tagList, namedTags, folderList, namedFolders, english)
}
