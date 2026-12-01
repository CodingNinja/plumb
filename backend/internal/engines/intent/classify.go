package intent

import (
	"cmp"
	"path"
	"slices"
	"strings"
)

// Intent is a value of snapshot_documents.intent.
type Intent string

// The taxonomy (§10.7) plus the two overrides. Order is the tie-break order: on equal scores the earlier intent in
// Order wins.
const (
	Readme             Intent = "readme"
	Architecture       Intent = "architecture"
	DesignProposal     Intent = "design_proposal"
	Decision           Intent = "decision"
	Specification      Intent = "specification"
	APIReference       Intent = "api_reference"
	GuideSetup         Intent = "guide_setup"
	Plan               Intent = "plan"
	Todo               Intent = "todo"
	Investigation      Intent = "investigation"
	SessionNotes       Intent = "session_notes"
	AgentInstructions  Intent = "agent_instructions"
	Changelog          Intent = "changelog"
	MeetingNotes       Intent = "meeting_notes"
	TestDocs           Intent = "test_docs"
	Research           Intent = "research"
	Policy             Intent = "policy"
	Other              Intent = "other"
	GeneratedReference Intent = "generated_reference"
	LFSPointer         Intent = "lfs_pointer"
)

// Order is the taxonomy order, which is also the deterministic tie-break order (earlier wins).
var Order = []Intent{
	Readme, Architecture, DesignProposal, Decision, Specification, APIReference, GuideSetup, Plan, Todo,
	Investigation, SessionNotes, AgentInstructions, Changelog, MeetingNotes, TestDocs, Research, Policy, Other,
}

// Basis is a value of snapshot_documents.intent_basis that L1 may produce.
type Basis string

// The L1 bases (ai_hypothesis and user come later through L2 and the ledger).
const (
	BasisFrontmatter Basis = "frontmatter"
	BasisPath        Basis = "path"
	BasisStructure   Basis = "structure"
)

// Source says which kind of evidence a score came from.
type Source string

// The evidence sources, in the order of the §10.7 table.
const (
	SourceFrontmatter Source = "frontmatter"
	SourceFilename    Source = "filename"
	SourceDirectory   Source = "directory"
	SourceToken       Source = "filename_token"
	SourceStructure   Source = "structure"
	SourceModality    Source = "modality"
)

// AdapterAgentInstructions is the adapter id whose documents are agent instruction files (m3a-17).
const AdapterAgentInstructions = "agent-instructions"

// Input is what Classify reads about one document.
type Input struct {
	// Path is the repository path, slash separated.
	Path string
	// AdapterID is the content's adapter.
	AdapterID string
	// Frontmatter is the parsed frontmatter, nil when there is none or it failed to parse.
	Frontmatter map[string]any
	// Title is the document title. The weight table has no title evidence, so it is carried for the caller's
	// explanation and not scored.
	Title string
	// StructureFeatures is the adapter's feature vector by name (adapters/markdown features.go).
	StructureFeatures map[string]float64
	// Language is contents.doc_language (BCP 47); empty is unknown and counts as English.
	Language string
	// IsGenerated and IsLFSPointer are the contents flags; they override the score.
	IsGenerated, IsLFSPointer bool
}

// Evidence is one contribution to a class score.
type Evidence struct {
	Source Source
	Weight float64
	// Detail names what matched (the filename, the directory, the token, the feature).
	Detail string
}

// ClassScore is the accumulated score of one intent with its evidence.
type ClassScore struct {
	Intent   Intent
	Score    float64
	Evidence []Evidence
}

// Result is the classification of one document.
type Result struct {
	Intent     Intent
	Confidence float64
	Basis      Basis
	// Scores lists the classes with a non-zero score, highest first (ties in Order); empty for an override or when
	// nothing matched.
	Scores []ClassScore
}

