# site-06: one page layout for the whole site

## Context
BRIEF 4.1 (revision 2) asks every page for full-width alternating grounds, two-column sections with large product
windows, and type with presence. site-03 built that for the home page only, in `components/home/` (`Section`,
`home.css`, the hero's layered shot). The other pages (how it works, privacy, early access, sign-in, 404) still had
the first build's narrow column on one grey page.

## Decision
- The home page's layout is now the site's: `src/components/page/` holds `Section`, `page.css` (classes renamed
  `home-*` -> `page-*`), `ClosingBand` (navy closing band without the icon, which stays home's alone), `LayeredShot`
  (the hero's three plates, now also on early access) and `Notice` (was `access/ClosedNotice`; used by the 404 too).
- How it works: each of the five steps sits beside a large showcase window, sides alternating. Step 1 shows the
  example project's files, step 2 the document with its code mentions while "Checking…", step 3 the Today list with
  both cards the example's check finds, step 4 the decision, step 5 what an AI tool is handed (the main document, the
  out-of-date one, the decision). All built from the live example's own model and check (`home/sample.ts`), so the
  pictures agree with each other and with the home page. The two lists sit side by side on paper; the questions
  stand beside their title; the navy closing band ends the page.
- Privacy: paper edge to edge, title at display size, each section's title at the side of its statements, which keep
  the reading measure. One column of text, as the brief asks; the width is used by the side headings.
- Notice pages (404, closed sign-in and sign-up, closed early access): display title, lead-size sentence, the way on.
  The `not-checked-yet` ring above the closed title was removed: it borrowed a health mark's meaning for a state
  that has nothing to do with checking (repo CLAUDE.md: a mark nobody can name is noise).
- A finding card's cited line (`pl-well--quote`) wraps under its line number instead of scrolling: it is a
  document's sentence, the evidence must be readable whole, and a scroll area became an unnamed tab stop
  (axe `scrollable-region-focusable`). Code wells still scroll.

## Why
One layout keeps every page in the same family (4.1's closing test) and makes the next page cheap. Using the
example's model for every picture means no hand-drawn product state can drift from what the check really finds.

## Revisit if
The lead writes copy for a step-5 picture caption or an AI tool's own view (see handoffs/site-06.md Needs), or a page
needs a layout `page-split` can't express.
