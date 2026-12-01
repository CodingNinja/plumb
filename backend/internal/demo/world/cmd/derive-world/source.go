package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
)

// rawDoc is one document found in the fixture.
type rawDoc struct {
	Path    string
	Branch  string
	Status  string // clean, modified, untracked
	Content []byte
	Deleted bool
	// DeletedIn is the commit that deleted the doc (for deleted docs).
	DeletedIn string
	// Demo marks a doc authored for the demo, not part of the repository.
	Demo bool
}

type branchInfo struct {
	Name   string
	Head   string
	Merged bool
	Ahead  int
	// NewDocs are docs on the branch that main does not have.
	NewDocs []string
}

type worktreeData struct {
	Name      string
	Branch    string
	Head      string
	DirtyDocs []string
}

// source is everything derive-world reads from one fixture repository.
type source struct {
	name         string
	git          gitRepo
	commits      []commit // newest first
	byHash       map[string]*commit
	head         string
	defaultName  string
	files        map[string]bool   // files of main at HEAD
	lowerFiles   map[string]string // lower-case path -> exact path
	docs         map[string]*rawDoc
	branches     []branchInfo
	worktrees    []worktreeData
	commitBranch map[string]string
	renames      map[string]string // old path -> current path
	firstPath    map[string]string // current path -> first path
	fileCommits  map[string][]string
	corpus       map[string]string // source file path -> content
}

func isDocPath(p string) bool {
	return strings.HasSuffix(p, ".md") || strings.HasSuffix(p, ".mdc") || strings.HasSuffix(p, ".markdown")
}

func isSourcePath(p string) bool {
	switch path.Ext(p) {
	case ".swift", ".h", ".cpp", ".c", ".ts", ".tsx", ".js", ".py", ".sh", ".json", ".yaml", ".yml", ".mdc":
		return true
	}
	return path.Base(p) == "Makefile"
}

