"""The SWR sweep: the main unit with an antenna, the page of the head, and both of them connected."""
import struct

import numpy as np
import pytest
from antenna import Tuner
from emu import SETTINGS, Machine
from screen import AMBER, GREEN, LIGHT, SMALL, keys, text
from test_keyer import MAIN
from test_cwview import CW_VIEW
from test_menu import CLOSE, EXIT, NEXT, OK, PREV, desk, go, knob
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


SWEEP = OK


def station(antenna, hz=28_060_000, vfo=0, license=0, split=False, **kw):
    s = Station(antenna, **kw)
    h = s.d.h
    h.write(DIAL + 16 * vfo, struct.pack("<I", hz)), h.write(SETTINGS + 0x36, bytes([h.read(SETTINGS + 0x36, 1)[0] & 0xFE | vfo]))
    h.write(SETTINGS + 0x59, bytes([license << 2])), h.write(WAY, struct.pack("<I", h.word(WAY) & ~2 | 2 * split))
    s.vfo = vfo
    return s


def title(picture):
    return text(picture, 3, 0, 14)[0].rstrip()


def said(picture, y, colour=None):
    words, inks, _ = text(picture, 2, y, 26, SMALL)
    assert not colour or inks == {colour}, inks
    return words.rstrip()


def verdict(picture):
    return said(picture, 93), said(picture, 102, LIGHT)


def curve(picture):
    """The SWR in each column where there is a curve, from the middle of its two or more rows."""
    seen = {}
    for x in range(139):
        rows = 21 + np.flatnonzero(np.isin(picture[21:86, 19 + x], (GREEN, YELLOW, RED)))
        rows = [y for y in rows if x % 4 > 1 or y != 65]         # the line at 2
        if rows and len(rows) < 60:
            seen[x] = 10 ** ((84.5 - np.mean(rows)) / 63)
    return seen


def table(picture):
    """name: (SWR, MHz, where it would be better still)"""
    parts = ((2, 3), (92, 4), (120, 5), (152, 1))
    rows = [[text(picture, x, y, n, SMALL)[0].strip() for x, n in parts] for y in range(19, 19 + 90, 9)]
    return {row[0]: tuple(row[1:]) for row in rows}


def test_the_page_of_one_band():
    antenna = dipole(28.45e6)
    s = station(antenna)
    page, = s.page(SWEEP, EXIT)[:1]
    assert title(page) == "SWR 10 m" and keys(page) == "PREV SWEEP EXIT NEXT"
    first, second = verdict(page)
    best = min(np.arange(28e6, 29.7e6, 1e4), key=lambda hz: swr(antenna(hz)))
    assert first.startswith("Best 1.2 at 28.") and abs(float(first[12:]) - best / 1e6) < 0.05
    low, high = (float(v) for v in second.removeprefix("Under 2: ").split("-"))
    assert low == 28.0 and swr(antenna((high - 0.03) * 1e6)) < 2 < swr(antenna((high + 0.06) * 1e6))
    shown = curve(page)
    assert len(shown) > 130 and all(abs(seen / swr(antenna(28e6 + 1.7e6 * x / 138)) - 1) < 0.06 for x, seen in shown.items())
    assert (page[21:85, 19 + 4] == AMBER).sum() > 50             # where the dial is
    assert [text(page, x, 86, 6, TINY)[0] for x in (19, 76, 134)] == ["28.000", "28.850", "29.700"]


@pytest.mark.parametrize("resonant,hz,best,second", (
    (24.2e6, 28_060_000, 28.0, "Too long: resonant below"), (23.2e6, 21_060_000, 21.45, "Too short: resonant above"),
    (24.2e6, 24_900_000, 24.89, "Under 2 on the whole band"), (7.1e6, 14_060_000, None, "Not an antenna for 20 m")))
