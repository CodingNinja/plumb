package reader

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// Resolver resolves links, images, wikilinks and mentions the way APP_DESIGN §10.5 describes, against the world's
// file set of one repository. Where the world has a link row for the same document and target, the row wins: the
// world states the status "exactly as it says".
type Resolver struct {
	repoID string
	docs   map[string]string   // path -> doc uid
	files  map[string]bool     // every known path, documents and code files
	lower  map[string]string   // lower-case path -> path
	stems  map[string][]string // lower-case file stem -> document paths
	rows   map[string]*world.Link
	byTgt  map[string]*world.Link // first row of a target, whichever document wrote it
	moved  map[string]string      // old path -> new path (renamed_to rows)
	syms   map[string]bool        // symbols the world knows exist
	// anchors reports the anchors of a document of the repository; false when its text is not known.
	anchors func(docPath string) (map[string]bool, bool)
}

// NewResolver builds the resolver of repoID. extra are code files the demo keeps text for.
func NewResolver(w *world.World, repoID string, extra []string, anchors func(string) (map[string]bool, bool)) *Resolver {
	r := &Resolver{
		repoID: repoID, docs: map[string]string{}, files: map[string]bool{}, lower: map[string]string{},
		stems: map[string][]string{}, rows: map[string]*world.Link{}, byTgt: map[string]*world.Link{},
		moved: map[string]string{}, syms: map[string]bool{}, anchors: anchors,
	}
	add := func(p string) {
		if p == "" || r.files[p] {
			return
		}
		r.files[p] = true
		r.lower[strings.ToLower(p)] = p
	}
	for i := range w.Docs {
		d := &w.Docs[i]
		if d.RepoID != repoID {
			continue
		}
		add(d.Path)
		r.docs[d.Path] = d.ID
		if strings.HasSuffix(strings.ToLower(d.Path), ".md") {
			stem := strings.ToLower(strings.TrimSuffix(path.Base(d.Path), path.Ext(d.Path)))
			r.stems[stem] = append(r.stems[stem], d.Path)
		}
	}
	for i := range w.Links {
		l := &w.Links[i]
		if l.RepoID != repoID {
			continue
		}
		r.rows[l.FromDoc+"\x00"+l.Target] = l
		if _, ok := r.byTgt[l.Target]; !ok {
			r.byTgt[l.Target] = l
		}
		if l.Status == world.LinkOK && l.Resolved != "" && l.Kind != world.LinkKindWikilink {
			add(l.Resolved)
		}
		if l.Status == world.LinkRenamed && l.RenamedTo != "" {
			r.moved[l.Resolved] = l.RenamedTo
		}
		if l.Kind == world.LinkKindMention && l.Status == world.LinkOK && !strings.ContainsAny(l.Target, "/.") {
			r.syms[l.Target] = true
		}
	}
	for _, p := range extra {
		add(p)
	}
	for _, v := range r.stems {
		slices.Sort(v)
	}
	return r
}

// statusOf maps a world link status to the protocol's.
func statusOf(s string) gen.LinkStatus {
	if s == world.LinkRenamed {
		return gen.LinkStatusRenamed
	}
	return gen.LinkStatus(s)
}

func (r *Resolver) fromRow(l *world.Link) gen.LinkResolution {
	res := gen.LinkResolution{Status: statusOf(l.Status), DocUID: l.ToDoc, Path: l.Resolved, Anchor: l.Anchor, RenamedTo: l.RenamedTo}
	if res.Path == "" && l.Kind != world.LinkKindMention || res.Path == "" && strings.ContainsAny(l.Target, "/.") {
		res.Path = l.Target
	}
	if l.Status == world.LinkExternal {
		res.URL = l.Target
		res.Path = ""
	}
	if l.Status == world.LinkMissingSymbol {
		res.Symbol = l.Target
		res.Path = ""
	}
	return res
}

var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// Link resolves target as written in the document docUID at fromPath (a link or an image).
func (r *Resolver) Link(docUID, fromPath, target string, own map[string]bool) gen.LinkResolution {
	if l, ok := r.rows[docUID+"\x00"+target]; ok {
		return r.fromRow(l)
	}
	if schemeRe.MatchString(target) || strings.HasPrefix(target, "//") {
		return gen.LinkResolution{Status: gen.LinkStatusExternalUnchecked, URL: target}
	}
	raw, anchor, _ := strings.Cut(target, "#")
	if q := strings.IndexByte(raw, '?'); q >= 0 {
		raw = raw[:q]
	}
	if dec, err := url.PathUnescape(raw); err == nil {
		raw = dec
	}
	if anchor != "" {
		if dec, err := url.PathUnescape(anchor); err == nil {
			anchor = dec
		}
	}
	if raw == "" { // "#anchor": the same document
		res := gen.LinkResolution{Status: gen.LinkStatusOk, DocUID: docUID, Path: fromPath, Anchor: anchor}
		if anchor != "" && own != nil && !own[anchor] {
			res.Status = gen.LinkStatusMissingAnchor
		}
		return res
	}
	var cand string
	if rooted, ok := strings.CutPrefix(raw, "/"); ok {
		cand = path.Clean(rooted)
	} else {
		cand = path.Join(path.Dir(fromPath), raw)
	}
	if cand == ".." || strings.HasPrefix(cand, "../") {
		return gen.LinkResolution{Status: gen.LinkStatusOutsideRepo, Path: raw}
	}
	return r.resolvePath(cand, anchor, true)
}

