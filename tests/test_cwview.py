"""CW Focus: the head unit's own screen for CW."""
import re
import struct
from pathlib import Path

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_R0, UC_HOOK_CODE, Head
from screen import LARGE, SMALL, cell, letters, text
from test_define import Two
from test_keyer import HEAD
from test_xit import DIAL, FUNC_KEY, Desk

CW, CWR, AM, USB = 4, 5, 2, 1
CW_VIEW, VIEW, STATE, RING = 0x2000894B, 0x20008958, 0x20006DC8, 0x20005A5C
FLAGS, REDRAW, TICKS, KEYS_UP, SELECTED = SETTINGS + 0x24, 0x200071A4, 0x200055D4, 0, 0x200071A8
LOCK, SPLIT, PHONES, NB, TUNER, MEMORY, TUNING, BREAK_IN, DECODER = 1, 2, 4, 0x10, 0x20, 0x40, 0x2000, 0x10000, 0x100000
ANSWER, NOT_YET, WAIT = 1 << 27, 0x7FF, object()


class Focus(Two):
    """A radio that shows it, with frames as the main unit sends them."""

    def __init__(self, on=1, big=1, decoder=True, on_filter=0, on_volume=0, simple=1, mode=CW, rit=0, xit=0, bits=0, **kw):
        kw.setdefault("freq", 14_061_500), kw.setdefault("pitch", 600)
        self.off, self.said, self.own, self.line, self.version, self.tx, self.data, self.playing = None, 0, 0, "", 0x1123, 0, {}, 0
        self.levels, self.now = np.full(160, 4), 5000
        super().__init__(on_filter, on_volume, simple, **kw)
        for vfo in 0, 1:
            self.h.write(SETTINGS + 16 * vfo + 9, bytes([mode]))
        self.h.write(CW_VIEW, bytes([on | 2 * big if on < 2 else on])), self.h.write(SETTINGS + 0x54, struct.pack("<hh", rit, 2 * xit))
        self.flag(DECODER, decoder), self.flag(bits)
        self.frame()

    def flag(self, bits, on=True):
        word = self.h.word(FLAGS)
        self.h.write(FLAGS, struct.pack("<I", word | bits if on else word & ~bits))

    def send(self, **data):
        """The next frame arrives: its bytes are where the interrupt leaves them."""
        self.data.update(data)
        d = {"signal": 0xB0, "power": 100 if self.tx else 0, "swr": 3 if self.tx else 0, "volts": 132, **self.data}
        reply = 0
        if self.version >= 0x1123 or 0x200 <= self.version < 0x1000:
            reply = (self.said & 31) << 15 | self.own << 20                      # off: None = there is no station, WAIT = it cannot tell yet
            reply |= NOT_YET << 4 if self.off is WAIT else ANSWER | (0 if self.off is None else self.off + 1024) << 4
        elif self.version > 0x181 and self.off is not WAIT:
            reply = ANSWER | (0 if self.off is None else self.off + 1024) << 4
        reply |= self.playing
        h = self.h
        h.write(0x200056A8, np.asarray(self.levels, "<u2").tobytes()), h.write(0x20005688, b"\0" * 4)
        h.write(0x20005678, struct.pack("<BBBBHHI", d["signal"], d["power"], d["swr"], d["volts"],
                                        0x20 * bool(self.tx) | d.get("alc", 0) << 8, self.version,
                                        reply | (1 << 30 if self.tx else 0)))
        h.write(0x2000568C, self.line.rjust(27).encode("latin1") + b"\0"), h.write(0x200071C7, bytes([bool(self.tx)]))
        h.write(0x20000334, b"\1")

    def frame(self, n=1, **data):
        for _ in range(n):
            self.now += 170
            self.h.write(TICKS, self.now), self.send(**data), self.h.call(0x0800D2B8)
        return self

    def hear(self, text, own=False, at_once=1):
        """The decoder in the main unit finds these, so many in a frame."""
        for i in range(0, len(text), at_once):
            for c in text[i:i + at_once]:
                self.line, self.said, self.own = (self.line + c)[-27:], self.said + 1, (self.own << 1 | own) & 127
            self.frame()
        return self

    def rest(self, ms):
        self.now += 2 * ms
        self.h.write(TICKS, self.now), self.wait(2 * ms)

    @property
    def picture(self):
        return self.h.lcd.copy()

    @property
    def in_view(self):
        return self.h.read(VIEW, 1)[0]


# ---- reading the screen ----

BLACK, WHITE, GREEN, AMBER, RED, BLUE, GRAY, DIM = 0, 0xFFFFFF, 0x00FF00, 0x00BFFF, 0x4040FF, 0xFFCC66, 0x928C8C, 0x4A4646
TILE_ON, TILE_MIND, PAPER, TITLE = 0x227000, 0x00548C, 0x181010, 0xBEB0AA
TINY = (0x08023788, 4, 6)
LEFT, RIGHT, TOP = 19, 147, 46
squeezed = lambda x: (129 * (x - 80) + 80) // 160 + 64


def same(value, colour):
    """A color of the screen, and one as 0xBBGGRR: stock rounds it, and we cut it off."""
    return value is not None and all(abs((value >> at & (1 << n) - 1) - (colour >> by & 255) / 255 * ((1 << n) - 1)) <= 1
                                     for at, n, by in ((11, 5, 16), (5, 6, 8), (0, 5, 0)))


def at(d, x, y, count, font=SMALL, ink=None, paper=BLACK):
    """The text that is there. All of it has to have these colors."""
    said, inks, papers = text(d.h.lcd, x, y, count, font)
    assert all(same(p, paper) for p in papers) and len(inks) <= 1 and (ink is None or not inks or same(*inks, ink)), (said, inks, papers)
    return said


def corner(d, y, count, font, ink=None):
    return at(d, 147 - count * font[1], y, count, font, ink).strip()


strength = lambda d, ink=WHITE: corner(d, 12, 6, LARGE, ink)
first_row = lambda d, ink=None: corner(d, 27, 8, SMALL, ink)
second_row = lambda d, ink=None: corner(d, 35, 8, SMALL, ink)


def written(d):
    """The two lines of text: [(what it says, {a letter's number: its color}, which are underlined)], and where the next letter comes."""
    lines, cursor = [], None
    for y in 98, 113:
        part = d.h.lcd[y:y + 15, 20:148].copy()
        for i in range(16):
            mark = part[11:13, 8 * i:8 * i + 8]
            if y == 113 and mark[:, 1:7].all() and not mark[:, 0].any() and not part[:11, 8 * i:8 * i + 8].any():
                assert cursor is None
                cursor, mark[:] = i, 0
        cells = [cell(part[:14], 8 * i, 0, LARGE) for i in range(16)]
        assert all(paper == 0 for _, _, paper in cells)
        under = [bool(part[14, 8 * i:8 * i + 7].any()) for i in range(16)]
        lines.append(("".join(c for c, _, _ in cells).rstrip(), {i: ink for i, (c, ink, _) in enumerate(cells) if c != " "}, under))
    return lines, cursor


def words(d):
    return [said for said, _, _ in written(d)[0]]


