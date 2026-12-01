package claimrules

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/engine"
)

// Token is one checkable token of a claim.
type Token struct{ Kind, Value string }

// Claim is one claim of the snapshot with what the rules need to know about it and its document. The adapter fills
// every field from the claim store, the score columns and the human ledger view.
type Claim struct {
	Doc        string // document uid
	Path       string
	ContentOID string
	ClaimKey   string
	Ordinal    int
	// ValueSignature is the claim's value part ("10 Hz"); claims of one key differ in it when they conflict.
	ValueSignature string
	Text           string
	Tokens         []Token
	// PatternKey is the claim's claims.spo@1 pattern_key (subject, predicate and object normalised), "" if none.
	PatternKey string
	Assertion  string // asserted | hedged | speculative
	Label      string // the repository's own epistemic label ("INFERRED"), "" if none
	StartByte  int
	EndByte    int

	// State and StateJudged are the claim's state in the snapshot ("" when it has none) and whether a human
	// judged it.
	State       string
	StateJudged bool
	// Verified is true when a human judged verification of this claim (or of its whole document) exists in the
	// ledger.
	Verified bool

	// Authority is the document's authority label and CreatedMs when the document was first seen (Unix ms, 0 if
	// unknown).
	Authority string
	CreatedMs int64
}

// Input is everything the rules read.
type Input struct {
	Claims []Claim
	// LineStarts maps a document uid to the byte offsets at which its lines start (ascending, first is 0). A
	// document without an entry gets no line numbers.
	LineStarts map[string][]int
}

// Hit kinds.
const (
	KindLost     = "lost"
	KindConflict = "conflict"
	KindEscalate = "escalate"
)

// Hit is a rule firing: Claim is the claim the finding is about (an index into Input.Claims) and Peers the claims
// that conflict with it or that it escalates (at most MaxPeers, closest first).
type Hit struct {
	Kind  string
	Claim int
	Peers []int
}

// Docs returns the uids of the documents the hits touch, so an adapter reads bytes for those only.
func Docs(in *Input, hits []Hit) []string {
	set := map[string]struct{}{}
	for i := range hits {
		set[in.Claims[hits[i].Claim].Doc] = struct{}{}
		for _, p := range hits[i].Peers {
			set[in.Claims[p].Doc] = struct{}{}
		}
	}
	out := make([]string, 0, len(set))
	for d := range set {
		out = append(out, d)
	}
	slices.Sort(out)
	return out
}

// Detect finds the hits of the three rules, in a deterministic order.
func Detect(in *Input) []Hit {
	cl := in.Claims
	var hits []Hit
	for i := range cl {
		if lostEvidence(&cl[i]) {
			hits = append(hits, Hit{Kind: KindLost, Claim: i})
		}
	}
	hits = append(hits, conflicts(cl)...)
	hits = append(hits, escalations(cl)...)
	return hits
}

// Findings is Detect followed by Candidates.
func Findings(in *Input) ([]engine.Candidate, error) { return Candidates(in, Detect(in)) }

func lostEvidence(c *Claim) bool {
	return c.State == StateDrifted || c.State == StateContradicted
}

// ---- value conflicts ----

func inactive(c *Claim) bool { return c.Authority == LabelHistorical || c.Authority == LabelSuperseded }

// valueKind reports whether a token kind carries a claim's value (a number with its unit, a version); the other
// kinds name the claim's subject.
func valueKind(k string) bool { return k == "number_unit" || k == "version" }

// values returns the claim's values in the order they are written: the text of its number-with-unit and version
// tokens. A claim without one states no value, so it cannot be half of a value conflict: a table cell that lists
// parameter names (`full`, `zero`) differs from another document's cell (`full_<u>`, `zero_<u>`) in its names, and a
// different name is a different thing, not a different value of one thing.
func values(c *Claim) []string {
	var out []string
	for _, t := range c.Tokens {
		if valueKind(t.Kind) && t.Value != "" {
			out = append(out, t.Value)
		}
	}
	return out
}

