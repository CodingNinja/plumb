One thing that needs a person, with what is wrong, where, why it matters, the evidence, and what "fixed" looks like.

Hand-written from `Components/Cards/FindingCard.swift` and `design/copy/finding-cards.md` (radius `ds-radius-l`, 16px padding, 3px leading bar in the urgency colour, flat with a hairline).

## Anatomy, in order
1. Urgency (mark + word) and who checked ("Checked" or "Possible").
2. **Title**: a sentence about the problem, subject first. "SPEC.md mentions a file that was deleted", never "Missing reference".
3. **Body**: where, then who is hurt. It never repeats the title.
4. **Done line**: one instruction, then how the card ends. "Update or remove the mention. This card closes by itself."
5. Evidence chips, and the cited line in a sunken well.
6. Actions as verbs, and when it was found in words ("Found yesterday").

## Rules
- **Checked is solid; Possible is dashed.** A card Plumb could not check directly gets `pl-card--possible`: a dashed outline and bar in `ds-hypothesis`, the sparkle, and a body that starts with "Possibly". Never present a suggestion as a fact.
- A possible finding with no evidence is not shown at all.
- Urgency words say how soon to act, not how sure Plumb is: "Fix now", "Fix soon", "Worth fixing", "Minor", "Just noting".
- No jargon: no rule names, ids, "orphan", "drift", "provenance" or "heuristic".
- The card stays calm. No coloured background, no icon larger than 12px, nothing animated.

## You provide
Urgency, state, title, body, done line, evidence (at least one chip), up to three actions, and a relative date.
