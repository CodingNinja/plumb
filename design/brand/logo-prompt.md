# Plumb logo: prompts for an image / logo design AI

Source of truth: design/APP_DESIGN.md §5.10 (app icon brief "Plumb & Strata"), §4.10 (menu bar glyph), and the
"Plumb" naming section. Paste the main prompt first; use the variants for the glyph and the wordmark lockup.

## 1. Main prompt: the app icon (primary mark)

```
Design a premium macOS / iOS app icon for "Plumb", a calm, trustworthy Mac app that keeps a software team's
documentation and knowledge true to their code. Tagline: "Keep your repository's knowledge true."

Concept, "Plumb & Strata": a plumb line and plumb bob, the builder's tool that shows what is truly vertical, hanging
perfectly still over layers of knowledge seen edge-on like sediment or stacked paper. A plumb line is the reference
for what is true, and "out of plumb" means drifted from true. The bob hangs dead vertical: the feeling is precision,
calm and truth.

Composition (square canvas, Apple rounded-square icon mask, centred and balanced):
- Background: a quiet diagonal gradient from deep ink navy #141A2E at the top-left to indigo ink #232A55 at the
  bottom-right. Smooth and matte, no texture, no vignette noise.
- Strata: three gently curved horizontal bands across the lower two-thirds, each about 9% of the icon's height with
  3% gaps, sagging very slightly (about 2% of the width), each band shifted slightly right as they go up.
  Bottom band: warm sepia #B08A5A (history). Middle band: steel blue #5E7FB0 (reference knowledge). Top band:
  warm paper white #F4F1EA (current knowledge).
- Plumb line: a single fine hairline (about 1.2% of the icon's width), paper white at 80% opacity, falling straight
  down from the top edge at about 58% across.
- Plumb bob: a glass plumb bob, an inverted teardrop or cone about 30% of the icon's width, its point at about 62%
  of the height. It hangs perfectly vertical over the strata. It is made of clear Apple "Liquid Glass": translucent,
  with a soft specular highlight, a subtle neutral shadow, and it gently magnifies the bands behind it (slightly
  larger and sharper inside the glass).
- Accent: one small brass point #E3B341 (about 3.5% of the width) at the bob's tip, just touching the top paper
  band. It is the only warm, bright point of colour in the whole icon.

Style: Apple macOS Tahoe / iOS 26 icon style, layered depth, refined and minimal, crisp vector-clean edges, soft
studio lighting from the top-left. Calm, precise, premium. No people, no hands, no tools other than the plumb bob.
Plenty of breathing room around the bob.

Must read at tiny sizes: the silhouette (line, bob, three bands, brass point) must stay recognisable at 16 px and in
a single-colour version.

Output: one icon, front view, flat on a neutral background, 1024 x 1024.
```

**Negative prompt / avoid:**
```
text, letters, words, a logo wordmark inside the icon, the Markdown "M↓" glyph, document or page icons, folders,
magnifying glasses, ticks or checkmarks, gears, brains, robots, sparkles, circuit patterns, neon, glow effects,
heavy gradients, photorealistic metal, rust, swinging or tilted bob, motion blur, 3D clip-art, busy detail,
drop-shadow halos, clutter
```

## 2. Variants (same prompt, change these lines)

- **Dark appearance:** background #0B0F1C, top paper band #D9D4C8; everything else the same.
- **Clear / tinted (monochrome):** all white on a transparent background. Strata at 90%, 60% and 35% white; line and
  bob solid white; the tip pure white at 100%, still the brightest point.
- **Silhouette test:** solid single colour, flat, no glass effects. It must still read as a plumb bob over three
  layers at 16 px.

## 3. Menu bar glyph prompt (a separate, tiny mark)

```
A monochrome template glyph for the macOS menu bar, in the style of Apple SF Symbols: a simple plumb bob (an
inverted teardrop) hanging from a short vertical line. Single colour (black on transparent), uniform stroke weight
matching SF Symbols "regular", pixel-crisp at 16-18 pt, no fill gradients, no glass, no text.
Make four variants side by side:
1) at rest: the bob hangs straight down;
2) "needs you": the bob tilted about 12 degrees;
3) "drifting": tilted about 12 degrees with a small filled dot beside it;
4) "paused": hangs straight with a short horizontal bar above it.
Calm and still; no motion lines.
```

## 4. Wordmark lockup (optional)

```
A horizontal logo lockup: the Plumb app icon (described above) on the left, and the word "Plumb" on the right in a
clean, modern sans-serif close to Apple's SF Pro Display, semibold, tight but comfortable letter spacing, ink navy
#141A2E on white (and paper white #F4F1EA on navy for the dark version). Optional small line under it: "Keep your
repository's knowledge true." in a lighter weight. The icon and the cap height share a centre line. Generous clear
space. No other graphics.
```

## Brand notes for whoever refines the result

- Final production is in Apple's **Icon Composer** (Xcode 26) as one `.icon` file with at most 4 groups:
  Background (fill), Strata (3 layers, little or no glass), Line + Bob (glass on: specular on, medium translucency,
  neutral shadow), Brass tip (light glass, no specular; white in mono and clear).
- The app's interface accent colour is indigo #4A52D4; the icon stays in the navy, sepia, steel, paper and brass
  palette above.
- Never animate the menu bar glyph. Never use an agent vendor's logo in Plumb artwork.
- The name "Plumb" still needs trademark and App Store name checks before launch (fallbacks: "Plumbline",
  "Plumb for Repositories").
