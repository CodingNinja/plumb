package lineage

import (
	"path"
	"regexp"
	"strings"
)

var (
	isoDate   = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	parenNum  = regexp.MustCompile(`\(\d+\)`)
	separator = regexp.MustCompile(`[-_. ]+`)
	verToken  = regexp.MustCompile(`^(?:v\d+|\d{8})$`)
)

var versionWords = map[string]bool{
	"new": true, "old": true, "final": true, "latest": true, "updated": true,
	"revised": true, "draft": true, "wip": true, "copy": true, "backup": true,
}

// stemOf returns the case-folded directory and the stem of p: the base name
// without extension, with every version token (§10.5 version-family list)
// dropped and the remaining words joined by "-".
func stemOf(p string) (dir, stem string) {
	dir = strings.ToLower(path.Dir(p))
	base := strings.ToLower(path.Base(p))
	base = strings.TrimSuffix(base, path.Ext(base))
	base = isoDate.ReplaceAllString(base, " ")
	base = parenNum.ReplaceAllString(base, " ")
	var kept []string
	for _, tok := range separator.Split(base, -1) {
		if tok == "" || versionWords[tok] || verToken.MatchString(tok) {
			continue
		}
		kept = append(kept, tok)
	}
	return dir, strings.Join(kept, "-")
}

// rawBase is the lower-cased base name without extension.
func rawBase(p string) string {
	base := strings.ToLower(path.Base(p))
	return strings.TrimSuffix(base, path.Ext(base))
}

// sameStemFamily: same directory and one side is the bare stem of the other
// (its raw base name equals the other's stem, so only version tokens were
// added). Two siblings such as arch-v2 and arch-v3 do not pair.
func sameStemFamily(a, d *entry) bool {
	if a.stem == "" || a.stem != d.stem || a.dir != d.dir {
		return false
	}
	ra, rd := rawBase(a.path), rawBase(d.path)
	return ra != rd && (ra == a.stem || rd == d.stem)
}
