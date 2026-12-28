"""The frequency turns amber where a US license may not transmit. The chart here is written out by license, as printed ones are; the firmware
has the two tables of the law and looks a signal up in both."""
import random
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_HOOK_CODE, Head
from test_keyer import HEAD
from test_xit import Desk
from test_zoom_main import SPANS, column

OFF, TECHNICIAN, GENERAL, ADVANCED, EXTRA = range(5)
LSB, L_D, USB, U_D, CW, CWR, NFM, AM = range(8)
MORE, FLAGS, SPLIT, REDRAW = SETTINGS + 0x59, SETTINGS + 0x24, 2, 0x200071A4
AMBER, RED, WHITE = 0x00BFFF, 0x4040FF, 0xFFFFFF
TOP, BELOW = (slice(12, 36), slice(23, 97)), (slice(38, 52), slice(23, 97))                  # where the two frequencies are

SAME = [(1800, 2000), (10100, 10150), (18068, 18168), (24890, 24990), (28000, 29700)]
CHART = {
    (EXTRA, "CW"): [*SAME, (3500, 4000), (7000, 7300), (14000, 14350), (21000, 21450)],
    (ADVANCED, "CW"): [*SAME, (3525, 3600), (3700, 4000), (7025, 7300), (14025, 14150), (14175, 14350), (21025, 21200), (21225, 21450)],
    (GENERAL, "CW"): [*SAME, (3525, 3600), (3800, 4000), (7025, 7125), (7175, 7300), (14025, 14150), (14225, 14350), (21025, 21200), (21275, 21450)],
    (TECHNICIAN, "CW"): [(3525, 3600), (7025, 7125), (21025, 21200), (28000, 28500)],
    (EXTRA, "data"): [(1800, 2000), (3500, 3600), (7000, 7125), (10100, 10150), (14000, 14150), (18068, 18110), (21000, 21200), (24890, 24930), (28000, 28300)],
    (ADVANCED, "data"): [(1800, 2000), (3525, 3600), (7025, 7125), (10100, 10150), (14025, 14150), (18068, 18110), (21025, 21200), (24890, 24930), (28000, 28300)],
    (TECHNICIAN, "data"): [(28000, 28300)],
    (EXTRA, "phone"): [(1800, 2000), (3600, 4000), (7125, 7300), (14150, 14350), (18110, 18168), (21200, 21450), (24930, 24990), (28300, 29700)],
    (ADVANCED, "phone"): [(1800, 2000), (3700, 4000), (7125, 7300), (14175, 14350), (18110, 18168), (21225, 21450), (24930, 24990), (28300, 29700)],
    (GENERAL, "phone"): [(1800, 2000), (3800, 4000), (7175, 7300), (14225, 14350), (18110, 18168), (21275, 21450), (24930, 24990), (28300, 29700)],
    (TECHNICIAN, "phone"): [(28300, 28500)]}
CHART[GENERAL, "data"] = CHART[ADVANCED, "data"]
KIND = {LSB: "phone", USB: "phone", L_D: "data", U_D: "data", CW: "CW", CWR: "CW", AM: "phone", NFM: "phone"}
SIGNAL = {LSB: (-2800, 0), L_D: (-2800, 0), USB: (0, 2800), U_D: (0, 2800), CW: (-75, 75), CWR: (-75, 75), AM: (-3000, 3000), NFM: (-5500, 5500)}


def allowed(license, mode, hz):
    low, high = (hz + d for d in SIGNAL[mode])
    if license == TECHNICIAN and mode in (AM, NFM):
        return False
    return any(a * 1000 <= low and high <= b * 1000 for a, b in CHART[license, KIND[mode]])


@pytest.mark.parametrize("license", [TECHNICIAN, GENERAL, ADVANCED, EXTRA])
def test_the_segments_are_those_of_the_chart(license):
    h, rng = Head(*HEAD), random.Random(license)
    edges = {e * 1000 for (who, _), segments in CHART.items() for s in segments for e in s}
    for mode in range(8):
        near = [e - d + by for e in edges for d in SIGNAL[mode] for by in (-1, 0, 1)]
        wide = [rng.randrange(500_000, 30_000_000) for _ in range(60)] + [rng.choice([*edges]) + rng.randrange(-9000, 9000) for _ in range(120)]
        for hz in near + [f for f in wide if not 5_250_000 < f < 5_450_000]:
            assert h.call("licensed", license, mode, hz) == allowed(license, mode, hz), (license, mode, hz)


