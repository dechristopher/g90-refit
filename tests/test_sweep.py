"""The SWR sweep: the main unit with an antenna, the page of the head, and both of them connected."""
import struct

import numpy as np
import pytest
from antenna import Tuner
from emu import SETTINGS, Machine
from screen import AMBER, GREEN, LARGE, LIGHT, SMALL, keys, text
from test_keyer import MAIN
from test_cwview import CW_VIEW
from test_menu import CLOSE, EXIT, NEXT, OK, PREV, desk, dial, go, knob
from test_menu import DIAL as DIAL_KEY
from test_tuner import FRAME, IN, RELAYS, Radio
from unicorn.arm_const import UC_ARM_REG_D0

SYNTHESIZER = 0x080060F0
ASK, REPLY, LEVELS = FRAME + 0x48, 0x2000D7F0, 0x2000D7F0 + 0x30
FROM, STEP, MAY, ARM, RESULT = 1, 2, 3, 6, 7
NOT_SENT, NO_READING = 255, 254
WAY, DIAL, POW = SETTINGS + 0x24, SETTINGS + 4, 0x84
RED, YELLOW, TINY = 0x421F, 0x4DDE, (0x08023788, 4, 6)
RADIOS = []


def dipole(resonant, quality=9, ohms=62, coax=9.0):
    """Its impedance at the radio's end of some metres of RG-58."""
    def at(hz):
        z = ohms * (hz / resonant) ** 1.6 + 1j * quality * ohms * (hz / resonant - resonant / hz)
        g = (z - 50) / (z + 50) * np.exp(-4j * np.pi * hz / (3e8 * 0.66) * coax) * 10 ** (-0.045 * np.sqrt(hz / 28e6))
        return 50 * (1 + g) / (1 - g)
    return at


def swr(z):
    g = abs((z - 50) / (z + 50))
    return (1 + g) / (1 - g)


