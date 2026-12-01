package contract

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
)

// Executable is the git binary Plumb runs, found once by discovery (§10.2) and revalidated at launch.
type Executable struct {
	Path    string
	Version Version
}

// Supported reports whether the binary meets MinimumSupported.
func (e Executable) Supported() bool { return e.Version.Compare(MinimumSupported) >= 0 }

// MeetsRecommended reports whether the binary meets Recommended.
func (e Executable) MeetsRecommended() bool { return e.Version.Compare(Recommended) >= 0 }

// Version is a git release number.
type Version struct {
	Major, Minor, Patch int
}

// MinimumSupported is the oldest git Plumb runs (`cat-file --batch-command`, §10.2).
var MinimumSupported = Version{Major: 2, Minor: 36}

// Recommended is the release from which GIT_NO_LAZY_FETCH is honoured across subprocesses (§10.2).
var Recommended = Version{Major: 2, Minor: 45}

// ParseVersion reads `git --version` output ("git version 2.40.1", "git version 2.39.5 (Apple Git-154)") or a bare
// version ("2.45.1.windows.1"). Anything after major.minor.patch is ignored; the patch may be missing.
func ParseVersion(s string) (Version, error) {
	text := strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(text, "git version "); ok {
		text = rest
	}
	if i := strings.IndexFunc(text, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' }); i >= 0 {
		text = text[:i]
	}
	var numbers []int
	for part := range strings.SplitSeq(text, ".") {
		if len(numbers) == 3 {
			break
		}
		digits := part[:len(part)-len(strings.TrimLeft(part, "0123456789"))]
		if digits == "" {
			break
		}
		n, err := strconv.Atoi(digits)
		if err != nil {
			return Version{}, fmt.Errorf("git version %q: %w", s, err)
		}
		numbers = append(numbers, n)
		if len(digits) != len(part) {
			break
		}
	}
	if len(numbers) < 2 {
		return Version{}, fmt.Errorf("git version %q: no major.minor number", s)
	}
	v := Version{Major: numbers[0], Minor: numbers[1]}
	if len(numbers) == 3 {
		v.Patch = numbers[2]
	}
	return v, nil
}

// Compare returns -1, 0 or +1 as v is older than, equal to or newer than w.
func (v Version) Compare(w Version) int {
	if c := cmp.Compare(v.Major, w.Major); c != 0 {
		return c
	}
	if c := cmp.Compare(v.Minor, w.Minor); c != 0 {
		return c
	}
	return cmp.Compare(v.Patch, w.Patch)
}

// String is "major.minor.patch".
func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }
