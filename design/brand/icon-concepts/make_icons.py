#!/usr/bin/env python3
"""Generate the Plumb icon concept SVGs and PNGs.

Run:  python3 make_icons.py      (needs rsvg-convert from Homebrew librsvg)

Each concept is a function that draws the artwork inside the macOS icon body for one
appearance: "light", "dark" or "mono" (tinted: all white on transparent).
"""
import math
import os
import subprocess

HERE = os.path.dirname(os.path.abspath(__file__))

# macOS icon grid: 824 px body centred on a 1024 canvas, 100 px margin.
BODY = 824
OFF = (1024 - BODY) / 2
C = 512


def squircle_path(cx=C, cy=C, size=BODY, n=5.0, steps=240):
    a = size / 2
    pts = []
    for i in range(steps):
        t = 2 * math.pi * i / steps
        ct, st = math.cos(t), math.sin(t)
        x = cx + a * math.copysign(abs(ct) ** (2 / n), ct)
        y = cy + a * math.copysign(abs(st) ** (2 / n), st)
        pts.append(f"{x:.2f},{y:.2f}")
    return "M" + " L".join(pts) + " Z"


SQ = squircle_path()

# Palette from design/brand/logo-prompt.md
NAVY, INDIGO = "#141A2E", "#232A55"
NAVY_DARK = "#0B0F1C"
SEPIA, STEEL, PAPER, PAPER_DARK, BRASS = "#B08A5A", "#5E7FB0", "#F4F1EA", "#D9D4C8", "#E3B341"


def pal(mode):
    if mode == "light":
        return dict(bg0=NAVY, bg1=INDIGO, sepia=SEPIA, steel=STEEL, paper=PAPER, brass=BRASS,
                    line="#F4F1EA", line_op=0.8, glass=1.0, mono=False)
    if mode == "dark":
        return dict(bg0=NAVY_DARK, bg1="#151A33", sepia="#9C7A50", steel="#5573A3", paper=PAPER_DARK,
                    brass=BRASS, line="#D9D4C8", line_op=0.75, glass=0.8, mono=False)
    return dict(bg0="#FFFFFF", bg1="#FFFFFF", sepia="#FFFFFF", steel="#FFFFFF", paper="#FFFFFF",
                brass="#FFFFFF", line="#FFFFFF", line_op=1.0, glass=1.0, mono=True)


def defs_common(p):
    return f"""
  <clipPath id="body"><path d="{SQ}"/></clipPath>
  <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
    <stop offset="0" stop-color="{p['bg0']}"/><stop offset="1" stop-color="{p['bg1']}"/>
  </linearGradient>
  <radialGradient id="sheen" cx="0.28" cy="0.18" r="0.85">
    <stop offset="0" stop-color="#FFFFFF" stop-opacity="0.13"/>
    <stop offset="0.55" stop-color="#FFFFFF" stop-opacity="0.02"/>
    <stop offset="1" stop-color="#000000" stop-opacity="0.10"/>
  </radialGradient>
  <linearGradient id="rim" x1="0" y1="0" x2="0" y2="1">
    <stop offset="0" stop-color="#FFFFFF" stop-opacity="0.30"/>
    <stop offset="0.5" stop-color="#FFFFFF" stop-opacity="0.04"/>
    <stop offset="1" stop-color="#FFFFFF" stop-opacity="0.10"/>
  </linearGradient>
  <filter id="iconShadow" x="-20%" y="-20%" width="140%" height="140%">
    <feGaussianBlur in="SourceAlpha" stdDeviation="14"/>
    <feOffset dy="12" result="b"/>
    <feComponentTransfer><feFuncA type="linear" slope="0.35"/></feComponentTransfer>
    <feMerge><feMergeNode/><feMergeNode in="SourceGraphic"/></feMerge>
  </filter>
  <filter id="soft" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="10"/></filter>
  <filter id="softer" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="22"/></filter>
  <filter id="blur4" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="4"/></filter>
  <linearGradient id="glass" x1="0.1" y1="0" x2="0.9" y2="1">
    <stop offset="0" stop-color="#FFFFFF" stop-opacity="{0.70 * p['glass']:.2f}"/>
    <stop offset="0.45" stop-color="#FFFFFF" stop-opacity="{0.26 * p['glass']:.2f}"/>
    <stop offset="1" stop-color="#FFFFFF" stop-opacity="{0.42 * p['glass']:.2f}"/>
  </linearGradient>
  <linearGradient id="glassRim" x1="0" y1="0" x2="1" y2="1">
    <stop offset="0" stop-color="#FFFFFF" stop-opacity="0.95"/>
    <stop offset="0.5" stop-color="#FFFFFF" stop-opacity="0.25"/>
    <stop offset="1" stop-color="#FFFFFF" stop-opacity="0.60"/>
  </linearGradient>
  <radialGradient id="brass" cx="0.35" cy="0.3" r="0.8">
    <stop offset="0" stop-color="#FFE7A3"/><stop offset="0.45" stop-color="{p['brass']}"/>
    <stop offset="1" stop-color="#A97A1C"/>
  </radialGradient>
"""