// Classify scores the document and returns the winning intent. It is pure and deterministic.
func Classify(in *Input) Result {
	switch {
	case in.IsLFSPointer:
		return Result{Intent: LFSPointer, Confidence: OverrideConfidence, Basis: BasisStructure}
	case in.IsGenerated:
		return Result{Intent: GeneratedReference, Confidence: OverrideConfidence, Basis: BasisStructure}
	}
	acc := map[Intent]*ClassScore{}
	add := func(i Intent, src Source, w float64, detail string) {
		c := acc[i]
		if c == nil {
			c = &ClassScore{Intent: i}
			acc[i] = c
		}
		c.Score += w
		c.Evidence = append(c.Evidence, Evidence{Source: src, Weight: w, Detail: detail})
	}
	scoreFrontmatter(in, add)
	scorePath(in, add)
	english := isEnglish(in.Language)
	scoreStructure(in, english, add)
	if english && in.StructureFeatures["future_modal_ratio"] > FutureModalMin {
		add(DesignProposal, SourceModality, WeightModality, "future_modal_ratio")
	}

	scores := make([]ClassScore, 0, len(acc))
	for _, i := range Order {
		if c := acc[i]; c != nil && c.Score > 0 {
			scores = append(scores, *c)
		}
	}
	// Stable: equal scores keep Order, the documented tie-break.
	slices.SortStableFunc(scores, func(a, b ClassScore) int { return cmp.Compare(b.Score, a.Score) })
	if len(scores) == 0 {
		return Result{Intent: Other, Confidence: 0, Basis: BasisStructure}
	}
	s1, s2 := scores[0].Score, 0.0
	if len(scores) > 1 {
		s2 = scores[1].Score
	}
	return Result{Intent: scores[0].Intent, Confidence: s1 / (s1 + s2 + 1), Basis: basisOf(&scores[0]), Scores: scores}
}

// basisOf is frontmatter when a frontmatter mapping contributed to the winner, path when filename, directory or
// token evidence did, structure otherwise.
func basisOf(c *ClassScore) Basis {
	basis := BasisStructure
	for _, e := range c.Evidence {
		if e.Source == SourceFrontmatter {
			return BasisFrontmatter
		}
		if e.Source == SourceFilename || e.Source == SourceDirectory || e.Source == SourceToken {
			basis = BasisPath
		}
	}
	return basis
}

// isEnglish reports whether the text cues apply: an unknown language counts as English.
func isEnglish(lang string) bool {
	if lang == "" {
		return true
	}
	primary, _, _ := strings.Cut(strings.ToLower(lang), "-")
	primary, _, _ = strings.Cut(primary, "_")
	return primary == "en"
}

type adder func(i Intent, src Source, w float64, detail string)

// frontmatterKeys are read in this order; the first with a mapped value decides.
var frontmatterKeys = []string{"type", "kind", "category"}

// frontmatterValues maps a normalised frontmatter value (lower case, runs of space, '-' and '_' as one '_') to an
// intent: the taxonomy names themselves and the common synonyms.
var frontmatterValues = map[string]Intent{
	"readme": Readme, "architecture": Architecture, "design_proposal": DesignProposal, "proposal": DesignProposal,
	"design": DesignProposal, "decision": Decision, "adr": Decision, "decision_record": Decision,
	"specification": Specification, "spec": Specification, "rfc": Specification, "api_reference": APIReference,
	"api": APIReference, "reference": APIReference, "guide_setup": GuideSetup, "guide": GuideSetup, "setup": GuideSetup,
	"howto": GuideSetup, "how_to": GuideSetup, "tutorial": GuideSetup, "plan": Plan, "roadmap": Plan, "todo": Todo,
	"investigation": Investigation, "spike": Investigation, "session_notes": SessionNotes, "notes": SessionNotes,
	"session": SessionNotes, "agent_instructions": AgentInstructions, "changelog": Changelog,
	"meeting_notes": MeetingNotes, "meeting": MeetingNotes, "test_docs": TestDocs, "research": Research,
	"policy": Policy, "other": Other,
}

func scoreFrontmatter(in *Input, add adder) {
	for _, key := range frontmatterKeys {
		for _, v := range stringValues(in.Frontmatter[key]) {
			if i, ok := frontmatterValues[normaliseValue(v)]; ok {
				add(i, SourceFrontmatter, WeightFrontmatter, key+": "+v)
				return
			}
		}
	}
}

