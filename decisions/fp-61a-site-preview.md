# fp-61a: the saved site-preview branch (site/preview-wip-2026-11-28)

Date: 2026-11-28. Branch left in place (the PO deletes it).

## What I found

The branch has one commit, 84fc48ed ("save uncommitted work ... not reviewed"). It changes 41 paths under site/
(the card says 38: that is the source files; the other three are `.last-lock`, `package-lock.json` and `package.json`).

I compared the branch's site/ tree with master's. They are identical except for two things:

1. `site/.last-lock` exists only on the branch.
2. `site/src/copy/site.ts`: master is newer (fp-63c moved the public domain into config/public-site.json).

Reason: the saved work was the uncommitted tail of site-06 (acceptance-polish). site-06 landed on master as 75695978,
and the site-06 review copy fixes landed as 7ed2cc4f. So every saved change is already on master, and master's
copy of each is the same text or newer. Nothing needed copying across, and nothing on master was deleted because
the branch lacks it.

Checked with `git diff master 84fc48ed -- site/` (two files differ: the two above) and
`git diff 75695978 84fc48ed -- site/` (four copy lines in Steps.astro, account.ts, earlyAccess.ts and how.ts, which
7ed2cc4f has since landed).

## Every saved change

Status key: kept = already on master, same content, no action; dropped = not applied.

| # | Path | Change | Status | Reason |
|---|------|--------|--------|--------|
| 1 | README.md | render/check docs updated | kept | on master, same content |
| 2 | package.json | scripts for a11y/serve | kept | on master, same content |
| 3 | package-lock.json | lock follows package.json | kept | on master, same content |
| 4 | scripts/a11y.mjs (new) | accessibility check script | kept | on master, same content |
| 5 | scripts/check.mjs | gate checks extended | kept | on master, same content |
| 6 | scripts/check.test.mjs | tests for the gate | kept | on master, same content |
| 7 | scripts/render.mjs | wider proof-render matrix | kept | on master, same content |
| 8 | scripts/serve.mjs (new) | local preview server | kept | on master, same content |
| 9 | components/access/ClosedNotice.astro (deleted) | replaced by page/Notice | kept | deletion is on master too; Notice replaces it |
| 10 | components/home/Agents.astro | shared layout classes | kept | on master, same content |
| 11 | components/home/Audience.astro | shared layout classes | kept | on master, same content |
| 12 | components/home/Certainty.astro | shared layout classes | kept | on master, same content |
| 13 | components/home/Closing.astro | shared closing band | kept | on master, same content |
| 14 | components/home/Does.astro | shared layout classes | kept | on master, same content |
| 15 | components/home/Hero.astro | layered shot cut out into LayeredShot | kept | on master, same content |
| 16 | components/home/PrivacyBand.astro | shared layout classes | kept | on master, same content |
| 17 | components/home/Problem.astro | shared layout classes | kept | on master, same content |
| 18 | components/home/home.css (deleted) | moved to page/page.css | kept | deletion is on master too |
| 19 | components/home/sample.ts | sample data tidy | kept | on master, same content |
| 20 | components/how/Questions.astro | shared layout | kept | on master, same content |
| 21 | components/how/Steps.astro | rebuilt steps | kept | on master, same content (later copy fix landed as 7ed2cc4f) |
| 22 | components/page/ClosingBand.astro (new) | reusable closing band | kept | on master, same content |
| 23 | components/page/LayeredShot.astro (new) | reusable layered app shot | kept | on master, same content |
| 24 | components/page/Notice.astro (new) | reusable notice | kept | on master, same content |
| 25 | components/page/Section.astro (moved from home/) | shared section | kept | on master, same content |
| 26 | components/page/page.css (new) | page-* classes | kept | on master, same content |
| 27 | components/ui/FindingCard.astro | small fix | kept | on master, same content |
| 28 | copy/account.ts | copy | kept | master has the reviewed copy (7ed2cc4f) |
| 29 | copy/earlyAccess.ts | copy | kept | master has the reviewed copy (7ed2cc4f) |
| 30 | copy/how.ts | copy | kept | master has the reviewed copy (7ed2cc4f) |
| 31 | islands/TruthDemo/TruthDemo.tsx | small fix | kept | on master, same content |
| 32 | pages/404.astro | shared layout | kept | on master, same content |
| 33 | pages/early-access.astro | shared layout | kept | on master, same content |
| 34 | pages/how-it-works.astro | shared layout | kept | on master, same content |
| 35 | pages/index.astro | small fix | kept | on master, same content |
| 36 | pages/privacy.astro | shared layout | kept | on master, same content |
| 37 | pages/signin.astro | shared layout | kept | on master, same content |
| 38 | pages/signup.astro | shared layout | kept | on master, same content |
| 39 | styles/base.css | type/width tweaks | kept | on master, same content |
| 40 | styles/components.css | small addition | kept | on master, same content |
| 41 | .last-lock (new, 6012 lines) | byte-for-byte copy of package-lock.json | dropped | stray lock copy, nothing reads it |

Plus the one difference where master is newer: `copy/site.ts` (branch has the hard-coded `https://plumb.app`;
master reads the one public domain from config/public-site.json, fp-63c). Dropped: taking the branch's line would
undo fp-63c.

Merged: none (no file had content on the branch that master lacked).

## Follow-ups

None. The branch can be deleted by the PO: it holds nothing master lacks.
