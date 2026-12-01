package claims

import (
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// The extractor rules this engine owns (APP_DESIGN §10.9). They write rows (claims, epistemic_vocab), never
// findings, so they are not in the finding catalogue; the finding rules over claims belong to claimev, claimrules
// and refutation.
var (
	RuleCheckable      = engine.MustRuleID("claims.checkable@1")
	RuleSPO            = engine.MustRuleID("claims.spo@1")
	RuleEpistemicVocab = engine.MustRuleID("claims.epistemic_vocab@1")
)

// RuleIDs lists the rules of the engine, for its Spec.
func RuleIDs() []engine.RuleID { return []engine.RuleID{RuleCheckable, RuleEpistemicVocab, RuleSPO} }

// Languages are the document languages the text rules of this package apply to (§10.17: hedge lexicon and
// epistemic labels are English); other documents get no claims.
var Languages = []string{"en"}

// ExtractIntents are the document intents whose sentences are claims: §10.9's eight plus "plan" and "other"
// (decisions/m5-35-claim-intents.md: reference notes the classifier cannot place, and plans that restate a
// premise, carry the claims the fixtures plant) and "session_notes" (decisions/fp-27c-keys.md: notes are where an
// owner writes "OWNER-STATED: the binnacle's MCU is unknown and not S12X", the strongest evidence a refusal can
// cite; like investigations they are Working notes). Meeting notes stay out.
var ExtractIntents = []string{
	"agent_instructions", "api_reference", "architecture", "decision", "guide_setup", "investigation", "other",
	"plan", "readme", "session_notes", "specification",
}

// SpeculationIntent is the intent whose Hypothesis/Speculation sections make their claims speculative (§10.9 P8).
const SpeculationIntent = "investigation"

// EmptySignature is the value_signature of a claim with no masked value (only paths, endpoints, config keys,
// flags or commands): the column is NOT NULL and non-empty, and a lone unit separator can never be the signature
// of a claim with values (they are non-empty pieces joined by it).
const EmptySignature = "\x1f"

// English reports whether a document language (contents.doc_language, BCP 47, "" when unknown) gets the text rules:
// unknown counts as English (§10.17: only a recognised other language is checked structurally only).
func English(lang string) bool {
	l := strings.ToLower(lang)
	if l == "" || l == "und" {
		return true
	}
	for _, en := range Languages {
		if l == en || strings.HasPrefix(l, en+"-") {
			return true
		}
	}
	return false
}

// Eligible reports whether a document of this intent and language gets claim rows.
func Eligible(intent, lang string) bool {
	return English(lang) && slices.Contains(ExtractIntents, intent)
}
