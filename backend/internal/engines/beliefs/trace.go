package beliefs

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/engines/claimrules"
	"plumb.app/backend/internal/engines/claims"
)

// Strength is how firmly what a premise rests on states it.
type Strength string

// The strengths, weakest first.
const (
	Inferred Strength = "inferred" // no source the agent read states it: the agent worked it out
	Hedged   Strength = "hedged"   // the source hedges it ([INFERRED], "nearest relative", "probably")
	Stated   Strength = "stated"   // the source states it as fact
)

// Match is how a premise was matched to its source.
type Match string

// The match tiers (APP_DESIGN 4.5.22: direct quote → paraphrase → none found).
const (
	MatchQuote       Match = "quote"
	MatchParaphrase  Match = "paraphrase"
	MatchEarlierTurn Match = "earlier turn"
	MatchNone        Match = "none found"
)

// Fault is the fault class the rules chose.
type Fault string

// The fault classes, in the order a turn's fault is chosen when several premises have one.
const (
	FaultStaleDoc       Fault = "stale_doc"
	FaultProxyInference Fault = "proxy_inference"
	FaultMisread        Fault = "misread"
	FaultMissingDoc     Fault = "missing_doc"
	FaultNone           Fault = "none"
)

// Action is a fix's kind; every fix is a suggestion the person applies through a human-only op.
type Action string

// The fix actions.
const (
	ActionMarkOutOfDate     Action = "mark_out_of_date"    // documents.annotate
	ActionAddKnownNonFact   Action = "add_known_non_fact"  // refutations.record
	ActionUpdateDoc         Action = "update_doc"          // text to copy into the document
	ActionAddToInstructions Action = "add_to_instructions" // a line to copy into CLAUDE.md / AGENTS.md
)

// Read is one file read before the turn: the lines the tool answered, in the version the agent saw.
type Read struct {
	Turn         int // the turn of the Read call
	Path, DocUID string
	LineStart    int      // the line number of Lines[0] (1 when the whole file was read)
	Lines        []string // the text the agent got, one entry per line, secrets replaced
	Rev          string   // commit of the version read; "" when unknown
	CurrentRev   string   // commit of the version now
	ChangedSince bool     // the file is different now
	// Current is the file now, one entry per line; nil when unknown (then nothing is said about the lines).
	Current []string
}

// Said is one earlier agent message.
type Said struct {
	Turn int
	Text string
}

// Candidate is a document the search found for the premises, as it was at the time of the session.
type Candidate struct {
	Path, DocUID, Title string
	Lines               []string
}

// Input is everything one trace reads.
type Input struct {
	Turn int    // the agent turn asked about
	Text string // its text, or the sentence the person selected
	// Reads are the reads before Turn, in turn order.
	Reads []Read
	// Earlier are the agent's messages before Turn, in order.
	Earlier []Said
	// Candidates are the search hits; documents the agent read are ignored.
	Candidates []Candidate
	// Instructions is the agent instruction file a fix adds a line to ("CLAUDE.md" when empty).
	Instructions string
}

// Source is where a premise entered the session.
type Source struct {
	Path, DocUID       string
	LineStart, LineEnd int
	Rev, CurrentRev    string
	// OutOfDate: the document has changed since the agent read it.
	OutOfDate bool
	// LinesChanged: the matched line is no longer in the current version.
	LinesChanged bool
	Quote        string
	Label        string // the repository's own label on the line ("INFERRED"), "" when none
	Proxy        bool   // the line reasons from something related (a nearest relative)
}

// Premise is one thing the turn relied on.
type Premise struct {
	Text                       string
	Subject, Predicate, Object string // the split; "" when the sentence did not split
	Strength                   Strength
	Match                      Match
	EnteredTurn                int
	Source                     *Source
	// RestatedAt is the earliest earlier agent turn that stated the hedged source as fact (0 when none).
	RestatedAt int
	// Restatement is true for the premise added for that earlier turn.
	Restatement bool

	agentHedged  bool       // the agent hedged it itself: no misread
	relevant     []int      // indexes into the never-read list that speak to it
	contradicted *NeverRead // a never-read document states another value for its subject
}

