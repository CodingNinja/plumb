package links

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/linkres"
	"plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/store"
)

// fileEntry is what the oracle keeps of one tree file. No blob bodies, no names beyond the interned path.
type fileEntry struct {
	av        linkres.Availability
	oid       core.ContentOID
	knowledge bool
}

// oracle implements linkres.Oracle for one snapshot, in memory. The tree is loaded up front from the effective
// files; documents, anchors, symbols, facts and rename successors are looked up lazily and cached, because the
// Oracle methods are pure lookups without a context. A failed lookup is remembered in err (the first one) and
// answers as "nothing there"; the pass checks err after each batch and writes nothing from a failed one.
type oracle struct {
	ctx  context.Context
	d    *Deps
	key  store.SnapshotKey
	base *store.SnapshotKey

	files map[string]fileEntry
	dirs  map[string]struct{}
	// ignored are the on-disk, git-ignored files (snapshot_files.ignored_untracked): not tree files. anyIgnored says
	// the effective files flagged any, before the ignore oracle confirmed them.
	ignored    map[string]struct{}
	anyIgnored bool
	// docFirst maps a knowledge content to the first (smallest) path that has it; docOrder lists them by path.
	docFirst map[core.ContentOID]string
	docOrder []core.ContentOID
	// anyFirst maps any content to its first path (symbol keys carry a path).
	anyFirst map[core.ContentOID]string
	// own are the paths of the overlay's own rows (tombstones included); nil for a full snapshot.
	own map[string]struct{}

	lower     map[string][]string // lazy: lower-cased path -> paths
	byName    map[string][]string // lazy: base name -> paths
	byStem    map[string][]string // lazy: knowledge stem -> paths
	defTree   map[string]struct{} // lazy: paths of the default snapshot
	docUIDs   map[string]string
	anchors   map[core.ContentOID]map[string]struct{}
	anchored  map[core.ContentOID]bool
	symbols   map[string][]string
	successor map[string]string
	cmds      *linkres.Commands

	err error
}

// fail records the first lookup error.
func (o *oracle) fail(err error) {
	if err != nil && o.err == nil {
		o.err = err
	}
}

func availability(a repo.Availability) linkres.Availability {
	switch a {
	case repo.NotCheckedOut, repo.OfflineVolume: // an unmounted volume is never "deleted"
		return linkres.NotCheckedOut
	case repo.Dataless:
		return linkres.Dataless
	case repo.BlobUnavailable:
		return linkres.BlobUnavailable
	default:
		return linkres.OnDisk
	}
}

// newOracle loads the effective files of key.
func newOracle(ctx context.Context, d *Deps, key store.SnapshotKey, base *store.SnapshotKey) (*oracle, error) {
	o := &oracle{
		ctx: ctx, d: d, key: key, base: base,
		files: map[string]fileEntry{}, dirs: map[string]struct{}{}, ignored: map[string]struct{}{},
		docFirst: map[core.ContentOID]string{}, anyFirst: map[core.ContentOID]string{},
		docUIDs: map[string]string{}, anchors: map[core.ContentOID]map[string]struct{}{},
		anchored: map[core.ContentOID]bool{}, symbols: map[string][]string{}, successor: map[string]string{},
	}
	for f, err := range d.Overlays.EffectiveFiles(ctx, key) {
		if err != nil {
			return nil, err
		}
		p := f.Path.String()
		if f.IgnoredUntracked {
			o.ignored[p], o.anyIgnored = struct{}{}, true
			continue
		}
		o.addFile(p, &f)
	}
	if err := o.confirmIgnored(); err != nil {
		return nil, err
	}
	if base != nil {
		rows, err := all(func(pg store.Page) ([]store.SnapshotFile, store.Cursor, error) {
			return d.Overlays.OverlayRows(ctx, key, pg)
		})
		if err != nil {
			return nil, err
		}
		o.own = make(map[string]struct{}, len(rows))
		for i := range rows {
			o.own[rows[i].Path.String()] = struct{}{}
		}
	}
	return o, nil
}

func (o *oracle) addFile(p string, f *store.SnapshotFile) {
	e := fileEntry{av: availability(f.Availability), oid: f.Content, knowledge: f.Kind == store.FileKnowledge}
	o.files[p] = e
	for dir := path.Dir(p); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if _, ok := o.dirs[dir]; ok {
			break
		}
		o.dirs[dir] = struct{}{}
	}
	if f.Content.IsZero() {
		return
	}
	if _, ok := o.anyFirst[f.Content]; !ok {
		o.anyFirst[f.Content] = p
	}
	if e.knowledge {
		if _, ok := o.docFirst[f.Content]; !ok {
			o.docFirst[f.Content] = p
			o.docOrder = append(o.docOrder, f.Content)
		}
	}
}

