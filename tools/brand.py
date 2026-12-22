#!/usr/bin/env python3
"""Generate the brand assets: icon, README banner, LinkedIn card and colour palette.

Everything is drawn from the app's own palette (the xterm-256 colours the TUI uses), so the
artwork and the program always match. Output: docs/assets/brand/*.svg (PNGs via tools/brand.sh).
"""
import base64
import os
import sys

OUT = os.path.join(os.path.dirname(__file__), "..", "docs", "assets", "brand")
FONT = "'MesloLGM Nerd Font Mono','MesloLGS Nerd Font Mono',Menlo,'SF Mono','DejaVu Sans Mono',monospace"

# the TUI's colours (xterm-256 index in comments)
C = dict(
    bg="#0d1117", panel="#161b22", line="#30363d", text="#c9d1d9", dim="#8b949e",
    cyan="#00afff",    # 39  key chips, headings
    pink="#ff87d7",    # 212 app title
    orange="#ffaf00",  # 214 warnings, MEDIUM pressure
    green="#00d787",   # 42  OK, LOW pressure
    red="#ff0000",     # 196 critical, HIGH pressure
    blue="#5fafff",    # 75  app memory, reads
    coral="#ff5f5f",   # 203 wired / swap out
    purple="#d787ff",  # 177 compressed
    sage="#87af87",    # 108 cache
)


def write(name, s):
    path = os.path.join(OUT, name)
    open(path, "w").write(s)
    print("wrote", os.path.relpath(path))


def icicle(x, y, w, unit=1.0, r=18):
    """The icon motif: an icicle flame graph, 4 levels hanging from the top."""
    rows = [
        [(0, 1.00, C["blue"])],
        [(0, 0.62, C["coral"]), (0.655, 0.345, C["purple"])],
        [(0, 0.36, C["orange"]), (0.395, 0.235, C["green"]), (0.665, 0.19, C["pink"])],
        [(0, 0.17, C["sage"]), (0.205, 0.12, C["cyan"]), (0.395, 0.08, C["orange"])],
    ]
    h, gap = 118 * unit, 20 * unit
    out = []
    for ri, row in enumerate(rows):
        for fx, fw, col in row:
            out.append(f'<rect x="{x + fx * w:.1f}" y="{y + ri * (h + gap):.1f}" width="{fw * w:.1f}" height="{h:.1f}" rx="{r * unit:.1f}" fill="{col}"/>')
    return "\n".join(out)


def icon_svg(size=1024):
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{size}" height="{size}" viewBox="0 0 1024 1024">
<defs>
<linearGradient id="bg" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#1c2330"/><stop offset="1" stop-color="#0a0d12"/></linearGradient>
<linearGradient id="shine" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ffffff" stop-opacity="0.10"/><stop offset="0.5" stop-color="#ffffff" stop-opacity="0"/></linearGradient>
</defs>
<rect x="24" y="24" width="976" height="976" rx="224" fill="url(#bg)"/>
<rect x="24" y="24" width="976" height="976" rx="224" fill="url(#shine)"/>
<rect x="30" y="30" width="964" height="964" rx="218" fill="none" stroke="#ffffff" stroke-opacity="0.10" stroke-width="4"/>
{icicle(196, 226, 632)}
</svg>'''


def chip(x, y, label, color, fg="#0d1117"):
    w = len(label) * 14.2 + 28
    return (f'<rect x="{x}" y="{y}" width="{w:.0f}" height="38" rx="8" fill="{color}"/>'
            f'<text x="{x + 14}" y="{y + 26}" font-family="{FONT}" font-size="22" font-weight="700" fill="{fg}">{label}</text>'), w


def banner_svg(shot_png):
    W, H = 1600, 400
    b64 = base64.b64encode(open(shot_png, "rb").read()).decode()
    chips, x = [], 250
    for label, col in [("macOS", C["cyan"]), ("Linux", C["green"]), ("Go", C["blue"]), ("single binary", C["pink"])]:
        s, w = chip(x, 276, label, col)
        chips.append(s)
        x += w + 14
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}">
<defs>
<linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#10151d"/><stop offset="1" stop-color="#0a0d12"/></linearGradient>
<linearGradient id="t" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="{C['pink']}"/><stop offset="1" stop-color="{C['cyan']}"/></linearGradient>
</defs>
<rect width="{W}" height="{H}" fill="url(#g)"/>
<g transform="translate(70,104) scale(0.2)">{icicle(0, 0, 632)}</g>
<text x="250" y="178" font-family="{FONT}" font-size="76" font-weight="700" fill="url(#t)">swap-master</text>
<text x="252" y="228" font-family="{FONT}" font-size="22" fill="{C['dim']}">See who is eating your swap, and free it.</text>
{''.join(chips)}
<rect x="854" y="60" width="690" height="280" rx="16" fill="{C['panel']}" stroke="{C['line']}"/>
<image x="862" y="68" width="674" height="264" href="data:image/png;base64,{b64}" preserveAspectRatio="xMidYMid meet"/>
<rect x="0" y="{H-6}" width="{W}" height="6" fill="url(#t)"/>
</svg>'''