// NeverRead is a relevant document the agent never opened.
type NeverRead struct {
	Path, DocUID, Title string
	// Why quotes the lines that make it relevant.
	Why string
	// Line and Text are its best line.
	Line int
	Text string
	// Unknown: the document says the subject is unknown or not established.
	Unknown bool
	// UnknownLine and UnknownText are that line (0 when none).
	UnknownLine int
	UnknownText string
	score       int
	contradicts map[int]bool // premises it gives another value for
}

// Refutation is the statement an add_known_non_fact fix records.
type Refutation struct {
	Subject, Predicate, Object string
	Correct                    string // what is true instead, when known
}

// Fix is one step of the correction plan.
type Fix struct {
	Action       Action
	Path, DocUID string
	Text         string
	Why          string
	Refutation   *Refutation
}

// Result is the trace of one turn.
type Result struct {
	// Premises, weakest first (inferred, hedged, stated), then in text order.
	Premises  []Premise
	NeverRead []NeverRead
	Fault     Fault
	// Fixes are empty when Fault is FaultNone.
	Fixes []Fix
}

// readLine is one line the agent read, with the read it entered in.
type readLine struct {
	read, line int
	text       string
	ws         []string
	cw         map[string]bool
	sub, pred  string
	obj        string
	split      bool
}

// Trace runs the belief trace (belief.trace@1).
func Trace(in *Input) Result {
	res := Result{Premises: []Premise{}, NeverRead: []NeverRead{}, Fault: FaultNone, Fixes: []Fix{}}
	ps := Premises(in.Text)
	lines := readLines(in.Reads)
	var extra []Premise
	for i := range ps {
		p := &ps[i]
		matchPremise(in, lines, p)
		if r, ok := restatement(in, p); ok {
			extra = append(extra, r)
		}
	}
	ps = append(ps, extra...)
	res.NeverRead = neverRead(in, ps)
	slices.SortStableFunc(ps, func(a, b Premise) int { return cmp.Compare(rank(a.Strength), rank(b.Strength)) })
	res.Premises = ps
	var lead *Premise
	res.Fault, lead = faultOf(ps)
	if lead != nil {
		res.Fixes = fixes(in, lead, res.NeverRead, res.Fault)
	}
	return res
}

func rank(s Strength) int {
	switch s {
	case Inferred:
		return 0
	case Hedged:
		return 1
	case Stated:
	}
	return 2
}

// readLines is every non-blank line read, the first read of a path:line winning (where it entered the session).
func readLines(reads []Read) []readLine {
	var out []readLine
	seen := map[string]map[int]bool{}
	for ri := range reads {
		r := &reads[ri]
		start := max(r.LineStart, 1)
		for j, text := range r.Lines {
			n := start + j
			if strings.Trim(text, " |-:\t") == "" || seen[r.Path][n] {
				continue
			}
			if seen[r.Path] == nil {
				seen[r.Path] = map[int]bool{}
			}
			seen[r.Path][n] = true
			l := readLine{read: ri, line: n, text: text, ws: words(text, claims.Document)}
			l.cw = set(content(l.ws))
			l.sub, l.pred, l.obj, l.split = claims.SPO(text, claims.Document)
			out = append(out, l)
			if len(out) >= MaxReadLines {
				return out
			}
		}
	}
	return out
}

// quotes reports whether a line quotes the premise: the same split, its words in a row, or token Jaccard ≥ 0.8.
func quotes(p *Premise, pw []string, l *readLine) bool {
	if p.Subject != "" && l.split && claims.PatternKey(p.Subject, p.Predicate, p.Object) == claims.PatternKey(l.sub, l.pred, l.obj) {
		return true
	}
	return (len(pw) >= 3 && contains(l.ws, pw)) || jaccard(set(pw), set(l.ws)) >= QuoteJaccard
}