// confirmIgnored asks the ignore oracle whether the on-disk ignored files of a worktree snapshot are still ignored
// (a .gitignore edit since the index would make them ordinary untracked files). Those that are not join the tree.
// The oracle is optional; without it the index's flag stands.
func (o *oracle) confirmIgnored() error {
	if o.d.Ignore == nil || o.key.Kind != store.SnapshotWorktree || len(o.ignored) == 0 {
		return nil
	}
	paths := slices.Sorted(maps.Keys(o.ignored))
	for chunk := range slices.Chunk(paths, ignoreBatch) {
		rps := make([]core.RepoPath, len(chunk))
		for i, p := range chunk {
			rp, err := core.ParseRepoPath(p)
			if err != nil {
				return err
			}
			rps[i] = rp
		}
		res, err := o.d.Ignore.Ignored(o.ctx, o.key.Name, rps)
		if err != nil {
			return err
		}
		if len(res) != len(chunk) {
			return errors.New("links: ignore oracle answered for the wrong number of paths")
		}
		for i, p := range chunk {
			if !res[i] {
				delete(o.ignored, p)
				o.addFile(p, &store.SnapshotFile{Path: rps[i], Availability: repo.Present})
			}
		}
	}
	return nil
}

// ignoreBatch bounds one ignore-oracle call (S10).
const ignoreBatch = 500

// InTree implements linkres.Oracle.
func (o *oracle) InTree(p string) (linkres.Availability, bool) {
	e, ok := o.files[p]
	return e.av, ok
}

// IsDir implements linkres.Oracle.
func (o *oracle) IsDir(p string) bool {
	_, ok := o.dirs[strings.TrimRight(p, "/")]
	return ok
}

// DirEndingWith reports whether some folder's path ends with suffix on a path-component boundary (a folder mentioned
// from below the root).
func (o *oracle) DirEndingWith(suffix string) bool {
	suffix = strings.Trim(suffix, "/")
	if suffix == "" {
		return false
	}
	for d := range o.dirs {
		if strings.HasSuffix(d, "/"+suffix) {
			return true
		}
	}
	return false
}

// CaseFold implements linkres.Oracle.
func (o *oracle) CaseFold(p string) []string {
	if o.lower == nil {
		o.lower = make(map[string][]string, len(o.files))
		for f := range o.files {
			k := strings.ToLower(f)
			o.lower[k] = append(o.lower[k], f)
		}
	}
	return o.lower[strings.ToLower(p)]
}

// DefaultTreeHasExact implements linkres.Oracle.
func (o *oracle) DefaultTreeHasExact(p string) bool {
	if o.key == o.d.Default {
		_, ok := o.files[p]
		return ok
	}
	if o.defTree == nil {
		o.defTree = map[string]struct{}{}
		for f, err := range o.d.Overlays.EffectiveFiles(o.ctx, o.d.Default) {
			if err != nil {
				o.fail(err)
				break
			}
			o.defTree[f.Path.String()] = struct{}{}
		}
	}
	_, ok := o.defTree[p]
	return ok
}

// IgnoredOnDisk implements linkres.Oracle.
func (o *oracle) IgnoredOnDisk(p string) bool {
	_, ok := o.ignored[p]
	return ok
}

// anchorSet returns the heading anchors of a stored content; ok is false when the content has none stored.
func (o *oracle) anchorSet(oid core.ContentOID) (map[string]struct{}, bool) {
	if set, ok := o.anchors[oid]; ok {
		return set, o.anchored[oid]
	}
	o.anchors[oid] = nil
	if _, err := o.d.Content.Content(o.ctx, oid); err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			o.fail(err)
		}
		return nil, false
	}
	secs, err := all(func(pg store.Page) ([]store.SectionRecord, store.Cursor, error) {
		return o.d.Content.Sections(o.ctx, oid, pg)
	})
	if err != nil {
		o.fail(err)
		return nil, false
	}
	set := make(map[string]struct{}, len(secs))
	for i := range secs {
		if secs[i].Anchor != "" {
			set[secs[i].Anchor] = struct{}{}
		}
	}
	// A knowledge file without a single heading is not treated as anchored: the adapter may not read it as
	// markdown, and a missing_anchor there would be a guess (P7: precision over recall).
	o.anchors[oid], o.anchored[oid] = set, len(set) > 0
	return set, len(set) > 0
}

// Anchors implements linkres.Oracle.
func (o *oracle) Anchors(p string) (map[string]struct{}, bool) {
	e, ok := o.files[p]
	if !ok || !e.knowledge || e.oid.IsZero() {
		return nil, false
	}
	return o.anchorSet(e.oid)
}

// DocAt implements linkres.Oracle.
func (o *oracle) DocAt(p string) string {
	if uid, ok := o.docUIDs[p]; ok {
		return uid
	}
	uid := ""
	if e, ok := o.files[p]; ok && e.knowledge {
		key := o.key
		if _, mine := o.own[p]; o.base != nil && !mine {
			key = *o.base
		}
		if rp, err := core.ParseRepoPath(p); err == nil {
			rec, err := o.d.Docs.DocumentAt(o.ctx, key, rp)
			switch {
			case err == nil:
				uid = rec.Doc.String()
			case !errors.Is(err, store.ErrNotFound):
				o.fail(err)
			}
		}
	}
	o.docUIDs[p] = uid
	return uid
}

