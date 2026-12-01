package docs

import (
	"context"
	"hash/fnv"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/lineage"
	"plumb.app/backend/internal/testsupport"
)

// testSignals is a TEST HELPER ONLY, not the production signal source (the pipeline backs Signals with the content
// pass). It reads the blob with scratch git and computes a MinHash-shaped signature (128 minima of seeded FNV-1a
// over word 3-shingles, high 32 bits) and the first "# " heading (nothing for a blob git does not have), which is all lineage needs.
func testSignals(t *testing.T, root string, calls *int) Signals {
	t.Helper()
	return func(_ context.Context, blob core.ContentOID) (lineage.Signal, bool, error) {
		*calls++
		r := testsupport.ScratchGitRun(t, root, "cat-file", "blob", blob.String())
		if r.ExitCode != 0 {
			return lineage.Signal{}, false, nil // not an object of this repository: nothing is known
		}
		text := r.Stdout
		return lineage.Signal{MinHash: minHash(text), H1: firstHeading(text)}, true, nil
	}
}

func firstHeading(text string) string {
	for line := range strings.Lines(text) {
		if h, ok := strings.CutPrefix(line, "# "); ok {
			return strings.TrimSpace(h)
		}
	}
	return ""
}

func minHash(text string) []uint32 {
	words := strings.Fields(strings.ToLower(text))
	var shingles []string
	for i := 0; i+3 <= len(words); i++ {
		shingles = append(shingles, strings.Join(words[i:i+3], " "))
	}
	if len(shingles) == 0 {
		shingles = []string{strings.Join(words, " ")}
	}
	out := make([]uint32, 128)
	for seed := range out {
		low := ^uint64(0)
		for _, s := range shingles {
			h := fnv.New64a()
			_, _ = h.Write([]byte{byte(seed), byte(seed >> 8)})
			_, _ = h.Write([]byte(s))
			low = min(low, h.Sum64())
		}
		out[seed] = uint32(low >> 32)
	}
	return out
}
