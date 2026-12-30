"""Makes memory.md and patches.md, and the maps and diagrams in docs/images, from docs/memory.toml and patches/.

  uv run --with cryptography python docs/maps.py

It builds both units to see how large each patch is, so it needs what the build needs: Xiegu's files and the key.
"""
import functools
import html
import sys
import tomllib
from collections import namedtuple
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT))
import g90fw                                                     # noqa: E402

DOCS, IMAGES = ROOT / "docs", ROOT / "docs/images"
Region = namedtuple("Region", "start end owners what sometimes")
Patch = namedtuple("Patch", "name about size sites places needs")             # sites: in Xiegu's code. places: {function: the patch that has it}

# ---- what there is ----


@functools.cache
def memory():
    return tomllib.loads((DOCS / "memory.toml").read_text())


@functools.cache
def measured(unit):
    """(where the image ends, [Patch]) of this version."""
    sizes = []

    class Watched(g90fw.Linker):
        def add(self, path):
            before = len(self.out)
            names = super().add(path)
            sizes.append((path.parent.name, len(self.out) - before, names))
            return names

    folders, usual = g90fw.all_patches(unit), g90fw.Linker
    g90fw.Linker = Watched
    try:
        image, _ = g90fw.combine(g90fw.stock_for(folders)[1], folders, "local 000000")            # as long as what a build says
    finally:
        g90fw.Linker = usual
    size, home = {name: n for name, n, _ in sizes}, {function: name for name, _, names in sizes for function in names}
    patches = []
    for folder in folders:
        spec, needs = g90fw.spec_of(folder), set()
        if "src" in spec:
            elf = g90fw.compile_hook(folder / spec["src"], unit, "local")
            sections = g90fw.sections_of(elf)
            missing = {s.name for s in g90fw.symbols_of(elf, sections, range(1, len(sections))) if s.section is None}
            needs = {home[name] for name in missing & home.keys()}
        sites = spec.get("site", [])
        patches.append(Patch(folder.name, spec["about"], size.get(folder.name, 0), sum(not isinstance(s["addr"], str) for s in sites),
                             {s["addr"]: home[s["addr"]] for s in sites if isinstance(s["addr"], str)}, needs))
    return g90fw.BASE + len(image), patches


def regions(unit, kind):
    table = memory()[unit][kind]
    out, start = [], table["from"]
    for r in table["regions"]:
        end = measured(unit)[0] if r["to"] == "end" else r["to"]
        out.append(Region(start, end, [r["owner"]] if isinstance(r["owner"], str) else r["owner"], r["what"], r.get("sometimes", False)))
        start = end
    return out


# ---- pictures ----
# SVG by hand, so that nothing has to be installed. A dark card, as on the page: it looks the same whether GitHub is light or dark.

WIDTH, EDGE = 920, 28
BACK, RAISED, LINE, WHITE, TEXT, SOFT = "#1a1a1a", "#212121", "#383838", "#ffffff", "#d1d5db", "#9ca3af"
XIEGU, REFIT, STACK, INK = "#6b7280", "#d28e05", "#338ced", "#1a1a1a"
FONT, MONO = "-apple-system, 'Segoe UI', Helvetica, Arial, sans-serif", "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"
KINDS = {"xiegu": ("Xiegu", XIEGU, WHITE), "refit": ("Refit", REFIT, INK), "sometimes": ("Refit, at certain times", "url(#sometimes)", WHITE),
         "stack": ("stack", STACK, INK), "bootloader": ("bootloader", "url(#boot)", WHITE), "free": ("free", RAISED, SOFT)}


def kind_of(r):
    owner = r.owners[0]
    return owner.lower() if owner in ("Xiegu", "Refit", "bootloader", "stack", "free") else "sometimes" if r.sometimes else "refit"


def width_of(text, size, mono=False):
    """Near enough for a sans serif font: narrow letters count less."""
    return size * (.602 * len(text) if mono else sum(.3 if c in "iljtfrI.,:;'|()! " else .86 if c in "mwMW" else .66 if c.isupper() else .565 for c in text))


