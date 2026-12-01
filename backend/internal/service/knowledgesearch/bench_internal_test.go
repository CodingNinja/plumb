package knowledgesearch

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/knowledgesearch/fuzzy"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

// synthWords is a vocabulary of made-up words plus the words the queries look for.
func synthWords(r *rand.Rand, n int) []string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	words := []string{"palette", "storage", "boundary", "system", "page", "design", "index", "search", "decision", "command"}
	for len(words) < n {
		var b strings.Builder
		for range 3 + r.IntN(8) {
			b.WriteByte(letters[r.IntN(len(letters))])
		}
		words = append(words, b.String())
	}
	return words
}

// TestNameIndexMillionSections measures the name side of a search over a synthetic corpus of 1M sections (100,000
// documents of 10 headings). Timing only warns (PO rule). Set PLUMB_BENCH_1M=1 to run it.
func TestNameIndexMillionSections(t *testing.T) {
	if os.Getenv("PLUMB_BENCH_1M") == "" {
		t.Skip("set PLUMB_BENCH_1M=1 to run the 1M-section benchmark")
	}
	const docs, perDoc = 100_000, 10
	r := rand.New(rand.NewPCG(1, 2))
	vocab := synthWords(r, 20_000)
	phrase := func(n int) string {
		w := make([]string, n)
		for i := range w {
			// Zipf-ish: common words often, the rest rarely.
			if r.IntN(3) == 0 {
				w[i] = vocab[r.IntN(200)]
			} else {
				w[i] = vocab[r.IntN(len(vocab))]
			}
		}
		w[0] = strings.ToUpper(w[0][:1]) + w[0][1:]
		return strings.Join(w, " ")
	}
	built := time.Now()
	cn := &contentNames{byOID: map[core.ContentOID]uint32{}, absent: map[core.ContentOID]bool{}}
	v := &view{byOID: map[core.ContentOID]int{}, exact: map[docKey]int{}}
	loaded := make(map[core.ContentOID]store.ContentNames, docs)
	oids := make([]core.ContentOID, 0, docs)
	for d := range docs {
		o := oid(t, d+1)
		dir := vocab[r.IntN(300)] + "/" + vocab[r.IntN(len(vocab))]
		p := fmt.Sprintf("%s/%s_%s.md", dir, strings.ToUpper(vocab[r.IntN(len(vocab))]), strings.ToUpper(vocab[r.IntN(len(vocab))]))
		rp, err := core.ParseRepoPath(p)
		if err != nil {
			t.Fatal(err)
		}
		v.docs = append(v.docs, store.SnapshotDocumentRecord{Doc: docUID(t, d+1), Path: rp, Content: o})
		v.byOID[o] = d
		v.paths.add(nkPath, p, uint32(d), -1, 0)
		n := store.ContentNames{OID: o, Path: p, Title: phrase(2 + r.IntN(4))}
		for h := range perDoc {
			n.Headings = append(n.Headings, store.SectionName{Ordinal: h + 1, Heading: phrase(1 + r.IntN(6)), Line: h * 10})
		}
		loaded[o] = n
		oids = append(oids, o)
	}
	idx := &fakeIndex{names: loaded, asked: map[core.ContentOID]int{}}
	if err := cn.ensure(t.Context(), idx, oids, false); err != nil {
		t.Fatal(err)
	}
	t.Logf("built %d names (%d headings, %d paths) in %v", cn.names.len()+v.paths.len(), docs*perDoc, v.paths.len(), time.Since(built))

	all := func(gen.KnowledgeKind) bool { return true }
	any := func(int) bool { return true }
	for _, query := range []string{"palet", "apds", "sysp", "storage boundry", "s", "desi", "commnad", "zzqx"} {
		var times []time.Duration
		var n int
		for range 21 {
			start := time.Now()
			fq := fuzzy.Parse(query)
			add := func(*cand) { n++ }
			found := nameCands(fq, v, cn, all, any, 40, false, add)
			if found < 10 && longWord(fq) {
				nameCands(fq, v, cn, all, any, 40, true, add)
			}
			times = append(times, time.Since(start))
		}
		slices.Sort(times)
		p50, p95 := times[len(times)/2], times[len(times)*95/100]
		t.Logf("names %-16q p50 %8v  p95 %8v  (%d hits/run)", query, p50.Round(time.Microsecond), p95.Round(time.Microsecond), n/len(times))
		perfwarn.Check(t, "knowledgesearch.names-1M."+query, p95, 50*time.Millisecond)
	}
}
