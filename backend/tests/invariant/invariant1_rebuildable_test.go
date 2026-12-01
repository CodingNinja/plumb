package invariant

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport/m4env"
)

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// TestInvariant1Rebuildable is APP_DESIGN §15.3 #1 (PO 2026-11-26): two cold builds of small/telltale from scratch
// (separate data dirs) with the same frozen as_of and ledger seed give a byte-identical L1 dump and the same L2
// findings (ids, rules, severities, states, evidence). A later as_of leaves L1 unchanged, and so does an empty ledger.
func TestInvariant1Rebuildable(t *testing.T) {
	seeded := m4env.Options{LedgerSeed: "claimValues"}
	a := m4env.Open(t, "small", "telltale", seeded)
	// A second, separate Open of the same arguments is shared by the cache; a Prepare hook forces a fresh build.
	seeded.Prepare = func(*testing.T, string) {}
	b := m4env.Open(t, "small", "telltale", seeded)
	if a == b {
		t.Fatal("the second build shares the first one's index")
	}

	l1a, l1b := a.Dump(t, store.DumpL1), b.Dump(t, store.DumpL1)
	if l1a == "" {
		t.Fatal("empty L1 dump")
	}
	if l1a != l1b {
		t.Errorf("L1 dumps differ between two cold builds (sha256 %s vs %s, %d vs %d bytes)", sum(l1a), sum(l1b), len(l1a), len(l1b))
	}
	l2a, l2b := a.Dump(t, store.DumpL2), b.Dump(t, store.DumpL2)
	if l2a != l2b {
		t.Errorf("L2 findings differ between two cold builds:\n--- first\n%s\n--- second\n%s", l2a, l2b)
	}
	if len(a.Findings(t, "")) == 0 {
		t.Fatal("the build produced no findings, so the L2 comparison proves nothing")
	}

	t.Run("M5 tables are in the compared dump", func(t *testing.T) {
		// The byte comparison above covers M5's L1 tables only if they have rows: an empty table compares equal.
		for _, table := range []string{"claims", "epistemic_vocab", "directives", "subsystems", "entity_members", "decisions", "decision_options", "ideas"} {
			if n := strings.Count(l1a, `"table":"`+table+`"}`); n == 0 {
				t.Errorf("the L1 dump has no %s rows", table)
			}
		}
	})

	t.Run("as_of plus one day leaves L1", func(t *testing.T) {
		later := seeded
		later.AsOf = m4env.DefaultAsOf.Add(24 * time.Hour)
		c := m4env.Open(t, "small", "telltale", later)
		if got := c.Dump(t, store.DumpL1); got != l1a {
			t.Errorf("L1 changed with as_of + 1 day (sha256 %s, was %s)", sum(got), sum(l1a))
		}
	})

	t.Run("no ledger leaves L1", func(t *testing.T) {
		none := m4env.Options{Prepare: func(*testing.T, string) {}}
		d := m4env.Open(t, "small", "telltale", none)
		if got := d.Dump(t, store.DumpL1); got != l1a {
			t.Errorf("L1 changed with an empty ledger (sha256 %s, was %s)", sum(got), sum(l1a))
		}
	})
}