def test_what_it_says(resonant, hz, best, second):
    page = station(dipole(resonant), hz).page(SWEEP, EXIT)[0]
    (_, value, _, at), words = verdict(page)[0].split(), verdict(page)[1]
    assert words == second
    if best:
        assert abs(float(value) / swr(dipole(resonant)(best * 1e6)) - 1) < 0.05 and abs(float(at) - best) < 0.01
    else:
        assert value in (">20", "19", "18")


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
    page, ten, twelve, over = s.page(SWEEP, PREV, PREV, knob(2), EXIT)[:4]
    assert all(way >> 17 & 1 for _, _, way in s.dials) and not s.d.h.word(WAY) >> 17 & 1          # else stock goes another way to transmit
    assert title(page) == "SWR, all bands" and keys(page) == "PREV SWEEP EXIT NEXT"
    assert len(s.dials) == 10 and sum(s.on_air) < 3500 and s.ms < 9500
    rows = table(page)
    assert list(rows) == ["160", "80", "60", "40", "30", "20", "17", "15", "12", "10"]
    assert rows["160"] == (">20", "", "") and rows["12"] == ("1.7", "24.89", "<") and rows["10"] == ("6.1", "28.00", "<")
    assert rows["15"] == ("6.3", "21.45", ">")
    assert title(ten) == "SWR 10 m" and verdict(ten)[1] == "Too long: resonant below"          # with the same numbers
    assert title(twelve) == "SWR 12 m" and verdict(twelve)[0] == "Best 1.7 at 24.890" and title(over) == "SWR, all bands"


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
        assert not any(62 < x < 86 for x in columns) and any(x < 50 for x in columns) and any(x > 100 for x in columns)


def test_a_band_that_the_license_does_not_have():
    s = station(dipole(14.1e6), 14_060_000, license=1)           # Technician
    first, every = s.page(SWEEP, NEXT, PREV, PREV, PREV, PREV, PREV, PREV, PREV, SWEEP, EXIT)[0:10:9]
    assert said(first, 24, AMBER) == "Your license has no part" and title(every) == "SWR, all bands"
    assert {name for name, (value, *_) in table(every).items() if value} == {"80", "40", "15", "10"} and len(s.dials) == 4


def test_a_key_ends_the_round():
    s = station(dipole(24.2e6), 27_000_000)
    usual = s.wait

    def wait(ms):
        usual(ms)
        s.d.h.write(s.d.h.KEYS, EXIT if len(s.dials) == 3 and s.busy else 0)
    s.d.h.on_delay = wait
    page = s.page(SWEEP, EXIT)[0]
    assert len(s.dials) == 3 and [bool(value) for value, *_ in table(page).values()] == [True] * 3 + [False] * 7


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
    assert said(page, 24, AMBER) == "The main unit does not" and not s.dials and not any(asked) and s.d.h.word(DIAL) == before


def test_the_scope_never_sees_the_numbers():
    s = station(dipole(28.45e6), late=True)
    s.page(SWEEP, EXIT)
    assert s.d.h.read(0x200056A8, 2) == b"\3\0"


def test_no_power_comes_out():
    page = station(dipole(24.2e6), supply=False).page(SWEEP, EXIT)[0]
    assert said(page, 24, AMBER) == "No power came out."


def test_nothing_is_sent_without_sweep():
    s = station(dipole(24.2e6))
    first, *_ = s.page(PREV, PREV, NEXT, knob(3), knob(-2), 0x88, EXIT)
    assert not s.dials and not any(s.on_air) and said(first, 24) == "Shows where in this band"


def test_it_says_that_it_is_on_the_air():
    s, shown = station(dipole(28.45e6)), []
    usual = s.wait

    def wait(ms):
        if s.busy:
            shown.append(text(s.d.h.lcd, 122, 3, 6, SMALL)[:2]), shown.append(s.d.h.read(0x200071C7, 1))
        usual(ms)
    s.d.h.on_delay = wait
    page = s.page(SWEEP, EXIT)[0]
    assert shown[:2] == [("ON AIR", {RED}), b"\1"] and not page[:14, 122:].any()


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
    assert title(page) == "SWR 10 m" and said(empty, 24) == "Shows where in this band" and (here == back).all()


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
