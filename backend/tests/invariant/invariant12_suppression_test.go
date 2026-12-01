package invariant

import (
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/m4env"
)

const (
	orphanRule  = "orphan.no_inbound@1"
	invariant12 = "s_notes"
)

// addOrphans commits the two documents of §15.3 #12 into the Sandbox copy: nothing links to either. The decision-record
// headings keep the intent of docs/notes/a.md off session_notes, which the orphan rules exempt
// (decisions/m4-33-invariants.md).
func addOrphans(t *testing.T, root string) {
	t.Helper()
	for path, body := range map[string]string{
		"docs/notes/a.md": "# Retry budget A\n\n## Context\n\nThe batch exporter retries too often.\n\n## Decision\n\nCap retries at three.\n\n## Consequences\n\nFailed batches surface sooner.\n",
		"docs/arch/x.md":  "# Exporter layout X\n\nThe exporter reads the queue, groups rows by tenant and writes one file per group.\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		storetest.NoErr(t, os.MkdirAll(filepath.Dir(full), 0o750), "mkdir")
		storetest.NoErr(t, os.WriteFile(full, []byte(body), 0o600), "write "+path)
	}
	testsupport.ScratchGit(t, root, "add", "docs/notes/a.md", "docs/arch/x.md")
	testsupport.ScratchGit(t, root, "commit", "-q", "-m", "two orphan documents")
}

// suppressNotes returns a Seed hook that writes the human suppression {rule: orphan.no_inbound@1, path_glob:
// docs/notes/**} into the ledger, expiring at expires (0 never), the way the Mac UI's ⌥E would.
func suppressNotes(expires int64) func(*testing.T, *m3env.Env) {
	return func(t *testing.T, m *m3env.Env) {
		t.Helper()
		var exp any
		if expires != 0 {
			exp = expires
		}
		storetest.NoErr(t, m.Files.Ledger().Update(t.Context(), func(tx *infra.Tx) error {
			_, err := tx.Exec(`INSERT INTO suppressions(id, repo_id, rule_id, path_glob, reason, actor_kind, at, expires_at,
				org_id, actor_id) VALUES (?, ?, ?, ?, 'scratch notes', 'human', ?, ?, ?, 'tester')`,
				invariant12, m.ID.String(), orphanRule, "docs/notes/**", m4env.DefaultAsOf.UnixMilli()-1000, exp,
				string(m.Registered.OrgID))
			return err
		}), "write suppression")
	}
}

// fingerprintOf returns the fingerprint of the one finding of rule on path.
func fingerprintOf(t *testing.T, e *m4env.Env, rule, path string) string {
	t.Helper()
	var fp string
	fs := e.Findings(t, rule)
	for i := range fs {
		if fs[i].Path == path {
			if fp != "" {
				t.Fatalf("two %s findings on %s", rule, path)
			}
			fp = fs[i].Fingerprint
		}
	}
	if fp == "" {
		t.Fatalf("no %s finding on %s", rule, path)
	}
	return fp
}

// TestInvariant12SuppressionPrecision is APP_DESIGN §15.3 #12 through the whole pipeline: the suppression {rule:
// orphan.no_inbound@1, path_glob: docs/notes/**} covers the orphan finding on docs/notes/a.md and not the one on
// docs/arch/x.md; an expired suppression (expires_at < as_of) covers nothing.
func TestInvariant12SuppressionPrecision(t *testing.T) {
	t.Run("live", func(t *testing.T) {
		e := m4env.Open(t, "small", "telltale", m4env.Options{Prepare: addOrphans, Seed: suppressNotes(0)})
		notes := fingerprintOf(t, e, orphanRule, "docs/notes/a.md")
		fingerprintOf(t, e, orphanRule, "docs/arch/x.md") // exists, and must stay unsuppressed
		got := e.SuppressionMatches(t)
		if len(got) != 1 || got[0].Fingerprint != notes || got[0].SuppressionID != invariant12 {
			t.Errorf("suppression matches = %v; want only %s on docs/notes/a.md (%s)", got, invariant12, notes)
		}
	})
	t.Run("expired", func(t *testing.T) {
		e := m4env.Open(t, "small", "telltale", m4env.Options{
			Prepare: addOrphans,
			Seed:    suppressNotes(m4env.DefaultAsOf.UnixMilli() - 1),
		})
		fingerprintOf(t, e, orphanRule, "docs/notes/a.md")
		if got := e.SuppressionMatches(t); len(got) != 0 {
			t.Errorf("an expired suppression matched %v", got)
		}
	})
}
