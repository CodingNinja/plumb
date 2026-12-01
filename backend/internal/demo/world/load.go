package world

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"time"
)

// ManifestKind is the kind a demo manifest must carry.
const ManifestKind = "plumb-demo"

// SupportedVersion is the world_version this package reads.
const SupportedVersion = 1

// File names below fixtures-demo/.
const (
	ManifestFile  = "manifest.json"
	WorldDir      = "world"
	DocsDir       = "docs" // raw markdown below world/
	ReposFile     = "repos.json"
	DocsFile      = "docs.json"
	LinksFile     = "links.json"
	HistoryFile   = "history.json"
	FindingsFile  = "findings.json"
	ClaimsFile    = "claims.json"
	SessionsFile  = "sessions.json"
	ScopesFile    = "scopes.json"
	JudgmentsFile = "judgments.json"
	TodayFile     = "today.json"
	NotesFile     = "notifications.json"
)

// Today is the content of today.json.
type Today struct {
	Items     []Item         `json:"items"`
	Summaries []TodaySummary `json:"summaries"`
}

// World is a loaded, validated demo world with indexes by id.
type World struct {
	Manifest      Manifest
	Repos         []Repo
	Docs          []Doc
	Links         []Link
	History       History
	Findings      []Finding
	Claims        []Claim
	Sessions      []Session
	Scopes        []Scope
	Judgments     []Judgment
	Items         []Item
	Summaries     []TodaySummary
	Notifications []Notification

	root      *os.Root
	repoByID  map[string]int
	docByID   map[string]int
	docByPath map[string]int // repoID + "\x00" + path
	findByID  map[string]int
	itemByID  map[string]int
	sessByID  map[string]int
	claimByID map[string]int
	scopeByID map[string]int
}

// Load reads and validates the world below root, the fixtures-demo directory. The returned World keeps root
// open for Source; the caller owns root and must keep it open while using Source.
func Load(root *os.Root) (*World, error) {
	w := &World{root: root}
	if err := readJSON(root, ManifestFile, &w.Manifest); err != nil {
		return nil, err
	}
	var today Today
	files := []struct {
		name string
		into any
	}{
		{ReposFile, &w.Repos},
		{DocsFile, &w.Docs},
		{LinksFile, &w.Links},
		{HistoryFile, &w.History},
		{FindingsFile, &w.Findings},
		{ClaimsFile, &w.Claims},
		{SessionsFile, &w.Sessions},
		{ScopesFile, &w.Scopes},
		{JudgmentsFile, &w.Judgments},
		{TodayFile, &today},
		{NotesFile, &w.Notifications},
	}
	for _, f := range files {
		if err := readJSON(root, path.Join(WorldDir, f.name), f.into); err != nil {
			return nil, err
		}
	}
	w.Items, w.Summaries = today.Items, today.Summaries
	if err := w.index(); err != nil {
		return nil, err
	}
	if err := w.validate(); err != nil {
		return nil, err
	}
	return w, nil
}

func readJSON(root *os.Root, name string, into any) error {
	data, err := root.ReadFile(name)
	if err != nil {
		return fmt.Errorf("world: read %s: %w", name, err)
	}
	if err := json.Unmarshal(data, into, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("world: decode %s: %w", name, err)
	}
	return nil
}

func indexIDs[T any](kind string, rows []T, id func(*T) string) (map[string]int, error) {
	m := make(map[string]int, len(rows))
	for i := range rows {
		k := id(&rows[i])
		if k == "" {
			return nil, fmt.Errorf("world: %s %d has no id", kind, i)
		}
		if _, dup := m[k]; dup {
			return nil, fmt.Errorf("world: duplicate %s id %s", kind, k)
		}
		m[k] = i
	}
	return m, nil
}