class Picture:
    def __init__(self, title, about):
        self.parts, self.y, self.title, self.about, self.kinds = [], 0, title, about, []
        self.text(EDGE, 40, title, 17, WHITE, weight=600)
        self.text(EDGE, 60, about, 12.5, SOFT)
        self.y = 84

    def add(self, part):
        self.parts.append(part)

    def text(self, x, y, text, size=12, fill=TEXT, anchor="start", mono=False, weight=400):
        self.add(f'<text x="{x:.1f}" y="{y:.1f}" font-size="{size}" fill="{fill}"' + (f' text-anchor="{anchor}"' if anchor != "start" else "")
                 + (f' font-family="{MONO}"' if mono else "") + (f' font-weight="{weight}"' if weight != 400 else "") + f">{html.escape(text)}</text>")

    def box(self, x, y, w, h, fill, radius=3, stroke=None):
        self.add(f'<rect x="{x:.1f}" y="{y:.1f}" width="{max(w, 1):.1f}" height="{h:.1f}" rx="{min(radius, max(w, 1) / 2):.1f}" fill="{fill}"'
                 + (f' stroke="{stroke}"' if stroke else "") + "/>")

    def line(self, points, colour=SOFT, width=1, arrow=False, dashed=False):
        self.add(f'<path d="{points}" fill="none" stroke="{colour}" stroke-width="{width}"' + (f' marker-end="url(#arrow{"-white" if colour == WHITE else ""})"' if arrow else "")
                 + (' stroke-dasharray="6 4"' if dashed else "") + "/>")

    def block(self, x, y, w, h, kind, gap=2):
        """A region: 2 px of the card stay between two of them."""
        if kind not in self.kinds:
            self.kinds.append(kind)
        gap = min(gap, w / 3)
        self.box(x, y, w - gap, h, KINDS[kind][1], stroke=LINE if kind == "free" and w > 6 else None)

    def legend(self):
        x = EDGE
        for kind in (k for k in KINDS if k in self.kinds):
            name, fill, _ = KINDS[kind]
            self.box(x, self.y + 1, 11, 11, fill, 2, LINE if kind == "free" else None)
            self.text(x + 17, self.y + 11, name, 12, TEXT)
            x += 17 + width_of(name, 12) + 24
        self.y += 30

    def svg(self):
        self.y += 6
        return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {WIDTH} {self.y:.0f}" width="{WIDTH}" height="{self.y:.0f}" role="img" '
                f'aria-label="{html.escape(self.title)}" font-family="{FONT}">\n<title>{html.escape(self.title)}. {html.escape(self.about)}</title>\n<defs>'
                f'<pattern id="sometimes" width="7" height="7" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><rect width="7" height="7" fill="#3a2c0c"/>'
                f'<rect width="2.4" height="7" fill="{REFIT}"/></pattern>'
                f'<pattern id="boot" width="7" height="7" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><rect width="7" height="7" fill="#2b2b2b"/>'
                f'<rect width="1.6" height="7" fill="#3f4349"/></pattern>'
                + "".join(f'<marker id="{name}" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto-start-reverse">'
                          f'<path d="M0 0L8 4L0 8z" fill="{fill}"/></marker>' for name, fill in (("arrow", SOFT), ("arrow-white", WHITE))) + '</defs>\n'
                f'<rect width="{WIDTH}" height="{self.y:.0f}" rx="12" fill="{BACK}"/>\n' + "\n".join(self.parts) + "\n</svg>\n")


def bytes_(n):
    return f"{n:,} bytes" if n < 1024 else f"{n / 1024:.0f} KB" if n >= 10240 or n % 1024 == 0 else f"{n / 1024:.1f} KB"


def name_of(r):
    return {"Xiegu": "Xiegu", "Refit": "Refit", "bootloader": "bootloader", "stack": "stack", "free": "free"}.get(r.owners[0]) or r.owners[0]


def bar(p, found, names, height=40):
    """All of a memory, to scale. names: {start: what is written into the block}. Returns the function from an address to its x."""
    start, end = found[0].start, found[-1].end
    x = lambda address: EDGE + (address - start) * (WIDTH - 2 * EDGE) / (end - start)
    last = -100
    for r in found:
        w, kind = x(r.end) - x(r.start), kind_of(r)
        p.block(x(r.start), p.y, w, height, kind)
        name, size = names.get(r.start, name_of(r)), bytes_(r.end - r.start)
        ink = KINDS[kind][2]
        inset = 8 if w > 60 else 5
        if w > width_of(name, 12.5) + 2 * inset and kind != "sometimes":
            p.text(x(r.start) + inset, p.y + 17, name, 12.5, ink, weight=600)
            if w > width_of(size, 11) + 2 * inset:
                p.text(x(r.start) + inset, p.y + 32, size, 11, ink)
        if x(r.start) - last > 78 and x(r.start) < WIDTH - EDGE - 72:
            p.text(x(r.start), p.y + height + 15, f"{r.start:#010x}", 10, SOFT, mono=True)
            last = x(r.start)
    p.y += height + 24
    return x


