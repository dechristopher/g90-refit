"""The frequency turns amber where a license may not transmit. The charts here are written out by license, as printed ones are; the firmware has two
tables for each country, the bands of each license and what is sent where in them, and looks a signal up in both."""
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
    abroad(h, USA)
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
    abroad(h, USA)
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


# ---- other countries ----

COUNTRY, LICENSED_IN = 0x20008880 + 86, 0x20008880 + 87
COUNTRIES = USA, CANADA, UK, GERMANY, AUSTRALIA, NEW_ZEALAND, JAPAN, REGION_1, REGION_2, REGION_3 = range(10)
UPPER = [(18068, 18168), (21000, 21450), (24890, 24990), (28000, 29700)]
HF_1 = [(1810, 2000), (3500, 3800), (7000, 7200), (10100, 10150), (14000, 14350), *UPPER]
HF_2 = [(1800, 2000), (3500, 4000), (7000, 7300), (10100, 10150), (14000, 14350), *UPPER]
HF_3 = [(1800, 2000), (3500, 3900), (7000, 7200), (10100, 10150), (14000, 14350), *UPPER]
M60 = [(5351.5, 5366.5)]
OFCOM = [(5258.5, 5264), (5276, 5284), (5288.5, 5292), (5298, 5307), (5313, 5323), (5333, 5338), (5354, 5358), (5362, 5374.5), (5378, 5382), (5395, 5401.5),
         (5403.5, 5406.5)]
JAPAN_80 = [(3500, 3580), (3599, 3612), (3662, 3687), (3702, 3716), (3745, 3770), (3791, 3805)]
JAPAN_LOW, JAPAN_15 = [(1800, 1875), (1907.5, 1912.5), *JAPAN_80, (7000, 7200)], [(21000, 21450), (24890, 24990), (28000, 29700)]
LAW = {CANADA: {"Basic": [], "Honours": HF_2, "Advanced": HF_2},
       UK: {"Foundation": HF_1, "Intermed.": HF_1, "Full": HF_1 + OFCOM},
       GERMANY: {"Class N": [(28000, 29700)], "Class E": [(1810, 2000), (3500, 3800), (21000, 21450), (28000, 29700)], "Class A": HF_1 + M60},
       AUSTRALIA: {"Foundation": [(3500, 3700), (7000, 7300), (21000, 21450), (28000, 29700)],
                   "Standard": [(3500, 3700), (7000, 7300), (14000, 14350), (21000, 21450), (28000, 29700)],
                   "Advanced": [(1800, 1875), (3500, 3700), (3776, 3800), (7000, 7300), (10100, 10150), (14000, 14350), *UPPER]},
       NEW_ZEALAND: {"New": [(1800, 1950), (3500, 3900), (28000, 29700)],
                     "General": [(1800, 1950), (3500, 3900), *M60, (7000, 7300), (10100, 10150), (14000, 14350), *UPPER]},
       JAPAN: {"4th class": JAPAN_LOW + JAPAN_15, "3rd class": [*JAPAN_LOW, (18068, 18168), *JAPAN_15],
               "1st or 2nd": [*JAPAN_LOW, (10100, 10150), (14000, 14350), (18068, 18168), *JAPAN_15]},
       REGION_1: {"Full": HF_1 + M60}, REGION_2: {"Full": HF_2 + M60}, REGION_3: {"Full": HF_3 + M60}}
# where it begins in each band, up to its end; of AM and FM that have places of their own the ends, too
BEGINS = {1: {"data": (1838, 3570, 7040, 10130, 14070, 18095, 21070, 24915, 28070), "SSB": (1840, 3600, 7050, None, 14101, 18111, 21151, 24931, 28225)},
          2: {"data": (1839, 3570, 7040, 10130, 14070, 18095, 21070, 24915, 28070), "SSB": (1840, 3600, 7050, None, 14101, 18111, 21151, 24931, 28225)},
          3: {"data": (1830, 3535, 7030, 10130, 14070, 18095, 21070, 24915, 28070), "SSB": (1840, 3535, 7030, None, 14100, 18110, 21150, 24930, 28225)},
          4: {"data": (1830, 3530, 7030, 10120, 14070, 18080, 21070, 24900, 28070), "SSB": (1845, 3530, 7030, None, 14100, 18110, 21150, 24930, 28200)}}
