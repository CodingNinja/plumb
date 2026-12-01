package proposals

import (
	"encoding/json"
	"fmt"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store/infra"
)

// A proposed decision carries the options its agent weighed, so the person reviewing it can pick one, not only
// say yes or no (dr-01). The options are stored in the proposal's payload as the agent sent them; a person's choice
// is added to the same payload when they accept.

const (
	// optionChosen marks the option a person picked; optionConsidered marks the others once a choice is made.
	optionChosen     = "chosen"
	optionConsidered = "considered"
	// maxOwnWords bounds a person's own answer.
	maxOwnWords = 2000
	// maxLabel is the longest label before the rest reads as the summary.
	maxLabel = 60
)

// storedOption is one option of a proposed decision as kept in the payload.
type storedOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Summary     string `json:"summary,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
	Why         string `json:"why,omitempty"`
	// Outcome is empty while the proposal waits; after a person chooses it is chosen or considered.
	Outcome string `json:"outcome,omitempty"`
}

// storedOptions turns the options an agent sent into the stored form, in the order sent. The option the agent
// chose is the one it recommends. Ids are positions (o1, o2, ...), stable because the list is never reordered.
func storedOptions(in []gen.KnowledgeDecisionOptionInput) []storedOption {
	if len(in) == 0 {
		return nil
	}
	out := make([]storedOption, 0, len(in))
	for i, o := range in {
		label, summary := splitOption(o.Option)
		out = append(out, storedOption{
			ID: fmt.Sprintf("o%d", i+1), Label: label, Summary: summary,
			Recommended: o.Outcome == gen.KnowledgeOptionOutcomeChosen, Why: strings.TrimSpace(o.Reason),
		})
	}
	return out
}

// splitOption splits "Short name: what it means" or "Short name - what it means" into a label and a one-line
// summary; text with no such split is all label.
func splitOption(text string) (label, summary string) {
	text = strings.TrimSpace(text)
	for _, sep := range []string{": ", " — ", " - "} {
		if l, s, ok := strings.Cut(text, sep); ok && l != "" && len(l) <= maxLabel && strings.TrimSpace(s) != "" {
			return l, firstLine(s, "")
		}
	}
	return clip(text, 120), ""
}

// wireOptions is the options as the app shows them.
func wireOptions(opts []storedOption) []gen.ProposalOption {
	if len(opts) == 0 {
		return nil
	}
	out := make([]gen.ProposalOption, 0, len(opts))
	for _, o := range opts {
		out = append(out, gen.ProposalOption{
			ID: o.ID, Label: o.Label, Summary: o.Summary, Recommended: o.Recommended, Why: o.Why, Outcome: o.Outcome,
		})
	}
	return out
}

// choose records a person's answer on a proposed decision: either one of its options (optionID) or their own
// words. The other options are recorded as considered, not chosen. It reports what the decision now says.
func (p *payload) choose(optionID, ownWords string) (string, error) {
	ownWords = strings.TrimSpace(ownWords)
	switch {
	case optionID != "" && ownWords != "":
		return "", fmt.Errorf("%w: option_id: give a choice or your own words, not both", gen.ErrInvalidParams)
	case optionID != "":
		found := ""
		for i := range p.Options {
			if p.Options[i].ID == optionID {
				found = p.Options[i].Label
			}
		}
		if found == "" {
			return "", fmt.Errorf("%w: option_id: this proposal has no option %q", gen.ErrInvalidParams, optionID)
		}
		for i := range p.Options {
			p.Options[i].Outcome = optionConsidered
			if p.Options[i].ID == optionID {
				p.Options[i].Outcome = optionChosen
			}
		}
		p.ChosenOptionID = optionID
		p.Decided = found
	case ownWords != "":
		if len([]rune(ownWords)) > maxOwnWords {
			return "", fmt.Errorf("%w: own_words: at most %d characters", gen.ErrInvalidParams, maxOwnWords)
		}
		for i := range p.Options {
			p.Options[i].Outcome = optionConsidered
		}
		p.Decided = ownWords
	default:
		return "", nil
	}
	p.Body = strings.TrimSpace(p.Body) + "\n\nDecided: " + p.Decided
	return p.Decided, nil
}

// ownWordsOf is the person's own answer, when they gave one instead of picking an option.
func ownWordsOf(p *payload) string {
	if p.ChosenOptionID == "" {
		return p.Decided
	}
	return ""
}

// saveAnswer writes the payload with the person's answer in the same unit as the acceptance. payload_sha256 stays
// the hash of what the agent sent: it attests the agent's words, not the person's choice.
func (l ledgerDB) saveAnswer(tx *infra.Tx, r *row) error {
	raw, err := json.Marshal(r.Payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE proposals SET payload = ? WHERE id = ?`, string(raw), r.ID)
	return err
}
