package invariant

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/m4env"
)

// invariant8Opts are the m4env options of the repositories that are not indexed from their folder.
var invariant8Opts = map[string]m4env.Options{"bareWithWorktrees": {Subdir: "main"}}

// TestInvariant8NoFindingWithoutEvidence is APP_DESIGN §15.3 #8: a full derive over every repository of the small,
// edge, injection and refusals fixtures (M5's engines and tables included), with the runner's CheckEvidence hook
// on (m4env turns it on: the run fails when any engine leaves a finding without evidence), ends with no finding
// without an evidence row.
func TestInvariant8NoFindingWithoutEvidence(t *testing.T) {
	total := 0
	for _, profile := range []string{"small", "edge", "injection", "refusals"} {
		exp := expect.Load(t, profile)
		set := map[string]bool{}
		for i := range exp.ExpectedFindings {
			set[exp.ExpectedFindings[i].Repo] = true
		}
		for i := range exp.Negative {
			set[exp.Negative[i].Repo] = true
		}
		// The refusals profile (M5) plants no findings; its repository is named by its expected counts. Nested
		// repositories (a "/" in the name) are indexed through their parent.
		for i := range exp.ExpectedCounts {
			if r := exp.ExpectedCounts[i].Repo; r != "" && !strings.Contains(r, "/") {
				set[r] = true
			}
		}
		repos := make([]string, 0, len(set))
		for r := range set {
			repos = append(repos, r)
		}
		slices.Sort(repos)
		for _, repo := range repos {
			e := m4env.Open(t, profile, repo, invariant8Opts[repo]) // fails when the hook finds one after any engine
			if n := e.WithoutEvidence(t); n != 0 {
				t.Errorf("%s/%s: %d findings without evidence at the end of the run", profile, repo, n)
			}
			total += len(e.Findings(t, ""))
		}
	}
	if total == 0 {
		t.Fatal("no findings in any repository, so the check proves nothing")
	}
}