def wrap(p, defs, art):
    if p["mono"]:
        body = f'<path d="{SQ}" fill="#FFFFFF" fill-opacity="0.10"/>'
        over = f'<path d="{SQ}" fill="none" stroke="#FFFFFF" stroke-opacity="0.35" stroke-width="3"/>'
        return f"""<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">
<defs>{defs_common(p)}{defs}</defs>
{body}
<g clip-path="url(#body)">{art}</g>
{over}
</svg>
"""
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">
<defs>{defs_common(p)}{defs}</defs>
<g filter="url(#iconShadow)"><path d="{SQ}" fill="url(#bg)"/></g>
<g clip-path="url(#body)">
{art}
<path d="{SQ}" fill="url(#sheen)"/>
</g>
<path d="{SQ}" fill="none" stroke="url(#rim)" stroke-width="3"/>
</svg>
"""


# ---------------------------------------------------------------- shared shapes

def bob_path(cx, top, tip, w):
    """Inverted teardrop: a round crown at the top, a long taper to a point."""
    r = w / 2
    k = 0.5523 * r
    sh = top + r  # widest line
    L = tip - sh
    return (f"M{cx:.1f},{tip:.1f} "
            f"C{cx + r * 0.22:.1f},{tip - L * 0.22:.1f} {cx + r:.1f},{sh + L * 0.38:.1f} {cx + r:.1f},{sh:.1f} "
            f"C{cx + r:.1f},{sh - k:.1f} {cx + k:.1f},{top:.1f} {cx:.1f},{top:.1f} "
            f"C{cx - k:.1f},{top:.1f} {cx - r:.1f},{sh - k:.1f} {cx - r:.1f},{sh:.1f} "
            f"C{cx - r:.1f},{sh + L * 0.38:.1f} {cx - r * 0.22:.1f},{tip - L * 0.22:.1f} {cx:.1f},{tip:.1f} Z")


def glass_bob(p, cx, top, tip, w, uid, behind=""):
    """A glass bob. `behind` is artwork re-drawn magnified inside the glass."""
    d = bob_path(cx, top, tip, w)
    if p["mono"]:
        return f'<path d="{d}" fill="#FFFFFF"/>'
    cy = (top + tip) / 2
    mag = ""
    if behind:
        mag = (f'<g clip-path="url(#clip{uid})"><g transform="translate({cx},{cy}) scale(1.10) translate({-cx},{-cy})">'
               f'{behind}</g></g>')
    hl_w = w * 0.16
    return f"""
<clipPath id="clip{uid}"><path d="{d}"/></clipPath>
<ellipse cx="{cx + 18}" cy="{tip + 26}" rx="{w * 0.30}" ry="{w * 0.06}" fill="#000" opacity="0.30" filter="url(#soft)"/>
<path d="{d}" fill="#0B1022" fill-opacity="{0.35 * p['glass']:.2f}" transform="translate(10,16)" filter="url(#soft)"/>
{mag}
<path d="{d}" fill="url(#glass)"/>
<g clip-path="url(#clip{uid})">
  <path d="{d}" fill="none" stroke="#FFFFFF" stroke-opacity="0.35" stroke-width="{w * 0.10:.1f}" filter="url(#blur4)" transform="translate({w * 0.06:.1f},{w * 0.05:.1f})"/>
  <ellipse cx="{cx - w * 0.20:.1f}" cy="{top + w * 0.34:.1f}" rx="{hl_w:.1f}" ry="{w * 0.24:.1f}" fill="#FFFFFF" opacity="0.75" filter="url(#blur4)" transform="rotate(18 {cx - w * 0.2:.1f} {top + w * 0.34:.1f})"/>