class Sweeper(Radio):
    """A main unit whose antenna is another one at each frequency. The synthesizer needs a ms."""

    def __init__(self, *patches):
        super().__init__(*patches)
        self.m.write(0x2000BC6C, SYNTHESIZER | 1), self.m.stub(SYNTHESIZER, SYNTHESIZER, self.hop)
        self.sent, self.antenna, self.parts = [], None, {}

    def tuner_at(self, hz):
        return Tuner(hz, self.antenna(hz), **self.parts)

    def hop(self, *_):
        hz, = struct.unpack("<d", struct.pack("<Q", self.m.u.reg_read(UC_ARM_REG_D0)))
        self.wait(0.978)
        self.sent.append((self.ms, round(hz)))
        self.tuner = self.tuner_at(hz) if self.antenna else None

    def ask(self, item, value=0):
        """A frame from the head. Returns whether the main unit has repeated it."""
        self.m.write(ASK, 4 << 28 | item << 24 | value)
        self.m.call("every_frame")
        return self.m.word(REPLY + 12) == self.m.word(ASK)

    def result(self):
        """(number, what comes back at each point: 240 = all of it), from the frame to the head, or None if the scope's levels are in it."""
        usual = [7] * 160
        self.m.write(0x20011000, struct.pack("<160H", *usual)), self.m.write(LEVELS, bytes(320))
        self.m.call("send_levels", 0x20011000, LEVELS, 160)
        frame = self.m.read(LEVELS, 320)
        if frame == struct.pack("<160H", *usual):
            return None
        magic, number, count, _ = struct.unpack_from("<4H", frame)
        assert magic == 0x5357 and count <= 64
        return number, list(frame[8:8 + count])

    def sweep(self, antenna, low, high, points=64, may=(), number=5, supply=True, **kw):
        self.antenna, self.parts = antenna, {k: kw.pop(k) for k in ("coils", "capacitors", "tolerance", "seed") if k in kw}
        step = (high - low) // (points - 1) // 10 * 10
        self.m.write(FRAME, bytes(96)), self.m.write(FRAME + 4, struct.pack("<I", low + points // 2 * step))
        assert self.ask(FROM, low // 100) and self.ask(STEP, points << 16 | step // 10)
        assert all(self.ask(MAY + i, word) for i, word in enumerate(may)) and self.ask(ARM, number)
        self.m.write(RELAYS, 0x2A2345)
        self.connect(self.tuner_at(low + points // 2 * step), supply=supply, **kw)
        self.sent.clear()
        assert self.m.call("tune") == 3                          # nothing to save
        self.took = self.ms
        self.points = [low + i * step for i in range(points)]
        assert self.m.word(RELAYS) == 0x2A2345                   # as before, and the tuner is still out
        assert self.ask(RESULT)
        return self.result()


def sweeper(fresh=False):
    if fresh or not RADIOS:
        RADIOS.append(Sweeper())
    return RADIOS[-1]


def found(back):
    return np.array([(240 + b) / (240 - b) if b < 240 else 99 for b in back])


# ---- the main unit ----

BANDS = {160: (1.8, 2.0), 80: (3.5, 4.0), 40: (7.0, 7.3), 30: (10.1, 10.15), 20: (14.0, 14.35), 17: (18.068, 18.168), 15: (21.0, 21.45),
         12: (24.89, 24.99), 10: (28.0, 29.7)}


@pytest.mark.parametrize("band", BANDS)
@pytest.mark.parametrize("off,kw,most", ((1.0, {}, 0.04), (0.985, {}, 0.04), (1.03, dict(tolerance=0.08), 0.09)))
def test_the_curve_is_that_of_the_antenna(band, off, kw, most):
    r, (low, high) = sweeper(), (round(1e6 * mhz) for mhz in BANDS[band])
    antenna = dipole(off * (low + high) / 2)
    number, back = r.sweep(antenna, low + 100, high - 100, **kw)
    true, now = np.array([swr(antenna(hz)) for hz in r.points]), found(back)
    good = true < 5
    assert number == 5 and good.any() and (abs(now[good] / true[good] - 1) < most).all(), (true.round(2), now.round(2))
    assert r.took < 900


@pytest.mark.parametrize("band,may", ((15, ()), (160, ()), (15, (0xFF, 0xFFFFF0, 0xFFFF))))
def test_the_first_point_and_one_after_a_gap_are_as_good_as_the_rest(band, may):
    """The frequency before it was far away, and the sensors fade slowly."""
    r, (low, high) = sweeper(), (round(1e6 * mhz) for mhz in BANDS[band])
    antenna = dipole((low + high) / 2)
    _, back = r.sweep(antenna, low + 100, high - 100, may=may, noise=0)
    now = found(back)
    for i in (0, 63) + ((7, 28) if may else ()):
        assert abs(now[i] / swr(antenna(r.points[i])) - 1) < 0.015


@pytest.mark.parametrize("wide", (12e3, 20e3, 60e3))
def test_a_narrow_antenna(wide):
    """A magnetic loop. The points are 4.8 kHz apart, and its dip is not washed out."""
    def loop(hz):
        return 50 * (1 + 0.707j * 7.15e6 / wide * (hz / 7.15e6 - 7.15e6 / hz))
    r = sweeper()
    _, back = r.sweep(loop, 7_000_100, 7_299_900)
    true, now = np.array([swr(loop(hz)) for hz in r.points]), found(back)
    assert true.min() < 1.3 and (abs(now / true - 1)[true < 5] < 0.1).all() and abs(now.argmin() - true.argmin()) <= 1


def test_it_sends_where_it_may_and_nowhere_else():
    r, may = sweeper(), (0xFFF000, 0, 0xF)
    allowed = [i for i in range(64) if may[i // 24] >> i % 24 & 1]
    _, back = r.sweep(dipole(14.1e6), 14_000_100, 14_349_900, may=may)
    dial = r.points[32]
    assert [i for i, b in enumerate(back) if b != NOT_SENT] == allowed and max(back[i] for i in allowed) < NO_READING
    assert {hz for _, hz in r.sent} == {r.points[i] for i in allowed} | {dial} and r.sent[-1][1] == dial
    assert len(r.sent) == 4 * len(allowed) + 1


def test_the_power_and_the_relays():
    """2 W, four settings, and all as it was in the end."""
    r = sweeper()
    r.sweep(dipole(7.1e6), 7_000_100, 7_299_900)
    volts = r.drive * r.tuner.seen(r.contacts)[1]
    assert 1.7 < (volts / 0.8) ** 2 * 5 < 2.6 and abs(r.watts - 5) < 0.1              # it was 2 W, and stock's control wants 5 again
    used = [word for _, word in r.words]
    assert len(used) == 6 and len(set(used[1:5])) == 4 and used[0] == IN | 0x2A0000 and used[5] == 0x2A2345 and r.took < 800


def test_no_power_and_no_antenna():
    r = sweeper()
    assert set(r.sweep(dipole(7.1e6), 7_000_100, 7_299_900, supply=False)[1]) == {NO_READING}
    _, back = r.sweep(lambda hz: 1e6 + 0j, 7_000_100, 7_299_900)
    assert min(back) > 215                                       # 20 and more


@pytest.mark.parametrize("junk", (b"\0", b"\xff", b"\x5a"))
def test_memory_after_power_on(junk):
    """It is not cleared. A usual TUNE stays one, and the scope has its levels."""
    r = Sweeper()
    r.m.write(0x20010000, junk * 0x1000), r.m.write(FRAME, bytes(96)), r.m.call("every_frame")
    assert r.result() is None and r.m.word(REPLY + 12) == 0
    r.tune(14_100_000, 80 + 20j)
    assert not r.sent and r.true < 1.2
    assert r.sweep(dipole(14.2e6), 14_000_100, 14_349_900)[0] == 5


def test_a_closed_page_forgets_it():
    """Or the next TUNE would be a sweep. And a second TUNE with the same question is one, too."""
    r = sweeper()
    r.sweep(dipole(14.2e6), 14_000_100, 14_349_900)
    assert r.ask(0) and r.result() is None                       # the page is still open
    for words in (((FROM, 140001), (STEP, 64 << 16 | 555), (ARM, 9), None), (None,), ((FROM, 140001), None)):
        for word in words:
            r.ask(*word) if word else r.m.write(ASK, 0) or r.m.call("every_frame")
        r.sent.clear()
        assert r.m.word(ASK) == 0 and r.result() is None
        r.tune(14_100_000, 80 + 20j)
        assert not r.sent


# ---- both units ----

class Station:
    """A head and a main unit, with the frames between them: every 28 ms to the main unit, every 85 ms to the head."""

    def __init__(self, antenna, answers=True, late=False, deaf_to=None, **kw):
        self.d, self.r, self.ms, self.busy, self.latched, self.answers = desk(), sweeper(), 0, None, False, answers
        self.r.antenna, self.r.parts, self.kw, self.on_air, self.dials = antenna, {}, kw, [], []
        self.r.sent.clear()
        self.late, self.deaf_to, self.levels = late, deaf_to, bytes(320)         # late: the levels in a frame are those of the one before
        self.d.h.on_delay = self.wait
        self.r.m.write(FRAME, bytes(96)), self.r.m.call("every_frame")

    def wait(self, ms):
        for _ in range(ms):
            self.ms += 1
            self.on_air.append(self.busy is not None)
            if self.busy is not None and self.ms >= self.busy[0]:
                self.state, self.busy = self.busy[1], None
            if self.ms % 28 == 0:
                self.to_main()
            if self.ms % 85 == 0:
                self.to_head()

    state = 0

    def to_main(self):
        m, h = self.r.m, self.d.h
        item = h.word(SETTINGS + 0x48) >> 24 & 15
        if self.busy is not None or not self.answers or (item and item == self.deaf_to):
            return
        m.write(FRAME, h.read(SETTINGS, 0x5C)), m.call("every_frame")
        way = h.word(WAY)
        dial = h.word(DIAL)
        if way & 0x2000 and way & 0x80 and not self.latched:
            self.latched = True
            before, sent = m.word(RELAYS), len(self.r.sent)
            self.r.connect(self.r.tuner_at(dial), **self.kw)
            done = m.call("tune")
            self.dials.append((dial, len(self.r.sent) - sent, way))
            assert m.word(RELAYS) == before
            self.state, self.busy = 2, (self.ms + round(self.r.ms), 1 if done == 1 else 3)
        if not way & 0x2000:
            self.latched = False

    def to_head(self):
        m, h = self.r.m, self.d.h
        if self.answers:
            m.write(0x20011000, struct.pack("<160H", *[3] * 160)), m.call("send_levels", 0x20011000, LEVELS, 160)
            h.write(0x2000567C, struct.pack("<I", 0x1133 << 16 | self.state)), h.write(0x20005678 + 12, m.read(REPLY + 12, 4))
            before, self.levels = self.levels, m.read(LEVELS, 320)
            h.write(0x200056A8, before if self.late else self.levels)

    def page(self, *acts):
        return self.d.menu(POW, *acts, func=False)


SWEEP, VOL, FILTER = OK, 0x104, 0x102


def station(antenna, hz=28_060_000, vfo=0, license=0, split=False, **kw):
    s = Station(antenna, **kw)
    h = s.d.h
    h.write(DIAL + 16 * vfo, struct.pack("<I", hz)), h.write(SETTINGS + 0x36, bytes([h.read(SETTINGS + 0x36, 1)[0] & 0xFE | vfo]))
    h.write(SETTINGS + 0x59, bytes([license << 2])), h.write(WAY, struct.pack("<I", h.word(WAY) & ~2 | 2 * split))
    s.vfo = vfo
    return s


def said(picture, y, colour=None):
    words, inks, _ = text(picture, 2, y, 26, SMALL)
    assert not colour or inks == {colour}, inks
    return words.rstrip()


SLATE, COLOURS, WHITE = 0x41A6, (GREEN, YELLOW, RED), 0xFFFF
X0, X1, TOP, BOTTOM = 4, 155, 21, 95
row = lambda swr: BOTTOM - 74 * np.log10(swr)


def top(picture):
    """(band, frequency, SWR) in the line at the top, or what else is there."""
    wide = int((picture[5, :30] == SLATE).sum() + (picture[5, :30] == WHITE).sum())
    if picture[5, 3] != SLATE:
        return text(picture, 3, 1, 9)[0].strip()
    band = text(picture, 5, 4, (wide - 5) // 6, SMALL)[0]
    swr = "TX" if picture[8, 140] == RED else text(picture, 133, 1, 3)[0].strip() if picture[1:15, 133:157].any() else ""
    return band, text(picture, 31, 1, 6)[0].strip(), swr


def curve(picture):
    """The SWR in each column where there is a curve, from the middle of its two or more bright rows."""
    seen = {}
    for x in range(X0, X1 + 1):
        rows = TOP + np.flatnonzero(np.isin(picture[TOP:BOTTOM + 1, x], COLOURS))
        if len(rows):
            seen[x] = 10 ** ((BOTTOM - np.mean(rows) + 0.5) / 74)
    return seen


def _reads(page, x, y, words, font=TINY):
    try:
        return text(page, x, y, len(words), font)[0] == words
    except (AssertionError, KeyError):
        return False


def cursor(picture):
    """The column of the upright line. The square on it is 5 columns wide."""
    lit = [x for x in range(X0, X1 + 1) if (picture[TOP:BOTTOM + 1, x] == LIGHT).sum() > 60]
    return lit[0] if len(lit) == 1 else lit


def bar(picture):
    """The columns that are green below the curve."""
    rows = picture[97:100, X0:X1 + 1]
    assert (rows == rows[0]).all()
    return X0 + np.flatnonzero(rows[0] == GREEN)


def tiles(picture):
    """name: (SWR, MHz, its colour, or that around it if it is marked)"""
    found = {}
    for n in range(10):
        x, y = 2 + n % 5 * 32 - n % 5 // 2, 18 + n // 5 * 46
        name = NAMES[n]
        assert text(picture, x + 15 - 3 * len(name), y + 3, len(name), SMALL)[0] == name
        swr, inks, _ = ("", None, None) if _reads(picture, x + 7, y + 14, "--", LARGE) else text(picture, x + 3, y + 14, 3)
        edge = {int(v) for v in np.concatenate((picture[y - 1, x:x + 30], picture[y + 43, x:x + 30]))}          # neighbours can share the sides
        assert len(edge) == 1 and (0 in edge or {int(v) for v in picture[y:y + 43, (x - 1, x + 30)].flat} == edge)
        mhz = ""
        for count in (5, 4):
            if not mhz and picture[y + 33:y + 38, x + 15 - 2 * count].any():
                mhz = text(picture, x + 15 - 2 * count, y + 33, count, TINY)[0].strip()
        found[name] = (swr, mhz, inks and next(iter(inks)), edge.pop())
    return found


NAMES = ["160", "80", "60", "40", "30", "20", "17", "15", "12", "10"]


def test_the_page_of_one_band():
    antenna = dipole(28.45e6)
    s = station(antenna)
    page, = s.page(SWEEP, EXIT)[:1]
    assert keys(page) == "PREV SWEEP EXIT NEXT"
    band, mhz, value = top(page)
    best = min(np.arange(28e6, 29.7e6, 1e4), key=lambda hz: swr(antenna(hz)))
    assert (band, value) == ("10m", "1.2") and abs(float(mhz) - best / 1e6) < 0.05
    column = lambda mhz: X0 + (mhz - 28) / 1.7 * (X1 - X0)
    assert abs(cursor(page) - column(float(mhz))) <= 1
    shown = curve(page)
    assert len(shown) > 140 and all(abs(seen / swr(antenna(28e6 + 1.7e6 * (x - X0) / 151)) - 1) < 0.06 for x, seen in shown.items())
    good = bar(page)                                             # where it is below 2
    assert good[0] == X0 and (np.diff(good) == 1).all() and swr(antenna(28e6 + 1.7e6 * (good[-1] - X0 - 2) / 151)) < 2.02
    assert swr(antenna(28e6 + 1.7e6 * (good[-1] - X0 + 3) / 151)) > 1.98
    assert [x for x in range(160) if page[19, x] == YELLOW] == [round(column(28.06)) + d for d in (0,)]          # the dial, a triangle
    assert not page[:112, :2].any() and not page[:112, 158:].any()                                                 # away from the edges


@pytest.mark.parametrize("hz,said_", ((1_850_000, "1.80 1.85 1.90 1.95 2.00"), (3_560_000, "3.6 3.8 4.0"), (5_360_000, "5.355 5.360 5.365"),
                                      (7_060_000, "7.0 7.1 7.2 7.3"), (10_110_000, "10.10 10.12 10.14"), (14_060_000, "14.0 14.1 14.2 14.3"),
                                      (18_090_000, "18.10 18.15"), (21_060_000, "21.0 21.2 21.4"), (24_900_000, "24.90 24.95"),
                                      (28_060_000, "28.0 28.5 29.0 29.5")))
def test_the_numbers_below_are_round(hz, said_):
    """And each is where it belongs."""
    page = station(dipole(1.0 * hz), hz).page(dial(0), EXIT)[0]
    low, high = next((low, high) for low, high, _ in bands(station(dipole(1e7))) if low <= hz <= high)
    low, high = (low + 100, high - 100) if hz // 1_000_000 != 5 else (5_351_600, 5_366_400)
    high = low + (high - low) // 63 // 10 * 10 * 63              # the last of the 64 points
    for number in said_.split():
        x = X0 + (float(number) * 1e6 - low) / (high - low) * 151
        left = max(X0, min(round(x) - 2 * len(number), 156 - 4 * len(number)))
        found = [at for at in range(left - 1, left + 2) if 0 <= at and _reads(page, at, 102, number)]
        assert len(found) == 1, number
    lit = page[102:108].any(axis=0)
    assert lit.sum() <= 4 * sum(len(n) for n in said_.split())   # and no others


@pytest.mark.parametrize("resonant,hz,best,words,x", (
    (24.2e6, 28_060_000, 28.0, "< too long", 14), (23.2e6, 21_060_000, 21.449, "too short >", 82), (24.2e6, 24_900_000, 24.89, None, 14),
    (7.1e6, 14_060_000, None, "not for 20 m", 14)))
def test_what_it_says(resonant, hz, best, words, x):
    """Only if there is something to say."""
    page = station(dipole(resonant), hz).page(SWEEP, EXIT)[0]
    _, mhz, value = top(page)
    if words:
        got, ink, _ = text(page, x, 83, len(words), SMALL)
        assert got == words and ink == {YELLOW}
    else:
        assert len(bar(page)) == 152 and not (page[83:91] == YELLOW).any()
    if best:
        assert abs(float(value) / swr(dipole(resonant)(best * 1e6)) - 1) < 0.05 and abs(float(mhz) - best) < 0.01
    else:
        assert value == ">10" and not len(bar(page))


def test_the_dial_moves_the_cursor():
    """From point to point, and it leaves nothing behind. It never tunes."""
    antenna = dipole(28.45e6)
    s = station(antenna)
    first, *seen, back = s.page(SWEEP, dial(1), dial(20), dial(-200), dial(500), dial(-200), dial(21 + 200 - 200), EXIT)[:7]
    at = lambda p: float(top(p)[1])
    assert at(seen[0]) - at(first) == pytest.approx(0.027, abs=0.0021) and at(seen[1]) - at(seen[0]) == pytest.approx(0.54, abs=0.02)
    assert (at(seen[2]), at(seen[3]), at(seen[4])) == (28.0, 29.7, 28.0)
    for p in (first, *seen, back):
        x = cursor(p)
        assert abs(X0 + (at(p) - 28) / 1.7 * 151 - x) <= 1
        assert float(top(p)[2]) == pytest.approx(swr(antenna(at(p) * 1e6)), rel=0.05)
        y = round(row(swr(antenna(at(p) * 1e6))))
        assert WHITE in p[y - 3:y + 4, x] and {int(v) for v in p[TOP:BOTTOM + 1, x]} <= {WHITE, LIGHT, *COLOURS}
    rest = np.ones((112, 160), bool)
    for p in (seen[2], seen[4]):
        assert (p == seen[2]).all()
    for p in (first, seen[1], back):
        same = p[:112] == seen[2][:112]
        same[:15], same[:, cursor(p) - 2:cursor(p) + 3], same[:, X0 - 2:X0 + 3] = True, True, True
        rest &= same
    assert rest.all() and s.d.h.word(DIAL) == 28_060_000


def test_only_sweep_sends():
    """A press of a knob goes to all the bands and back, and the other two knobs do as PREV and NEXT."""
    s = station(dipole(14.2e6), 14_060_000)
    acts = (DIAL_KEY, dial(-1), DIAL_KEY, knob(1), NEXT, PREV, ("volume", -1), VOL, dial(2), FILTER, dial(3), dial(-3))
    pages = [top(p) if isinstance(top(p), str) else top(p)[0] for p in s.page(*acts, EXIT)[:len(acts)]]
    assert pages == ["All bands", "All bands", "30m", "20m", "17m", "20m", "30m", "All bands", "All bands", "17m", "17m", "17m"]
    assert not s.dials and not any(s.on_air)


@pytest.mark.parametrize("vfo,split", ((0, False), (0, True), (1, True)))
def test_it_leaves_everything_as_it_was(vfo, split):
    s = station(dipole(14.2e6), 14_060_000, vfo, split=split)
    h = s.d.h
    before = h.read(SETTINGS, 0x5C)
    s.page(SWEEP, EXIT)
    (dial, hops, way), = s.dials
    assert (14_000_000 if vfo == 0 else 0) < dial < 14_350_000 or vfo
    assert hops == 4 * 64 + 1 and not way & 2
    assert h.read(SETTINGS, 0x5C) == before and h.read(0x200071C7, 1) == b"\0"
    assert h.read(0x200056A8, 2) == b"\3\0"                      # the scope has its levels again, and never sees the numbers
    assert s.r.m.read(FRAME + 4, 0x20) == before[4:0x24]         # and the main unit the dial


def test_all_bands():
    s = station(dipole(24.2e6), 27_000_000)                      # in no band: it opens with this page
    s.d.h.write(WAY, struct.pack("<I", s.d.h.word(WAY) & ~(1 << 17)))
    empty, page, ten, twelve, over, moved, opened = s.page(dial(0), SWEEP, PREV, PREV, knob(2), dial(-1), DIAL_KEY, EXIT)[:7]
    assert all(way >> 17 & 1 for _, _, way in s.dials) and not s.d.h.word(WAY) >> 17 & 1          # else stock goes another way to transmit
    assert top(page) == "All bands" and keys(page) == "PREV SWEEP EXIT NEXT"
    assert len(s.dials) == 10 and sum(s.on_air) < 3500 and s.ms < 9500
    assert {(value, mhz) for value, mhz, *_ in tiles(empty).values()} == {("", "")} and text(empty, 102, 6, 9, SMALL)[0] == "sends 2 W"
    found = tiles(page)
    assert text(page, 138, 6, 3, SMALL)[0] == "SWR" and found["160"][:2] == (">10", "") and found["12"][:3] == ("1.7", "24.89", GREEN)
    assert found["10"][:3] == ("6.2", "28.00", RED) and found["15"][:3] == ("6.4", "21.45", RED)
    assert [name for name, tile in found.items() if tile[3] == WHITE] == ["160"]
    assert top(ten)[0] == "10m" and text(ten, 14, 83, 10, SMALL)[0] == "< too long"             # with the same numbers
    assert top(twelve) == ("12m", "24.890", "1.7") and top(over) == "All bands"
    marked = lambda p: [name for name, tile in tiles(p).items() if tile[3] == WHITE]
    assert marked(over) == ["12"] and marked(moved) == ["15"] and top(opened)[0] == "15m"
    assert not page[:112, 0].any() and not page[:112, 159].any()


def test_each_tile_can_have_the_mark():
    """All of the frame, also after the page has been drawn anew, and no other tile has a part of it."""
    s = station(dipole(14.2e6), 1_850_000)
    for n, name in enumerate(NAMES):
        last = s.page(DIAL_KEY, dial(n), DIAL_KEY, DIAL_KEY, EXIT)[3]                         # to the tiles, to this one, into it, and back
        white = np.argwhere(last[16:110] == WHITE) + [16, 0]
        x, y = 2 + n % 5 * 32 - n % 5 // 2, 18 + n // 5 * 46
        frame = {(r, c) for r in (y - 1, y + 43) for c in range(x - 1, x + 31)} | {(r, c) for r in range(y - 1, y + 44) for c in (x - 1, x + 30)}
        assert {tuple(v) for v in white.tolist()} == frame, name


def bands(s):
    h = s.d.h
    return [struct.unpack("<3I", h.read(0x20000290 + 12 * i, 12)) for i in range(10)]


def test_it_sends_in_the_bands_only():
    s = station(dipole(14.2e6))
    s.page(PREV, NEXT, NEXT, SWEEP, EXIT)
    table_ = [(low, high) for low, high, used in bands(s) if used]
    assert len(s.r.sent) == 10 * (4 * 16 + 1)
    for _, hz in s.r.sent:
        assert any(low + 100 <= hz <= high - 100 for low, high in table_) and not 5_330_000 < hz < 5_351_600 and not 5_366_400 < hz < 5_406_000


@pytest.mark.parametrize("license,hz,ranges", ((1, 21_060_000, [(21.025, 21.2)]), (2, 14_060_000, [(14.025, 14.15), (14.225, 14.35)]),
                                               (4, 3_560_000, [(3.5, 4.0)]), (1, 28_060_000, [(28.0, 28.5)])))
def test_it_keeps_to_the_license(license, hz, ranges):
    """CW may be sent wherever the class may send at all."""
    s = station(dipole(1.01 * hz), hz, license=license)
    page = s.page(SWEEP, EXIT)[0]
    sent = {hz / 1e6 for _, hz in s.r.sent}
    assert len(sent) > 15 and all(any(low < mhz < high for low, high in ranges) for mhz in sent) and len(s.dials) == 1
    if len(ranges) > 1:                                          # the curve has a gap
        columns = curve(page)
        assert not any(72 < x < 98 for x in columns) and any(x < 60 for x in columns) and any(x > 110 for x in columns)
        assert not any(72 < x < 98 for x in bar(page))


@pytest.mark.parametrize("country,license,count", ((2, 0, 16), (2, 2, 0), (3, 0, 16), (6, 0, 0)))
def test_60_m_abroad(country, license, count):
    """Without a license it keeps to what the highest one of the country may use there: in the UK, in Germany, and in Japan nothing."""
    s = station(dipole(5.36e6), 5_357_000, license=license)
    s.d.h.write(0x20008880 + 86, bytes([0x80 | country] * 2))
    s.page(SWEEP, EXIT)
    sent = [hz for _, hz in s.r.sent if 5_250_000 < hz < 5_450_000]
    assert bool(sent) == bool(count) and (country != 3 or all(5_351_500 < hz < 5_366_500 for hz in sent))


def test_a_band_that_the_license_does_not_have():
    s = station(dipole(14.1e6), 14_060_000, license=1)           # Technician
    first, every = s.page(SWEEP, DIAL_KEY, SWEEP, EXIT)[0:3:2]
    assert said(first, 40, AMBER) == "Not in your license." and top(first)[0] == "20m" and top(every) == "All bands"
    assert {name for name, (value, *_) in tiles(every).items() if value} == {"80", "40", "15", "10"} and len(s.dials) == 4


def test_a_key_ends_the_round():
    s = station(dipole(24.2e6), 27_000_000)
    usual = s.wait

    def wait(ms):
        usual(ms)
        s.d.h.write(s.d.h.KEYS, EXIT if len(s.dials) == 3 and s.busy else 0)
    s.d.h.on_delay = wait
    page = s.page(SWEEP, EXIT)[0]
    assert len(s.dials) == 3 and [bool(value) for value, *_ in tiles(page).values()] == [True] * 3 + [False] * 7


@pytest.mark.parametrize("kw", ({"answers": False}, {"deaf_to": STEP}, {"deaf_to": ARM}))
def test_an_older_main_unit_or_one_that_does_not_hear(kw):
    """TUNE would be the usual one then, with 5 W, and save its match."""
    s, asked = station(dipole(24.2e6), **kw), []
    usual = s.wait

    def wait(ms):
        usual(ms)
        asked.append(s.d.h.word(WAY) & 0x2080)
    s.d.h.on_delay = wait
    before = s.d.h.word(DIAL)
    page = s.page(SWEEP, EXIT)[0]
    assert said(page, 40, AMBER) == "No answer from the main" and not s.dials and not any(asked) and s.d.h.word(DIAL) == before


def test_the_scope_never_sees_the_numbers():
    s = station(dipole(28.45e6), late=True)
    s.page(SWEEP, EXIT)
    assert s.d.h.read(0x200056A8, 2) == b"\3\0"


def test_no_power_comes_out():
    page = station(dipole(24.2e6), supply=False).page(SWEEP, EXIT)[0]
    assert said(page, 40, AMBER) == "No power came out."


def test_nothing_is_sent_without_sweep():
    s = station(dipole(24.2e6))
    first, *_ = s.page(PREV, PREV, NEXT, knob(3), knob(-2), 0x88, EXIT)
    assert not s.dials and not any(s.on_air) and top(first) == ("12m", "", "--")                 # the dial is not in this band
    here = station(dipole(24.2e6)).page(dial(0), EXIT)[0]
    assert top(here) == ("10m", "28.060", "--") and text(here, 14, 48, 23, SMALL)[0] == "SWEEP sends 2 W for 1 s" and not len(bar(here))


def test_it_says_that_it_is_on_the_air():
    """And how far it is, for a band alone. Among the tiles the one that it is at has a frame."""
    s, shown = station(dipole(28.45e6)), []
    usual = s.wait

    def wait(ms):
        if s.busy:
            shown.append((s.d.h.lcd.copy(), s.d.h.read(0x200071C7, 1), s.busy[0] - s.ms))
        usual(ms)
    s.d.h.on_delay = wait
    page, *_ = s.page(SWEEP, EXIT)
    assert all(top(p)[2] == "TX" and on == b"\1" for p, on, _ in shown[::50]) and top(page)[2] == "1.2"
    far = [int((p[98, X0:X1 + 1] == YELLOW).sum()) for p, *_ in shown]
    assert far[0] <= 2 and far == sorted(far) and max(np.diff(far)) <= 2 and 120 < far[-1] <= 152 and not (page[98] == YELLOW).any()
    shown.clear(), s.page(DIAL_KEY, SWEEP, EXIT)
    frames = [[name for name, tile in tiles(p).items() if tile[3] == YELLOW] for p, *_ in shown[::25]]
    assert [name for name, before in zip(frames, [None, *frames]) if name != before] == [[name] for name in NAMES]
    assert all(p[8, 140] == RED for p, *_ in shown[::25])


@pytest.mark.parametrize("on", (0, 1))
@pytest.mark.parametrize("acts", ((EXIT,), (SWEEP, EXIT), (PREV, SWEEP, EXIT)))
def test_nothing_of_the_page_is_left(on, acts):
    """The usual screen, or CW Focus, is as if it had never been there. The waterfall begins anew, as after the system menu."""
    s, usual = station(dipole(28.45e6)), []
    s.d.h.write(CW_VIEW, bytes([on])), s.d.h.write(SETTINGS + 9, b"\4")
    for page in False, True:
        if page:
            s.page(*acts)
        s.d.h.lcd[:] = 0 if not page else s.d.h.lcd
        s.d.h.write(0x200071A4, 0x3FFF), s.d.h.write(0x20005A5C, bytes(15 * 320)), s.d.h.call(0x0800BCC0)
        for _ in range(40):
            s.d.h.spectrum([3] * 160)
        usual.append(s.d.h.lcd.copy())
    assert (usual[0] == usual[1]).all() and usual[0].any()


def test_the_line_in_the_menu():
    s = station(dipole(28.45e6))
    here, empty, page, back = s.d.system(go("SWR Sweep"), DIAL_KEY, SWEEP, EXIT, CLOSE)
    assert top(page)[0] == top(empty)[0] == "10m" and top(page)[2] == "1.2" and (here == back).all()


def test_stock_does_nothing_with_our_question():
    """Its function for the letters of the Version page, with the main unit as it is and with ours."""
    for patches in (("main",), MAIN):
        m = Machine(*patches)
        for word in (4 << 28, 4 << 28 | ARM << 24 | 5):
            m.write(REPLY, bytes(16)), m.write(0x2000BC7C, 0), m.write(ASK, word), m.call(0x0800B3A4)
            assert m.read(REPLY, 16) == bytes(16) and m.read(0x2000BC7C, 1) == b"\0"


def test_an_answer_never_changes_a_frame_on_its_way():
    r = sweeper()
    r.ask(0), r.m.write(REPLY + 12, 65), r.m.write(0x2000D74C, 1)
    assert not r.ask(FROM, 5) and r.m.word(REPLY + 12) == 65
    r.m.write(0x2000D74C, 0)
    assert r.ask(FROM, 5)
    for other in (0, 0x30000004, 0xB0000004):
        r.m.write(REPLY + 12, 65), r.m.write(ASK, other), r.m.call("every_frame")
        assert r.m.word(REPLY + 12) == 65
