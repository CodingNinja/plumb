Plumb is a native Mac app that keeps a repository's knowledge true: it reads the documents and the code, works out which document is the source of truth, what each one claims and on what evidence, and tells a person when something has stopped being true. This system is how Plumb looks, sounds and behaves, in the app and on the web.

Build with it as if the person looking can't ask you anything. They have no spec and nobody to explain. **If they would need to ask "what is this?", the design has failed.** Many of them are not technical.

## The bar

Everything is judged against Apple's own apps (Mail, Finder, Notes, Xcode, Safari) and against Apple Design Award winners. Priorities, in order: the person gets a large benefit; the work is good enough to win a design award; it is the best of its kind on the Mac.

What that means in practice, taken from what past winners were praised for:

- **One job, and what to leave out.** Each view does one thing. "We fill space because we can and not because we should." Cut before you add.
- **Almost boringly obvious on first use.** If it needs a tour, redesign it.
- **One signature interaction, rooted in the job.** For Plumb: seeing a statement checked against its evidence.
- **Shine when things go wrong.** Checking, failed, offline and out-of-date states are written in full sentences with a next step.
- **Native to the platform.** System type, platform conventions, the HIG. When a spec disagrees with the platform, follow the platform.
- **Accessibility is a feature.** VoiceOver, keyboard, Increase Contrast, Reduce Motion and Differentiate Without Colour all work, and the product is better for it.
- **Care in the parts nobody looks at.** People sense care the same way they sense carelessness.

## Five principles

1. **Glass is for chrome; paper is for knowledge.** Anything read sits on a solid, opaque surface (`ds-bg-reader`, `ds-bg-content`, `ds-bg-raised`). Translucency is only for navigation chrome. Never put body text on a blurred or translucent surface.
2. **Solid means proven, broken means believed.** A fact Plumb read directly is drawn with a solid stroke. Something worked out by a rule is dotted (`ds-stroke-dash-inferred`, `ds-label-tertiary`). Something an AI suggested is dashed (`ds-stroke-dash-hypothesis`, `ds-hypothesis`), carries the sparkle mark and says so in words. Never draw a suggestion as a fact.
3. **Colour is for state, shape is for meaning.** About nine tenths of any screen is neutral. Hue appears only where a fact needs attention, and every hue is paired with its own shape and a word, so the page reads in greyscale.
4. **Age is text, health is a disc or ring, verification is a seal.** Never show two of these in the same shape.
5. **Calm until it matters; nothing moves on its own.** No banners, no nagging, no pulsing, no numbers counting up, no decoration that animates. Motion confirms something the person did or reveals something they asked for.

## Words

Write the way Apple's apps do: plain, short, sentence case. Lead with what matters. Say "you" to the reader; Plumb is "Plumb", never "we" inside the product (the website may say "we" when the company is speaking, for example on a privacy page).

- **Plain words first.** "out of date", not "stale". "the main document", then "source of truth". "copy you're working in", not "worktree". "mention" or "link", not "reference". Developer words (repository, branch, commit) only where the reader is a developer.
- **Never use**: Fresh, Drifting, Stale, High, Medium, Low, orphan, drift, provenance, heuristic, ledger, or any rule name or id.
- **The health words**, exactly: "Up to date", "May be out of date", "Needs a look", "Not checked yet", "Checking…", "Kept as a record".
- **The urgency words**, exactly: "Fix now", "Fix soon", "Worth fixing", "Minor", "Just noting". They say how soon to act, not how sure Plumb is.
- **Who checked**: "Checked" means Plumb read it directly. "Possible" means Plumb could not check it. A person's own decisions are named as theirs ("Verified", "Intentional").
- **Never call something "AI" that isn't.** Never overstate certainty. Suggested text starts with "Possibly".
- **Buttons are verbs** that say what pressing does: "Show in document", "Copy fix for an AI agent", "Try Again". A button that opens a further step ends with "…".
- **Dates are relative and in words**: "Found yesterday", "3 weeks ago". Never "3w" or "2 h".
- **Every state gets a sentence and a next step.** "Plumb checked 214 documents a minute ago. Nothing needs you." Never claim nothing needs attention while checking is unfinished.
- **Errors** say what happened and what to do. No apology, no blame, no codes.
- **No capitals for emphasis, no exclamation marks, no emoji, no puns on the name.**