def magnifier(p, x, start, end, height=30):
    """From a part of the last bar to the full width below it."""
    top, low = p.y - 24, p.y + height
    p.add(f'<path d="M{x(start):.1f} {top}L{EDGE} {low}H{WIDTH - EDGE}L{x(end):.1f} {top}z" fill="{WHITE}" fill-opacity=".05"/>')
    p.y = low


def pages(p, found, start, page, names):
    """The pages of a flash, side by side, each to scale and with words below it."""
    count = (found[-1].end - start) // page
    w = (WIDTH - 2 * EDGE) / count
    for r in (r for r in found if r.end > start):
        at = max(r.start, start)
        while at < r.end:
            n, until = (at - start) // page, min(r.end, start + ((at - start) // page + 1) * page)
            left = EDGE + n * w + (at - start) % page * (w - 8) / page
            p.block(left, p.y, (until - at) * (w - 8) / page, 34, kind_of(r), 1)
            at = until
    for n in range(count):
        p.text(EDGE + n * w, p.y + 50, f"{start + n * page:#010x}", 10, SOFT, mono=True)
        for i, line in enumerate(names[n].split("\n")):
            p.text(EDGE + n * w, p.y + 68 + 15 * i, line, 11.5, TEXT)
    p.y += 68 + 15 * max(len(n.split("\n")) for n in names) + 8


