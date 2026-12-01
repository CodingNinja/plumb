// Command plumb-protogen generates the plumb.v1 contract code from the catalogue (AM1 5.8): Go types and the op
// table, Swift Codable types and a typed client, TypeScript types, and the MCP tool definitions.
//
// Usage:
//
//	plumb-protogen -root <repository root> [-check]
//
// It reads protocol/plumb.v1 under the root and writes each target's files under the root. With -check it
// writes nothing and exits 1 if any generated file is missing or differs. `go generate ./...` in core runs it
// (backend/internal/protocol/gen/generate.go).
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "plumb-protogen:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) (err error) {
	fl := flag.NewFlagSet("plumb-protogen", flag.ContinueOnError)
	root := fl.String("root", "", "repository root")
	check := fl.Bool("check", false, "report stale files instead of writing them")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *root == "" || fl.NArg() != 0 {
		return errors.New("usage: plumb-protogen -root <repository root> [-check]")
	}
	files, err := generateFromRoot(*root)
	if err != nil {
		return err
	}
	// Every output stays inside the root: generated paths are relative and checked by os.Root.
	dir, err := os.OpenRoot(*root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	stale := 0
	for _, f := range files {
		old, err := dir.ReadFile(f.Path)
		if err == nil && bytes.Equal(old, f.Content) {
			continue
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if *check {
			if _, err := fmt.Fprintln(stdout, "stale:", f.Path); err != nil {
				return err
			}
			stale++
			continue
		}
		//plumblint:ignore repowrite the generator writes its own outputs into the source tree, never into a user repository
		if err := dir.MkdirAll(path.Dir(f.Path), 0o750); err != nil {
			return err
		}
		//plumblint:ignore repowrite the generator writes its own outputs into the source tree, never into a user repository
		if err := dir.WriteFile(f.Path, f.Content, 0o600); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(stdout, "wrote", f.Path); err != nil {
			return err
		}
	}
	if stale > 0 {
		return fmt.Errorf("%d generated files are stale: run go generate ./... in backend", stale)
	}
	return nil
}

func generateFromRoot(root string) ([]File, error) {
	m, err := Load(os.DirFS(filepath.Join(root, filepath.FromSlash(catalogueDir))))
	if err != nil {
		return nil, err
	}
	return Generate(m)
}