@pytest.mark.parametrize("license", [GENERAL, ADVANCED, EXTRA])
def test_the_60_m_band_since_february_2026(license):
    """15 kHz for everything up to 2.8 kHz wide, and four channels outside it: the carrier 1.5 kHz below the middle, or in it for CW."""
    h = Head(*HEAD)
    ok = lambda mode, khz: h.call("licensed", license, mode, round(khz * 1000))
    for mode in range(8):
        low, high = SIGNAL[mode]
        inside = mode not in (AM, NFM)
        assert [ok(mode, 5351.5 - low / 1000), ok(mode, 5366.5 - high / 1000), ok(mode, 5358.5)] == [inside] * 3
        assert not ok(mode, 5351.499 - low / 1000) and not ok(mode, 5366.501 - high / 1000)
        for middle in (5332, 5348, 5373, 5405):
            for by in (-4, -1.5, -0.5, 0, 0.5, 1.5, 4):
                right = {USB: by == -1.5, U_D: by == -1.5, CW: by == 0, CWR: by == 0}.get(mode, False)
                if middle < 5351.5 < middle + by:                # that is already in the 15 kHz
                    right = inside and middle + by + low / 1000 >= 5351.5
                assert ok(mode, middle + by) == right, (mode, middle, by)
    assert not any(h.call("licensed", TECHNICIAN, mode, hz) for mode in range(8) for hz in (5330500, 5332000, 5355000))


class Radio(Desk):
    def __init__(self, license=GENERAL, **kw):
        super().__init__(**kw)
        self.h.write(MORE, bytes([license << 2]))
        self.h.write(FLAGS, self.h.word(FLAGS) & ~SPLIT)
        self.h.write(SETTINGS + 0x36, b"\0")
        self.drawn, self.jumper = [], 0
        self.h.u.hook_add(UC_HOOK_CODE, lambda *_: self.drawn.append(1), begin=0x0800AE74, end=0x0800AE74)
        for vfo in range(2):
            self.tune(7_030_000, CW, vfo)

    def tune(self, hz, mode, vfo=0):
        self.h.write(SETTINGS + 4 + 16 * vfo, struct.pack("<I", hz)), self.h.write(SETTINGS + 9 + 16 * vfo, bytes([mode]))
        self.h.write(REDRAW, self.h.word(REDRAW) | 7)

    def look(self, transmit=False):
        """The colours of the large and the small frequency."""
        self.h.write(0x200056A8, np.full(160, 3, "<u2").tobytes()), self.h.write(0x20000334, b"\1"), self.h.write(0x200071C7, bytes([transmit]))
        self.h.write(0x20005678, struct.pack("<III", 0x3000A0C8, 0x01810000 | self.jumper << 4, transmit << 30))
        self.h.call(0x0800C170)
        rgb = self.h.rgb().astype(int) @ [1, 0x100, 0x10000]
        seen = []
        for place in (TOP, BELOW):
            grey = lambda c: all(abs((c >> s & 255) - 0x60) < 9 for s in (0, 8, 16))             # the zero in front
            colour, = {c for c in np.unique(rgb[place]).tolist() if c and not grey(c)}
            seen.append(min((WHITE, AMBER, RED), key=lambda c: sum(abs((c >> s & 255) - (int(colour) >> s & 255)) for s in (0, 8, 16))))
        return tuple(seen)


def test_the_digits_say_so():
    r = Radio()
    assert r.look() == (WHITE, WHITE)
    for hz, mode, colour in ((7_010_000, CW, AMBER), (7_026_000, CW, WHITE), (7_150_000, LSB, AMBER), (7_200_000, LSB, WHITE), (14_074_000, U_D, WHITE),
                             (14_074_000, USB, AMBER), (14_346_000, USB, WHITE), (14_348_000, USB, AMBER)):
        r.tune(hz, mode)
        assert r.look() == (colour, WHITE), (hz, mode)
    assert r.look(True) == (RED, WHITE) and r.look() == (AMBER, WHITE)
    r.h.write(MORE, bytes([EXTRA << 2]))
    r.tune(7_010_000, CW)
    assert r.look() == (WHITE, WHITE) and r.look(True) == (WHITE, WHITE)


def test_it_follows_at_once_and_draws_only_when_something_changes():
    r = Radio()
    r.look(), r.drawn.clear()
    for _ in range(5):
        r.look()
    assert not r.drawn
    r.h.write(SETTINGS + 9, bytes([USB]))                        # the mode alone does not redraw the frequency in stock
    assert r.look() == (AMBER, WHITE) and len(r.drawn) == 2
    r.h.write(MORE, bytes([OFF]))
    assert r.look() == (WHITE, WHITE) and len(r.drawn) == 4
    r.look()
    assert len(r.drawn) == 4


