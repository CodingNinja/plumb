package claims

import (
	"regexp"
	"strings"

	"plumb.app/backend/internal/markdown/doc"
)

// minDefinitionWords is the shortest table cell that can be a description. Shorter cells ("8 bytes", "30 s",
// "v1.2.3") are values of a column, and a value is checkable.
const minDefinitionWords = 4

// rePredicate is a finite verb or modal: a cell that has one states something ("The limit is 8 bytes"). The list is
// short on purpose and errs towards keeping the claim: a missed verb costs a claim that cannot be checked, and a
// wrongly found one costs only the old behaviour.
var rePredicate = regexp.MustCompile(`(?i)\b(?:is|are|was|were|be|been|isn't|aren't|has|have|had|does|do|did|doesn't|don't|will|shall|must|should|can|cannot|can't|could|would|may|might|` +
	`returns?|uses?|sets?|defaults?|supports?|requires?|allows?|limits?|contains?|takes?|sends?|reads?|writes?|runs?|emits?|accepts?|rejects?|expires?|stores?|equals?|exceeds?|ignores?|enables?|disables?|fails?|retries|retry)\b`)

// isDefinitionCell reports whether a sentence of a table cell is a definition or description (a glossary's second
// column: "Schemes for carrying messages longer than 8 bytes across several frames") and not a statement of fact. Such
// a cell names or describes a thing; a number or unit inside it is part of the description, so it is no claim. Tokens
// from code spans keep it a claim: a cell that points at code (`isotp`, `/api/users`) refers to something checkable.
//
// The rule reads the cell alone. The parsed table's columns (a term column beside a description column) are not in
// the text block; reading them would be more exact, and is the follow-up in decisions/b2-10-reader-popover-and-scroll.md.
func isDefinitionCell(b *doc.TextBlock, sentence string, code []seg) bool {
	if b.Kind != doc.TextTableCell || len(code) > 0 {
		return false
	}
	return len(strings.Fields(sentence)) >= minDefinitionWords && !rePredicate.MatchString(sentence)
}
