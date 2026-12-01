package reader

import (
	"strconv"
	"strings"
	"unicode"
)

// slugify is the GitHub heading slugger (APP_DESIGN §10.3): lower case, every character except letters, digits,
// spaces, '-' and '_' removed, spaces turned into '-'.
func slugify(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// slugger hands out document-unique slugs: the second "setup" is "setup-1", the third "setup-2".
type slugger struct{ seen map[string]int }

func newSlugger() *slugger { return &slugger{seen: map[string]int{}} }

func (s *slugger) next(text string) string {
	base := slugify(text)
	n, dup := s.seen[base]
	s.seen[base] = n + 1
	if !dup {
		return base
	}
	slug := base + "-" + strconv.Itoa(n)
	for {
		if _, taken := s.seen[slug]; !taken {
			s.seen[slug] = 1
			return slug
		}
		n++
		slug = base + "-" + strconv.Itoa(n)
	}
}
