# 02 — Visual Design System

**Author:** Kenji Mori, visual design and design-systems lead
**Workshop date:** 2026-11-13
**Targets:** macOS 26 Tahoe (main app), iOS 26 / iPadOS 26 (reader companion). SwiftUI-first, Liquid Glass.
**Working product name in this doc:** *Observatory*. This is a placeholder; nothing in the system depends on the name.

> **How to use this document.** Every value here is meant to be typed into code. Tokens are named
> `Color.ds.*`, `Font.ds.*`, `DS.Space.*`, `DS.Radius.*`, `DS.Motion.*`. Where I am not certain that an
> Apple API or SF Symbol exists exactly as written, it is marked **(verify)** and has a fallback.
> All contrast ratios in this document were computed (WCAG 2.x relative luminance), not guessed.

---

## 0. The one-paragraph brief

Observatory looks like **an instrument, not a dashboard**. Think of a well-made scientific instrument or a
museum archive: quiet graphite chrome, warm paper for reading, and colour that appears only when a fact needs
your attention. The signature of the system is a **visual grammar of certainty**. Facts the app derived
deterministically are drawn in solid ink. Anything the AI *believes* is drawn with a dashed stroke, a
`sparkles` glyph and the word "Hypothesis". This is how the product's top principle ("derived, explainable,
rebuildable; AI hypotheses explicitly labelled") becomes something you can *see* at a glance, on every screen
and both platforms.

---

## 1. Design principles (five)

| # | Principle | What it means in pixels |
|---|-----------|-------------------------|
| 1 | **Glass is for chrome; paper is for knowledge.** | Toolbars, sidebar, floating controls and transient panels use Liquid Glass. Anything you *read* (Markdown, evidence, cards, tables, graph canvas) sits on solid, opaque surfaces. No body text is ever placed on refracting glass. |
| 2 | **Solid means proven, dashed means believed.** | The certainty grammar: deterministic facts use solid strokes and fills. AI-derived output uses 1pt dashed strokes (dash 3, gap 2), the `sparkles` glyph in `Color.ds.hypothesis`, and an explicit "Hypothesis · <model>" label. The same rule applies to graph edges, bars, underlines, badges and cards. |
| 3 | **Colour is for state, shape is for meaning.** | About 90% of the UI is grayscale. Hue is reserved for freshness, severity, validity and time-travel. Every hue is paired with a distinct shape or fill level, so the UI reads correctly in grayscale, with colour blindness and with Differentiate Without Color. Taxonomy (document intent) is shown with glyphs; its muted colours appear only in the graph and on cards. |
| 4 | **Age is text, freshness is a ring, validity is a seal.** | The three concepts from design.md are never shown in the same visual channel. Age is always plain text ("modified 3 weeks ago"). Freshness is always the FreshnessRing or FreshnessDot. Validity (human verification at a commit) is always the seal glyph. One glance never conflates them. |
| 5 | **Calm until it matters; nothing moves on its own.** | Background indexing never reflows, flashes or animates what the user is reading. Motion only confirms an action the user took, or reveals something they asked for. There are no pulsing alerts, no counting-up numbers and no decorative particles. |

Rejected: a "mission control" aesthetic (dark neon dashboards, gauges everywhere). It makes every number look urgent and contradicts principle 5.

---

## 2. Liquid Glass usage rules

### 2.1 Surface map

