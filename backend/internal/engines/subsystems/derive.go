package subsystems

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// File is one source file of the snapshot.
type File struct {
	Path  string
	Lines int
}

// ModuleRoot is a module root declared by a manifest (module_root:<name> fact).
type ModuleRoot struct {
	Name     string
	Dir      string
	Manifest string
}

// Ref is one reference of a document: Target is a repo path (RefLink, RefPath, RefSymbol: the path of the symbol's
// file) or a lower-case token (RefHeading).
type Ref struct {
	Doc    string
	Kind   string
	Target string
}

// Doc is a document: its id (the uid text) and repo path.
type Doc struct {
	ID   string
	Path string
}

// Input is everything Derive reads.
type Input struct {
	Files   []File
	Modules []ModuleRoot
	Docs    []Doc
	Refs    []Ref
	// Paths are every file of the snapshot, of any kind (a declared folder with any file is not planned); the
	// paths of Files count too.
	Paths []string
	// Layout are the top-level entries of the documents' layout blocks (ParseLayout).
	Layout []LayoutEntry
	// Missing are the path mentions of documents that name no file of the snapshot (Kind is ignored): they count
	// toward a declared folder and attach their document like a RefPath reference.
	Missing []Ref
}

// Subsystem is a derived subsystem (the fields of store.SubsystemRecord that L1 owns, plus Name for matching).
type Subsystem struct {
	Key, Title, TitleBasis, Kind string
	Roots                        []string
	Manifest, Parent             string
	Files, Lines                 int
	Rule                         string
	Reasons                      []string
	// Status is StatusPlanned for a declared folder with no files yet; "" or StatusImplemented otherwise.
	Status string
	// Canonical is the id of the document a person chose as the system's source of truth (ApplyCuration); "" when
	// none was chosen.
	Canonical string
}

// Member is a member document of a subsystem.
type Member struct {
	Subsystem, Doc string
	Weight         float64
	Tier           string
	Reason         string
}

// Result is the output of Derive; Subsystems are sorted by key and Members by subsystem then doc.
type Result struct {
	Subsystems []Subsystem
	Members    []Member
}

// Derive derives the subsystems and their members.
func Derive(in *Input) Result {
	files := slices.Clone(in.Files)
	slices.SortFunc(files, func(a, b File) int { return cmp.Compare(a.Path, b.Path) })
	files = slices.CompactFunc(files, func(a, b File) bool { return a.Path == b.Path })

	var subs []Subsystem
	modDirs := moduleSubsystems(in.Modules, files, &subs)

	// attributed marks files that belong to a module.
	n := len(files)
	covered := 0
	var rest []File
	for _, f := range files {
		if _, ok := longestRoot(modDirs, f.Path); ok {
			covered++
			continue
		}
		rest = append(rest, f)
	}
	dirSubs, other := segment(rest, n, covered)
	subs = append(subs, dirSubs...)
	if other != nil {
		subs = append(subs, *other)
	}
	subs = declared(subs, in, allPaths(in, files), files)
	assignKeysAndParents(subs)
	attributeFiles(subs, files)
	slices.SortFunc(subs, func(a, b Subsystem) int { return cmp.Compare(a.Key, b.Key) })
	members := attach(subs, in)
	return Result{Subsystems: subs, Members: members}
}

// moduleSubsystems creates a subsystem for each distinct module directory that contains source files; it returns
// the set of module directories.
func moduleSubsystems(mods []ModuleRoot, files []File, out *[]Subsystem) map[string]bool {
	mods = slices.Clone(mods)
	slices.SortFunc(mods, func(a, b ModuleRoot) int {
		return cmp.Or(cmp.Compare(a.Dir, b.Dir), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Manifest, b.Manifest))
	})
	dirs := map[string]bool{}
	for _, m := range mods {
		d := strings.Trim(m.Dir, "/")
		if d == "" || d == "." || dirs[d] {
			continue
		}
		dirs[d] = true
	}
	has := map[string]bool{}
	for _, f := range files {
		if d, ok := longestRoot(dirs, f.Path); ok {
			has[d] = true
		}
	}
	seen := map[string]bool{}
	for _, m := range mods {
		d := strings.Trim(m.Dir, "/")
		if d == "" || d == "." || seen[d] || !has[d] {
			continue
		}
		seen[d] = true
		title := m.Name
		if title == "" {
			title = Humanise(lastSegment(d))
		}
		*out = append(*out, Subsystem{
			Title: title, TitleBasis: "manifest", Kind: "module", Roots: []string{d}, Manifest: m.Manifest,
			Rule:    RuleModule,
			Reasons: []string{fmt.Sprintf("module %q declared by %s at %s", title, orDash(m.Manifest), d)},
		})
	}
	for d := range dirs {
		if !has[d] {
			delete(dirs, d)
		}
	}
	return dirs
}

