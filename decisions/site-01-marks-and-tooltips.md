# site-01: mark cut-outs and tooltips on the web

**Context.** (1) The design system's `bundle.css` styles mark cut-outs with `.pl-mark .knock`. The marks are drawn
with `<use href="#m-…">`, whose shapes live in a shadow tree; that selector never matches there, so "Fix now",
"Fix soon", "Worth fixing" and "Verified" rendered as solid shapes with no exclamation mark or tick (seen in the
site-01 renders). (2) BRIEF 6 asks that tooltips also be available on focus; the design-system previews use `title`,
which shows on hover only and never on focus.

**Decision.** (1) `base.css` adds `.knock { fill/stroke: var(--pl-knockout, var(--ds-bg-raised)) }`, which matches
the shapes themselves; `--pl-knockout` still inherits per mark. (2) `Tip.astro`: a focusable wrapper with a
`role="tooltip"` bubble linked by `aria-describedby`, shown on hover and on keyboard focus, dismissed with Esc
(WCAG 1.4.13), and not announced twice when it only repeats the label. Components take `help` props and use it.

**Why.** The marks must read correctly in greyscale (shape carries meaning); keyboard users get the same
explanations as pointer users.

**Revisit if** the design system fixes the selector in `bundle.css` (then drop the site rule), or marks in product
pictures prove too many tab stops on a page (then make picture-only marks non-focusable and rely on the word).