| Surface | Material | Implementation | Why |
|---|---|---|---|
| Window toolbar / title bar | **System glass** | Standard `.toolbar {}`. Do **not** set `.toolbarBackground` and do not paint behind it. Group items with `ToolbarSpacer` (verify: `ToolbarSpacer(.fixed)` / `.flexible`) | Tahoe draws the toolbar glass itself; custom backgrounds break scroll-edge effects. |
| Sidebar (`NavigationSplitView`) | **System floating glass sidebar** | Default `List` with `.listStyle(.sidebar)`. No custom background. | It is the platform's signature in 26 and comes for free. |
| Content column (lists, cards) | **Solid** `Color.ds.bg.content` | Set `.scrollContentBackground(.hidden)` + explicit background | Lists of documents are read and scanned, so they belong in the content layer. |
| Reader (Markdown) | **Solid paper** `Color.ds.bg.reader` | Opaque; `.scrollEdgeEffectStyle(.soft, for: .top)` (verify) under the toolbar | Long-form reading must never refract. |
| Inspector (`.inspector`) | **Whatever the system gives the inspector on 26.x** (verify; don't override) | System `.inspector(isPresented:)`; sections draw their content on transparent background; evidence snippets inside are solid wells | Metadata, not long-form; stay native. |
| Floating controls over content (TimeScrubber, graph zoom/filter cluster, "Return to Now", reader lens switcher on iPad) | **Glass `.regular`** | `GlassEffectContainer { … .glassEffect(.regular, in: .capsule) }`, `glassEffectID` for morphs | Floating chrome is what glass exists for. |
| Primary action button (max one per screen, e.g. **Verify against HEAD**) | **Prominent glass** | `.buttonStyle(.glassProminent)` tinted with accent | One clear call to action. |
| Secondary buttons in toolbars/floating bars | **Glass** | `.buttonStyle(.glass)` | Consistency with system controls. |
| Popovers, menus, context menus, sheets | **System** | Standard `.popover`, `Menu`, `.sheet` | Never hand-roll. |
| Command palette | **Glass `.regular`**, radius 20 | Custom panel `.glassEffect(.regular, in: .rect(cornerRadius: 20))`; result rows have no row background except selection | Behaves like Spotlight on Tahoe; short labels are readable on regular glass. |
| Menu bar extra panel | **System** `MenuBarExtra(…).menuBarExtraStyle(.window)` | Contents solid where data dense (metric grid on `bg.raised` well) | System panel material plus a solid data well. |
| Cards, rows, tiles, FindingCards, graph canvas | **Never glass** | Solid `bg.raised` / `bg.sunken` | HIG: glass belongs in the navigation layer, not in content. Glass-on-glass is forbidden. |
| Time-machine banner | **Glass tinted sepia** | `.glassEffect(.regular.tint(Color.ds.temporal.historical.opacity(0.35)), in: .capsule)` | The one place glass carries meaning: "you are not in the present". |

### 2.2 Hard rules

1. **Never `.clear` glass.** `.clear` is for media-rich backgrounds and we have none. Always `.regular`.
2. **One `GlassEffectContainer` per floating cluster, never nested.** Morphing elements (e.g. the scrubber thumb label → "Return to Now" pill) share one container and one `@Namespace`.
3. **No glass inside scroll content.** If it scrolls with the document, it is solid.
4. **Tint is meaning, not decoration.** The only tints allowed are accent (prominent button) and sepia (time machine).
5. **Don't stack glass on the sidebar.** Sidebar badges are plain text counts (system list badges `.badge(n)`), not glass pills.
6. **Background extension:** the Overview's coverage map header uses `.backgroundExtensionEffect()` (verify) so it continues under the floating sidebar. That is the only place; documents never extend under the sidebar.

### 2.3 Reduce Transparency and Increase Contrast

- System glass (toolbar, sidebar, popovers, menus, system button styles) adapts automatically to Reduce Transparency and Increase Contrast. **Do not override it.**
- For every custom `.glassEffect` surface, read `@Environment(\.accessibilityReduceTransparency)`. When it is `true`, replace the glass with:
  `background(Color.ds.bg.raised, in: shape)` + `overlay(shape.stroke(Color.ds.separator.strong, lineWidth: 1))` + elevation `e2`.
  Wrap this once in a `DSGlass` view modifier (`.dsGlass(in: .capsule, tint: …)`) so no call site handles it ad hoc.
- With Increase Contrast (`@Environment(\.colorSchemeContrast) == .increased`), every `Color.ds` token switches to its high-contrast variant from the asset catalog (the "High Contrast" appearance checkbox in the color set). Dashed hypothesis strokes go from 1pt to 1.5pt, and separators use `separator.strong`.

---

## 3. Typography

### 3.1 Families

| Family | Use | Rationale |
|---|---|---|
| **SF Pro** (system, `.default` design) | All UI chrome, labels, technical reader body | The native voice of the Mac. Optical sizes and tracking are handled by the system. |
| **New York** (`.serif` design) | Titles of *knowledge objects* (document titles, subsystem names, decision titles in DecisionCard headers), the reader's H1, and the optional *Editorial* reading mode | The signature move. Knowledge has a serif voice; the instrument has a sans voice. This also separates "content" from "chrome" at a glance. |
| **SF Mono** (`.monospaced` design) | Code, inline code, paths, commit hashes, symbols, frontmatter keys | Paths and hashes must align and be unambiguous. |
| ~~SF Pro Rounded~~ | **Rejected.** | It reads as consumer or fitness and softens the authority this tool must project. |

Numbers everywhere use `.monospacedDigit()` so counts and scores don't jitter as they update.

### 3.2 UI type scale — macOS

Tracking: "sys" means use the font's default optical tracking (SwiftUI applies it). Add `.tracking()` only where a value is given.

| Token | Role | Font | Size | Weight | Line height | Tracking |
|---|---|---|---|---|---|---|
| `Font.ds.score` | Health score numeral (Overview, menu bar) | SF Pro, monospacedDigit | 44 | Semibold | 48 | −0.6 |
| `Font.ds.pageTitle` | Subsystem/document/decision page title | New York | 28 | Semibold | 34 | sys |
| `Font.ds.title1` | Dashboard section titles | SF Pro | 20 | Semibold | 25 | sys |
| `Font.ds.title2` | Card titles, popover titles | SF Pro | 15 | Semibold | 20 | sys |
| `Font.ds.cardTitleSerif` | KnowledgeCard / DecisionCard / IdeaCard titles | New York | 15 | Semibold | 20 | sys |
| `Font.ds.title3` | InspectorSection titles, group headers | SF Pro | 13 | Semibold | 17 | sys |
| `Font.ds.body` | Default UI text | SF Pro | 13 | Regular | 17 | sys |
| `Font.ds.bodyEmph` | Row titles | SF Pro | 13 | Medium | 17 | sys |
| `Font.ds.callout` | Summaries in rows/cards, finding descriptions | SF Pro | 12 | Regular | 16 | sys |
| `Font.ds.caption` | Timestamps, counts, meta | SF Pro | 11 | Regular | 14 | sys |
| `Font.ds.captionMono` | Paths, hashes, symbols in meta | SF Mono | 11 | Regular | 14 | 0 |
| `Font.ds.sectionLabel` | Sidebar / list section headers (sentence case, never ALL CAPS) | SF Pro | 11 | Semibold | 14 | sys |
| `Font.ds.badge` | Text inside badges and pills | SF Pro | 10 | Semibold | 12 | +0.2 |
| `Font.ds.metric` | HealthTile value | SF Pro, monospacedDigit | 22 | Semibold | 26 | −0.2 |
| `Font.ds.codeUI` | Code snippets inside evidence wells | SF Mono | 12 | Regular | 16 | 0 |

Rule: there is exactly one ALL-CAPS style in the product, and it doesn't exist. Hierarchy comes from weight, size and colour (label.primary/secondary/tertiary), never from capitals or underlines.

### 3.3 Reader typography (Markdown)

The reader has two modes, chosen in Settings and per-window in the View menu. The default is **Technical**.

- **Technical** (default): SF Pro body, New York H1. This suits repos full of code, tables and identifiers.
- **Editorial**: New York body and headings, SF Mono code. This suits long prose such as architecture narratives and handovers.

The values below are for macOS at the default reader size of 15pt. Every value scales proportionally with the reader size control (⌘+ / ⌘−, 13 to 21pt in 1pt steps); vertical rhythm is expressed in `em`.

#### Measure and layout

| Property | Value |
|---|---|
| Text measure | max **560pt at 15pt** (= 37.3em, ≈ 66–72 characters of SF Pro). Never wider. |
| Wide-block measure | Tables, code blocks, Mermaid and images may break out to **840pt** (56em) when the column allows, centred on the text column. |
| Left gutter | **28pt** outside the measure, reserved for heading anchors, claim markers, change bars and section freshness. It is never used for text. |
| Reader side padding | min 32pt each side (macOS), 20pt (iPhone), 40pt (iPad regular). |
| Top padding | 24pt below the DocumentHeader. |
| Background | `Color.ds.bg.reader` (paper). In time machine: `Color.ds.bg.readerArchival`. |
| Text colour | `Color.ds.reader.text` (slightly softer than label.primary, ≥ 14:1). |

#### Element specs (Technical mode, base 15pt)

| Element | Font | Size / LH | Weight | Colour | Spacing (above / below) | Notes |
|---|---|---|---|---|---|---|
| Body paragraph | SF Pro | 15 / 24 (1.6) | Regular | reader.text | 0 / 14 | `hyphenationFactor` 0 (technical words must not split). |
| H1 | New York | 30 / 36 | Semibold | label.primary | 0 / 16 | If the first H1 equals the document title, it is **not repeated**; the DocumentHeader shows it. |
| H2 | SF Pro | 21 / 28 | Semibold | label.primary | 36 / 10 | Hover shows `link` anchor glyph in gutter (label.tertiary, 11pt). |
| H3 | SF Pro | 17 / 24 | Semibold | label.primary | 28 / 8 | |
| H4 | SF Pro | 15 / 22 | Semibold | label.primary | 22 / 6 | |
| H5–H6 | SF Pro | 13 / 18 | Semibold | label.secondary | 18 / 4 | No caps. |
| Unordered list | SF Pro | body | — | reader.text | 0 / 14 (list), 4 between items (tight), 10 (loose) | Indent 22pt/level. Markers: L1 `•`, L2 `◦`, L3 `▪`, in label.secondary, optically centred on x-height. |
| Ordered list | SF Pro | body | — | — | as above | Numbers tabular, right-aligned in a 22pt hanging column, label.secondary. |
| Task list | SF Pro | body | — | — | as above | Unchecked `square` (label.tertiary), checked `checkmark.square.fill` (accent). Checked text uses label.secondary, **no strikethrough**. Read-only in the reader; it is toggleable only in the Mac editor. |
| Block quote | SF Pro (Editorial: New York Italic) | body | Regular | label.secondary | 0 / 14 | 3pt left bar `separator.strong`, radius 1.5, padding-left 16. |
| Callout / admonition | SF Pro | 14 / 22 | Regular; title Semibold | reader.text | 0 / 16 | See 3.4. |
| Code block | SF Mono | 13 / 20 | Regular | syntax tokens | 0 / 16 | `bg.sunken`, radius `DS.Radius.m` (10), padding 14 v / 16 h, no border. Language label top-right (caption, label.tertiary). Copy button appears on hover (borderless, `doc.on.doc`). Horizontal scroll with a 16pt edge fade; wrap toggle in View menu. Line numbers off by default; on when a claim or evidence points into the block. |
| Inline code | SF Mono | 0.88em | Regular | reader.text | — | `bg.sunken`, padding 1.5 v / 4 h, radius 4. See *Living references* below. |
| Link | inherit | — | — | accent | — | No underline at rest, 1pt underline on hover. Internal doc links show a 9pt `doc.text` glyph after the text on hover only. |
| Table | SF Pro | 13 / 18 | Regular; header Semibold | header label.secondary | 0 / 16 | Header bottom rule 1pt `separator.strong`; rows separated by hairline `separator`; cell padding 8 v / 12 h; no zebra striping; numeric columns right-aligned with tabular digits. Wide tables scroll horizontally inside the wide-block measure with an edge fade. |
| Horizontal rule | — | — | — | separator.strong | 32 / 32 | A **64pt centred rule**, not full width. |
| Image | — | — | — | — | 8 / 16 | Max = wide-block measure, radius 8, 0.5pt inner stroke `separator` (stops white screenshots dissolving into paper). Alt text as caption (12pt, label.secondary) when no adjacent caption. |
| Footnote ref | SF Pro | 0.7em superscript | Medium | accent | — | Hover shows a popover preview. Footnotes block: 13/19, label.secondary, top rule 64pt. |
| Mermaid | — | — | — | — | 8 / 16 | See 3.5. |
| Math | see 3.6 | — | — | — | inline / 16 block | |

**Editorial mode differences:** body is New York 16/26, H2–H4 use New York Semibold at the same sizes, and block quotes use New York Italic. Everything else is unchanged.

**Living references (inline code and links).** When inline code or a link resolves deterministically to an indexed file or symbol, it gets a 1pt dotted underline in label.tertiary and is clickable ("Show implementation"). When it refers to something that **no longer exists**, it gets a 1.5pt dashed underline in `Color.ds.signal.act` plus a `FindingDot` in the gutter. Hovering opens the finding popover. This is where the deterministic engine surfaces inside the text, without a single extra pixel on healthy references.

#### Frontmatter display

Raw YAML is never shown at the top of the reader. Frontmatter renders as a **Properties strip** directly under the DocumentHeader:

```
 ┌──────────────────────────────────────────────────────────────────────────┐
 │ ● Active   #smartcraft  #canbus  #protocol   ✓ verified a83f21d · 13 Nov │  ← one row of chips, 22pt high
 │ ▸ Show frontmatter (7 keys)                                              │  ← disclosure, caption, label.tertiary
 └──────────────────────────────────────────────────────────────────────────┘
```

- Keys the app interprets (`status`, `supersedes`, `last_verified`, `verified_commit`, `tags`, `created_by`) become system chips and badges.
- Expanded, frontmatter is a 2-column grid: key in `captionMono` label.tertiary, value in `callout` label.primary, inside a `bg.sunken` well with radius 10.
- Unknown keys still show in the grid. Nothing is hidden, only reorganised.

### 3.4 Callouts and admonitions

The reader supports GitHub alert syntax (`> [!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]`, `[!CAUTION]`) and Obsidian-style `> [!type] Title` (unknown types map to NOTE).

Anatomy: background = tint at 7% (dark 12%), a 3pt left bar in the tint, radius 10, padding 12 v / 14 h, and a title row with a 13pt glyph and a Semibold label.

| Type | Glyph | Tint token |
|---|---|---|
| NOTE / info | `info.circle.fill` | `Color.ds.intent.reference` |
| TIP | `lightbulb.fill` | `Color.ds.intent.guide` |
| IMPORTANT | `exclamationmark.bubble.fill` | `Color.ds.intent.decision` |
| WARNING | `exclamationmark.triangle.fill` | `Color.ds.signal.watch` |
| CAUTION | `exclamationmark.octagon.fill` | `Color.ds.signal.urgent` |

### 3.5 Mermaid diagrams

- Rendering is out of my scope (Priya decides: an offline bundled mermaid.js in a hidden `WKWebView` producing SVG is the only realistic route; there is no native Mermaid renderer). The **look** is mine: pass `themeVariables` derived from tokens, for example `fontFamily: -apple-system` at 13px, `primaryColor = bg.raised`, `primaryBorderColor = separator.strong`, `lineColor = label.secondary`, `primaryTextColor = label.primary`, and the note colour = `bg.sunken`. Regenerate on appearance change.
- Frame: `bg.sunken` well, radius 12, padding 16, wide-block measure, centred.
- Hover toolbar (top-right, borderless icons): `chevron.left.forwardslash.chevron.right` (view source), `arrow.up.left.and.arrow.down.right` (open in zoomable sheet).
- Parse failure: show the source as a code block with a caption row "`exclamationmark.triangle` Diagram couldn't render: <parser message>" in `signal.watch`. The source is never silently dropped.

### 3.6 Math

- Inline `$…$` and block `$$…$$`. The renderer is Priya's choice (a native typesetter such as SwiftMath (verify), or KaTeX in the same web renderer).
- Visual spec: math at 1.05× body size, colour reader.text; block math centred, 16pt above and below, horizontal scroll if it overflows. Math font: Latin Modern Math bundled (OFL licence) for consistency across both platforms. Rejected: relying on system math fonts, because availability differs between macOS and iOS (verify).

### 3.7 iOS / iPadOS reader sizes (Dynamic Type)

| Element | Default (Large) size / LH | Text style it scales with |
|---|---|---|
| Body (Technical) | 17 / 27 | `.body` |
| Body (Editorial) | New York 18 / 28 | `.body` |
| H1 | New York 28 / 34 | `.title` |
| H2 | 22 / 28 | `.title2` |
| H3 | 19 / 25 | `.title3` |
| Code block | SF Mono 15 / 22 | `.callout` |
| Table | 15 / 20 | `.subheadline` |

Implement as `Font.system(size:weight:design:)` plus `@ScaledMetric(relativeTo:)` for sizes, line spacing and paddings, or `Font.custom(_:size:relativeTo:)` where a named font is needed. The measure on iPad stays **≤ 66ch**. At accessibility sizes (AX1+), tables reflow into stacked key/value cards and the gutter moves inline (markers sit before the paragraph).

---

## 4. Colour

### 4.1 Naming scheme

```swift
// Colors live in an asset catalog folder "DS" with Any / Dark / High-Contrast variants.
// Access: Color.ds.<group>.<token>   e.g. Color.ds.freshness.stale, Color.ds.bg.reader
extension Color { static let ds = DSColors() }
struct DSColors {
    let bg = BG();            let label = Label();       let separator = Separator()
    let signal = Signal();    let freshness = Freshness(); let severity = Severity()
    let validity = Validity(); let authority = Authority(); let intent = Intent()
    let temporal = Temporal(); let hypothesis = Color("DS/Hypothesis"); let syntax = Syntax()
    let accent = Color.accentColor
}
struct Freshness { let fresh = Color("DS/Signal/OK"); let drifting = Color("DS/Signal/Watch")
                   let stale = Color("DS/Signal/Act"); let unknown = Color("DS/Label/Tertiary") }
```

Semantic groups alias a small set of base hues (the **signal ramp**). Freshness and severity therefore feel like one language ("warm means act") but can be retuned independently. The same token table is exported as CSS custom properties (`--ds-freshness-stale`) for any web-rendered surface (Mermaid, math, or the reader if Priya picks WebKit), so both renderers are pixel-identical.

### 4.2 Neutrals and surfaces

Where a system colour exists, prefer it at runtime (`Color(nsColor: .windowBackgroundColor)` etc.). The hex values are the reference and the iOS/CSS values.

| Token | Role | Light | Dark | Increased contrast (L / D) |
|---|---|---|---|---|
| `bg.window` | Window base, behind everything | `#F5F5F7` | `#1C1C1E` | `#F0F0F2` / `#141416` |
| `bg.content` | Content column (lists, dashboards) | `#FFFFFF` | `#202022` | same |
| `bg.reader` | Reading paper | `#FCFBF8` (warm white) | `#19191B` | `#FFFFFF` / `#111113` |
| `bg.readerArchival` | Paper in time machine | `#F7F2E8` (sepia paper) | `#1F1C18` | `#F5EEDF` / `#1A1713` |
| `bg.raised` | Cards, tiles, popover wells | `#FFFFFF` | `#2A2A2D` | same + stroke |
| `bg.sunken` | Code blocks, evidence wells, inline code | `#F3F3F6` | `#242427` | `#ECECF0` / `#2C2C30` |
| `bg.hover` | Row hover | `#000000` @ 4% | `#FFFFFF` @ 6% | 7% / 10% |
| `bg.selectionInactive` | Selected row, window not key | `#000000` @ 8% | `#FFFFFF` @ 10% | — |
| `label.primary` | Titles, primary text | `#1D1D1F` (16.8:1 on white) | `#F5F5F7` (15.6:1) | `#000000` / `#FFFFFF` |
| `label.secondary` | Summaries, meta | `#55555C` (7.4:1) | `#AEAEB5` (7.7:1) | `#3F3F45` / `#C8C8CE` |
| `label.tertiary` | Timestamps, paths | `#6E6E76` (5.1:1 white, 4.6:1 window) | `#8E8E96` (5.2:1) | `#55555C` / `#AEAEB5` |
| `label.quaternary` | Disabled, placeholder (exempt) | `#A1A1A8` | `#5A5A60` | — |
| `reader.text` | Markdown body | `#232327` (15.1:1 on paper) | `#E4E2DD` (13.6:1) | `#000000` / `#F5F5F7` |
| `separator` | Hairlines | `#000000` @ 10% (≈ `#E6E6E8`) | `#FFFFFF` @ 11% (≈ `#38383B`) | 18% / 20% |
| `separator.strong` | Table headers, focus-adjacent edges, Reduce Transparency stroke | `#C7C7CC` | `#48484C` | `#8E8E93` / `#7C7C80` |
| `accent` | Interactive: links, selection, focus, toggles | **System accent**; app `AccentColor` = Indigo `#4A52D4` (6.1:1) | `#8188FF` (5.6:1) | `#3A41B8` / `#A3A8FF` |

Accent policy: we honour the user's System Settings accent. Our Indigo is used when the user chooses "Multicolor". **Accent is never used to mean a state.** Status always comes from the palettes below, so a user with an orange accent never confuses a link with a stale document.

### 4.3 The signal ramp (base status hues)

These are glyph and stroke colours. All pass **≥ 3:1 non-text contrast** on every surface, and all except `watch` in light mode pass 4.5:1 as text. Rule: status colour is never used for body text; labels next to status glyphs use label colours.

| Base token | Meaning | Light | Dark | Inc. contrast L / D |
|---|---|---|---|---|
| `signal.ok` | Good / fresh | `#0B7D71` teal (5.0:1 white) | `#3CC4B4` (7.9:1) | `#0A7368` / `#5FD6C8` |
| `signal.watch` | Drifting / medium | `#9C6300` amber (5.0:1 white, 4.5 paper) | `#F2B33D` (9.2:1) | `#8F5B00` / `#FFC75E` |
| `signal.act` | Stale / high | `#C8461A` vermilion (4.8:1) | `#FF7D4F` (6.7:1) | `#BB4013` / `#FF9670` |
| `signal.urgent` | Critical | `#C2253E` crimson (5.8:1) | `#FF5F77` (5.8:1) | `#A81F35` / `#FF8294` |
| `signal.low` | Low severity | `#56657E` slate (5.9:1) | `#9AA9C4` (7.2:1) | `#455269` / `#B6C2D8` |
| `signal.neutral` | Info / unknown | = `label.tertiary` | = `label.tertiary` | — |

Why teal → amber → vermilion → crimson: the ramp runs cool to warm **and** dark to light in luminance order in dark mode, and it avoids a pure red/green pair. Deuteranopes and protanopes see a blue-ish vs yellow-orange split, and every state also has its own shape (below).

### 4.4 Freshness palette (with shapes)

| State | Token | Colour (L / D) | Dot shape (compact, 10pt) | Ring (FreshnessRing) | VoiceOver |
|---|---|---|---|---|---|
| Fresh (score 80–100) | `freshness.fresh` | `#0B7D71` / `#3CC4B4` | ● full disc | solid arc, fill = score | "Fresh, 92 of 100" |
| Drifting (50–79) | `freshness.drifting` | `#9C6300` / `#F2B33D` | ◐ half disc (`circle.lefthalf.filled`) | solid arc | "Drifting, 64 of 100" |
| Stale (0–49) | `freshness.stale` | `#C8461A` / `#FF7D4F` | ○ ring 1.5pt (`circle`) | solid arc + small notch at 12 o'clock | "Stale, 31 of 100" |
| Unknown (no references to measure) | `freshness.unknown` | label.tertiary | ◌ dashed ring (`circle.dashed`) | dashed track, no arc | "Freshness unknown: no tracked references" |
| Exempt (historical / intentional) | `temporal.historical` | `#86653F` / `#CDA97C` | `clock.arrow.circlepath` | ring replaced by glyph | "Exempt: marked historical" |

The **fill level is the ordinal**: a full disc is better than a half disc, which is better than an empty ring. This works in grayscale and with no colour vision at all.

### 4.5 Severity palette (with shapes)

| Severity | Token | Colour | Glyph (shape carries severity) |
|---|---|---|---|
| Critical | `severity.critical` → `signal.urgent` | `#C2253E` / `#FF5F77` | `exclamationmark.octagon.fill` (octagon) |
| High | `severity.high` → `signal.act` | `#C8461A` / `#FF7D4F` | `exclamationmark.triangle.fill` (triangle) |
| Medium | `severity.medium` → `signal.watch` | `#9C6300` / `#F2B33D` | `diamond.fill` with "!" (verify `exclamationmark.diamond.fill`; fallback `diamond.fill` with the count inside) |
| Low | `severity.low` → `signal.low` | `#56657E` / `#9AA9C4` | `circle.fill` small (`exclamationmark.circle.fill`) |
| Info | `severity.info` → `signal.neutral` | label.tertiary | `info.circle` (outline) |

Shape order matches road-sign intuition: octagon > triangle > diamond > circle > outline.

### 4.6 Validity (verification) palette

| State | Token | Colour (L / D) | Glyph |
|---|---|---|---|
| Verified at commit, dependencies unchanged | `validity.verified` | `#1E60D6` / `#6AA2FF` | `checkmark.seal.fill` |
| Verified, but lockfile dependencies have diverged | `validity.diverged` | `signal.watch` | `checkmark.seal` (outline) + amber |
| Verification invalidated (evidence lost) | `validity.lost` | `signal.act` | `xmark.seal` |
| Never verified | — | no glyph; text "Never verified" in label.tertiary | — |

### 4.7 Authority palette

Restraint rule: **ordinary "current" documents show no authority badge.** Only exceptions earn ink.

| State | Token | Visual | Glyph |
|---|---|---|---|
| Canonical (authoritative source of truth) | `authority.canonical` | **Ink pill:** fill label.primary, text bg.window (16.8:1) | `building.columns.fill` |
| Current (default) | — | nothing | — |
| Proposed (describes intended, not implemented, behaviour) | `authority.proposed` | outline pill, 1pt **dashed** label.secondary (a proposal is a belief about the future) | `pencil.and.outline` |
| Superseded | `authority.superseded` | text-only pill, label.tertiary, "Superseded by **X**" (X is a link) | `arrow.turn.up.right` |
| Contested (competing descriptions exist) | `authority.contested` → `signal.act` | outline pill 1pt signal.act | `exclamationmark.arrow.triangle.2.circlepath` |
| Historical (intentionally describes the past) | `authority.historical` → `temporal.historical` | outline pill sepia | `clock.arrow.circlepath` |
| Archived | `authority.archived` | text-only, label.tertiary | `archivebox` |

### 4.8 Document intent palette (taxonomy, muted)

Usage rule: intent colour appears **only** as (a) graph node fill, (b) the 2pt top rule of a KnowledgeCard, (c) the 20×20 glyph tile at 12% tint behind the intent glyph, and (d) coverage map legends. Lists use the glyph in label.secondary. These hues are deliberately desaturated so they read as *category*, never *alarm*.

| Family | Token | Light | Dark | Member intents |
|---|---|---|---|---|
| Reference | `intent.reference` | `#4F6E99` steel | `#91ABD3` | architecture, specification, protocol, API, configuration, diagram |
| Guide | `intent.guide` | `#3F7D62` sage | `#86C4A6` | README, setup, how-to, testing guide |
| Decision | `intent.decision` | `#7257A6` lavender | `#B6A0E0` | ADR, decision record |
| Exploration | `intent.exploration` | `#9A6648` clay | `#D9A687` | investigation, research, idea/proposal, session notes |
| Plan | `intent.plan` | `#7E7834` khaki | `#CBC47E` | implementation plan, TODO, roadmap |
| Record | `intent.record` | `#666B73` pewter | `#A6ABB3` | changelog, meeting notes |
| Agent | `intent.agent` | `#2F7D8C` lagoon | `#7EC6D3` | AGENTS.md, CLAUDE.md, agent rules |

### 4.9 Temporal and hypothesis tokens

| Token | Light | Dark | Use |
|---|---|---|---|
| `temporal.historical` | `#86653F` sepia | `#CDA97C` | Time machine, historical state, exempt freshness |
| `temporal.now` | = accent | = accent | "Now" marker on TimeScrubber |
| `hypothesis` | `#7445CF` iris | `#B99CFF` | **Only** the `sparkles` glyph and dashed strokes of AI-derived content. Text in hypothesis containers stays label colours. |

Rejected: an Apple-Intelligence-style rainbow gradient for AI. It imitates a system feature, it is decoration, and it would make AI output feel *more* authoritative, which is the opposite of what we want.

### 4.10 Syntax highlighting (code blocks)

| Token | Light | Dark |
|---|---|---|
| `syntax.keyword` | `#AD3DA4` | `#FF7AB2` |
| `syntax.string` | `#C41A16` | `#FF8170` |
| `syntax.number` | `#1C00CF` | `#D9C97C` |
| `syntax.comment` | `#5D6C79` (4.9:1 on code bg) | `#7F8C98` (4.5:1) |
| `syntax.type` | `#0B4F79` | `#6BDFFF` |
| `syntax.function` | `#326D74` | `#67B7A4` |
| `syntax.property` | `#3F6E74` | `#A1D8D0` |
| `syntax.plain` | `reader.text` | `reader.text` |

These are close to Xcode's default theme on purpose: developers already parse it fluently. All tokens are ≥ 4.5:1 on `bg.sunken`.

---

## 5. Spacing, radius, elevation

### 5.1 Spacing (4pt grid)

| Token | pt | Typical use |
|---|---|---|
| `DS.Space.xxs` | 2 | Icon-to-badge nudge |
| `DS.Space.xs` | 4 | Glyph ↔ label in badges, tight list items |
| `DS.Space.s` | 8 | Row internal gaps, chip gaps |
| `DS.Space.m` | 12 | Card padding (compact), inspector row spacing |
| `DS.Space.l` | 16 | Card padding, section gaps in inspector |
| `DS.Space.xl` | 24 | Between dashboard groups, reader top padding |
| `DS.Space.xxl` | 32 | Page margins (macOS reader min), H2 top |
| `DS.Space.xxxl` | 48 | Empty-state vertical rhythm, page header top |

Row heights (macOS): compact 28, regular 44 (two-line), card min 112. Sidebar rows use the system size (don't override).

### 5.2 Corner radii (concentric with Tahoe windows)

Prefer `ConcentricRectangle()` / `.containerShape(…)` (verify the exact 26 API names) so nested shapes stay concentric with the window and with glass containers. Where an explicit radius is needed:

| Token | pt | Use |
|---|---|---|
| `DS.Radius.xs` | 4 | Inline code, tiny badges, heatmap cells (2) |
| `DS.Radius.s` | 6 | Glyph tiles (20×20 uses 5), evidence chips |
| `DS.Radius.m` | 10 | Code blocks, callouts, row selection, wells |
| `DS.Radius.l` | 14 | Cards (Knowledge, Finding, Decision, Idea), HealthTiles |
| `DS.Radius.xl` | 20 | Command palette, large floating panels, iOS cards |
| `DS.Radius.capsule` | ∞ | Pills, badges, TimeScrubber, floating controls |

### 5.3 Elevation (content layer only; glass brings its own)

| Token | Shadow (light) | Shadow (dark) | Use |
|---|---|---|---|
| `e0` | none, 0.5pt `separator` stroke | none, 0.5pt stroke | Default cards (flat, outlined) |
| `e1` | y1 blur3 `#000` 6% | y1 blur3 `#000` 40% | Hovered card |
| `e2` | y4 blur12 `#000` 10% | y4 blur12 `#000` 50% | Dragged item, Reduce Transparency stand-in for glass |
| `e3` | y12 blur32 `#000` 16% | same at 60% | Never in content; reserved for custom panels when glass is off |

In dark mode, cards separate by **surface lightness** (`bg.raised` above `bg.content`) more than by shadow.

---

## 6. Iconography (SF Symbols)

Rules: SF Symbols only (plus a handful of custom symbols exported from the SF Symbols app as templates). Weight matches adjacent text. Rendering mode is `.hierarchical` for sidebar and empty states and `.monochrome` in rows. `.palette` is used only for status glyphs with a coloured primary layer. Unsure names are marked **(verify)** with a fallback.

### 6.1 Sidebar (knowledge-first IA; Mara owns the final order)

| Item | Symbol |
|---|---|
| Overview | `square.grid.2x2` |
| Inbox | `tray` (`tray.full` when non-empty) |
| Systems (subsystems) | `cube` |
| Concepts | `character.book.closed` |
| Decisions | `signpost.right.and.left` |
| Ideas | `lightbulb` |
| Investigations | `flask` |
| Specifications | `ruler` |
| Plans | `list.bullet.clipboard` |
| History / Timeline | `clock.arrow.circlepath` |
| Health / Issues | `stethoscope` |
| Knowledge graph | `point.3.connected.trianglepath.dotted` |
| Documents (all) | `books.vertical` |
| Search | `magnifyingglass` |
| Agents | `terminal` |
| Branches & worktrees | `arrow.triangle.branch` |
| Quality report | `chart.bar.doc.horizontal` |
| Settings | `gearshape` |

### 6.2 Document intents

| Intent | Symbol |
|---|---|
| Architecture | `square.3.layers.3d` (verify; fallback `square.stack.3d.up`) |
| Specification | `ruler` |
| Protocol | `antenna.radiowaves.left.and.right` |
| API reference | `curlybraces.square` |
| Configuration doc | `doc.badge.gearshape` |
| Diagram source | `flowchart` (verify; fallback `point.3.connected.trianglepath.dotted`) |
| README / introduction | `book.closed` |
| Setup / installation | `wrench.and.screwdriver` |
| Developer guide / how-to | `map` |
| Testing doc | `testtube.2` |
| Decision / ADR | `signpost.right.and.left` |
| Investigation | `flask` |
| AI research | `doc.text.magnifyingglass` |
| Idea / proposal / design | `lightbulb` |
| Session notes (working memory) | `note.text` (verify; fallback `doc.plaintext`) |
| Implementation plan | `list.bullet.clipboard` |
| TODO | `checklist` |
| Roadmap | `calendar` |
| Changelog | `scroll` |
| Meeting notes | `person.2` |
| Agent instructions (AGENTS.md, CLAUDE.md) | `text.and.command.macwindow` |
| Unclassified | `doc.text` |

### 6.3 Finding types

| Finding | Symbol |
|---|---|
| Broken internal link | `link` with slash: `link.slash` doesn't reliably exist (verify); fallback is a **custom symbol** `ds.link.broken` drawn from `link` + slash |
| Broken heading anchor | `number` |
| Referenced file missing | `questionmark.folder` |
| Referenced symbol missing | `function` (with `.badge` minus overlay in our component) |
| Referenced source changed | `doc.badge.clock` (verify; fallback `clock.badge.exclamationmark` (verify) → `clock`) |
| Exact / near duplicate | `doc.on.doc` |
| Orphan (no inbound links) | `circle.dashed.inset.filled` (verify; fallback `circle.dashed`) |
| Knowledge island | `circle.hexagonpath` (verify; fallback `circle.grid.cross`) |
| Contradiction | `exclamationmark.arrow.triangle.2.circlepath` |
| Plan possibly completed | `checklist.checked` |
| Review candidate by age | `hourglass` |
| Coverage gap (undocumented subsystem) | `rectangle.dashed` |
| Agent changed code, not docs | `terminal` + badge |
| Unverified claim | `text.quote` |
| Evidence lost | `xmark.seal` |
| Previously rejected idea re-proposed | `arrow.uturn.backward.circle` |
| Renamed, inbound links stale | `arrow.left.arrow.right` |
| Investigation pile-up | `tray.full` |

### 6.4 Finding states (ideas.md §10)

| State | Symbol | Visual |
|---|---|---|
| Confirmed (deterministic or human-confirmed) | `exclamationmark.circle.fill` | solid, severity colour |
| Suspected (AI hypothesis or heuristic) | `exclamationmark.circle` | **dashed** card border, `sparkles` if AI |
| Historical information | `clock.arrow.circlepath` | sepia |
| Intentional exception | `hand.raised` | label.secondary |
| Dismissed | `eye.slash` | label.tertiary, collapsed |
| Verified correct | `checkmark.seal.fill` | validity.verified |

### 6.5 Lifecycle states (design.md §F)

| State | Symbol |
|---|---|
| Draft | `pencil.line` (verify; fallback `pencil`) |
| Active | `checkmark.circle` |
| Needs review | `eyeglasses` |
| Superseded | `arrow.turn.up.right` |
| Archived | `archivebox` |

### 6.6 Idea and decision lifecycle

| Idea state | Symbol | | Decision status | Symbol |
|---|---|---|---|---|
| Proposed | `lightbulb` | | Proposed | `pencil.and.outline` |
| Exploring | `magnifyingglass` | | Accepted | `checkmark.circle.fill` |
| Accepted → became decision | `signpost.right.and.left` | | Superseded | `arrow.turn.up.right` |
| Implemented | `hammer` | | Deprecated | `archivebox` |
| Deferred | `pause.circle` | | Rejected | `xmark.circle` |
| Rejected | `xmark.circle` | | Reasoning invalidated (assumption broke) | `exclamationmark.triangle` |
| Abandoned | `moon.zzz` | | | |
| Revisit condition met | `bell.badge` | | | |

### 6.7 Provenance and actors

| Thing | Symbol |
|---|---|
| Git commit | `circle.and.line.horizontal` (verify; fallback `smallcircle.filled.circle`) |
| Branch / worktree | `arrow.triangle.branch` / `square.split.2x1` |
| Merged | `arrow.triangle.merge` |
| Human author | `person.crop.circle` |
| Coding agent (actor) | `terminal` |
| AI hypothesis | `sparkles` (iris) |
| Evidence attachment | `paperclip` |
| Source file | `doc.plaintext` (or a language icon when known) |
| Claim | `text.quote` |
| Companion device | `iphone` / `ipad` |

### 6.8 Custom symbols (export from the SF Symbols app as template SVGs)

- `ds.health.ring.{0,25,50,75,100}` is the menu bar health glyph: a 2pt ring whose arc fills by quintile, plus `.badge` variants with a small dot for "needs attention". It is monochrome template only.
- `ds.link.broken`.
- `ds.observatory` is the brand glyph (a simplified app icon lens, see §11) for About and empty states.

---

## 7. Components

Notation: `[ ]` = container, `{token}` = design token, `⟨state⟩` = variant. All sizes are macOS unless noted; the iOS deltas are in §12.

### 7.1 Shared atoms

- **GlyphTile:** 20×20, radius 5, fill = intent family @12% (dark 18%), glyph 11pt Medium in the intent colour. Large variant 32×32, radius 8, glyph 16pt.
- **Pill / Badge:** height 18 (compact 16), horizontal padding 6, `Font.ds.badge`, capsule. Variants: `filled`, `outline` (1pt), `dashed` (1pt, dash 3/2), `text`.
- **FreshnessDot:** a 10pt glyph per §4.4. Hit area 20×20 opens the explanation popover.
- **HypothesisMark:** `sparkles` 10pt in `{hypothesis}` + "Hypothesis" (`badge`, label.secondary). Tooltip: "Generated by <model id> · prompt v<n> · <date>. Not a verified fact."
- **EvidenceChip:** height 22, radius 6, `bg.sunken`, glyph (file/commit/test/capture/human) + `captionMono` text; trailing state glyph if the evidence changed since verification (`signal.watch` dot). Click → opens at the source line.
- **FindingDot:** 8pt severity glyph used in the reader gutter.

### 7.2 DocumentRow

```
 ┌───────────────────────────────────────────────────────────────────────────────────┐ 44pt
 │ [▣]  CAN Architecture            ⌂ Canonical    △2   ◐   3w                       │
 │ 20pt docs/architecture/can.md · Reference                                         │
 └───────────────────────────────────────────────────────────────────────────────────┘
   │    │                             │             │    │   └ age: {caption} label.tertiary ("3w")
   │    │                             │             │    └ FreshnessDot (drifting)
   │    │                             │             └ highest-severity glyph + count {badge}
   │    │                             └ AuthorityBadge (only if not "current")
   │    └ title {bodyEmph} label.primary / path {captionMono} label.tertiary, middle-truncated
   └ GlyphTile (intent)
```

- Padding 8 v / 12 h. Glyph-to-text gap 10. Trailing cluster gap 10, right-aligned in fixed columns (authority 96, finding 32, freshness 20, age 28) so they line up into scannable columns.
- **States:**
  - `⟨default⟩`.
  - `⟨hover⟩` uses `bg.hover`, radius 10, inset 4.
  - `⟨selected⟩` uses the system selection (accent), with text turning white automatically via `List` selection.
  - `⟨selectedInactive⟩` uses `bg.selectionInactive`.
  - `⟨uncommitted⟩` adds a 6pt accent dot before the title plus "Modified" on hover.
  - `⟨unread inbox⟩` makes the title Semibold and adds a 6pt dot at the leading edge in label.primary.
  - `⟨superseded/archived⟩` sets the title to label.secondary.
  - `⟨other branch only⟩` adds a trailing `arrow.triangle.branch` + branch name in a text pill.
  - `⟨historical (time machine)⟩` adds a sepia leading rule (2pt).
- Compact variant (28pt): single line, path hidden, used in the inspector and popovers.
- VoiceOver: "CAN Architecture, reference document, canonical, drifting freshness 64, 2 high findings, modified 3 weeks ago, docs/architecture/can.md".

### 7.3 KnowledgeCard

```
 ┌──────────────────────────────────────────┐  ← 2pt top rule {intent.reference}, card radius 14
 │ [▣] Architecture                ◐  ✓seal │  ← GlyphTile + intent label {caption} | FreshnessDot | validity seal
 │                                          │
 │ Engine Architecture                      │  ← {cardTitleSerif} New York 15 Semibold, 2 lines max
 │ How the engine controller, gateway and   │  ← summary {callout} label.secondary, 3 lines max
 │ trim service communicate over CAN.  ✦    │  ← ✦ = HypothesisMark if the summary is AI-written
 │                                          │
 │ ⌂ Canonical  · Supersedes 1 · ↔ 1 conflict│  ← authority + relationship pills
 │ ─────────────────────────────────────────│  ← hairline
 │ 12 refs · 8 src · modified 3w · ⌥ main   │  ← {caption} label.tertiary
 └──────────────────────────────────────────┘
   width: adaptive grid, min 240 max 320; padding 16; gap 12
```

- States: `⟨hover⟩` raises e0→e1 and shows a "Quick Look" `eye` button top-right (borderless); `⟨selected⟩` adds a 2pt accent ring at an outer offset of 2; `⟨stale⟩` keeps the card calm (only the dot changes, no coloured border); `⟨hypothesis-only classification⟩` makes the intent label dashed-outlined.
- Click → reader. Space → Quick Look preview. Drag → can be dropped into a Subsystem page "pin".

### 7.4 FreshnessIndicator (ring + explanation popover)

**Ring anatomy** (sizes: S 16, M 28, L 56):

```
     ╭───╮         track: 2pt (S), 3pt (M), 5pt (L), label.quaternary @ 40%
   ╭─  64 ─╮       arc: freshness colour, round caps, starts at 12 o'clock clockwise, length = score/100
   │  ◐    │       centre (M, L only): score in {metric} (L) / {badge} (M); S shows nothing
   ╰─╮   ╭─╯       verification: 9pt seal at 4–5 o'clock, overlapping the ring by 50%, with 1.5pt bg-coloured halo
     ╰───╯         Unknown: dashed track, no arc, centre "—"
```

**Explanation popover** (opens on click or ⌘I on a focused ring; width 340):

```
 ┌────────────────────────────────────────────┐
 │  (64)  Drifting                            │ ← L ring + {title2}
 │        Freshness measures how much the     │ ← {callout} label.secondary, one fixed sentence
 │        implementation moved since this     │
 │        doc was last verified or written.   │
 │ ───────────────────────────────────────────│
 │  Age        modified 3 weeks ago           │ ← the three concepts, always in this order,
 │  Freshness  64 · drifting                  │   always separate (principle 4)
 │  Validity   ✓ verified a83f21d · 13 Nov    │
 │ ───────────────────────────────────────────│
 │  Why 64                                    │ ← {title3}
 │  −18  8 referenced files changed      ▸    │ ← each signal is a row: weight, fact, disclosure
 │  −12  2 references missing            ▸    │   facts are deterministic → solid
 │   −6  related doc changed (TRIM.md)   ▸    │
 │   ✦ −0  model suspects outdated section ▸  │ ← AI signals listed, dashed, but weight shown
 │ ───────────────────────────────────────────│   as 0 unless the user enables AI scoring
 │  [Mark as historical]   [Verify… ⏎]        │ ← secondary glass / prominent
 └────────────────────────────────────────────┘
```

Each disclosure expands into EvidenceChips. The score is always **explained by its contributions summing visibly** (100 − 18 − 12 − 6 = 64). No unexplained numbers.

### 7.5 FindingCard (with evidence)

```
 ┌─▌─────────────────────────────────────────────────────────────┐
 │ ▌ △ High · Referenced symbol missing           Confirmed  ⋯   │ ← severity glyph+label {caption semibold}; state pill; menu
 │ ▌                                                             │
 │ ▌ Document references parse_packet_v1(), which was removed    │ ← {body} label.primary; code in inline-code style
 │ ▌ in 4c19e02. The implementation now uses parse_packet_v2().  │
 │ ▌                                                             │
 │ ▌ Evidence                                                    │ ← {title3}
 │ ▌ [⌘ SMARTCRAFT.md:142]  [◎ 4c19e02]  [⟨/⟩ parser.c:88]       │ ← EvidenceChips
 │ ▌ ┌─────────────────────────────────────────────────────────┐ │
 │ ▌ │ 142  Call `parse_packet_v1()` for each frame…           │ │ ← snippet well {bg.sunken} {codeUI}, 3 lines,
 │ ▌ └─────────────────────────────────────────────────────────┘ │   the cited span highlighted with severity @15%
 │ ▌                                                             │
 │ ▌ [Open in reader]  [Intentional…]  [Dismiss]   detected 2h   │ ← borderless buttons; {caption} tertiary
 └─▌─────────────────────────────────────────────────────────────┘
   ▌ = 3pt leading bar in severity colour. Card radius 14, padding 16, e0.
```

- `⟨suspected / AI⟩`: the border becomes **1pt dashed `hypothesis`**, the leading bar becomes dashed, a HypothesisMark is added to the header, and the description starts with "Possibly". The evidence section is mandatory; AI findings with zero evidence chips are not rendered (the engine must not emit them).
- `⟨intentional exception⟩` / `⟨historical⟩`: collapses to one line with the state glyph, label.secondary, and an "Undo" affordance.
- `⟨dismissed⟩`: hidden by default; a "Show 3 dismissed" footer row.
- `⟨verified correct⟩`: seal glyph, collapses.
- Annotating actions write to the local annotation store. The copy says so: "Saved on this Mac, the repository is unchanged."

### 7.6 ClaimHighlight (in the reader)

Default reading has **no highlights**, so text stays pristine. Claims show only as gutter markers:

| Claim state | Gutter marker (8pt, in 28pt gutter, aligned to first line of the sentence) | With **Claims lens** on (toolbar toggle, ⌘⇧K) |
|---|---|---|
| Supported, evidence unchanged | `●` signal.ok | span underline 1.5pt solid signal.ok + 6% tint |
| Evidence changed since verification | `◐` signal.watch | underline solid watch + 8% tint |
| Contradicted by evidence | `○` with tick (stale-style) signal.act | underline solid act + 10% tint |
| Unsupported (no evidence found) | `◌` dashed label.tertiary | underline dashed label.tertiary |
| AI-extracted claim, not yet checked | `✦` 7pt iris | underline **dashed** iris, no tint |

- Underline offset 3pt, with a thickness that never obscures descenders (`underlineStyle` with pattern for dashed). The tint is a background behind the span with 2pt horizontal outset and radius 3.
- Hover → popover (width 360): the claim quoted in New York italic, the state with its glyph, the EvidenceChips, "last verified a83f21d", and actions [Show evidence] [Mark verified] (Mac only).
- Multiple claims in one sentence: markers stack horizontally, max 3, then "+n".
- VoiceOver: each claim span is an accessibility element with a custom rotor "Claims" (`accessibilityRotor`): "Claim: Trim position broadcasts at 10 hertz. Evidence changed since verification. 3 evidence items."

### 7.7 TimelineEvent

```
  13 Nov ───────────────────────────────────────────────────────    ← day header {title3}, sticky
     ●─┬─ 14:02  CAN_PROTOCOL.md  3 sections changed          ⌘     ← row 36pt: time {caption mono-digits}
       │         ~ Framing  ~ Error handling  + Timeouts             ← section chips: + added (ok), ~ changed (watch), − removed (act) glyph-prefixed text, not colour-only
     ◆─┼─ 13:40  Decision registered: "Use event subscriptions"     ← decision events = diamond node {intent.decision}
       │         by Claude Code · session 7f2 ⌘                      ← actor glyph terminal/person
     ●─┴─ 11:15  SMARTCRAFT.md created                    [Inbox]
```

- Spine: 1.5pt `separator.strong` vertical line at x=24. Node shapes by event kind: doc change ● (6pt), creation ⊕ (`plus.circle.fill`), deletion ⊖ (`minus.circle`), rename ⇄, decision ◆, verification ✓seal, agent session (a bracket spanning its rows, 2pt `intent.agent` @40% on the spine).
- Agent session grouping: rows inside a session are indented 12pt under an AgentSessionCard header (collapsed by default if > 5 rows).
- Uncommitted changes appear at the top as a group "Working tree" with a dashed spine (not yet history).

### 7.8 TimeScrubber (the time machine control)

Floating at the bottom centre of the content area, 24pt above the bottom edge. Glass capsule, width = min(720, content − 96), height 44.

```
   ╭───────────────────────────────────────────────────────────────────────────────╮
   │ ◀  ▁▂▁▃▅▂▁▁▂▇▃▁▁▂▁▁▃▂▁▁▁▂▄▂▁▁▂▃▁▁▁▁▂▅▃▂▁│▁▂▁▁▃   ▶   12 Feb 2026 · a83f21d   │
   │    ◆      ◆             ◆   ▾v1.2       ◆  ┃         ◆                 [Now] │
   ╰───────────────────────────────────────────────────────────────────────────────╯
     │   │       │                  │              │                          └ morphs (glassEffectID) from the date label
     │   │       │                  │              └ playhead 2pt label.primary, 20pt tall, draggable
     │   │       │                  └ tags/releases ▾ in label.secondary
     │   │       └ decision markers ◆ {intent.decision}
     │   └ doc-activity histogram (1pt bars, label.tertiary; agent-authored share in intent.agent)
     └ step to previous/next doc event (⌥←/⌥→)
```

- Entering the past: the reader paper crossfades to `bg.readerArchival` (0.35s), a sepia-tinted glass banner appears under the toolbar ("Viewing the repository as of 12 Feb 2026 · a83f21d · ⎋ to return"), and every FreshnessRing is replaced by "as of" values computed at that commit.
- Snapping: the playhead snaps to commits that touched docs (haptic `NSHapticFeedbackManager` alignment feedback on Force Touch trackpads), and holding ⌥ disables snapping.
- Keyboard: ⌥←/⌥→ to step events, ⌘↑ for Now, ⎋ to exit.

### 7.9 GraphNode and GraphEdge

**Nodes (shape = kind, fill = intent, ring = freshness):**

| Kind | Shape | Size | Fill | Stroke |
|---|---|---|---|---|
| Document | rounded square r=4 | 12–22 (scaled by inbound refs, √) | intent family | 2pt freshness ring outside |
| Source file | circle | 8–14 | `bg.raised` | 1pt label.tertiary |
| Symbol | small circle | 6 | label.tertiary | none |
| Decision | diamond | 14 | intent.decision | 1.5pt |
| Idea | diamond outline | 12 | none | 1.5pt dashed intent.exploration |
| Concept | hexagon | 14 | `bg.raised` | 1.5pt label.secondary |
| Commit | 4pt dot on time axis (timeline layout only) | 4 | label.tertiary | — |
| Subsystem | convex hull behind its members | — | intent.reference @6% | 1pt @20%, label at hull centroid in New York 13 |
| Canonical doc | + `building.columns.fill` 8pt badge top-right | | | |

Labels: SF Pro 11 Medium, label.primary, a halo of `bg.content` 2pt, shown at zoom ≥ 0.8 or for hovered, selected and 1-hop neighbours (LOD).

**Edges (line style = confidence; marker = relationship type):**

| Confidence | Style | Opacity |
|---|---|---|
| Direct (explicit link/reference) | **solid** 1.5pt | 70% |
| Structural (same subsystem, path or symbol overlap) | **dashed** 1pt (dash 5/3) | 50% |
| Semantic (AI-inferred) | **dotted** 1pt (dash 1/3, round caps) in `hypothesis` | 40%; hidden by default (toggle "Show AI relationships") |

| Relationship | End marker |
|---|---|
| REFERENCES / DOCUMENTS | small filled arrow |
| IMPLEMENTS | open arrow |
| SUPERSEDES | arrow + double bar ⊣⊣ near source, target end hollow |
| DEPENDS_ON | open circle at source |
| CONTRADICTS | no arrow; midpoint ⨯ glyph, stroke `signal.act` (the only coloured edge) |
| DERIVED_FROM | dotted + small diamond at source |
| VERIFIED_AGAINST | 7pt seal glyph at target in validity.verified |

Selection: selected node gets a 2pt accent halo; non-neighbours fade to 15% over 0.2s; neighbour edges go to 100% opacity.

### 7.10 HealthTile / Metric

```
 ┌──────────────────────────┐   radius 14, padding 16, bg.raised, e0; min 168×104
 │ Potentially stale     ▸  │   ← {caption} label.secondary + disclosure
 │ 7                        │   ← {metric} label.primary (never coloured)
 │ ▁▂▂▃▅▄▆▇  +3 this week   │   ← sparkline 64×16 + delta {caption}: "+3" with ▲ glyph; colour = signal per meaning
 └──────────────────────────┘
```

- The value is never coloured. Only a 6pt status glyph to the left of the title uses the signal colour when a threshold is crossed. Deltas show direction glyph (▲▼) plus sign, and colour by *meaning* (more stale docs = act; more verified docs = ok), never by direction.
- Click → filtered list. AI-derived metrics carry a HypothesisMark and a **hatched** sparkline area.

### 7.11 InspectorSection

- Header row 28pt: chevron disclosure (system `DisclosureGroup`), `{title3}`, trailing count `{caption}` tertiary, optional trailing accessory button (borderless, 13pt).
- Content inset 12 leading. Rows use key/value layout: key `{caption}` label.tertiary in a 92pt column, value `{callout}` label.primary.
- Sections, in a fixed order for documents: **Freshness** (M ring + three-concept grid) · **Authority** · **Claims** (count by state as a segmented 4pt bar) · **Findings** · **References** (in/out) · **Implementation** (source files) · **History** (last 5 events + "Open timeline") · **Provenance** (creator, agent, commit, informed-by) · **Branches** · **AI analysis** (summary, classification, all hypothesis-marked, with "Re-analyse").
- Spacing between sections 16, separated by a hairline inset 12.

### 7.12 AuthorityBadge

Pill (§7.1) using §4.7. Sizes: compact 16pt (rows), regular 20pt (headers, glyph 11pt), large 24pt (page headers, glyph 13pt, Medium text). The badge shows the state; a hover popover shows **why** (e.g. "Canonical: declared in frontmatter `status: canonical`" vs "Canonical ✦ inferred: most-linked architecture doc, newest, supersedes 2", where the inferred case uses the dashed variant). **Inferred authority is always dashed**, even when canonical.

### 7.13 InboxItem

```
 ●  [▣] TRIM_CONTROLLER_INVESTIGATION.md        New · 12m · by Claude Code ⌘
       Looks like a temporary investigation ✦                                 ← suggestion line, hypothesis grammar
       ◐ 68% overlap with TRIM_ARCHITECTURE.md                                ← deterministic signal, solid
       [Accept classification]  [Link to Engine Trim]  [Mark temporary]   ⋯   ← max 3 visible actions, borderless
```

- Row 64–88pt, unread dot 6pt label.primary. Swipe (trackpad) right = Done, left = Snooze (system `swipeActions`). Done items animate out with a height collapse (0.25s smooth); with Reduce Motion they fade.
- Grouped by day; "Agent session" groups collapse into one AgentSessionCard.

### 7.14 AgentSessionCard

```
 ┌───────────────────────────────────────────────────────────────┐
 │ ⌘ Claude Code · session 7f2a · 13 Nov 10:12–11:40 (1h28m)     │ ← terminal glyph in intent.agent; {title2}
 │ branch feature/trim-events  ·  worktree ~/wt/trim             │ ← {captionMono}
 │ ┌──────────┬──────────┬──────────┬──────────────────────────┐ │
 │ │ +3 docs  │ ~2 docs  │ −1 doc   │ 14 source files          │ │ ← stat cells, glyph-prefixed
 │ └──────────┴──────────┴──────────┴──────────────────────────┘ │
 │ △ IMPLEMENTATION_PLAN.md not updated; 8 related files changed │ ← FindingCard compact
 │ ◆ 1 decision registered · 0 contract calls unverified          │ ← doc-contract summary (propose/register/verify)
 │ [Review changes]                                 Semantic diff ▸│
 └───────────────────────────────────────────────────────────────┘
```

- `⟨live⟩` (session in progress): a 2pt top rule in intent.agent and a static "In progress" pill. **No spinner, no pulsing**; counts update in place with a numeric-text content transition.

### 7.15 CommandPalette

- ⌘K. A centred glass panel 640×(≤ 480), radius 20, positioned 18% from the window top. The search field is 22pt SF Pro Regular with no border, placeholder "Search documents, systems, decisions, or ask…".
- Result rows 40pt: GlyphTile, title `{bodyEmph}`, kind + path `{caption}` tertiary, trailing shortcut hint. Selection = accent capsule fill at 18% (not full accent; this is glass), radius 10.
- Sections: Top hit · Documents · Systems · Decisions · Commands · "Ask" (natural-language; rendered with the hypothesis grammar and an explicit "Answers cite sources" line).
- Prefix filters: `>` commands, `#` tags, `@` agents, `:` symbols. Prefixes appear as tokens (system `searchable` tokens on iOS; custom on Mac).
- Reduce Transparency → solid `bg.raised` + e3.

### 7.16 EmptyState

- A 48pt hierarchical SF Symbol in label.tertiary, then a title in New York 20 Semibold, a 1–2 line explanation `{body}` label.secondary at max width 360, and at most one button.
- Copy is factual and kind: "No stale documents. Every tracked reference matches the code." Never celebratory confetti.
- First-run (no repo): the `ds.observatory` brand glyph at 64pt and "Open a repository" (prominent) + "Understand this repository" explanation.
- Empty because the AI is unavailable: "Apple Intelligence isn't available on this Mac. Everything else works; summaries will appear when it is." There is no error styling, because a missing AI is not an error.

### 7.17 SubsystemHeader / SubsystemPage

**SubsystemHeader** (top of a knowledge-first System page, full content width, no glass, on `bg.content`):

```
 [cube 32 tile]  Engine Trim                                        (L ring 56)
                 ⌂ Implemented · Subsystem                           Coverage ▮▮▮▮▯ Good
                 12 documents · 8 source files · 3 decisions         Conflicts  1  △
                 Controls engine trim positioning and exposes trim state
                 to the helm interface.  ✦ summary from 4 documents
```

- Title in `Font.ds.pageTitle` (New York 28 Semibold). The status pill (Implemented / Partially implemented / Planned / Removed) is a regular-size pill; "Implemented" is derived from the source files existing (solid), while "Planned" is derived from plan docs (dashed).
- Overview text in `{body}` 15/22 label.secondary, max 560pt, with the HypothesisMark when AI-synthesised plus a "from n documents" link that lists sources.

**SubsystemPage body** is a two-column grid at ≥ 1000pt content width (main 2fr | rail 1fr), and single column below that:

- Main: **Knowledge** (KnowledgeCards grouped by intent family, 2-up) · **Important decisions** (DecisionCards, compact) · **Outstanding questions** (list rows with `questionmark.circle`, origin chip) · **Ideas** (IdeaCards, collapsed to deferred/revisit-ready) · **Recent changes** (TimelineEvents, last 10).
- Rail: **Health** (coverage, freshness, conflicts as HealthTiles in a 1-col stack) · **Memory capsule** (what an agent receives: token estimate, "Copy as context", last generated) · **Source files** (compact rows) · **Owners & agents**.

### 7.18 DecisionCard

```
 ┌─▌────────────────────────────────────────────────────────────────┐
 │ ▌ ◆ Accepted · ADR-004 · 3 Mar 2026                          ⋯   │  ← status glyph+label, id, decided date
 │ ▌ Use SmartCraft trim position messages                          │  ← {cardTitleSerif}
 │ ▌ Context: Gateway latency made polled positions unreliable.     │  ← {callout} label.secondary, 2 lines
 │ ▌                                                                │
 │ ▌ Alternatives considered                                        │  ← {title3}
 │ ▌   ✕ Poll gateway every 100ms       rejected: bus load          │  ← xmark.circle label.tertiary; reason {caption}
 │ ▌   ✕ Hybrid poll + subscribe        rejected: complexity        │
 │ ▌   ✓ SmartCraft position messages   chosen                      │  ← checkmark.circle.fill accent
 │ ▌                                                                │
 │ ▌ Assumptions  ● still holds (2)  ◐ changed (1) ▸                │  ← assumption validity, fill-shape encoding
 │ ▌ [ADR-004.md:1] [◎ 9e1c2a7] [⟨/⟩ trim_rx.cpp]   Supersedes ADR-002│
 └─▌────────────────────────────────────────────────────────────────┘
   ▌ 3pt leading bar intent.decision (accepted), label.tertiary (rejected/deprecated), dashed (proposed)
```

- `⟨reasoning invalidated⟩`: the assumption row with ◐/○ promotes to a header warning "An assumption behind this decision may no longer hold", with signal.watch triangle.
- `⟨inferred decision⟩` (mined from commits or comments by AI): the card is dashed with a HypothesisMark, and the title is prefixed "Possible decision:".
- Decision Explorer uses a compact variant (single line + status + date) in a sortable table.

### 7.19 IdeaCard

```
 ┌──────────────────────────────────────────────────────────┐  dashed 1pt border (ideas are unrealised beliefs)
 │ ⏸ Deferred · since 2 Oct 2026                        ⋯   │
 │ Replace polling with CAN event subscriptions             │  {cardTitleSerif}
 │ Reasoning: Reduce unnecessary bus traffic.               │
 │ Alternatives: periodic polling · subscriptions · hybrid  │  chips
 │ ┌──────────────────────────────────────────────────────┐ │
 │ │ ⏰ Revisit when: hardware captures demonstrate        │ │  ← revisit-condition well bg.sunken, radius 10
 │ │    subscription support.     Status: not met ◌       │ │     condition status: ◌ not met / ✦ possibly met / ● met
 │ └──────────────────────────────────────────────────────┘ │
 │ From CAN_ARCHITECTURE_INVESTIGATION.md · can_monitor.cpp │  EvidenceChips
 └──────────────────────────────────────────────────────────┘
```

- Lifecycle strip (in the detail view): a horizontal 6-step track Proposed → Exploring → Deferred / Rejected / Abandoned / Accepted → Implemented, with the current node filled and past nodes as small dots.
- `⟨revisit condition met⟩`: the border becomes solid, a `bell.badge` glyph appears, and the card floats to the top of the Ideas list. That is the only state change that reorders.
- `⟨rejected and re-proposed⟩` (agent warning): shown in the Inbox and AgentSessionCard as a FindingCard linking to this IdeaCard.

### 7.20 SemanticChangeReport

```
 ENGINE_ARCHITECTURE.md · a83f21d → 4c19e02 · 12 concept changes    ✦ Hypothesis · on-device
 ┌─────────────────────────────────────────────────────────────────────────────────────┐
 │ ⊕ Added    New subsystem                                                     ▸      │
 │            The engine now has an independent telemetry processing service.          │
 │ ⟳ Changed  Communication model                                               ▸      │
 │            was: polling   →   now: event-driven                                     │  ← "was/now" two-column, was in label.tertiary
 │ ⊖ Removed  Deprecated component                                              ▸      │
 │            Legacy telemetry gateway removed from the architecture.                  │
 └─────────────────────────────────────────────────────────────────────────────────────┘
   [Show line diff]    Sections touched: 6 of 14 (deterministic)    Lines +312 −488
```

- Row: leading 18pt glyph column (`plus.circle` ok / `arrow.triangle.2.circlepath` watch / `minus.circle` act), kind label `{caption semibold}` in **label colour** (the glyph carries the colour), concept title `{bodyEmph}`, description `{callout}`. Disclosure ▸ expands into the exact line-diff hunks that justify the row (evidence).
- Header split: the deterministic facts (sections touched, line counts) are solid; the concept rows are AI interpretations, so the whole list sits in a container with a dashed iris border and a HypothesisMark.

### 7.21 QualityScorecard

Seven horizontal **bullet bars**, not a radar chart (rejected: radar charts encode by area, distort comparisons and are unreadable to VoiceOver).

```
 Documentation quality · Telltale · 13 Nov 2026                     compared with 30 days ago
  Discoverability   ███████████████████░░░░░░  76   │ ▲4    ▸
  Coverage          ███████████░░░░░░░░░░░░░░  44   │ ▼2    ▸   ← bar fill label.secondary; track bg.sunken
  Consistency       ████████████████████░░░░░  81  ┃│ —     ▸   ← ┃ tick = value 30 days ago (label.primary 2pt)
  Traceability      ██████████░░░░░░░░░░░░░░░  39   │ ▲9    ▸
  Completeness  ✦   ▨▨▨▨▨▨▨▨▨▨▨▨▨▨░░░░░░░░░░░  58   │ ▲1    ▸   ← AI-estimated metric = hatched fill + HypothesisMark
  Maintainability   █████████████████░░░░░░░░  69   │ —     ▸
  Authority         ██████████████░░░░░░░░░░░  55   │ ▲6    ▸
```

- Bars are monochrome (label.secondary), because a quality score is not an alarm. Threshold bands (poor < 40, fair 40–70, good > 70) show as subtle track segments (bg.sunken at 3 lightness steps).
- Each ▸ opens "How this is measured" with its formula and contributing items. There is **no overall letter grade**.
- Export: "Export report…" produces a PDF/Markdown handover using the same typography (print stylesheet: New York body 11pt, SF Mono 9pt).

### 7.22 MenuBarHealthPopover

Menu bar item: the custom template symbol `ds.health.ring.{bucket}` (monochrome per HIG). It gains a `.badge` dot variant only when there's a new Critical/High finding. No colour, no numbers in the menu bar by default (an option shows "87").

```
 ╭───────────────────────────────────────────╮  MenuBarExtra .window, width 320
 │ Telltale                     ⌥ main  ⌄   │ ← repo switcher (Menu)
 │ ┌───────────────────────────────────────┐ │
 │ │   (87)   Healthy                      │ │ ← L ring (health), {title2}; solid well bg.raised r14
 │ │          4 changes awaiting review    │ │
 │ └───────────────────────────────────────┘ │
 │  148 indexed    0 broken refs    7 stale  │ ← 3 metric cells {metric} 17pt variant + {caption}
 │ ───────────────────────────────────────── │
 │  △ ENGINE_ARCH.md references deleted code │ ← top 3 findings, compact
 │  ⌘ Claude Code created 3 overlapping docs │
 │  ◆ Decision ADR-007 registered            │
 │ ───────────────────────────────────────── │
 │  Last indexed 2 min ago · Watching        │ ← {caption} tertiary; "Paused" if paused
 │  [Open Observatory]        [Daily summary]│
 ╰───────────────────────────────────────────╯
```

- The health "score" is shown only with its label and its ring. Clicking the ring opens the main app's Overview at the score breakdown, so the score is always explainable within one click.

---

## 8. Data visualisation language

Shared rules: all charts use **Swift Charts** where it fits (heatmap via `RectangleMark`, sparklines via `LineMark` + `AreaMark`, scorecard via `BarMark`), and a SwiftUI `Canvas` for the graph. There are no 3D, no gradients-as-data and no dual axes. Axis labels use `{caption}` label.tertiary and gridlines use `separator` at 50%. Every chart provides `accessibilityChartDescriptor` (AXChartDescriptor), so VoiceOver users get Audio Graphs.

### 8.1 Activity heatmap

- Weeks × weekdays grid (GitHub-style, but documentation events only). Cell 11×11, gap 3, radius 2.
- **Single-hue sequential** ramp on accent-independent **steel** (`intent.reference`), 5 steps: 0 = empty cell with 1pt `separator` outline (no fill), then 20%, 40%, 65% and 100% opacity of steel. Quantised by the repo's own quantiles, so a quiet repo still shows structure.
- Agent overlay (toggle "Show agent share"): cells where > 50% of events came from agent sessions get a 3pt centred dot in `bg.content`. The overlay is shape-based, not a second hue.
- Hover: a tooltip with the date, counts by kind (created/changed/deleted) and the actor split. Click → filters the Timeline.

### 8.2 Sparklines

- 64×16 (tile) or 48×12 (row). Line 1.5pt label.secondary with round joins, area fill of the same colour at 10%, and the last point as a 3pt dot in label.primary. No axes. The baseline is the series minimum unless the series includes 0.
- AI-derived series use a hatched area (45° lines, 1pt, 3pt pitch) instead of a solid fill.

### 8.3 Coverage map

- **Treemap of subsystems**: area = source size (lines of code, √-compressed), fill = documentation coverage as a single-hue sequential steel ramp (dark = well documented).
- **Zero coverage = diagonal hatch** (`signal.act` @35% hatch lines on `bg.sunken`), so "undocumented" reads as a texture as well as a colour.
- Corner glyph in each cell: the FreshnessDot of the subsystem's docs. Label: New York 13 Semibold (subsystem names are knowledge objects), with count `{caption}`.
- Rejected: colouring the treemap by freshness *and* coverage at once. Two variables in one fill is unreadable.

### 8.4 Knowledge graph rendering

- **Layout:** force-directed with subsystem clustering. Members of a subsystem get an extra attraction to their cluster centroid, and convex hulls are drawn behind them. The layout is **computed on the Mac and persisted** (node x/y in the index). The iPhone/iPad renders the same coordinates, so spatial memory transfers across devices and the companion never runs a simulation.
- **Stability:** incremental updates pin existing nodes and place new nodes near their neighbours. The simulation cools in ≤ 1.2s and then freezes. **The graph never wobbles at rest.**
- **Alternative layouts** (segmented control in the floating graph cluster): *Clusters* (default), *Radial* (selected node at centre, rings = hops 1–3), *Timeline* (x = first commit date, y = subsystem lanes; supersession chains read left to right).
- **Islands:** disconnected components are laid out on the periphery and labelled "Island · n documents" in label.tertiary italic. A Knowledge-island finding links straight to this view.
- **Density control:** above 400 visible nodes, symbols and source files collapse into their files and subsystems, and "Expand" works per cluster.
- Edge encodings: §7.9. Canvas background is `bg.content` (solid), with floating glass controls over it.

---

## 9. Motion

### 9.1 Tokens

| Token | Definition | Use |
|---|---|---|
| `DS.Motion.instant` | `.linear(duration: 0.1)` | Hover backgrounds, press states |
| `DS.Motion.quick` | `.snappy(duration: 0.2)` | Selection changes, pills, toggles, popover content swaps |
| `DS.Motion.standard` | `.smooth(duration: 0.3)` | Inspector sections expand/collapse, inbox item removal, card reflow |
| `DS.Motion.gentle` | `.smooth(duration: 0.45)` | Time-machine paper crossfade, entering focus/graph modes |
| `DS.Motion.glassMorph` | system default for `glassEffectID` transitions (don't override) | Floating glass merges/splits |
| `DS.Motion.ringFill` | `.easeOut(duration: 0.6)` | FreshnessRing arc on **first appearance only** |
| `DS.Motion.graphSettle` | simulation cooling ≤ 1.2s | Graph layout |

There is no `.bouncy` anywhere. Bounce implies playfulness; this is an instrument.

### 9.2 What animates

- Selection highlights, disclosure chevrons, inspector reveal (system), sheet and popover presentation (system).
- Glass morphs in floating clusters (e.g. the scrubber date label → "Return to Now"; graph filter chips merging).
- Numbers that change while visible use `.contentTransition(.numericText())`, which is a gentle digit roll and *not* a count-up from zero.
- Inbox item done/snooze (height collapse + fade), and new inbox items (insert with fade + 8pt offset).
- Time-machine entry/exit (paper colour crossfade, banner slide from under the toolbar).
- Graph: neighbourhood fade on selection, and zoom-to-fit (0.3s).

### 9.3 What must never animate

- **The reading surface during background work.** Re-indexing, new findings or AI completions never shift scroll position, reflow paragraphs or flash highlights. New gutter markers appear with a 0.15s fade only if the paragraph is off-screen; if it is on-screen, they appear at the next scroll stop.
- Scores on first render (no count-up), status colour changes (crossfade only, no flash), and menu bar icon (no animation at all).
- No looping animations of any kind: no spinners for background indexing (use a static "Indexing 412/2,300" caption with a determinate thin `ProgressView` in the sidebar footer), no pulsing badges and no shimmer skeletons longer than 300ms (show cached data instead).
- `SymbolEffect`s are allowed only as one-shot confirmation (`.bounce` is banned; use `.symbolEffect(.replace)` for state swaps, e.g. seal appearing after Verify).

### 9.4 Reduce Motion

Read `@Environment(\.accessibilityReduceMotion)`. When it is on:

- All `quick/standard/gentle` motions become `.easeInOut(duration: 0.15)` opacity crossfades, with no offsets, scales or height animations.
- Graph: the layout jumps to the final positions, and zoom-to-fit is instant.
- The FreshnessRing draws its arc at its final value immediately.
- TimeScrubber: there is no momentum after a drag release, and the playhead lands where it was released.
- Glass morphs fall back to crossfades (the system handles most of this; verify for custom `glassEffectID` transitions).

---

## 10. Accessibility

### 10.1 Contrast targets (all verified numerically for the values in §4)

| Content | Target | Status |
|---|---|---|
| Reader body text | **≥ 7:1** (AAA) | reader.text 15.1:1 light / 13.6:1 dark |
| UI text (primary/secondary) | ≥ 4.5:1 | ≥ 6.5:1 everywhere |
| Tertiary meta text (timestamps, paths) | ≥ 4.5:1 | 4.5–5.2:1. **Never place tertiary text on `bg.readerArchival` below 11pt.** |
| Status glyphs, strokes, rings, graph edges that carry meaning | ≥ 3:1 (non-text) | all signal tokens ≥ 3.98:1 light, ≥ 4.4:1 dark |
| Syntax tokens | ≥ 4.5:1 on `bg.sunken` | lowest: comment 4.5:1 dark |
| Focus ring | system | system |

### 10.2 VoiceOver for visual-only encodings

Every visual-only encoding has an `accessibilityLabel` that states the state, the number and the reason:

| Encoding | Spoken label (example) |
|---|---|
| FreshnessRing | "Freshness drifting, 64 of 100. 8 referenced files changed. Verified at a83f21d on 13 November." |
| FreshnessDot in row | folded into the row label (§7.2) |
| Severity glyph | "High severity" (+ finding title) |
| AuthorityBadge dashed/solid | "Canonical, inferred by the app" vs "Canonical, declared in frontmatter" |
| HypothesisMark | "AI hypothesis, generated on-device by <model>, not verified" |
| Graph | The canvas exposes an `accessibilityRepresentation`: an outline list grouped by subsystem with "connects to…" children, plus a custom rotor per node kind. |
| Heatmap / sparkline / scorecard | `accessibilityChartDescriptor` + summary label ("Documentation activity, last 26 weeks, peak 41 events in week of 3 November") |
| Claim gutter markers | Claims rotor (§7.6) |
| Change bars in time machine | "Section changed since a83f21d" on the heading element |

`accessibilityDifferentiateWithoutColor`: our encodings are already shape-based, and in addition every compact status glyph gains its text label (e.g. "Stale" next to the dot) in rows when this setting is on.

### 10.3 Keyboard and focus (macOS)

- Full keyboard navigation: every interactive element is reachable with Tab when "Keyboard navigation" is on, and with arrow keys inside lists, grids and the graph (arrows move to the nearest neighbour in that direction; ⏎ opens; Space Quick Looks).
- Use the **system focus ring** (`.focusable()` + default focus effect). For custom cards, use `.focusEffectDisabled()` plus our own 3pt accent ring at 2pt outset following `DS.Radius.l + 2`, because the system ring doesn't follow custom concentric shapes well (verify on 26).
- Shortcut map published in the Help menu; the CommandPalette (⌘K) can run every command.

### 10.4 Dynamic Type (iOS/iPadOS) and text size (macOS)

- iOS: every font token maps to a text style (`relativeTo:`). Layouts are tested from xSmall to AX5. Above AX2, rows switch to vertical stacks (`ViewThatFits` / `dynamicTypeSize` checks) and trailing status clusters move under the title with text labels.
- macOS: the reader honours its own size control (13–21pt). UI follows the system and respects the macOS Accessibility "Text size" preference where SwiftUI applies it (verify behaviour on 26).

---

## 11. App icon

### 11.1 Concept: "Strata & Lens"

The repository is shown as **geological strata of knowledge** (layers of history), and the app as the **lens** that reveals what's true inside them.

**Illustrator brief:**

- **Canvas:** the standard Tahoe/iOS 26 rounded-square icon grid (system-masked; don't draw the outer shape yourself).
- **Background:** a deep, quiet gradient from ink navy `#141A2E` (top-left) to indigo-ink `#232A55` (bottom-right), with no texture.
- **Strata:** three horizontal, gently curved bands crossing the lower two-thirds, like sheets of paper seen edge-on or sediment layers:
  - The bottom band is warm sepia `#B08A5A`, representing history.
  - The middle band is steel `#5E7FB0`, representing reference knowledge.
  - The top band is paper white `#F4F1EA`, representing current knowledge.
  - Each band is 9% of the icon height, with gaps of 3% between bands. The curvature is subtle (a sag of 2% of icon width), and the bands are offset slightly to the right as they go up.
- **Lens:** a circular loupe ring, centred at 58% x / 44% y, outer diameter 54% of icon width and ring thickness 6%. Rendered as a Liquid Glass layer, it magnifies the strata behind it, so inside the lens the bands appear **slightly larger and sharper**.
- **Constellation inside the lens:** three small nodes (3.5% diameter each) joined by two hairline edges, sitting on the white band. Two nodes are white. One is **brass `#E3B341`**, the "canonical" source of truth, and it is the single point of colour heat in the icon.
- **No text, no letters, no Markdown "M↓" glyph** (it ages badly and says "file format", not "knowledge").

### 11.2 Icon Composer layering

Icon Composer ships with Xcode 26 and produces a single `.icon` file for macOS, iOS and iPadOS. Layers render bottom-to-top as listed. Keep to **≤ 4 groups**.

| Group (bottom → top) | Layers | Glass | Notes |
|---|---|---|---|
| Background | gradient fill (defined in Icon Composer as a fill, not an image) | n/a | Gradient defined natively so the Dark/Tinted variants can be adjusted |
| 1 · Strata | 3 band layers (SVG) | **Off or minimal** (opt out of glass per layer, verify the per-layer toggle) | They're the "subject"; flat, crisp |
| 2 · Lens | ring (SVG) + lens disc (SVG, 8% white fill) | **On**: specular highlight on, translucency medium, shadow neutral | The glass *is* the lens; this is where Liquid Glass earns its place |
| 3 · Constellation | nodes + edges (SVG) | Light glass, specular off | Brass node keeps its colour in Default; becomes white in Mono/Clear |

**Appearance variants** (Icon Composer offers Default, Dark, and Clear/Tinted modes; verify current naming):

- **Default:** as briefed.
- **Dark:** the background deepens to `#0B0F1C`, the paper band softens to `#D9D4C8`, and the brass is unchanged.
- **Clear / Tinted (mono):** the strata become 3 luminance steps (90%, 60%, 35% white), the lens ring is white, and the brass node becomes white at 100% so it is still the brightest point. The icon must read at 16pt in mono: test the strata + ring silhouette alone.

The menu bar glyph is *not* the icon. It is the `ds.health.ring` template symbol (§6.8).

---

## 12. iPhone and iPad adaptation

The companion is a reader, so the system narrows instead of shrinking: same tokens, fewer simultaneous panes, bigger targets.

| Aspect | iPhone | iPad (regular width) |
|---|---|---|
| Navigation | `TabView` with Liquid Glass tab bar: **Today**, **Systems**, **Documents**, **Findings**, plus a **Search** tab (`Tab(role: .search)`). Tab bar minimises on scroll (`.tabBarMinimizeBehavior(.onScrollDown)`, verify) | `NavigationSplitView` 3-column: sidebar (glass, same items as Mac in compact form) / list / reader; inspector as a trailing column ≥ 1180pt width, otherwise a sheet |
| Reader | Full-width paper, 20pt side padding, measure ≤ 66ch, gutter markers inline before paragraphs | Measure ≤ 66ch centred; 28pt gutter as on Mac |
| Inspector | Bottom sheet with detents `.medium/.large`, opened from a toolbar `info.circle` | Trailing column or sheet |
| TimeScrubber | Floating glass capsule above the tab bar, 52pt tall; drag with haptics (`.sensoryFeedback(.selection, …)`) | Same as Mac, 52pt tall |
| Graph | Read-only, uses Mac-computed layout; pinch/zoom; tap node → card sheet | Same; with pointer, hover shows labels |
| Cards | 1-column on iPhone (radius 20), 2–3 columns on iPad | — |
| Touch targets | **≥ 44×44pt** for everything: the FreshnessDot keeps its 10pt glyph but gets a 44pt hit area; evidence chips are 32pt tall with 6pt vertical padding (44 hit) | same + pointer hover effects (`.hoverEffect(.highlight)`) |
| Type | Dynamic Type everywhere (§3.7, §10.4) | Same |
| Actions | The few companion actions (Mara/Theo decide, e.g. mark finding "intentional", snooze inbox item) use standard swipe actions and context menus, styled identically to the Mac | Same |
| Sync state | A 1-line status in the Today header: "Synced from MacBook Pro · 2 min ago" with `laptopcomputer` glyph; stale data (> 1h) shows sepia text "Data from 3h ago" | Same |

The iPhone Today screen is the MenuBarHealthPopover promoted to a full screen: the health ring, three metric tiles, "What changed since you last looked" (SemanticChangeReport rows), and top findings.

---

## 13. Hero screens (ASCII, annotated)

### 13.1 Mac: Document reader with Claims lens and inspector

```
╭──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╮
│ ● ● ●  ◀ ▶   Telltale ⌄  ⌥ main        [ Plain | Claims | Changes ]          ⌕ Search ⌘K        ✓ Verify…   ⓘ          │ ① 
├───────────────────╮──────────────────────────────────────────────────────────────────────────────┬───────────────────────┤
│ ⌂ Overview        │                                                                              │ Freshness           ▾ │ ⑦
│ ▣ Inbox        4  │   ▣ Reference · Architecture                                                 │  (64) Drifting        │
│                   │   Engine Architecture                                   ⌂ Canonical          │  Age   modified 3w    │
│ Knowledge         │   ● Active  #engine  #can   ✓ verified a83f21d · 13 Nov      (◐64)           │  Fresh 64 · drifting  │
│ ◻ Systems         │   ▸ Show frontmatter (6 keys)                                                │  Valid ✓ a83f21d      │
│ 𝔸 Concepts        │                                                                              │───────────────────────│
│ ⑂ Decisions       │      ## Control flow                                                         │ Claims       27 / 30 ▾│ ⑧
│ ◌ Ideas           │                                                                              │  ████████████▒▒░  ✦3  │
│ ⚗ Investigations  │   ●  The controller owns a single CAN session and publishes trim             │  ● 24 supported       │
│ ⟂ Specifications  │      position at ‾1‾0‾H‾z‾ ‾u‾s‾i‾n‾g‾ ‾i‾d‾e‾n‾t‾i‾f‾i‾e‾r‾ ‾0‾x‾1‾F‾2‾0‾1‾.        │  ◐ 3 evidence changed │
│ ☰ Plans           │   ◐                    ╭──────────────────────────────────────╮              │  ✦ 3 unchecked        │
│                   │      The gateway       │ “publishes trim position at 10Hz…”   │ ③            │───────────────────────│
│ Health            │      `trim_bridge.cpp` │ ◐ Evidence changed since verification│              │ Findings          2 ▾ │
│ ⚕ Issues       9  │      before forwardin  │ [⟨/⟩ trim_broadcast.cpp:41] ⚠ changed│              │  △ Symbol missing     │
│ ◷ History         │                        │ [⌘ capture_20261110.md]              │              │    parse_packet_v1()  │
│ ⋰ Graph           │   △  Call ┄parse_pack┄ │ [◎ a83f21d]  verified 13 Nov         │              │  ◇ Possible dup ✦     │
│                   │      dispatch. ④       │ [Show evidence]   [Mark verified]    │              │───────────────────────│
│ Repository        │                        ╰──────────────────────────────────────╯              │ Implementation    5 ▾ │
│ ⑂ Branches        │   ```cpp                                                       cpp ⧉         │  ⟨/⟩ engine_ctrl.cpp  │
│ ⚙ Settings        │   ┌──────────────────────────────────────────────────────────────────┐ ⑤     │  ⟨/⟩ trim_bridge.cpp  │
│                   │   │ 41  void TrimBroadcast::tick() { send(0x1F201, pos_); }          │       │───────────────────────│
│ Indexing 412/2300 │   └──────────────────────────────────────────────────────────────────┘       │ Provenance          ▾ │
│ ▁▁▁▁▁▁▁▁▁▁▁▁▁░░░  │                                                                              │  ⌘ Claude Code · 7f2a │
╰───────────────────┴──────────────────────────────────────────────────────────────────────────────┴───────────────────────╯
        ②                                       ⑥ 28pt gutter │← 560pt measure →│
```

| # | Callout |
|---|---|
| ① | System glass toolbar. The lens switcher is a segmented `Picker` (system). **Verify…** is the screen's only `.glassProminent` button. |
| ② | System floating glass sidebar. Section labels `{sectionLabel}`, counts via `.badge()`. The indexing footer uses a static caption + determinate thin `ProgressView` (no spinner). |
| ③ | ClaimHighlight popover (system popover), with the claim in New York italic, EvidenceChips, and the changed evidence flagged with a `signal.watch` glyph. |
| ④ | Living reference: the dashed `signal.act` underline on missing `parse_packet_v1()` + FindingDot △ in the gutter. |
| ⑤ | Code block on `bg.sunken`, radius 10, SF Mono 13/20, line 41 highlighted because a claim's evidence points to it. |
| ⑥ | Reader on solid paper `bg.reader`. DocumentHeader: GlyphTile, `{pageTitle}` New York 28, AuthorityBadge (large, ink pill), Properties strip, FreshnessRing M. |
| ⑦ | Inspector: InspectorSection order per §7.11. The three-concept grid is never merged. |
| ⑧ | Claims summary: 4pt segmented bar (ok / watch / dashed-iris for unchecked). `✦3` is the HypothesisMark count. |

### 13.2 Mac: Subsystem page "Engine Trim" (knowledge-first)

```
╭──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╮
│ ● ● ●  ◀ ▶   Telltale ⌄  ⌥ main                Systems › Engine Trim                   ⌕ Search ⌘K     Copy capsule ⧉  │
├───────────────────╮──────────────────────────────────────────────────────────────────────────────────────────────────────┤
│ ⌂ Overview        │  [◻]  Engine Trim                                                                    ╭────╮          │ ①
│ ▣ Inbox        4  │       ⌂ Implemented · Subsystem                                                      │ 71 │          │
│                   │       12 documents · 8 source files · 3 decisions                                    ╰────╯          │
│ Knowledge         │       Controls engine trim positioning and exposes trim state to the     Coverage  ▮▮▮▮▯ Good        │
│ ◻ Systems       ◀ │       helm interface.   ✦ summary from 4 documents                         Conflicts 1 △            │
│   Engine Trim     │  ────────────────────────────────────────────────────────────────────────────────────────────────    │
│   CAN Decoder     │  Knowledge                                                      │ Health                            │ ②
│   BLE Interface   │  ┌──────────────────────────┐ ┌──────────────────────────┐      │ ┌───────────┐ ┌───────────┐       │
│ 𝔸 Concepts        │  │▔▔▔▔▔▔▔ reference ▔▔▔▔▔▔▔▔│ │▔▔▔▔▔▔▔ reference ▔▔▔▔▔▔▔▔│      │ │Fresh docs │ │Stale docs │       │
│ ⑂ Decisions       │  │▣ Architecture     ◐ ✓   │ │▣ Protocol          ●     │ ③    │ │ 9   ▁▂▃▅▆ │ │ 2   ▃▂▁▁▂ │       │
│ ...               │  │Trim Control              │ │SmartCraft Trim Messages  │      │ └───────────┘ └───────────┘       │
│                   │  │How the trim service …    │ │Frame layout for 0x1F2…   │      │                                   │
│                   │  │⌂ Canonical · ↔ 1 conflict│ │                          │      │ Memory capsule                    │ ⑥
│                   │  └──────────────────────────┘ └──────────────────────────┘      │ ┌───────────────────────────────┐ │
│                   │  + 2 more architecture · 4 investigations · 3 plans  ▸          │ │ ≈ 2.8k tokens · built 2m ago  │ │
│                   │                                                                 │ │ 6 docs · 3 decisions · 2 Qs   │ │
│                   │  Important decisions                                            │ │ [Copy as context]  [Preview]  │ │
│                   │  ▌◆ Accepted  Use SmartCraft trim position messages   3 Mar   ④ │ └───────────────────────────────┘ │
│                   │  ▌◆ Accepted  Keep control independent of gateway     9 Apr     │                                   │
│                   │                                                                 │ Source files                      │
│                   │  Outstanding questions                                          │  ⟨/⟩ trim_controller.cpp   ◐      │
│                   │  ? Is position calibration persisted?      [INVESTIGATION.md]   │  ⟨/⟩ trim_broadcast.cpp    ●      │
│                   │  ? Does the system support multiple engines? [TRIM_PLAN.md]     │                                   │
│                   │                                                                 │                                   │
│                   │  Ideas                                                          │                                   │
│                   │  ┆⏸ Deferred  Replace polling with CAN subscriptions  ◌ not met┆⑤│                                   │
╰───────────────────┴─────────────────────────────────────────────────────────────────┴───────────────────────────────────╯
```

| # | Callout |
|---|---|
| ① | SubsystemHeader: GlyphTile L (cube), `{pageTitle}`, status pill (solid, derived from source existence), summary with HypothesisMark, FreshnessRing L, coverage meter (5 segments, fill-based). |
| ② | Right rail: HealthTiles (value uncoloured, sparkline 64×16). |
| ③ | KnowledgeCards with a 2pt `intent.reference` top rule, `{cardTitleSerif}`, FreshnessDot + validity seal. |
| ④ | DecisionCard compact rows with the 3pt `intent.decision` leading bar. |
| ⑤ | IdeaCard compact: **dashed** container (an unrealised idea), revisit status `◌ not met`. |
| ⑥ | Memory capsule well (`bg.sunken`, radius 14). "Copy capsule" in the toolbar is the page's single prominent action. |

### 13.3 Mac: Timeline in time-machine mode

```
╭──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╮
│ ● ● ●  ◀ ▶   Telltale ⌄  ⌥ main           Timeline   [ Docs | Decisions | Agents ]     ⌕ Search ⌘K                     │
├───────────────────╮──────────────────────────────────────────────────────────────────────────────────────────────────────┤
│ ...               │              ╭───────────────────────────────────────────────────────────────╮                       │ ①
│ ◷ History       ◀ │              │ ◷ Viewing the repository as of 12 Feb 2026 · a83f21d · ⎋ Now  │  (sepia-tinted glass) │
│                   │              ╰───────────────────────────────────────────────────────────────╯                       │
│                   │  12 Feb 2026 ───────────────────────────────────────────────────────────────── (sepia paper) ②      │
│                   │    ●─┬─ 16:20  ENGINE_ARCHITECTURE.md  3 sections changed                                            │ ③
│                   │      │         ⟳ Communication model   ⊕ Telemetry service   ⊖ Legacy gateway   ✦                    │
│                   │    ◆─┼─ 15:02  Decision registered: “Use event subscriptions” · Claude Code ⌘                         │
│                   │    ⊕─┴─ 11:15  SMARTCRAFT.md created                                                                 │
│                   │  11 Feb 2026 ────────────────────────────────────────────────────────────────────────                │
│                   │   ┌⌘ Claude Code · session 51c0 · 1h12m ─────────────────────────────────────────┐                   │ ④
│                   │   │ +3 docs  ~2 docs  −0   ·  14 source files  · △ plan not updated              │                   │
│                   │   └──────────────────────────────────────────────────────────────────────────────┘                   │
│                   │                                                                                                      │
│                   │     ╭──────────────────────────────────────────────────────────────────────────────────────╮         │ ⑤
│                   │     │ ◀ ▁▂▁▃▅▂▁▁▂▇▃▁▁▂▁▁▃▂▁│▁▂▄▂▁▁▂▃▁▁▁▁▂▅▃▂▁▁▂▁▁▃▂  ▶    12 Feb 2026 · a83f21d   [Now] │         │
│                   │     │    ◆      ◆          ┃       ◆   ▾v1.2        ◆                                      │         │
│                   │     ╰──────────────────────────────────────────────────────────────────────────────────────╯         │
╰───────────────────┴──────────────────────────────────────────────────────────────────────────────────────────────────────╯
```

| # | Callout |
|---|---|
| ① | Time-machine banner: `.glassEffect(.regular.tint(temporal.historical @35%), in: .capsule)`. Its "⎋ Now" shares a `GlassEffectContainer` with the scrubber's [Now] so they morph on exit. |
| ② | Content background crossfades to `bg.readerArchival` (`DS.Motion.gentle`; Reduce Motion: 0.15s fade). |
| ③ | TimelineEvent rows; the section chips are SemanticChangeReport glyphs (⊕/⟳/⊖) with labels, and the AI-derived concept chips carry ✦. |
| ④ | AgentSessionCard (collapsed) bracketing its events on the spine in `intent.agent` @40%. |
| ⑤ | TimeScrubber: floating glass capsule, histogram in label.tertiary, decision diamonds in `intent.decision`, playhead 2pt label.primary. |

### 13.4 Bonus: iPhone Today (companion)

```
┌───────────────────────────────┐
│ Today                    ⓘ    │  ← large title (system), toolbar glass
│ ⌨ Synced from MacBook Pro · 2m│  ← {caption} tertiary
│ ┌───────────────────────────┐ │
│ │  (87)  Healthy            │ │  ← L ring 56, solid card r20
│ │        4 awaiting review  │ │
│ └───────────────────────────┘ │
│ ┌──────┐ ┌──────┐ ┌──────┐    │  ← HealthTiles, 3-up, min 44pt targets
│ │ 148  │ │  0   │ │  7   │    │
│ │docs  │ │broken│ │stale │    │
│ └──────┘ └──────┘ └──────┘    │
│ Since you last looked         │  ← {title2}
│ ⟳ Engine Architecture         │  ← SemanticChangeReport rows
│   polling → event-driven   ✦  │
│ △ ENGINE_ARCH refs deleted…   │  ← FindingCard compact, swipe → Intentional
├───────────────────────────────┤
│ ◉Today  ◻Systems  ▤Docs  ⚕  ⌕ │  ← Liquid Glass tab bar (Search tab role)
└───────────────────────────────┘
```

---

## 14. Implementation notes for the coding agent

1. **Build the token layer first** (`DesignSystem` Swift package shared by the Mac and iOS targets): asset-catalog colours with Any/Dark/High-Contrast variants, `Font.ds`, `DS.Space`, `DS.Radius`, `DS.Motion`, `DSGlass` modifier, plus a generated `tokens.css` for web-rendered surfaces. No literal hex, size or duration values are allowed outside this package. Add a lint rule (a SwiftLint custom regex, or a simple CI grep) for `Color(red:` and `.font(.system(size:` outside the package.
2. **Build a component gallery target** ("DS Catalog" window, debug builds only) that renders every component in every state, in light/dark/increased-contrast/reduce-transparency, with Dynamic Type sliders on iOS. Snapshot-test it.
3. **The certainty grammar is an API, not a style.** Every model type that can be AI-derived carries `provenance: .deterministic | .declared | .human | .hypothesis(model:promptVersion:)`. Components take a `provenance` and choose solid vs dashed themselves. No call site decides "make this dashed".
4. Prefer system components (List, Table, inspector, toolbar, searchable, popovers, menus, swipeActions). Custom drawing is limited to: FreshnessRing, ClaimHighlight, TimeScrubber, graph canvas, heatmap/treemap and cards.
5. Verify every API and symbol marked **(verify)** against the Xcode 26 SDK and SF Symbols 7 before use; use the listed fallbacks if missing.
