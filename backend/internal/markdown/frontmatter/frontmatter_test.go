package frontmatter

import (
	"bytes"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/text"
)

func parse(t testing.TB, s string) (Result, string) {
	t.Helper()
	n := text.Normalise([]byte(s))
	r := Parse(n.Text, n.Map.Range)
	return r, string(n.Text[r.Length:])
}

func TestYAML(t *testing.T) {
	src := "---\ntitle: Hello\nstatus: accepted\nkind: adr\ntags: [a, b]\nsupersedes:\n  - x.md\n  - y.md\ndate: 2026-11-25\nlast_verified: \"2026-01-31\"\nowner: ann\nextra:\n  k: 1\n  z: true\n---\n# Body\n"
	r, body := parse(t, src)
	if r.Error != "" || r.Frontmatter == nil {
		t.Fatalf("error %q", r.Error)
	}
	if body != "# Body\n" {
		t.Fatalf("body %q", body)
	}
	if r.Frontmatter.Range.EndByte != r.Length || r.Frontmatter.Range.StartLine != 1 {
		t.Fatalf("range %+v len %d", r.Frontmatter.Range, r.Length)
	}
	want := Typed{
		Title: "Hello", Status: "accepted", Type: "adr", Tags: []string{"a", "b"},
		Supersedes: []string{"x.md", "y.md"}, Owner: "ann",
		Date:         &Date{2026, 11, 25, "2026-11-25"},
		LastVerified: &Date{2026, 1, 31, "2026-01-31"},
	}
	if d := cmp.Diff(want, r.Typed); d != "" {
		t.Fatal(d)
	}
	lines := map[string]int{}
	for _, f := range r.Frontmatter.Fields {
		lines[f.Key] = f.Line
	}
	if lines["title"] != 2 || lines["supersedes"] != 6 || lines["extra"] != 12 {
		t.Fatalf("lines %v", lines)
	}
	x, _ := r.Frontmatter.Lookup("extra")
	if k, _ := x.Lookup("k"); k.Kind != doc.ValueInt || k.Text != "1" {
		t.Fatalf("extra.k %+v", k)
	}
	if x.Fields[1].Line != 14 {
		t.Fatalf("nested line %d", x.Fields[1].Line)
	}
	if d, _ := r.Frontmatter.Lookup("date"); d.Kind != doc.ValueDateTime {
		t.Fatalf("date kind %s", d.Kind)
	}
	if d, _ := r.Frontmatter.Lookup("last_verified"); d.Kind != doc.ValueString {
		t.Fatalf("quoted date kind %s", d.Kind)
	}
}

func TestTOML(t *testing.T) {
	src := "+++\ntitle = \"T\"\ntags = [\"x\", \"y\"]\ndate = 2026-05-06T07:08:09Z\n[meta]\nowner = \"o\"\n+++\nbody\n"
	r, body := parse(t, src)
	if r.Error != "" || r.Frontmatter == nil || r.Frontmatter.Format != doc.FrontmatterTOML {
		t.Fatalf("%+v", r)
	}
	if body != "body\n" || r.Typed.Title != "T" || len(r.Typed.Tags) != 2 || r.Typed.Date == nil || r.Typed.Date.Day != 6 {
		t.Fatalf("%q %+v", body, r.Typed)
	}
	m, _ := r.Frontmatter.Lookup("meta")
	if o, _ := m.Lookup("owner"); o.Text != "o" || m.Fields[0].Line != 6 {
		t.Fatalf("meta %+v", m)
	}
}

func TestNoFrontmatter(t *testing.T) {
	for _, s := range []string{"# Title\n", "---\nnever closed\n", "--- x\na: 1\n---\n", " ---\na: 1\n---\n", "", "+++\nnever\n", "----\na: 1\n----\n"} {
		r, body := parse(t, s)
		if r.Length != 0 || r.Frontmatter != nil || r.Error != "" || body != s {
			t.Errorf("%q: %+v", s, r)
		}
	}
}

