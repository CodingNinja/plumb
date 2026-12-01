// Package pathfilter decides which files of a snapshot Plumb leaves out because of the repository's settings
// (design/plans/daemon-settings.md, APP_DESIGN §4.5.21): the folders to skip (gitignore patterns, defaults
// node_modules, .build, …), the repository's .plumbignore files, and the largest file of each kind. A file left out
// gets no snapshot row, so nothing downstream reads, extracts or shows it.
//
// It reads .plumbignore files from the main worktree's folder (read only, through git/ignore); one Filter caches
// them per directory, so a whole tree costs one stat per directory.
package pathfilter

import (
	"io/fs"
	"os"
	"strings"
	"testing/fstest"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/git/ignore"
	"plumb.app/backend/internal/store"
)

// skipFile is the name the folders-to-skip list is served under, at the top of the folder only.
const skipFile = ".plumb-settings-skip"

// Rules are a repository's file settings.
type Rules struct {
	// SkipFolders are gitignore patterns ("node_modules" anywhere, "docs/generated/" from the top).
	SkipFolders []string
	// MaxKnowledgeBytes and MaxSourceBytes bound a knowledge file and any other file; 0 means no limit.
	MaxKnowledgeBytes, MaxSourceBytes int64
}

// RulesFrom are the rules of a repository's resolved settings (core/settings).
func RulesFrom(values map[string]any) Rules {
	return Rules{
		SkipFolders:       settings.Strings(values, settings.FilesSkipFolders),
		MaxKnowledgeBytes: settings.Int(values, settings.FilesMaxKnowledge) << 20,
		MaxSourceBytes:    settings.Int(values, settings.FilesMaxSource) << 20,
	}
}

// Filter answers whether a file is left out.
type Filter struct {
	rules Rules
	m     *ignore.Matcher
}

// New returns a Filter for rules over the folder root (the main worktree; "" reads no .plumbignore).
func New(root string, rules Rules) *Filter {
	var base fs.FS = fstest.MapFS{}
	if root != "" {
		base = os.DirFS(root)
	}
	fsys := &overlay{base: base, skip: []byte(strings.Join(rules.SkipFolders, "\n") + "\n")}
	return &Filter{rules: rules, m: ignore.New(fsys, ignore.Options{Names: []string{skipFile, ".plumbignore"}, NoBuiltin: true})}
}

// Skip reports whether the file at p, of kind k, with size (nil when unknown) is left out. A nil Filter leaves out
// nothing.
func (f *Filter) Skip(p core.RepoPath, k store.FileKind, size *int64) bool {
	if f == nil {
		return false
	}
	if size != nil {
		limit := f.rules.MaxSourceBytes
		if k == store.FileKnowledge {
			limit = f.rules.MaxKnowledgeBytes
		}
		if limit > 0 && *size > limit {
			return true
		}
	}
	return f.m.Ignored(p.String(), false)
}

// overlay serves the folders-to-skip list as an ignore file at the top of base. Only the top directory has it.
type overlay struct {
	base fs.FS
	skip []byte
}

func (o *overlay) Open(name string) (fs.File, error) {
	if name == skipFile {
		return fstest.MapFS{skipFile: &fstest.MapFile{Data: o.skip, Mode: 0o444, ModTime: time.Unix(0, 0)}}.Open(name)
	}
	if strings.HasSuffix(name, "/"+skipFile) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return o.base.Open(name)
}
