package derive

import "testing"

// Rule A of dw-02: which documents talk about decisions, so a suggested watch skips them.
func TestDiscussionTable(t *testing.T) {
	record := map[string]bool{"notes/why-sqlite.md": true}
	cases := []struct {
		intent, path string
		want         bool
	}{
		{"decision", "anything.md", true},
		{"design_proposal", "x/y.md", true},
		{"plan", "x/y.md", true},
		{"investigation", "x/y.md", true},
		{"research", "x/y.md", true},
		{"guide_setup", "docs/setup.md", false},
		{"specification", "docs/api.md", false},
		{"", "notes/why-sqlite.md", true},         // the record of some decision, whatever its intent
		{"guide_setup", "docs/adr/0001.md", true}, // a folder named adr
		{"guide_setup", "docs/ADRs/0001.md", true},
		{"guide_setup", "docs/design/cache.md", true},
		{"guide_setup", "docs/ideas/queue.md", true},
		{"guide_setup", "docs/rfc-0007.md", true},     // a file name starting with the word and a dash
		{"guide_setup", "docs/design_notes.md", true}, // and with an underscore
		{"guide_setup", "docs/rfcs.md", true},
		{"guide_setup", "docs/designer.md", false}, // only whole names
		{"guide_setup", "docs/ideal.md", false},
		{"guide_setup", "docs/decisions-made.md", true},
		{"guide_setup", "docs/redesign.md", false},
	}
	for _, c := range cases {
		if got := discussion(c.intent, c.path, record); got != c.want {
			t.Errorf("discussion(%q, %q) = %v, want %v", c.intent, c.path, got, c.want)
		}
	}
}
