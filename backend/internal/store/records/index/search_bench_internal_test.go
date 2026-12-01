package index

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

// TestFTSMillionSections measures the text side of knowledge.search (prefix and any-word FTS5 queries with bm25 and
// snippets, the SQL sectionHits runs) on a synthetic 1M-section table with the projection's DDL. Timing only warns
// (PO rule). Set PLUMB_BENCH_1M=1 to run it.
func TestFTSMillionSections(t *testing.T) {
	if os.Getenv("PLUMB_BENCH_1M") == "" {
		t.Skip("set PLUMB_BENCH_1M=1 to run the 1M-section benchmark")
	}
	db, err := infra.Open(t.Context(), filepath.Join(t.TempDir(), "fts.sqlite"), infra.KindIndex)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, q := range []string{
		`CREATE TABLE section_text (section_id INTEGER PRIMARY KEY, title TEXT, heading TEXT, body TEXT NOT NULL, path TEXT NOT NULL) STRICT`,
		`CREATE VIRTUAL TABLE fts_sections USING fts5(title, heading, body, path, content='section_text', content_rowid='section_id',
		  tokenize="porter unicode61 remove_diacritics 2 tokenchars '_'")`,
	} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	r := rand.New(rand.NewPCG(3, 4))
	const letters = "abcdefghijklmnopqrstuvwxyz"
	vocab := []string{"palette", "storage", "boundary", "system", "page", "design", "index", "search", "decision", "command"}
	for len(vocab) < 30_000 {
		var b strings.Builder
		for range 3 + r.IntN(8) {
			b.WriteByte(letters[r.IntN(len(letters))])
		}
		vocab = append(vocab, b.String())
	}
	phrase := func(n int) string {
		w := make([]string, n)
		for i := range w {
			if r.IntN(3) == 0 {
				w[i] = vocab[r.IntN(300)]
			} else {
				w[i] = vocab[r.IntN(len(vocab))]
			}
		}
		return strings.Join(w, " ")
	}
	const sections, perDoc = 1_000_000, 10
	start := time.Now()
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ins, err := tx.PrepareContext(t.Context(), `INSERT INTO section_text VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	var title, path string
	for i := range sections {
		if i%perDoc == 0 {
			title, path = phrase(3), fmt.Sprintf("%s/%s.md", vocab[r.IntN(300)], vocab[r.IntN(len(vocab))])
		}
		if _, err := ins.ExecContext(t.Context(), i+1, title, phrase(1+r.IntN(5)), phrase(25), path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.ExecContext(t.Context(), `INSERT INTO fts_sections(fts_sections) VALUES ('rebuild')`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	t.Logf("built %d sections in %v", sections, time.Since(start).Round(time.Millisecond))
	const query = `SELECT rowid, -bm25(fts_sections, 10, 5, 1, 3), snippet(fts_sections, 2, char(2), char(3), '…', 32)
		FROM fts_sections WHERE fts_sections MATCH ? ORDER BY bm25(fts_sections, 10, 5, 1, 3) LIMIT 40`
	for _, text := range []string{"palet", "storage boundry", "design system", "s", "command palette", "zzqx"} {
		all, anyw, _ := queryTerms(text)
		for _, mode := range []struct {
			name, expr string
		}{{"all", all}, {"any", anyw}} {
			if mode.name == "any" && !strings.Contains(text, " ") {
				continue
			}
			var times []time.Duration
			n := 0
			for range 11 {
				st := time.Now()
				rows, err := db.QueryContext(t.Context(), query, mode.expr)
				if err != nil {
					t.Fatal(err)
				}
				for rows.Next() {
					n++
				}
				_ = rows.Close()
				times = append(times, time.Since(st))
			}
			slices.Sort(times)
			p50, p95 := times[len(times)/2], times[len(times)*95/100]
			t.Logf("text %-16q %s p50 %9v  p95 %9v  (%d hits/run)", text, mode.name, p50.Round(time.Microsecond), p95.Round(time.Microsecond), n/len(times))
			perfwarn.Check(t, "knowledgesearch.text-1M."+mode.name+"."+text, p95, 100*time.Millisecond)
		}
	}
}
