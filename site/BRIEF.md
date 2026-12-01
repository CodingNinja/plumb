# Plumb website: build brief

Read the sections your task card cites. Sections 1 to 7 apply to every task.

## 1. What this is

The public website for Plumb, at the root of the domain. Today it does one job: explain Plumb to someone who has never
heard of it and let them ask for early access. Later the same site is where people create an account and sign in to
the web portal, so the structure must take that without a rewrite (section 8.6).

Readers: developers, and (likely the larger group) people who are not technical: product owners, designers, writers,
managers, investors. They arrive cold and can't ask us anything. If they would need to ask "what is this?", the page
has failed (repo `CLAUDE.md`, which applies here in full).

Priorities, in order: the reader understands and trusts Plumb; the site is good enough to stand beside an Apple
Design Award app; it loads faster than any site they visited today.

Plumb is not released. Never show a download button, a price, a customer logo, a testimonial, a number of users or
an award. Nothing unbuilt is presented as available.

## 2. Stack and structure (decided; don't relitigate)

- **Astro, static output**, in `site/`. Pages are HTML and CSS with no JavaScript unless something is interactive.
- **React islands** for the interactive parts only (the live example, the word switch, the early-access form, the
  phone menu if it needs script). Hydrate late: `client:visible` or `client:idle`, never `client:load` above the fold
  unless the control is unusable without it. Every island renders complete, useful HTML on the server first.
- **TypeScript**, strict. **Plain CSS** with custom properties: no Tailwind, no CSS-in-JS, no UI kit, no icon package,
  no animation library, no web fonts, no analytics, no third-party requests of any kind.
