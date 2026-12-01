package claimrules

import (
	"strings"
	"unicode"
)

// unitAlias folds the ways one unit is written to one word.
var unitAlias = map[string]string{
	"hz": "hz", "hertz": "hz", "s": "s", "sec": "s", "secs": "s", "second": "s", "seconds": "s",
	"m": "m", "meter": "m", "meters": "m", "metre": "m", "metres": "m",
	"h": "h", "hr": "h", "hrs": "h", "hour": "h", "hours": "h",
	"min": "min", "mins": "min", "minute": "min", "minutes": "min",
	"d": "d", "day": "d", "days": "d", "km": "km", "kilometre": "km", "kilometres": "km", "kilometer": "km", "kilometers": "km",
	"kb": "kb", "mb": "mb", "gb": "gb", "ms": "ms", "millisecond": "ms", "milliseconds": "ms",
	"%": "%", "percent": "%", "pct": "%",
}

// valueParts splits a value signature ("10 Hz", "v1.2", "1,000 m", "10_m") into its number part and its unit word,
// ignoring case, spacing, thousands separators and the underscores or hyphens a table writes between them.
func valueParts(v string) (num, unit string) {
	v = strings.ToLower(strings.TrimSpace(v))
	var n, u strings.Builder
	for _, r := range v {
		switch {
		case unicode.IsDigit(r) || r == '.':
			if u.Len() == 0 {
				n.WriteRune(r)
			} else {
				u.WriteRune(r)
			}
		case r == ',' && u.Len() == 0:
		case (unicode.IsLetter(r) || r == '%') && n.Len() > 0: // letters before the number ("v1.2") are a prefix
			u.WriteRune(r)
		}
	}
	num = strings.TrimRight(strings.TrimRight(n.String(), "0"), ".")
	if !strings.Contains(n.String(), ".") {
		num = n.String()
	}
	unit = u.String()
	if a, ok := unitAlias[unit]; ok {
		unit = a
	}
	return num, unit
}

// valuesAgree reports whether two value signatures say the same thing in different notation: the same number, and
// the same unit written differently ("10 Hz", "10Hz", "10 hertz"), or the unit left out on one side (a table
// header or a name suffix such as "_m" carries it). Different numbers, or two different units, disagree.
func valuesAgree(a, b string) bool {
	an, au := valueParts(a)
	bn, bu := valueParts(b)
	if an == "" || bn == "" {
		return normalizeLoose(a) == normalizeLoose(b)
	}
	if an != bn {
		return false
	}
	return au == bu || au == "" || bu == ""
}

func normalizeLoose(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
