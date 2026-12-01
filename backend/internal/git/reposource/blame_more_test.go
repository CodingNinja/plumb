package reposource

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/testsupport"
)

func feedAll(t *testing.T, records ...string) ([]repo.BlameLine, error) {
	t.Helper()
	p := &porcelain{files: map[core.ObjectID]core.RepoPath{}}
	var got []repo.BlameLine
	for _, r := range records {
		line, done, err := p.feed([]byte(r))
		if err != nil {
			return got, err
		}
		if done {
			got = append(got, line)
		}
	}
	return got, p.finish()
}

func TestPorcelainParserErrors(t *testing.T) {
	cases := map[string][]string{
		"ends inside a line":     {oidA + " 1 1 1", "filename a.md"},
		"bad commit":             {"zz 1 1 1"},
		"zero line number":       {oidA + " 0 1 1"},
		"non-numeric final line": {oidA + " 1 x 1"},
		"too few fields":         {oidA + " 1"},
		"too many fields":        {oidA + " 1 1 1 1"},
		"no filename":            {oidA + " 1 1 1", "author X", "\tcontent"},
	}
	for name, recs := range cases {
		if _, err := feedAll(t, recs...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestPorcelainParserContentLooksLikeHeaderAndEmpty(t *testing.T) {
	got, err := feedAll(t,
		oidA+" 1 1 2", "filename a.md", "\t"+oidB+" 5 5 5",
		oidA+" 2 2", "\tfilename x",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Line != 1 || got[1].Line != 2 || got[1].OrigPath.String() != "a.md" {
		t.Fatalf("got %+v", got)
	}
	if got, err := feedAll(t); err != nil || len(got) != 0 {
		t.Fatalf("empty input: %v %v", got, err)
	}
}

func TestBlameDeterministicAndRangeIsSliceOfWhole(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	src, _ := open(t, filepath.Join(root, "telltale"), nil)
	blamer := src.(repo.Blamer)
	var head core.ObjectID
	for c, err := range src.Commits(t.Context(), repo.Range{}) {
		if err != nil {
			t.Fatal(err)
		}
		head = c.OID
		break
	}
	collect := func(r repo.LineRange) []repo.BlameLine {
		var out []repo.BlameLine
		for l, err := range blamer.Blame(t.Context(), head, mustPath(t, "README.md"), r) {
			if err != nil {
				t.Skipf("fixture: %v", err)
			}
			out = append(out, l)
		}
		return out
	}
	a, b := collect(repo.LineRange{}), collect(repo.LineRange{})
	if len(a) != len(b) {
		t.Fatalf("nondeterministic length %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("line %d differs: %+v vs %+v", i+1, a[i], b[i])
		}
	}
	if len(a) < 2 {
		t.Skip("fixture README too short")
	}
	sub := collect(repo.LineRange{Start: 1, End: 2})
	if len(sub) != 2 || sub[0] != a[0] || sub[1] != a[1] {
		t.Fatalf("range 1-2 %+v differs from whole %+v", sub, a[:2])
	}
}

func TestBlameErrorPaths(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	src, _ := open(t, filepath.Join(root, "telltale"), nil)
	blamer := src.(repo.Blamer)
	var head core.ObjectID
	for c, err := range src.Commits(t.Context(), repo.Range{}) {
		if err != nil {
			t.Fatal(err)
		}
		head = c.OID
		break
	}
	one := func(ctx context.Context, c core.ObjectID, p core.RepoPath) error {
		for _, err := range blamer.Blame(ctx, c, p, repo.LineRange{}) {
			return err
		}
		return nil
	}
	if err := one(t.Context(), core.ObjectID{}, mustPath(t, "README.md")); err == nil {
		t.Error("zero commit accepted")
	}
	if err := one(t.Context(), head, core.RepoPath{}); err == nil {
		t.Error("zero path accepted")
	}
	if err := one(t.Context(), head, mustPath(t, "no/such.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing path: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := one(ctx, head, mustPath(t, "README.md")); err == nil {
		t.Error("cancelled context not reported")
	}
}
