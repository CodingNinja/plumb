# Plumb website

The public site (marketing now; sign-in and the web portal later). Start with `BRIEF.md`.

- `BRIEF.md`: what to build and the rules.
- `src/copy/`: every word a visitor reads.
- `design-system/`: a snapshot of the Plumb Design System (source of truth:
  https://claude.ai/artifact/Fg4GcALW556NSmVqsEz8Yn). To change a token or a component rule, change it there, then
  refresh this folder.
- Plan: `design/plans/SITE-plan.md`.

## Documentation pages and GitHub

- `/docs` renders every Markdown file in the repository's `docs/` folder in place (`src/lib/docs.ts`); there is no
  copy. `scripts/repo-docs-plugin.mjs` (a Sätteri plugin, Astro 7's Markdown processor) takes each file's first
  `# Title` as the page title and points relative links at the matching `/docs` page or the file on GitHub. Groups
  and one-line summaries are in `src/copy/docs.ts`; a new file in `docs/` appears by itself, under "More pages"
  until it is given a group.
- The repository and branch the GitHub links use sit next to the domain in `config/public-site.json`.

## Publishing (GitHub Pages)

`.github/workflows/pages.yml` runs `npm run check` and publishes `dist/` on every push to `master` that touches
`site/`, `docs/` or `config/public-site.json` (or by hand from the Actions tab). Once, in the repository's
Settings > Pages: Source "GitHub Actions", Custom domain = the `domain` in `config/public-site.json`; and a DNS
CNAME record for that domain pointing at `<owner>.github.io`.

## Commands

Run from `site/`. Node 22.23 or later (the machine's Node 25 is fine), npm, committed lockfile.

| Command | What it does |
|---|---|
| `npm ci` | Install exactly the locked versions. |
| `npm run dev` | Regenerate `tokens.css`, then the dev server. |
| `npm run build` | Regenerate `tokens.css`, then the static build in `dist/`. |
| `npm run check` | **The gate**: `tokens.css` is current, `astro check`, unit tests, build, then `scripts/check.mjs` over `dist/`. |
| `npm test` | Unit tests only: `src/**/*.test.ts` and `scripts/**/*.test.mjs` with Node's test runner. |
| `npm run tokens` | Rewrite `src/styles/tokens.css` from `design-system/tokens.json`. Commit the result. |
| `npm run render -- <task-id> [/route …] [--only <regex>]` | Proof renders (BRIEF 10) into `design/Renders/site/<task-id>/`: 1440, 1024, 768 and 390 px light and dark, Increase Contrast in both schemes (1440 and 390), 320 px, 200% zoom, script off (1440 and 390), print, phone menu open, the first keyboard focus, and the tab order printed to the terminal. Prints any sideways scroll and console error. Defaults to every page and `/showcase`; `--only` filters the variant names (`'^1440-light$'`). |
| `npm run a11y [-- /route …]` | axe-core on every page in the four themes at 1440 and 390 px, and a check that nothing moves under Reduce Motion. Needs Chromium; not part of the gate. Exit 1 on any problem. |
| `npm run icons` | Remake `public/icons/*` and `public/favicon.ico` from the icon art (needs ImageMagick and cwebp). |
| `npm run social` | Remake `public/social.jpg` from the copy and tokens (needs Chrome or Playwright's Chromium, and ImageMagick). |

`SITE_SHOWCASE=1` adds `/showcase`, every component and variant, to a build or the dev server. It is dev tooling
(`scripts/showcase/`) and never part of the real build.

### What `scripts/check.mjs` fails on

- **Sizes** (gzip, per page): HTML 30 KB; all CSS 25 KB (inlined, at most one file); render-blocking JS 0 (Astro's
  own inline island bootstrap is exempt, matched exactly against the installed runtime's scripts); all JS a
  page can load, islands included, 75 KB; any single image 60 KB (raw bytes).
- Any request to another origin (scripts, stylesheets, images, icons, CSS `url()`, island code). Links are not
  requests.
- A hex, `rgb(`/`rgba(`, `hsl(` or other colour function anywhere in `src/` except `src/styles/tokens.css` and
  `src/copy`. Use `var(--…)`, `color-mix()` with tokens, `transparent` or `currentColor`.
- A page without exactly one `h1`, a `title`, a meta description or `lang`; an `img` without `alt`, `width` and `height`.
- Visitor-facing text of more than three words typed into `src/components`, `src/islands` or `src/pages`: text nodes,
  `aria-label`/`title`/`alt`/`placeholder`, string props passed to components, and literals in template expressions.
  Put the words in `src/copy` and import them.
- An internal link or `#fragment` that does not resolve.

Timings (Lighthouse, LCP) are never part of the gate; if you measure one, print it as a warning.

## Layout

```
src/
  copy/            words (read-only for builders)
  styles/          tokens.css (generated), components.css (pl- classes), base.css (reset, layout, shell, print)
  components/ui/   design-system components (below)
  components/shell Header, Footer, BrandIcon
  components/page  the shared page layout: Section, ClosingBand, LayeredShot, Notice, page.css
  components/home  the home page's sections; components/how the how-it-works steps and questions
  layouts/Page.astro
  lib/             auth.ts, marks.ts, tokens.ts, ids.ts (+ tests)
  islands/         interactive islands: React-style code rendered by Preact (below); TruthDemo/
  pages/           one file per route; sitemap.xml.ts, robots.txt.ts, manifest.webmanifest.ts
public/            icons/, favicon.ico, social.jpg
scripts/           tokens, check, render, a11y, serve (build + local server for render and a11y), icons, social, showcase/
```

## Page layout

`src/layouts/Page.astro` wraps every page: head (title, description, canonical, Open Graph and Twitter card, theme
colours for both schemes, icons, manifest), the mark sprite (once), skip link, header, `<main id="main">`, footer.

| Prop | Type | Notes |
|---|---|---|
| `title` | string | The whole `<title>`: the page copy's `meta.title`. |
| `description` | string | The page copy's `meta.description`. |
| `noindex` | boolean | Closed account pages and the 404. Also leave the route out of `src/pages/sitemap.xml.ts` (`EXCLUDED`). |
| `image` | `{src, width, height, alt}` | Social card; defaults to `/social.jpg`. |
| `path` | string | Canonical route; defaults to the current one. |
| `mainClass` | string | Class on `<main>`. |

### Layout classes (`base.css`)

| Class | Use |
|---|---|
| `site-width` | The widest row: `web-page-max` plus the side gutter (32 px, 20 px on phones, 16 px under 360 px). |
| `site-section` | A page section; vertical margins of `web-space-section` (120 px, 72 px on phones) that collapse into one gap. `site-section--first` for the opening one. |
| `site-block` | Blocks inside a section: `web-space-block` between them. |
| `site-measure` | Text column at `ds-reader-measure` (560 px). |
| `site-actions` | A row of buttons with `ds-space-m` gaps, wrapping. |
| `site-band` | The page's one deep band: navy to indigo ink, `brand-paper` text, paper focus rings, prints as plain text. Put `site-width` inside it. Add `pl-on-navy` to button groups in it. |
| `site-serif`, `site-secondary`, `site-tertiary` | Serif family; secondary and tertiary label colours. |
| `visually-hidden` | Hidden on screen, read by screen readers. |
| `t-<style>` | Every type style in `tokens.json`: `t-web-display`, `t-web-h1`, `t-web-h2`, `t-web-h3`, `t-web-lead`, `t-web-body`, `t-web-small`, `t-reader-body`, `t-cardTitleSerif`, `t-captionMono`… The web styles step down on phones by themselves. |

Phones are `@media (max-width: 734px)` everywhere (Apple's own breakpoint); custom properties can't be used in
media queries, so write the number.

## Page layout components (`src/components/page/`)

Every page is a stack of full-width grounds (BRIEF 4.1 item 4); the content keeps the page width.

| Component / class | Use |
|---|---|
| `Section` | `ground` (`window`, `reader`, `content`, `navy`), `labelledby` or `label`, `class`. A hairline separates two light grounds; a page that ends on a ground meets the footer with no gap. |
| `ClosingBand` | The navy closing band of a page other than home: `id`, `title`, `body`, `primary` (`{label, href}`). No icon (that is home's alone). |
| `LayeredShot` | The product in layers (document, Today list, card), one `role="img"` named from its words. `bleed` runs it into the right gutter at 1180 px and up; `headingLevel` for the card (one below the heading it sits under). Home hero and early access. |
| `Notice` | A title, a sentence and the way on: `title`, `message`, `actions`, `headingLevel` (1: display size, the page's title), `lead` (first action prominent). 404, closed sign-in/sign-up, closed early access. Put it in `<Section ground="window" class="page-ground--notice">` so it fills the window. |
| `page-split` | Words (at most 440 px) beside the visual, stacked words-first below 1024 px. `--flip` swaps sides, `--top` aligns to the top, `--wide` gives the words 560 px. Children: `page-split__words`, `page-split__visual`. |
| `page-title`, `page-lead`, `page-body`, `page-note`, `page-list`, `page-window-body` | Section words, a list of plain sentences with hairlines, padding inside a product window. |

## Components (`src/components/ui/`)

Every word comes in through props or the slot, from `src/copy`. Health and urgency props take the exact vocabulary
words ("May be out of date", "Fix soon"); any other word fails the build. Props match the sample objects in
`src/copy/home.ts`, so a sample can be spread in (`<FindingCard {...sample} />`). Every variant renders in
`/showcase`.

### Button
Slot: the label (a verb). One `prominent` per view.

| Prop | Type | Default |
|---|---|---|
| `variant` | `"prominent" \| "secondary" \| "plain"` | `"secondary"` |
| `compact` | boolean (32 px; headers and dense rows only) | false |
| `href` | string: renders `<a>` | — |
| `type` | `"button" \| "submit" \| "reset"` when there is no `href` | `"button"` |
| `class`, any `<a>`/`<button>` attribute (`disabled`, `aria-*`, `form`…) | | |

On the navy band wrap the group in `pl-on-navy`. While working: `disabled` and the working words from the copy.

### Pill
Slot: the label. `variant`: `"outline"` (default) · `"filled"` (Source of truth only) · `"dashed"` · `"dotted"` ·
`"hypothesis"` (adds the sparkle) · `"text"` · `"act"` · `"historical"`. `compact` (16 px), `help` (tooltip: what it
means and what to do), `align` (`"start" | "end"`, which edge the tooltip anchors to).

### Mark
`name`: `up-to-date`, `may-be-out-of-date`, `needs-a-look`, `not-checked-yet`, `kept-as-record`, `fix-now`,
`fix-soon`, `worth-fixing`, `minor`, `just-noting`, `verified`, `suggested`, `doc`, `plumb`. `size`: 10, 12, 16
(default), 20. `tone`: defaults to the mark's own; `false` inherits the colour. `knockout`: the surface a cut-out
mark sits on (`"var(--ds-bg-window)"`; default `ds-bg-raised`). Always `aria-hidden`: never use a Mark alone, use
Signal, or a Tip with `label`.

### Signal
A mark with its word: `mark`, `word`, `help` (tooltip), `tone`, `size` (10, 12, 16), `knockout`, `align`, `class`.

### Tip
Tooltip on hover and keyboard focus, dismissed with Esc, linked by `aria-describedby`. `text` (what it means, why it
is there, what to do), `label` (visually hidden name for content with no visible word), `align`, `placement`
(`"above" | "below"`), `focusable` (false when the slot is itself a link), `bubbleId`, `class`. With no `text` it
renders the slot alone.

### Tile
The glyph tile: `intent` (`reference`, `guide`, `decision`, `exploration`, `plan`, `record`, `agent`), `size`
(`"small" | "large"`), `mark` (default `doc`).

### EvidenceChip
`kind` ("File", "Code", "Commit", "Test"), `text` (path truncates in the middle; file name and line stay), `href`
(without it, a picture of a chip, not a link), `help`, `changed` + `changedLabel` (the amber dot and its words), `align`.

### FindingCard
`urgency`, `urgencyHelp`, `state` ("Checked" or "Possible"), `stateHelp`, `possible` (defaults from `state`),
`title`, `body` (or the `body` slot for inline code), `done`, `evidence` (at least one: `{kind, text, href?, help?,
changed?, changedLabel?}`), `quote` (`{line, text, mark?}`: the cited line; `mark` is underlined), `actions` (up to
three: strings, or `{label, href}`; without `href` they are a picture, not links), `when`, `headingLevel` (2 to 4,
default 3), `class`.

### KnowledgeCard
`category` (word), `intent` (defaults from the category), `title`, `summary`, `health` (word), `healthHelp`,
`verified` (`{label, help?}`: the seal), `pills` (up to three `{label, variant?, help?}`), `meta`, `headingLevel`,
`interactive` (lifts on hover; only when it opens something), `class`.

### DocumentRow
`title`, `path`, `kind` (word, after the path), `intent`, `badge` (authority word; exceptions only), `badgeHelp`,
`health` (word), `healthHelp`, `age` (words), `compact` (28 px one line), `interactive` (hover wash), `class`.
Superseded and archived rows dim their title by themselves.

### EmptyState
`mark`, `tone` (omit for the default tertiary art), `title`, `message` (two lines at most), `action` (`{label,
href?}`, one, secondary), `headingLevel`, `class`.

### AppWindow
Slot: the content, built from these components. `title` (the bar), `label` (names the picture for screen readers),
`class`, `bodyClass`.

### FreshnessRing
`size` (16, 28, 56), `score` (0 to 100 or `null` for "Not checked yet"), `tone` (`ok`, `watch`, `act`, `neutral`),
`label` (in words: "May be out of date, 64 of 100"). Put the state word beside it.

### Prose
Slot: semantic HTML. `paper` (default true: warm paper with reader padding; false when already on paper), `class`.

## Shell and seams

- `src/components/shell/Header.astro`: icon and name, nav from `site.nav`, the compact primary button, and on phones
  a `<details>` menu that works without script (Esc and an outside click close it when script runs).
- `src/lib/auth.ts`: `accountsOpen` (from `PUBLIC_ACCOUNTS_OPEN`, false unless "true", "1" or "yes") and
  `accountRoutes` (`/signin`, `/signup`). The header adds a sign-in link only when accounts are open, and the build
  fails if they are open but `site.ts` has no `signIn: { label }`.
- `PUBLIC_EARLY_ACCESS_ENDPOINT` is typed in `src/env.d.ts` for the early-access task.

## Islands (Preact with React compatibility)

Islands are written as React components (`import { useState } from "react"`, JSX, `className`) and rendered by
**Preact** through `@astrojs/preact` with `compat: true`, which aliases `react` and `react-dom` to `preact/compat`.
React 19's own runtime was 68.6 KB gzip of the 75 KB page budget; Preact's is about 8 KB
(`decisions/site-02-preact-islands.md`). There is no `react` package installed: types come from `preact/compat`
through `tsconfig.json` `paths`. Don't add `@astrojs/react` back, and use only what `preact/compat` provides (hooks,
`useId`, `createPortal`; no React Server Components).

- Place an island with a late directive: `<TruthDemo client:visible />`. Every island renders complete HTML on the
  server first. Keep each island's CSS beside it (`import "./Name.css"`); Astro inlines it into the page.
- With script off, hide controls with `@media (scripting: none)` in the island's CSS rather than rendering them
  after hydration (no layout shift).
- Tooltips: the island renders the `pl-tip` markup itself and handles Esc on its own root.

### TruthDemo (`src/islands/TruthDemo/`)
The live example (BRIEF 8.3). `export default function TruthDemo()`, no props. It renders its own `h2` (`demo.title`)
and intro, then the AppWindow, so the page places it inside a `site-width` section and adds no heading of its own.
Its check is `src/lib/demo/` (`check(project) -> Finding[]`, `fixDoc`, the project model and the list order), all
pure and unit-tested. About 8.5 KB gzip of island code on top of the shared Preact runtime (~9 KB).
