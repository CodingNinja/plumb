package mermaid_test

import (
	"embed"
	"fmt"
	"strings"
	"testing"

	"plumb.app/backend/internal/markdown/mermaid"
)

//go:embed testdata
var testdata embed.FS

func render(ms []mermaid.Mention) string {
	var sb strings.Builder
	for _, m := range ms {
		fmt.Fprintf(&sb, "%s %q %q\n", m.Role, m.ID, m.Label)
	}
	return sb.String()
}

func TestParseTestdata(t *testing.T) {
	cases := map[string]string{
		"flowchart.mmd": `node "A" "Start here"
edge "yes" "yes"
node "B" "Round \"label\""
node "C" "Decide?"
edge "no" "no"
node "D" "Done"
node "E" "Database [x]"
node "F" "Flag"
node "G" "Slant"
edge "fast" "fast"
`,
		"sequence.mmd": `participant "A" "Alice"
participant "Bob" ""
edge "Hello, Bob" "Hello, Bob"
edge "Hi there" "Hi there"
participant "Carol" ""
edge "ping" "ping"
participant "Dave" ""
`,
		"unsupported.mmd": "",
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			src, err := testdata.ReadFile("testdata/" + name)
			if err != nil {
				t.Fatal(err)
			}
			if got := render(mermaid.Parse(src)); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestOffsetsPointAtTheToken(t *testing.T) {
	src := []byte("%%{init}%%\nflowchart LR\n  Sensors --> Gateway\n  Gateway -->|raw frames| Helm[\"Helm Display\"]\n")
	for _, m := range mermaid.Parse(src) {
		if got := string(src[m.Start:m.End]); got != m.ID {
			t.Errorf("%s %q: source at [%d,%d) is %q", m.Role, m.ID, m.Start, m.End, got)
		}
	}
}

func TestFrontmatterConfigIsSkipped(t *testing.T) {
	got := render(mermaid.Parse([]byte("---\ntitle: T\n---\ngraph LR\nA-->B\n")))
	if want := "node \"A\" \"\"\nnode \"B\" \"\"\n"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestNeverFailsOnJunk(t *testing.T) {
	for _, s := range []string{"", "flowchart", "graph LR\n[[[\n-->\n&&\nA[unclosed", "sequenceDiagram\n->>:\n::", "\x00\xff", "---\nunterminated"} {
		_ = mermaid.Parse([]byte(s))
	}
}