// loadSource reads the fixture repo <fixtures>/<dirName>, plus its linked worktrees from the same directory.
func loadSource(ctx context.Context, fixtures *os.Root, dirName string) (*source, error) {
	s := &source{name: dirName, git: gitRepo{dir: joinRoot(fixtures, dirName)}, docs: map[string]*rawDoc{}}
	var err error
	if s.commits, err = s.git.readLog(ctx); err != nil {
		return nil, fmt.Errorf("%s: %w", dirName, err)
	}
	s.byHash = map[string]*commit{}
	for i := range s.commits {
		c := &s.commits[i]
		s.byHash[c.Hash] = c
		for _, r := range c.Refs {
			if name, ok := strings.CutPrefix(r, "HEAD -> "); ok {
				s.head, s.defaultName = c.Hash, name
			}
		}
	}
	if s.head == "" {
		return nil, fmt.Errorf("%s: no HEAD commit found", dirName)
	}
	if err := s.loadTree(ctx); err != nil {
		return nil, err
	}
	s.buildLineage()
	if err := s.loadBranches(ctx); err != nil {
		return nil, err
	}
	if err := s.loadWorktrees(ctx, fixtures); err != nil {
		return nil, err
	}
	if err := s.loadDeleted(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *source) loadTree(ctx context.Context) error {
	files, err := s.git.treeFiles(ctx, s.head)
	if err != nil {
		return err
	}
	s.files = map[string]bool{}
	s.lowerFiles = map[string]string{}
	s.corpus = map[string]string{}
	var read []string
	for _, f := range files {
		s.files[f] = true
		s.lowerFiles[strings.ToLower(f)] = f
		if isDocPath(f) || isSourcePath(f) {
			read = append(read, f)
		}
	}
	blobs, err := s.git.showMany(ctx, s.head, read)
	if err != nil {
		return err
	}
	for _, f := range read {
		b := blobs[f]
		if isDocPath(f) {
			s.docs[f] = &rawDoc{Path: f, Branch: s.defaultName, Status: "clean", Content: b}
		}
		if !isDocPath(f) || strings.HasSuffix(f, ".mdc") {
			s.corpus[f] = string(b)
		}
	}
	return nil
}

// buildLineage follows renames oldest first, so a doc keeps the identity of its first path (seam S8).
func (s *source) buildLineage() {
	s.renames = map[string]string{}
	s.firstPath = map[string]string{}
	s.fileCommits = map[string][]string{}
	for i := len(s.commits) - 1; i >= 0; i-- {
		c := &s.commits[i]
		for _, ch := range c.Changes {
			switch ch.Status {
			case "R":
				first := ch.From
				if f, ok := s.firstPath[ch.From]; ok {
					first = f
				}
				s.firstPath[ch.Path] = first
				s.renames[ch.From] = ch.Path
				s.fileCommits[ch.Path] = append(s.fileCommits[ch.Path], s.fileCommits[ch.From]...)
				s.fileCommits[ch.Path] = append(s.fileCommits[ch.Path], c.Hash)
			default:
				if _, ok := s.firstPath[ch.Path]; !ok {
					s.firstPath[ch.Path] = ch.Path
				}
				s.fileCommits[ch.Path] = append(s.fileCommits[ch.Path], c.Hash)
			}
		}
	}
	// Follow chains of renames to the current name.
	for old := range s.renames {
		cur := s.renames[old]
		for range 8 {
			next, ok := s.renames[cur]
			if !ok {
				break
			}
			cur = next
		}
		s.renames[old] = cur
	}
}

func (s *source) loadBranches(ctx context.Context) error {
	mainSet, err := s.git.reachable(ctx, s.head)
	if err != nil {
		return err
	}
	s.commitBranch = map[string]string{}
	for h := range mainSet {
		s.commitBranch[h] = s.defaultName
	}
	s.branches = []branchInfo{{Name: s.defaultName, Head: s.head}}
	var tips []branchInfo
	for i := range s.commits {
		for _, r := range s.commits[i].Refs {
			name := strings.TrimPrefix(r, "HEAD -> ")
			if name == "HEAD" || name == s.defaultName || strings.HasPrefix(name, "tag: ") || strings.HasPrefix(name, "origin/") {
				continue
			}
			tips = append(tips, branchInfo{Name: name, Head: s.commits[i].Hash})
		}
	}
	sort.Slice(tips, func(i, j int) bool { return tips[i].Name < tips[j].Name })
	mainFiles := s.files
	for _, b := range tips {
		set, err := s.git.reachable(ctx, b.Head)
		if err != nil {
			return err
		}
		b.Merged = mainSet[b.Head]
		for h := range set {
			if !mainSet[h] {
				b.Ahead++
				if _, ok := s.commitBranch[h]; !ok {
					s.commitBranch[h] = b.Name
				}
			}
		}
		if !b.Merged {
			files, err := s.git.treeFiles(ctx, b.Head)
			if err != nil {
				return err
			}
			for _, f := range files {
				if isDocPath(f) && !mainFiles[f] && !touchedOnMain(s.fileCommits[f], mainSet) {
					body, err := s.git.show(ctx, b.Head, f)
					if err != nil {
						return err
					}
					b.NewDocs = append(b.NewDocs, f)
					s.docs[f] = &rawDoc{Path: f, Branch: b.Name, Status: "clean", Content: body}
				}
			}
		}
		s.branches = append(s.branches, b)
	}
	return nil
}

// loadWorktrees compares the documents of each linked worktree with its HEAD (read-only: file reads and
// `git show`), so dirty documents are modified or untracked files.
func (s *source) loadWorktrees(ctx context.Context, fixtures *os.Root) error {
	wts, err := s.git.worktrees(ctx)
	if err != nil {
		return err
	}
	for _, w := range wts {
		if _, err := fixtures.Stat(w.Dir); err != nil {
			continue // the worktree directory is not part of this fixture checkout
		}
		files, err := s.git.treeFiles(ctx, w.Head)
		if err != nil {
			return err
		}
		inHead := map[string]bool{}
		for _, f := range files {
			inHead[f] = true
		}
		sub, err := fixtures.OpenRoot(w.Dir)
		if err != nil {
			return err
		}
		disk, walkErr := walkDocs(sub)
		_ = sub.Close()
		if walkErr != nil {
			return walkErr
		}
		wd := worktreeData{Name: w.Dir, Branch: w.Branch, Head: w.Head}
		for _, p := range disk {
			cur, err := fixtures.ReadFile(path.Join(w.Dir, p))
			if err != nil {
				return err
			}
			if inHead[p] {
				old, err := s.git.show(ctx, w.Head, p)
				if err != nil {
					return err
				}
				if bytes.Equal(old, cur) {
					continue
				}
				if d, ok := s.docs[p]; ok {
					d.Status = "modified"
				}
			} else {
				if d, ok := s.docs[p]; ok {
					d.Status = "untracked"
				} else {
					s.docs[p] = &rawDoc{Path: p, Branch: w.Branch, Status: "untracked", Content: cur}
				}
			}
			wd.DirtyDocs = append(wd.DirtyDocs, p)
		}
		sort.Strings(wd.DirtyDocs)
		s.worktrees = append(s.worktrees, wd)
	}
	return nil
}

func walkDocs(root *os.Root) ([]string, error) {
	var out []string
	var walk func(dir string) error
	walk = func(dir string) error {
		f, err := root.Open(dir)
		if err != nil {
			return err
		}
		entries, err := f.ReadDir(-1)
		_ = f.Close()
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.Name() == ".git" {
				continue
			}
			p := path.Join(dir, e.Name())
			if e.IsDir() {
				if err := walk(p); err != nil {
					return err
				}
			} else if isDocPath(p) {
				out = append(out, strings.TrimPrefix(p, "./"))
			}
		}
		return nil
	}
	if err := walk("."); err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// loadDeleted adds docs that were deleted from main's history, with the content of their last version.
func (s *source) loadDeleted(ctx context.Context) error {
	for i := range s.commits {
		c := &s.commits[i]
		for _, ch := range c.Changes {
			if ch.Status != "D" || !isDocPath(ch.Path) || s.files[ch.Path] || len(c.Parents) == 0 {
				continue
			}
			if _, dup := s.docs[ch.Path]; dup {
				continue
			}
			body, err := s.git.show(ctx, c.Parents[0], ch.Path)
			if err != nil {
				return err
			}
			s.docs[ch.Path] = &rawDoc{Path: ch.Path, Branch: s.defaultName, Status: "clean", Content: body, Deleted: true, DeletedIn: c.Hash}
		}
	}
	return nil
}

func joinRoot(r *os.Root, name string) string {
	return path.Join(r.Name(), name)
}

// touchedOnMain reports whether any of the commits is reachable from the default branch, which means a file
// absent from main's tip was deleted there rather than created on the branch.
func touchedOnMain(commits []string, mainSet map[string]bool) bool {
	for _, h := range commits {
		if mainSet[h] {
			return true
		}
	}
	return false
}
