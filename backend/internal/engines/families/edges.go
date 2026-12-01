package families

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"

	"plumb.app/backend/internal/engines/engine"
)

// Member is one document of a version family in the evidence detail.
type Member struct {
	Doc       string `json:"doc"`
	Path      string `json:"path"`
	Inbound   int    `json:"inbound"`
	ChangedAt int64  `json:"changed_at"`
	Role      string `json:"role"`
}

// Detail is the evidence detail of both edge rules; ClusterKind says which fields are set. The authority engine
// reads a version-family edge's Winner and Members instead of recomputing the winner (§10.7).
type Detail struct {
	ClusterKind string `json:"cluster_kind"`
	// Version family: the stem, the directory, the winner and every member (at most MaxListed, winner first).
	Stem       string   `json:"stem,omitempty"`
	Dir        string   `json:"dir,omitempty"`
	Winner     string   `json:"winner,omitempty"`
	WinnerPath string   `json:"winner_path,omitempty"`
	Role       string   `json:"role,omitempty"`
	Members    []Member `json:"members,omitempty"`
	// Same topic: the two measures and the intent family.
	RefJaccard    float64 `json:"ref_jaccard,omitempty"`
	HeadingCosine float64 `json:"heading_cosine,omitempty"`
	SharedRefs    int     `json:"shared_refs,omitempty"`
	IntentFamily  string  `json:"intent_family,omitempty"`
}

// ParseDetail decodes the evidence detail of an edge of either rule.
func ParseDetail(v jsontext.Value) (Detail, error) {
	var d Detail
	if err := json.Unmarshal(v, &d); err != nil {
		return Detail{}, fmt.Errorf("families: edge detail: %w", err)
	}
	return d, nil
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

func edge(src, dst *Doc, confidence float64, excerpt string, detail *Detail) (engine.Edge, error) {
	raw, err := json.Marshal(detail, json.Deterministic(true))
	if err != nil {
		return engine.Edge{}, err
	}
	return engine.Edge{
		Src: engine.Node{Kind: engine.NodeDoc, ID: src.ID}, Type: engine.EdgeDuplicates,
		Dst:  engine.Node{Kind: engine.NodeDoc, ID: dst.ID},
		Tier: engine.Structural, Confidence: min(1, max(0, confidence)),
		Evidence: &engine.Evidence{
			Kind: engine.EvidenceLiteralMatch, Path: src.Path, ContentOID: src.ContentOID,
			Excerpt: truncate(excerpt, engine.MaxExcerpt), Detail: jsontext.Value(raw),
		},
	}, nil
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// VersionEdges returns the edges of the families (rule families.version@1): one structural edge from each loser to
// the winner, in the families' order and path order within a family. The evidence detail names the winner and lists
// the members with their inbound counts and change times, so a reader never recomputes the winner.
func VersionEdges(families []Family) ([]engine.Edge, error) {
	var out []engine.Edge
	for i := range families {
		f := &families[i]
		win := f.Members[f.Winner]
		members := make([]Member, 0, len(f.Members))
		members = append(members, memberOf(win, RoleCanonical))
		for j, m := range f.Members {
			if j != f.Winner {
				members = append(members, memberOf(m, RoleSuperseded))
			}
		}
		members = members[:min(len(members), MaxListed)]
		for j, loser := range f.Members {
			if j == f.Winner {
				continue
			}
			e, err := edge(loser, win, VersionConfidence, "same file name stem as "+win.Path, &Detail{
				ClusterKind: KindVersionFamily, Stem: f.Stem, Dir: f.Dir, Winner: win.ID, WinnerPath: win.Path,
				Role: RoleSuperseded, Members: members,
			})
			if err != nil {
				return nil, fmt.Errorf("families: %s: %w", loser.Path, err)
			}
			out = append(out, e)
		}
	}
	return out, nil
}

func memberOf(d *Doc, role string) Member {
	return Member{Doc: d.ID, Path: d.Path, Inbound: d.Inbound, ChangedAt: d.ChangedAt, Role: role}
}

// TopicEdges returns the edges of the same-topic pairs (rule families.same_topic@1), one per pair from B to A (the
// later path to the earlier), structural, confidence the smaller of the two measures.
func TopicEdges(pairs []TopicPair) ([]engine.Edge, error) {
	out := make([]engine.Edge, 0, len(pairs))
	for i := range pairs {
		p := &pairs[i]
		e, err := edge(p.B, p.A, min(p.RefJaccard, p.HeadingCosine),
			fmt.Sprintf("same topic as %s (references %.0f%%, headings %.0f%%)", p.A.Path, p.RefJaccard*100, p.HeadingCosine*100),
			&Detail{
				ClusterKind: KindSameTopic, RefJaccard: round2(p.RefJaccard), HeadingCosine: round2(p.HeadingCosine),
				SharedRefs: p.SharedRefs, IntentFamily: p.IntentFamily,
			})
		if err != nil {
			return nil, fmt.Errorf("families: %s: %w", p.B.Path, err)
		}
		out = append(out, e)
	}
	return out, nil
}