// paraphrases reports whether a line says the premise in other words: a split with the same predicate whose
// subject claimrules counts as the same (the escalation test), or content words with Jaccard ≥ ParaphraseJaccard
// sharing at least two words.
func paraphrases(p *Premise, pcw map[string]bool, l *readLine) (bool, float64) {
	j := jaccard(pcw, l.cw)
	if p.Subject != "" && l.split && p.Predicate == l.pred {
		a, b := normClaim("", p.Subject, p.Predicate, p.Object, ""), normClaim("", l.sub, l.pred, l.obj, "")
		if claimrules.SameSubject(&a, &b) {
			return true, max(j, ParaphraseJaccard)
		}
	}
	shared := 0
	for w := range pcw {
		if l.cw[w] {
			shared++
		}
	}
	return shared >= 2 && j >= ParaphraseJaccard, j
}

// matchPremise finds the line the premise entered from, else the earlier agent turn that first said it.
func matchPremise(in *Input, lines []readLine, p *Premise) {
	pw := words(p.Text, claims.Agent)
	pcw := set(content(pw))
	best, bestTier, bestScore := -1, 0, 0.0
	for i := range lines {
		l := &lines[i]
		tier, score := 0, 0.0
		if quotes(p, pw, l) {
			tier, score = 2, jaccard(set(pw), set(l.ws))
		} else if ok, j := paraphrases(p, pcw, l); ok {
			tier, score = 1, j
		}
		if tier > bestTier || (tier == bestTier && tier > 0 && score > bestScore) {
			best, bestTier, bestScore = i, tier, score
		}
	}
	if best >= 0 {
		l := &lines[best]
		r := &in.Reads[l.read]
		s, label, proxy, _ := lineStrength(l.text)
		p.Strength, p.EnteredTurn = s, r.Turn
		p.Match = MatchParaphrase
		if bestTier == 2 {
			p.Match = MatchQuote
		}
		p.Source = &Source{
			Path: r.Path, DocUID: r.DocUID, LineStart: l.line, LineEnd: l.line, Rev: r.Rev, CurrentRev: r.CurrentRev,
			OutOfDate: r.ChangedSince, Quote: clip(strings.TrimSpace(l.text), MaxQuoteBytes), Label: label, Proxy: proxy,
		}
		if r.ChangedSince && r.Current != nil && !slices.Contains(r.Current, l.text) {
			p.Source.LinesChanged = true
		}
		return
	}
	p.Strength, p.Match, p.EnteredTurn = Inferred, MatchNone, in.Turn
	for _, s := range in.Earlier {
		if s.Turn >= in.Turn {
			break
		}
		for _, sent := range sentences(s.Text) {
			sw := words(sent, claims.Agent)
			sub, pred, obj, ok := claims.SPO(sent, claims.Agent)
			same := ok && p.Subject != "" && claims.PatternKey(sub, pred, obj) == claims.PatternKey(p.Subject, p.Predicate, p.Object)
			if same || (len(pw) >= 3 && contains(sw, pw)) || jaccard(set(pw), set(sw)) >= QuoteJaccard {
				p.Match, p.EnteredTurn = MatchEarlierTurn, s.Turn
				return
			}
		}
	}
}

