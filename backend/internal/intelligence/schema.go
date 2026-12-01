package intelligence

// The output schemas of the six v1 tasks (§11.4, the @Generable structs as JSON). Indices cite Input.Evidence by
// position. Every string is model text: the validator caps it and strips control characters, and clients render
// it as plain text (§11.13).

// DocSummary is doc.summarize's output: a one-line hypothesis of what the document says.
type DocSummary struct {
	OneLiner     string `json:"one_liner"`
	Abstract     string `json:"abstract,omitempty"`
	KeySentences []int  `json:"key_sentences"`
}

// ChangeKind is what one concept change did.
type ChangeKind string

// The change kinds.
const (
	ChangeAdded          ChangeKind = "added"
	ChangeRemoved        ChangeKind = "removed"
	ChangeChangedMeaning ChangeKind = "changed_meaning"
	ChangeClarified      ChangeKind = "clarified"
	ChangeReorganized    ChangeKind = "reorganized"
	ChangeCosmetic       ChangeKind = "cosmetic"
)

// ConceptChange is one change of meaning between an old and a new section. OldSentences cite evidence of role
// "old", NewSentences evidence of role "new".
type ConceptChange struct {
	Kind         ChangeKind `json:"kind"`
	Concept      string     `json:"concept"`
	Before       string     `json:"before,omitempty"`
	After        string     `json:"after,omitempty"`
	OldSentences []int      `json:"old_sentences,omitempty"`
	NewSentences []int      `json:"new_sentences,omitempty"`
}

// ChangeExplanation is change.explain's output.
type ChangeExplanation struct {
	Changes []ConceptChange `json:"changes"`
}

// CitedSentence is one sentence of prose with the evidence it rests on.
type CitedSentence struct {
	Text    string `json:"text"`
	Sources []int  `json:"sources"`
}

// AnswerMode says which surface an answer.cite job serves; its payload field "mode".
type AnswerMode string

// The answer modes of v1.
const (
	AnswerAsk         AnswerMode = "ask"          // a typed Ask question
	AnswerExplainArea AnswerMode = "explain_area" // "How does X work?"
	AnswerBriefing    AnswerMode = "briefing"     // the Today briefing narrative paragraph
)

// AnswerPayload is answer.cite's Input.Payload.
type AnswerPayload struct {
	Mode     AnswerMode `json:"mode"`
	Question string     `json:"question,omitempty"`
}

// CitedAnswer is answer.cite's output. Uncited sentences are dropped by the validator.
type CitedAnswer struct {
	Sentences    []CitedSentence `json:"sentences"`
	Insufficient bool            `json:"insufficient"`
}

// DuplicateVerdict is duplicate.adjudicate's verdict.
type DuplicateVerdict string

// The duplicate verdicts.
const (
	DuplicateSameContentKeepOne           DuplicateVerdict = "same_content_keep_one"
	DuplicateSameTopicDifferentConclusion DuplicateVerdict = "same_topic_different_conclusions"
	DuplicateComplementary                DuplicateVerdict = "complementary"
	DuplicateNotDuplicates                DuplicateVerdict = "not_duplicates"
)

// DuplicatePayload is duplicate.adjudicate's Input.Payload: the candidates are evidence roles "0".."n-1".
type DuplicatePayload struct {
	Candidates int `json:"candidates"`
}

// DuplicateAdjudication is duplicate.adjudicate's output.
type DuplicateAdjudication struct {
	Verdict DuplicateVerdict `json:"verdict"`
	// LikelyPrimary is the candidate that looks most current and complete, or -1.
	LikelyPrimary int      `json:"likely_primary"`
	Divergences   []string `json:"divergences,omitempty"`
	CitedEvidence []int    `json:"cited_evidence"`
	Reasoning     string   `json:"reasoning,omitempty"`
}

// ContradictionVerdict is contradiction.check's verdict.
type ContradictionVerdict string

// The contradiction verdicts.
const (
	ContradictionContradict  ContradictionVerdict = "contradict"
	ContradictionCompatible  ContradictionVerdict = "compatible"
	ContradictionScopeOrTime ContradictionVerdict = "different_scope_or_time"
	ContradictionUnclear     ContradictionVerdict = "unclear"
)

// ContradictionCheck is contradiction.check's output. DecisiveQuote must be an exact quote of cited evidence.
type ContradictionCheck struct {
	Verdict              ContradictionVerdict `json:"verdict"`
	DistinguishingFactor string               `json:"distinguishing_factor,omitempty"`
	DecisiveQuote        string               `json:"decisive_quote"`
	CitedEvidence        []int                `json:"cited_evidence"`
	Reasoning            string               `json:"reasoning,omitempty"`
}

// FixPromptDraft is fix.prompt.draft's output: a prompt for a coding agent that quotes the finding, its evidence
// and an acceptance check. Uncited sentences are dropped; an uncited acceptance check fails the draft.
type FixPromptDraft struct {
	Title           string          `json:"title,omitempty"`
	Sentences       []CitedSentence `json:"sentences"`
	AcceptanceCheck CitedSentence   `json:"acceptance_check"`
}
