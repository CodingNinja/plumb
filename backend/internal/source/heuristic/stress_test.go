package heuristic

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"plumb.app/backend/internal/source/contract"
)

// TestAdversarialInputStaysBounded feeds inputs built to make block scanning
// quadratic: every declaration opens a block that never closes.
func TestAdversarialInputStaysBounded(t *testing.T) {
	t.Parallel()
	nested := new(strings.Builder)
	for i := range 3000 {
		nested.WriteString(strings.Repeat(" ", i%200))
		nested.WriteString("class C:\n")
	}
	cases := []struct {
		name string
		lang contract.Language
		src  []byte
	}{
		{"ruby unclosed classes", contract.Ruby, bytes.Repeat([]byte("class A\n  def f\n"), 15_000)},
		{"lua unclosed functions", contract.Lua, bytes.Repeat([]byte("function f()\n"), 20_000)},
		{"python deep classes", contract.Python, []byte(nested.String())},
		{"go unclosed bodies", contract.Go, bytes.Repeat([]byte("func F() {\n"), 20_000)},
		{"c unclosed structs", contract.C, bytes.Repeat([]byte("struct A {\n"), 20_000)},
		{"one huge line", contract.TypeScript, bytes.Repeat([]byte("function f(a, b) { return (a, b); } "), 20_000)},
		{"unterminated comment", contract.Java, append(bytes.Repeat([]byte("class A { void f() {} }\n"), 20_000), []byte("/* never closed")...)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			x := newRun(loadSpecs()[c.lang], c.lang, c.src)
			initial := x.budget
			if err := x.walk(context.Background()); err != nil {
				t.Fatal(err)
			}
			// The work is counted, not timed: scanning never overshoots the
			// budget by more than a line, so the total is linear in the input.
			if spent := initial - x.budget; spent > initial+len(c.src)+maxDeclBytes {
				t.Errorf("scanned %d bytes of a %d-byte file; the budget was %d", spent, len(c.src), initial)
			}
			syms, comments := x.finish()
			checkWellFormed(t, c.src, &contract.Parse{Symbols: syms, Comments: comments})
		})
	}
}