func (w *World) index() error {
	var err error
	if w.repoByID, err = indexIDs("repo", w.Repos, func(r *Repo) string { return r.ID }); err != nil {
		return err
	}
	if w.docByID, err = indexIDs("doc", w.Docs, func(d *Doc) string { return d.ID }); err != nil {
		return err
	}
	if w.findByID, err = indexIDs("finding", w.Findings, func(f *Finding) string { return f.ID }); err != nil {
		return err
	}
	if w.itemByID, err = indexIDs("item", w.Items, func(i *Item) string { return i.ID }); err != nil {
		return err
	}
	if w.sessByID, err = indexIDs("session", w.Sessions, func(s *Session) string { return s.ID }); err != nil {
		return err
	}
	if w.claimByID, err = indexIDs("claim", w.Claims, func(c *Claim) string { return c.ID }); err != nil {
		return err
	}
	if w.scopeByID, err = indexIDs("scope", w.Scopes, func(s *Scope) string { return s.ID }); err != nil {
		return err
	}
	if _, err = indexIDs("link", w.Links, func(l *Link) string { return l.ID }); err != nil {
		return err
	}
	if _, err = indexIDs("judgment", w.Judgments, func(j *Judgment) string { return j.ID }); err != nil {
		return err
	}
	if _, err = indexIDs("notification", w.Notifications, func(n *Notification) string { return n.ID }); err != nil {
		return err
	}
	w.docByPath = make(map[string]int, len(w.Docs))
	for i := range w.Docs {
		k := w.Docs[i].RepoID + "\x00" + w.Docs[i].Path
		if _, dup := w.docByPath[k]; dup {
			return fmt.Errorf("world: duplicate doc path %s in repo %s", w.Docs[i].Path, w.Docs[i].RepoID)
		}
		w.docByPath[k] = i
	}
	return nil
}

// Repo returns the repo with the given id.
func (w *World) Repo(id string) (*Repo, bool) { return lookup(w.Repos, w.repoByID, id) }

// Doc returns the doc with the given id.
func (w *World) Doc(id string) (*Doc, bool) { return lookup(w.Docs, w.docByID, id) }

// Finding returns the finding with the given id.
func (w *World) Finding(id string) (*Finding, bool) { return lookup(w.Findings, w.findByID, id) }

// Item returns the Today item with the given id.
func (w *World) Item(id string) (*Item, bool) { return lookup(w.Items, w.itemByID, id) }

// Session returns the session with the given id.
func (w *World) Session(id string) (*Session, bool) { return lookup(w.Sessions, w.sessByID, id) }

// Claim returns the claim with the given id.
func (w *World) Claim(id string) (*Claim, bool) { return lookup(w.Claims, w.claimByID, id) }

// Scope returns the scope with the given id.
func (w *World) Scope(id string) (*Scope, bool) { return lookup(w.Scopes, w.scopeByID, id) }

// DocByPath returns the doc of a repo at a path.
func (w *World) DocByPath(repoID, p string) (*Doc, bool) {
	i, ok := w.docByPath[repoID+"\x00"+p]
	if !ok {
		return nil, false
	}
	return &w.Docs[i], true
}

func lookup[T any](rows []T, idx map[string]int, id string) (*T, bool) {
	i, ok := idx[id]
	if !ok {
		return nil, false
	}
	return &rows[i], true
}

// ErrNoSource reports a doc whose raw markdown is not committed (only the reader set has it).
var ErrNoSource = errors.New("world: doc has no committed source")

// Source returns the raw markdown of a doc of the reader set.
func (w *World) Source(docID string) ([]byte, error) {
	d, ok := w.Doc(docID)
	if !ok {
		return nil, fmt.Errorf("world: unknown doc %s", docID)
	}
	if d.Source == "" {
		return nil, fmt.Errorf("%w: %s", ErrNoSource, d.Path)
	}
	return w.root.ReadFile(path.Join(WorldDir, DocsDir, d.Source))
}