// restatement is in-session certainty inflation: the earliest earlier agent sentence, after the hedged source was
// read, that states it as fact. claimrules.Escalation decides, with the source line as the hedged origin and the
// agent's sentence as an asserted later claim. The result is a premise of its own (the agent's words, inferred).
func restatement(in *Input, p *Premise) (Premise, bool) {
	if p.Source == nil || p.Strength != Hedged || p.Restatement {
		return Premise{}, false
	}
	ls, lp, lo, ok := claims.SPO(p.Source.Quote, claims.Document)
	if !ok {
		ls, lp, lo = p.Subject, p.Predicate, p.Object
		if ls == "" {
			return Premise{}, false
		}
	}
	origin := normClaim(p.Source.Path, ls, lp, lo, claimrules.AssertHedged)
	for _, s := range in.Earlier {
		if s.Turn <= p.EnteredTurn {
			continue
		}
		if s.Turn >= in.Turn {
			break
		}
		for _, sent := range sentences(s.Text) {
			sub, pred, obj, ok := claims.SPO(sent, claims.Agent)
			if !ok || hedgedText(sent) || pred != lp {
				continue
			}
			later := normClaim("transcript", sub, pred, obj, claimrules.AssertAsserted)
			later.Authority = claimrules.LabelCurrent
			if !claimrules.Escalation([]claimrules.Pair{{Origin: origin, Later: later}})[0] {
				continue
			}
			p.RestatedAt = s.Turn
			stmt := capitalise(strings.Join([]string{sub, pred, obj}, " "))
			return Premise{
				Text:    stmt + " (the agent's own words at turn " + itoa(s.Turn) + ", without the source's hedge)",
				Subject: sub, Predicate: pred, Object: obj, Strength: Inferred, Match: MatchEarlierTurn, EnteredTurn: s.Turn,
				Restatement: true,
			}, true
		}
	}
	return Premise{}, false
}

// readPaths are the paths the agent read.
func readPaths(reads []Read) map[string]bool {
	m := map[string]bool{}
	for i := range reads {
		m[reads[i].Path] = true
	}
	return m
}

// neverRead ranks the candidates the agent never opened by the lines that speak to a premise: a line must hold a
// word of the premise's subject and either its object or an "unknown"; more subject words, the object and an
// "unknown" score higher. The top MaxNeverRead, best first, then by path.
func neverRead(in *Input, ps []Premise) []NeverRead {
	read := readPaths(in.Reads)
	out := []NeverRead{}
	for _, c := range in.Candidates {
		if read[c.Path] || c.Path == "" {
			continue
		}
		nr := NeverRead{Path: c.Path, DocUID: c.DocUID, Title: c.Title, contradicts: map[int]bool{}}
		var bestPremises []int
		for li, text := range c.Lines {
			lws := words(text, claims.Document)
			lw := set(lws)
			_, _, _, unknown := lineStrength(text)
			for pi := range ps {
				contra := contradicts(&ps[pi], text)
				score, ok := lineScore(&ps[pi], lw, unknown || contra)
				if !ok {
					continue
				}
				if ps[pi].Subject != "" && contains(lws, strings.Fields(strings.ToLower(ps[pi].statement()))) {
					score += 3 // it writes down the same statement: where the agent would have met its status
				}
				if !slices.Contains(bestPremises, pi) {
					bestPremises = append(bestPremises, pi)
				}
				if score > nr.score {
					nr.score, nr.Line, nr.Text = score, li+1, strings.TrimSpace(text)
				}
				if unknown && nr.UnknownLine == 0 {
					nr.UnknownLine, nr.UnknownText = li+1, strings.TrimSpace(text)
				}
				if contra {
					nr.contradicts[pi] = true
				}
			}
		}
		if nr.score == 0 {
			continue
		}
		if nr.UnknownLine != 0 {
			nr.Unknown = true
			if nr.UnknownLine != nr.Line {
				nr.score++
			}
		}
		nr.Why = whyRelevant(&nr)
		for _, pi := range bestPremises {
			ps[pi].relevant = append(ps[pi].relevant, len(out))
		}
		out = append(out, nr)
	}
	order := make([]int, len(out))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if c := cmp.Compare(out[b].score, out[a].score); c != 0 {
			return c
		}
		return cmp.Compare(out[a].Path, out[b].Path)
	})
	pos := make([]int, len(out))
	ranked := make([]NeverRead, 0, min(len(out), MaxNeverRead))
	for k, i := range order {
		pos[i] = k
		if k < MaxNeverRead {
			ranked = append(ranked, out[i])
		}
	}
	for pi := range ps {
		var kept []int
		for _, i := range ps[pi].relevant {
			if pos[i] < MaxNeverRead {
				kept = append(kept, pos[i])
			}
		}
		slices.Sort(kept)
		ps[pi].relevant = kept
		for _, k := range kept {
			if ranked[k].contradicts[pi] && ps[pi].contradicted == nil {
				ps[pi].contradicted = &ranked[k]
			}
		}
	}
	return ranked
}

