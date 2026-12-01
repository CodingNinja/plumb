# site-01: stack and build settings for the website

**Context.** BRIEF 2 fixes Astro (static), React islands, strict TypeScript and plain CSS, and asks that config be
written from the current docs. Installed: astro 7.4.13, @astrojs/react 7.1.9, react 19.3.1, typescript 6.0.3
(@astrojs/check 0.9.12 supports TypeScript 5 and 6 only, not 7).

**Decision.**
- `build.inlineStylesheets: "always"`: every page carries its CSS (about 7 KB gzip), so there is no render-blocking
  stylesheet request (BRIEF 5: "CSS is inlined or one file").
- `build.format: "file"`, `trailingSlash: "never"`: `/how-it-works` is `how-it-works.html`, no slash redirects.
- `compressHTML: true`: Astro 7 changed the default to `"jsx"` whitespace rules, which drop the space between inline
  elements written on separate lines. Classic HTML whitespace is safer for builders writing prose markup.
- `site` comes from `src/copy/site.ts` (`site.url`), one source for canonical URLs, sitemap and social card.
- Unit tests use Node's built-in runner on `.ts` files (Node 22.18+ strips types), not Vitest: no extra dependency.
- `scripts/check.mjs` parses HTML with parse5, Astro templates with `@astrojs/compiler-rs` (the parser Astro 7 itself
  uses, pinned as a dev dependency) and TSX with the TypeScript compiler API, so the "no typed visitor text" check
  reads real syntax trees instead of regexes.
- Playwright 1.65.1 drives the installed Google Chrome (`channel: "chrome"`), falling back to its own Chromium.
- The phone breakpoint is 734 px, Apple's own.

**Why.** Fastest first paint with no extra requests; behaviour later builders expect; fewest dependencies.

**Revisit if** a page's inlined CSS nears the 25 KB budget (then one shared, cached stylesheet is better), or
@astrojs/check supports TypeScript 7.
