The shapes that carry state. Each one differs in shape as well as colour, so it reads in greyscale, and each one always sits beside its word.

Hand-drawn for the web from `Components/Signals/` (`FreshnessDot`, `SeverityGlyph`, `ValidityMark`, `DSHypothesisMark`, `HealthPhrases`). The app draws these with SF Symbols, which are licensed for Apple-platform app UI only, so the web uses these geometric equivalents. Don't embed SF Symbols on a web page.

## The vocabulary (use these exact words)
| Mark | Word | Tone | Shape logic |
|---|---|---|---|
| `m-up-to-date` | Up to date | `ds-signal-ok` | full disc |
| `m-may-be-out-of-date` | May be out of date | `ds-signal-watch` | half disc |
| `m-needs-a-look` | Needs a look | `ds-signal-act` | empty ring |
| `m-not-checked-yet` | Not checked yet | `ds-label-tertiary` | dashed ring |
| `m-kept-as-record` | Kept as a record | `ds-temporal-historical` | clock |
| `m-fix-now` | Fix now | `ds-signal-urgent` | octagon |
| `m-fix-soon` | Fix soon | `ds-signal-act` | triangle |
| `m-worth-fixing` | Worth fixing | `ds-signal-watch` | diamond |
| `m-minor` | Minor | `ds-signal-low` | small disc |
| `m-just-noting` | Just noting | `ds-label-tertiary` | outline circle |
| `m-verified` | Verified | `ds-validity-verified` | seal |
| `m-suggested` | Hypothesis | `ds-hypothesis` | four-point sparkle |

The fill level is the order: a full disc is better than a half disc, which is better than an empty ring. Road-sign order for urgency: octagon, triangle, diamond, circle.

## Rules
- **Never a mark alone.** Use `pl-signal` (mark + word), give it a `title` that says what it means and what to do, and hide the SVG from screen readers (`aria-hidden`); the word is the label.
- Never say "Fresh", "Drifting", "Stale", "High", "Medium" or "Low". The words above are the product's vocabulary.
- Status colour is for the mark only. The word beside it stays `ds-label-secondary` or `ds-label-primary`.
- Age is text ("changed 3 weeks ago"), health is a disc or ring, verification is the seal. Never show two of them in one shape.
- Marks with a cut-out (`m-fix-now`, `m-verified`…) take `--pl-knockout`: set it to the surface they sit on.

## You provide
The sprite (the `<svg><defs>` block in this component's preview, inlined once per page) and `<svg class="pl-mark"><use href="#m-…"/></svg>` inside a `pl-tone-*` wrapper.
