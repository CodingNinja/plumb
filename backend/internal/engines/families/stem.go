package families

import (
	"path"
	"regexp"
	"strings"
)

// versionWords are the file-name tokens that mark a version, not a topic.
var versionWords = map[string]bool{
	"new": true, "old": true, "final": true, "latest": true, "updated": true, "revised": true,
	"draft": true, "wip": true, "copy": true, "backup": true,
}

var (
	isoDate   = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	copyIndex = regexp.MustCompile(`\(\d+\)`)
	versionNo = regexp.MustCompile(`^v\d+$`)
	compact   = regexp.MustCompile(`^\d{8}$`)
)

// Stem is the family stem of a repository path: the base name without its extension, lower-cased, with the version
// markers dropped, and the remaining words joined by "-" ("docs/Architecture-final-v2.md" is "architecture"). "-",
// "_", "." and spaces separate words. It is "" when nothing is left ("draft.md"): such a document is in no family.
func Stem(p string) string {
	base := path.Base(p)
	base = strings.TrimSuffix(base, path.Ext(base))
	base = strings.ToLower(base)
	base = isoDate.ReplaceAllString(base, " ")
	base = copyIndex.ReplaceAllString(base, " ")
	words := strings.FieldsFunc(base, func(r rune) bool { return r == '-' || r == '_' || r == '.' || r == ' ' })
	kept := words[:0]
	for _, w := range words {
		if versionWords[w] || versionNo.MatchString(w) || compact.MatchString(w) {
			continue
		}
		kept = append(kept, w)
	}
	return strings.Join(kept, "-")
}

// Dir is the directory of a repository path ("" for the repository root).
func Dir(p string) string {
	d := path.Dir(p)
	if d == "." {
		return ""
	}
	return d
}