Real copy to match: "SPEC.md mentions a file that was deleted." · "Anyone following it, a person or an AI agent, hits a dead end." · "Update or remove the mention. This card closes by itself." · "Plumb works fully without it."

Lines the brand owns: **"Keep your repository's knowledge true."** (tagline) and **"What your code knows, why, and whether it's still true."**

## Colour

Light is the first theme; `dark`, `light-contrast` and `dark-contrast` (Increase Contrast) are complete, not inverted. On the web, map them to `prefers-color-scheme` and `prefers-contrast: more`.

- **Grounds.** Page: `ds-bg-window`. Content columns: `ds-bg-content`. Reading text: `ds-bg-reader` (warm paper). Cards: `ds-bg-raised`. Code and evidence: `ds-bg-sunken`.
- **Text.** `ds-label-primary` for titles and primary text, `ds-label-secondary` for summaries, `ds-label-tertiary` for timestamps and paths only, `ds-reader-text` for long-form body on paper. `ds-label-quaternary` is for disabled text and nothing else.
- **Accent.** `ds-accent` (indigo) means "you can press this": links, the one primary button, selection, focus. **Accent never means a state.** Text on an accent fill is `web-on-accent`.
- **Signals.** `ds-signal-ok` (teal), `ds-signal-watch` (amber), `ds-signal-act` (vermilion), `ds-signal-urgent` (crimson), `ds-signal-low` (slate). They colour marks and strokes, never body text, and never large areas. There is no red-against-green pair: the ramp runs teal to amber to vermilion, and each step has its own shape.
- **Verification** is `ds-validity-verified` (blue), only on the seal. **AI suggestions** are `ds-hypothesis` (iris), only on the sparkle and dashed strokes; never a rainbow or gradient for AI. **The past** is `ds-temporal-historical` (sepia).
- **Categories** (`ds-intent-*`) are deliberately muted. Use them only as a 2px card top rule, a glyph tile at 12% (18% in dark), or a legend. They say what kind of thing, never how bad.
- **Brand.** `brand-navy` and `brand-indigo-ink` are the icon's ground. A page may have one deep navy band; text on it is `brand-paper`. `brand-steel` and `brand-sepia` are for illustration of the three layers only. `brand-brass` is one small point or one hairline per composition, on navy only.
- No gradients except the icon's own navy ground (`brand-navy` to `brand-indigo-ink`, top-left to bottom-right). No glows, no blur behind text, no tinted shadows.

## Type

Three system families, no web fonts to download: `--font-sans` (SF Pro on Apple devices) for the instrument, `--font-serif` (New York on Apple devices) for knowledge, `--font-mono` (SF Mono) for code, paths and ids.

- **Knowledge speaks in serif.** Titles of documents, decisions and cards, the reader's H1, and web headings use the serif at weight 600. Controls, labels and body text use the sans.
- **There is no capitals style.** Hierarchy comes from size, weight and the three label colours. No uppercase eyebrows, no letter-spaced labels, no underlined headings.
- Numbers use tabular digits so counts don't jitter.
- App UI text is 13/17 (`body`); reading text is 15/24 (`reader-body`) on a measure of at most `ds-reader-measure`; web marketing text is 17/27 (`web-body`) with `web-lead` under a heading.
- Web headings: `web-display` once per page, then `web-h1`, `web-h2`, `web-h3`. Give headings `text-wrap: balance`.

## Space, shape and depth