def social_svg(shot_png):
    W, H = 1200, 627
    b64 = base64.b64encode(open(shot_png, "rb").read()).decode()
    pts = [(C["cyan"], "Per-process swap, as a tree"), (C["orange"], "Pressure verdict, not a number"),
           (C["coral"], "Flame graph of your memory"), (C["green"], "Warns before risky kills")]
    bullets = "".join(f'<rect x="64" y="{300 + i * 46}" width="14" height="14" rx="3" fill="{c}"/>'
                      f'<text x="94" y="{313 + i * 46}" font-family="{FONT}" font-size="19" fill="{C["text"]}">{t}</text>' for i, (c, t) in enumerate(pts))
    chips, x = [], 64
    for label, col in [("macOS", C["cyan"]), ("Linux", C["green"]), ("Go", C["blue"])]:
        s, w = chip(x, 512, label, col)
        chips.append(s)
        x += w + 12
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}">
<defs>
<linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#121923"/><stop offset="1" stop-color="#080b10"/></linearGradient>
<linearGradient id="t" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="{C['pink']}"/><stop offset="1" stop-color="{C['cyan']}"/></linearGradient>
<filter id="sh" x="-10%" y="-10%" width="120%" height="130%"><feDropShadow dx="0" dy="10" stdDeviation="16" flood-opacity="0.55"/></filter>
</defs>
<rect width="{W}" height="{H}" fill="url(#g)"/>
<g transform="translate(64,40) scale(0.15)">{icicle(0, 0, 632)}</g>
<text x="190" y="104" font-family="{FONT}" font-size="64" font-weight="700" fill="url(#t)">swap-master</text>
<text x="192" y="146" font-family="{FONT}" font-size="28" fill="{C['text']}">Who is eating your swap?</text>
<text x="66" y="216" font-family="{FONT}" font-size="18" fill="{C['dim']}">A terminal dashboard that finds it,</text>
<text x="66" y="243" font-family="{FONT}" font-size="18" fill="{C['dim']}">explains it, and helps you free it.</text>
{bullets}
{''.join(chips)}
<text x="64" y="594" font-family="{FONT}" font-size="20" fill="{C['dim']}">github.com/suxarik/swap-master</text>
<g filter="url(#sh)"><rect x="484" y="176" width="664" height="420" rx="16" fill="{C['panel']}" stroke="{C['line']}"/></g>
<image x="492" y="184" width="648" height="404" href="data:image/png;base64,{b64}" preserveAspectRatio="xMidYMid meet"/>
<rect x="0" y="{H-8}" width="{W}" height="8" fill="url(#t)"/>
</svg>'''


def palette_svg():
    items = [("cyan", C["cyan"], "key chips, headings, reads"), ("pink", C["pink"], "app title, selected"),
             ("green", C["green"], "OK, LOW pressure, CPU"), ("orange", C["orange"], "warnings, MEDIUM, swap"),
             ("red", C["red"], "critical, HIGH pressure"), ("blue", C["blue"], "app memory, charts"),
             ("coral", C["coral"], "wired / kernel, swap out"), ("purple", C["purple"], "compressed / zram"),
             ("sage", C["sage"], "file cache")]
    W, H = 1000, 230
    out = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}"><rect width="{W}" height="{H}" rx="14" fill="{C["bg"]}"/>']
    for i, (name, col, use) in enumerate(items):
        x, y = 28 + (i % 5) * 192, 28 + (i // 5) * 100
        out.append(f'<rect x="{x}" y="{y}" width="168" height="48" rx="10" fill="{col}"/>')
        out.append(f'<text x="{x}" y="{y + 68}" font-family="{FONT}" font-size="16" font-weight="700" fill="{C["text"]}">{name} {col}</text>')
        out.append(f'<text x="{x}" y="{y + 86}" font-family="{FONT}" font-size="12" fill="{C["dim"]}">{use}</text>')
    out.append("</svg>")
    return "\n".join(out)


if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    write("icon.svg", icon_svg())
    write("palette.svg", palette_svg())
    if len(sys.argv) >= 3:
        write("banner.svg", banner_svg(sys.argv[1]))
        write("social.svg", social_svg(sys.argv[2]))
