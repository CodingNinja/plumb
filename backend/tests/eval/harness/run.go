package harness

import (
	"cmp"
	"encoding/json/v2"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// Finding is one stored finding of a scenario repository as the harness scores it.
type Finding struct {
	Repo         string
	Rule         string
	Path         string
	Line         int
	Severity     string
	Basis        string
	DefaultState string
	Title        string
	// FixPrompt is the rendered fix prompt of the finding's explanation.
	FixPrompt string
	// EvidenceBytes are the start_byte values of the evidence rows that carry a byte range (the link's range in the
	// original file), in evidence order.
	EvidenceBytes []int
}

// Opts are the m4env options of a run (ledger seed, catalogue, as_of).
type Opts = m4env.Options

// Run indexes fixtures/entropy-<profile>/<repo> cold with derive (one m4env index per t, repo and options) and
// returns every finding of the default snapshot, sorted by rule, path, line and title. It skips the test when the
// fixture is missing and fails with PLUMB_REQUIRE_FIXTURES=1.
func Run(t *testing.T, profile, repo string, opts Opts) []Finding { //nolint:gocritic // hugeParam: an Opts literal.
	t.Helper()
	env := m4env.Open(t, profile, repo, opts)
	x, err := env.Files.Index(t.Context(), env.ID)
	storetest.NoErr(t, err, "Files.Index")
	finds, err := recindex.NewFindings(x.DB(), env.ID.String())
	storetest.NoErr(t, err, "NewFindings")
	key := env.Default(t)
	var out []Finding
	var page store.Page
	for {
		recs, next, err := finds.Findings(t.Context(), key, store.FindingFilter{}, page)
		storetest.NoErr(t, err, "Findings")
		for i := range recs {
			r := &recs[i]
			f := Finding{
				Repo: repo, Rule: r.Rule.String(), Path: r.Subject.Path, Line: r.Subject.Line, Severity: string(r.Severity),
				Basis: string(r.Basis), DefaultState: r.DefaultState, Title: r.Title,
			}
			var expl struct {
				Fix string `json:"fix_prompt_template"`
			}
			if err := json.Unmarshal([]byte(r.Explanation), &expl); err != nil {
				t.Fatalf("explanation of %s %s: %v", r.Rule, r.Subject.Path, err)
			}
			f.FixPrompt = expl.Fix
			for j := range r.Evidence {
				var d struct {
					Start *int `json:"start_byte"`
				}
				if r.Evidence[j].Detail != nil && json.Unmarshal(r.Evidence[j].Detail, &d) == nil && d.Start != nil {
					f.EvidenceBytes = append(f.EvidenceBytes, *d.Start)
				}
			}
			out = append(out, f)
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	slices.SortFunc(out, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Title, b.Title))
	})
	return out
}

var promptBytes = regexp.MustCompile(`\(bytes (\d+)-(\d+)\)`)

// PromptStart returns the start byte a fix prompt names ("(bytes 184-210)"), or false.
func PromptStart(prompt string) (int, bool) {
	m := promptBytes.FindStringSubmatch(prompt)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// PromptRange returns the start and end bytes a fix prompt names ("(bytes 184-210)"), or false.
func PromptRange(prompt string) (start, end int, ok bool) {
	m := promptBytes.FindStringSubmatch(prompt)
	if m == nil {
		return 0, 0, false
	}
	a, errA := strconv.Atoi(m[1])
	b, errB := strconv.Atoi(m[2])
	return a, b, errA == nil && errB == nil
}