- Spacing is a 4px grid: `ds-space-xxs` to `ds-space-xxxl`. Card padding is `ds-space-l`; gaps between cards `ds-space-m`. On the web, sections are separated by `web-space-section` and blocks by `web-space-block`; the widest row is `web-page-max`.
- Radii: `ds-radius-m` for wells and code, `ds-radius-l` for cards, `ds-radius-xl` for large panels and the app-window frame, `ds-radius-capsule` for pills and buttons. Nested shapes stay concentric.
- **Cards are flat.** At rest a card has a 1px `ds-separator` outline and no shadow. Hover lifts it to `ds-elevation-e1`. `ds-elevation-e3` is for the app-window frame only. In dark themes, cards separate by surface lightness (`ds-bg-raised` above `ds-bg-content`), not by shadow.
- Use card styling sparingly. Not every block is a card; text on the page ground is the default.
- Keyboard focus is a solid `ds-accent` ring, `ds-focus-ring-width` wide, `ds-focus-ring-outset` clear of the control, on every surface.

## Motion

Durations are `ds-duration-*`: instant 0.1s (hover), quick 0.2s (presses), standard 0.3s (reveals), gentle 0.45s (larger panels), strata 0.5s (a spring with a small bounce, for layers settling; the brand's one flourish), ringFill 0.6s (a ring filling once). Nothing is longer than 0.6s and nothing repeats. Under Reduce Motion everything becomes a 0.15s cross-fade (`ds-duration-reduced`). Content is fully visible without any animation having run.

## Marks and icons

The app uses SF Symbols. They are licensed for Apple-platform app UI only, so **never embed SF Symbols on the web.** The web uses the geometric marks in the Marks component, drawn for this system: discs and rings for health, octagon, triangle, diamond and circle for urgency, the seal for verified, the four-point sparkle for AI suggestions.

Every mark needs text beside it, or a tooltip that says what it means, why it is there and what to do, with the same words as its accessible label. If you can't write that tooltip in plain words, the mark shouldn't exist. No emoji. No decorative icons above feature headings.

## On the web

- The page must be fast: system fonts, no layout shift, static HTML first, script only where something is interactive. A page is complete and readable with scripting off.
- Open with the thesis: the tagline, one sentence, one primary button, and a real piece of the product (built from these components inside the AppWindow frame), not an illustration of it.
- Show the product honestly. Sample content is realistic and says what it is. Nothing unbuilt is presented as available; say "coming" in a calm line instead of showing a control that does nothing.
- One deep `brand-navy` band per page at most. The rest is `ds-bg-window` and paper.
- Translucency is allowed on the sticky site header only, with a solid fallback under Reduce Transparency.
- Minimum touch target 44px (`ds-metric-rowRegular`). Side gutter at least `ds-space-l`.

## Components

Button, Pill, Marks, FreshnessRing, EvidenceChip, FindingCard, KnowledgeCard, DocumentRow, EmptyState and ReaderProse are web renditions of the app's SwiftUI components, written by hand from the Swift sources with the same sizes and words. Their classes are in `components/bundle.css` (prefix `pl-`), which needs only the token custom properties. Each component's guidelines say what you provide.

**Intentional additions for the web** (not in the app): AppWindow (a frame for showing the product on a page), the `web-*` type styles, spacing steps and `web-page-max`, `web-on-accent`, and the `brand-*` colours, which come from the app icon.

## Known gaps

- `ds-separator-strong` is below 3:1 against the page ground in the light and dark themes (it passes under Increase Contrast). It is exact from the app. Don't rely on it alone to show where a control is; controls here are filled.
- The high-contrast themes repeat the base value for the tokens the app does not change (categories, verification, sepia, iris).
- Not brought over from the app: the 260 SF Symbol assignments, the syntax colours' use beyond code blocks, and these SwiftUI components: FreshnessPopover, InspectorSection, ClaimMarker, AuthorityBadge popover, BasisMark, the Liquid Glass modifiers. Ask if a page needs one.
- The icon is a raster and has no dark or tinted variant yet; there is no drawn wordmark.
