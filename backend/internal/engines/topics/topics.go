package topics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Doc is one snapshot document with everything the engine reads about it.
type Doc struct {
	UID, Path, ContentOID string
	// Authority is doc_scores.authority (0..100).
	Authority int
	// Intent and Stance are the L1 classification; LifecycleFinal is snapshot_documents.lifecycle_final ("" unknown).
	Intent, Stance, LifecycleFinal string
	// Pin is the ledger's authority_pin ("" none).
	Pin string
	// CreatedMs is when the document was created and LastChangedMs when it last changed (Unix ms UTC; 0 unknown).
	CreatedMs, LastChangedMs int64
}

// Link joins two documents of one cluster. Kind is one of the Kind* cluster kinds; Similarity is nil when the link
// carries none (a version-family link is structural).
type Link struct {
	A, B       string
	Kind       string
	Similarity *float64
}

// Group is a set of documents the caller declares one cluster of Kind (M5: the member documents of one subsystem in
// the same intent family, kind subsystem_topic). It is united with the links, so a document of a group and of a
// duplicate cluster ends in one cluster: a document has one cluster.
type Group struct {
	Kind string
	Docs []string
}

// Input is everything the engine reads.
type Input struct {
	Docs   []Doc
	Links  []Link
	Groups []Group
}

// Member is one document of a cluster.
type Member struct {
	Doc        string
	Rank       int // 1 = highest authority
	Similarity *float64
	Role       string
}

// Cluster is one topic cluster, members in rank order.
type Cluster struct {
	Key, Kind, Label string
	// Canonical is the Source of truth document, "" when the cluster has none.
	Canonical string
	// Gap is the authority gap between rank 1 and rank 2.
	Gap         int
	IsContested bool
	Explanation string // JSON
	Members     []Member
}

// Label is the authority label and contested flag of one document.
type Label struct {
	Doc       string
	Label     string
	Contested bool
}

// Rank is the rank and cluster key of one clustered document.
type Rank struct {
	Doc     string
	Rank    int
	Cluster string
}

// Result is the engine's output; every slice is in a stable order (clusters by key, labels and ranks by document).
type Result struct {
	Clusters []Cluster
	Ranks    []Rank
	Labels   []Label
}

type explanation struct {
	Kind        string       `json:"kind"`
	Members     []explMember `json:"members"`
	Canonical   string       `json:"canonical,omitempty"`
	Gap         int          `json:"authority_gap"`
	Contested   bool         `json:"contested"`
	SourceMinA  int          `json:"source_of_truth_min_authority"`
	SourceMinGp int          `json:"source_of_truth_min_gap"`
	Truncated   int          `json:"members_not_listed,omitempty"`
	Why         string       `json:"why"`
}

type explMember struct {
	Doc       string `json:"doc"`
	Path      string `json:"path"`
	Authority int    `json:"authority"`
	Rank      int    `json:"rank"`
	Role      string `json:"role"`
}

