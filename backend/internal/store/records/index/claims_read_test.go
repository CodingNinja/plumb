package index_test

import (
	"context"
	"testing"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// fp-27c: the refusal's owner-stated lookup finds claims by label and by a whole word of their subject.
func TestClaimsLabelledBySubjectWord(t *testing.T) {
	t.Parallel()
	f, _ := openClaimDB(t)
	storetest.ClaimSetup(t, &f)
	mk := func(k int, label, subject string) store.ClaimRecord {
		c := storetest.ClaimRecordForTest(t, 1, k)
		c.EpistemicLabel, c.Subject, c.Predicate, c.Object = label, subject, "is", "unknown"
		c.PatternKey = subject + "\x1fis\x1funknown"
		return c
	}
	owner := mk(0, "OWNER-STATED", "the binnacle MCU")
	lower := mk(2, "owner-stated", "binnacle")
	other := mk(4, "INFERRED", "our binnacle")
	partial := mk(6, "OWNER-STATED", "the binnacles_x")
	wild := mk(8, "OWNER-STATED", "the 100% rate")
	c0 := storetest.ClaimRecordForTest(t, 1, 0)
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ClaimTx) error {
		return tx.ReplaceDocClaims(c0.Content, c0.Doc, func(yield func(store.ClaimRecord) bool) {
			for _, c := range []store.ClaimRecord{owner, lower, other, partial, wild} {
				if !yield(c) {
					return
				}
			}
		})
	}), "ReplaceDocClaims")
	cl, ok := f.Reader.(interface {
		ClaimsLabelledBySubjectWord(ctx context.Context, label, word string, p store.Page) ([]store.ClaimRecord, store.Cursor, error)
	})
	if !ok {
		t.Fatal("the index claim store has no ClaimsLabelledBySubjectWord")
	}
	list := func(label, word string) []string {
		got, _, err := cl.ClaimsLabelledBySubjectWord(t.Context(), label, word, store.Page{Limit: 10})
		storetest.NoErr(t, err, "ClaimsLabelledBySubjectWord")
		var out []string
		for i := range got {
			out = append(out, got[i].Subject)
		}
		return out
	}
	if got := list("OWNER-STATED", "binnacle"); len(got) != 2 || got[0] != "the binnacle MCU" || got[1] != "binnacle" {
		t.Errorf("binnacle: %q, want the two owner-stated claims whose subject has the word", got)
	}
	if got := list("OWNER-STATED", "%"); len(got) != 0 {
		t.Errorf("a LIKE wildcard matched %q", got)
	}
	if got := list("OWNER-STATED", "100%"); len(got) != 1 {
		t.Errorf("a literal %% word: %q", got)
	}
	if got := list("INFERRED", "binnacle"); len(got) != 1 || got[0] != "our binnacle" {
		t.Errorf("label filter: %q", got)
	}
}
