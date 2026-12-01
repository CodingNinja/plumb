A document, decision or idea as an object you can pick up: what it is, whether it can be trusted, and one line of what it says.

Hand-written from `Components/Cards/KnowledgeCard.swift` and `DSCardSurface.swift` (radius `ds-radius-l`, 16px padding, min height 112px, `ds-bg-raised`, a 2px top rule in the category tint, width 240 to 320px in an adaptive grid with 12px gaps).

## Rules
- The title is serif (`cardTitleSerif`): knowledge speaks in serif, the instrument in sans.
- The card is flat with a hairline at rest and lifts to `ds-elevation-e1` on hover. No resting shadows.
- A card that may be out of date stays calm: only its small mark changes. Never a coloured border or background.
- Category colour (`ds-intent-*`) appears only as the 2px top rule and the glyph tile. It means "what kind", never "how bad".
- "Source of truth" is the only filled pill. Ordinary current documents carry no badge.
- Title two lines at most, summary three.

## You provide
Category, title, one-sentence summary, health mark (with its tooltip), optional seal and pills, and one line of meta in plain words.
