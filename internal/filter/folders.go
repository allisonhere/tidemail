package filter

import (
	"regexp"
	"slices"
	"strings"
)

// folderToken matches a !folder reference: !name, or !"quoted name" when the
// folder name has spaces. A quote that is never closed runs to the end.
var folderToken = regexp.MustCompile(`!"(?:[^"\\\n]|\\.)*(?:"|$)|\S+`)

// FolderRefs returns the folder names a description writes as !folder or
// !"quoted folder", in order, without the marker. Punctuation that ends a
// sentence after a bare name is not part of the name.
func FolderRefs(english string) []string {
	var refs []string
	for _, token := range folderToken.FindAllString(english, -1) {
		rest, ok := strings.CutPrefix(token, "!")
		if !ok {
			continue
		}
		if quoted, isQuoted := strings.CutPrefix(rest, `"`); isQuoted {
			quoted = strings.TrimSuffix(quoted, `"`)
			rest = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(quoted)
		} else {
			rest = strings.TrimRight(rest, ".,;:!?)")
		}
		if rest = strings.TrimSpace(rest); rest != "" {
			refs = append(refs, rest)
		}
	}
	return refs
}

// ReferencedFolders resolves the !folder references of a description against
// the existing folders: an exact name, ignoring case, or else the one folder
// whose name starts with it. A reference that matches nothing is a folder the
// rule will create, so it is left to the model as written.
func ReferencedFolders(english string, folders []string) []string {
	var out []string
	for _, ref := range FolderRefs(english) {
		if name, ok := findFolder(folders, ref); ok && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

func findFolder(folders []string, ref string) (string, bool) {
	lower := strings.ToLower(ref)
	for _, f := range folders {
		if strings.ToLower(f) == lower {
			return f, true
		}
	}
	found := ""
	for _, f := range folders {
		if strings.HasPrefix(strings.ToLower(f), lower) {
			if found != "" {
				return "", false // ambiguous
			}
			found = f
		}
	}
	return found, found != ""
}
