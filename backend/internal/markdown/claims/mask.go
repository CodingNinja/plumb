package claims

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"plumb.app/backend/internal/core"
)

// signatureSep separates the masked values in a value signature (the US control character,
// as pattern_key does).
const signatureSep = "\x1f"

var quoteFold = strings.NewReplacer("‘", "'", "’", "'", "“", `"`, "”", `"`)

// Key is the claim_key: sha256 (lower-case hex) of the document uid followed by the masked
// normalised text.
func Key(docUID core.DocUID, masked string) string {
	sum := sha256.Sum256([]byte(docUID.String() + masked))
	return hex.EncodeToString(sum[:])
}

// maskSentence returns the masked normalised text and the value signature of a sentence.
// Steps, in order (decisions/m3a-10-claim-key.md):
//
//  1. the masked kinds of checkable token (number_unit: the number only; hex; version;
//     identifier) are replaced by <num>, <hex>, <id>;
//  2. every other number outside the tokens is replaced by <num>;
//  3. typographic quotes become straight quotes;
//  4. the text is lower-cased and runs of white space become one space;
//  5. trailing . ! ? ; : and spaces are removed.
//
// The value signature is the masked pieces in order, joined by US (0x1f).
func maskSentence(sentence string, toks []token) (masked, signature string) {
	var b strings.Builder
	var values []string
	pos := 0
	plain := func(to int) {
		if to <= pos {
			return
		}
		gap := sentence[pos:to]
		last := 0
		for _, m := range reNumber.FindAllStringIndex(gap, -1) {
			b.WriteString(gap[last:m[0]])
			b.WriteString(maskNum)
			values = append(values, gap[m[0]:m[1]])
			last = m[1]
		}
		b.WriteString(gap[last:])
		pos = to
	}
	for _, t := range toks {
		if t.start < pos {
			continue
		}
		plain(t.start)
		if t.mask == "" {
			b.WriteString(sentence[t.start:t.end])
		} else {
			b.WriteString(sentence[t.start:t.maskStart])
			b.WriteString(t.mask)
			b.WriteString(sentence[t.maskEnd:t.end])
			values = append(values, sentence[t.maskStart:t.maskEnd])
		}
		pos = t.end
	}
	plain(len(sentence))
	text := strings.ToLower(quoteFold.Replace(b.String()))
	text = strings.Join(strings.Fields(text), " ")
	text = strings.TrimRight(text, ".!?;: ")
	return text, strings.Join(values, signatureSep)
}
