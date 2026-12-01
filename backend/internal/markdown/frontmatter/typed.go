package frontmatter

import (
	"strconv"
	"strings"

	"plumb.app/backend/internal/markdown/doc"
)

// Date is a calendar date read from front matter (no clock, no time zone).
type Date struct {
	Year, Month, Day int
	// Raw is the value as written.
	Raw string
}

// Typed holds the recognised keys (APP_DESIGN §10.3), decoded. Absent keys are
// zero. Key matching ignores case; the first of type, kind, category wins.
type Typed struct {
	Title          string
	Status         string
	Type           string
	Tags           []string
	Supersedes     []string
	SupersededBy   []string
	LastVerified   *Date
	VerifiedCommit string
	Owner          string
	CreatedBy      string
	Decision       string
	Date           *Date
}

func decodeTyped(fields []doc.Field) Typed {
	var t Typed
	seen := map[string]bool{}
	for i := range fields {
		f := &fields[i]
		k := strings.ToLower(f.Key)
		switch k {
		case "type", "kind", "category":
			if t.Type != "" || seen["type"] {
				continue
			}
			if s := scalar(&f.Value); s != "" {
				t.Type = s
				seen["type"] = true
			}
			continue
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		switch k {
		case "title":
			t.Title = scalar(&f.Value)
		case "status":
			t.Status = scalar(&f.Value)
		case "tags":
			t.Tags = stringList(&f.Value, true)
		case "supersedes":
			t.Supersedes = stringList(&f.Value, false)
		case "superseded_by":
			t.SupersededBy = stringList(&f.Value, false)
		case "last_verified":
			t.LastVerified = parseDate(&f.Value)
		case "verified_commit":
			t.VerifiedCommit = scalar(&f.Value)
		case "owner":
			t.Owner = scalar(&f.Value)
		case "created_by":
			t.CreatedBy = scalar(&f.Value)
		case "decision":
			t.Decision = scalar(&f.Value)
		case "date":
			t.Date = parseDate(&f.Value)
		}
	}
	return t
}

// scalar returns the trimmed text of a scalar value; null, lists and maps give "".
func scalar(v *doc.Value) string {
	if v.Kind == doc.ValueNull || v.Kind == doc.ValueList || v.Kind == doc.ValueMap {
		return ""
	}
	return strings.TrimSpace(v.Text)
}

// stringList reads a list of scalars, or one scalar (split on commas when
// split is set).
func stringList(v *doc.Value, split bool) []string {
	var out []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	switch v.Kind {
	case doc.ValueList:
		for i := range v.Items {
			add(scalar(&v.Items[i]))
		}
	case doc.ValueNull, doc.ValueMap:
	default:
		if split {
			for p := range strings.SplitSeq(v.Text, ",") {
				add(p)
			}
		} else {
			add(v.Text)
		}
	}
	return out
}

// parseDate reads YYYY-MM-DD from the start of a date-like scalar.
func parseDate(v *doc.Value) *Date {
	if v.Kind != doc.ValueDateTime && v.Kind != doc.ValueString {
		return nil
	}
	s := strings.TrimSpace(v.Text)
	if len(s) < 10 || s[4] != '-' || s[7] != '-' {
		return nil
	}
	y, e1 := strconv.Atoi(s[0:4])
	m, e2 := strconv.Atoi(s[5:7])
	d, e3 := strconv.Atoi(s[8:10])
	if e1 != nil || e2 != nil || e3 != nil || m < 1 || m > 12 || d < 1 || d > daysIn(y, m) {
		return nil
	}
	if len(s) > 10 && s[10] != 'T' && s[10] != 't' && s[10] != ' ' {
		return nil
	}
	return &Date{Year: y, Month: m, Day: d, Raw: s}
}

func daysIn(y, m int) int {
	switch m {
	case 2:
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}