func TestErrorsAreKeptNotFatal(t *testing.T) {
	cases := map[string]string{
		"yaml syntax":   "---\na: [1, 2\nb: : :\n---\nbody\n",
		"yaml scalar":   "---\njust text\n---\nbody\n",
		"yaml list":     "---\n- a\n- b\n---\nbody\n",
		"toml syntax":   "+++\na = \n+++\nbody\n",
		"alias unknown": "---\na: *nope\n---\nbody\n",
	}
	for name, s := range cases {
		t.Run(name, func(t *testing.T) {
			r, body := parse(t, s)
			if r.Error == "" || r.Frontmatter != nil {
				t.Fatalf("want error, got %+v", r)
			}
			if body != "body\n" {
				t.Fatalf("body %q", body)
			}
			if j, err := ErrorJSON(r.Error); err != nil || len(j) == 0 {
				t.Fatalf("json %q %v", j, err)
			}
		})
	}
}

func TestAliasBomb(t *testing.T) {
	var b strings.Builder
	b.WriteString("---\na0: &a0 [x, x, x, x, x, x, x, x, x, x]\n")
	prev := "a0"
	for i := 1; i < 10; i++ {
		cur := "a" + string(rune('0'+i))
		b.WriteString(cur + ": &" + cur + " [" + strings.Repeat("*"+prev+", ", 9) + "*" + prev + "]\n")
		prev = cur
	}
	b.WriteString("---\nbody\n")
	r, body := parse(t, b.String())
	if r.Error == "" || body != "body\n" {
		t.Fatalf("bomb not rejected: %+v body %q", r.Error, body)
	}
}

func TestTagsNotExecuted(t *testing.T) {
	r, _ := parse(t, "---\na: !!python/object/apply:os.system [echo hi]\nb: !custom 5\n---\n")
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	b, _ := r.Frontmatter.Lookup("b")
	if b.Text != "5" {
		t.Fatalf("%+v", b)
	}
}

func TestTooLarge(t *testing.T) {
	r, body := parse(t, "---\na: "+strings.Repeat("x", MaxBlockBytes)+"\n---\nbody\n")
	if r.Error == "" || body != "body\n" {
		t.Fatalf("%q", r.Error)
	}
}

func TestCRLFAndOriginalRange(t *testing.T) {
	r, body := parse(t, "\xef\xbb\xbf---\r\ntitle: x\r\n---\r\nhi\r\n")
	if r.Error != "" || r.Typed.Title != "x" || body != "hi\n" {
		t.Fatalf("%+v %q", r, body)
	}
	if rg := r.Frontmatter.Range; rg.StartByte != 3 || rg.EndByte != 3+len("---\r\ntitle: x\r\n---\r\n") {
		t.Fatalf("range %+v", rg)
	}
}

func TestJSONDeterministic(t *testing.T) {
	r, _ := parse(t, "---\nz: 1\na: [ ]\nm: {b: 1, a: 2}\n---\n")
	j1, err := JSON(r.Frontmatter)
	if err != nil {
		t.Fatal(err)
	}
	j2, _ := JSON(r.Frontmatter)
	if !bytes.Equal(j1, j2) || strings.Contains(string(j1), "null") {
		t.Fatalf("%s", j1)
	}
	if bytes.Index(j1, []byte(`"key":"z"`)) > bytes.Index(j1, []byte(`"key":"a"`)) {
		t.Fatalf("order lost: %s", j1)
	}
	if j, _ := JSON(nil); j != nil {
		t.Fatal("nil should give nil")
	}
}

func TestDates(t *testing.T) {
	for in, ok := range map[string]bool{"2026-02-29": false, "2024-02-29": true, "2026-13-01": false, "2026-01-01T10:00:00Z": true, "2026-01-01x": false, "soon": false} {
		got := parseDate(&doc.Value{Kind: doc.ValueString, Text: in}) != nil
		if got != ok {
			t.Errorf("%q: %v", in, got)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"---\na: 1\n---\n", "+++\na = 1\n+++\n", "---\na: &x [1]\nb: *x\n---\n", "---\n? [a]\n: b\n---\n", "---\n!!str\n---\n"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		n := text.Normalise(b)
		r := Parse(n.Text, n.Map.Range)
		if r.Length < 0 || r.Length > len(n.Text) {
			t.Fatalf("length %d of %d", r.Length, len(n.Text))
		}
		if r.Frontmatter != nil && r.Error != "" {
			t.Fatal("both result and error")
		}
		if r.Frontmatter != nil {
			if _, err := JSON(r.Frontmatter); err != nil {
				t.Fatal(err)
			}
		}
	})
}