// Build clusters the documents, ranks them and labels every document. Links or group members naming an unknown
// document are ignored, as are clusters with fewer than MinMembers documents.
func Build(in *Input) (Result, error) {
	byUID := make(map[string]*Doc, len(in.Docs))
	for i := range in.Docs {
		byUID[in.Docs[i].UID] = &in.Docs[i]
	}
	u := newUnion()
	kinds := map[string]map[string]bool{} // root is resolved later; collect per doc
	note := func(doc, kind string) {
		if kinds[doc] == nil {
			kinds[doc] = map[string]bool{}
		}
		kinds[doc][kind] = true
	}
	sims := map[string]*float64{} // doc -> best similarity of any link of it
	for i := range in.Links {
		l := &in.Links[i]
		if byUID[l.A] == nil || byUID[l.B] == nil || l.A == l.B {
			continue
		}
		u.join(l.A, l.B)
		note(l.A, l.Kind)
		note(l.B, l.Kind)
		for _, d := range []string{l.A, l.B} {
			if l.Similarity != nil && (sims[d] == nil || *l.Similarity > *sims[d]) {
				sims[d] = l.Similarity
			}
		}
	}
	for gi := range in.Groups {
		g := &in.Groups[gi]
		var first string
		for _, d := range g.Docs {
			if byUID[d] == nil {
				continue
			}
			note(d, g.Kind)
			if first == "" {
				first = d
			} else {
				u.join(first, d)
			}
		}
	}

	comps := map[string][]string{}
	for _, d := range u.members() {
		comps[u.find(d)] = append(comps[u.find(d)], d)
	}
	var res Result
	labelCtx := map[string]*clusterFacts{}
	for _, root := range sortedKeys(comps) {
		uids := comps[root]
		if len(uids) < MinMembers {
			continue
		}
		c, err := buildCluster(uids, byUID, kinds, sims)
		if err != nil {
			return Result{}, err
		}
		res.Clusters = append(res.Clusters, c.cluster)
		for _, m := range c.cluster.Members {
			res.Ranks = append(res.Ranks, Rank{Doc: m.Doc, Rank: m.Rank, Cluster: c.cluster.Key})
			labelCtx[m.Doc] = &clusterFacts{canonical: c.cluster.Canonical == m.Doc, contested: c.topTwo[m.Doc] && c.cluster.IsContested}
		}
	}
	slices.SortFunc(res.Clusters, func(a, b Cluster) int { return strings.Compare(a.Key, b.Key) })
	slices.SortFunc(res.Ranks, func(a, b Rank) int { return strings.Compare(a.Doc, b.Doc) })

	docs := slices.Clone(in.Docs)
	slices.SortFunc(docs, func(a, b Doc) int { return strings.Compare(a.UID, b.UID) })
	for i := range docs {
		d := &docs[i]
		f := labelCtx[d.UID]
		if f == nil {
			f = &clusterFacts{}
		}
		res.Labels = append(res.Labels, Label{Doc: d.UID, Label: LabelOf(d, f.canonical), Contested: f.contested})
	}
	return res, nil
}

type clusterFacts struct{ canonical, contested bool }

type built struct {
	cluster Cluster
	topTwo  map[string]bool
}

func buildCluster(uids []string, byUID map[string]*Doc, kinds map[string]map[string]bool, sims map[string]*float64) (built, error) {
	docs := make([]*Doc, 0, len(uids))
	for _, id := range uids {
		docs = append(docs, byUID[id])
	}
	slices.SortFunc(docs, func(a, b *Doc) int {
		if a.Authority != b.Authority {
			return b.Authority - a.Authority
		}
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.UID, b.UID)
	})
	kind := clusterKind(uids, kinds)
	key := ClusterKey(uids)
	dropped := 0
	if len(docs) > MaxMembers {
		dropped = len(docs) - MaxMembers
		docs = docs[:MaxMembers]
	}

	top, second := docs[0], docs[1]
	gap := top.Authority - second.Authority
	canonical := ""
	if top.Authority >= SourceOfTruthMinA && gap >= SourceOfTruthMinGap {
		canonical = top.UID
	}
	contested := canonical == "" && gap < ContestedMaxGap && second.Authority >= ContestedMinA && top.Authority >= ContestedMinA

	members := make([]Member, len(docs))
	exp := explanation{
		Kind: kind, Canonical: canonical, Gap: gap, Contested: contested, SourceMinA: SourceOfTruthMinA,
		SourceMinGp: SourceOfTruthMinGap, Truncated: dropped,
	}
	for i, d := range docs {
		m := Member{Doc: d.UID, Rank: i + 1, Similarity: sims[d.UID], Role: RoleMember}
		switch {
		case d.UID == canonical:
			m.Role = RoleCanonical
		case supersededCandidate(d, docs[:i], kind):
			m.Role = RoleSuperseded
		case canonical != "" && (kind == KindExactDuplicate || kind == KindNearDuplicate):
			m.Role = RoleDuplicate
		}
		members[i] = m
		exp.Members = append(exp.Members, explMember{Doc: d.UID, Path: d.Path, Authority: d.Authority, Rank: m.Rank, Role: m.Role})
	}
	exp.Why = why(canonical, contested, top, second)
	raw, err := json.Marshal(exp, json.Deterministic(true))
	if err != nil {
		return built{}, fmt.Errorf("topics: explanation of %s: %w", key, err)
	}
	gapOut := gap
	return built{
		cluster: Cluster{
			Key: key, Kind: kind, Label: kindName(kind) + " around " + top.Path, Canonical: canonical, Gap: gapOut,
			IsContested: contested, Explanation: string(raw), Members: members,
		},
		topTwo: map[string]bool{top.UID: true, second.UID: true},
	}, nil
}