func (w *World) validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf("world: "+format, args...)) }
	m := w.Manifest
	if m.Kind != ManifestKind {
		add("manifest kind %q, want %q", m.Kind, ManifestKind)
	}
	if m.WorldVersion != SupportedVersion {
		add("world_version %d, want %d", m.WorldVersion, SupportedVersion)
	}
	if _, offset := m.AsOf.Zone(); m.AsOf.IsZero() || offset != 0 {
		add("as_of must be an explicit UTC instant, got %s", m.AsOf.Format(time.RFC3339))
	}
	repo := func(owner, id string) {
		if _, ok := w.Repo(id); !ok {
			add("%s references unknown repo %s", owner, id)
		}
	}
	for i := range w.Docs {
		d := &w.Docs[i]
		repo("doc "+d.ID, d.RepoID)
		if err := checkFreshness(d); err != nil {
			add("doc %s (%s): %v", d.ID, d.Path, err)
		}
		if d.Source != "" {
			if _, err := w.root.Stat(path.Join(WorldDir, DocsDir, d.Source)); err != nil {
				add("doc %s source %s: %v", d.ID, d.Source, err)
			}
		}
		if d.Authority.SupersedBy != "" {
			if _, ok := w.DocByPath(d.RepoID, d.Authority.SupersedBy); !ok {
				add("doc %s superseded_by unknown path %s", d.ID, d.Authority.SupersedBy)
			}
		}
	}
	for i := range w.Links {
		l := &w.Links[i]
		repo("link "+l.ID, l.RepoID)
		if d, ok := w.Doc(l.FromDoc); !ok || d.RepoID != l.RepoID {
			add("link %s from_doc %s is not a doc of repo %s", l.ID, l.FromDoc, l.RepoID)
		}
		if l.ToDoc != "" {
			if _, ok := w.Doc(l.ToDoc); !ok {
				add("link %s to_doc %s does not exist", l.ID, l.ToDoc)
			}
		}
	}
	commits := make(map[string]bool, len(w.History.Commits))
	for i := range w.History.Commits {
		c := &w.History.Commits[i]
		repo("commit "+c.Hash, c.RepoID)
		commits[c.RepoID+"\x00"+c.Hash] = true
	}
	for i := range w.History.Changes {
		c := &w.History.Changes[i]
		if d, ok := w.Doc(c.DocID); !ok || d.RepoID != c.RepoID {
			add("history row %d doc %s is not a doc of repo %s", i, c.DocID, c.RepoID)
		}
		if !commits[c.RepoID+"\x00"+c.Commit] {
			add("history row %d commit %s is not in the repo's commits", i, c.Commit)
		}
	}
	for i := range w.Repos {
		r := &w.Repos[i]
		for _, wt := range r.Worktrees {
			for _, p := range wt.DirtyDocs {
				if _, ok := w.DocByPath(r.ID, p); !ok {
					add("repo %s worktree %s dirty doc %s is not a doc", r.Name, wt.Name, p)
				}
			}
		}
	}
	for i := range w.Findings {
		f := &w.Findings[i]
		repo("finding "+f.ID, f.RepoID)
		if d, ok := w.Doc(f.SubjectID); !ok {
			add("finding %s subject doc %s does not exist", f.ID, f.SubjectID)
		} else if d.RepoID != f.RepoID || d.Path != f.SubjectPath {
			add("finding %s subject %s does not match doc %s", f.ID, f.SubjectPath, d.Path)
		}
		if f.ScopeID != "" {
			if _, ok := w.Scope(f.ScopeID); !ok {
				add("finding %s scope %s does not exist", f.ID, f.ScopeID)
			}
		}
		for _, id := range f.RelatedDocIDs {
			if _, ok := w.Doc(id); !ok {
				add("finding %s related doc %s does not exist", f.ID, id)
			}
		}
		if len(f.Evidence) == 0 {
			add("finding %s has no evidence (there is no finding without evidence)", f.ID)
		}
		if f.AI != nil && f.AI.Basis != BasisHypothesis {
			add("finding %s AI line must have basis hypothesis", f.ID)
		}
	}
	for i := range w.Claims {
		c := &w.Claims[i]
		repo("claim "+c.ID, c.RepoID)
		if _, ok := w.Doc(c.DocID); !ok {
			add("claim %s doc %s does not exist", c.ID, c.DocID)
		}
		for _, id := range c.FindingIDs {
			if _, ok := w.Finding(id); !ok {
				add("claim %s finding %s does not exist", c.ID, id)
			}
		}
	}
	for i := range w.Sessions {
		s := &w.Sessions[i]
		repo("session "+s.ID, s.RepoID)
		for _, sd := range s.Docs {
			if _, ok := w.Doc(sd.DocID); !ok {
				add("session %s doc %s does not exist", s.ID, sd.DocID)
			}
		}
		for _, r := range s.Reads {
			if _, ok := w.Doc(r.DocID); !ok {
				add("session %s read doc %s does not exist", s.ID, r.DocID)
			}
		}
	}
	for i := range w.Scopes {
		s := &w.Scopes[i]
		repo("scope "+s.ID, s.RepoID)
		if s.DocID != "" {
			if _, ok := w.Doc(s.DocID); !ok {
				add("scope %s doc %s does not exist", s.ID, s.DocID)
			}
		}
	}
	for i := range w.Judgments {
		j := &w.Judgments[i]
		repo("judgment "+j.ID, j.RepoID)
		if _, ok := w.Doc(j.DocID); !ok {
			add("judgment %s doc %s does not exist", j.ID, j.DocID)
		}
	}
	for i := range w.Items {
		it := &w.Items[i]
		repo("item "+it.ID, it.RepoID)
		if d, ok := w.Doc(it.SubjectID); !ok {
			add("item %s subject doc %s does not exist", it.ID, it.SubjectID)
		} else if d.RepoID != it.RepoID {
			add("item %s subject %s belongs to another repo", it.ID, d.Path)
		}
		if it.FindingID != "" {
			if _, ok := w.Finding(it.FindingID); !ok {
				add("item %s finding %s does not exist", it.ID, it.FindingID)
			}
		}
		if it.SessionID != "" {
			if _, ok := w.Session(it.SessionID); !ok {
				add("item %s session %s does not exist", it.ID, it.SessionID)
			}
		}
		if it.AI != nil && it.AI.Basis != BasisHypothesis {
			add("item %s AI line must have basis hypothesis", it.ID)
		}
	}
	for i := range w.Summaries {
		if id := w.Summaries[i].RepoID; id != "" {
			repo("summary", id)
		}
	}
	for i := range w.Notifications {
		n := &w.Notifications[i]
		if n.RepoID != "" {
			repo("notification "+n.ID, n.RepoID)
		}
		if n.ItemID != "" {
			if _, ok := w.Item(n.ItemID); !ok {
				add("notification %s item %s does not exist", n.ID, n.ItemID)
			}
		}
	}
	return errors.Join(errs...)
}

// checkFreshness verifies the arithmetic of 10.6: the score is 100 minus the contributions, rounded and clamped.
func checkFreshness(d *Doc) error {
	f := &d.Freshness
	switch f.Band {
	case BandUnknown, BandExempt:
		return nil
	case BandFresh, BandDrifting, BandStale:
	default:
		return fmt.Errorf("unknown freshness band %q", f.Band)
	}
	var sum float64
	for _, c := range f.Contributions {
		sum += c.Points
	}
	want := int(math.Max(0, math.Min(100, math.Round(100-sum))))
	if f.Score != want {
		return fmt.Errorf("freshness score %d, contributions give %d", f.Score, want)
	}
	band := BandStale
	switch {
	case f.Score >= 70:
		band = BandFresh
	case f.Score >= 40:
		band = BandDrifting
	}
	if band != f.Band {
		return fmt.Errorf("freshness score %d is band %s, not %s", f.Score, band, f.Band)
	}
	return nil
}

// RepoByName returns the repo with the given name.
func (w *World) RepoByName(name string) (*Repo, bool) {
	for i := range w.Repos {
		if w.Repos[i].Name == name {
			return &w.Repos[i], true
		}
	}
	return nil, false
}
