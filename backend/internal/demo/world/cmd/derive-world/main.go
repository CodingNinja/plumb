// Command derive-world derives the demo world once from the Entropy telltale fixture into fixtures-demo/.
//
// It reads fixtures/entropy-small read-only (os.Root for files; the git CLI with log, ls-tree, show and
// `worktree list` only, GIT_OPTIONAL_LOCKS=0 and GIT_NO_LAZY_FETCH=1) and writes deterministic JSON (sorted,
// json.Deterministic, two-space indent). With -check it derives into memory and compares byte for byte with
// -out, printing "fixtures-demo is current" or the first differing file.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

func main() {
	fixtures := flag.String("fixtures", "fixtures/entropy-small", "the Entropy small-profile fixture directory (read only)")
	out := flag.String("out", "fixtures-demo", "the committed demo directory")
	check := flag.Bool("check", false, "compare a fresh derivation with -out instead of writing it")
	flag.Parse()
	if err := run(context.Background(), *fixtures, *out, *check, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "derive-world:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, fixtures, out string, check bool, stdout io.Writer) error {
	files, err := derive(ctx, fixtures)
	if err != nil {
		return err
	}
	if check {
		diff, err := firstDifference(out, files)
		if err != nil {
			return err
		}
		if diff != "" {
			return fmt.Errorf("fixtures-demo differs: %s (run make demo-data)", diff)
		}
		_, err = fmt.Fprintln(stdout, "fixtures-demo is current")
		return err
	}
	return writeTree(out, files)
}

// firstDifference returns the first file (in path order) that differs between the derivation and dir.
// discard closes c; closing a read-only root cannot fail in a way that matters here.
func discard(c io.Closer) { _ = c.Close() }

func firstDifference(dir string, files map[string][]byte) (string, error) {
	existing := map[string]bool{}
	if root, err := os.OpenRoot(dir); err == nil {
		defer discard(root)
		for _, top := range []string{"manifest.json", "world"} {
			if err := collect(root, top, existing); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return "", err
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	names := sortedKeys(files)
	for _, n := range names {
		if !existing[n] {
			return n + " (missing)", nil
		}
	}
	extra := sortedKeys(existing)
	for _, n := range extra {
		if _, ok := files[n]; !ok {
			return n + " (not derived any more)", nil
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer discard(root)
	for _, n := range names {
		got, err := root.ReadFile(n)
		if err != nil {
			return "", err
		}
		if !bytes.Equal(got, files[n]) {
			return n, nil
		}
	}
	return "", nil
}

func collect(root *os.Root, name string, into map[string]bool) error {
	st, err := root.Stat(name)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		into[name] = true
		return nil
	}
	d, err := root.Open(name)
	if err != nil {
		return err
	}
	ents, err := d.ReadDir(-1)
	_ = d.Close()
	if err != nil {
		return err
	}
	for _, e := range ents {
		if err := collect(root, path.Join(name, e.Name()), into); err != nil {
			return err
		}
	}
	return nil
}

// writeTree replaces manifest.json and world/ below dir with files.
func writeTree(dir string, files map[string][]byte) error {
	//plumblint:ignore repowrite derive-world writes the committed demo fixtures in the source tree, never into a user repository
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer discard(root)
	//plumblint:ignore repowrite derive-world writes the committed demo fixtures in the source tree, never into a user repository
	if err := root.RemoveAll("world"); err != nil {
		return err
	}
	//plumblint:ignore repowrite derive-world writes the committed demo fixtures in the source tree, never into a user repository
	if err := root.RemoveAll("manifest.json"); err != nil {
		return err
	}
	for _, n := range sortedKeys(files) {
		if i := strings.LastIndex(n, "/"); i > 0 {
			//plumblint:ignore repowrite derive-world writes the committed demo fixtures in the source tree, never into a user repository
			if err := root.MkdirAll(n[:i], 0o750); err != nil {
				return err
			}
		}
		//plumblint:ignore repowrite derive-world writes the committed demo fixtures in the source tree, never into a user repository
		if err := root.WriteFile(n, files[n], 0o600); err != nil {
			return err
		}
	}
	return nil
}
