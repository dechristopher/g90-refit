"""Makes the logo in all its forms: web/logo.svg, web/icon.svg, and the one for the start-up screen, patches/boot-head/logo.h, where REFIT stands upright.
The letters are built from strokes. Those for the radio are drawn once more on the grid of its screen, so that all their straight edges are sharp.

  uv run --with shapely --with numpy --with pillow python docs/logo.py
"""
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw
from shapely import affinity
from shapely.geometry import LineString, Polygon, box
from shapely.ops import unary_union

ROOT = Path(__file__).resolve().parent.parent
GOLD = "#f6bb46"


def arc(cx, cy, r, a, b, n=40):
    return [(cx + r * np.cos(t), cy + r * np.sin(t)) for t in np.radians(np.linspace(a, b, n))]


def stroke(points, wide):
    return LineString(points).buffer(wide / 2, cap_style="flat", join_style="mitre", quad_segs=24)


def soft(g, r):
    """With corners that are a little round."""
    return g.buffer(-r, quad_segs=12).buffer(2 * r, quad_segs=12).buffer(-r, quad_segs=12)


def stadium(x0, y0, x1, y1):
    r = (x1 - x0) / 2
    return Polygon(arc(x0 + r, y0 + r, r, 180, 360) + arc(x0 + r, y1 - r, r, 0, 180))


def word(letters, gap):
    x, placed = 0, []
    for shape, wide in letters:
        placed.append(affinity.translate(shape, x))
        x += wide + gap
    return placed, x - gap


# ---- for the page: 200 high ----

def large():
    """The letters of G90 and of REFIT, each with its width."""
    H, W, S = 200, 100, 28
    R, L, M, T, B, C = (W - S) / 2, S / 2, W - S / 2, S / 2, H - S / 2, W / 2                    # the middle of the strokes; and of the letter
    g = unary_union([stroke([(M, 60), (M, T + R)] + arc(C, T + R, R, 0, -180) + [(L, B - R)] + arc(C, B - R, R, 180, 0) + [(M, 92)], S),
                     box(C - 4, 92, W - 1, 92 + S - 3)])
    nine = unary_union([stadium(0, 0, W, 122).difference(stadium(S, S, W - S, 122 - S + 2)),
                        stroke([(M, 50), (M, B - R)] + arc(C, B - R, R, 0, 180) + [(L, 140)], S)])
    zero = stroke([(M, H / 2), (M, B - R)] + arc(C, B - R, R, 0, 180) + [(L, T + R)] + arc(C, T + R, R, 180, 360) + [(M, H / 2 + 1)], S)
    r, bowl, right = 34, 108, 98 - S / 2
    letter_r = unary_union([stroke([(L, T), (right - r, T)] + arc(right - r, T + r, r, -90, 0) + [(right, bowl - r)] + arc(right - r, bowl - r, r, 0, 90)
                                   + [(L, bowl)], S), box(0, 0, S, H), Polygon([(44, bowl), (74, bowl - 4), (100, H), (98 - S - 1, H)])])
    e = unary_union([box(0, 0, S, H), box(0, 0, 78, S - 2), box(0, 87, 68, 87 + S - 2), box(0, H - S + 2, 78, H)])
    f = unary_union([box(0, 0, S, H), box(0, 0, 76, S - 2), box(0, 90, 66, 90 + S - 2)])
    t = unary_union([box(0, 0, 92, S - 2), box(46 - S / 2, 0, 46 + S / 2, H)])
    return [(g, W), (nine, W), (zero, W)], [(letter_r, 100), (e, 78), (f, 76), (box(0, 0, S, H), S), (t, 92)]


def circle(a, b, c):
    """Through three points: its middle and radius."""
    (ax, ay), (bx, by), (cx, cy) = a, b, c
    k = 2 * (ax * (by - cy) + bx * (cy - ay) + cx * (ay - by))
    if abs(k) < 1e-6:
        return None
    a2, b2, c2 = ax * ax + ay * ay, bx * bx + by * by, cx * cx + cy * cy
    u, v = (a2 * (by - cy) + b2 * (cy - ay) + c2 * (ay - by)) / k, (a2 * (cx - bx) + b2 * (ax - cx) + c2 * (bx - ax)) / k
    return u, v, float(np.hypot(ax - u, ay - v))


