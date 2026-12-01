package slug

import (
	"strings"

	"plumb.app/backend/internal/markdown/doc"
)

// SplitCustomID reads a trailing {#custom-id} off a heading's text. It
// returns the text without the suffix (and without the spaces before it), the
// id, and whether one was found. The id is any run of characters other than
// whitespace and braces and is kept exactly as written; an empty {#} is not an
// id.
func SplitCustomID(text string) (rest, id string, ok bool) {
	t := strings.TrimRight(text, " \t")
	if !strings.HasSuffix(t, "}") {
		return text, "", false
	}
	open := strings.LastIndex(t, "{#")
	if open < 0 {
		return text, "", false
	}
	id = t[open+2 : len(t)-1]
	if id == "" || strings.ContainsAny(id, " \t{}") {
		return text, "", false
	}
	return strings.TrimRight(t[:open], " \t"), id, true
}

// HTMLAnchor is an explicit anchor found in raw HTML.
type HTMLAnchor struct {
	ID     string
	Source doc.AnchorSource // doc.AnchorHTMLName for <a name>, doc.AnchorHTMLID for id=
	Offset int              // byte offset of the tag's "<" in the input
}

// HTMLAnchors lists, in source order, the explicit anchors in a fragment of
// raw HTML: name="..." on <a>, and id="..." on any element. An <a> with both
// gives both. Attribute values may be double-quoted, single-quoted or bare;
// an empty value is skipped. Comments and closing tags are ignored.
func HTMLAnchors(html string) []HTMLAnchor {
	var out []HTMLAnchor
	for i := 0; i < len(html); {
		lt := strings.IndexByte(html[i:], '<')
		if lt < 0 {
			break
		}
		start := i + lt
		if strings.HasPrefix(html[start:], "<!--") {
			end := strings.Index(html[start+4:], "-->")
			if end < 0 {
				break
			}
			i = start + 4 + end + 3
			continue
		}
		name, attrs, end, ok := scanTag(html, start)
		if !ok {
			i = start + 1
			continue
		}
		i = end
		for _, a := range attrs {
			switch {
			case a.name == "id" && a.val != "":
				out = append(out, HTMLAnchor{ID: a.val, Source: doc.AnchorHTMLID, Offset: start})
			case a.name == "name" && a.val != "" && name == "a":
				out = append(out, HTMLAnchor{ID: a.val, Source: doc.AnchorHTMLName, Offset: start})
			}
		}
	}
	return out
}

type attr struct{ name, val string }

// scanTag parses an opening tag at html[start] == '<'. It returns the
// lowercased tag name, its attributes, the offset after the closing '>', and
// false when it is not an opening tag.
func scanTag(html string, start int) (name string, attrs []attr, end int, ok bool) {
	i := start + 1
	j := i
	for j < len(html) && isNameByte(html[j], j == i) {
		j++
	}
	if j == i {
		return "", nil, 0, false
	}
	name = strings.ToLower(html[i:j])
	i = j
	for {
		for i < len(html) && isSpace(html[i]) {
			i++
		}
		if i >= len(html) {
			return "", nil, 0, false
		}
		switch html[i] {
		case '>':
			return name, attrs, i + 1, true
		case '/':
			i++
			continue
		}
		j = i
		for j < len(html) && !isSpace(html[j]) && !strings.ContainsRune("=>/", rune(html[j])) {
			j++
		}
		if j == i {
			return "", nil, 0, false
		}
		a := attr{name: strings.ToLower(html[i:j])}
		i = j
		for i < len(html) && isSpace(html[i]) {
			i++
		}
		if i < len(html) && html[i] == '=' {
			i++
			for i < len(html) && isSpace(html[i]) {
				i++
			}
			if i >= len(html) {
				return "", nil, 0, false
			}
			if q := html[i]; q == '"' || q == '\'' {
				e := strings.IndexByte(html[i+1:], q)
				if e < 0 {
					return "", nil, 0, false
				}
				a.val = html[i+1 : i+1+e]
				i += e + 2
			} else {
				j = i
				for j < len(html) && !isSpace(html[j]) && html[j] != '>' {
					j++
				}
				a.val = html[i:j]
				i = j
			}
		}
		attrs = append(attrs, a)
	}
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' }

func isNameByte(b byte, first bool) bool {
	if b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' {
		return true
	}
	return !first && (b >= '0' && b <= '9' || b == '-')
}
