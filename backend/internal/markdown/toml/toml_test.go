package toml

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

type flat struct {
	Path string
	Kind Kind
	Text string
	Line int
}

// flatten lists scalars with dotted paths so tests read as tables.
func flatten(prefix string, v *Value, out *[]flat) {
	switch v.Kind {
	case Table:
		for i := range v.Fields {
			f := &v.Fields[i]
			p := f.Key
			if prefix != "" {
				p = prefix + "." + f.Key
			}
			flatten(p, &f.Value, out)
		}
	case Array:
		if len(v.Items) == 0 {
			*out = append(*out, flat{prefix + "[]", Array, "", v.Line})
		}
		for i := range v.Items {
			flatten(prefix+"["+string(rune('0'+i))+"]", &v.Items[i], out)
		}
	default:
		*out = append(*out, flat{prefix, v.Kind, v.Text, v.Line})
	}
}

func TestParseValues(t *testing.T) {
	src := `# comment
title = "a\tb \u00e9"   # trailing
lit = 'C:\path'
ml = """
one
two \
   three"""
mll = '''
raw \n
'''
n = 1_000
neg = -17
hex = 0xDEAD_beef
f = 3.14
e = 6.02e23
pinf = +inf
yes = true
d = 2026-11-25
dt = 2026-11-25T10:00:00Z
sp = 2026-11-25 10:00:00
tm = 07:32:00
arr = [1, 2,
  # c
  3,
]
empty = []
inl = { a = 1, b.c = "x" }
"quoted key" = 1
a.b.c = 2

[srv]
host = "h"
[srv.tls]
on = false

[[items]]
name = "x"
[[items]]
name = "y"
`
	root, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []flat
	flatten("", &root, &got)
	want := []flat{
		{"title", String, "a\tb é", 2},
		{"lit", String, `C:\path`, 3},
		{"ml", String, "one\ntwo three", 4},
		{"mll", String, "raw \\n\n", 8},
		{"n", Integer, "1000", 11},
		{"neg", Integer, "-17", 12},
		{"hex", Integer, "0xDEADbeef", 13},
		{"f", Float, "3.14", 14},
		{"e", Float, "6.02e23", 15},
		{"pinf", Float, "+inf", 16},
		{"yes", Bool, "true", 17},
		{"d", DateTime, "2026-11-25", 18},
		{"dt", DateTime, "2026-11-25T10:00:00Z", 19},
		{"sp", DateTime, "2026-11-25 10:00:00", 20},
		{"tm", DateTime, "07:32:00", 21},
		{"arr[0]", Integer, "1", 22},
		{"arr[1]", Integer, "2", 22},
		{"arr[2]", Integer, "3", 24},
		{"empty[]", Array, "", 26},
		{"inl.a", Integer, "1", 27},
		{"inl.b.c", String, "x", 27},
		{"quoted key", Integer, "1", 28},
		{"a.b.c", Integer, "2", 29},
		{"srv.host", String, "h", 32},
		{"srv.tls.on", Bool, "false", 34},
		{"items[0].name", String, "x", 37},
		{"items[1].name", String, "y", 39},
	}
	if d := cmp.Diff(want, got); d != "" {
		t.Fatalf("mismatch (-want +got):\n%s", d)
	}
	if f := root.Fields[0]; f.Line != 2 {
		t.Fatalf("key line = %d", f.Line)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name, src string
		line      int
	}{
		{"no equals", "a\n", 1},
		{"dup key", "a = 1\na = 2\n", 2},
		{"dup table", "[a]\n[a]\n", 2},
		{"unterminated string", "a = \"x\n", 1},
		{"bad escape", `a = "\q"`, 1},
		{"bad int", "a = 01\n", 1},
		{"bad date", "a = 2026-13-45\n", 1},
		{"trailing junk", "a = 1 b\n", 1},
		{"unterminated array", "a = [1,\n2\n", 3},
		{"missing value", "a =\n", 1},
		{"table over key", "a = 1\n[a]\n", 2},
		{"extend inline", "a = {x=1}\n[a.b]\n", 2},
		{"dotted into scalar", "a = 1\na.b = 2\n", 2},
		{"bad header", "[a\n", 1},
		{"deep", "a = " + strings.Repeat("[", 100) + strings.Repeat("]", 100) + "\n", 1},
		{"invalid utf8", "a = \"\xff\"\n", 1},
		{"underscore", "a = 1__0\n", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.src))
			var pe *Error
			if !errors.As(err, &pe) {
				t.Fatalf("want *Error, got %v", err)
			}
			if pe.Line != c.line {
				t.Fatalf("line = %d, want %d (%v)", pe.Line, c.line, err)
			}
		})
	}
}

func TestCRLF(t *testing.T) {
	root, err := Parse([]byte("a = 1\r\n[t]\r\nb = \"\"\"\r\nx\r\ny\"\"\"\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	tb, _ := root.Lookup("t")
	b, _ := tb.Lookup("b")
	if b.Text != "x\ny" || b.Line != 3 {
		t.Fatalf("got %q line %d", b.Text, b.Line)
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"a = 1\n", "[a.b]\nc = [1,{d=\"x\"}]\n", "[[x]]\ny = \"\"\"z\"\"\"\n", "d = 2026-01-02 03:04:05\n", "a.b = 'c'\n"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		root, err := Parse(b)
		if err == nil && root.Kind != Table {
			t.Fatal("root is not a table")
		}
	})
}
