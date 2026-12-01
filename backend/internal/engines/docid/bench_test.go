package docid

import (
	"fmt"
	"testing"

	"plumb.app/backend/internal/engines/lineage"
)

// benchInput is a 30,000-commit chain over 5,000 documents: the first 5,000 commits each add one doc, the rest
// modify, rename, delete and restore docs, and two branch snapshots and a worktree lie over the tip.
func benchInput() *Input {
	const commits, docs = 30_000, 5_000
	g := lcg(7)
	paths := make([]string, 0, docs)
	blobs := make([]string, 0, docs)
	gone := make([]bool, docs)
	chain := make([]Commit, 0, commits)
	prev := ""
	for i := range commits {
		c := Commit{OID: fmt.Sprintf("%040x", i+1), AuthorTime: int64(i), CommitterTime: int64(i)}
		if prev != "" {
			c.Parents = []string{prev}
		}
		prev = c.OID
		if i < docs {
			p, b := fmt.Sprintf("docs/d%04d.md", i), fmt.Sprintf("b%d-0", i)
			paths, blobs = append(paths, p), append(blobs, b)
			c.Changes = []Change{add(p, b)}
		} else {
			for range 3 {
				k := g.Intn(docs)
				if c.touches(paths[k]) {
					continue
				}
				switch r := g.Intn(20); {
				case gone[k]:
					c.Changes = append(c.Changes, add(paths[k], blobs[k]))
					gone[k] = false
				case r == 0:
					to := fmt.Sprintf("docs/r%d-%d.md", i, k)
					nb := fmt.Sprintf("b%d-%d", k, i)
					c.Changes = append(c.Changes, ren(paths[k], blobs[k], to, nb, 90))
					paths[k], blobs[k] = to, nb
				case r == 1:
					c.Changes = append(c.Changes, del(paths[k], blobs[k]))
					gone[k] = true
				default:
					blobs[k] = fmt.Sprintf("b%d-%d", k, i)
					c.Changes = append(c.Changes, mod(paths[k], blobs[k]))
				}
			}
		}
		chain = append(chain, c)
	}
	var snaps []Snapshot
	for s := range 3 {
		sn := Snapshot{Key: fmt.Sprintf("branch:%d", s), Kind: KindBranch, FirstOwnCommit: fmt.Sprintf("f%d", s)}
		if s == 2 {
			sn.Kind = KindWorktree
		}
		for j := range 50 {
			sn.Committed = append(sn.Committed, SnapChange{
				Status: lineage.Added, Path: fmt.Sprintf("branch/%d.md", j), Blob: "x", LastChanged: "t",
			})
		}
		snaps = append(snaps, sn)
	}
	return &Input{RepoID: "bench", Chain: chain, Snapshots: snaps}
}

func (c *Commit) touches(p string) bool {
	for _, ch := range c.Changes {
		if ch.Path == p || ch.OldPath == p {
			return true
		}
	}
	return false
}

func BenchmarkBuild30kCommits5kDocs(b *testing.B) {
	in := benchInput()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Build(in); err != nil {
			b.Fatal(err)
		}
	}
}

func TestBenchInputBuilds(t *testing.T) {
	r := build(t, benchInput())
	if len(r.Documents) < 5_000 {
		t.Fatalf("documents = %d, want >= 5000", len(r.Documents))
	}
}