- Astro and its React integration move fast: read the current docs for the installed major version before writing
  config (`npm view astro version`, then https://docs.astro.build). Do not write config from memory.
- Node: use the machine's (`node -v`). Package manager: npm, with a committed lockfile.
- Layout of `site/`:
  - `design-system/`: a snapshot of the Plumb Design System (tokens, component CSS, guidelines, icon). Read-only.
  - `src/copy/*.ts`: every word a visitor reads (section 7). Read-only for builders.
  - `src/styles/`: `tokens.css` (generated), `base.css`, `components.css`.
  - `src/components/`: `ui/` (design-system components as Astro components), `shell/`, then one folder per page area.
  - `src/islands/`: React components. `src/lib/`: plain TypeScript with unit tests.
  - `src/pages/`: one file per route. `public/`: icons and the social image.
  - `scripts/`: build helpers (tokens, budget, checks).

## 3. The design system is the law

`site/design-system/README.md` is the brand book. Read it before writing any markup. Then:

- Every colour, size, radius, shadow and duration comes from a token. `scripts/tokens.mjs` turns
  `design-system/tokens.json` into `src/styles/tokens.css`: light values on `:root`, dark under
  `prefers-color-scheme: dark`, and the two Increase Contrast themes under `prefers-contrast: more`. Custom property
  names are the token names (`--ds-bg-window`, `--web-space-section`), families are `--font-sans`, `--font-serif`,
  `--font-mono`, and each type style becomes a class. No literal colour anywhere else in the site; the check script
  fails the build on a hex, `rgb(` or `hsl(` outside `tokens.css`.
- `design-system/components/bundle.css` is the component stylesheet (`pl-` classes). Copy it to
  `src/styles/components.css` and extend it there; keep the class names. It uses `[data-theme^="dark"]` in one place:
  the site has no theme attribute, so express that rule with the media query instead.
- Each `design-system/components/<Name>/README.md` says what the component is for and what you provide;
  `preview.html` beside it is the reference markup. Build the Astro component to match it.
- Marks are the inline SVG sprite in `design-system/components/Marks/sprite.svg`. Never use SF Symbols, an icon font
  or emoji. A mark never appears without its word beside it or a tooltip in the same words as its accessible label.
- Web headings use the `web-*` type styles and scale down on phones as each style's usage note says.

## 4. The award bar, applied to a web page

From `design/award-research.md` and `design/quality-bar.md` (read both once):

1. **One job per section, and leave things out.** No section exists to fill space. If a section needs a heading to
   justify itself, cut it.
2. **Boringly obvious.** A first-time reader can say what Plumb does after the first screen, and what to press.
3. **One signature interaction, rooted in the job:** the live example on the home page (section 8.3). Everything
   else stays still.
4. **Show the real thing.** Product visuals are built from the design-system components with realistic content, inside
   the AppWindow frame. No stock art, no abstract blobs, no screenshots that will go out of date, no gradients.
5. **Shine when things go wrong.** Every state of every control is designed and worded: idle, working, done, failed,
   offline, no script. Errors say what happened and what to do.
6. **Native to the platform.** It should feel like a page Apple could have made for a Mac app: system type, generous
   but exact spacing, one accent, real semantics, keyboard everywhere, respects every system setting.
7. **Calm.** Nothing moves on its own. No scroll-triggered fade-ins, parallax, carousels, counters, typing effects,
   cursor effects, sticky promos, cookie banners, pop-ups or chat bubbles. Motion is allowed only as a direct response
   to something the visitor did, using the `ds-duration-*` tokens, and is replaced by a cross-fade under
   `prefers-reduced-motion`.
8. **Care in the parts nobody sees:** the 404, the print stylesheet, the tab order, the page title, the social card,
   the HTML a screen reader hears.

Avoid the generated look: centred everything, a card grid of three icons, uppercase eyebrows, numbered "01 / 02"
markers on things that are not a sequence, rounded cards with a coloured edge, purple gradients, a `100vh` hero.

### 4.1 Visual direction (revision 2, PO feedback 2026-11-28: "the site looks shit")

The first build read as documentation: a narrow text column on one grey page, product pieces at app size floating in
empty space, the right half of every wide screen blank. That is wrong for a launch page. Calm means nothing moves on
its own and nothing nags; it does **not** mean small, sparse or timid. Model the page on Apple's own Mac product
pages and on the best Mac-app sites (Things, Flighty, Craft, iA Writer, Linear's restraint at scale): the product is
the hero, it is shown big and in focus, and the page has a strong rhythm.

1. **The product is the picture.** Every section that explains something shows the product doing it, large. Product
   windows are 640 to 880 px wide on desktop, never a 340 px card in a column. Scale components up inside a window with
   the window's own sizing (bigger type and spacing in a "showcase" variant of AppWindow), not with CSS `transform`.
2. **Use the whole width.** Content rows run to `web-page-max` (raise it to 1200 px). On screens at least 1024 px wide,
   explanatory sections are two columns: words (at most 480 px) on one side, the product visual on the other, sides
   alternating. Reading pages (privacy, the FAQ) are the only single-column text.
3. **Depth from layering, like the icon.** The icon is three plates stacked on a plumb line; use that idea in the
   product shots. The hero shows two or three windows overlapping with real offsets and `ds-elevation-e3` (for
   example: the document on paper behind, the Today list in front, a finding card nearest), so the page has depth
   without gradients or blobs.
4. **Rhythm by ground, not by ornament.** Sections alternate full-width grounds: `ds-bg-window`, `ds-bg-reader`
   (warm paper) and `ds-bg-content`, with **two** deep navy bands per long page (the privacy band and the closing
   band on the home page; the closing band elsewhere). Each band runs edge to edge; its content keeps the page
   width. A hairline or a ground change separates sections, never a decorative divider.
5. **Type with presence.** `web-display` becomes 80/84 on wide screens (56/60 at 768 px, 40/44 on phones), with
   -1.5 px tracking; `web-h2` 48/54 (32/38 on phones). Section heads may sit at the top of their column with the
   section's one-line idea, then the paragraph. The serif carries the brand; keep body text in the sans at 17/27 or
   larger (lead 21/32, or 24/34 in the hero on wide screens).
6. **The brand mark has a moment.** The icon appears large (160 to 240 px) once, in the home page's closing band,
   with the plumb line (`brand-brass` hairline) dropping from it through the band. Nowhere else large.
7. **Generous, exact spacing.** Sections get `web-space-section` (120 px) at least, 160 px around the hero visual.
   Nothing crowds; nothing floats alone either: a visual is always anchored to its words by alignment.
8. **Still calm.** Everything in section 4 items 1 to 8 still holds: no scroll animation, no parallax, no autoplay,
   one signature interaction. Hover states on product shots are allowed (a card lifts to `ds-elevation-e1`).

Before reporting ready, put your 1440 px render next to apple.com's Mac product pages and ask honestly whether a
design-award judge would think they belong to the same family. If not, it isn't done.

## 5. Speed

Sizes are measured on the built output, gzip, and **fail** the gate when exceeded (they are sizes, not timings):

| What | Budget |
|---|---|
| HTML of any page | 30 KB |
| All CSS a page loads | 25 KB |
| JavaScript needed before the page is readable and usable | 0 KB |
| JavaScript a page loads in total (islands, hydrated late) | 75 KB |
| Any single image | 60 KB |
| Requests to other origins | 0 |

Also: CSS is inlined or one file; images have width and height (no layout shift) and modern formats with a fallback;
the icon is served at the size it is shown; fonts are system fonts. Anything measured in time (Lighthouse scores,
LCP, load) **only warns**: print the value, the budget and the machine load, and carry on (PO rule).

## 6. Accessibility and platform behaviour

- Semantic HTML first: one `h1`, ordered headings, landmarks, lists that are lists, buttons that are buttons.
- Keyboard: a skip link, a visible focus ring (the design system's) on every control, a sensible order, Esc closes
  what opens. Minimum target 44 px.
- Screen readers: decorative marks are hidden; state changes are announced once through a polite live region;
  tooltips are also available on focus and are not the only place a meaning lives.
- Works at 320 px wide without sideways scrolling, at 200% zoom, with script off, in light and dark, with Increase
  Contrast, Reduce Motion and Reduce Transparency (the header's translucency gets a solid fallback).
- Text contrast at least 4.5:1 (3:1 for large text and meaningful marks) in all four themes.
- `lang="en"`, real `title` and description per page, canonical URL, Open Graph and Twitter card, a web manifest and
  theme colours for both schemes, `robots.txt`, a sitemap. Print: paper styles, no header or buttons.

## 7. Words

Every word a visitor reads is in `src/copy/*.ts`, written by the lead. Import it; never type visitor-facing text
into a component, and never rewrite, shorten or "improve" it. If a string is missing (an `aria-label`, a new state),
or a sentence doesn't fit the layout, write the smallest thing that follows `design-system/README.md` "Words", add it
to the copy file your task owns if it owns one, otherwise list it under **Needs** in your handoff. The privacy page's
sentences are promises: change nothing there.

## 8. Pages

### 8.1 Shell (every page)

- **Header**, sticky: the icon (28 px) and the name in serif as a link home; the two nav links; the primary button
  ("Get early access", compact). Translucent `ds-bg-window` with a backdrop blur and a hairline below once the page
  has scrolled; solid under Reduce Transparency and when blur is unsupported. On phones the links move into a menu
  that works without script (a `details` element or a `:target` pattern), with the button always visible.
- **Footer**: the requirement line, the links, the legal line. Quiet: `web-small`, `ds-label-secondary`.
- No sign-in link while accounts are closed (8.6).
- Page width `web-page-max` (1200 px, section 4.1); side gutter at least `ds-space-l`; sections separated by
  `web-space-section` or more, on alternating full-width grounds (4.1 item 4).

### 8.2 Home (`/`), copy `home.ts`

Top to bottom: hero, the live example, the problem, what Plumb does (three parts), certainty, AI tools, the privacy
band, audience, closing.

- **Hero.** Two columns on wide screens. Left: the title in `web-display`, the lead, the two buttons, the note.
  Right (and below the words on narrow screens): the layered product shot of 4.1 item 3, large, overlapping the
  column edge slightly. The live example (8.3) follows as its own full-width section with its title, on `ds-bg-reader`.
- **The problem.** The title, the paragraph, and the three examples as plain sentences (a list, no icons, no cards).
- **What Plumb does.** Three parts, each a heading, a paragraph and a note beside a large product window built from
  the copy's sample data (4.1 items 1 and 2): the FindingCard inside a Today window, the three DocumentRows in a
  Documents window, the KnowledgeCard inside a Decisions window. Alternate sides on wide screens; stack on narrow
  ones with the words first.
- **Certainty.** Three rows, each led by a short line drawn in that stroke (solid in `ds-label-secondary`, dotted in
  `ds-label-tertiary`, dashed in `ds-hypothesis` with the sparkle mark), then the label and sentence.
- **AI tools.** Title, paragraph, the four points as a list, the note.
- **Privacy band.** A full-width `brand-navy` to `brand-indigo-ink` band, full width, text in `brand-paper`, the four
  points, the link. Large type: the title in `web-h2`, the four points in two columns.
- **Audience.** Title, paragraph, a two-option switch (a radio group) and the sample Today list in an AppWindow that
  re-words itself. "I'm not technical" is selected first. With script off, both versions are shown one after the
  other, each labelled. Changing it cross-fades the words (`ds-duration-quick`), nothing else moves.
- **Closing.** The second navy band: the icon large with the brass plumb line (4.1 item 6), title in `web-display`
  size on wide screens, sentence, button, note.

### 8.3 The live example (`src/islands/TruthDemo`), copy `demo.ts`

The site's one signature interaction: the visitor changes the code and sees the document's state change.

- An AppWindow with two columns on wide screens (stacked on narrow): on the left the document (paper, serif title,
  three sentences, the status mark and word) and below it the code (sunken well, monospace) with the list of files
  and the change buttons; on the right the Today list: either the empty state or one FindingCard per problem.
- It is a real check, not a script of screens. `src/lib/demo/` holds a tiny project model (document text, code text,
  file list) and a pure function `check(project) -> Finding[]` that reads the backticked parts of the document and
  looks for them in the code: a name followed by `()` must be a function defined in the code; a path must be in the
  file list; `NAME` = `N` must match the constant's value in the code. Each finding carries its evidence (document
  line, code line or "Missing"). Unit-test `check` for every combination of the three changes and their fixes.
- The three change buttons are toggles (`aria-pressed`). Pressing one edits the code or file list; the status shows
  "Checking…" for a moment (`ds-duration-standard`, skipped under Reduce Motion), then the cards appear. Each card
  has "Fix it in the document", which edits the document so it matches the code; the card is replaced in place by
  the line "Fixed. Plumb noticed by itself.", which then leaves. "Start again" restores everything.
- The changed code line and the mentioned line in the document are marked the way the FindingCard's well marks a
  cited span (an underline in the urgency colour), so the eye connects the two.
- Announce each change once in a polite live region using `demo.announce`. Focus stays where the visitor put it.
- Server-rendered in the "Up to date" state, so it is complete and correct before any script loads; with script off
  the buttons are not shown and `demo.noScript` is.
- Never looks like a toy: same components, sizes and words as the app. No confetti, no celebration.

### 8.4 How it works (`/how-it-works`), copy `how.ts`

Title and lead; the five steps as a numbered sequence (an ordered list; the numbers are real); "What it looks for"
as a list; "What Plumb doesn't do" as four short statements; the questions as `details` elements that work without
script, one open at a time is not required; the closing. Steps are two columns on wide screens (4.1 item 2): the
step's words beside a large product window showing that step (the "Checking…" state, the Today list, the decision
card, an AI tool's view). "What it looks for" and "What Plumb doesn't do" sit side by side on a paper band. Only the
questions use the reading measure.

### 8.5 Privacy (`/privacy`), copy `privacy.ts`

A reading page on paper (`pl-paper`, `pl-prose`, measure 560 px): title, lead, the two sections with their
statements, the date. No ornament.

### 8.6 Early access, accounts and 404, copy `earlyAccess.ts`, `account.ts`

- **`/early-access`.** One field, one optional choice, one button. `src/lib/earlyAccess.ts` posts JSON
  (`{email, profile}`) to the address in the build-time variable `PUBLIC_EARLY_ACCESS_ENDPOINT`. When that variable is
  empty the page shows the copy's `closed` state instead of a form, and the build prints a clear warning. All states
  from the copy: empty, invalid (on submit and on blur, never while typing), sending (button disabled and re-worded),
  success (the form is replaced by the confirmation, focus moves to its heading), offline, server error (with "Try
  Again"; the typed address is kept). The form is a real `form` that validates natively without script; with script
  off and an endpoint set it posts normally. A hidden honeypot field; no captcha.
- **`/signin`, `/signup`.** The seam for the portal. `src/lib/auth.ts` exports `accountsOpen` (false, from
  `PUBLIC_ACCOUNTS_OPEN`) and the two route paths; the header shows a sign-in link only when it is true. While false
  both pages render the copy's closed state. Build no form, no password field and no provider now. Pages are
  `noindex` while closed.
- **`404`.** The copy's title, sentence and two links.

### 8.7 Plumb for Enterprise (`/enterprise`), copy `enterprise.ts`, `enterpriseFeatures.ts`
A separate site for engineering organisations, under `/enterprise`: its own header, Features menu and footer
(`edition="enterprise"` on `Page`), and it links only within `/enterprise`. Pages: the overview, one page per feature
area (`/enterprise/features/<slug>`), pricing (contact sales only) and contact.

**Everything shown is real.** Each picture is a photograph of the real Mac app's window, and each terminal listing is
the exact output of the `plumb` command line, both reading an example repository with real git history
(`scripts/capture/world.py`). `npm run capture` builds the repository, starts a private daemon and makes them again
(`public/enterprise/shots/*.webp`, `src/copy/enterprise-output/*.txt`). Never draw a product screen, and never edit a
picture or a listing by hand. Claim only what the app or the command line does; when a claim has no picture, say it in
words.

One picture is not a capture: `pull-request-*.webp` shows Plumb Sign-off, the pull-request check, rendered on the same
example data. Replace it with a capture of the real check on the example repository.

## 9. The gate

`cd site && npm ci && npm run check` must pass from a clean checkout. `check` runs, in order: type checking
(`astro check`), unit tests, the build, then `scripts/check.mjs` over the built output: the size budgets of section 5;
no request to another origin; no literal colour outside `tokens.css`; every page has one `h1`, a title, a description
and `lang`; every image has `alt`, `width` and `height`; no visitor-facing string in `src/components`, `src/islands`
or `src/pages` that should be in `src/copy` (flag text nodes of more than three words); internal links resolve.

## 10. Proof

Before reporting ready, render what you built at 1440 and 390 px wide, in light and dark, to PNGs under
`design/Renders/site/<task-id>/` (use Playwright as a dev dependency, or `npx playwright` once; headless Chromium is
fine), look at them, and fix what you see. Tab through the page. Load it with script off. List what you checked in
the handoff, and anything that falls short of section 4 under "Not done".