func (o *oracle) buildStems() {
	o.byStem = map[string][]string{}
	for p, e := range o.files {
		if e.knowledge {
			b := path.Base(p)
			stem := strings.TrimSuffix(b, path.Ext(b))
			o.byStem[stem] = append(o.byStem[stem], p)
		}
	}
}

// Stems implements linkres.Oracle: exact stem matches, else case-insensitive ones.
func (o *oracle) Stems(stem string) []string {
	if o.byStem == nil {
		o.buildStems()
	}
	if got := o.byStem[stem]; len(got) > 0 {
		return got
	}
	var out []string
	for _, s := range slices.Sorted(maps.Keys(o.byStem)) {
		if strings.EqualFold(s, stem) {
			out = append(out, o.byStem[s]...)
		}
	}
	return out
}

// RenameSuccessor implements linkres.Oracle.
func (o *oracle) RenameSuccessor(p string) (string, bool) {
	if s, ok := o.successor[p]; ok {
		return s, s != ""
	}
	s := ""
	if rp, err := core.ParseRepoPath(p); err == nil {
		next, ok, err := o.d.Docs.RenameSuccessor(o.ctx, rp)
		o.fail(err)
		if ok {
			s = next.String()
		}
	}
	o.successor[p] = s
	return s, s != ""
}

// SymbolsNamed implements linkres.Oracle: the keys of the symbols called name in this snapshot's contents.
func (o *oracle) SymbolsNamed(name string) []string {
	if keys, ok := o.symbols[name]; ok {
		return keys
	}
	recs, err := all(func(pg store.Page) ([]store.SymbolRecord, store.Cursor, error) {
		return o.d.Content.SymbolsNamed(o.ctx, name, pg)
	})
	o.fail(err)
	type qn struct {
		oid  core.ContentOID
		name string
	}
	count := map[qn]int{}
	for i := range recs {
		count[qn{recs[i].ContentOID, recs[i].QualifiedName}]++
	}
	var keys []string
	for i := range recs {
		r := &recs[i]
		p, ok := o.anyFirst[r.ContentOID]
		if !ok {
			continue // a symbol of a content this snapshot does not show
		}
		rp, err := core.ParseRepoPath(p)
		if err != nil {
			continue
		}
		keys = append(keys, contract.SymbolKey(rp, r.QualifiedName, r.SignatureHash, count[qn{r.ContentOID, r.QualifiedName}] > 1))
	}
	o.symbols[name] = keys
	return keys
}

// Commands implements linkres.Oracle: the command facts of the snapshot (an overlay without facts of its own
// shows its base's).
func (o *oracle) Commands() linkres.Commands {
	if o.cmds != nil {
		return *o.cmds
	}
	facts, err := o.facts(o.key)
	if err == nil && len(facts) == 0 && o.base != nil {
		facts, err = o.facts(*o.base)
	}
	o.fail(err)
	var c linkres.Commands
	managers := map[string]struct{}{}
	for i := range facts {
		k, v := facts[i].Key, facts[i].Value
		switch {
		case strings.HasPrefix(k, "script:"):
			c.Scripts = append(c.Scripts, strings.TrimPrefix(k, "script:"))
		case strings.HasPrefix(k, "make:"):
			c.MakeTargets = append(c.MakeTargets, strings.TrimPrefix(k, "make:"))
		case strings.HasPrefix(k, "just:"):
			c.JustTargets = append(c.JustTargets, strings.TrimPrefix(k, "just:"))
		case k == "package_manager" && slices.Contains([]string{"npm", "pnpm", "yarn", "bun"}, v):
			managers[v] = struct{}{}
		}
	}
	if len(managers) == 1 { // several JavaScript package managers in one repository: no verdict
		for m := range managers {
			c.PackageManager = m
		}
	}
	o.cmds = &c
	return c
}

func (o *oracle) facts(key store.SnapshotKey) ([]store.FactRecord, error) {
	return all(func(pg store.Page) ([]store.FactRecord, store.Cursor, error) {
		return o.d.Content.Facts(o.ctx, key, pg)
	})
}

// PathsEndingWith implements linkres.Oracle.
func (o *oracle) PathsEndingWith(suffix string) []string {
	if o.byName == nil {
		o.byName = make(map[string][]string, len(o.files))
		for p := range o.files {
			b := path.Base(p)
			o.byName[b] = append(o.byName[b], p)
		}
	}
	var out []string
	for _, p := range o.byName[path.Base(suffix)] {
		if p == suffix || strings.HasSuffix(p, "/"+suffix) {
			out = append(out, p)
		}
	}
	return out
}

// all pages through a list to its end.
func all[T any](list func(store.Page) ([]T, store.Cursor, error)) ([]T, error) {
	var out []T
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := list(page)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}