</g>
<path d="{d}" fill="none" stroke="url(#glassRim)" stroke-width="3.5"/>
"""


def band(x0, x1, y, h, sag, fill, extra=""):
    """A gently sagging band with rounded ends."""
    r = h / 2
    xm = (x0 + x1) / 2
    return (f'<path d="M{x0 + r},{y} Q{xm},{y + 2 * sag} {x1 - r},{y} '
            f'A{r},{r} 0 0 1 {x1 - r},{y + h} Q{xm},{y + h + 2 * sag} {x0 + r},{y + h} '
            f'A{r},{r} 0 0 1 {x0 + r},{y} Z" fill="{fill}" {extra}/>')


def hairline(p, x, y0, y1, w=12):
    return (f'<rect x="{x - w / 2}" y="{y0}" width="{w}" height="{y1 - y0}" rx="{w / 2}" '
            f'fill="{p["line"]}" fill-opacity="{p["line_op"]}"/>')


def brass_point(p, x, y, r):
    if p["mono"]:
        return f'<circle cx="{x}" cy="{y}" r="{r}" fill="#FFFFFF"/>'
    return (f'<circle cx="{x}" cy="{y}" r="{r * 2.2}" fill="{p["brass"]}" opacity="0.18" filter="url(#soft)"/>'
            f'<circle cx="{x}" cy="{y}" r="{r}" fill="url(#brass)"/>'
            f'<circle cx="{x - r * 0.3}" cy="{y - r * 0.35}" r="{r * 0.3}" fill="#FFF6D8" opacity="0.8"/>')


def op(p, light_op, mono_op):
    return mono_op if p["mono"] else light_op


# ---------------------------------------------------------------- 1. Strata

def strata(p):
    sag = 14
    h, gap = 64, 22
    y_top = 612
    bands = [  # (x0, x1, y, colour, mono opacity) top to bottom; each band shifts right going up
        (230, 880, y_top, p["paper"], 0.90),
        (190, 850, y_top + h + gap, p["steel"], 0.60),
        (150, 820, y_top + 2 * (h + gap), p["sepia"], 0.35),
    ]
    b_svg = ""
    for x0, x1, y, col, mop in bands:
        b_svg += band(x0, x1, y, h, sag, col, f'fill-opacity="{op(p, 1, mop)}"')
        if not p["mono"]:
            b_svg += band(x0, x1, y, h * 0.34, sag, "#FFFFFF", 'fill-opacity="0.18"')
    cx = 594
    w = 262
    tip = 606
    top = 286
    art = b_svg
    art += hairline(p, cx, 0, top + 20, 12)
    art += glass_bob(p, cx, top, tip, w, "s", behind=b_svg)
    art += brass_point(p, cx, tip - 4, 17)
    return wrap(p, "", art)


# ---------------------------------------------------------------- 2. Level

def level(p):
    """The top layer of knowledge is itself a spirit level; its bubble sits dead centre."""
    x0, x1 = 196, 828
    sy, sh = 318, 170            # paper slab (the level)
    vx0, vx1, vy, vh = 252, 772, 352, 102   # vial window inside it
    cxv, cyv = C, vy + vh / 2
    art = ""
    if not p["mono"]:
        art += f'<rect x="{x0 + 20}" y="{sy + 40}" width="{x1 - x0 - 40}" height="400" rx="40" fill="#000" opacity="0.35" filter="url(#softer)"/>'
    art += f'<rect x="{x0 + 40}" y="514" width="{x1 - x0 - 80}" height="84" rx="42" fill="{p["steel"]}" fill-opacity="{op(p, 1, 0.6)}"/>'
    art += f'<rect x="{x0 + 80}" y="624" width="{x1 - x0 - 160}" height="84" rx="42" fill="{p["sepia"]}" fill-opacity="{op(p, 1, 0.35)}"/>'
    if not p["mono"]:
        for y, w0 in ((514, 40), (624, 80)):
            art += f'<rect x="{x0 + w0 + 8}" y="{y + 5}" width="{x1 - x0 - 2 * w0 - 16}" height="24" rx="12" fill="#FFFFFF" fill-opacity="0.2"/>'
    vial = f'<rect x="{vx0}" y="{vy}" width="{vx1 - vx0}" height="{vh}" rx="{vh / 2}"'
    if p["mono"]:
        art += (f'<mask id="win"><rect width="1024" height="1024" fill="#fff"/>{vial} fill="#000"/></mask>'
                f'<rect x="{x0}" y="{sy}" width="{x1 - x0}" height="{sh}" rx="48" fill="#FFFFFF" fill-opacity="0.9" mask="url(#win)"/>')
        art += f'<ellipse cx="{cxv}" cy="{cyv}" rx="70" ry="30" fill="#FFFFFF"/>'
        for dx in (-110, 110):
            art += f'<rect x="{cxv + dx - 7}" y="{vy + 16}" width="14" height="{vh - 32}" rx="7" fill="#FFFFFF" fill-opacity="0.9"/>'
        return wrap(p, "", art)
    defs = f"""
  <linearGradient id="slab" x1="0" y1="0" x2="0" y2="1">
    <stop offset="0" stop-color="#FFFFFF"/><stop offset="0.35" stop-color="{p['paper']}"/><stop offset="1" stop-color="#D8D2C4"/>
  </linearGradient>
  <linearGradient id="liquid" x1="0" y1="0" x2="0" y2="1">
    <stop offset="0" stop-color="#151B36"/><stop offset="0.5" stop-color="#26306A"/><stop offset="1" stop-color="#3A4A8E"/>
  </linearGradient>
  <radialGradient id="bubble" cx="0.4" cy="0.3" r="0.75">
    <stop offset="0" stop-color="#FFFFFF"/><stop offset="0.7" stop-color="#F4F1EA"/><stop offset="1" stop-color="#BDB6A6"/>
  </radialGradient>
  <clipPath id="vial">{vial}/></clipPath>