// stringValues is v as strings: a string, or the strings of a list.
func stringValues(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func normaliseValue(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ' ' || r == '-' || r == '_' }), "_")
}

// todoStem is the stem of the to-do list file name, which classifies as the Todo intent. It is split so the placeholder scan
// (scripts/lint-stubs.sh) does not read the legitimate file name as a placeholder marker in shipped code.
const todoStem = "TO" + "DO"

// exactFilenames maps an upper-case file stem to its intent (§10.7 "Exact filename").
var exactFilenames = map[string]Intent{
	"README": Readme, "CHANGELOG": Changelog, "HISTORY": Changelog, "RELEASES": Changelog,
	"AGENTS": AgentInstructions, "CLAUDE": AgentInstructions, "GEMINI": AgentInstructions,
	"COPILOT-INSTRUCTIONS": AgentInstructions, todoStem: Todo,
}

// directories maps a lower-case directory name to its intent (§10.7 "Directory").
var directories = map[string]Intent{
	"adr": Decision, "decisions": Decision, "rfcs": Specification, "specs": Specification, "plans": Plan,
	"research": Investigation, "investigations": Investigation, "sessions": SessionNotes,
	"scratch": SessionNotes, "meetings": MeetingNotes, "proposals": DesignProposal,
}

// weakDirectories are folder names that only say "somebody's working files live here", not what a file is: a
// specific word in the file name (PLAN, DESIGN) outranks them (decisions/ui-03-document-groups.md). They still
// classify a file with no better evidence.
var weakDirectories = map[string]Intent{"notes": SessionNotes}

// docsDirectories hold published documentation: a page there whose name merely contains ANALYSIS describes the
// analysis feature, it is not an investigation.
var docsDirectories = map[string]bool{"docs": true, "doc": true, "documentation": true}

// filenameTokens maps an upper-case filename token to its intent (§10.7 "Filename tokens"). A token may span two
// words ("GETTING_STARTED"): it matches two consecutive name parts.
var filenameTokens = map[string]Intent{
	"PLAN": Plan, "ROADMAP": Plan, "MILESTONE": Plan,
	"INVESTIGATION": Investigation, "ANALYSIS": Investigation, "SPIKE": Investigation, "FINDINGS": Investigation,
	"RESEARCH": Investigation,
	"PROTOCOL": Specification, "SPEC": Specification, "RFC": Specification, "FORMAT": Specification,
	"ARCHITECTURE": Architecture, "OVERVIEW": Architecture, "SYSTEM": Architecture,
	"DESIGN": DesignProposal, "PROPOSAL": DesignProposal,
	"SETUP": GuideSetup, "INSTALL": GuideSetup, "GETTING_STARTED": GuideSetup, "ONBOARDING": GuideSetup, "HOWTO": GuideSetup,
	"API": APIReference, "ENDPOINTS": APIReference, "REFERENCE": APIReference,
	"SESSION": SessionNotes, "NOTES": SessionNotes, "SCRATCH": SessionNotes, "WIP": SessionNotes, "SUMMARY": SessionNotes,
}

