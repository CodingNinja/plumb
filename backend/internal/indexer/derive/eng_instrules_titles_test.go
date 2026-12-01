package derive

import "testing"

// The ADR adapter gives options no subject tokens; their titles still name the members a decision chose
// (small fixture adrChain: ADR-0012 chooses Postgres, which makes CLAUDE.md's "Use SQLite only" stale).
func TestInstrulesTitleTokens(t *testing.T) {
	cases := map[string][]string{
		"Postgres":                         {"Postgres"},
		"One SQLite file per fleet":        {"SQLite"},
		"Redis through the ioredis client": {"Redis"},
		"Use pnpm workspaces.":             {"pnpm"},
		"A counter table":                  nil,
		"":                                 nil,
	}
	for title, want := range cases {
		got := titleTokens(title)
		if len(got) != len(want) {
			t.Errorf("%q: %+v, want %v", title, got, want)
			continue
		}
		for i := range want {
			if got[i].Value != want[i] || got[i].Category == "" {
				t.Errorf("%q: %+v, want %v", title, got, want)
			}
		}
	}
}