ENDS = 2000, 4000, 7300, 10150, 14350, 18168, 21450, 24990, 29700
AM_2 = [(1850, 2000), (3600, 3625), (3875, 3900), (7100, 7300), (14285, 14300), (21380, 21450), (29000, 29300)]
FM_IN = {1: [(29000, 29700)], 2: [(29000, 29300), (29520, 29700)], 3: [(29100, 29300), (29510, 29700)], 4: [(29000, 29300), (29510, 29700)]}
PLAN = {CANADA: 2, UK: 1, GERMANY: 1, AUSTRALIA: 3, NEW_ZEALAND: 3, JAPAN: 4, REGION_1: 1, REGION_2: 2, REGION_3: 3}
KINDS = {LSB: "SSB", USB: "SSB", L_D: "data", U_D: "data", CW: "CW", CWR: "CW", AM: "AM", NFM: "FM"}


def planned(plan, kind):
    if kind == "FM":
        return FM_IN[plan]
    if kind == "AM" and plan == 2:
        return AM_2
    out = [(a, b) for a, b in zip(BEGINS[plan]["data" if kind == "data" else "SSB"], ENDS) if a]
    if plan == 4:                                                # on 160 m Japan has data up to 1912.5, and voices up to 1875
        out[0] = out[0][0], 1912.5 if kind == "data" else 1875
    return out + [(1800, 1810)] * (plan == 2 and kind == "data")


def fits(country, name, mode, hz):
    kind, (low, high) = KINDS[mode], (hz + d for d in SIGNAL[mode])
    within = lambda segments: any(a * 1000 <= low and high <= b * 1000 for a, b in segments)
    if not within(LAW[country][name]) or (country, name, kind) == (JAPAN, "4th class", "CW"):
        return False
    if 5_250_000 < hz < 5_450_000:
        return kind in ("CW", "data", "SSB") or kind == "AM" and country == UK
    return kind == "CW" or within(planned(PLAN[country], kind))


def abroad(h, country, license=0):
    h.write(COUNTRY, bytes([0x80 | country, 0x80 | country])), h.write(MORE, bytes([license << 2]))


@pytest.mark.parametrize("country", LAW)
def test_the_segments_of_other_countries(country):
    h, rng = Head(*HEAD), random.Random(country)
    abroad(h, country)
    assert h.call("licenses") == len(LAW[country])
    plan = PLAN[country]
    edges = {round(e * 1000) for s in LAW[country].values() for pair in s for e in pair}
    edges |= {round(e * 1000) for kind in ("data", "SSB", "AM", "FM") for pair in planned(plan, kind) for e in pair}
    for n, name in enumerate(LAW[country], 1):
        some = 0
        for mode in range(8):
            near = [e - d + by for e in edges for d in SIGNAL[mode] for by in (-1, 0, 1)]
            for hz in near + [rng.choice([*edges]) + rng.randrange(-9000, 9000) for _ in range(60)] + [rng.randrange(500_000, 30_000_000) for _ in range(20)]:
                if country == CANADA and 5_250_000 < hz < 5_450_000:
                    continue
                want = fits(country, name, mode, hz)
                assert h.call("licensed", n, mode, hz) == want, (name, mode, hz)
                some += want
        assert bool(some) == bool(LAW[country][name])


def test_60_m_in_canada_is_as_in_the_usa():
    h = Head(*HEAD)
    for mode in range(8):
        for hz in (5_330_500, 5_332_000, 5_346_500, 5_351_500, 5_358_500, 5_360_000, 5_371_500, 5_405_000, 5_410_000):
            abroad(h, USA)
            want = h.call("licensed", EXTRA, mode, hz)
            abroad(h, CANADA)
            assert [h.call("licensed", n, mode, hz) for n in (1, 2, 3)] == [0, want, want]