def grid(p, found, start, end, title, row=32):
    """Every byte of a small part, 32 in a row, as in a hex dump. What is too narrow for its name has a number, which is explained below."""
    p.text(EDGE, p.y + 10, title, 13, WHITE, weight=600)
    p.y += 22
    left, high, notes = EDGE + 86, 27, []
    cell = (WIDTH - EDGE - left) / row
    first = start - start % row
    for at in range(first, end, row):
        p.text(EDGE, p.y + (at - first) // row * (high + 3) + 17, f"{at:#010x}", 10, SOFT, mono=True)
    for r in found:
        pieces, at = [], max(r.start, first)
        last = min(r.end, first + -(-(end - first) // row) * row)
        while at < last:
            until = min(last, at - at % row + row)
            pieces.append((at, until))
            at = until
        for at, until in pieces:
            p.block(left + (at - first) % row * cell, p.y + (at - first) // row * (high + 3), (until - at) * cell, high, kind_of(r))
        if not pieces or r.owners == ["free"] or r.owners == ["Xiegu"]:
            continue
        at, until = max(pieces, key=lambda s: s[1] - s[0])
        name, ink = r.owners[0].removesuffix("-head").removesuffix("-main"), INK if kind_of(r) == "refit" else WHITE
        middle, y = left + ((at - first) % row + (until - at) / 2) * cell - 1, p.y + (at - first) // row * (high + 3) + 18
        if kind_of(r) == "sometimes":
            continue
        if width_of(name, 11) + 4 > (until - at) * cell:
            notes.append(name)
            name = str(len(notes))
        p.text(middle, y, name, 11, ink, "middle", weight=600)
    p.y += -(-(end - first) // row) * (high + 3) + 14
    if notes:
        p.text(left, p.y, "    ".join(f"{n} {name}" for n, name in enumerate(notes, 1)).replace("    ", "   ·   "), 11.5, TEXT)
        p.y += 14
    p.y += 14


def labels(p, x, found, y):
    """Names above a bar, on as many levels as they need, each with a line to its region."""
    levels, places = [], []
    for r in found:
        name = r.owners[0].removesuffix("-main")
        at, w = x(r.start), width_of(name, 11.5)
        left = min(at, WIDTH - EDGE - w)
        level = next((n for n, end in enumerate(levels) if left > end + 10), len(levels))
        levels[level:level + 1] = [left + w]
        places.append((name, at + min(3, (x(r.end) - at) / 2), left, level))
    top = y + 14 * len(levels) + 4
    for name, at, left, level in places:
        p.line(f"M{at:.1f} {top + 4}V{y + 14 * level + 3:.1f}", "#565b63")
        p.box(left - 2, y + 14 * level - 8, width_of(name, 11.5) + 6, 13, BACK, 0)
        p.text(left, y + 14 * level + 2, name, 11.5, TEXT)
    return top + 6


def head_flash():
    found = regions("head", "flash")
    p = Picture("Head unit: 256 KB of flash", "Flashing erases everything from 0x08004000 up to 0x0803e000. The four pages after that stay.")
    x = bar(p, found, {0x08000000: "boot", 0x08004000: "Xiegu's firmware V1.81", 0x08024630: "Refit", 0x0803C800: "", 0x0803D800: ""})
    magnifier(p, x, 0x0803C800, 0x08040000)
    pages(p, found, 0x0803C800, 0x800, ["not used", "not used", "callsign\n(erased when\nyou flash)", "settings, and\nours behind\nthem", "menu words,\nand our log",
                                        "CW messages,\ncopy of the\ncallsign", "memory\nchannels"])
    p.legend()
    return p


def head_ram():
    found = regions("head", "ram")
    p = Picture("Head unit: 48 KB of RAM", "The patches keep small variables in two places. The striped part is in use only while a picture moves, or while the SWR sweep is open.")
    x = bar(p, found, {0x20000000: "Xiegu's variables"})
    magnifier(p, x, 0x20008854, 0x20008968, 26)
    p.y += 12
    grid(p, found, 0x20008840, 0x20008968, "Cleared when the radio starts")
    grid(p, found, 0x200097C0, 0x200098C0, "Not cleared, so each patch sets its own before it reads it")
    p.legend()
    return p


def main_flash():
    p = Picture("Main unit: 1 MB of flash", "The upper half is empty in the stock firmware. Calibration and the memory of the antenna tuner are in a separate EEPROM.")
    bar(p, regions("main", "flash"), {0x08000000: "", 0x08004000: "Xiegu's V1.81", 0x0802F2E0: "Refit", 0x08080000: "voice 1", 0x080A0000: "voice 2",
                                      0x080C0000: "voice 3", 0x080E0000: "voice 4"})
    p.y += 8
    p.legend()
    return p


def main_ram():
    found = regions("main", "ram")
    p = Picture("Main unit: 192 KB of RAM, and 64 KB more", "Room for the large tables: the zoom, the decoder and the noise reduction.")
    x = bar(p, found, {0x20000000: "Xiegu's variables", 0x20014800: "noise", 0x20018000: "zoom", 0x20021000: "decoder"})
    magnifier(p, x, 0x2002C500, 0x20030000)
    small = [r for r in found if r.start >= 0x2002C500]
    x = lambda address: EDGE + (address - 0x2002C500) * (WIDTH - 2 * EDGE) / (0x20030000 - 0x2002C500)
    p.y = labels(p, x, [r for r in small if r.owners != ["free"]], p.y + 12)
    for r in small:
        p.block(x(r.start), p.y, x(r.end) - x(r.start), 28, kind_of(r))
    for address in (0x2002C500, 0x2002D000, 0x2002E000, 0x2002F000):
        p.text(x(address), p.y + 43, f"{address:#010x}", 10, SOFT, mono=True)
    p.y += 70
    p.text(EDGE, p.y + 10, "In front of the heap, from 0x2000db30: 288 bytes that are cleared when the radio starts", 13, WHITE, weight=600)
    p.y += 22
    bar(p, [r for r in found if 0x2000DB30 <= r.start < 0x2000DC50], {0x2000DB30: "keyer", 0x2000DC08: "", 0x2000DC0C: "qsk", 0x2000DC18: "sidetone", 0x2000DC30: "stuck"})
    p.y += 14
    p.text(EDGE, p.y + 10, "RAM that only the processor can reach. Xiegu's firmware does not use it", 13, WHITE, weight=600)
    p.y += 22
    w = (WIDTH - 2 * EDGE) * 64 / 192
    p.block(EDGE, p.y, w, 40, "refit")
    p.text(EDGE + 8, p.y + 17, "voice", 12.5, INK, weight=600), p.text(EDGE + 8, p.y + 32, "64 KB", 11, INK)
    p.text(EDGE, p.y + 55, "0x10000000", 10, SOFT, mono=True)
    p.y += 76
    p.legend()
    return p


def two_units():
    """The processors, the cable between them, and what each one has to do in time."""
    p = Picture("Two units, two firmware files", "They only have a serial line between them. Neither can see the memory of the other.")
    w, y = 330, p.y
    right = WIDTH - EDGE - w
    rows = {EDGE: ("Head unit", "Cortex-M3 at 72 MHz · 48 KB of RAM · screen, knobs, keys",
                   (("Timer interrupt, 2,000 times a second", "knobs, the link, the backlight"), ("Main loop", "keys, menus, the picture: 30 ms every 85 ms"),
                    ("Power-fail interrupt, below 2.9 V", "saves the settings, if the power lasts"))),
            right: ("Main unit", "Cortex-M4F · 256 KB of RAM · the radio itself",
                    (("Audio interrupt, every 667 µs", "about 65 % of the time is used, up to 82 %"), ("Timer interrupt, every millisecond", "the link, the CW keyer"),
                     ("Main loop", "tuning, receive or transmit, the antenna tuner")))}
    for x, (name, about, jobs) in rows.items():
        p.box(x, y, w, 212, RAISED, 8, LINE)
        p.text(x + 16, y + 27, name, 15, WHITE, weight=600), p.text(x + 16, y + 46, about, 11.5, SOFT)
        for i, (job, words) in enumerate(jobs):
            p.box(x + 16, y + 62 + 48 * i, 3, 34, REFIT, 1)
            p.text(x + 28, y + 76 + 48 * i, job, 12.5, WHITE, weight=600), p.text(x + 28, y + 92 + 48 * i, words, 11.5, TEXT)
    middle, a, b = WIDTH / 2, EDGE + w + 8, right - 8
    p.text(middle, y + 62, "settings and keys", 12.5, WHITE, "middle", weight=600)
    p.line(f"M{a} {y + 74}H{b}", SOFT, 1.5, True)
    p.text(middle, y + 92, "96 bytes, every 28 ms", 11.5, TEXT, "middle")
    p.text(middle, y + 136, "spectrum and state", 12.5, WHITE, "middle", weight=600)
    p.line(f"M{b} {y + 148}H{a}", SOFT, 1.5, True)
    p.text(middle, y + 166, "372 bytes, every 85 ms", 11.5, TEXT, "middle")
    p.y = y + 232
    return p


def one_patch():
    """The question at the first start, as it is: a site in Xiegu's code, a call back into it, and a site in a function of ours."""
    p = Picture("How a patch gets into the firmware", "The code of all patches is behind Xiegu's. A site is a place where an instruction becomes a jump to it.")
    y, h, code = p.y + 26, 112, lambda x, y, w, text: (p.box(x, y, w, 20, INK, 3), p.text(x + 8, y + 14, text, 11, WHITE, mono=True))
    a, b, c, d, e = EDGE, 388, 612, 672, WIDTH - EDGE
    for x, end, kind, name in ((a, b, "xiegu", "Xiegu's firmware V1.81"), (b, c, "refit", "power-head"), (c, d, "refit", "..."),
                                      (d, e - 46, "refit", "menu-head"), (e - 46, e, "free", "free")):
        p.block(x, y, end - x, h, kind)
        p.text(x + 10, y + 21, name, 12.5, KINDS[kind][2], weight=600)
    code(a + 14, y + 36, 250, "0x08009414  bl main_loop_once"), code(a + 14, y + 76, 250, "0x0800d2b8  the main loop")
    code(b + 14, y + 36, 146, "main_loop_once()"), code(b + 14, y + 76, 146, "started()")
    code(d + 14, y + 36, 124, "first_start()")
    number = lambda x, y, n: (p.add(f'<circle cx="{x}" cy="{y}" r="9" fill="{WHITE}"/>'), p.text(x, y + 4, str(n), 11.5, INK, "middle", weight=600))
    p.line(f"M{a + 232} {y + 34}V{y - 20}H{b + 126}V{y + 34}", WHITE, 1.5, True), number(b - 24, y - 20, 1)
    p.line(f"M{b + 12} {y + 50}H{b - 40}V{y + 86}H{a + 267}", WHITE, 1.5, True), number(b - 40, y + 68, 2)
    p.line(f"M{b + 87} {y + 98}V{y + h + 20}H{d + 76}V{y + 59}", WHITE, 1.5, True), number((c + d) / 2, y + h + 20, 3)
    p.y = y + h + 58
    for n, words in enumerate(("A site in patch.toml: the call of the main loop now goes to power-head. The build tool first checks that the old bytes are there.",
                               "power-head calls the main loop itself. AT(address) in direct.h gives a function of Xiegu's a name.",
                               "started() does nothing in power-head. A site of menu-head, with the name instead of an address, makes it jump to first_start()."), 1):
        number(EDGE + 9, p.y - 4, n), p.text(EDGE + 28, p.y, words, 12.5, TEXT)
        p.y += 25
    p.y -= 4
    return p


PICTURES = {"map-head-flash": head_flash, "map-head-ram": head_ram, "map-main-flash": main_flash, "map-main-ram": main_ram, "two-units": two_units, "one-patch": one_patch}

# ---- tables ----

MADE = "<!-- Made by docs/maps.py from docs/memory.toml and patches/. Change those, and run it again. -->\n"


def owners(r):
    return ", ".join(f"`{o}`" if o.endswith(("-head", "-main")) else o for o in r.owners) + (" (at certain times)" if r.sometimes else "")


def memory_page():
    text = [MADE, "# Memory maps", "", "Who has which part of the memory, in both units. [architecture.md](architecture.md) explains how the parts work together.", "",
            "If your patch needs memory, take a free region in [memory.toml](memory.toml) and run `uv run --with cryptography python docs/maps.py`. `tests/test_memory.py` compares the table with the",
            "sources. It finds an address that nobody has claimed, and a structure that is larger than its region.", ""]
    pictures = {("head", "flash"): "map-head-flash", ("head", "ram"): "map-head-ram", ("main", "flash"): "map-main-flash", ("main", "ram"): "map-main-ram"}
    for unit in memory():
        for kind, table in memory()[unit].items():
            text += [f"## {table['name']}", ""]
            if (unit, kind) in pictures:
                text += [f"![Map: {table['name'].lower()}](images/{pictures[unit, kind]}.svg)", ""]
            text += ["| From | To | Size | Owner | What |", "|---|---|---:|---|---|"]
            text += [f"| `{r.start:#010x}` | `{r.end - 1:#010x}` | {r.end - r.start:,} | {owners(r)} | {r.what} |" for r in regions(unit, kind)]
            text += [""]
    return "\n".join(text)


def patches_page():
    text = [MADE, "# All patches", "", "In the order in which the build tool applies them. [architecture.md](architecture.md) explains the columns, and [findings.md](findings.md) describes what each patch does and how it was tested.", "",
            "- **Bytes:** what the patch adds behind the firmware. In the head, code and texts that an earlier patch has already are not added again, so a different order gives different numbers.",
            "- **Sites:** how many places it changes in Xiegu's firmware.",
            "- **Replaces:** functions of earlier patches that it replaces.",
            "- **Uses:** patches whose functions it calls. They must come before it."]
    for unit, name in (("head", "Head unit"), ("main", "Main unit")):
        found = measured(unit)[1]
        text += ["", f"## {name}: {len(found)} patches, {sum(p.size for p in found):,} bytes", "", "| Patch | Bytes | Sites | Replaces | Uses | Purpose |", "|---|---:|---:|---|---|---|"]
        for p in found:
            places = ", ".join(f"`{function}` in {home}" for function, home in p.places.items())
            needs = ", ".join(q.name for q in found if q.name in p.needs - set(p.places.values()))
            text.append(f"| `{p.name}` | {p.size:,} | {p.sites or ''} | {places} | {needs} | {p.about} |")
    return "\n".join(text) + "\n"


def documents():
    return {"memory.md": memory_page(), "patches.md": patches_page()}


if __name__ == "__main__":
    for name, text in documents().items():
        (DOCS / name).write_text(text)
    for name, make in PICTURES.items():
        (IMAGES / f"{name}.svg").write_text(make().svg())
    print(*(f"docs/{name}" for name in documents()), *(f"docs/images/{name}.svg" for name in PICTURES), sep="\n")
