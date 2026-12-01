package integration

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport/m4env"
)

// TestGreenfieldNotBuilt is WP2 of design/plans/greenfield-detection-report.md (rows 3 to 7 of the WP0 table): a
// mention of something history never saw is "not built yet", not broken. Only docs/old/setup.md, which the fixture
// really deleted, counts against a document; the planned core/units.py, api/routes.py and web/src/tokens.ts, the
// git-ignored data/raw/, HTTP/2, output.json and convert(value, unit) never do.
func TestGreenfieldNotBuilt(t *testing.T) {
	t.Parallel()
	env := greenfield(t, m4env.Options{})

	t.Run("row 3: one dead reference in CLAUDE.md, docs/old/setup.md", func(t *testing.T) {
		fs := env.Findings(t, "instructions.dead_reference@2")
		if len(fs) != 1 || fs[0].Path != "CLAUDE.md" || !strings.Contains(fs[0].Title, "docs/old/setup.md") {
			t.Fatalf("instructions.dead_reference: %+v, want exactly 1, in CLAUDE.md, for docs/old/setup.md", fs)
		}
		for _, f := range fs {
			if strings.Contains(f.Title+f.Explanation, "core/units.py") {
				t.Errorf("a dead reference names the planned core/units.py: %q", f.Title)
			}
		}
		if old := env.Findings(t, "instructions.dead_reference@1"); len(old) != 0 {
			t.Errorf("findings of the old rule version: %+v", old)
		}
	})

	t.Run("row 4: one not-built card on CLAUDE.md with the planned files", func(t *testing.T) {
		fs := env.Findings(t, "instructions.not_built_yet@1")
		if len(fs) != 1 || fs[0].Path != "CLAUDE.md" {
			t.Fatalf("instructions.not_built_yet: %d findings in %v, want exactly 1, on CLAUDE.md", len(fs), findingPaths(fs))
		}
		f := fs[0]
		var ex struct {
			Summary string `json:"summary"`
		}
		if err := json.Unmarshal([]byte(f.Explanation), &ex); err != nil {
			t.Fatalf("explanation %s: %v", f.Explanation, err)
		}
		text := f.Title + "\n" + ex.Summary
		for _, want := range []string{"`api/routes.py`", "`core/units.py`", "`web/src/tokens.ts`"} {
			if !strings.Contains(ex.Summary, want) {
				t.Errorf("the card does not list %s: %q", want, text)
			}
		}
		if strings.Contains(text, "data/raw") {
			t.Errorf("the card lists the git-ignored data/raw: %q", text)
		}
		if want := "CLAUDE.md names 3 files that are not in the repository yet"; f.Title != want {
			t.Errorf("title %q, want %q", f.Title, want)
		}
		// Info, raised one step on an instruction file.
		if f.Severity != "low" || f.Basis != "observed" || f.Evidence != 3 {
			t.Errorf("severity %s, basis %s, %d evidence rows; want low, observed, 3", f.Severity, f.Basis, f.Evidence)
		}
	})

	// Rows 5 and 6 name "the spec that mentions docs/old/setup.md"; CLAUDE.md names it too (row 3's dead reference),
	// so under D2 it counts against CLAUDE.md as well. These are exactly the documents that name a deleted file
	// (handoffs/gf-02.md; question to the architect, default taken).
	namesDeleted := func(p string) bool { return p == gfSpecWithDeletedPath || p == "CLAUDE.md" }

	t.Run("row 5: evidence broken only for the documents that name the deleted file", func(t *testing.T) {
		for _, p := range gfPaths {
			s := env.Doc(t, p).Scores
			broken := s.Validity == store.ValidityEvidenceBroken
			if want := namesDeleted(p); broken != want {
				t.Errorf("%s: validity %s (%s), want evidence_broken %v", p, s.Validity, s.Explanation, want)
			}
		}
		// The units spec names only things not built yet: listed under not_built, never missing.
		var ex struct {
			Validity struct {
				Missing  []struct{ Label string } `json:"missing"`
				NotBuilt []struct {
					Label string `json:"label"`
				} `json:"not_built"`
			} `json:"validity"`
		}
		units := env.Doc(t, "docs/specs/units.md").Scores
		if err := json.Unmarshal([]byte(units.Explanation), &ex); err != nil {
			t.Fatalf("explanation of docs/specs/units.md: %v", err)
		}
		var notBuilt []string
		for _, g := range ex.Validity.NotBuilt {
			notBuilt = append(notBuilt, g.Label)
		}
		if len(ex.Validity.Missing) != 0 || !slices.Contains(notBuilt, "core/units.py") {
			t.Errorf("docs/specs/units.md: missing %v, not_built %v; want none missing and core/units.py not built", ex.Validity.Missing, notBuilt)
		}
	})

	t.Run("row 6: drifting, stale and needs review only for those documents", func(t *testing.T) {
		for _, p := range gfPaths {
			band := env.Doc(t, p).Scores.Band
			if !namesDeleted(p) && (band == store.BandDrifting || band == store.BandStale) {
				t.Errorf("%s: freshness band %s on a project written this month", p, band)
			}
			if l := env.Label(t, p).LifecycleFinal; !namesDeleted(p) && l == string(store.FinalNeedsReview) {
				t.Errorf("%s: lifecycle %s", p, l)
			}
		}
	})

	t.Run("row 7: one missing reference, docs/old/setup.md", func(t *testing.T) {
		fs := env.Findings(t, "integrity.missing_reference@1")
		if len(fs) != 1 || fs[0].Path != gfSpecWithDeletedPath || !strings.Contains(fs[0].Title, "docs/old/setup.md") {
			t.Fatalf("integrity.missing_reference: %+v, want exactly 1, in %s, for docs/old/setup.md", fs, gfSpecWithDeletedPath)
		}
	})

	if n := env.WithoutEvidence(t); n != 0 {
		t.Errorf("%d findings without evidence, want 0", n)
	}
}
