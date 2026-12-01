package intelligence

import (
	"encoding/json"
	"fmt"
	"slices"
)

// The AI curator's two tasks (design/ideas.ai-curator.md section 2, ac-07). Both look at a batch of Plumb's shaky
// attributions for one system (never one document at a time, to keep the cost down) and answer each with a
// suggestion and the exact words it rests on. The tier says what each needs, never which provider runs it:
//
//   - attribution.triage (fast) is the cheap, private first pass, meant for the on-device model. It settles what it
//     can and hands the rest on ("escalate").
//   - attribution.review (deep) is the stronger provider's pass over only what triage could not settle. Its "not
//     sure" is final and stays "not sure".
//
// Every answer is a hypothesis: the curator stores it as a suggestion for a person to accept, and nothing changes
// until they do.
const (
	TaskAttributionTriage TaskID = "attribution.triage"
	TaskAttributionReview TaskID = "attribution.review"
)

func init() {
	specs[TaskAttributionTriage] = &Spec{ID: TaskAttributionTriage, PromptVersion: 1, OutputSchemaVersion: 1, Tier: TierFast,
		DefaultPriority: PriorityBackfill, MaxEvidence: AttributionMaxEvidence, validate: validateAttributionTriage}
	specs[TaskAttributionReview] = &Spec{ID: TaskAttributionReview, PromptVersion: 1, OutputSchemaVersion: 1, Tier: TierDeep,
		DefaultPriority: PriorityBackfill, MaxEvidence: AttributionMaxEvidence, validate: validateAttributionReview}
}

// AttributionMaxEvidence bounds one batch's evidence; AttributionMaxItems its items. A system with more is split
// into several batches, each still about that one system.
const (
	AttributionMaxEvidence = 60
	AttributionMaxItems    = 20
)

// AttributionInstructions is what a worker tells its model for both tasks (the schema below is the output shape).
const AttributionInstructions = `You check links Plumb made but is not sure of, for one part of a project.
For each item, say which candidate is right, using only the evidence listed for that item.
- "change": a different candidate is right; give its id as target. Give an empty target when none of them is
  right (for example: this system has no summary yet). Say so only when the evidence shows it.
- "confirm": Plumb's current guess is right.
- "not_sure": the evidence does not settle it. This is a good answer: never guess.
- "escalate" (first pass only): a stronger model should look.
Every "change" or "confirm" must quote the exact words it rests on, copied from the evidence it cites; an answer
without such a quote is thrown away. Confidence is from 0 to 1.`

// AttributionPayload is the Input.Payload of both curator tasks: one batch of items about one group (a system).
type AttributionPayload struct {
	// Group names what the batch is about ("Weather"); empty for links that belong to no system yet.
	Group string            `json:"group,omitempty"`
	Items []AttributionItem `json:"items"`
}

// AttributionItem is one shaky attribution: Subject is linked to Current today; Candidates are the answers allowed.
type AttributionItem struct {
	// Kind is the attribution kind (attribution.Kind: "system.summary", "doc.system"...).
	Kind string `json:"kind"`
	// SubjectID and Subject are the thing linked ("doc:readme", "README.md").
	SubjectID string `json:"subject_id"`
	Subject   string `json:"subject"`
	// Current is the candidate id Plumb guessed, empty when it has none.
	Current    string                 `json:"current,omitempty"`
	Candidates []AttributionCandidate `json:"candidates"`
	// Evidence lists the Input.Evidence positions this item may cite.
	Evidence []int `json:"evidence"`
}

// AttributionCandidate is one possible answer.
type AttributionCandidate struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// AttributionVerdict is a curator answer's verdict.
type AttributionVerdict string

// The verdicts.
const (
	AttributionChange   AttributionVerdict = "change"
	AttributionConfirm  AttributionVerdict = "confirm"
	AttributionNotSure  AttributionVerdict = "not_sure"
	AttributionEscalate AttributionVerdict = "escalate" // attribution.triage only
)

// AttributionQuote is the exact words an answer rests on, and the evidence position they are copied from.
type AttributionQuote struct {
	Evidence int    `json:"evidence"`
	Quote    string `json:"quote"`
}

// AttributionAnswer is the answer for one item (Item is its position in the payload).
type AttributionAnswer struct {
	Item    int                `json:"item"`
	Verdict AttributionVerdict `json:"verdict"`
	// Target is the suggested candidate id; empty on a change means "none of them".
	Target     string             `json:"target,omitempty"`
	Confidence float64            `json:"confidence"`
	Quotes     []AttributionQuote `json:"quotes,omitempty"`
	Reasoning  string             `json:"reasoning,omitempty"`
}