"""
    if p["mono"] is False and p["paper"] != PAPER:
        defs = defs.replace('stop-color="#FFFFFF"/><stop offset="0.35"', 'stop-color="#EDE9E0"/><stop offset="0.35"')
    art += f'<rect x="{x0}" y="{sy}" width="{x1 - x0}" height="{sh}" rx="48" fill="url(#slab)"/>'
    art += f'<rect x="{vx0 - 3}" y="{vy - 4}" width="{vx1 - vx0 + 6}" height="{vh + 8}" rx="{vh / 2 + 4}" fill="#8F8878" opacity="0.55"/>'
    art += f'{vial} fill="url(#liquid)"/>'
    art += '<g clip-path="url(#vial)">'
    art += f'<rect x="{vx0}" y="{vy - 30}" width="{vx1 - vx0}" height="50" fill="#000" opacity="0.35" filter="url(#blur4)"/>'
    art += f'<ellipse cx="{cxv}" cy="{cyv - 12}" rx="74" ry="32" fill="url(#bubble)"/>'
    art += f'<ellipse cx="{cxv - 20}" cy="{cyv - 26}" rx="30" ry="7" fill="#FFFFFF" opacity="0.95" filter="url(#blur4)"/>'
    for dx in (-110, 110):
        art += f'<rect x="{cxv + dx - 6}" y="{vy + 14}" width="12" height="{vh - 28}" rx="6" fill="url(#brass)"/>'
    art += f'<rect x="{vx0 + 50}" y="{vy + vh - 22}" width="{vx1 - vx0 - 100}" height="10" rx="5" fill="#FFFFFF" opacity="0.22" filter="url(#blur4)"/>'
    art += '</g>'
    art += f'{vial} fill="none" stroke="#FFFFFF" stroke-opacity="0.35" stroke-width="3"/>'
    return wrap(p, defs, art)


# ---------------------------------------------------------------- 3. Plumb Edge

def edge(p):
    """A stack of knowledge stands at a ledge; the plumb line drops flush past its face."""
    x0, x1 = 286, 600
    y0, ground = 214, 612
    n = 6
    ph = (ground - y0) / n
    cols = [p["paper"], p["paper"], p["steel"], p["steel"], p["sepia"], p["sepia"]]
    mops = [0.9, 0.9, 0.6, 0.6, 0.35, 0.35]
    art = ""
    if not p["mono"]:
        art += f'<rect x="{x0 + 30}" y="{y0 + 40}" width="{x1 - x0}" height="{ground - y0}" rx="30" fill="#000" opacity="0.35" filter="url(#softer)"/>'
    for i in range(n):
        y = y0 + i * ph
        hh = ph - 12
        # each layer is flush with the right face (the true edge); left ends vary a little, like real paper
        lx = x0 + [18, 0, 30, 8, 24, 0][i]
        art += (f'<rect x="{lx}" y="{y:.1f}" width="{x1 - lx}" height="{hh:.1f}" rx="14" '
                f'fill="{cols[i]}" fill-opacity="{op(p, 1, mops[i])}"/>')
        if not p["mono"]:
            art += (f'<rect x="{lx + 6}" y="{y + 4:.1f}" width="{x1 - lx - 12}" height="{hh * 0.30:.1f}" '
                    f'rx="8" fill="#FFFFFF" fill-opacity="0.22"/>')
    # ledge the stack stands on; it stops exactly at the face
    art += (f'<rect x="120" y="{ground}" width="{x1 - 120}" height="34" rx="6" '
            f'fill="{p["steel"]}" fill-opacity="{op(p, 0.55, 0.5)}"/>')
    # line flush with the face, bob hanging below the ledge
    lx = x1 + 6
    w = 214
    top, tip = 640, 884
    art += hairline(p, lx, 0, top + 12, 12)
    art += glass_bob(p, lx, top, tip, w, "e")
    art += brass_point(p, lx, tip - 6, 15)
    return wrap(p, "", art)


# ---------------------------------------------------------------- 4. Mirror

def mirror(p):
    """A bob meets its own reflection tip to tip: what is written matches what is built."""
    hz = 560
    cx = C
    w = 236
    tip_gap = 0
    top = 196
    art = ""
    if not p["mono"]:
        art += (f'<linearGradient id="water" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2E3A78"/>'
                f'<stop offset="1" stop-color="{p["bg1"]}"/></linearGradient>')
        art += f'<rect x="0" y="{hz}" width="1024" height="{1024 - hz}" fill="url(#water)" opacity="0.85"/>'
    # horizon
    art += f'<rect x="0" y="{hz - 3}" width="1024" height="6" fill="{p["line"]}" fill-opacity="{op(p, 0.35, 0.6)}"/>'
    # upper line + bob (paper glass)
    art += hairline(p, cx, 0, top + 20, 12)
    art += glass_bob(p, cx, top, hz - tip_gap, w, "m")
    # reflection: steel, mirrored around the horizon
    rd = bob_path(cx, top, hz, w)
    if p["mono"]:
        refl = f'<path d="{rd}" fill="#FFFFFF" fill-opacity="0.45" transform="translate(0,{2 * hz}) scale(1,-1)"/>'
        refl += f'<rect x="{cx - 6}" y="{2 * hz - top - 20}" width="12" height="{1024}" fill="#FFFFFF" fill-opacity="0.45"/>'
    else:
        refl = (f'<linearGradient id="refl" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="{p["steel"]}"/>'
                f'<stop offset="1" stop-color="{p["steel"]}" stop-opacity="0.35"/></linearGradient>')
        refl += f'<g transform="translate(0,{2 * hz}) scale(1,-1)"><path d="{rd}" fill="url(#refl)"/>'
        refl += f'<path d="{rd}" fill="none" stroke="#FFFFFF" stroke-opacity="0.25" stroke-width="3"/></g>'
        refl += f'<rect x="{cx - 6}" y="{2 * hz - top - 20}" width="12" height="400" fill="{p["steel"]}" fill-opacity="0.55"/>'
        # ripples
        for i, (rw, dy) in enumerate([(200, 26), (150, 52)]):
            refl += f'<rect x="{cx - rw / 2 + (i * 30)}" y="{hz + dy + 200}" width="{rw}" height="5" rx="2.5" fill="#FFFFFF" opacity="0.10"/>'
    art += refl
    art += brass_point(p, cx, hz, 18)
    return wrap(p, "", art)


# ---------------------------------------------------------------- 5. Lens

def lens(p):
    """Outside, the layers have drifted out of true; seen through the plumb bob they are level."""
    cx = C
    w = 420
    top, tip = 236, 842
    h, g = 78, 22
    ys = [470, 470 + h + g, 470 + 2 * (h + g)]
    cols = [p["paper"], p["steel"], p["sepia"]]
    mops = [0.9, 0.6, 0.35]

    def bands(dim):
        out = ""
        for y, col, mo in zip(ys, cols, mops):
            out += (f'<rect x="-40" y="{y}" width="1104" height="{h}" fill="{col}" '
                    f'fill-opacity="{op(p, 0.50 if dim else 1, mo * (0.5 if dim else 1))}"/>')
            if not dim and not p["mono"]:
                out += f'<rect x="-40" y="{y}" width="1104" height="{h * 0.3}" fill="#FFFFFF" fill-opacity="0.22"/>'
        return out

    d = bob_path(cx, top, tip, w)
    art = f'<clipPath id="lensclip"><path d="{d}"/></clipPath>'
    # drifted layers outside, tilted out of level
    art += f'<g transform="rotate(-5 {cx} {ys[1] + h / 2})">{bands(True)}</g>'
    art += hairline(p, cx, 0, top + 20, 12)
    if p["mono"]:
        art += f'<path d="{d}" fill="#FFFFFF" fill-opacity="0.25"/>'
        art += f'<g clip-path="url(#lensclip)">{bands(False)}</g>'
        art += f'<path d="{d}" fill="none" stroke="#FFFFFF" stroke-width="14"/>'
        return wrap(p, "", art)
    art += f'<path d="{d}" fill="#06091A" fill-opacity="0.45" transform="translate(14,22)" filter="url(#softer)"/>'
    art += f'<path d="{d}" fill="{p["bg0"]}"/>'
    art += f'<g clip-path="url(#lensclip)">{bands(False)}</g>'
    art += f'<path d="{d}" fill="url(#glass)" opacity="0.55"/>'
    art += f'''<g clip-path="url(#lensclip)">
  <path d="{d}" fill="none" stroke="#FFFFFF" stroke-opacity="0.35" stroke-width="40" filter="url(#blur4)" transform="translate(22,20)"/>
  <ellipse cx="{cx - 112}" cy="{top + 140}" rx="46" ry="92" fill="#FFFFFF" opacity="0.7" filter="url(#blur4)" transform="rotate(22 {cx - 112} {top + 140})"/>
</g>'''
    art += f'<path d="{d}" fill="none" stroke="url(#glassRim)" stroke-width="5"/>'
    art += brass_point(p, cx, tip - 6, 18)
    return wrap(p, "", art)


CONCEPTS = [
    ("1-strata", strata),
    ("2-level", level),
    ("3-edge", edge),
    ("4-mirror", mirror),
    ("5-lens", lens),
]


def render(svg_path, png_path, size):
    subprocess.run(["rsvg-convert", "-w", str(size), "-h", str(size), "-o", png_path, svg_path], check=True)


def main():
    for name, fn in CONCEPTS:
        for mode in ("light", "dark", "mono"):
            svg = fn(pal(mode))
            sp = os.path.join(HERE, f"{name}-{mode}.svg")
            with open(sp, "w") as f:
                f.write(svg)
            sizes = (1024, 256, 64, 32, 16) if mode == "light" else (256,)
            for s in sizes:
                render(sp, os.path.join(HERE, f"{name}-{mode}-{s}.png"), s)
    print("ok")


if __name__ == "__main__":
    main()