func (r *Resolver) resolvePath(cand, anchor string, lineage bool) gen.LinkResolution {
	switch {
	case r.files[cand]:
		res := gen.LinkResolution{Status: gen.LinkStatusOk, DocUID: r.docs[cand], Path: cand, Anchor: anchor}
		if anchor != "" {
			if set, known := r.anchors(cand); known && !set[anchor] {
				res.Status = gen.LinkStatusMissingAnchor
			}
		}
		return res
	case r.lower[strings.ToLower(cand)] != "":
		exact := r.lower[strings.ToLower(cand)]
		return gen.LinkResolution{Status: gen.LinkStatusCaseMismatch, DocUID: r.docs[exact], Path: exact, Anchor: anchor}
	case r.isDir(cand):
		return gen.LinkResolution{Status: gen.LinkStatusOk, Path: cand}
	case lineage && r.moved[cand] != "":
		return gen.LinkResolution{Status: gen.LinkStatusRenamed, Path: cand, RenamedTo: r.moved[cand], DocUID: r.docs[r.moved[cand]]}
	}
	return gen.LinkResolution{Status: gen.LinkStatusMissingFile, Path: cand, Anchor: anchor}
}

func (r *Resolver) isDir(cand string) bool {
	prefix := cand + "/"
	for p := range r.files {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// Wikilink resolves [[page#heading|alias]] by unique file stem.
func (r *Resolver) Wikilink(docUID, page, heading string) gen.LinkResolution {
	target := page
	if heading != "" {
		target += "#" + heading
	}
	if l, ok := r.rows[docUID+"\x00"+target]; ok {
		return r.fromRow(l)
	}
	cands := r.stems[strings.ToLower(strings.TrimSuffix(path.Base(page), path.Ext(page)))]
	switch len(cands) {
	case 0:
		return gen.LinkResolution{Status: gen.LinkStatusMissingFile, Path: page}
	case 1:
		res := r.resolvePath(cands[0], "", false)
		if heading != "" {
			res.Anchor = slugify(heading)
			if set, known := r.anchors(cands[0]); known && !set[res.Anchor] {
				res.Status = gen.LinkStatusMissingAnchor
			}
		}
		return res
	}
	return gen.LinkResolution{Status: gen.LinkStatusAmbiguous, Candidates: slices.Clone(cands)}
}

var (
	pathExtRe = regexp.MustCompile(`^[\w.@+-]+(/[\w.@+-]+)*\.(md|mdc|swift|c|h|cpp|hpp|ts|tsx|js|py|json|yaml|yml|toml|sh|svg|png|go|rs|kt|txt|lock|plist)(:\d+)?$`)
	symbolRe  = regexp.MustCompile(`^[A-Za-z_]\w*((\.|::)[A-Za-z_]\w*)*(\(\))?$`)
	commands  = []string{"make", "npm", "pnpm", "yarn", "swift", "cargo", "go", "git", "brew", "pip", "python", "xcodebuild", "node"}
)

// ClassifyCode says whether inline code names a repository path, a symbol or a command.
func (r *Resolver) ClassifyCode(code string) (gen.MentionKind, bool) {
	code = strings.TrimSpace(code)
	switch {
	case code == "":
		return "", false
	case strings.ContainsAny(code, " \t") && slices.Contains(commands, strings.Fields(code)[0]):
		return gen.MentionKindCommand, true
	case strings.ContainsAny(code, " \t"):
		return "", false
	case pathExtRe.MatchString(code) || (strings.Contains(code, "/") && r.files[code]):
		return gen.MentionKindPath, true
	case symbolRe.MatchString(code) && (strings.HasSuffix(code, "()") || strings.Contains(code, "::") || strings.Contains(code, ".") || r.syms[code]):
		return gen.MentionKindSymbol, true
	case r.syms[code]:
		return gen.MentionKindSymbol, true
	}
	return "", false
}

// Mention resolves a path, symbol or command mention written in docUID.
func (r *Resolver) Mention(docUID string, kind gen.MentionKind, text string) gen.LinkResolution {
	text = strings.TrimSpace(text)
	res := r.mention(docUID, kind, text)
	switch {
	case kind == gen.MentionKindSymbol && res.Symbol == "":
		res.Symbol = text
	case kind == gen.MentionKindPath && res.Path == "":
		res.Path = text
	}
	return res
}

func (r *Resolver) mention(docUID string, kind gen.MentionKind, text string) gen.LinkResolution {
	if l, ok := r.rows[docUID+"\x00"+text]; ok {
		return r.fromRow(l)
	}
	if l, ok := r.byTgt[text]; ok && l.Kind == world.LinkKindMention {
		return r.fromRow(l)
	}
	switch kind {
	case gen.MentionKindPath:
		file, line := text, int64(0)
		if i := strings.LastIndexByte(text, ':'); i > 0 {
			if n, ok := atoi(text[i+1:]); ok {
				file, line = text[:i], n
			}
		}
		res := r.resolvePath(path.Clean(file), "", true)
		res.Line = line
		return res
	case gen.MentionKindSymbol:
		return gen.LinkResolution{Status: gen.LinkStatusMissingSymbol, Symbol: text}
	case gen.MentionKindCommand:
		return gen.LinkResolution{Status: gen.LinkStatusOk}
	}
	return gen.LinkResolution{Status: gen.LinkStatusMissingFile, Path: text}
}

func atoi(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return n, true
}

// Has reports whether path is a known file of the repository.
func (r *Resolver) Has(p string) bool { return r.files[p] }
