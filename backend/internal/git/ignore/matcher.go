package ignore

import (
	"io"
	"io/fs"
	"path"
	"strings"
	"sync"
	"time"
)

// maxIgnoreFile bounds how much of one ignore file is read (S10); a larger file is read up to this and the rest is
// dropped.
const maxIgnoreFile = 1 << 20

// Options configures a Matcher. The zero value is right for plain folders.
type Options struct {
	// Names are the ignore file names read in every directory, in increasing precedence. Nil means
	// ".gitignore", ".plumbignore".
	Names []string
	// FoldCase makes patterns match ASCII letters case-insensitively (git's core.ignorecase). Plain folders on a
	// case-insensitive volume want it; the default is git's default on a case-sensitive one.
	FoldCase bool
	// NoBuiltin turns off AlwaysIgnored, leaving git's rules alone (the tests against git use it).
	NoBuiltin bool
}

// Matcher answers whether a path is ignored, reading ignore files from fsys on demand. Parsed files are cached per
// directory; Refresh makes the next calls re-check them against the file system, so an edit is seen.
type Matcher struct {
	fsys  fs.FS
	opts  Options
	names []string

	mu    sync.Mutex
	gen   uint64
	cache map[string]*dirRules
}

type stamp struct {
	exists bool
	size   int64
	mod    time.Time
}

type dirRules struct {
	gen    uint64
	stamps []stamp
	rules  []rule // the files' rules concatenated in name order, so the last match wins
}

// New returns a Matcher over fsys, whose root is the folder (os.Root.FS() keeps reads inside it).
func New(fsys fs.FS, opts Options) *Matcher {
	m := &Matcher{fsys: fsys, opts: opts, gen: 1, cache: map[string]*dirRules{}}
	m.names = opts.Names
	if m.names == nil {
		m.names = []string{".gitignore", ".plumbignore"}
	}
	return m
}

// Refresh makes the next questions re-stat the ignore files they use. Call it before a batch of questions when the
// folder may have changed since the last one.
func (m *Matcher) Refresh() {
	m.mu.Lock()
	m.gen++
	m.mu.Unlock()
}

// Ignored reports whether the slash-separated path, relative to the folder, is ignored: it, or any directory above
// it, is matched by an ignore rule (the last matching rule of the deepest ignore file wins; a negation cannot
// re-include a path below an ignored directory) or is AlwaysIgnored. isDir says the path is a directory.
func (m *Matcher) Ignored(p string, isDir bool) bool {
	parts := strings.Split(p, "/")
	for i := 1; i < len(parts); i++ {
		if m.IgnoredEntry(strings.Join(parts[:i], "/"), true) {
			return true
		}
	}
	return m.IgnoredEntry(p, isDir)
}

// IgnoredEntry is Ignored for a caller that has already established that every directory above p is not ignored
// (a walker that does not descend into ignored directories).
func (m *Matcher) IgnoredEntry(p string, isDir bool) bool {
	if !m.opts.NoBuiltin && AlwaysIgnored(p, isDir) {
		return true
	}
	dir := path.Dir(p)
	if dir == "." {
		dir = ""
	}
	for {
		rules := m.rulesIn(dir)
		rel := p
		if dir != "" {
			rel = p[len(dir)+1:]
		}
		for i := len(rules) - 1; i >= 0; i-- {
			if rules[i].matches(rel, isDir, m.opts.FoldCase) {
				return !rules[i].negate
			}
		}
		if dir == "" {
			return false
		}
		dir = path.Dir(dir)
		if dir == "." {
			dir = ""
		}
	}
}

// rulesIn returns the rules of the ignore files in dir ("" is the folder itself), loading them when they are not
// cached or have changed since the last Refresh.
func (m *Matcher) rulesIn(dir string) []rule {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.cache[dir]
	if e != nil && e.gen == m.gen {
		return e.rules
	}
	stamps := make([]stamp, len(m.names))
	for i, name := range m.names {
		stamps[i] = m.stat(path.Join(dir, name))
	}
	if e != nil && sameStamps(e.stamps, stamps) {
		e.gen = m.gen
		return e.rules
	}
	var rules []rule
	for i, name := range m.names {
		if !stamps[i].exists {
			continue
		}
		data, err := m.read(path.Join(dir, name))
		if err != nil {
			// git warns about an unreadable ignore file and carries on without it; so do we.
			continue
		}
		rules = append(rules, parseFile(data)...)
	}
	m.cache[dir] = &dirRules{gen: m.gen, stamps: stamps, rules: rules}
	return rules
}

// stat describes an ignore file. Only a regular file counts: a symlink is not followed (git refuses it too).
func (m *Matcher) stat(name string) stamp {
	info, err := fs.Lstat(m.fsys, name)
	if err != nil || !info.Mode().IsRegular() {
		return stamp{}
	}
	return stamp{exists: true, size: info.Size(), mod: info.ModTime()}
}

func (m *Matcher) read(name string) ([]byte, error) {
	f, err := m.fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, maxIgnoreFile))
}

func sameStamps(a, b []stamp) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].exists != b[i].exists || a[i].size != b[i].size || !a[i].mod.Equal(b[i].mod) {
			return false
		}
	}
	return true
}
