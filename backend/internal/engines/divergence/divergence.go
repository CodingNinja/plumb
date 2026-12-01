package divergence

import (
	"encoding/json/v2"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/engine"
)

// Claim is one claim of a document revision: Key is the claim_key, Signature the value_signature.
type Claim struct {
	Key       string
	Signature string
	Text      string
	Line      int
}

// Side is one document's state on one side (the default snapshot or the compared snapshot).
type Side struct {
	Path       string
	ContentOID string
	Claims     []Claim
}

// Doc is one document present on both sides whose content differs. BaseContentOID is the content at the
// merge-base; empty when the merge-base is unknown or the document did not exist there (then the "both modified"
// check does not apply).
type Doc struct {
	UID            string
	BaseContentOID string
	Default        Side
	Snapshot       Side
}

// Input is everything the engine reads. Snapshot names the compared snapshot for the title (for example the
// branch name or the worktree path).
type Input struct {
	Snapshot string
	Docs     []Doc
}

// Detail is the evidence.detail of a finding.
type Detail struct {
	Kind          string `json:"kind"`
	Snapshot      string `json:"snapshot"`
	ClaimKey      string `json:"claim_key,omitempty"`
	HeadValue     string `json:"head_value,omitempty"`
	SnapshotValue string `json:"snapshot_value,omitempty"`
	HeadContent   string `json:"head_content,omitempty"`
	BaseContent   string `json:"base_content,omitempty"`
	SnapContent   string `json:"snapshot_content,omitempty"`
}