// AttributionReview is the output of both curator tasks. Items with no answer are not settled.
type AttributionReview struct {
	Answers []AttributionAnswer `json:"answers"`
}

func validateAttributionTriage(in *Input, raw json.RawMessage) (Checked, error) {
	return validateAttribution(in, raw, true)
}

func validateAttributionReview(in *Input, raw json.RawMessage) (Checked, error) {
	return validateAttribution(in, raw, false)
}

// validateAttribution is the evidence validator of the curator tasks. Answers are checked one by one and a bad one
// is dropped, never the whole output (a rejection would queue the same batch again):
//   - a "change" or "confirm" keeps only quotes that are exact words of evidence its item may cite; with none
//     left the answer is dropped (AI suggests, evidence decides);
//   - a target must be one of the item's candidates; "confirm" needs a current guess;
//   - "not_sure" is a valid answer and is kept as it is (no target);
//   - "escalate" is a triage verdict only.
func validateAttribution(in *Input, raw json.RawMessage, triage bool) (Checked, error) {
	out, err := decode[AttributionReview](raw)
	if err != nil {
		return Checked{}, err
	}
	var p AttributionPayload
	if err := json.Unmarshal(in.Payload, &p); err != nil || len(p.Items) == 0 {
		return Checked{}, reject("the batch has no items")
	}
	var kept []AttributionAnswer
	dropped, notes := 0, []string(nil)
	drop := func(note string) {
		dropped++
		if note != "" && !slices.Contains(notes, note) {
			notes = append(notes, note)
		}
	}
	seen := map[int]bool{}
	for _, a := range out.Answers {
		if a.Item < 0 || a.Item >= len(p.Items) || seen[a.Item] {
			drop("An answer about an item that wasn't asked about was left out.")
			continue
		}
		it := p.Items[a.Item]
		a.Reasoning = clean(a.Reasoning)
		if a.Confidence < 0 || a.Confidence > 1 || a.Confidence != a.Confidence {
			drop("An answer with a confidence that isn't a usable number was left out.")
			continue
		}
		switch a.Verdict {
		case AttributionNotSure, AttributionEscalate:
			if a.Verdict == AttributionEscalate && !triage {
				drop("An answer that asked for another model on the last pass was left out.")
				continue
			}
			a.Target, a.Confidence = "", 0
			a.Quotes = checkedQuotes(in, it, a.Quotes)
		case AttributionChange, AttributionConfirm:
			if a.Verdict == AttributionConfirm {
				if it.Current == "" {
					drop("An answer that agreed with a guess Plumb never made was left out.")
					continue
				}
				a.Target = it.Current
			}
			if a.Target != "" && !slices.ContainsFunc(it.Candidates, func(c AttributionCandidate) bool { return c.ID == a.Target }) {
				drop("An answer that pointed at something that wasn't one of the choices was left out.")
				continue
			}
			if a.Verdict == AttributionChange && a.Target == it.Current {
				a.Verdict = AttributionConfirm
				if a.Target == "" {
					drop("An answer that changed nothing was left out.")
					continue
				}
			}
			q := checkedQuotes(in, it, a.Quotes)
			if len(q) < len(a.Quotes) {
				notes = appendNote(notes, "A quote that isn't really in the document was removed.")
			}
			if len(q) == 0 {
				drop("A suggestion that didn't quote the repository was left out.")
				continue
			}
			a.Quotes = q
		default:
			drop(fmt.Sprintf("An answer with the unknown verdict %q was left out.", clean(string(a.Verdict))))
			continue
		}
		seen[a.Item] = true
		kept = append(kept, a)
	}
	return encode(AttributionReview{Answers: kept}, dropped, notes)
}

// checkedQuotes keeps the quotes that cite evidence the item may cite and are exact (normalised) words of it.
func checkedQuotes(in *Input, it AttributionItem, qs []AttributionQuote) []AttributionQuote {
	var kept []AttributionQuote
	for _, q := range qs {
		q.Quote = clean(q.Quote)
		if !slices.Contains(it.Evidence, q.Evidence) || q.Evidence < 0 || q.Evidence >= len(in.Evidence) {
			continue
		}
		if quotes(in, q.Quote, []int{q.Evidence}) {
			kept = append(kept, q)
		}
	}
	return kept
}

func appendNote(notes []string, n string) []string {
	if slices.Contains(notes, n) {
		return notes
	}
	return append(notes, n)
}