def outline(ring, tolerance=.035):
    """A ring of many points as lines and arcs."""
    p = [np.array(ring.coords[0])]
    for q in map(np.array, ring.coords[1:-1]):
        if np.hypot(*(q - p[-1])) > .02:
            p.append(q)
    n = len(p)
    far = max(range(n), key=lambda i: np.hypot(*(p[(i + 1) % n] - p[i])))                        # it begins behind the longest line
    p = p[far + 1:] + p[:far + 1]
    p.append(p[0])
    short = lambda v: f"{v:.2f}".rstrip("0").rstrip(".")
    made, i = f"M{short(p[0][0])} {short(p[0][1])}", 0
    while i < n:
        best, bend = i + 1, None
        for j in range(i + 3, min(n, i + 90) + 1):
            c = circle(p[i], p[(i + j) // 2], p[j])
            if not c or c[2] > 400:
                break
            part = p[i:j + 1]
            if max(abs(np.hypot(q[0] - c[0], q[1] - c[1]) - c[2]) for q in part) > tolerance or \
                    max(abs(np.hypot(*((a + b) / 2 - c[:2])) - c[2]) for a, b in zip(part, part[1:])) > .12:
                break
            turned = np.unwrap([np.arctan2(q[1] - c[1], q[0] - c[0]) for q in part])
            if abs(turned[-1] - turned[0]) > np.pi * .999:
                break
            best, bend = j, (short(round(c[2], 1)), int(turned[-1] > turned[0]))
        to = f"{short(p[best][0])} {short(p[best][1])}"
        made += f"A{bend[0]} {bend[0]} 0 0 {bend[1]} {to}" if bend else f"L{to}"
        i = best
    return made + "Z"


def path(shapes):
    return "".join(outline(r) for g in shapes for p in getattr(soft(g, 3), "geoms", [soft(g, 3)]) for r in [p.exterior, *p.interiors])


def for_the_page():
    first, second = large()
    g90, wide = word(first, 17)
    refit, more = word(second, 17)
    start = wide + 46
    line = "M278 64a6 6 0 0 1 12 0V136a6 6 0 0 1-12 0Z"                                          # in the middle of the zero, as on the scope
    (ROOT / "web/logo.svg").write_text(
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {start + more:g} 200" fill-rule="evenodd"><title>G90 Refit</title>'
        f'<path fill="{GOLD}" d="{path(g90)}"/><path fill="#fff" d="{line}{path(affinity.translate(g, start) for g in refit)}"/></svg>\n')
    (ROOT / "web/icon.svg").write_text(
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><title>G90 Refit</title><rect width="64" height="64" rx="14" fill="#1a1a1a"/>'
        f'<rect x="18.5" y="11.5" width="27" height="41" rx="13.5" fill="none" stroke="{GOLD}" stroke-width="9"/>'
        '<path d="M32 26.5v11" stroke="#fff" stroke-width="5" stroke-linecap="round"/></svg>\n')


# ---- for the radio: 110 x 50 pixels ----

H, W, S, GAP, HIGH = 50, 25, 7, 4, 21                            # HIGH: of the letters of REFIT, which reads from the bottom to the top
G90 = 3 * W + 2 * GAP
WIDE = G90 + 6 + HIGH
LINE = box(11, 16, 14, 34)                                       # in the zero


def small():
    R, L, M, T, B, C = (W - S) / 2, S / 2, W - S / 2, S / 2, H - S / 2, W / 2
    g = unary_union([stroke([(M, 15), (M, T + R)] + arc(C, T + R, R, 0, -180) + [(L, B - R)] + arc(C, B - R, R, 180, 0) + [(M, 24)], S),
                     box(12, 23, W, 29)])
    nine = unary_union([stadium(0, 0, W, 31).difference(stadium(S, S, W - S, 25)),
                        stroke([(M, 13), (M, B - R)] + arc(C, B - R, R, 0, 180) + [(L, 35)], S)])
    zero = stadium(0, 0, W, H).difference(stadium(S, S, W - S, H - S))
    r = unary_union([box(0, 0, 3, HIGH), Polygon([(4.2, 12), (7.4, 12), (10.3, HIGH), (6.9, HIGH)]),
                     stroke([(1.5, 1.5), (5.8, 1.5)] + arc(5.8, 4.2, 2.7, -90, 0) + [(8.5, 8.8)] + arc(5.8, 8.8, 2.7, 0, 90) + [(1.5, 11.5)], 3)])
    e = unary_union([box(0, 0, 3, HIGH), box(0, 0, 8, 3), box(0, 9, 7, 12), box(0, HIGH - 3, 8, HIGH)])
    f = unary_union([box(0, 0, 3, HIGH), box(0, 0, 8, 3), box(0, 9, 7, 12)])
    t = unary_union([box(0, 0, 9, 3), box(3, 0, 6, HIGH)])
    return [(soft(shape, .6), W) for shape in (g, nine, zero)], [(r, 10), (e, 8), (f, 8), (box(0, 0, 3, HIGH), 3), (t, 9)]


def cover(shapes, wide, fine=16):
    """How much of each pixel they cover, 0 to 3."""
    picture = Image.new("L", (wide * fine, H * fine))
    draw = ImageDraw.Draw(picture)
    for g in shapes:
        for p in getattr(g, "geoms", [g]):
            for ring, ink in [(p.exterior, 255), *((hole, 0) for hole in p.interiors)]:
                draw.polygon([(x * fine, y * fine) for x, y in ring.coords], fill=ink)
    return np.round(np.asarray(picture).reshape(H, fine, wide, fine).mean((1, 3)) / 85).astype(int)


def for_the_radio():
    """In every row runs of up to 63 pixels: how bright, 0 to 3, in the upper two bits, and how many. 0: G90 is as in the row above."""
    first, second = small()
    letters, long = word(second, 3)
    assert long == H
    upright = [affinity.affine_transform(g, [0, 1, -1, 0, 0, H]) for g in letters]
    level = np.zeros((H, WIDE), int)
    level[:, :G90] = cover(word(first, GAP)[0], G90) + np.pad(cover([LINE], W), ((0, 0), (G90 - W, 0)))
    level[:, -HIGH:] = cover(upright, HIGH)
    code = []
    for y, row in enumerate(level):
        x = 0
        if y and (row[:G90] == level[y - 1, :G90]).all():
            code.append(0)
            x = G90
        while x < WIDE:
            n = 1
            while x + n < WIDE and row[x + n] == row[x] and n < 63:
                n += 1
            code.append(int(row[x]) << 6 | n)
            x += n
    lines = [", ".join(map(str, code[i:i + 32])) for i in range(0, len(code), 32)]
    (ROOT / "patches/boot-head/logo.h").write_text(
        f"/* Made by docs/logo.py: the logo, {WIDE} x {H} pixels. Runs, row by row: how bright, 0 to 3, in the upper two bits, and how many pixels. 0: the first\n"
        f" * {G90} columns, which are G90, are as in the row above. */\nstatic const unsigned char logo[] = {{\n    " + ",\n    ".join(lines) + "};\n")
    return level, len(code)


if __name__ == "__main__":
    for_the_page()
    print(f"the one for the radio has {for_the_radio()[1]} bytes")