def readout(d):
    """(name, value without its spaces, bar or the filter's two ends) if the corner shows what has just been changed, else None. bar: where the
    mark is, 0 to 42, and how much of it is green."""
    part = d.h.lcd[12:26, 97:147]
    inks = {int(v) for v in np.unique(part)} - {0}
    if len(inks) != 1 or not same(*inks, GREEN):
        return None
    found = []
    for n, m in [(n, 0) for n in range(1, 7)] + [(n, m) for m in range(1, 5) for n in range(1, 7)]:                 # large, and behind it small
        for gap in (0, 1) if m else (0,):
            x = 50 - 6 * m - gap - 8 * n
            if x < 0 or part[:, :x].any() or (m and (part[:5, 50 - 6 * m:].any() or part[13, 50 - 6 * m:].any())):
                continue
            try:
                number, unit = text(part, x, 0, n, LARGE)[0], text(part, 50 - 6 * m, 5, m, SMALL)[0]
            except AssertionError:
                continue
            if number.strip() == number and unit.strip() == unit and (not m or number[-1].isdigit()):
                found.append(number + unit)
    for font in SMALL, TINY:
        for n in range(1, 50 // font[1] + 1) if not found else ():
            x = 50 - font[1] * n
            if part[:, :x].any() or part[font[2]:].any():
                continue
            try:
                found.append(text(part, x, 0, n, font)[0])
            except AssertionError:
                pass
    assert found, "nothing that can be read"
    row, below = d.h.lcd[38, 97:147], corner(d, 35, 12, TINY) if same(int(d.h.lcd[35:43, 97:147].max()), GRAY) else None
    if below is None and row.any():
        mark = [x for x in range(50) if same(int(row[x]), WHITE)]
        assert mark[1] == mark[0] + 1 and len(mark) == 2 and not row[:6].any()
        below = mark[0] - 6, sum(same(int(v), GREEN) for v in row)
    return first_row(d, GREEN), found[0].replace(" ", ""), below


def card(d):
    """(title, value, what is below it or None, their colour) of the window over the waterfall. None = there is no window."""
    lcd = d.h.lcd
    if not same(int(lcd[52, 60]), PAPER) or not same(int(lcd[88, 60]), PAPER):
        return None
    assert not lcd[49, 35:133].any() and not lcd[90, 35:133].any() and not lcd[49:91, 35].any() and not lcd[49:91, 132].any()
    for y in 49, 55:
        found = []
        for top, font, count in ((y + 4, SMALL, 15), (y + 14, LARGE, 11), (y + 30, SMALL, 15)):
            row = lcd[top:top + font[2], 38:130] != lcd[52, 60]
            for n in range(1, count + 1) if row.any() else ():
                x = (38 + 130 - font[1] * n) // 2
                if row[:, :x - 38].any() or row[:, x - 38 + font[1] * n:].any():
                    continue
                try:
                    said, ink, _ = text(lcd, x, top, n, font)
                except AssertionError:
                    continue
                found.append((said.strip(), *ink))
                break
        if len(found) == (3 if y == 49 else 2):
            break
    (title, ink), (value, colour), *below = found
    assert same(ink, TITLE) and all(same(c, AMBER) or same(c, GREEN) or same(c, RED) for c in (colour,)) and all(c == colour for _, c in below)
    return title, value, below[0][0] if below else None, next(name for name in (GREEN, AMBER, RED) if same(colour, name))


def whole(d):
    """Nothing is on the screen that is not there after painting all of it again."""
    before = d.picture
    d.h.write(STATE, b"\0"), d.h.call(0x0800C170)
    wrong = np.argwhere(before != d.h.lcd)
    assert not len(wrong), f"{len(wrong)} pixels, rows {wrong[:, 0].min()}-{wrong[:, 0].max()}, columns {wrong[:, 1].min()}-{wrong[:, 1].max()}"


# ---- when it is there ----

PLAIN = tuple(n for n in HEAD if n not in ("scroll-head", "menu-head"))
WITHOUT = tuple(n for n in PLAIN if n not in ("cwview-head", "vfo-head"))


@pytest.mark.parametrize("on,mode", [(0, CW), (0, CWR), (1, AM), (1, USB)])
def test_nothing_changes_when_it_is_off_or_in_other_modes(on, mode):
    """The same as a firmware that does not have it, picture by picture."""
    pictures = []
    for patches in PLAIN, WITHOUT:
        d, seen = Focus.__new__(Focus), []
        d.patches = patches
        d.__init__(on, on_filter=3, mode=mode, rit=30, bits=NB)
        rng = np.random.default_rng(3)
        look = lambda: seen.append(d.picture)
        for act in (lambda: d.hear("CQ CQ DE K1ABC", at_once=3), lambda: d.filter(3), lambda: d.rest(16000), lambda: d.volume(-4),
                    lambda: d.press(0x102), lambda: d.filter(-3), lambda: d.turn(40), lambda: d.rest(5000)):
            act(), look()
            d.levels = rng.integers(0, 37, 160)
            d.frame(3), look()
        d.tx = 1
        d.frame(3), look()
        d.tx = 0
        seen.append(d.h.read(REDRAW, 4)), d.h.write(0x20000286, b"\0\0"), d.passes(1), look()
        assert not d.in_view and d.h.read(0x20008875, 1) == b"\0"    # and the main unit is not asked for anything
        pictures.append(seen)
    for n, (a, b) in enumerate(zip(*pictures)):
        assert (a == b) if isinstance(a, bytes) else (a == b).all(), n


def test_the_screen_follows_the_mode():
    """CW and CWR look like this, and each of the others as in a radio where it is off."""
    d, plain = Focus(), Focus(0)
    for mode in (CWR, AM, CW, USB, CWR, CW, 6, CW):
        for each in d, plain:
            each.h.write(SETTINGS + 9, bytes([mode])), each.h.write(REDRAW, each.h.word(REDRAW) | 0x12F)
            each.frame(2)
            each.h.write(0x20005A5C, b"\0" * 0x12C0), each.frame(3)
        assert d.in_view == (mode in (CW, CWR))
        if not d.in_view:
            assert (d.picture == plain.picture).all(), mode
            assert d.h.read(0x20008875, 1) == b"\0"
        else:
            assert at(d, 30, 2, 3, ink=GRAY) == ("CWR" if mode == CWR else "CW ") and d.h.read(0x20008875, 1) == b"\1"
            whole(d)


def test_the_menu_switches_it_on_and_off():
    from test_menu import CLOSE, go, knob
    d = Focus(0)
    d.system(go("CW Focus"), knob(1), CLOSE)
    d.frame()
    assert d.in_view and at(d, 51, 2, 5) == "15WPM"
    whole(d)
    d.system(go("CW Focus"), knob(-1), CLOSE)
    d.frame()
    off = Focus(0)
    off.system(go("CW Focus"), CLOSE)
    off.frame()
    assert not d.in_view and (d.picture[:76] == off.picture[:76]).all()


@pytest.mark.parametrize("junk", [2, 4, 5, 0x7F, 0xFF])
def test_what_was_never_saved_is_off(junk):
    d = Focus(junk)
    assert not d.in_view


def test_the_menu_chooses_the_style_of_the_text():
    """Thin is what a radio has that never saved it, also when CW Focus is switched on for the first time. The two choices leave each other alone."""
    from test_menu import CLOSE, go, knob
    d = Focus(0xFF)
    d.system(go("CW Focus"), knob(1), CLOSE), d.hear("CQ CQ")
    assert d.in_view and d.h.read(CW_VIEW, 1) == b"\1" and ticker(d)[0].endswith("CQ CQ")
    d.system(go("Decoder Style"), knob(1), CLOSE), d.frame()
    assert d.in_view and d.h.read(CW_VIEW, 1) == b"\3" and words(d) == ["", "CQ CQ"]          # nothing is lost
    whole(d)
    d.hear(" DE")
    d.system(go("CW Focus"), knob(-1), CLOSE), d.frame()
    assert not d.in_view and d.h.read(CW_VIEW, 1) == b"\2"
    d.system(go("CW Focus"), knob(1), CLOSE), d.frame()
    assert d.in_view and d.h.read(CW_VIEW, 1) == b"\3"
    d.system(go("Decoder Style"), knob(-1), CLOSE), d.frame()
    assert d.in_view and d.h.read(CW_VIEW, 1) == b"\1"
    whole(d)


# ---- what is on it ----

def test_the_line_at_the_top():
    d = Focus()
    for vfo, mode, speed in (0, CW, 15), (1, CWR, 5), (0, CWR, 48):
        d.h.write(SETTINGS + 0x36, bytes([vfo])), d.h.write(SETTINGS + 9 + 16 * vfo, bytes([mode])), d.h.write(SETTINGS + 0x3C, bytes([speed]))
        d.frame()
        assert at(d, 21, 2, 1, ink=AMBER) == "AB"[vfo] and at(d, 30, 2, 3, ink=GRAY) == ("CW ", "CWR")[mode == CWR]
        assert at(d, 51, 2, 5, ink=WHITE) == f"{speed:2}WPM" and at(d, 84, 2, 5, ink=BLUE) == "W500 "
        whole(d)
    d.flag(MEMORY), d.h.write(SETTINGS + 0x35, b"\7"), d.frame()
    assert at(d, 19, 2, 2, TINY, AMBER) == "07"
    whole(d)


def test_the_width_of_the_filter_is_the_other_way_round_while_the_knob_sets_it():
    d = Focus()
    d.press(0x102)
    assert d.h.read(SELECTED, 1) == b"\1" and at(d, 84, 2, 4, ink=BLACK, paper=BLUE) == "W500"
    for clicks in (3, 12, -14):
        d.filter(clicks)
        said = f"W{d.passband[0]}"
        assert at(d, 84, 2, len(said), ink=BLACK, paper=BLUE) == said and not d.picture[1:11, 84 + 6 * len(said):115].any()
        whole(d)
    d.hold(0x102), d.frame()
    assert at(d, 84, 2, 5, ink=BLUE).strip() == said and not d.picture[1, 83:115].any()
    whole(d)


def test_the_battery():
    d = Focus()
    assert at(d, 117, 2, 5, ink=WHITE) == "13.2V"
    d.frame(1, volts=129)
    assert at(d, 117, 2, 5) == "13.2V"                               # it is not read all the time
    d.frame(30, volts=129)
    assert at(d, 117, 2, 5, ink=WHITE) == "12.9V"
    d.frame(400, volts=119)
    assert at(d, 117, 2, 5, ink=AMBER) == "11.9V"
    d.frame(400, volts=98)
    assert at(d, 117, 2, 5, ink=RED) == " 9.8V"


@pytest.mark.parametrize("hz", [14_061_500, 14_012_340, 7_030_120, 1_810_000, 29_600_990])
def test_the_frequency_is_stocks(hz):
    d, plain = Focus(freq=hz), Focus(0, freq=hz)
    for each in d, plain:
        each.h.write(SETTINGS + 0x34, b"\2"), each.h.write(SETTINGS + 0x59, bytes([2 << 2])), each.frame(3), each.turn(3), each.frame()
    assert (d.picture[12:37, 21:96] == plain.picture[12:37, 21:96]).all() and d.picture[12:37, 21:96].any()


@pytest.mark.parametrize("dbm,said,segments", [
    (-73, "S9", 21), (-79, "S8", 18), (-85, "S7", 16), (-121, "S1", 1), (-127, "S1", 0), (-68, "S9+10", 23), (-63, "S9+10", 25), (-53, "S9+20", 29),
    (-33, "S9+40", 38), (-13, "S9+50", 42)])
def test_the_strength(dbm, said, segments):
    d = Focus()
    d.frame(40, signal=dbm + 256)
    column = d.picture[1:127, 150:159]
    lit = [i for i in range(42) if column[124 - 3 * i].any() and not same(int(column[124 - 3 * i, 0]), 0x282424)]
    assert strength(d) == said and abs(len(lit) - segments) <= 1 and lit == list(range(len(lit)))
    for i in lit:
        assert same(int(column[124 - 3 * i, 0]), GREEN if i < 21 else AMBER if i < 33 else RED), i
    assert (column == column[:, :1]).all() and not column[0::3].any()
    whole(d)


def test_the_strength_stays_for_a_moment_and_then_falls():
    """Between dits one could not read it otherwise."""
    d = Focus()
    d.frame(3, signal=256 - 73), d.frame(5, signal=256 - 121)
    assert strength(d) == "S9"
    held = [i for i in range(42) if same(int(d.picture[125 - 3 * i, 152]), WHITE)]
    assert held in ([20], [21]) and same(int(d.picture[125 - 3 * 12, 152]), 0x282424)
    d.frame(30)
    assert strength(d) == "S1" and not [i for i in range(2, 42) if same(int(d.picture[125 - 3 * i, 152]), WHITE)]


@pytest.mark.parametrize("power,swr,watts,ratio,colour", [
    (100, 3, "10W", "SWR 1.2", AMBER), (50, 0, "5.0W", "SWR 1.0", AMBER), (4, 0, "0.4W", "SWR 1.0", AMBER), (199, 44, "20W", "SWR 4.0", RED),
    (96, 22, "9.6W", "SWR 2.5", AMBER)])
def test_while_it_sends(power, swr, watts, ratio, colour):
    d = Focus()
    d.off = 30
    d.frame(8)
    d.tx = 1
    d.frame(3, power=power, swr=swr)
    column = d.picture[1:127, 150:159]
    assert strength(d, AMBER) == watts and first_row(d, colour) == ratio and second_row(d) == "" and not d.picture[39:43, 24:96].any()
    rows = [column[124 - 3 * i] for i in range(42)]
    assert abs(sum(same(int(r[0]), AMBER) for r in rows) - power * 42 / 200) <= 1
    bar = [int(r[7]) for r in rows]
    assert abs(sum(not same(v, 0x282424) for v in bar) - swr * 42 / 44) <= 1 and all(same(v, GREEN) for v in bar[:min(14, int(swr * 42 / 44))])
    assert not column[:, 5].any()
    whole(d)
    d.frame(3, power=0, swr=0)                                       # between two dits
    assert strength(d, AMBER) == watts and first_row(d) == ratio
    d.tx, d.data = 0, {}
    d.frame()
    assert strength(d) == "S8" and same(int(d.picture[125, 157]), GREEN)
    whole(d)


@pytest.mark.parametrize("rit,xit,split,first,second", [
    (0, 0, 0, "", ""), (120, 0, 0, "", "RIT +120"), (0, -50, 0, "", "XIT -50"), (-500, 490, 0, "RIT -500", "XIT +490"),
    (0, 0, 14_063_000, "", "TX 63.00"),
    (30, 0, 14_063_000, "RIT +30", "TX 63.00"), (0, 20, 14_063_000, "", "TX 63.02"), (0, 0, 14_005_120, "", "TX 05.12"), (0, 0, 7_005_120, "", None)])
def test_what_is_sent_elsewhere(rit, xit, split, first, second):
    d = Focus(rit=rit, xit=xit, bits=SPLIT if split else 0)
    d.h.write(SETTINGS + 0x14, struct.pack("<I", split or 14_061_500)), d.frame()
    assert first_row(d, BLUE) == first
    if second is None:
        assert at(d, 147 - 4 * 8, 35, 8, TINY, AMBER) == "7.005.12"
    else:
        assert second_row(d, BLUE if "RIT" in second else AMBER) == second
    whole(d)


def test_the_other_vfo_is_shown_while_it_sends_with_split():
    d = Focus(bits=SPLIT)
    d.h.write(SETTINGS + 0x14, struct.pack("<I", 14_063_000)), d.frame(2)
    before = d.picture
    d.tx = 1
    d.h.write(0x200071D0, b"\1"), d.frame(2)
    other = Focus(freq=14_063_000, bits=MEMORY)                       # a frequency without a box around a digit
    assert at(d, 21, 2, 1) == "B" and (before[12:37, 21:96] != d.picture[12:37, 21:96]).any()
    assert (d.picture[14:34, 21:85] == other.picture[14:34, 21:85]).all()


# ---- the tuning line ----

def mark(d):
    """Where the mark is, from the middle, and its color; None = there is none."""
    row, colours = d.h.lcd[39, 24:96], set()
    assert (d.h.lcd[39] == d.h.lcd[42])[24:96].all() and (d.h.lcd[40] == d.h.lcd[41])[24:96].all()
    if same(int(row[36]), GRAY) and np.count_nonzero(row) == 1:
        return None
    place = [i for i in range(72) if row[i] and not same(int(row[i]), GRAY)]
    colours = {int(row[i]) for i in place}
    assert len(colours) == 1
    return (max(place) - 1 if max(place) - 36 < 0 or len(place) == 3 else min(place) + 1) - 36, colours.pop()


@pytest.mark.parametrize("mode,sign", [(CW, 1), (CWR, -1)])
def test_the_line_shows_how_far_a_station_is_away(mode, sign):
    d = Focus(mode=mode)
    assert mark(d) is None
    for off, said in (0, "TUNED"), (4, "TUNED"), (-60, "-60 HZ"), (100, "+100 HZ"), (250, "+250 HZ"), (-24, "-24 HZ"), (-499, "-499 HZ"):
        d.off = off * sign
        d.frame(6)
        place, colour = mark(d)
        assert abs(place - max(-35, min(35, off * 0.35))) <= 1, off
        assert first_row(d) == said and (same(colour, GREEN) if abs(off) <= 8 else same(colour, AMBER) if abs(off) >= 51 else True)
        whole(d)


def test_the_mark_moves_as_soon_as_the_dial_does():
    """The main unit needs a moment for its next answer, and the last one is about where the dial was."""
    d = Focus()
    d.off = 100
    d.frame(6)
    place = mark(d)[0]
    d.turn(5), d.frame()                                             # 50 Hz nearer
    assert abs(mark(d)[0] - 17) <= 1 < place and first_row(d) == "+50 HZ"
    d.frame(2)                                                       # still 100
    assert first_row(d) == "+50 HZ"
    d.off = None
    d.frame(10)
    assert first_row(d) == "+50 HZ"
    d.off = 50
    d.frame(2)
    assert first_row(d) == "+50 HZ"
    d.off = None
    d.frame(35)
    assert first_row(d) == "" and mark(d) is None


def test_a_station_that_is_out_of_reach_is_not_shown():
    d = Focus()
    d.off = 100
    d.frame(6), d.h.write(SETTINGS + 4, struct.pack("<I", 14_071_000)), d.frame()
    assert mark(d) is None and first_row(d) == ""


@pytest.mark.parametrize("nothing", [None, WAIT])
def test_it_stays_for_a_moment_when_the_station_pauses(nothing):
    d = Focus()
    d.off = 40
    d.frame(8)
    place = mark(d)
    d.off = nothing
    d.frame(26)
    assert mark(d) == place is not None and first_row(d) == "+40 HZ"
    d.frame(6)
    assert mark(d) is None and first_row(d) == ""
    whole(d)


def test_it_does_not_tremble():
    d = Focus()
    d.off = 40
    d.frame(8)
    before = d.picture[39:43].copy()
    for off in (41, 39, 42, 38, 40):
        d.off = off
        d.frame()
        assert (d.picture[39:43] == before).all() and first_row(d) == "+40 HZ"


# ---- the waterfall ----

def fall(d, bottom=95):
    return d.h.lcd[TOP:bottom, LEFT:RIGHT + 1]


def rows_of(d):
    """All of it as it is kept, 0 to 15 for every column of every row."""
    two = np.frombuffer(d.h.read(RING, 73 * 65), "u1").reshape(73, 65)
    return np.stack([two & 15, two >> 4], -1).reshape(73, 130)[:, :129]


def test_every_column_of_the_scope_has_its_place():
    d = Focus()
    seen = []
    for x in range(160):
        d.levels = np.zeros(160, int)
        d.levels[x] = 35
        d.frame()
        row = fall(d)[1]                                             # there are dots on every second one
        d.frame()
        lit, = np.flatnonzero(fall(d)[1] != fall(d)[1][5 if x > 40 else 100])
        assert lit == squeezed(x), x
        seen.append(int(lit))
    assert sorted(set(seen)) == list(range(129)) and seen == sorted(seen) and seen[80] == 64


def test_it_falls_by_a_row_with_every_frame_and_the_stronger_one_is_seen():
    rng, d = np.random.default_rng(4), Focus(decoder=False)
    rows = [rng.integers(0, 36, 160) for _ in range(80)]
    for levels in rows:
        d.levels = levels
        d.frame()
    colours = {}
    for y in range(1, 73, 2):
        want = np.zeros(129, int)
        for x, level in enumerate(rows[-1 - y]):
            want[squeezed(x)] = max(want[squeezed(x)], min(range(15), key=lambda n: (abs(int(level) - SHADES[n]), -n)))
        for x, code in enumerate(want):
            if x not in (62, 63, 64, 65, 66):
                assert colours.setdefault(code, int(fall(d, 119)[y, x])) == fall(d, 119)[y, x], (x, y)
    assert len(set(colours.values())) == len(colours) == 14 or len(colours) == 15
    whole(d)


SHADES = [0, 4, 6, 8, 9, 10, 11, 12, 13, 15, 18, 21, 25, 30, 35]    # levels: each one where the noise ends and weak stations begin


@pytest.mark.parametrize("contrast", (0, 2))
def test_its_shades_are_close_together_where_the_noise_ends(contrast):
    """The colour of each level is that of the usual screen, or of one close to it for strong stations."""
    d, plain = Focus(decoder=False), Focus(0, decoder=False)
    for each in d, plain:
        each.h.write(0x20008948 + 4, bytes([contrast << 4])), each.h.write(0x200071A4, struct.pack("<i", -1))
    for level in range(36):
        for each in d, plain:
            each.levels = np.full(160, level)
            each.frame(8)
        near = min(SHADES, key=lambda n: (abs(level - n), -n))
        assert abs(level - near) <= (0 if 8 <= level <= 13 else 2)
        if level == near:
            assert d.picture[47, 25] == plain.picture[114, 5]


def test_its_colors_are_those_of_the_palette():
    for palette in 0, 3, 7:
        d, plain = Focus(decoder=False), Focus(0, decoder=False)
        for each in d, plain:
            each.h.write(0x20007FDB, bytes([palette])), each.h.write(0x200071A4, struct.pack("<i", -1))
            each.levels = np.r_[np.zeros(40, int), np.full(120, 35)]
            each.frame(60)
        assert d.picture[60, 25] == plain.picture[124, 5] and d.picture[60, 140] == plain.picture[124, 150]


@pytest.mark.parametrize("code", [50, 53, 0])
@pytest.mark.parametrize("mode", [CW, CWR])
def test_the_passband_is_above_it_and_its_edges_in_it(code, mode):
    d, plain = Focus(mode=mode), Focus(0, mode=mode)
    for each in d, plain:
        each.levels = np.zeros(160, int)
        each.h.write(SETTINGS + 0x58, bytes([code])), each.press(0x102), each.filter(5), each.h.write(SELECTED, b"\0")
        each.rest(3000), each.frame(60)
    row = plain.picture[96]                                          # of stock's scope, between two lines of the grid
    teal = [x for x in range(160) if row[x] not in (0, 0x4208) and not same(int(row[x]), AMBER)]
    ends = squeezed(teal[0]), squeezed(teal[-1])
    bar = [x for x in range(129) if same(int(d.picture[44, LEFT + x]), BLUE)]
    assert abs(bar[0] - ends[0]) <= 1 and abs(bar[-1] - ends[1]) <= 1
    dots = [x for x in range(129) if (fall(d)[::2, x] == fall(d)[0, x]).all() and (fall(d)[0, x] != fall(d)[1, x])]
    assert {bar[0], bar[-1]} <= set(dots) | {63, 64, 65}
    whole(d)


def test_where_it_sends_and_where_it_listens():
    from test_zoom_main import column
    d = Focus(rit=100, xit=-200)
    d.h.write(SETTINGS + 0x58, bytes([53])), d.frame(2)
    top = [int(v) for v in d.picture[43, LEFT:RIGHT + 1]]
    assert [x for x, v in enumerate(top) if v] == sorted([squeezed(column(-200, 53, 0)), squeezed(column(100, 53, 0))])
    assert same(top[squeezed(column(-200, 53, 0))], AMBER) and same(top[squeezed(column(100, 53, 0))], BLUE)
    assert same(int(fall(d)[0, squeezed(column(-200, 53, 0))]), AMBER) and same(int(fall(d)[0, squeezed(column(100, 53, 0))]), BLUE)
    whole(d)
    split = Focus(bits=SPLIT)
    split.h.write(SETTINGS + 0x58, bytes([50])), split.h.write(SETTINGS + 0x14, struct.pack("<I", 14_063_000)), split.frame(2)
    assert same(int(split.picture[43, LEFT + squeezed(column(1500, 50, 0))]), AMBER)
    split.h.write(SETTINGS + 0x14, struct.pack("<I", 7_063_000)), split.frame(2)                       # not to be seen here
    assert not any(same(int(v), AMBER) for v in split.picture[43, LEFT:RIGHT + 1])


@pytest.mark.parametrize("by", [1, -1, 7, -40, 159, -300])
def test_it_goes_along_with_the_scope(by):
    """VFO Scroll: what has been drawn is where its frequency is now."""
    d = Focus(decoder=False)
    rng = np.random.default_rng(5)
    for _ in range(75):
        d.levels = rng.integers(0, 36, 160)
        d.frame()
    before = rows_of(d)
    assert d.h.call("view_moves", 1000 & 0xFFFFFFFF, 1000 + by) == 1
    moved = (129 * (1000 + by)) // 160 - (129 * 1000) // 160
    want = np.zeros_like(before)
    if abs(moved) < 129:
        want[:, max(0, -moved):129 - max(0, moved)] = before[:, max(0, moved):129 - max(0, -moved)]
    assert (rows_of(d) == want).all()
    d.h.call("view_moves", 1000 + by, 1000)
    assert (rows_of(d)[:, 41:88] == before[:, 41:88]).all() or abs(moved) > 40


def test_small_steps_add_up():
    d = Focus()
    d.levels = np.zeros(160, int)
    d.levels[80] = 35
    d.frame()
    first = 175_321
    for place in range(first, first - 60, -1):
        d.h.call("view_moves", place, place - 1)
    d.levels = np.zeros(160, int)
    d.frame()
    assert np.flatnonzero(fall(d)[1] != fall(d)[1][0]).tolist()[-1] == 64 + 129 * first // 160 - 129 * (first - 60) // 160


@pytest.mark.parametrize("code", [46, 50])
@pytest.mark.parametrize("name", ["STRAIGHT", "PUSH", "PAGE"])
def test_a_station_stays_a_straight_line_while_the_dial_turns(name, code):
    """VFO Scroll as a whole: every row that is still there has the station where it is now."""
    import test_scroll as scroll
    s, rng = scroll.Scope(getattr(scroll, name), code), np.random.default_rng(1)
    s.h.write(CW_VIEW, b"\1")
    station, moved, seen = s.hz + 400, set(), []
    for step in range(70):
        s.set(hz=s.hz + int(rng.choice([-1, 2, 3])) * scroll.SPANS[code] // 40 * (1 if step < 35 else -1))
        levels, x = np.zeros(160, int), scroll.at(station, s.place, code)
        if 0 <= x < 160:
            levels[x] = 35
        place = s.look(levels)
        moved.add(place)
        ring, newest = rows_of(s), s.h.read(STATE + 2, 1)[0]
        ring = np.roll(ring, -newest, 0)[:step + 1]
        want = squeezed(scroll.at(station, place, code))
        peaks = [np.flatnonzero(row == 14) for row in ring]
        assert all(abs(int(x) - want) <= 1 for found in peaks for x in found), step
        seen.append(sum(len(found) > 0 for found in peaks))
    assert len(moved) > 3 and max(seen) >= 12 and s.h.read(VIEW, 1) == b"\1"


def test_the_waterfall_goes_along_when_the_scope_glides_back():
    """Recenter: the station stays a straight line, and the bar above it goes to the middle."""
    import test_scroll as scroll
    s = scroll.Scope(scroll.PUSH, 48)
    s.h.write(CW_VIEW, b"\1"), s.h.write(scroll.RECENTER, b"\x13")
    station = s.hz + 2500
    levels = lambda: np.where(np.arange(160) == scroll.at(station, s.place, 48), 35, 0)
    s.look(levels()), s.set(hz=s.hz + 2600), s.look(levels())
    start = s.place
    for n in range(scroll.FRAMES[1] + 45):
        s.look(levels())
        ring, newest = rows_of(s), s.h.read(STATE + 2, 1)[0]
        want = squeezed(scroll.at(station, s.place, 48))
        for row in np.roll(ring, -newest, 0)[:n]:
            assert all(abs(int(x) - want) <= 1 for x in np.flatnonzero(row == 14))
    assert s.place - start > 30 and abs(scroll.off_middle(s)) <= 1


def test_the_boundaries_of_the_license():
    from test_zoom_main import column
    d = Focus(freq=14_025_600)
    d.h.write(SETTINGS + 0x59, bytes([2 << 2])), d.h.write(SETTINGS + 0x58, bytes([50])), d.levels.fill(0), d.frame(60)
    seen = []
    for away in -600, -600, -600, -900, -900, -2300, 2300:       # they stand still while the waterfall runs, and move with the dial at once
        if d.h.word(SETTINGS + 4) != 14_025_000 - away:
            d.h.write(SETTINGS + 4, 14_025_000 - away), d.h.call(0x0800D2B8)
        x = squeezed(column(away, 50, 0))
        red = [same(int(v), RED) for v in d.h.lcd[43:95, 19 + x]]
        assert red == [True] * 3 + [y % 5 < 3 for y in range(49)]
        others = [c for c in range(129) if c != x and any(same(int(v), RED) for v in fall(d)[:, c])]
        assert not others
        seen.append(x), d.frame()
    assert len(set(seen)) == 4 and min(seen) < 10 and max(seen) > 118


def test_the_span_is_below_it_if_there_is_no_text():
    d = Focus(decoder=False)
    for code, said in (0, "48 kHz"), (50, "5 kHz"), (53, "2.5 kHz"), (46, "12.8 kHz"), (55, "1.6 kHz"):
        d.h.write(SETTINGS + 0x58, bytes([code])), d.frame(80)
        x = 83 - 2 * len(said) + 1
        assert at(d, x, 120, len(said), TINY, GRAY) == said and fall(d, 119).any(1).all()
        whole(d)
    d.flag(DECODER), d.frame(2)
    assert words(d) == ["", ""] and written(d)[1] == 0
    whole(d)
    d.flag(DECODER, False), d.frame(2)
    assert at(d, x, 120, len(said), TINY, GRAY) == said
    whole(d)


# ---- decoded text ----

PROSIGNS = {"\1": "SK", "\2": "BK", "\3": "KA", "\4": "SN", "\5": "UR", "\6": "SOS"}


def wrapped(characters):
    """What the two lines should say, and whose it is: [(letters, colors, underlined)] from [(character, own)]."""
    upper, line, full = [], [], False
    for c, own in characters:
        if c == " ":
            if len(line) == 16:
                full = True
            if not line or len(line) == 16 or line[-1][0] == " ":
                continue
        group = [(x, own, c in PROSIGNS) for x in PROSIGNS.get(c, c)]
        while len(line) + len(group) > 16:
            start = len(line)
            while not full and start and line[start - 1][0] != " ":
                start -= 1
            start = start or len(line)
            upper, line, full = line[:start], line[start:], False
        line += group
    while upper and upper[-1][0] == " ":
        upper.pop()
    return upper, line


def check(d, characters):
    lines, cursor = written(d)
    want = wrapped(characters)
    for n, ((said, inks, under), row) in enumerate(zip(lines, want)):
        assert said == "".join(c for c, _, _ in row).rstrip(), (n, characters)
        for i, (c, own, sign) in enumerate(row):
            if c != " ":
                full = AMBER if own else GREEN
                dimmed = sum((full >> s & 255) * 160 // 256 << s for s in (0, 8, 16))
                assert same(inks[i], full if n else dimmed), (n, i, c)
            assert under[i] == sign, (n, i, c)
        assert not any(under[len(row):])
    assert cursor == (len(want[1]) if len(want[1]) < 16 else None)


def test_the_words_go_on_to_the_next_line_as_a_whole():
    d = Focus()
    d.hear("CQ CQ DE K1ABC K1ABC PSE K ")
    assert words(d) == ["CQ CQ DE K1ABC", "K1ABC PSE K"]
    d.hear("THE WX HERE")
    assert words(d) == ["K1ABC PSE K THE", "WX HERE"]
    d.hear("  ANTIDISESTABLISHMENT")
    assert words(d) == ["ANTIDISESTABLISH", "MENT"]
    whole(d)


def test_a_line_that_is_just_full():
    d = Focus()
    d.hear("ABCDEFGH IJKLMNO")
    assert words(d) == ["", "ABCDEFGH IJKLMNO"] and written(d)[1] is None
    d.hear(" ")
    assert words(d)[1] == "ABCDEFGH IJKLMNO"
    d.hear("P")
    assert words(d) == ["ABCDEFGH IJKLMNO", "P"]
    whole(d)


def test_prosigns_have_their_letters_with_a_line():
    d = Focus()
    d.hear("TU \1 73 \2 ")
    assert words(d)[1] == "TU SK 73 BK"
    under = written(d)[0][1][2]
    assert [i for i, u in enumerate(under) if u] == [3, 4, 9, 10]
    y = d.picture[127, 20:148]
    assert np.flatnonzero(y).tolist() == [*range(24, 39), *range(72, 87)]                              # one line for both letters
    d.hear("\6 ")
    assert words(d) == ["", "TU SK 73 BK SOS"]
    check(d, [(c, False) for c in "TU \1 73 \2 \6 "])


# ---- the same as a thin line ----

def ticker(d):
    """(what it says, {a letter's number: its color}, which are underlined, whether the line goes on to the next letter), of 21 letters."""
    cells = [cell(d.h.lcd, 21 + 6 * i, 117, SMALL) for i in range(21)]
    assert all(paper == 0 for _, _, paper in cells)
    line = d.h.lcd[125, 21:147].reshape(21, 6)
    return ("".join(c for c, _, _ in cells), {i: ink for i, (c, ink, _) in enumerate(cells) if c != " "},
            [bool(part[:5].all()) for part in line], [bool(part[5]) for part in line])


def last_letters(characters):
    """What it should say: [(letter, own, underlined, goes on)], the latest at the end."""
    line = []
    for c, own in characters:
        if c == " " and (not line or line[-1][0] == " "):
            continue
        group = PROSIGNS.get(c, c)
        line += [(x, own, c in PROSIGNS, c in PROSIGNS and i < len(group) - 1, i) for i, x in enumerate(group)]
    cut = line[-21:]
    while cut and cut[0][2] and cut[0][4]:                       # the rest of a prosign that is no longer there as a whole
        cut.pop(0)
    return cut


def check_ticker(d, characters):
    said, inks, under, on = ticker(d)
    want = last_letters(characters)
    want = [(" ", False, False, False, 0)] * (21 - len(want)) + want
    assert said == "".join(c for c, *_ in want), characters
    for i, (c, own, sign, goes_on, _) in enumerate(want):
        assert under[i] == sign and on[i] == goes_on, (i, c)
        assert c == " " or same(inks[i], AMBER if own else GREEN), (i, c)


def test_the_thin_line_moves_to_the_left():
    """And the waterfall above it is 20 rows longer than with large text."""
    d, sent = Focus(big=0), []
    d.frame(80)
    assert not d.picture[115:, 19:148].any() and fall(d, 114).any(1).all()
    for text, own in ("CQ POTA DE KF1BER K", True), (" K4SWL", False), (" K4SWL UR 599 \2", True), (" \2 TU 579 NC \2", False), (" \3\1  \6", False):
        for letter in text:
            sent.append((letter, own)), d.hear(letter, own)
            check_ticker(d, sent)
    assert not d.picture[126:, 19:148].any() and not d.picture[115:117, 19:148].any() and not d.picture[115:126, 19:21].any()
    whole(d)


def test_its_colour_is_that_of_the_setting():
    d = Focus(big=0)
    d.hear("CQ").hear("K", own=True)
    d.h.write(0x20007FDB, bytes([2 << 4])), d.frame()                # "Decoder" on White
    assert same(ticker(d)[1][19], WHITE) and same(ticker(d)[1][20], AMBER)


@pytest.mark.parametrize("big", [0, 1])
@pytest.mark.parametrize("seed", range(6))
@pytest.mark.parametrize("version", [0x1123, 0x200, 0x1122, 0x181])
def test_whatever_comes(seed, version, big):
    """Up to four characters in a frame, received and our own. From an older main unit they are told apart by who sends, and it
    cannot tell how many there are if they repeat."""
    rng = np.random.default_rng(seed)
    d, all_of_it, right = Focus(big=big), [], check if big else check_ticker
    d.version = version
    new = version in (0x1123, 0x200)
    alphabet = "EEEETTTAN5  \1\2\5" if new else "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
    for step in range(120):
        own = bool(rng.random() < 0.3)
        d.tx = int(own and not new)
        some = "".join(rng.choice(list(alphabet), int(rng.integers(0, 5))))
        if not new:
            some = some if step % 7 else some[:1] + " "
        for c in some:
            d.line, d.said, d.own = (d.line + c)[-27:], d.said + 1, (d.own << 1 | own) & 127
            all_of_it.append((c, own))
        d.frame()
        if step == 0:
            all_of_it = [(c, own if new else False) for c, own in all_of_it]
        if step % 5 == 0:
            right(d, all_of_it)
    right(d, all_of_it)
    whole(d)


@pytest.mark.parametrize("early", [1, 2, -1, -2])
def test_the_count_may_be_from_another_moment(early):
    """The frame has the text of one moment and the count of another. Nothing is lost, and nothing is there twice."""
    d, said = Focus(), "EEEE TEST ES 5NN 5NN EE TT K "
    d.hear("CQ ")
    for i, c in enumerate(said):
        d.line = (d.line + c)[-27:]
        late = min(max(early, 0), len(said) - 1 - i) if early > 0 else max(early, -i)
        d.said += 1
        truth, d.said = d.said, d.said + (late if i % 3 == 1 else 0)
        d.frame()
        d.said = truth
    d.frame(2)
    want = wrapped([(c, False) for c in "CQ " + said])
    if early == -1:
        assert words(d) == ["".join(c for c, _, _ in row).rstrip() for row in want]
    assert words(d)[1].split()[-1] == "K"


def test_the_count_is_ahead_and_so_is_whose_they_are():
    d, said = Focus(), [(c, own) for part, own in (("CQ", False), ("TU", True), ("EE", False), ("5N", True), ("K ", False), ("EE", True)) for c in part]
    d.hear(" ")
    for i in range(len(said)):
        d.line = "".join(c for c, _ in said[:i + 1])[-27:].rjust(27)
        ahead = min(i + 1 + i % 2, len(said))
        d.said, d.own = 1 + ahead, sum(own << n for n, (_, own) in enumerate(reversed(said[max(ahead - 7, 0):ahead])))
        d.frame()
        check(d, said[:i + 1])


def test_a_count_that_is_not_quite_right_is_a_better_hint_than_none():
    """Three more of these look like one more."""
    d = Focus()
    d.line, d.said = ("ET" * 14)[:27], 27
    d.frame()
    before = "".join(words(d)).replace(" ", "")
    d.line, d.said = ("TE" * 14)[:27], 29
    d.frame()
    d.said = 30
    d.frame(3)
    line = words(d)[1]
    assert len(before) and len(line) == (27 + 3 - 1) % 16 + 1 and line.endswith("TET")


BEFORE = 0x200097F0


def test_a_menu_does_not_lose_it():
    d = Focus()
    d.hear("CQ CQ DE K1ABC K1ABC PSE K")
    d.system(0x24)
    d.frame()
    assert words(d) == ["CQ CQ DE K1ABC", "K1ABC PSE K"]
    d.hear(" EE")
    assert words(d) == ["CQ CQ DE K1ABC", "K1ABC PSE K EE"]
    whole(d)


@pytest.mark.parametrize("big", [0, 1])
@pytest.mark.parametrize("menus", [1, 3])
@pytest.mark.parametrize("meanwhile", ["", " TU", " UR 599 NC \2"])
def test_nor_whose_the_letters_are(big, menus, meanwhile):
    """The main unit only says so of the last seven. meanwhile: what comes while the menu is open."""
    d, sent = Focus(big=big), []
    d.h.write(BEFORE, b"\x5A" * 16)                              # as after power-on
    for text, own in ("CQ CQ DE K1ABC K", True), (" W1AW", False), (" W1AW UR 599 \2", True), (" \2 TU", False):
        d.hear(text, own)
        sent += [(c, own) for c in text]
    for _ in range(menus):
        d.system(0x24)
        for c in meanwhile:
            d.line, d.said, d.own = (d.line + c)[-27:], d.said + 1, d.own << 1 & 127
            sent.append((c, False))
        d.frame(2)
        there = len(sent) - 27                                    # the rest is no longer in a frame
        (check if big else check_ticker)(d, sent[there:])
    whole(d)


def test_what_is_not_the_same_text_is_not_taken_for_it():
    """More has come than fits into a frame, and the count goes only up to 31: 32 later it is the same again."""
    d = Focus(big=0)
    d.hear("CQ CQ DE K1ABC K1ABC PSE K", True)
    d.system(0x24)
    d.line, d.said, d.own = "THE QUICK BROWN FOX JUMPS O", d.said + 32, 0
    d.frame(2)
    check_ticker(d, [(c, False) for c in d.line])
    d.hear("ABC").system(0x24)
    d.line, d.said, d.own = d.line, d.said + 25, 0                # and a count that would be right, but only two of the old ones are left
    d.frame(2)
    assert not any(same(ink, AMBER) for ink in ticker(d)[1].values())


def test_nothing_is_decoded_yet():
    d = Focus()
    d.h.write(0x2000568C, b"\0" * 28)
    d.h.write(0x20000334, b"\1"), d.h.call(0x0800C170)
    assert words(d) == ["", ""]


# ---- the tiles ----

@pytest.fixture(scope="module")
def glyphs():
    """Every name as it is drawn, from tiles.h."""
    source = (Path(__file__).parent.parent / "patches/cwview-head/tiles.h").read_text()
    known = {c: int(bits, 16) for c, bits in re.findall(r"'(.)' << 20 \| 0x([0-9a-f]{5})", source)}
    pictures = {name: [int(r, 16) for r in rows.split(",")] for rows, name in re.findall(r"\{\{([^}]*)\}, \"([^\"]*)\"\}", source)}
    masks = {}
    for name in [*pictures, "A-S", "A-F", "A--"]:
        mask = np.zeros((17, 17), bool)
        for y, row in enumerate(pictures.get(name, pictures["AGC"])):
            mask[y + 1, 4:12] = [row >> 7 - x & 1 for x in range(8)]
        x = (17 - (5 * len(name) - 1)) // 2
        for i, c in enumerate(name):
            for y in range(5):
                mask[y + 10, x + 5 * i:x + 5 * i + 4] = [known[c] >> 19 - 4 * y - k & 1 for k in range(4)]
        masks[mask.tobytes()] = name
    assert len(masks) == 22
    return masks


def rail(d, glyphs):
    """The seven tiles from top to bottom: (name, "off", "on" or "mind")."""
    seen = []
    for y in 0, 18, 38, 56, 74, 92, 110:
        part = d.h.lcd[y:y + 17, :17]
        paper = int(part[0, 2])
        state = "on" if same(paper, TILE_ON) else "mind" if same(paper, TILE_MIND) else "off"
        assert state != "off" or paper == 0
        ink = part != paper
        if state != "off":
            assert not part[[0, 0, 16, 16], [0, 16, 0, 16]].any()
            ink[[0, 0, 16, 16], [0, 16, 0, 16]] = False
        assert all(same(int(v), WHITE if state != "off" else DIM) for v in np.unique(part[ink]))
        seen.append((glyphs[ink.tobytes()], state) if ink.any() else None)
    assert not d.h.lcd[:, 17:19].any() and not d.h.lcd[37].reshape(-1)[:17].any() and (d.h.lcd[36, 3:14] != 0).all()
    return seen


def switch(d, name, on=True):
    """As the menus and buttons leave it."""
    h, more = d.h, d.h.read(SETTINGS + 0x59, 1)[0]
    flags = {"NB": NB, "SPL": SPLIT, "TUN": TUNER, "LCK": LOCK, "PHN": PHONES, "BK": BREAK_IN}
    if name in flags:
        d.flag(flags[name], on)
    elif name in ("PRE", "ATT"):
        h.write(SETTINGS + 8, bytes([on and 1 + (name == "ATT")]))
    elif name in ("A-S", "A-F", "A--"):
        h.write(SETTINGS + 10, bytes([{"A--": 0, "A-S": 1, "A-F": 2}[name] if on else 3]))
    elif name == "PK":
        h.write(0x20008874, bytes([on]))
    elif name == "NF":
        h.write(0x20008918, bytes([h.read(0x20008918, 1)[0] & ~1 | on]))
    elif name == "NR":
        h.write(SETTINGS + 0x59, bytes([more & ~0x20 | 0x20 * on]))
    elif name == "KEY":
        h.write(0x200088FE, bytes([on]))
    elif name == "MSG":
        h.write(0x20008858, bytes([on, 1])), setattr(d, "playing", 9 * on)
    elif name == "BAT":
        h.write(0x2000894A, bytes([5 * on])), h.write(0x2000885E, bytes([0x41 if on else 0])), h.write(SETTINGS + 0x2C, b"\x14")
    elif name == "LIC":
        h.write(SETTINGS + 0x59, bytes([more & ~0x1C | 2 << 2]))
        for vfo in 0, 1:
            h.write(SETTINGS + 16 * vfo + 4, struct.pack("<I", 14_010_000 if on else 14_061_500))
    d.frame()


def quiet():
    """Nothing is on but break-in."""
    d = Focus()
    switch(d, "PRE", False)
    return d


def test_what_is_there_at_first(glyphs):
    d = Focus()
    assert rail(d, glyphs) == [("BK", "on"), ("RIT", "off"), None, None, None, None, None]            # the others only if they have been used
    whole(d)


@pytest.mark.parametrize("name,state", [
    *((n, "on") for n in ("NR", "NB", "PK", "NF", "PRE", "A-S", "A-F", "TUN", "PHN", "KEY")),
    *((n, "mind") for n in ("ATT", "A--", "SPL", "LCK", "MSG", "BAT", "LIC"))])
def test_each_of_them(name, state, glyphs):
    """What is on has a tile, and what one has switched stays for a while, dimmed."""
    d = quiet()
    switch(d, name)
    tiles = rail(d, glyphs)
    assert tiles.count((name, state)) == 1 and all(t[1] == "off" for t in tiles[1:] if t and t[0] != name)
    whole(d)
    switch(d, name, False)
    left = {"ATT": "PRE", "A-S": "AGC", "A-F": "AGC", "A--": "AGC"}.get(name, name)
    assert all(t[1] == "off" for t in rail(d, glyphs)[1:] if t)
    assert ((left, "off") in rail(d, glyphs)) == (name not in ("MSG", "KEY", "BAT", "LIC"))
    whole(d)


@pytest.mark.parametrize("rit,xit,tile", [(0, 0, ("RIT", "off")), (10, 0, ("RIT", "on")), (0, -10, ("XIT", "mind")), (-10, 10, ("R+X", "mind"))])
@pytest.mark.parametrize("qsk", [False, True])
def test_two_are_always_there(rit, xit, tile, qsk, glyphs):
    d = Focus(rit=rit, xit=xit)
    switch(d, "BK", qsk)
    for name in ("NR", "NB", "PK", "NF", "PRE", "SPL", "LCK", "PHN", "TUN"):
        switch(d, name)
        assert rail(d, glyphs)[:2] == [("BK", "on" if qsk else "off"), tile]


def test_what_needs_attention_comes_first_then_what_is_on_then_the_latest(glyphs):
    d = quiet()
    for name in ("NR", "NB", "PK", "NF", "TUN", "PHN"):
        switch(d, name)
    assert {n for n, _ in rail(d, glyphs)[2:]} == {"NB", "PK", "NF", "TUN", "PHN"}                      # the latest five
    before = rail(d, glyphs)
    switch(d, "LCK")
    now = rail(d, glyphs)
    assert ("LCK", "mind") in now and sum(a != b for a, b in zip(before, now)) == 1 and ("NB", "on") not in now             # the others stay
    for name in ("SPL", "ATT", "MSG", "LIC"):
        switch(d, name)
    assert {s for _, s in rail(d, glyphs)[2:]} == {"mind"}
    for name in ("SPL", "ATT", "MSG", "LIC", "LCK", "NB", "PK", "NF", "TUN"):
        switch(d, name, False)
    seen = rail(d, glyphs)[2:]
    assert ("NR", "on") in seen and ("PHN", "on") in seen and {n for n, s in seen if s == "off"} == {"TUN", "NF", "PK"}
    whole(d)


def test_after_a_menu_the_same_ones_are_there(glyphs):
    d = quiet()
    for name in ("TUN", "PHN", "SPL"):
        switch(d, name), switch(d, name, False)
    before = rail(d, glyphs)
    d.system(0x24)
    d.frame()
    assert rail(d, glyphs) == before and {"TUN", "PHN", "SPL"} <= {t[0] for t in before if t}


def test_the_license_is_about_where_it_sends(glyphs):
    d = Focus(freq=14_010_000)
    d.h.write(SETTINGS + 0x59, bytes([2 << 2])), d.h.write(SETTINGS + 0x14, struct.pack("<I", 14_061_500)), d.frame(2)
    assert ("LIC", "mind") in rail(d, glyphs)
    d.flag(SPLIT), d.frame(2)
    assert ("LIC", "mind") not in rail(d, glyphs) and second_row(d, AMBER) == "TX 61.50"
    d.h.write(SETTINGS + 4, struct.pack("<I", 14_061_500)), d.h.write(SETTINGS + 0x14, struct.pack("<I", 14_010_000)), d.frame(2)
    assert ("LIC", "mind") in rail(d, glyphs) and second_row(d, RED) == "TX 10.00"


def test_the_frequency_is_amber_where_it_must_not_send():
    """With XIT, too, which the frequency itself does not show."""
    d = Focus(freq=14_025_100)
    white, amber = (np.vectorize(lambda v, colour=colour: same(int(v), colour)) for colour in (WHITE, AMBER))
    d.h.write(SETTINGS + 0x59, bytes([2 << 2])), d.frame(2)
    fine = white(d.picture[12:39, 24:97])
    assert fine.any() and not amber(d.picture[12:39, 24:97]).any()
    d.h.write(SETTINGS + 0x56, struct.pack("<h", 2 * -200)), d.frame(2)
    assert (amber(d.picture[12:39, 24:97]) == fine).all()
    whole(d)


# ---- windows ----

TITLES = {1: "SQL", 2: "POWER", 3: "SPEED", 4: "SPAN", 5: "RF GAIN", 8: "RIT", 9: "XIT", 12: "CW Tone", 13: "CW Vol"}


def waterfall_is_free(d):
    return card(d) is None and (d.picture[46:95, 35:133] != 0).any(1).all()


@pytest.mark.parametrize("n", TITLES)
def test_stocks_window_is_in_the_corner(n):
    """It says the same, for 0.75 s after the last change, also where stock's own stays for 15 s. Nothing is in front of the waterfall."""
    d, plain = Focus(on_filter=n), Focus(0, on_filter=n)
    icon = plain.picture[22:52, 106:]
    for each in d, plain:
        each.filter(2), each.frame()
    title, value, bar = readout(d)
    assert title == TITLES[n] and value == plain.h.text(0x20000270).replace(" ", "")
    assert (bar is None) == (n == 12) and waterfall_is_free(d)
    whole(d)
    stays = plain.h.word(0x200071BC) > 3000
    d.rest(500), d.frame()
    assert readout(d)
    for each in d, plain:
        each.rest(200 if each is d else 1500), each.frame()
    assert readout(d) is None and strength(d) == "S8" and (plain.picture[22:52, 106:] != icon).any() == stays
    whole(d)


@pytest.mark.parametrize("n,low,high", [
    (1, "S0", None), (2, "1W", "20W"), (3, "5WPM", "50WPM"), (5, "1%", "100%"), (8, "-500Hz", "500Hz"), (9, "-500Hz", "500Hz")])
def test_the_bar_goes_from_one_end_to_the_other(n, low, high):
    d, middle = Focus(on_filter=n), n in (8, 9)
    d.filter(-1200), d.frame()
    _, value, (mark, lit) = readout(d)
    assert mark == 0 and lit == (20 if middle else 0) and (n == 1 or value == low)
    whole(d)
    places = [mark]
    for _ in range(6):
        d.filter(9), d.frame()
        places.append(readout(d)[2][0])
    assert places == sorted(places)
    d.filter(1200), d.frame()
    _, value, (mark, lit) = readout(d)
    assert mark == 42 and lit == (21 if middle else 42) and (high is None or value == high)
    whole(d)


def test_the_bar_is_there_at_every_place():
    d = Focus()
    for part in range(43):
        for middle in 1, 2:
            d.h.write(VIEW + 2, bytes([middle, part])), d.h.write(0x20009000, b"NAME\0"), d.h.write(0x20000270, b"1\0")
            d.h.call("window_text", 0, 0, 0, 0x20009000), d.frame()
            assert readout(d)[2][0] == part
            whole(d)


@pytest.mark.parametrize("value,read", [
    ("12.8 kHz", "12.8kHz"), ("-500 Hz", "-500Hz"), ("100 kHz", "100kHz"), ("0.1W", "0.1W"), ("50WPM", "50WPM"), ("20>5W", "20>5W"), ("OFF", "OFF"),
    ("Simple", "Simple"), ("TOO FAR", "TOOFAR"), ("DATA:OFF", "DATA:OFF"), ("PREAMP ONCE", "PREAMPONCE"), ("---", "---"), ("3.0", "3.0"), ("S9", "S9")])
def test_every_value_fits(value, read):
    """A number is large and its unit small. Words are as large as they can be."""
    d = Focus()
    d.h.write(0x20009000, b"NAME\0"), d.h.write(0x20000270, value.encode() + b"\0")
    d.h.call("window_text", 0, 0, 0, 0x20009000), d.h.write(0x200071BC, 3000), d.frame()
    assert readout(d)[:2] == ("NAME", read)
    assert d.h.lcd[12 + 8:26, 97:147].any() == (value not in ("TOO FAR", "DATA:OFF", "PREAMP ONCE", "---"))  # small ones end above that
    whole(d)


@pytest.mark.parametrize("phones", [False, True])
def test_the_volume(phones):
    d = Focus(bits=PHONES if phones else 0)
    assert readout(d) is None
    seen = []
    for steps in (1, -3, -60, 5, 60):
        d.volume(steps), d.frame()
        title, value, bar = readout(d)
        assert title == ("PHONES" if phones else "SPEAKER") and value.endswith("%") and abs(bar[0] - int(value[:-1]) * 0.42) <= 1 and bar[0] == bar[1]
        seen.append(int(value[:-1]))
        whole(d)
    assert seen[2] == 0 and seen[4] == 100
    d.rest(500), d.frame()
    assert readout(d)
    d.rest(200), d.frame()
    assert readout(d) is None
    whole(d)
    d.flag(PHONES, not phones), d.frame()                            # plugged in, or pulled out
    assert readout(d)[0] == ("SPEAKER" if phones else "PHONES")


@pytest.mark.parametrize("keys,title", [(1, "WIDTH"), (2, "CENTER")])
def test_the_filter_while_its_knob_turns(keys, title):
    """Its width or center and both ends in Hz. Its shape is in the waterfall itself, which nothing covers."""
    d = Focus()
    d.h.write(SETTINGS + 0x58, bytes([51])), d.frame()               # 4 kHz, so that each click can be seen
    for _ in range(keys):
        d.press(0x102)
    for clicks in (2, -5, 3):
        bar = d.picture[43:46, 19:148].copy()
        d.filter(clicks), d.frame()
        low, high = struct.unpack("<2i", d.h.read(d.h.word(0x20000014 + 8) + 12, 8))
        assert readout(d) == (title, f"{d.passband[0] if keys == 1 else (low + high) // 2 + 600}Hz", f"{low + 600}-{high + 600} Hz")
        assert waterfall_is_free(d) and (d.picture[43:46, 19:148] != bar).any()
        whole(d)
    d.rest(3000), d.frame()
    assert readout(d)[0] == title and d.h.read(SELECTED, 1) == b"\1"  # test_edit_filter.py has how long
    whole(d)


def test_the_two_filters_of_stock():
    d = Focus(simple=0)
    d.press(0x102), d.filter(-3), d.frame()
    title, value, ends = readout(d)
    edges = struct.unpack("<4i", d.h.read(d.h.word(0x20000014 + 8) + 12, 16))
    assert title.startswith("BPF") and value.endswith("Hz") and edges[0] != edges[2]
    assert ends == f"{max(edges[0], edges[2]) + 600}-{min(edges[1], edges[3]) + 600} Hz"         # only what both let through
    whole(d)


def test_the_last_change_is_what_the_corner_shows():
    d = Focus(on_filter=3)
    d.filter(1), d.frame()
    assert readout(d)[0] == "SPEED"
    d.volume(1), d.frame()
    assert readout(d)[0] == "SPEAKER"
    d.filter(1), d.frame()
    assert readout(d)[0] == "SPEED"
    d.volume(1), d.frame(), d.rest(800), d.frame()
    assert readout(d) is None                                        # stock's is still open, but its time is over, too
    d.press(0x102), d.filter(1), d.frame()
    assert readout(d)[0] == "WIDTH"
    d.press(KEY), d.frame()
    assert readout(d)[0] == "SPEED"
    d.rest(800), d.frame()
    assert readout(d) is None and first_row(d) == ""
    whole(d)


FUNC, POW, KEY, LOCK, AGC_KEY, DIAL_KEY, VOL_KEY = 0x21, 0x84, 0x82, 0x81, 0x24, 0x101, 0x104


def idle(d, ms):
    """Nobody touches anything, and the main unit goes on sending."""
    for _ in range(ms // 500):
        d.rest(500), d.frame()


digits = lambda d: d.picture[10:42, 22:96]                       # the frequency, with a box around the digit that the dial tunes


@pytest.mark.parametrize("keys,title", [
    ((POW,), "POWER"), ((KEY,), "SPEED"), ((FUNC, LOCK), "SPAN"), ((FUNC, KEY), "CW Vol"), ((FUNC, POW), "MIC GAIN"), ((AGC_KEY, "hold"), "RF GAIN")])
def test_the_name_goes_with_its_value_and_the_dial_still_sets_it(keys, title):
    """Stock leaves both there for 15 s, because the dial sets that so long. It still does."""
    d = Focus()
    boxed = digits(d)
    for key in keys:
        if key != "hold":
            (d.hold if "hold" in keys else d.press)(key)
    d.frame()
    freq = d.freq
    for _ in range(3):
        assert readout(d)[0] == title
        d.turn(1), d.rest(550), d.frame()
        assert readout(d)[0] == title                                # 0.75 s after the last click
        d.rest(200), d.frame()
        assert readout(d) is None and strength(d) == "S8" and first_row(d) == second_row(d) == "" and d.freq == freq
        assert (digits(d) != boxed).any()                            # no box: it does not tune now
        whole(d)
        d.turn(1), d.frame()                                         # and there it is again
    if FUNC in keys:
        d.press(FUNC)
    idle(d, 15500)
    assert readout(d) is None and first_row(d) == "" and (digits(d) == boxed).all()
    d.turn(1), d.frame()
    assert d.freq != freq and readout(d) is None
    whole(d)


@pytest.mark.parametrize("fun,title,now,sign", [(False, "RIT", "RIT +30", 1), (True, "XIT", "XIT +30", 1), (False, "RIT", "RIT -30", -1)])
def test_rit_and_xit_are_there_with_their_value(fun, title, now, sign):
    """In the row that shows them anyway, in green as long as the dial is for them, and also at 0."""
    d = Focus()
    if fun:
        d.press(FUNC)
    d.hold(DIAL_KEY), d.frame()
    assert readout(d)[:2] == (title, "0Hz")
    d.rest(800), d.frame()
    assert readout(d) is None and second_row(d, GREEN) == f"{title} 0"
    d.turn(30 * sign), d.frame()
    assert readout(d)[:2] == (title, f"{30 * sign}Hz")
    d.rest(800), d.frame()
    assert readout(d) is None and second_row(d, GREEN) == now
    whole(d)
    d.press(DIAL_KEY), d.frame(2)
    assert readout(d) is None and second_row(d, AMBER if fun else BLUE) == now
    whole(d)


def test_what_is_on_the_volume_knob():
    """The span, for 15 s after the last click. Then, and not before, it is for the volume again, whatever other window has been there."""
    d = Focus(on_volume=4)
    span = lambda: d.h.read(SETTINGS + 0x58, 1)[0]
    loud = lambda: d.h.word(SETTINGS + 0x30) & 0xF00FF
    boxed = digits(d)
    d.hold(VOL_KEY), d.frame()
    was = span(), loud()
    d.volume(1), d.frame()
    assert readout(d)[0] == "SPAN"
    d.rest(800), d.frame()
    assert readout(d) is None and first_row(d) == second_row(d) == "" and (digits(d) == boxed).all()       # the dial goes on tuning
    d.volume(1), d.frame()
    now = span()
    assert readout(d)[0] == "SPAN" and now != was[0] and loud() == was[1]
    idle(d, 15500)
    assert readout(d) is None and first_row(d) == ""
    d.hold(0x42), d.frame()                                          # A/B held: Break-In
    assert readout(d)[0] == "Break-In"
    d.rest(800), d.frame()
    assert first_row(d) == ""                                        # the dial has nothing to do with it
    d.volume(-3), d.frame()
    assert span() == now and loud() != was[1] and readout(d)[0] == "SPEAKER"


def test_a_warning_stays_as_long_as_it_did():
    """4 s. Nobody is waiting for it, so it needs time to be read."""
    d = Focus()
    d.h.write(0x2000885E, bytes([2 | 0xC0, 0])), d.h.write(0x2000894A, b"\5"), d.h.write(SETTINGS + 0x2C, b"\x14")
    d.frame()
    assert card(d) == ("LOW BATT", "MAX 5W", None, AMBER) and readout(d) is None and first_row(d) == ""
    whole(d)
    d.rest(3500), d.frame()
    assert card(d)
    d.rest(700), d.frame()
    assert card(d) is None


def test_there_is_no_hole_where_a_card_was():
    """The waterfall is there again at once, and not only with the next frame, which may never come."""
    d = Focus()
    assert d.h.call("tuner_card", 0x0801EE74, 0x0801EE74, GREEN) == 1
    d.frame()
    assert card(d)
    d.now += 6000
    d.h.write(TICKS, d.now), d.h.call(0x0800D2B8)
    assert waterfall_is_free(d)
    whole(d)


def test_a_shorter_word_on_a_card_covers_the_longer_one():
    d = Focus()
    text = 0x20009000
    for word in b"LONG WORDS", b"NO", b"SHORT":
        d.h.write(text, word + b"\0")
        assert d.h.call("tuner_card", text, text, GREEN) == 1
        d.frame()
        assert card(d)[1:3] == (word.decode(), word.decode())
        whole(d)


def test_the_notch_belongs_to_the_mode():
    """Its window is open, and the mode changes to CW."""
    from test_button import NB_KEY
    d, plain = Focus(mode=USB), Focus(0, mode=USB)
    for each in d, plain:
        each.h.write(0x20008900, struct.pack("<4i4h", *[0] * 4, 1000, 1000, 750, 1000)), each.hold(NB_KEY), each.press(NB_KEY)
        assert each.h.word(0x200071B0) == 14 and "1000" in each.h.text(0x20000270)
        each.h.write(SETTINGS + 9, bytes([CW])), each.h.write(REDRAW, each.h.word(REDRAW) | 0x12F), each.frame(3)
    assert readout(d)[0].upper() == "N PITCH" and "1000" not in readout(d)[1] == plain.h.text(0x20000270).replace(" ", "")


def test_the_antenna_tuner():
    d = Focus()
    d.flag(TUNING)
    d.h.call("print_tuning", 0x0801EE74, 0x17, 0x26)                 # stock waits for a second now
    assert card(d) == ("ANTENNA TUNER", "TUNING", None, AMBER)
    d.frame(20)
    assert card(d) == ("ANTENNA TUNER", "TUNING", None, AMBER)
    whole(d)
    d.flag(TUNING, False), d.frame(7)
    assert card(d) is None
    whole(d)


def test_the_transmitter_cannot_be_used():
    d, plain = Focus(), Focus(0)
    before, other = d.picture, plain.picture
    for each in d, plain:
        each.h.call("print_error", 0x0801EE74, 0x17, 0x26)
    assert card(d) == ("TRANSMIT", "TX ERROR", None, AMBER) and (d.picture[:49] == before[:49]).all() and (plain.picture != other).any()
    d.h.call("print_no_error", 0x0801EE74, 0x17, 0x26)
    assert card(d) and (d.picture[:49] == before[:49]).all()
    d.frame(7)
    assert card(d) is None
    whole(d)


def test_the_main_unit_is_silent():
    d, plain = Focus(), Focus(0)
    for each in d, plain:
        each.tx = 1
        each.frame(), each.h.write(0x20000286, b"\0\0"), each.passes(1)
        assert not each.h.word(0x20005680) >> 30 & 1                 # so that the head does not go on transmitting
    d = Focus()
    d.h.write(0x20000286, b"\0\0"), d.passes(1)
    assert card(d) == ("MAIN UNIT", "COMM LOST", None, AMBER) and d.h.read(0x200071C0, 1) == b"\1"
    d.rest(3000)
    assert card(d)
    whole(d)
    d.frame(7)
    assert card(d) is None and d.h.read(0x200071C0, 1) == b"\0"


MW = 0x44


class Pages(Focus):
    """The two pages where a memory is chosen. They have a loop of their own, in which they read keys and paint the screen."""
    TO_USE, TO_SAVE = 0x0800CC98, 0x0800CEF4

    def open(self, page, *script):
        """Does this in it, a key or clicks of the filter knob every four passes, and returns the pictures from the end of each of the four."""
        todo, seen, polls = list(script), [], []

        def poll(uc, *_):
            if uc.reg_read(UC_ARM_REG_R0) != 2:
                return
            polls.append(1)
            assert len(polls) < 200, "it does not end"
            if len(polls) % 4 == 0:
                seen.append(self.picture)
                self.h.write(Head.KEYS, 0) if self.h.word(Head.KEYS) else self.h.write(Head.KEYS, todo.pop(0))
            self.send()

        hook = self.h.u.hook_add(UC_HOOK_CODE, poll, begin=0x08012EA4, end=0x08012EA4)
        self.h.on_delay = lambda ms: seen.append(self.picture)
        self.h.call(page)
        self.h.on_delay = lambda ms: None
        self.h.u.hook_del(hook)
        assert not todo
        return seen


@pytest.mark.parametrize("key", [MW, 0x24])
def test_choosing_a_memory_has_stocks_screen(key):
    """They print into it, so they get it, and then the view is back."""
    seen, needle = [], np.s_[57:69]
    for on in 0, 1:
        d = Pages(on)
        d.frame(3)
        looks = [p[:76] for p in d.open(d.TO_USE)]                   # there is none yet
        d.frame(3)
        for page, *script in ((d.TO_SAVE, key), (d.TO_SAVE, MW), (d.TO_USE, key)):
            looks += [p[:76] for p in d.open(page, *script)]
            assert not d.in_view
            d.frame(3)
            assert d.in_view == on
            if on:
                whole(d)
                assert at(d, 51, 2, 5) == "15WPM"
        seen.append(looks)
    assert len(seen[0]) == len(seen[1]) > 8
    for n, (a, b) in enumerate(zip(*seen)):
        a[needle] = b[needle] = 0                                    # it rises slowly, and has just begun
        assert (a == b).all() and a.any(), n


# ---- the rest of the radio ----

@pytest.mark.parametrize("seed", range(8))
def test_nothing_is_left_behind(seed):
    """Whatever one does, the screen is what it would be if it were painted now."""
    rng = np.random.default_rng(seed)
    d = Focus(decoder=bool(seed % 2), on_filter=int(rng.choice([1, 2, 3, 4, 5, 8, 9, 10, 11, 12, 13, 14])), simple=int(rng.integers(0, 2)))
    names = "NR NB PK NF PRE ATT A-S A-F A-- SPL TUN LCK PHN MSG KEY BAT BK".split()

    def offsets():
        d.h.write(SETTINGS + 0x54, struct.pack("<hh", *(int(v) * int(v % 3 > 0) for v in rng.integers(-250, 250, 2) * 2)))

    acts = [lambda: d.filter(int(rng.integers(-6, 7))), lambda: d.press(0x102), lambda: d.volume(int(rng.integers(-5, 6))), lambda: d.press(0x104),
            lambda: d.turn(int(rng.integers(-30, 30))), lambda: d.press(DIAL), lambda: d.rest(int(rng.integers(10, 3000))),
            lambda: d.hear("".join(rng.choice(list("ETAN5 \1\5"), 4)), bool(rng.integers(0, 2))), offsets,
            lambda: switch(d, str(rng.choice(names)), bool(rng.integers(0, 2))), lambda: d.flag(DECODER, bool(rng.integers(0, 4))),
            lambda: d.h.write(SETTINGS + 0x58, bytes([int(rng.integers(40, 56))])),
            lambda: d.h.write(SETTINGS + 9, bytes([int(rng.choice([4, 4, 5]))])),
            lambda: d.h.write(CW_VIEW, bytes([1 | 2 * int(rng.integers(0, 2))])), lambda: setattr(d, "off", int(rng.integers(-200, 200))), lambda: setattr(d, "off", None)]
    for step in range(60):
        d.tx = int(rng.random() < 0.15)
        d.levels = rng.integers(0, 37, 160)
        acts[int(rng.integers(0, len(acts)))]()
        now = {"power": int(rng.integers(0, 200)), "swr": int(rng.integers(0, 60))} if d.tx else {"signal": int(rng.integers(130, 250))}
        d.frame(int(rng.integers(1, 4)), **now)
        d.data = {}
        assert d.in_view
        whole(d)


def test_the_editor_hears_the_paddle():
    """The main unit tells either what is keyed or where the station is. The view asks for that, and the editor must not."""
    from test_keyer import SAVE, edit, saved
    d = Focus()
    d.off = 40
    d.hear("CQ CQ", at_once=1)
    asks, look = lambda: d.h.read(0x20008875, 1)[0], ("dial", 0)
    assert asks() == 1

    def heard(count, last):
        a, b, c = (ord(x) - 32 for x in last.rjust(3))
        d.h.write(0x20005680, struct.pack("<I", (count & 31) << 22 | (a << 12 | b << 6 | c) << 4))

    def script():
        yield look
        assert asks() == 0
        for hz in (0x7FF, 1064 | 1 << 23, 1000 | 1 << 23, 0x7FF):    # answers that were already on their way
            d.h.write(0x20005680, struct.pack("<I", hz << 4 | 29 << 15 | 5 << 20))
            yield from (look, look)
        for count, last in (30, "E"), (31, "K"), (33, "K1A"), (33, "K1A"), (35, "ABC"):
            heard(count, last)
            yield from (look, look)
        yield SAVE

    edit(d.h, 1, script())
    assert saved(d.h)[1] == ("K1ABC", 0)
    d.frame()
    assert asks() == 1
    whole(d)


def test_cw_auto_tune_still_works():
    """It needs an answer that is newer than the last click, and lets the view go on asking. Both units, and a band."""
    from test_autotune import Band, keyed
    b = Band([(14_025_130, keyed())])
    b.d.h.write(CW_VIEW, b"\1"), b.run(1500), b.d.passes(1)
    asks = lambda: b.h.read(0x20008875, 1)[0]
    assert b.h.read(VIEW, 1) == b"\1" and asks() == 1
    b.run(1000)
    assert b.h.word(0x20005680) & ANSWER and b.tune() == "+130 Hz" and b.d.freq == 14_025_130
    b.d.passes(1)
    assert asks() == 1
    b.run(1000)
    b.h.write(SETTINGS + 4, struct.pack("<I", 14_025_100))           # and the last answer is still "0 Hz"
    b.h.call("auto_tune")
    assert b.h.text(0x20000270) == "+30 Hz" and b.d.freq == 14_025_130


def test_daylight():
    from test_daylight import by_day
    d = Focus()
    d.hear("CQ CQ DE K1ABC"), d.volume(1), d.frame()
    night = d.picture
    d.h.write(0x20008948, b"\1"), d.h.call("use_daylight"), d.h.write(STATE, b"\0"), d.h.call(0x0800C170)
    day, own = by_day(night.reshape(-1)).reshape(night.shape), np.zeros(night.shape, bool)
    own[46:, 19:148] = True                                      # the waterfall and the text have colours of their own: test_colour.py
    assert (d.picture == day)[~own].all() and ((d.picture[96:] == 0xFFFF) == (day[96:] == 0xFFFF)).all()
    assert (d.picture[96:, 19:148] != 0xFFFF).sum() > 100        # the same letters


@pytest.mark.parametrize("decoder,busy", [(True, ""), (True, "big"), (False, ""), (True, "filter"), (True, "sending")])
def test_the_picture_that_collapses_is_this_one(decoder, busy):
    """When the radio is switched off, power-head paints the screen once more to keep it."""
    from test_power import keep_only, kept
    d = Focus(decoder=decoder, big=int(busy == "big"))
    rng = np.random.default_rng(8)
    d.off = 30
    for _ in range(60):
        d.levels = rng.integers(0, 37, 160)
        d.frame()
    d.hear("CQ CQ DE K1ABC", True)
    if busy == "filter":
        d.press(0x102), d.filter(2)
    d.tx = int(busy == "sending")
    d.frame(3)
    ram, before = d.h.read(0x20000000, 0xC000), d.picture
    d.h.write(0x20000334, b"\1"), d.h.call(0x0800C170)
    want = d.picture
    d.h.write(0x20000000, ram)
    d.h.lcd[:] = before
    assert keep_only(d.h) == [True]
    picture, rows = kept(d.h)
    if busy == "filter":                                             # power-head closes stock's window, and draws the icon anew
        assert (picture == want[rows]).mean() > 0.97
    else:
        assert (picture == want[rows]).all()


@pytest.mark.parametrize("big", [0, 1])
@pytest.mark.parametrize("day", [False, True])
def test_there_is_room_for_the_stack_when_it_is_switched_off(day, big):
    from test_power import COLOURS, CRT, LIGHT, Clock, choose
    d = Focus(big=big)
    h = d.h
    d.hear("CQ CQ DE K1ABC"), d.volume(1)
    h.write(0x20008948, bytes([day])), h.call("use_daylight")
    end = COLOURS + 0x200
    h.write(end, b"\xA5" * (0x2000C000 - end))
    choose(h, off=CRT)
    h.stack = 0x2000C000 - 0x100
    h.stub(LIGHT, LIGHT, lambda *_: 0)
    Clock(h)
    h.call("switch_off")
    used = np.frombuffer(h.read(end, 0x2000C000 - end), "u1") != 0xA5
    assert np.flatnonzero(used)[0] > 600


def test_the_light_comes_up_on_it():
    from test_power import leaving
    r = leaving(view=1)
    after = [(w, f) for ms, w, f in r["seen"] if ms > r["cleared"] + 1]
    lit = [f for w, f in after if w]
    assert r["h"].read(VIEW, 1) == b"\1" and after[-1][0] == 639
    for f in lit:
        assert text(f, 51, 2, 5, SMALL)[0] == "15WPM" and text(f, 117, 2, 5, SMALL)[0] == " 4.8V" and f[0:17, 0:17].any()
    dark = [ms for ms, w, _ in r["seen"] if ms > r["cleared"] + 1 and not w]
    assert dark[-1] - r["cleared"] < 200


@pytest.mark.parametrize("big", [0, 1])
def test_painting_takes_less_time_than_stocks(big):
    took = {}
    for on in 0, 1:
        d = Focus(on, big=big)
        clock = d.h.clock(lambda ms: None, 0x2000B000)
        rng, frames = np.random.default_rng(6), []
        for i in range(6):
            d.levels = rng.integers(0, 36, 160)
            d.line, d.said = (d.line + "KF1BER"[i])[-27:], d.said + 1                  # and a new letter
            d.send()
            start = clock.us
            d.h.call(0x0800C170)
            frames.append((clock.us - start) / 1000)
        start = clock.us
        d.h.call(0x0800C170)
        quiet = (clock.us - start) / 1000
        if on:
            d.h.write(STATE, b"\0")
            start = clock.us
            d.h.call(0x0800C170)
            everything = (clock.us - start) / 1000
        took[on] = max(frames), quiet
    assert took[1][0] < 20 < 35 < took[0][0] and took[1][1] < 1 and everything < 75, (took, everything)


@pytest.mark.parametrize("big", [0, 1])
def test_it_stays_in_its_memory(big):
    """And it does not need more of the stack than the rest of the firmware does (test_keyer.py)."""
    d = Focus(big=big)
    d.h.stack = 0x2000BFF8
    first, news, last = 0x200098AC, 0x200098BC, 0x2000AC00           # behind the heap and where the scope is; saved-head has four bytes there
    d.h.write(first, b"\xa5" * (last - first))
    d.hear("CQ CQ DE K1ABC K1ABC"), d.volume(1), d.press(0x102), d.filter(3), d.frame(2)
    switch(d, "LCK"), d.h.write(STATE, b"\0"), d.frame(2)
    assert d.h.read(first, news - first) + d.h.read(news + 4, last - news - 4) == b"\xa5" * (last - first - 4)


def test_the_light_for_the_key():
    d = Focus()
    seen = []
    d.h.stub(0x08005980, 0x08005980, lambda *_: seen.append(1)), d.h.stub(0x0800597C, 0x0800597C, lambda *_: seen.append(0))
    d.frame(), setattr(d, "tx", 1), d.frame(), setattr(d, "tx", 0), d.frame()
    assert seen[-1] == 0 and 1 in seen


# ---- the main unit's part ----

ASK, SENDING = 4, 0x2000D74C


def asked(**kw):
    """A main unit that is asked where the station is, and the line of text that it sends."""
    from test_keyer import FRAME, Line
    e = Line(**kw)
    e.m.write(FRAME + 0x37, bytes([ASK]))
    return e


def answer(e):
    """(Hz or None, how many characters, which of the last seven are ours), and whether it is an answer about a station."""
    from test_keyer import REPLY
    word = e.m.word(REPLY)
    return word >> 4 & 0x7FF, word >> 15 & 31, word >> 20 & 127, bool(word & ANSWER)


def test_it_counts_the_characters_and_tells_whose_they_are():
    e = asked(wpm=30)
    e.run(200)
    first = answer(e)
    assert first[0] == NOT_YET and not first[3]                      # it has not heard anything yet
    e.receive("N0CALL"), e.run(300)
    assert [answer(e)[i] for i in (1, 2)] == [(first[1] + 6) % 32, 0]
    e.paddles("TU", 30), e.run(300)
    said = e.line.split("N0CALL")[1]
    assert "TU" in said and answer(e)[1] == (first[1] + 6 + len(said)) % 32
    own = answer(e)[2]
    assert own == (1 << len(said)) - 1 or own == (1 << len(said.strip())) - 1 << 1
    e.receive("K"), e.run(100)
    assert answer(e)[2] == (own << 1 & 127)
    e.receive("ABCDEFGHIJKLMNOPQRSTUVWXYZ"), e.run(700)
    assert answer(e)[1:3] == ((first[1] + 6 + len(said) + 27) % 32, 0)


def test_without_the_question_the_word_is_what_it_was():
    from test_keyer import FRAME, REPLY
    e = asked(wpm=30)
    e.paddles("K", 30), e.run(300)
    e.m.write(FRAME + 0x37, b"\0"), e.run(5)
    assert e.m.word(REPLY) & 0xFFFFFFF == 0


def test_a_frame_that_is_on_its_way_does_not_change():
    from test_keyer import FRAME, REPLY
    e = asked(wpm=30)
    e.receive("CQ"), e.run(100)
    seen = []
    for n in range(12):
        e.m.write(SENDING, b"\1\0\0\0")
        before = e.m.word(REPLY)
        e.receive("E")
        for _ in range(32):
            e.run(1)
            assert e.m.word(REPLY) == before
        e.m.write(SENDING, b"\2\0\0\0"), e.run(50)
        seen.append(answer(e)[1])
    assert [(b - a) % 32 for a, b in zip(seen, seen[1:])] == [1] * 11
    word = lambda part, a, b, c: 1 << 29 | part << 24 | sum((ord(x) - 32 & 63) << 6 + 6 * i for i, x in enumerate((a, b, c)))
    for i in range(12):
        e.m.write(FRAME + 0x58, [word(0, "C", "Q", " "), word(1, "K", "\x5f", "\x5f"), 1 << 29 | 31 << 24][i % 3]), e.run(20)
    assert e.m.word(REPLY) & 15 == 9
    e.m.write(SENDING, b"\1\0\0\0"), e.run(20, 1), e.run(20)          # except for a message, which the head has to know
    assert not e.m.word(REPLY) & 8


@pytest.mark.parametrize("loss", [0, 0.3])
def test_both_units_together(loss):
    """What is received and what is sent, in the frames that the main unit sends, is what the head writes. Some of them may be lost."""
    from test_keyer import LINE, REPLY
    e, d, rng, meant = asked(wpm=25), Focus(), np.random.default_rng(9), []

    def link(ms=None):
        if len(e.log) % 85 == 0 and rng.random() >= loss:
            d.h.write(0x20005678, struct.pack("<BBBBHHI", 0xB0, 0, 0, 132, 0, 0x1123, e.m.word(REPLY)))
            d.h.write(0x2000568C, e.m.read(LINE, 28)), d.h.write(0x20000334, b"\1"), d.h.call(0x0800C170)
        return 0

    run = e.run

    def slowly(ms, paddle=0):
        for _ in range(ms):
            run(1, paddle), link()

    e.run = slowly
    for text_, own in ("N0CALL DE K1ABC K1ABC ", False), ("TU EE 5NN ", True), ("EEE ES TT 73 ", False), ("EE", True):
        if own:
            e.paddles(text_, 25)
        else:
            for c in text_:
                e.receive(c), e.run(60)
        e.run(400)
        meant.append((text_, own))
    for _ in range(6):
        e.run(85)
    lines = written(d)[0]
    shown = "".join(said + " " for said, _, _ in lines).split()
    assert shown == e.line.split()[-len(shown):] and len(shown) >= 4
    assert "".join(t for t, _ in meant).replace(" ", "").endswith("".join(shown))
    ours = [same(ink, AMBER) or same(ink, 0x00779F) for _, inks, _ in lines for _, ink in sorted(inks.items())]
    whose = [own for t, own in meant for c in t if c != " "]
    assert ours == whose[-len(ours):]