// Findings returns the candidates, ordered by document uid then evidence key.
func Findings(in *Input) ([]engine.Candidate, error) {
	docs := slices.Clone(in.Docs)
	slices.SortFunc(docs, func(a, b Doc) int { return strings.Compare(a.UID, b.UID) })
	var out []engine.Candidate
	for i := range docs {
		d := &docs[i]
		if d.Default.ContentOID == d.Snapshot.ContentOID {
			continue
		}
		if d.BaseContentOID != "" && d.Default.ContentOID != d.BaseContentOID && d.Snapshot.ContentOID != d.BaseContentOID {
			c, err := bothModified(in.Snapshot, d)
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
		cs, err := claimConflicts(in.Snapshot, d)
		if err != nil {
			return nil, err
		}
		out = append(out, cs...)
	}
	return out, nil
}

func bothModified(snap string, d *Doc) (engine.Candidate, error) {
	detail, err := json.Marshal(Detail{
		Kind: KindBothModified, Snapshot: snap,
		HeadContent: d.Default.ContentOID, BaseContent: d.BaseContentOID, SnapContent: d.Snapshot.ContentOID,
	})
	if err != nil {
		return engine.Candidate{}, err
	}
	title, summary, fixp, err := render(titleBoth, summaryBoth, d, snap, KindBothModified, nil)
	if err != nil {
		return engine.Candidate{}, err
	}
	return engine.Candidate{
		Rule:       RuleDocDivergence,
		Subject:    engine.Subject{Kind: engine.NodeDoc, ID: d.UID, Path: d.Snapshot.Path},
		SubjectKey: d.UID, EvidenceKey: KindBothModified + ":" + snap,
		Evidence: []engine.Evidence{
			{Kind: engine.EvidenceLocation, Path: d.Snapshot.Path, ContentOID: d.Snapshot.ContentOID, Detail: detail},
			{Kind: engine.EvidenceLocation, Path: d.Default.Path, ContentOID: d.Default.ContentOID},
		},
		Severity: engine.Medium, Basis: engine.Observed, Title: title,
		Explanation: engine.Explanation{Summary: summary}, FixPrompt: fixp,
	}, nil
}

// changedValue is one claim whose value differs between the two sides: the snapshot's claim and the default's.
type changedValue struct{ snap, head Claim }

// changedValues pairs the claims of the two sides that state different values for the same thing. A claim key is the
// claim's words with its values masked, so it is not unique inside a document: every row of a table of names masks
// to the same words. Pairing "the" claim of a key with "the" claim of that key on the other side therefore pairs
// unrelated rows. The values under one key are compared as a whole instead: what both sides have is unchanged, and
// a change is reported only when exactly one value on each side is left over (one row changed its value). More than
// one left over cannot be paired, and a value on one side only is a row added or removed, not a disagreement.
func changedValues(d *Doc) []changedValue {
	group := func(cs []Claim) (map[string][]Claim, []string) {
		m := map[string][]Claim{}
		var order []string
		for _, c := range cs {
			if _, ok := m[c.Key]; !ok {
				order = append(order, c.Key)
			}
			m[c.Key] = append(m[c.Key], c)
		}
		return m, order
	}
	head, _ := group(d.Default.Claims)
	snap, keys := group(d.Snapshot.Claims)
	slices.Sort(keys)
	var out []changedValue
	for _, k := range keys {
		left := func(from, other []Claim) []Claim {
			have := map[string]int{}
			for _, c := range other {
				have[c.Signature]++
			}
			var rest []Claim
			for _, c := range from {
				if have[c.Signature] > 0 {
					have[c.Signature]--
					continue
				}
				rest = append(rest, c)
			}
			return rest
		}
		s, h := left(snap[k], head[k]), left(head[k], snap[k])
		if len(s) == 1 && len(h) == 1 {
			out = append(out, changedValue{snap: s[0], head: h[0]})
		}
	}
	return out
}

func claimConflicts(snap string, d *Doc) ([]engine.Candidate, error) {
	var out []engine.Candidate
	for _, cv := range changedValues(d) {
		s, h := cv.snap, cv.head
		if len(out) >= MaxClaimConflictsPerDoc {
			break
		}
		detail, err := json.Marshal(Detail{
			Kind: KindClaimValue, Snapshot: snap, ClaimKey: s.Key, HeadValue: h.Signature, SnapshotValue: s.Signature,
		})
		if err != nil {
			return nil, err
		}
		title, summary, fixp, err := render(titleClaim, summaryClaim, d, snap, KindClaimValue,
			map[string]string{"snapshot_text": clip(s.Text), "default_text": clip(h.Text)})
		if err != nil {
			return nil, err
		}
		out = append(out, engine.Candidate{
			Rule:       RuleDocDivergence,
			Subject:    engine.Subject{Kind: engine.NodeDoc, ID: d.UID, Path: d.Snapshot.Path, Line: s.Line},
			SubjectKey: d.UID, EvidenceKey: KindClaimValue + ":" + s.Key + ":" + snap,
			Evidence: []engine.Evidence{
				{Kind: engine.EvidenceLocation, Path: d.Snapshot.Path, ContentOID: d.Snapshot.ContentOID,
					StartLine: s.Line, EndLine: s.Line, Excerpt: clip(s.Text), Detail: detail},
				{Kind: engine.EvidenceLocation, Path: d.Default.Path, ContentOID: d.Default.ContentOID,
					StartLine: h.Line, EndLine: h.Line, Excerpt: clip(h.Text)},
			},
			Severity: engine.Medium, Basis: engine.Inferred, Title: title,
			Explanation: engine.Explanation{Summary: summary}, FixPrompt: fixp,
		})
	}
	return out, nil
}

func clip(s string) string {
	if len(s) <= MaxExcerpt {
		return s
	}
	s = s[:MaxExcerpt]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

func render(titleTpl, summaryTpl string, d *Doc, snap, kind string, extra map[string]string) (title, summary, fixPrompt string, err error) {
	v := map[string]string{
		"doc_path": d.Snapshot.Path, "doc_name": engine.DocName(d.Snapshot.Path), "snapshot": snap, "kind": kind,
	}
	maps.Copy(v, extra)
	if title, err = engine.RenderTemplate(titleTpl, v); err != nil {
		return "", "", "", err
	}
	if summary, err = engine.RenderTemplate(summaryTpl, v); err != nil {
		return "", "", "", err
	}
	fixPrompt, err = engine.RenderTemplate(fix, v)
	return title, summary, fixPrompt, err
}