// subjectKey is the key of claims about the same thing: the claim's words with its values masked, and the names it
// mentions (every checkable token that is not a value) kept exactly as written. So "CAN id 0x1F201 at 10 Hz" and
// "... at 20 Hz" meet, a different id does not, and neither do two names that only look alike (`depth` and
// `depth_m`, `window` and `window_h`): splitting a name into words would drop the suffix and call them one subject.
// Empty when the claim has no value or names no subject token.
func subjectKey(c *Claim) string {
	var subj []string
	hasValue := false
	toks := slices.Clone(c.Tokens)
	// Longest first, so a name that contains another ("depth_m", "depth") is masked whole.
	slices.SortStableFunc(toks, func(a, b Token) int { return cmp.Compare(len(b.Value), len(a.Value)) })
	s := strings.ToLower(c.Text)
	for _, t := range toks {
		if t.Value == "" {
			continue
		}
		if valueKind(t.Kind) {
			hasValue = true
			s = strings.ReplaceAll(s, strings.ToLower(t.Value), " # ")
			continue
		}
		s = strings.ReplaceAll(s, strings.ToLower(t.Value), " #s ")
	}
	for _, t := range c.Tokens { // in the order written
		if !valueKind(t.Kind) && t.Value != "" {
			subj = append(subj, strings.ToLower(t.Value))
		}
	}
	if !hasValue || len(subj) == 0 {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(words(s), " ") + "\x1f" + strings.Join(subj, "\x1f")))
	return hex.EncodeToString(sum[:])
}

// valuesDisagree reports whether two claims about one subject state different values: the same number of values,
// and at least one pair that valuesAgree does not read as the same value in another notation.
func valuesDisagree(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !valuesAgree(a[i], b[i]) {
			return true
		}
	}
	return false
}

