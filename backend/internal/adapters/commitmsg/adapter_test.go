package commitmsg_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/adapters/commitmsg"
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

const oid = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func commit(t *testing.T, msg string) contract.Input {
	t.Helper()
	id, err := core.ParseObjectID(oid)
	if err != nil {
		t.Fatal(err)
	}
	p, err := commitmsg.VirtualPath(id)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	return contract.Input{Path: p, Context: &contract.Context{Commit: &contract.CommitMeta{
		OID: id, Message: msg, AuthoredAt: when.Add(-time.Hour), CommittedAt: when,
	}}}
}

func extract(t *testing.T, msg string) contract.Output {
	t.Helper()
	out, err := commitmsg.Adapter{}.Extract(context.Background(), commit(t, msg))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMatch(t *testing.T) {
	t.Parallel()
	in := commit(t, "x")
	if s, ok := (commitmsg.Adapter{}).Match(in.Path, nil); !ok || s != commitmsg.MatchScore {
		t.Errorf("virtual path: %d %v", s, ok)
	}
	p, _ := core.ParseRepoPath("docs/commits/a.md")
	if _, ok := (commitmsg.Adapter{}).Match(p, nil); ok {
		t.Error("an ordinary path matched")
	}
}

func TestNeedsCommit(t *testing.T) {
	t.Parallel()
	_, err := commitmsg.Adapter{}.Extract(context.Background(), contract.Input{})
	if !errors.Is(err, doc.ErrInvalid) {
		t.Errorf("err = %v, want ErrInvalid", err)
	}
	in := commit(t, "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (commitmsg.Adapter{}).Extract(ctx, in); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestGolden(t *testing.T) {
	for _, name := range []string{"docs-not-needed", "decisions", "revert", "prose"} {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", name+".msg")) //nolint:gosec // testdata
			if err != nil {
				t.Fatal(err)
			}
			out := extract(t, string(src))
			data, err := json.Marshal(out, json.Deterministic(true), jsontext.WithIndent("  "))
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, '\n')
			gp := filepath.Join("testdata", name+".golden.json")
			if *update {
				if err := os.WriteFile(gp, data, 0o600); err != nil { //nolint:gosec // golden path under testdata
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(gp) //nolint:gosec // testdata
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(want, data) {
				t.Errorf("%s differs from the golden; run go test -update and review the diff", gp)
			}
			again, _ := json.Marshal(extract(t, string(src)), json.Deterministic(true))
			first, _ := json.Marshal(out, json.Deterministic(true))
			if !bytes.Equal(first, again) {
				t.Error("two extractions differ")
			}
		})
	}
}

func TestRecords(t *testing.T) {
	t.Parallel()
	read := func(n string) string {
		b, err := os.ReadFile(filepath.Join("testdata", n+".msg")) //nolint:gosec // testdata
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	out := extract(t, read("docs-not-needed"))
	if len(out.Facts) != 1 || out.Facts[0].Key != commitmsg.FactDocsNotNeeded ||
		out.Facts[0].Value != "internal rename, no documented behaviour changes" || out.Facts[0].Line != 5 {
		t.Errorf("docs-not-needed facts = %+v", out.Facts)
	}

	out = extract(t, read("decisions"))
	var trailers, patterns int
	for _, d := range out.Decisions {
		switch d.SourceKind {
		case contract.DecisionFromCommitTrailer:
			trailers++
			if d.Basis != doc.BasisObserved || d.DecidedCommit.String() != oid {
				t.Errorf("trailer decision %+v", d)
			}
		case contract.DecisionFromCommitPattern:
			patterns++
			if d.Basis != doc.BasisInferred || len(d.Options) != 2 {
				t.Errorf("pattern decision %+v", d)
			}
		default:
			t.Errorf("source kind %q", d.SourceKind)
		}
	}
	if trailers != 2 || patterns != 0 {
		t.Errorf("trailers %d patterns %d, want 2 and 0", trailers, patterns)
	}
	if got := out.Decisions[1].Title; got != "Use WAL mode for every index database" {
		t.Errorf("continuation line not folded: %q", got)
	}

	out = extract(t, read("revert"))
	if len(out.Edges) != 1 || out.Edges[0].Type != contract.EdgeDerivedFrom || len(out.Decisions) != 0 {
		t.Errorf("revert: edges %+v decisions %d", out.Edges, len(out.Decisions))
	}

	out = extract(t, read("prose"))
	if len(out.Decisions)+len(out.Facts)+len(out.Edges) != 0 || len(out.Extractors) != 0 {
		t.Errorf("prose paragraph read as trailers: %+v", out)
	}

	// Without a message the caller's parsed trailers are used.
	in := commit(t, "")
	in.Context.Commit.Trailers = []contract.Trailer{{Key: "decision", Value: "Ship it"}}
	got, err := commitmsg.Adapter{}.Extract(context.Background(), in)
	if err != nil || len(got.Decisions) != 1 || got.Decisions[0].Title != "Ship it" {
		t.Errorf("trailers fallback: %v %+v", err, got.Decisions)
	}
}
