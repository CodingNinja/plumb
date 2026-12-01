# site-03: showcase windows, the hero picture and the BRIEF 4.1 overrides

## Context
BRIEF 4.1 (revision 2) asks for product windows 640 to 880 px wide with the app's components scaled up "with the
window's own sizing, not with CSS transform", a layered hero shot, a 1200 px page and larger display/h2 type. The
component CSS (from the design-system bundle) is written in fixed app pixels, and tokens.css is generated from the
read-only tokens.json.

## Decision
1. **Showcase windows use CSS `zoom`.** `AppWindow showcase` adds `pl-window--showcase`, which sets
   `zoom: var(--pl-showcase-zoom)`: 1 on phones, 1.15 from 735 px, 1.2 from 1024 px, 1.3 from 1280 px, 1 in print.
   Zoom lays the content out again at the larger size: text and strokes are drawn sharp at that size, lines reflow,
   hit areas and tooltips scale with it. It is not a transform of a picture. The hero's front card uses the same
   factor.
2. **The hero picture is the example's own check result** (`components/home/sample.ts`): the live example's model
   with the settings file deleted and the sensor sped up gives two findings; the document behind shows both cited
   parts underlined in their urgency colours, the Today list lists both, and the card nearest is the most urgent one.
   It is one `role="img"` for screen readers, named from words already on it (window title, count, the two titles);
   it holds no focusable controls. Below 1180 px the words go above the shot (the shot needs the width); on phones
   the Today plate is left out and the card overlaps the document.
3. **Overrides live in `src/styles/base.css`**, not in the generator: `--web-page-max: 1200px`; `t-web-display`
   80/84 (-1.5 px) wide, 56/60 from 735 to 1023 px, 40/44 on phones; `t-web-h2` 48/54 wide, 40/46 between, 32/38 on
   phones. tokens.css stays an exact copy of tokens.json (its `--verify` gate is unchanged). The in-between h2 size
   (40/46) is mine: 4.1 gives only the wide and phone sizes.
4. **The closing icon** is built by Astro's image pipeline from `design-system/assets/plumb-icon-512.png` at the
   size shown (208 px, 1x and 2x), AVIF with a WebP fallback. A PNG fallback at 2x was 160 KB, over the 60 KB image
   budget; every browser the site supports decodes WebP.
5. **The word switch** is a radio group drawn as a macOS segmented control; both registers share one grid cell so
   switching cross-fades the words and the window never changes height. Without script both show, each labelled.

## Why
Zoom is the only way to get "bigger type and spacing inside the window" without forking every component's CSS
into a second size set. Deriving the hero from the real check keeps the picture honest and consistent with the
live example right under it.

## Revisit if
The design system gains a real showcase size set (then drop zoom), or the lead wants the TruthDemo island at
showcase scale too (a CSS change in TruthDemo.css, outside this task).
