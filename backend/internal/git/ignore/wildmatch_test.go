package ignore

import "testing"

func TestGlobMatch(t *testing.T) {
	t.Parallel()
	cases := []struct {
		pat, text string
		want      bool
	}{
		{"abc", "abc", true},
		{"abc", "abd", false},
		{"a?c", "abc", true},
		{"a?c", "a/c", false},
		{"*", "abc", true},
		{"*", "a/c", false},
		{"a*", "a", true},
		{"a*c", "a/c", false},
		{"*.md", "x.md", true},
		{"*.md", "x.mdx", false},
		{"**", "a/b/c", true},
		{"**/c", "c", true},
		{"**/c", "a/b/c", true},
		{"**/c", "a/bc", false},
		{"a/**", "a/b/c", true},
		{"a/**", "a", false},
		{"a/**/b", "a/b", true},
		{"a/**/b", "a/x/y/b", true},
		{"a/**/b", "a/xb", false},
		{"a**b", "a/b", false},
		{"a**b", "axxb", true},
		{"a/**b", "a/xb", true},
		{"a/**b", "a/x/b", false},
		{"[abc]x", "bx", true},
		{"[abc]x", "dx", false},
		{"[a-c]x", "bx", true},
		{"[!a-c]x", "dx", true},
		{"[^a-c]x", "bx", false},
		{"[]]x", "]x", true},
		{"[!]]x", "ax", true},
		{"[a-]x", "-x", true},
		{"[[:digit:]]x", "7x", true},
		{"[[:digit:]]x", "ax", false},
		{"[[:upper:][:digit:]]", "Q", true},
		{"[a/b]", "/", false},
		{"[abc", "a", false},
		{"[[:nope:]]", "a", false},
		{`\*`, "*", true},
		{`\*`, "a", false},
		{`a\?`, "a?", true},
		{`\#x`, "#x", true},
		{`a\`, "a", false},
		{`a\ `, "a ", true},
		{"*a*a*a*a*a*a*a*a*a*b", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", false},
	}
	for _, c := range cases {
		if got := compileGlob(c.pat).match(c.text, false); got != c.want {
			t.Errorf("match(%q, %q) = %v, want %v", c.pat, c.text, got, c.want)
		}
	}
}

func TestGlobFoldCase(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		pat, text  string
		fold, want bool
	}{
		{"README.md", "readme.MD", true, true},
		{"README.md", "readme.MD", false, false},
		{"[a-c]x", "Bx", true, true},
		{"[a-c]x", "Bx", false, false},
		{"*.MD", "a.md", true, true},
	} {
		if got := compileGlob(c.pat).match(c.text, c.fold); got != c.want {
			t.Errorf("match(%q, %q, fold=%v) = %v, want %v", c.pat, c.text, c.fold, got, c.want)
		}
	}
}

func TestParseLine(t *testing.T) {
	t.Parallel()
	skip := []string{"", "# comment", "   ", "!", "/", "!/"}
	for _, l := range skip {
		if _, ok := parseLine(l); ok {
			t.Errorf("parseLine(%q) made a rule", l)
		}
	}
	cases := []struct {
		line                      string
		negate, dirOnly, anchored bool
	}{
		{"foo", false, false, false},
		{"!foo", true, false, false},
		{"foo/", false, true, false},
		{"/foo", false, false, true},
		{"a/b", false, false, true},
		{"a/b/", false, true, true},
		{"**/foo", false, false, true},
		{`\#x`, false, false, false},
		{`\!x`, false, false, false},
		{"foo \r", false, false, false},
	}
	for _, c := range cases {
		r, ok := parseLine(c.line)
		if !ok || r.negate != c.negate || r.dirOnly != c.dirOnly || r.anchored != c.anchored {
			t.Errorf("parseLine(%q) = %+v ok=%v", c.line, r, ok)
		}
	}
	if r, _ := parseLine(`foo\ `); !r.g.match("foo ", false) {
		t.Error(`"foo\ " must keep its escaped trailing space`)
	}
	if r, _ := parseLine("foo   "); !r.g.match("foo", false) {
		t.Error("unescaped trailing spaces must be trimmed")
	}
}

func TestParseFileBOMAndCRLF(t *testing.T) {
	t.Parallel()
	rules := parseFile([]byte("\xef\xbb\xbf*.log\r\n!keep.log\r\n"))
	if len(rules) != 2 || !rules[0].g.match("a.log", false) || !rules[1].negate {
		t.Fatalf("rules = %+v", rules)
	}
}
