# m6b-02: three hex adjustments so the §5.11 contrast targets hold

## Context
ContrastTests (WCAG 2.x, spec hexes, spec targets) failed on three pairs of APP_DESIGN §5.4 / §5.11. The spec's "lowest 4.5:1" holds for the base `bg.sunken` only; the Increase Contrast surfaces were never measured, and dark `label.tertiary` on `bg.raised` is 4.40 (the spec says 4.5 to 5.2).

## Decision
The PO's lead approved exactly these changes (asked via `ask`), made in `scripts/gen-ds-colors.py` only; the base light and dark values of syntax tokens are unchanged and the tests stay at the spec targets.

| Token | Variant | Old | New | Pair | Ratio before -> after |
|---|---|---|---|---|---|
| `label.tertiary` | dark | `#8E8E96` | `#909098` | on `bg.raised` `#2A2A2D` (target 4.5) | 4.40 -> 4.52 |
| `syntax.keyword` | Increase Contrast light (new variant) | `#AD3DA4` (reused base) | `#A8389F` | on HC `bg.sunken` `#ECECF0` (target 4.5) | 4.48 -> 4.78 |
| `syntax.comment` | Increase Contrast dark (new variant) | `#7F8C98` (reused base) | `#8B98A4` | on HC `bg.sunken` `#2C2C30` (target 4.5) | 4.04 -> 4.72 |

## Why
Smallest change that clears the target; no spec value outside these three cells moves.

## Revisit if
The lead carries these into APP_DESIGN §5.4.1 (label.tertiary dark), §5.4.9 (add an Increase Contrast column for keyword and comment) and §5.11.
