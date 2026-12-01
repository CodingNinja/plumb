A small capsule label for a state that is an exception. Ordinary things carry no pill.

Hand-written from `Components/Basis/DSPill.swift` and `DSAuthorityBadge.swift` (height 18px, compact 16px, 6px side padding, `badge` type).

## Variants
| Class | Meaning | Use for |
|---|---|---|
| `pl-pill--filled` | Ink pill: the strongest statement | "Source of truth" only |
| `pl-pill` (outline) | Read directly from files | Current, Contested, Historical |
| `pl-pill--dotted` | Worked out by a stated rule, not proven | "Inferred" |
| `pl-pill--dashed` | A belief about the future | "Proposal" |
| `pl-pill--hypothesis` | Suggested by AI, not checked | Always with the sparkle mark and the word |
| `pl-pill--text` | The quietest | Superseded, Archived |

## Rules
- The outline style is meaning, not decoration: solid means proven, broken means believed. Never pick dashed because it looks nice.
- Sentence case. Never capitals. The words come from the app: "Source of truth", "Working notes", "Superseded", "Proposal", "Contested", "Historical".
- Every pill has a tooltip (`title`) that says what it means and what to do.
- Don't stack more than three pills in a row; cut the least important.