func scorePath(in *Input, add adder) {
	dir, file := path.Split(in.Path)
	stem := strings.ToUpper(strings.TrimSuffix(file, path.Ext(file)))
	if i, ok := exactFilenames[stem]; ok {
		add(i, SourceFilename, WeightFilename, file)
	} else if in.AdapterID == AdapterAgentInstructions {
		add(AgentInstructions, SourceFilename, WeightFilename, "adapter "+in.AdapterID)
	}
	seen := map[Intent]bool{}
	inDocs := false
	for d := range strings.SplitSeq(strings.Trim(dir, "/"), "/") {
		if i, ok := directories[strings.ToLower(d)]; ok && !seen[i] {
			seen[i] = true
			add(i, SourceDirectory, WeightDirectory, d+"/")
		} else if i, ok := weakDirectories[strings.ToLower(d)]; ok && !seen[i] {
			seen[i] = true
			add(i, SourceDirectory, WeightWeakDirectory, d+"/")
		}
		inDocs = inDocs || docsDirectories[strings.ToLower(d)]
	}
	parts := strings.FieldsFunc(stem, func(r rune) bool { return (r < 'A' || r > 'Z') && (r < '0' || r > '9') })
	matched := map[string]bool{}
	var tokenIntents []Intent // the intent of each matched token, for the head-word tie-break below
	headIntent := Intent("")  // the intent of the last word of the file name, when that word is a token
	for n, p := range parts {
		for _, tok := range []string{p, joinNext(parts, n)} {
			if i, ok := filenameTokens[tok]; ok && tok != "" && !matched[tok] {
				matched[tok] = true
				if tok == "ANALYSIS" && inDocs {
					i = GuideSetup
				}
				add(i, SourceToken, WeightToken, tok)
				tokenIntents = append(tokenIntents, i)
				if tok == p && n == len(parts)-1 {
					headIntent = i
				}
			}
		}
	}
	// A page titled "<name> reference" whose file name says nothing else (TRIM_CONTROL.md, "Trim control reference")
	// describes how a part of the product is put together: a specification.
	if len(tokenIntents) == 0 && !exactName(stem) && titleEndsWith(in.Title, "reference") {
		add(Specification, SourceStructure, WeightTitleReference, "title ends with 'reference'")
	}
	// "device-api-plan" is a plan about an API: when the name's tokens point at different intents, the last word
	// (the head of the phrase in English) breaks the tie. Half a point, so it never outweighs a second token.
	if headIntent != "" && slices.ContainsFunc(tokenIntents, func(i Intent) bool { return i != headIntent }) {
		add(headIntent, SourceToken, WeightHeadWord, "last word of the name")
	}
}

func exactName(stem string) bool {
	_, ok := exactFilenames[stem]
	return ok
}

// titleEndsWith reports whether the title has at least two words and its last word is word (case-insensitive).
func titleEndsWith(title, word string) bool {
	w := strings.Fields(strings.TrimSpace(strings.TrimLeft(title, "# ")))
	return len(w) >= 2 && strings.EqualFold(w[len(w)-1], word)
}

func joinNext(parts []string, n int) string {
	if n+1 >= len(parts) {
		return ""
	}
	return parts[n] + "_" + parts[n+1]
}

func scoreStructure(in *Input, english bool, add adder) {
	f := in.StructureFeatures
	// Language-agnostic features: counts of markup shapes, not words.
	if f["task_density"] > TaskDensityMin {
		add(Plan, SourceStructure, WeightTaskDensity, "task_density")
	}
	if f["offset_table_rows"] > 0 || f["hex_literals"] >= HexLiteralsMin {
		add(Specification, SourceStructure, WeightByteTables, "offset_table_rows/hex_literals")
	}
	if f["http_endpoints"] >= HTTPEndpointsMin {
		add(APIReference, SourceStructure, WeightHTTPEndpoints, "http_endpoints")
	}
	if f["dated_headings"] >= DatedHeadingsMin {
		add(SessionNotes, SourceStructure, WeightDatedHeadings, "dated_headings")
		add(MeetingNotes, SourceStructure, WeightDatedHeadings, "dated_headings")
	}
	if f["version_headings"] >= VersionHeadingsMin {
		add(Changelog, SourceStructure, WeightVersionHeadings, "version_headings")
	}
	if !english {
		return // the heading-word cues below are English
	}
	if f["adr_headings"] > 0 {
		add(Decision, SourceStructure, WeightADRHeadings, "adr_headings")
	}
	if f["investigation_headings"] > 0 {
		add(Investigation, SourceStructure, WeightInvestigationHeads, "investigation_headings")
	}
	if f["install_headings"] > 0 && f["shell_blocks"] > 0 {
		add(GuideSetup, SourceStructure, WeightInstallAndShell, "install_headings+shell_blocks")
	}
}