def test_split_and_xit_count():
    r = Radio()
    r.tune(7_010_000, CW, vfo=1)
    assert r.look() == (WHITE, WHITE)
    r.h.write(FLAGS, r.h.word(FLAGS) | SPLIT)
    assert r.look() == (WHITE, AMBER)
    r.tune(7_030_000, CW, vfo=1), r.tune(7_010_000, CW, vfo=0)   # only listening there
    assert r.look() == (WHITE, WHITE)
    r.h.write(FLAGS, r.h.word(FLAGS) & ~SPLIT)
    assert r.look() == (AMBER, WHITE)
    r.tune(7_025_200, CW)
    xit = lambda hz: r.h.write(SETTINGS + 0x54, struct.pack("<hh", 0, 2 * hz))
    assert r.look() == (WHITE, WHITE)
    xit(-300)
    assert r.look() == (AMBER, WHITE)
    r.tune(7_024_900, CW)
    assert r.look() == (AMBER, WHITE)
    xit(300)
    assert r.look() == (WHITE, WHITE)
    r.h.write(SETTINGS + 0x54, struct.pack("<hh", -300, -1))     # RIT does not move the transmitter
    assert r.look() == (AMBER, WHITE)


def test_with_split_the_transmitted_frequency_is_red_where_stock_shows_it():
    r = Radio()
    r.h.write(FLAGS, r.h.word(FLAGS) | SPLIT)
    r.tune(7_010_000, CW, vfo=1)
    r.look()
    r.h.write(0x200071D0, b"\1"), r.h.write(REDRAW, 0x2F)        # stock swaps them while transmitting
    assert r.look(True) == (RED, WHITE)
    r.h.write(0x200071D0, b"\0"), r.h.write(REDRAW, 0x2F)
    assert r.look() == (WHITE, AMBER)


def test_where_the_radio_does_not_transmit_anyway_it_stays_white():
    """Broadcast listening. Stock's own table of bands decides, unless a jumper in the main unit lets it transmit everywhere."""
    r = Radio()
    for hz, mode in ((9_500_000, AM), (6_000_000, AM), (15_000_000, USB)):
        r.tune(hz, mode)
        r.jumper = 0
        assert r.look() == (WHITE, WHITE) and not r.h.call(0x0800DD94, hz)
        r.jumper = 1
        assert r.look() == (AMBER, WHITE) and r.h.call(0x0800DD94, hz)
    r.jumper = 0
    r.tune(7_010_000, CW)
    assert r.look() == (AMBER, WHITE) and r.h.call(0x0800DD94, 7_010_000)


def test_off_is_what_a_radio_has_and_stock_to_the_pixel():
    for hz, mode in ((7_010_000, CW), (14_100_000, USB), (3_900_000, U_D)):
        for split in (0, SPLIT):
            pictures = []
            for h in (Head(*HEAD), Head("head")):
                h.write(SETTINGS + 4, struct.pack("<I", hz)), h.write(SETTINGS + 9, bytes([mode]))
                h.write(FLAGS, h.word(FLAGS) & ~SPLIT | split), h.write(REDRAW, 7)
                h.spectrum(np.full(160, 3))
                pictures.append(h.lcd[12:52, 23:97].copy())
            zero = pictures[0] == 0x630C                         # grey, the one in front
            assert zero.any() == (hz < 10_000_000) and set(np.unique(pictures[1][zero]).tolist()) <= {0xFFFF}
            assert (pictures[0] == pictures[1])[~zero].all() and pictures[0].any()
    for junk in (5, 6, 7):                                       # licenses that do not exist
        r = Radio(junk)
        r.tune(7_010_000, CW)
        assert r.look() == (WHITE, WHITE)


# ---- where the segments end ----

BOUNDARY, DECODER = 0x421F, 0x100000                             # #ff4040 as the screen has it
SCOPE, WATERFALL = slice(76, 112), slice(113, 128)


class Scope(Radio):
    def __init__(self, license=GENERAL, code=0, **kw):
        super().__init__(license, **kw)
        self.h.write(SETTINGS + 0x58, bytes([code]))

    def frame(self, n=1, transmit=False):
        for _ in range(n):
            self.h.spectrum([0] * 160, transmit)

    def dashed(self, rows=SCOPE):
        """The columns with a dashed line: three rows on, two off. In the waterfall it moves down by a row each time."""
        red = self.h.lcd[rows] == BOUNDARY
        seen = [x for x in range(160) if red[:, x].any()]
        for x in seen:
            wrong = min(int((red[:, x] != ((np.arange(len(red)) + shift) % 5 < 3)).sum()) for shift in range(5 if rows != SCOPE else 1))
            assert wrong <= (0 if rows != SCOPE else 16), x      # in the scope the other lines, the labels and the trace are on top
        return seen


