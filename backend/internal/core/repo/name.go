package repo

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxDisplayNameLength is the most characters a repository's display name may have (repos.update).
const MaxDisplayNameLength = 100

// Why a display name is refused; the app words each for the person.
var (
	ErrDisplayNameEmpty   = errors.New("repo: a repository's name can't be empty")
	ErrDisplayNameTooLong = errors.New("repo: a repository's name is too long")
)

// CleanDisplayName is the name as it is stored: surrounding spaces trimmed and runs of whitespace (newlines, tabs)
// folded to one space. It refuses an empty name and one longer than MaxDisplayNameLength characters.
func CleanDisplayName(name string) (string, error) {
	clean := strings.Join(strings.FieldsFunc(name, unicode.IsSpace), " ")
	switch {
	case clean == "":
		return "", ErrDisplayNameEmpty
	case utf8.RuneCountInString(clean) > MaxDisplayNameLength:
		return "", ErrDisplayNameTooLong
	}
	return clean, nil
}
