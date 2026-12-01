# site-02: islands render with Preact (React compatibility), and Astro's island bootstrap is not "blocking"

## Context
BRIEF 5 gives a page 75 KB gzip of JavaScript in total and 0 KB of render-blocking JavaScript. With
`@astrojs/react` 7.1.9 and React 19.3.1, React's client runtime alone was 68.6 KB (react-dom/client 65.5 + react
3.0): 91% of the budget before any island code. The live example's own code is 7.2 KB, so the home page measured
76.3 KB before site-03's word switch. Separately, every page with an Astro island carries Astro's inline classic
bootstrap scripts (the `astro-island` element, 1.9 KB, and one per client directive, 0.3 KB for `visible`), which
`scripts/check.mjs` counted as render-blocking.

## Decision (lead, 2026-11-27, answer to site-02's ask: options (a) + (x))
- Islands stay written as React (imports from `react`, JSX) and render with Preact: `@astrojs/preact@6.1.6` with
  `compat: true` and `preact@11.2.0`; `@astrojs/react`, `react`, `react-dom` and their types are removed.
  `tsconfig.json` sets `jsxImportSource: "preact"` and maps `react`/`react-dom` to `preact/compat` for types
  (Astro's Preact guide, checked for the installed versions).
- `scripts/check.mjs` exempts from the 0 KB render-blocking budget only inline scripts whose text is exactly one of
  the installed Astro runtime's prebuilt island scripts (`@astrojs/runtime/dist/internal/server/astro-island.prebuilt.js`
  and `client/{idle,load,media,only,visible}.prebuilt.js`). They still count towards the 75 KB total. The 75 KB
  budget is unchanged. A unit test proves an edited copy or any other inline script still fails.

## Why
Preact with compat runs the same component code at a fraction of the size: the page with the live example went
from 76.3 KB to 17.9 KB, leaving room for every later island. Astro's bootstrap fetches nothing and the page is
complete and readable without it (islands are server-rendered); "JavaScript needed before the page is readable"
is still 0.

## Revisit if
An island needs a React-only feature that `preact/compat` lacks, or Astro moves its prebuilt scripts (then nothing
is exempt and the gate fails, which is the safe direction).