@pytest.mark.parametrize("country,license,mode,dial,ends", [
    (GERMANY, 2, CW, 3_798_000, [3_800_000]), (GERMANY, 2, USB, 21_150_000, [21_151_000]), (UK, 3, USB, 5_300_000, [5_292_000, 5_298_000, 5_307_000]),
    (GERMANY, 1, CW, 5_353_000, []), (GERMANY, 3, CW, 5_353_000, [5_351_500]), (UK, 3, CW, 5_262_000, [5_258_500, 5_264_000]),
    (AUSTRALIA, 3, CW, 3_702_000, [3_700_000]), (JAPAN, 3, LSB, 3_600_000, [3_599_000, 3_612_000]), (JAPAN, 1, CW, 7_031_000, []),
    (REGION_1, 1, LSB, 7_051_000, [7_050_000]), (REGION_2, 1, AM, 14_290_000, [14_285_000, 14_300_000])])
def test_dashed_lines_abroad(country, license, mode, dial, ends):
    r = Scope(code=46)                                           # 12.8 kHz
    abroad(r.h, country, license)
    r.tune(dial, mode), r.frame()
    amber = set(np.flatnonzero(np.count_nonzero(r.h.lcd[SCOPE] == 0x05FF, axis=0) > 8))
    assert set(expected(ends, dial, mode, 46)) - amber == set(r.dashed())


def test_a_license_belongs_to_its_country():
    """Whoever looks through the countries comes back to the license of before, and none of another country counts."""
    from test_menu import CLOSE, desk, dial, go, knob, line, marked
    d = desk()
    d.h.write(COUNTRY, bytes([0x80 | USA, 0]))
    assert marked(d.system(go("Country"), CLOSE)[0]) == ("Country", "USA")
    d.system(go("License"), knob(2), CLOSE)
    seen = [marked(p) for p in d.system(go("Country"), knob(2), dial(1), dial(-1), knob(-2), dial(1), CLOSE)]
    assert seen[1:3] == [("Country", "UK"), ("License", "Off")] and seen[4:] == [("Country", "USA"), ("License", "General")]
    d.system(go("Country"), knob(3), CLOSE)
    values = [marked(p)[1] for p in d.system(go("License"), knob(1), knob(1), knob(1), knob(1), CLOSE)]
    assert values == ["Off", "Class N", "Class E", "Class A", "Off"]
    assert marked(d.system(go("License"), knob(-1), CLOSE)[1])[1] == "Class A"              # to the left of Off is the last one


@pytest.mark.parametrize("saved,region,want", [((0, 0), 4, "USA"), ((255, 255), 3, "IARU Reg. 1"), ((0, 0), 1, "Japan"), ((255, 0), 0, "IARU Reg. 3"),
                                               ((0, 0), 77, "USA"), ((17, 30), 5, "USA"), ((0x80 | 99, 0), 4, "USA"), ((0x82, 0), 1, "UK")])
def test_what_it_begins_with(saved, region, want):
    """Where stock says that the radio was sold. In the memory can be anything that an older firmware had there, such as favorites."""
    from test_menu import CLOSE, desk, go, marked
    d = desk()
    d.h.write(0x0803E804, struct.pack("<I", region)), d.h.write(COUNTRY, bytes(saved))
    assert marked(d.system(go("Country"), CLOSE)[0])[1] == want


def test_the_license_of_before_is_for_the_usa():
    r = Radio(GENERAL)
    for junk in (0, 0), (255, 255), (12, 91):
        r.h.write(COUNTRY, bytes(junk)), r.h.write(0x20007FDC, struct.pack("<I", 3))
        r.tune(7_010_000, CW)
        assert r.look() == (AMBER, WHITE) and r.h.call("is_set_up")


# ---- the first start ----

def first(d, *acts):
    """The main loop as main() calls it, until it is the main screen again."""
    d.todo, d.seen, d.polls, d.next = None, [], 0, []
    begun = []

    def opened(*_):
        begun.append(1)
        d.todo = [0]
        for act in acts:
            d.todo += [act, 0, "look"] if isinstance(act, int) else [act, "look"]

    at = d.h.syms["first_start"] & ~1
    hooks = [d.h.u.hook_add(UC_HOOK_CODE, d._poll, begin=0x08012EA4, end=0x08012EA4)]
    if not d.h.call("is_set_up"):
        hooks.append(d.h.u.hook_add(UC_HOOK_CODE, opened, begin=at, end=at))
    d.h.call("main_loop_once")
    for hook in hooks:
        d.h.u.hook_del(hook)
    seen = d.seen
    del d.seen                                                   # so that Desk.menu() puts its own hooks there
    return seen, bool(begun)


