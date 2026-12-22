#!/usr/bin/env python3
"""Turn ANSI terminal output into an SVG "screenshot" (stdlib only).

Block elements and box-drawing characters are drawn as shapes, not glyphs, so charts and
borders are pixel-perfect whatever font the renderer has. Text runs are pinned to the
character grid with textLength.

usage: ansi2svg.py in.ansi out.svg [--title TEXT] [--no-chrome] [--bg HEX] [--lines N]
"""
import re
import sys
from xml.sax.saxutils import escape

CW, LH, FS = 8.43, 17.0, 14  # cell width, line height, font size
FONT = "'MesloLGM Nerd Font Mono', 'MesloLGS Nerd Font Mono', Menlo, 'SF Mono', 'DejaVu Sans Mono', 'Liberation Mono', Consolas, monospace"
BG, FG = "#0d1117", "#c9d1d9"

# 16 base colours (GitHub-dark flavoured)
BASE16 = ["#484f58", "#ff7b72", "#3fb950", "#d29922", "#58a6ff", "#bc8cff", "#39c5cf", "#b1bac4",
          "#6e7681", "#ffa198", "#56d364", "#e3b341", "#79c0ff", "#d2a8ff", "#56d4dd", "#f0f6fc"]


def xterm(n):
    if n < 16:
        return BASE16[n]
    if n >= 232:
        v = 8 + (n - 232) * 10
        return "#%02x%02x%02x" % (v, v, v)
    n -= 16
    lv = [0, 95, 135, 175, 215, 255]
    return "#%02x%02x%02x" % (lv[n // 36], lv[(n // 6) % 6], lv[n % 6])


SGR = re.compile(r"\x1b\[([0-9;]*)m")


def parse(text):
    """-> list of rows, each a list of (ch, fg, bg, bold, underline)."""
    rows = []
    for line in text.split("\n"):
        fg, bg, bold, ul, rev = None, None, False, False, False
        cells, pos = [], 0
        for m in SGR.finditer(line):
            for ch in line[pos:m.start()]:
                cells.append((ch, fg, bg, bold, ul, rev))
            pos = m.end()
            codes = [int(c) if c else 0 for c in m.group(1).split(";")]
            i = 0
            while i < len(codes):
                c = codes[i]
                if c == 0:
                    fg, bg, bold, ul, rev = None, None, False, False, False
                elif c == 1:
                    bold = True
                elif c == 4:
                    ul = True
                elif c == 7:
                    rev = True
                elif c == 22:
                    bold = False
                elif c == 24:
                    ul = False
                elif c == 27:
                    rev = False
                elif 30 <= c <= 37:
                    fg = xterm(c - 30)
                elif 90 <= c <= 97:
                    fg = xterm(c - 90 + 8)
                elif c == 39:
                    fg = None
                elif 40 <= c <= 47:
                    bg = xterm(c - 40)
                elif 100 <= c <= 107:
                    bg = xterm(c - 100 + 8)
                elif c == 49:
                    bg = None
                elif c in (38, 48) and i + 1 < len(codes):
                    if codes[i + 1] == 5 and i + 2 < len(codes):
                        col = xterm(codes[i + 2]); i += 2
                    elif codes[i + 1] == 2 and i + 4 < len(codes):
                        col = "#%02x%02x%02x" % tuple(codes[i + 2:i + 5]); i += 4
                    else:
                        col = None
                    if c == 38:
                        fg = col
                    else:
                        bg = col
                i += 1
        for ch in line[pos:]:
            cells.append((ch, fg, bg, bold, ul, rev))
        rows.append(cells)
    while rows and all(c[0] == " " and c[2] is None for c in rows[-1]):
        rows.pop()
    return rows


LIGHT = set("─│╭╮╰╯")
HEAVY = set("━┃┏┓┗┛")
DOUBLE = set("═║╔╗╚╝")
LOWER = {"▁": 1, "▂": 2, "▃": 3, "▄": 4, "▅": 5, "▆": 6, "▇": 7}


def box(ch, x, y, color):
    w, h = CW, LH
    cx, cy, x1, y1 = x + w / 2, y + h / 2, x + w, y + h
    r = 4.0
    def line(d, sw):
        return f'<path d="{d}" stroke="{color}" stroke-width="{sw}" fill="none" stroke-linecap="butt"/>'
    if ch in LIGHT or ch in HEAVY:
        sw = 1.3 if ch in LIGHT else 2.6
        if ch in "─━":
            return line(f"M{x},{cy} L{x1},{cy}", sw)
        if ch in "│┃":
            return line(f"M{cx},{y} L{cx},{y1}", sw)
        if ch == "╭":
            return line(f"M{cx},{y1} L{cx},{cy+r} Q{cx},{cy} {cx+r},{cy} L{x1},{cy}", sw)
        if ch == "╮":
            return line(f"M{cx},{y1} L{cx},{cy+r} Q{cx},{cy} {cx-r},{cy} L{x},{cy}", sw)
        if ch == "╰":
            return line(f"M{cx},{y} L{cx},{cy-r} Q{cx},{cy} {cx+r},{cy} L{x1},{cy}", sw)
        if ch == "╯":
            return line(f"M{cx},{y} L{cx},{cy-r} Q{cx},{cy} {cx-r},{cy} L{x},{cy}", sw)
        paths = {"┏": f"M{cx},{y1} L{cx},{cy} L{x1},{cy}", "┓": f"M{cx},{y1} L{cx},{cy} L{x},{cy}",
                 "┗": f"M{cx},{y} L{cx},{cy} L{x1},{cy}", "┛": f"M{cx},{y} L{cx},{cy} L{x},{cy}"}
        return line(paths[ch], sw)
    d = 2.0
    sw = 1.2
    if ch == "═":
        return line(f"M{x},{cy-d} L{x1},{cy-d}", sw) + line(f"M{x},{cy+d} L{x1},{cy+d}", sw)
    if ch == "║":
        return line(f"M{cx-d},{y} L{cx-d},{y1}", sw) + line(f"M{cx+d},{y} L{cx+d},{y1}", sw)
    p = {
        "╔": (f"M{cx-d},{y1} L{cx-d},{cy-d} L{x1},{cy-d}", f"M{cx+d},{y1} L{cx+d},{cy+d} L{x1},{cy+d}"),
        "╗": (f"M{cx+d},{y1} L{cx+d},{cy-d} L{x},{cy-d}", f"M{cx-d},{y1} L{cx-d},{cy+d} L{x},{cy+d}"),
        "╚": (f"M{cx-d},{y} L{cx-d},{cy+d} L{x1},{cy+d}", f"M{cx+d},{y} L{cx+d},{cy-d} L{x1},{cy-d}"),
        "╝": (f"M{cx+d},{y} L{cx+d},{cy+d} L{x},{cy+d}", f"M{cx-d},{y} L{cx-d},{cy-d} L{x},{cy-d}"),
    }[ch]
    return line(p[0], sw) + line(p[1], sw)


def render(rows, title, chrome, bg):
    cols = max((len(r) for r in rows), default=1)
    pad, bar = (22, 38) if chrome else (6, 0)
    W = cols * CW + pad * 2
    H = len(rows) * LH + pad * 2 + bar
    out = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{W:.0f}" height="{H:.0f}" viewBox="0 0 {W:.1f} {H:.1f}" font-family="{FONT}" font-size="{FS}">']
    if chrome:
        out.append('<defs><filter id="sh" x="-5%" y="-5%" width="110%" height="115%"><feDropShadow dx="0" dy="6" stdDeviation="10" flood-opacity="0.45"/></filter></defs>')
    out.append(f'<rect width="{W:.1f}" height="{H:.1f}" rx="{12 if chrome else 0}" fill="{bg}"' + (' filter="url(#sh)"' if chrome else '') + '/>')
    if chrome:
        for i, c in enumerate(["#ff5f56", "#ffbd2e", "#27c93f"]):
            out.append(f'<circle cx="{22 + i * 20}" cy="19" r="6" fill="{c}"/>')
        out.append(f'<text x="{W/2:.1f}" y="24" text-anchor="middle" font-family="{FONT}" font-size="13" fill="#8b949e">{escape(title)}</text>')
        out.append(f'<path d="M0 {bar} H{W:.1f}" stroke="#21262d" stroke-width="1"/>')
    x0, y0 = pad, pad + bar
    shapes, texts = [], []
    for ri, cells in enumerate(rows):
        y = y0 + ri * LH
        # backgrounds: merge runs
        i = 0
        while i < len(cells):
            ch, fg, cbg, bold, ul, rev = cells[i]
            eff_bg = (fg or FG) if rev else cbg
            j = i
            while j < len(cells) and ((cells[j][1] or FG) if cells[j][5] else cells[j][2]) == eff_bg:
                j += 1
            if eff_bg:
                shapes.append(f'<rect x="{x0 + i * CW:.2f}" y="{y:.2f}" width="{(j - i) * CW:.2f}" height="{LH}" fill="{eff_bg}"/>')
            i = j
        # glyphs
        run, rstart, rkey = [], 0, None
        def flush():
            nonlocal run, rkey
            if run and rkey:
                txt = "".join(run)
                if txt.strip():
                    fill, bold, ul = rkey
                    texts.append(f'<text x="{x0 + rstart * CW:.2f}" y="{y + LH - 4.5:.2f}" fill="{fill}" textLength="{len(run) * CW:.2f}" lengthAdjust="spacing"'
                                 + (' font-weight="700"' if bold else '') + (' text-decoration="underline"' if ul else '')
                                 + f' xml:space="preserve">{escape(txt)}</text>')
            run, rkey = [], None
        for ci, (ch, fg, cbg, bold, ul, rev) in enumerate(cells):
            color = (cbg or bg) if rev else (fg or FG)
            x = x0 + ci * CW
            if ch == "█":
                flush(); shapes.append(f'<rect x="{x:.2f}" y="{y:.2f}" width="{CW + 0.5:.2f}" height="{LH + 0.6}" fill="{color}"/>'); continue
            if ch in LOWER:
                flush(); hh = LH * LOWER[ch] / 8
                shapes.append(f'<rect x="{x:.2f}" y="{y + LH - hh:.2f}" width="{CW + 0.5:.2f}" height="{hh + 0.3:.2f}" fill="{color}"/>'); continue
            if ch == "░":
                flush(); shapes.append(f'<rect x="{x:.2f}" y="{y:.2f}" width="{CW:.2f}" height="{LH}" fill="{color}" opacity="0.28"/>'); continue
            if ch == "▰":
                flush(); shapes.append(f'<rect x="{x + 0.6:.2f}" y="{y + LH * 0.33:.2f}" width="{CW - 1.2:.2f}" height="{LH * 0.34:.2f}" fill="{color}"/>'); continue
            if ch in LIGHT or ch in HEAVY or ch in DOUBLE:
                flush(); shapes.append(box(ch, x, y, color)); continue
            key = (color, bold, ul)
            if key != rkey:
                flush(); rkey, rstart = key, ci
            run.append(ch)
        flush()
    out += shapes + texts + ["</svg>"]
    return "\n".join(out)


def main(argv):
    if len(argv) < 3:
        print(__doc__); return 2
    src, dst, title, chrome, bg, limit = argv[1], argv[2], "swap-master", True, BG, None
    a = argv[3:]
    while a:
        k = a.pop(0)
        if k == "--title": title = a.pop(0)
        elif k == "--no-chrome": chrome = False
        elif k == "--bg": bg = a.pop(0)
        elif k == "--lines": limit = int(a.pop(0))
    rows = parse(open(src).read())
    if limit:
        rows = rows[:limit]
    open(dst, "w").write(render(rows, title, chrome, bg))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
