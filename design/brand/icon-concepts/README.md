# Plumb app icon concepts

Five directions, drawn as hand-written SVG on the macOS Tahoe icon grid (824 px body, 100 px margin,
top-left light). Open `index.html` for the contact sheet. Each concept has `-light`, `-dark` and `-mono`
(tinted, all white on transparent) SVGs plus PNGs: light at 1024/256/64/32/16, dark and mono at 256.
Regenerate everything with `python3 make_icons.py` (needs `rsvg-convert`).

| # | Concept | The idea in plain words |
|---|---|---|
| 1 | Strata | The brief as written: a glass bob hangs over three layers, brass tip touching the newest one. |
| 2 | Level | The top layer of knowledge is a spirit level with its bubble dead centre. |
| 3 | Edge | A stack of knowledge at a ledge; the plumb line drops flush past its face. |
| 4 | Mirror | A bob meets its reflection tip to tip: what's written matches what's built. |
| 5 | Lens | Outside the glass bob the layers have drifted; seen through it, they are true. |

**Recommendation: 5, Lens.** It's the only one where the glass does the work: the refraction itself says
"Plumb shows you what's really true", and the big bob makes a silhouette that still reads at 16 px.

Runner-up: 2, Level (the boldest and clearest at small sizes, but a spirit level means "level", not
"plumb"). Weakest: 3, Edge. The idea needs explaining, and the bob is lost below 32 px.