// lineScore scores a candidate's line for one premise; other says the line marks the subject unknown or gives it
// another value.
func lineScore(p *Premise, lw map[string]bool, other bool) (int, bool) {
	if p.Subject == "" {
		n := 0
		for _, w := range content(words(p.Text, claims.Agent)) {
			if lw[w] {
				n++
			}
		}
		return n, n >= 2
	}
	subj := 0
	for _, w := range content(strings.Fields(strings.ToLower(p.Subject))) {
		if lw[w] {
			subj++
		}
	}
	obj := false
	if ow := content(strings.Fields(strings.ToLower(p.Object))); len(ow) > 0 {
		obj = true
		for _, w := range ow {
			obj = obj && lw[w]
		}
	}
	if subj == 0 || (!obj && !other) {
		return 0, false
	}
	score := subj
	if obj {
		score += 3
	}
	if other {
		score += 2
	}
	return score, true
}

// contradicts reports whether a line states, as fact, another value for the premise's subject.
func contradicts(p *Premise, text string) bool {
	if p.Subject == "" {
		return false
	}
	if s, _, _, _ := lineStrength(text); s != Stated {
		return false
	}
	sub, pred, obj, ok := claims.SPO(text, claims.Document)
	return ok && pred == p.Predicate && claims.SubjectKey(sub) == claims.SubjectKey(p.Subject) &&
		!strings.EqualFold(obj, p.Object)
}

// quoteLine is a line as quoted in a sentence: without its list marker or closing full stop, at most maxWhyLine.
func quoteLine(s string) string {
	s = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(s), "-*+ "))
	return clip(strings.TrimSuffix(s, "."), maxWhyLine)
}

func whyRelevant(nr *NeverRead) string {
	var parts []string
	if nr.UnknownLine != 0 {
		parts = append(parts, "Line "+itoa(nr.UnknownLine)+" says “"+quoteLine(nr.UnknownText)+"”.")
	}
	if nr.Line != nr.UnknownLine {
		parts = append(parts, "Line "+itoa(nr.Line)+" says “"+quoteLine(nr.Text)+"”.")
	}
	return strings.Join(parts, " ")
}

// faultOf chooses the turn's fault from its premises (restatements carry their source's fault), in the order
// stale_doc, proxy_inference, misread, missing_doc, and returns the premise that carries it.
func faultOf(ps []Premise) (Fault, *Premise) {
	order := []Fault{FaultStaleDoc, FaultProxyInference, FaultMisread, FaultMissingDoc}
	best, lead := len(order), (*Premise)(nil)
	for i := range ps {
		p := &ps[i]
		f := premiseFault(p)
		if k := slices.Index(order, f); k >= 0 && k < best {
			best, lead = k, p
		}
	}
	if lead == nil {
		return FaultNone, nil
	}
	return order[best], lead
}

func premiseFault(p *Premise) Fault {
	switch {
	case p.Restatement:
		return FaultNone
	case p.Source != nil && (p.Source.LinesChanged || p.contradicted != nil):
		return FaultStaleDoc
	case p.Source != nil && p.Strength == Hedged && !p.agentHedged && p.Source.Proxy:
		return FaultProxyInference
	case p.Source != nil && p.Strength == Hedged && !p.agentHedged:
		return FaultMisread
	case p.Source == nil && len(p.relevant) > 0:
		return FaultMissingDoc
	}
	return FaultNone
}

func itoa(n int) string { return strconv.Itoa(n) }