// allPaths is every file path of the snapshot: in.Paths and the source files, sorted and distinct.
func allPaths(in *Input, files []File) []string {
	out := slices.Clone(in.Paths)
	for _, f := range files {
		out = append(out, f.Path)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func orDash(s string) string {
	if s == "" {
		return "a manifest"
	}
	return s
}

// segment runs the directory segmentation over the files not in a module. total is all source files, covered the
// files already in modules.
func segment(rest []File, total, covered int) (subs []Subsystem, other *Subsystem) {
	if total == 0 {
		return nil, nil
	}
	counts := map[string]int{}
	children := map[string][]string{}
	for _, f := range rest {
		d := dirOf(f.Path)
		for {
			counts[d]++
			if d == "" {
				break
			}
			p := dirOf(d)
			if counts[d] == 1 {
				children[p] = append(children[p], d)
			}
			d = p
		}
	}
	for _, c := range children {
		slices.Sort(c)
	}
	type cand struct {
		dir    string
		n      int
		reason string
	}
	var cands []cand
	var visit func(dir string)
	visit = func(dir string) {
		c := counts[dir]
		if c == 0 {
			return
		}
		share := float64(c) / float64(total)
		switch {
		case dir != "" && Containers[lastSegment(dir)]:
			for _, ch := range children[dir] {
				visit(ch)
			}
		case dir != "" && c >= MinFiles && share >= MinShare && share <= MaxShare:
			cands = append(cands, cand{dir, c, fmt.Sprintf("%d source files, %.1f%% of the repository (%d to %d%%)", c, share*100, int(MinShare*100), int(MaxShare*100))})
		case share > MaxShare || (dir == "" && len(children[dir]) > 0):
			before := len(cands)
			for _, ch := range children[dir] {
				visit(ch)
			}
			if len(cands) == before && dir != "" {
				cands = append(cands, cand{dir, c, fmt.Sprintf("%d source files, %.1f%% of the repository; no child directory qualifies, so it stays whole", c, share*100)})
			}
		}
	}
	visit("")
	slices.SortFunc(cands, func(a, b cand) int { return cmp.Or(cmp.Compare(b.n, a.n), cmp.Compare(a.dir, b.dir)) })
	accepted := map[string]bool{}
	for _, c := range cands {
		if float64(covered)/float64(total) >= StopCoverage {
			break
		}
		covered += c.n
		accepted[c.dir] = true
		subs = append(subs, Subsystem{
			Title: Humanise(lastSegment(c.dir)), TitleBasis: "path", Kind: "directory", Roots: []string{c.dir},
			Rule: RuleDirectory, Reasons: []string{c.reason},
		})
	}
	// Other: the remaining files' immediate directories.
	otherDirs := map[string]bool{}
	nOther := 0
	for _, f := range rest {
		if _, ok := longestRoot(accepted, f.Path); ok {
			continue
		}
		nOther++
		if d := dirOf(f.Path); d != "" {
			otherDirs[d] = true
		}
	}
	if len(otherDirs) > 0 {
		roots := make([]string, 0, len(otherDirs))
		for d := range otherDirs {
			roots = append(roots, d)
		}
		slices.Sort(roots)
		if len(roots) > MaxOtherRoots {
			roots = roots[:MaxOtherRoots]
		}
		other = &Subsystem{
			Key: OtherKey, Title: "Other", TitleBasis: "path", Kind: "other", Roots: roots, Rule: RuleOther,
			Reasons: []string{fmt.Sprintf("%d source files outside every subsystem", nOther)},
		}
	}
	return subs, other
}

// assignKeysAndParents sets Key (root path slug, suffixed on a collision) and Parent (the nearest enclosing root).
func assignKeysAndParents(subs []Subsystem) {
	slices.SortFunc(subs, func(a, b Subsystem) int { return cmp.Compare(a.Roots[0], b.Roots[0]) })
	used := map[string]bool{OtherKey: true}
	for i := range subs {
		if subs[i].Key == OtherKey {
			continue
		}
		base := Slug(subs[i].Roots[0])
		k := base
		for j := 2; used[k]; j++ {
			k = fmt.Sprintf("%s-%d", base, j)
		}
		used[k] = true
		subs[i].Key = k
	}
	byRoot := map[string]string{}
	for i := range subs {
		if subs[i].Kind != "other" {
			byRoot[subs[i].Roots[0]] = subs[i].Key
		}
	}
	for i := range subs {
		if subs[i].Kind == "other" {
			continue
		}
		for d := dirOf(subs[i].Roots[0]); d != ""; d = dirOf(d) {
			if k, ok := byRoot[d]; ok {
				subs[i].Parent = k
				break
			}
		}
	}
}

// attributeFiles counts each file once, for the subsystem with the longest root that contains it.
func attributeFiles(subs []Subsystem, files []File) {
	byRoot := map[string]int{}
	for i := range subs {
		for _, r := range subs[i].Roots {
			byRoot[r] = i
		}
	}
	for _, f := range files {
		if r, ok := longestRootIdx(byRoot, f.Path); ok {
			subs[r].Files++
			subs[r].Lines += f.Lines
		}
	}
}

func longestRoot(roots map[string]bool, path string) (string, bool) {
	for d := dirOf(path); d != ""; d = dirOf(d) {
		if roots[d] {
			return d, true
		}
	}
	return "", false
}

func longestRootIdx(roots map[string]int, path string) (int, bool) {
	for d := dirOf(path); d != ""; d = dirOf(d) {
		if i, ok := roots[d]; ok {
			return i, true
		}
	}
	return 0, false
}

// attach computes the member documents.
func attach(subs []Subsystem, in *Input) []Member {
	if len(subs) == 0 {
		return nil
	}
	byRoot := map[string]int{}
	names := map[string][]int{}
	for i := range subs {
		for _, r := range subs[i].Roots {
			byRoot[r] = i
		}
		if subs[i].Kind != "other" {
			names[strings.ToLower(lastSegment(subs[i].Roots[0]))] = append(names[strings.ToLower(lastSegment(subs[i].Roots[0]))], i)
			if t := strings.ToLower(subs[i].Title); t != "" && subs[i].TitleBasis == "manifest" {
				names[t] = append(names[t], i)
			}
		}
	}
	type acc struct {
		w      map[int]float64
		direct map[int]bool
		parts  map[int][]string
	}
	docs := map[string]*acc{}
	get := func(id string) *acc {
		a := docs[id]
		if a == nil {
			a = &acc{map[int]float64{}, map[int]bool{}, map[int][]string{}}
			docs[id] = a
		}
		return a
	}
	for _, d := range in.Docs {
		if i, ok := longestRootIdx(byRoot, d.Path); ok && subs[i].Kind != "other" {
			a := get(d.ID)
			a.w[i] += WeightInside
			a.parts[i] = append(a.parts[i], "located inside")
		}
	}
	type seenKey struct {
		doc string
		sub int
		k   string
	}
	headingSeen := map[seenKey]bool{}
	refs := in.Refs
	if len(in.Missing) > 0 {
		refs = slices.Clone(in.Refs)
		for _, m := range in.Missing {
			refs = append(refs, Ref{Doc: m.Doc, Kind: RefPath, Target: m.Target})
		}
	}
	for _, r := range refs {
		switch r.Kind {
		case RefLink, RefPath, RefSymbol:
			// A reference to the root directory itself ("Sources/EngineTrim/") is inside the subsystem too.
			i, ok := byRoot[strings.TrimSuffix(r.Target, "/")]
			if !ok {
				i, ok = longestRootIdx(byRoot, r.Target)
			}
			if !ok || subs[i].Kind == "other" {
				continue
			}
			w := map[string]float64{RefLink: WeightLink, RefPath: WeightPath, RefSymbol: WeightSymbol}[r.Kind]
			a := get(r.Doc)
			a.w[i] += w
			a.direct[i] = true
			a.parts[i] = append(a.parts[i], r.Kind)
		case RefHeading:
			for _, i := range names[strings.ToLower(r.Target)] {
				k := seenKey{r.Doc, i, "h"}
				if headingSeen[k] {
					continue
				}
				headingSeen[k] = true
				a := get(r.Doc)
				a.w[i] += WeightHeading
				a.parts[i] = append(a.parts[i], "heading")
			}
		}
	}
	ids := make([]string, 0, len(docs))
	for id := range docs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var out []Member
	for _, id := range ids {
		a := docs[id]
		total := 0.0
		for _, w := range a.w {
			total += w
		}
		for i, w := range a.w {
			share := w / total
			if share < MemberShare {
				continue
			}
			tier := TierStructural
			if a.direct[i] {
				tier = TierDirect
			}
			out = append(out, Member{Subsystem: subs[i].Key, Doc: id, Weight: share, Tier: tier, Reason: reasonOf(a.parts[i])})
		}
	}
	slices.SortFunc(out, func(a, b Member) int { return cmp.Or(cmp.Compare(a.Subsystem, b.Subsystem), cmp.Compare(a.Doc, b.Doc)) })
	return out
}

func reasonOf(parts []string) string {
	counts := map[string]int{}
	for _, p := range parts {
		counts[p]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(k)
		if counts[k] > 1 {
			fmt.Fprintf(&sb, " x%d", counts[k])
		}
	}
	return sb.String()
}

func dirOf(p string) string {
	i := strings.LastIndexByte(p, '/')
	if i < 0 {
		return ""
	}
	return p[:i]
}

func lastSegment(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

// Slug turns a root path into a stable key: lower-case, runs of anything but letters and digits become one "-".
func Slug(p string) string {
	var sb strings.Builder
	dash := false
	for _, r := range strings.ToLower(p) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 {
			sb.WriteRune(r)
			dash = false
		} else if !dash && sb.Len() > 0 {
			sb.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(sb.String(), "-")
}

// Humanise turns a directory name into a title: separators and camelCase humps become spaces, first letter upper.
func Humanise(name string) string {
	var sb strings.Builder
	var prev rune
	for _, r := range name {
		switch {
		case r == '-' || r == '_' || r == '.':
			if sb.Len() > 0 && prev != ' ' {
				sb.WriteByte(' ')
				prev = ' '
			}
			continue
		case r >= 'A' && r <= 'Z' && prev >= 'a' && prev <= 'z':
			sb.WriteByte(' ')
			sb.WriteRune(r + 'a' - 'A')
		default:
			sb.WriteRune(r)
		}
		prev = r
	}
	s := sb.String()
	if s == "" {
		return name
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