func why(canonical string, contested bool, top, second *Doc) string {
	switch {
	case canonical != "":
		return fmt.Sprintf("%s has authority %d, at least %d, and leads %s by %d, at least %d: it is the source of truth",
			top.Path, top.Authority, SourceOfTruthMinA, second.Path, top.Authority-second.Authority, SourceOfTruthMinGap)
	case contested:
		return fmt.Sprintf("%s (%d) and %s (%d) are within %d points and both reach %d: contested",
			top.Path, top.Authority, second.Path, second.Authority, ContestedMaxGap, ContestedMinA)
	default:
		return fmt.Sprintf("no document leads: %s has authority %d against %d for %s", top.Path, top.Authority, second.Authority, second.Path)
	}
}

// supersededCandidate is the structural supersession inference: in a version family or near-duplicate cluster, a
// better ranked member B was created after A last changed, so A has not changed since B appeared. It is a
// suggestion; nothing applies it to lifecycle.
func supersededCandidate(a *Doc, better []*Doc, kind string) bool {
	if kind != KindVersionFamily && kind != KindNearDuplicate {
		return false
	}
	if a.LastChangedMs <= 0 {
		return false
	}
	for _, b := range better {
		if b.CreatedMs > a.LastChangedMs {
			return true
		}
	}
	return false
}

// clusterKind names a union by the first kind of kindPrecedence any of its documents' links has.
func clusterKind(uids []string, kinds map[string]map[string]bool) string {
	for _, k := range kindPrecedence {
		for _, id := range uids {
			if kinds[id][k] {
				return k
			}
		}
	}
	return KindSameTopic
}

func kindName(kind string) string {
	switch kind {
	case KindExactDuplicate:
		return "Exact copies"
	case KindNearDuplicate:
		return "Near duplicates"
	case KindVersionFamily:
		return "Version family"
	case KindSubsystemTopic:
		return "Same subject, several sources"
	default:
		return "Same topic"
	}
}

// ClusterKey is the cluster's identity: the first KeyHexLen hex characters of sha256 over the sorted member uids
// (§9.1.1), so a cluster keeps its key while its members stay the same.
func ClusterKey(uids []string) string {
	s := slices.Clone(uids)
	slices.Sort(s)
	sum := sha256.Sum256([]byte(strings.Join(s, "\n")))
	return hex.EncodeToString(sum[:])[:KeyHexLen]
}

// LabelOf is the §10.7 authority label mapping: Source of truth (the cluster decision or a ledger pin), then a
// ledger pin, Superseded (lifecycle_final only), Historical, Working notes, Proposal, else Current.
func LabelOf(d *Doc, sourceOfTruth bool) string {
	switch {
	case sourceOfTruth || d.Pin == PinSourceOfTruth:
		return LabelSourceOfTruth
	case d.Pin == PinWorkingNotes:
		return LabelWorkingNotes
	case d.Pin == PinHistorical:
		return LabelHistorical
	case d.LifecycleFinal == FinalSuperseded:
		return LabelSuperseded
	case d.LifecycleFinal == FinalArchived || d.LifecycleFinal == FinalHistorical || d.LifecycleFinal == FinalCompleted:
		return LabelHistorical
	case workingNotesIntents[d.Intent]:
		return LabelWorkingNotes
	case d.Stance == StanceFuture || d.Intent == IntentDesignProposal || d.Intent == IntentPlan:
		return LabelProposal
	default:
		return LabelCurrent
	}
}

// union is a union-find over document uids.
type union struct{ parent map[string]string }

func newUnion() *union { return &union{parent: map[string]string{}} }

func (u *union) find(x string) string {
	if _, ok := u.parent[x]; !ok {
		u.parent[x] = x
	}
	for u.parent[x] != x {
		u.parent[x] = u.parent[u.parent[x]]
		x = u.parent[x]
	}
	return x
}

// join unites a and b; the smaller uid becomes the root so the result does not depend on the order of joins.
func (u *union) join(a, b string) {
	ra, rb := u.find(a), u.find(b)
	switch {
	case ra == rb:
	case ra < rb:
		u.parent[rb] = ra
	default:
		u.parent[ra] = rb
	}
}

func (u *union) members() []string { return sortedKeys(u.parent) }

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