// conflicts pairs the claims of different documents that are about the same thing (subjectKey) and state different
// values for it. Only the values are compared: the stored value signature also holds the identifiers and bare
// numbers the claim key masks, and those are part of what the claim is about.
func conflicts(cl []Claim) []Hit {
	groups := map[string][]int{}
	vals := map[int][]string{}
	for i := range cl {
		c := &cl[i]
		if inactive(c) {
			continue
		}
		if k := subjectKey(c); k != "" {
			groups[k] = append(groups[k], i)
			vals[i] = values(c)
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	peers := map[int]map[int]struct{}{}
	for _, k := range keys {
		g := groups[k]
		if len(g) > MaxBucket {
			g = g[:MaxBucket]
		}
		for _, a := range g {
			for _, b := range g {
				if a != b && cl[a].Doc != cl[b].Doc && valuesDisagree(vals[a], vals[b]) {
					if peers[a] == nil {
						peers[a] = map[int]struct{}{}
					}
					peers[a][b] = struct{}{}
				}
			}
		}
	}
	ids := make([]int, 0, len(peers))
	for a := range peers {
		ids = append(ids, a)
	}
	slices.Sort(ids)
	var hits []Hit
	for _, a := range ids {
		ps := make([]int, 0, len(peers[a]))
		for b := range peers[a] {
			ps = append(ps, b)
		}
		slices.SortFunc(ps, func(x, y int) int { return cmp.Or(cmp.Compare(cl[x].Path, cl[y].Path), cmp.Compare(x, y)) })
		if len(ps) > MaxPeers {
			ps = ps[:MaxPeers]
		}
		hits = append(hits, Hit{Kind: KindConflict, Claim: a, Peers: ps})
	}
	return hits
}

// ---- certainty escalation ----

// Pair is a hedged or speculative origin and a later claim, both with the fields Escalation reads.
type Pair struct{ Origin, Later Claim }

// Escalation reports, for each pair, whether Later states as fact what Origin hedged: the claims are about the
// same subject (they share at least MinSharedTokens checkable tokens, and the Jaccard of their masked texts is at
// least MinJaccard), Origin is hedged or speculative, Later is asserted, Later's document has authority label
// Current or better, the origin is another document that is not newer than Later's (when both creation times are
// known), and nothing new backs Later: its state is neither supported nor verified. This is the single test the
// refusal weakest-link check (m5-10) uses too; it is pure and reads only the pair.
func Escalation(pairs []Pair) []bool {
	out := make([]bool, len(pairs))
	for i := range pairs {
		out[i] = escalates(&pairs[i].Origin, &pairs[i].Later)
	}
	return out
}

func authorityRank(l string) int {
	switch l {
	case LabelSourceOfTruth:
		return 2
	case LabelCurrent:
		return 1
	}
	return 0
}

// laterAuthority reports whether a document with authority label l can hold the later, asserted claim of an
// escalation: Source of truth, Current, and Working notes too. Spec §10.9 says "Current or better"; Working notes is
// added because an asserted fact in a summary or notes file is what readers and agents copy (the premiseRefusal
// story: CAPTURE_SUMMARY.md is labelled Working notes), decisions/fp-27c-keys.md. Proposals, historical and
// superseded documents and unknown labels stay out.
func laterAuthority(l string) bool {
	return authorityRank(l) >= 1 || l == LabelWorkingNotes
}

func escalates(o, l *Claim) bool {
	switch {
	case o.Assertion != AssertHedged && o.Assertion != AssertSpeculative:
		return false
	case l.Assertion != AssertAsserted:
		return false
	case o.Doc == l.Doc:
		return false
	case !laterAuthority(l.Authority):
		return false
	case l.State == StateSupported || l.State == StateVerified || l.StateJudged || l.Verified:
		return false
	case o.CreatedMs > 0 && l.CreatedMs > 0 && o.CreatedMs > l.CreatedMs:
		return false
	}
	return SameSubject(o, l)
}

// SameSubject is the subject test of the escalation rule: the claims share a checkable token, and either their
// masked texts are alike (word Jaccard at least MinJaccard) or they make the same statement (one pattern_key: the
// same normalised subject, predicate and object). The second path keeps a short statement such as "Our binnacle is
// S12X" paired with its hedged origin when one of them goes on with another clause ("…, so the loader applies"),
// which the Jaccard of whole sentences misses (decisions/fp-27c-keys.md).
func SameSubject(a, b *Claim) bool {
	shared := 0
	for _, x := range a.Tokens {
		for _, y := range b.Tokens {
			if sameToken(x.Value, y.Value) {
				shared++
				break
			}
		}
	}
	if shared < MinSharedTokens {
		return false
	}
	return (a.PatternKey != "" && a.PatternKey == b.PatternKey) || jaccard(maskedWords(a), maskedWords(b)) >= MinJaccard
}

func sameToken(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	return utf8.RuneCountInString(a) >= PrefixTokenLen && strings.HasPrefix(b, a)
}

func bucketKey(v string) string {
	r := []rune(strings.ToLower(v))
	if len(r) > PrefixTokenLen {
		r = r[:PrefixTokenLen]
	}
	return string(r)
}

func escalations(cl []Claim) []Hit {
	origins, laters := map[string][]int{}, map[string][]int{}
	for i := range cl {
		c := &cl[i]
		for _, t := range c.Tokens {
			k := bucketKey(t.Value)
			if k == "" {
				continue
			}
			switch {
			case c.Assertion == AssertHedged || c.Assertion == AssertSpeculative:
				origins[k] = append(origins[k], i)
			case c.Assertion == AssertAsserted && laterAuthority(c.Authority):
				laters[k] = append(laters[k], i)
			}
		}
	}
	keys := make([]string, 0, len(laters))
	for k := range laters {
		if len(origins[k]) > 0 {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	found := map[int]map[int]struct{}{}
	for _, k := range keys {
		os, ls := capBucket(origins[k]), capBucket(laters[k])
		for _, l := range ls {
			for _, o := range os {
				if escalates(&cl[o], &cl[l]) {
					if found[l] == nil {
						found[l] = map[int]struct{}{}
					}
					found[l][o] = struct{}{}
				}
			}
		}
	}
	ids := make([]int, 0, len(found))
	for l := range found {
		ids = append(ids, l)
	}
	slices.Sort(ids)
	hits := make([]Hit, 0, len(ids))
	for _, l := range ids {
		ps := make([]int, 0, len(found[l]))
		for o := range found[l] {
			ps = append(ps, o)
		}
		slices.SortFunc(ps, func(x, y int) int {
			return cmp.Or(cmp.Compare(cl[x].Path, cl[y].Path), cmp.Compare(cl[x].StartByte, cl[y].StartByte))
		})
		if len(ps) > MaxPeers {
			ps = ps[:MaxPeers]
		}
		hits = append(hits, Hit{Kind: KindEscalate, Claim: l, Peers: ps})
	}
	return hits
}

func capBucket(b []int) []int {
	b = slices.Compact(slices.Sorted(slices.Values(b)))
	if len(b) > MaxBucket {
		b = b[:MaxBucket]
	}
	return b
}

// ---- masked text ----

// words lower-cases s and splits it into words of two or more characters (and "#", the mask).
func words(s string) []string {
	f := strings.FieldsFunc(s, func(r rune) bool { return r != '#' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	out := f[:0]
	for _, w := range f {
		if utf8.RuneCountInString(w) >= 2 || w == "#" {
			out = append(out, w)
		}
	}
	return out
}

// maskedWords is the word set of the claim text with every checkable token replaced by "#".
func maskedWords(c *Claim) map[string]struct{} {
	s := strings.ToLower(c.Text)
	toks := slices.Clone(c.Tokens)
	slices.SortFunc(toks, func(a, b Token) int { return cmp.Compare(len(b.Value), len(a.Value)) })
	for _, t := range toks {
		if t.Value != "" {
			s = strings.ReplaceAll(s, strings.ToLower(t.Value), " # ")
		}
	}
	set := map[string]struct{}{}
	for _, w := range words(s) {
		set[w] = struct{}{}
	}
	return set
}

func jaccard(a, b map[string]struct{}) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for w := range a {
		if _, ok := b[w]; ok {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}

// ---- candidates ----

// Detail is the JSON detail of a claim's evidence row.
type Detail struct {
	Role           string `json:"role"` // claim | conflicts_with | hedged_origin
	ClaimKey       string `json:"claim_key"`
	ValueSignature string `json:"value_signature,omitempty"`
	Assertion      string `json:"assertion,omitempty"`
	Label          string `json:"label,omitempty"`
	Quote          string `json:"quote"`
	State          string `json:"state,omitempty"`
	Verified       bool   `json:"verified,omitempty"`
	// Later-claim facts of an escalation.
	LaterAssertion     string `json:"later_assertion,omitempty"`
	NewDirectEvidence  *bool  `json:"new_direct_evidence,omitempty"`
	JudgedVerification *bool  `json:"judged_verification,omitempty"`
}

// Candidates turns hits into finding candidates.
func Candidates(in *Input, hits []Hit) ([]engine.Candidate, error) {
	out := make([]engine.Candidate, 0, len(hits))
	for i := range hits {
		c, err := candidate(in, &hits[i])
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func line(in *Input, c *Claim) int {
	ls := in.LineStarts[c.Doc]
	if len(ls) == 0 {
		return 0
	}
	return sort.SearchInts(ls, c.StartByte+1)
}

func excerpt(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > engine.MaxExcerpt {
		s = string([]rune(s)[:engine.MaxExcerpt])
	}
	return s
}

func evidenceOf(in *Input, c *Claim, d Detail) (engine.Evidence, error) {
	d.ClaimKey, d.Quote = c.ClaimKey, excerpt(c.Text)
	raw, err := json.Marshal(d)
	if err != nil {
		return engine.Evidence{}, err
	}
	ln := line(in, c)
	return engine.Evidence{Kind: engine.EvidenceLocation, Path: c.Path, ContentOID: c.ContentOID, StartLine: ln, EndLine: ln,
		Excerpt: excerpt(c.Text), Detail: raw}, nil
}

func candidate(in *Input, h *Hit) (engine.Candidate, error) {
	c := &in.Claims[h.Claim]
	vals := map[string]string{"doc_path": c.Path, "doc_name": engine.DocName(c.Path), "claim": excerpt(c.Text)}
	var (
		rule  engine.RuleID
		sev   engine.Severity
		basis = engine.Observed
		d     Detail
		tpl   [3]string // title, fix prompt, summary
		ekey  = c.ClaimKey + "#" + strconv.Itoa(c.Ordinal)
	)
	switch h.Kind {
	case KindLost:
		rule, sev, tpl = RuleLostEvidence, engine.Medium, [3]string{titleLost, fixLost, summaryLost}
		if c.Verified {
			sev = engine.High
		}
		vals["state"] = c.State
		vals["state_text"] = "the code it was checked against has changed since"
		if c.State == StateContradicted {
			vals["state_text"] = "the code now says something different, or what it relied on is gone"
		}
		d = Detail{Role: "claim", State: c.State, Verified: c.Verified}
	case KindConflict:
		rule, sev, tpl = RuleValueConflict, engine.Medium, [3]string{titleConflict, fixConflict, summaryConflict}
		p := &in.Claims[h.Peers[0]]
		vals["other_path"], vals["other_claim"] = p.Path, excerpt(p.Text)
		vals["doc_name"], vals["other_name"] = engine.DocNames(c.Path, p.Path)
		d = Detail{Role: "claim", ValueSignature: c.ValueSignature}
	default:
		rule, sev, basis, tpl = RuleCertaintyEscal, engine.Medium, engine.Inferred, [3]string{titleEscal, fixEscal, summaryEscal}
		o := &in.Claims[h.Peers[0]]
		vals["origin_path"], vals["origin_assertion"] = o.Path, o.Assertion
		vals["origin_how"] = "uncertain"
		if o.Assertion == AssertSpeculative {
			vals["origin_how"] = "a guess"
		}
		no := false
		d = Detail{Role: "claim", Assertion: c.Assertion, LaterAssertion: c.Assertion, NewDirectEvidence: &no, JudgedVerification: &no}
	}
	title, err := engine.RenderTemplate(tpl[0], vals)
	if err != nil {
		return engine.Candidate{}, err
	}
	fix, err := engine.RenderTemplate(tpl[1], vals)
	if err != nil {
		return engine.Candidate{}, err
	}
	summary, err := engine.RenderTemplate(tpl[2], vals)
	if err != nil {
		return engine.Candidate{}, err
	}
	ev, err := evidenceOf(in, c, d)
	if err != nil {
		return engine.Candidate{}, err
	}
	evs := []engine.Evidence{ev}
	role := map[string]string{KindConflict: "conflicts_with", KindEscalate: "hedged_origin"}[h.Kind]
	for _, pi := range h.Peers {
		p := &in.Claims[pi]
		e, err := evidenceOf(in, p, Detail{Role: role, ValueSignature: p.ValueSignature, Assertion: p.Assertion, Label: p.Label})
		if err != nil {
			return engine.Candidate{}, err
		}
		evs = append(evs, e)
	}
	return engine.Candidate{
		Rule: rule, Subject: engine.Subject{Kind: engine.NodeDoc, ID: c.Doc, Path: c.Path, Line: line(in, c)},
		SubjectKey: c.Doc, EvidenceKey: ekey, Evidence: evs, Severity: sev, Basis: basis, Title: title,
		Explanation: engine.Explanation{Summary: summary}, FixPrompt: fix,
	}, nil
}