def expected(edges, dial, mode, code, pitch=700):
    offset = {CW: pitch, CWR: -pitch, AM: -100, NFM: -100}.get(mode, 0)
    return sorted({x for x in (column(e - dial, code, offset) for e in edges) if 0 <= x < 160})


@pytest.mark.parametrize("license", [TECHNICIAN, GENERAL, ADVANCED, EXTRA])
def test_dashed_lines_where_the_segments_of_the_chart_end(license):
    rng, r, some = random.Random(license), Scope(license), 0
    every = sorted({e * 1000 for (who, _), s in CHART.items() if who == license for pair in s for e in pair})
    for n in range(130):
        mode, code = rng.randrange(8), rng.choice([0, 0, 43, 46, 51, 55])
        hz = rng.choice(every) + rng.randrange(-SPANS[code] // 2, SPANS[code] // 2)
        chart = [] if license == TECHNICIAN and mode in (AM, NFM) else CHART[license, KIND[mode]]
        r.h.write(SETTINGS + 0x58, bytes([code]))
        r.tune(hz, mode), r.frame()
        want = expected([e * 1000 for pair in chart for e in pair], hz, mode, code)
        amber = set(np.flatnonzero(np.count_nonzero(r.h.lcd[SCOPE] == 0x05FF, axis=0) > 8))
        assert set(want) - amber == set(r.dashed()), (mode, hz, code)
        some += len(want)
    assert some > 25


def test_dashed_lines_on_60_m():
    r = Scope(EXTRA)
    middles = (5_332_000, 5_348_000, 5_373_000, 5_405_000)
    for mode, half in ((USB, 1400), (U_D, 1400), (CW, 125), (LSB, 0), (AM, None), (NFM, None)):
        for dial in (5_340_000, 5_358_500, 5_390_000):
            edges = [] if half is None else [5_351_500, 5_366_500, *(m + by for m in middles for by in (-half, half) if half)]
            r.tune(dial, mode), r.frame()
            amber = set(np.flatnonzero(np.count_nonzero(r.h.lcd[SCOPE] == 0x05FF, axis=0) > 8))
            assert set(expected(edges, dial, mode, 0)) - amber == set(r.dashed()), (mode, dial)
    r = Scope(TECHNICIAN)
    r.tune(5_358_500, CW), r.frame()
    assert r.dashed() == []


@pytest.mark.parametrize("decoder", [0, DECODER])
def test_the_waterfall_has_them_too_and_old_rows_keep_theirs(decoder):
    r = Scope(code=48)
    r.h.write(FLAGS, r.h.word(FLAGS) & ~DECODER | decoder)
    rows, count = (slice(107, 118), 11) if decoder else (WATERFALL, 15)
    r.tune(14_026_000, CW), r.frame(20)
    first, = expected([14_025_000], 14_026_000, CW, 48)
    assert r.dashed(rows) == [first]
    for n in range(4):
        before = r.h.lcd[rows] == BOUNDARY
        r.frame()
        assert ((r.h.lcd[rows] == BOUNDARY)[1:] == before[:-1]).all()      # it moves down with the rest
    r.tune(14_024_000, CW), r.frame(5)
    second, = expected([14_025_000], 14_024_000, CW, 48)
    red = r.h.lcd[rows] == BOUNDARY
    assert red[:5, second].sum() == 3 and not red[5:, second].any() and not red[:5, first].any() and red[5:count, first].sum() >= 3
    r.frame(15)
    assert r.dashed(rows) == [second]


def test_split_and_transmitting():
    """The lines are for the mode and the segments of the VFO that transmits, on the picture of the one that receives."""
    r = Scope(code=46)
    r.tune(14_222_000, CW), r.tune(14_230_000, USB, vfo=1)
    r.frame()
    assert r.dashed() == expected([14_225_000], 14_222_000, CW, 46)
    r.tune(14_148_000, CW), r.tune(14_230_000, USB, vfo=1), r.frame()
    assert r.dashed() == expected([14_150_000], 14_148_000, CW, 46)
    r.h.write(FLAGS, r.h.word(FLAGS) | SPLIT), r.frame()
    assert r.dashed() == []                                      # nothing ends there for a voice of a General
    r.tune(14_222_000, CW), r.tune(14_227_000, USB, vfo=1), r.frame()
    assert r.dashed() == expected([14_225_000], 14_222_000, CW, 46)
    r.frame(transmit=True)
    assert r.dashed() == expected([14_225_000], 14_227_000, CW, 46)


def test_without_a_license_there_are_none():
    for license in (OFF, 5, 6, 7):
        r = Scope(license)
        for hz, mode in ((14_026_000, CW), (5_358_500, USB)):
            r.tune(hz, mode), r.frame(20)
            assert not (r.h.lcd == BOUNDARY).any()