@pytest.mark.parametrize("answers,country,license", [
    ((("dial", 3), 0x12, ("dial", 2), 0x12), "Germany", "Class E"), ((0x12, 0x12), "USA", "Off"), ((0x24,), "USA", "Off"),
    ((("filter", 6), 0x12, 0x24), "Japan", "Off")])
def test_the_first_start_asks_once(answers, country, license):
    from screen import SMALL, text
    from test_menu import CLOSE, desk, go, marked
    from test_power_loss import entries
    d = desk()
    d.h.write(COUNTRY, b"\0\0"), d.h.write(0x20008864, bytes(2)), d.h.write(0x20005678 + 4, struct.pack("<I", 0x11530000))
    d.h.write(MORE, bytes(1)), d.h.write(0x20007FDC, struct.pack("<I", 4))
    d.h.call("keep_ours")
    drawn = []
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: drawn.append(d.h.lcd.any()), begin=0x0800BCC0, end=0x0800BCC0)
    seen, begun = first(d, *answers)
    assert begun and d.todo == ["look"] and drawn[-1:] == [False]                           # the last key has closed it: the main screen, on black
    if len(seen) > 1:
        words = [text(seen[0], 2, y, 26, SMALL)[0].strip() for y in (92, 101)]
        assert text(seen[0], 3, 0, 7)[0] == "Country" and words == ["Marks where you may send.", "EXIT: not now"]
    assert d.h.call("is_set_up") and entries(d.h)[-1][1][21] >> 16 & 0x80                   # saved at once
    assert first(d) == ([], False)                               # the next pass of the main loop
    assert [marked(p)[1] for name in ("Country", "License") for p in d.system(go(name), CLOSE)] == [country, license]


def test_there_is_room_for_more_countries():
    """With 13 the list goes on to the right, and does not cover the words below it."""
    from screen import SMALL, text
    from test_menu import desk
    d, name = desk(), 0x0803C801
    d.h.write(COUNTRY, b"\0\0"), d.h.write(0x20008864, bytes(2)), d.h.write(0x20005678 + 4, struct.pack("<I", 0x11530000)), d.h.write(MORE, bytes(1))
    d.h.write(0x20007FDC, struct.pack("<I", 4))
    d.h.write(name - 1, bytes.fromhex("00487047") + struct.pack("<I", name + 7) + b"Land\0")         # ldr r0, [pc]; bx lr: all have this name
    d.h.write(d.h.syms["country"] + 2, struct.pack("<h", 12)), d.h.write(d.h.syms["country"] + 12, struct.pack("<I", name))
    seen, _ = first(d, ("dial", 4), ("dial", 8), 0x24)
    for picture, bar in ((seen[0], range(0, 106)), (seen[1], range(53, 160))):
        assert [text(picture, 2, y, 26, SMALL)[0].strip() for y in (92, 101)] == ["Marks where you may send.", "EXIT: not now"]
        assert [text(picture, 2, 22 + 13 * row, 4, SMALL)[0] for row in range(5)] == ["Land"] * 5
        assert [x for x in range(160) if picture[15, x] == 0xFFFF] == [*bar]
    assert [text(seen[1], 83, 22 + 13 * row, 4, SMALL)[0].strip() for row in range(5)] == ["Land"] * 3 + [""] * 2


def test_it_waits_for_the_main_unit_and_for_the_light():
    from test_menu import desk
    for rising, heard in (100, True), (0, False), (0xFFF0, False):
        d = desk()
        d.h.write(COUNTRY, b"\0\0"), d.h.write(MORE, bytes(1))
        d.h.write(0x20008864, struct.pack("<H", rising)), d.h.write(0x20005678 + 4, struct.pack("<I", 0x11530000 * heard))
        asked = []
        at = d.h.syms["first_start"] & ~1
        d.h.u.hook_add(UC_HOOK_CODE, lambda *_: asked.append(1), begin=at, end=at)
        d.h.call("main_loop_once")
        assert not asked
