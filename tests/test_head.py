import random
import struct
from fractions import Fraction

import numpy as np
import pytest
from emu import (ROOT, UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_R3, UC_ARM_REG_SP as SP, UC_HOOK_CODE, Head, Machine,
                 build, g90fw)
import test_zoom_main as main
from test_zoom_main import SPANS, TABLE, column, middle

SETTINGS, ZOOM, SIMPLE = 0x200057EC, 0x200057EC + 0x58, 0x200057EC + 0x5C
SSB, DIGITAL, CW, AM, NFM = range(5)
MODES = {SSB: 2, DIGITAL: 3, CW: 4, NFM: 6, AM: 7}               # one mode byte per filter class
STOCK_WIDTH = {SSB: 2700, DIGITAL: 3000, CW: 500, NFM: 9000, AM: 6000}
POPUP, SPRINTF, FILTER_KNOB, SPAN_KNOB = 0x08009A54, 0x0801BAEC, 0x0800ABA8, 0x0800AD94


def head(*patches, simple=0, mode=4, pitch=700, vfo=0):
    m = Machine(*(patches or ("head",)))
    f = bytearray(0x60)
    f[0x36], f[9 + 16 * vfo] = vfo, mode
    struct.pack_into("<I", f, 0x50, pitch << 4)
    struct.pack_into("<I", f, 0x5C, simple)
    m.write(SETTINGS, bytes(f))
    m.call(0x08008D14)                                           # stock filter defaults
    return m


def windows(m, cls):
    return struct.unpack("<7i", m.read(m.word(0x20000014 + 4 * cls), 28))


def edges(m, cls):
    f = windows(m, cls)
    assert f[3:5] == f[5:7]
    return f[3:5]


def label(m, selected):
    m.call("icon_label", 0x2000B000, 0x080201FC if selected else 0x080201F8, 1234)
    return m.text(0x2000B000)


# ---- zoom ----

@pytest.mark.parametrize("vfo", [0, 1])
@pytest.mark.parametrize("patches", [("zoom-head",), ("zoom-head", "filter-head")])
def test_span_knob(patches, vfo):
    m, seen = head(*patches, vfo=vfo), []

    def popup(ctx, title, fmt, value):
        third = struct.unpack("<I", m.read(m.u.reg_read(SP), 4))[0]
        seen.append((m.text(title), m.text(fmt).replace("%d", "{}").format(value, third)))

    m.stub(POPUP, POPUP, popup)
    before = m.read(SETTINGS, 0x60)
    m.call(0x0800B34C, 0)                                        # the stock SCALE/AVE handler: first press only shows it
    assert (m.word(ZOOM), seen.pop()) == (0, ("SPAN", "48 kHz"))
    shown = []
    for code in range(41, 58):
        assert m.call(0x0800B34C, 1) == 0
        assert m.word(ZOOM) == min(code, 55)
        shown.append(seen.pop())
    assert shown == [("SPAN", f"{hz / 1000:g} kHz") for hz in TABLE[1:] + TABLE[-1:] * 2]
    m.call(SPAN_KNOB, -100)
    assert m.word(ZOOM) == 0
    assert m.read(SETTINGS, 0x60) == before                      # nothing else was touched
    m.write(ZOOM, 0xFFFFFFFF)                                    # the upper bytes are for something else: MORE in menu.h
    m.call(SPAN_KNOB, 1)
    assert m.word(ZOOM) == 0xFFFFFF29 - (1 << 32)
    for old in (1, 26, 39, 40):                                  # a span of a version before V1.107 is stock's now
        m.write(ZOOM, bytes([old]))
        m.call(SPAN_KNOB, 0)
        assert seen.pop() == ("SPAN", "48 kHz")
        m.call(SPAN_KNOB, 1)
        assert m.read(ZOOM, 1)[0] == 41 and seen.pop() == ("SPAN", "40 kHz")


def painted_band(m, mode, pitch, low, high, transmit=0):
    """Run the real painter with the graphics library stubbed; returns the x range of the passband rectangle."""
    rects = []
    m.write(0x200058C0, struct.pack("<IBBBBIIiiiiiiii", 1, 1, transmit, 0, mode, 0, 0, pitch, 0, 0, 0, 0, high, low, 0) + bytes(20))
    m.stub(0x08014000, 0x080161EA, lambda *_: 0)
    m.stub(0x080161EC, 0x080161EC, lambda x0, y0, x1, y1: rects.append((x0, x1)))
    m.stub(0x080161EE, 0x0801E000, lambda *_: 0)
    m.call(m.syms.get("paint", 0x0800955C), 0x200058C0)
    assert (m.word(0x200058E4), m.word(0x200058E8), m.word(0x200058D0)) == (high, low, pitch) and m.read(0x200058C7, 1)[0] == mode
    signed = [tuple(v - (1 << 32) if v >> 31 else v for v in r) for r in rects]
    return signed[0] if signed else None


@pytest.mark.parametrize("mode,pitch,low,high", [(2, 700, 300, 3000), (0, 700, 300, 3000), (4, 700, 450, 950), (5, 700, 450, 950),
                                                 (4, 1000, 900, 1100), (6, 700, -4500, 9000)])
def test_passband_is_drawn_to_scale(mode, pitch, low, high):
    stock = painted_band(head(), mode, pitch, low, high)
    assert stock is not None
    for code, span in SPANS.items():
        m = head("zoom-head")
        m.write(ZOOM, code)
        got = painted_band(m, mode, pitch, low, high)
        if code == 0:
            assert got == stock
            continue
        dial = {4: pitch, 5: -pitch, 6: -100}.get(mode, 0)
        lo, hi = (-high, high) if mode == 6 else (-high, -low) if mode in (0, 5) else (low, high)
        want = [80 + (e - dial) * 160 / span for e in (lo, hi)]
        if all(abs(w - 80) < 0.5 for w in want):                 # stock's painter never draws less than two columns
            assert got == (80, 81)
            continue
        assert all(abs(g - max(0, min(159, w))) <= 0.5 for g, w in zip(got, want)), (span, got, want)
        if mode in (4, 5) and got[0] > 0:
            assert got[0] + got[1] == 160                        # these are as wide on both sides of the dial


@pytest.mark.parametrize("mode", [0, 2, 4, 5, 6, 7])
def test_passband_follows_rit(mode):
    low, high = (-3000, 3000) if mode > 5 else (450, 950)

    def band(code, rit, transmit=0):                             # the stubs only work once per machine
        m = head("zoom-head")
        m.write(ZOOM, code)
        m.write(SETTINGS + 0x54, 0xFFFF0000 | rit & 0xFFFF)      # the high half is what stock leaves there
        return painted_band(m, mode, 700, low, high, transmit)

    for code in (0, 45, 55):                                    # stock draws the AM band a pixel further left
        still = band(code, 0)
        for rit in (-500, -200, 60, 500):
            moved, shift = band(code, rit), rit * 160 / SPANS[code]
            if moved is None:                                    # it is beyond the edge of the screen
                assert code == 55 and not -1 < still[0] + shift < 160 - (still[1] - still[0])
                continue
            for a, b in zip(still, moved):
                if code == 0:
                    assert abs(b - max(0, min(160, a + shift))) <= (2.7 if mode == 7 else 1.7) or a in (0, 160), (rit, still, moved)
                elif 0 < a < 159:                                # in one piece with the receive line
                    assert b == max(0, min(159, a + column(rit, code, 0) - 80)), (code, rit, still, moved)
            assert band(code, rit, transmit=1) == still


def test_a_passband_beyond_the_screen_is_not_drawn():
    for low, high in ((1700, 1800), (-500, -400)):               # with a pitch of 700, 800 Hz to either side are on the screen
        m = head("zoom-head")
        m.write(ZOOM, 55)
        assert painted_band(m, 4, 700, low, high) is None
    m = head("zoom-head")
    m.write(ZOOM, 55)
    assert painted_band(m, 4, 700, 1450, 1800) == (155, 159)


# ---- the grid ----

GRID, IN_THE_PASSBAND, AMBER = 0x4208, 0x7384, 0x05FF


def upright(h):
    """The columns of the grid's upright lines, and of the amber one, from a row without anything else."""
    h.lcd[:] = 0
    h.spectrum([0] * 160)
    return [x for x in range(160) if h.lcd[76 + 20, x] in (GRID, IN_THE_PASSBAND, AMBER)]


@pytest.mark.parametrize("mode", range(8))
def test_the_grid_is_in_round_numbers(mode):
    """A line every 200 Hz, 500 Hz, 1, 2 or 5 kHz, a whole number of pixels apart, and one where the dial is."""
    every = {}
    for code, span in list(SPANS.items())[1:]:
        h = Head("zoom-head", mode=mode)
        h.write(ZOOM, code)
        lines = upright(h)
        apart, = {b - a for a, b in zip(lines, lines[1:])}
        assert 80 in lines and 0 < lines[0] <= apart and lines[-1] + apart >= 160 and 16 <= apart <= 32
        every[span] = apart * span / 160
        h.write(SETTINGS + 0x54, 0xFFFF0000 | -130 & 0xFFFF)     # RIT: the grid stays
        assert set(upright(h)) == set(lines)
    assert set(every.values()) == {200, 500, 1000, 2000, 5000}
    assert list(every.values()) == sorted(every.values(), reverse=True)


@pytest.mark.parametrize("mode", range(8))
def test_the_grid_of_48_khz_is_stocks(mode):
    stock, ours, old = Head("head", mode=mode), Head("zoom-head", mode=mode), Head("zoom-head", mode=mode)
    old.write(ZOOM, 26)                                          # 4.6 kHz up to V1.106
    amber = int(80 + main.dial(mode) / 300)
    for h in (stock, ours, old):
        upright(h)
    assert (ours.lcd == old.lcd).all() and set(np.argwhere(ours.lcd != stock.lcd)[:, 1]) == {amber}


@pytest.mark.parametrize("code", list(SPANS)[1:])
def test_what_is_drawn_moves_evenly(code):
    """A frequency that goes up by one pixel's worth goes one column to the right, wherever it is, and a smaller step never skips one."""
    h, span = Head("zoom-head"), SPANS[code]
    h.write(ZOOM, code)
    at = lambda hz: (h.call("column", hz) + 2**31) % 2**32 - 2**31
    steps, pixels = Fraction(span, 160).as_integer_ratio()       # Hz, columns: the least that is a whole number of both
    for hz in range(-span, span, 137 if span < 5000 else 1171):
        assert at(hz) == column(hz, code, 700) and at(hz + steps) == at(hz) + pixels
    places = [at(10 * n) for n in range(-60, 60)]
    assert {b - a for a, b in zip(places, places[1:])} <= {0, 1}
    for hz in (0, 10, 50, 100, 250, 1500):
        right, left = ((h.call("pixels", x) + 2**31) % 2**32 - 2**31 for x in (hz, -hz))
        assert right == -left == int(hz * 160 / span + 0.5)


@pytest.mark.parametrize("mode", [2, 4, 5, 6])
def test_a_station_so_many_lines_away_is_on_its_line(mode):
    """Both units: the peak of the main unit's picture, in the column where the head has a line."""
    for code in list(SPANS)[1::3]:
        h = Head("zoom-head", mode=mode)
        h.write(ZOOM, code)
        lines = upright(h)
        for x in (lines[1], 80, lines[-2]):
            hz = (x - 80) * SPANS[code] / 160
            assert main.show(main.setup(code, mode), [main.tone(main.dial(mode) + hz)]).argmax() == x


@pytest.mark.parametrize("code", [0, 45, 50, 53])
@pytest.mark.parametrize("mode", [2, 4, 5, 6])
def test_what_you_hear_is_what_the_passband_shows(mode, code):
    """Both units together: a signal in the middle of the real passband is drawn in the middle of the painted one."""
    low, high = {2: (300, 2700), 6: (-1000, 1000)}.get(mode, (600, 800))
    heard = (low + high) / 2 * (-1 if mode == 5 else 1)          # from the receiver's centre, wherever RIT put it
    for rit in (-500, 0, 350):
        m = head("zoom-head", "filter-head")
        m.write(ZOOM, code)
        m.write(SETTINGS + 0x54, rit & 0xFFFF)
        a, b = painted_band(m, mode, 700, low, high)
        got = main.show(main.setup(code, mode, rit=rit), [main.tone(heard)]).argmax()
        assert abs(got + 0.5 * (code == 0) - (a + b) / 2) <= (1 if code else 2) or a <= 0 or b >= 159, (rit, a, b, got)


# ---- simple filter ----

def test_stock_mode_is_unchanged():
    """Every knob move gives the same filters and the same label arguments as the stock image."""
    for cls, mode in MODES.items():
        a, b = head(mode=mode), head("filter-head", mode=mode)
        for m in (a, b):
            m.stub(0x08009B30, 0x08009B30, lambda *_: 0)
        for delta in (0, 1, 1, 1, 0, -1, -1, 0, *[1] * 40, 0, *[-1] * 70, 5, -5):
            a.call(FILTER_KNOB, delta), b.call(FILTER_KNOB, delta)
            assert windows(a, cls) == windows(b, cls)
            assert a.read(0x200071A8, 0x18) == b.read(0x200071A8, 0x18)
        for handler in (0x0800B090, 0x0800B0D0):
            a.call(handler, 0), b.call(handler, 0)
            assert windows(a, cls) == windows(b, cls)
    assert (label(b, 0), label(b, 1)) == ("B1234", "> B1234")


def simple(mode, simple=1, **kw):
    m = head("filter-head", simple=simple, mode=mode, **kw)
    m.stub(0x08009B30, 0x08009B30, lambda *_: 0)
    m.call(FILTER_KNOB, 0)                                       # first press only activates the knob
    assert m.read(0x200071A8, 1) == b"\1"
    return m


def test_simple_width_keeps_the_centre():
    m = simple(4)
    widths = []
    for delta in [-1] * 12 + [1] * 40:
        m.call(FILTER_KNOB, delta)
        lo, hi = edges(m, CW)
        assert abs(lo + hi) <= 50                                # within 25 Hz of the centre
        widths.append(hi - lo)
    assert widths[:12] == [450, 400, 350, 300, 250, 200, 150, 100, 50, 50, 50, 50]
    assert widths[12:36] == [*range(100, 1001, 50), 1100, 1200, 1300, 1350, 1350]
    for delta in [-1] * 14:                                     # 1300, 1200, 1100, 1000, 950 .. 500
        m.call(FILTER_KNOB, delta)
    assert edges(m, CW) == (-250, 250)


def test_simple_centre_keeps_the_width():
    m = simple(4)
    for _ in range(6):
        m.call(FILTER_KNOB, -1)                                  # 200 Hz wide
    m.call(FILTER_KNOB, 0)                                       # press: now the knob sets the centre
    assert label(m, 1) == "> C700"
    for n in range(1, 4):
        m.call(FILTER_KNOB, 1)
        assert edges(m, CW) == (-100 + 50 * n, 100 + 50 * n)
    assert (label(m, 1), label(m, 0)) == ("> C850", "W1234")
    for _ in range(60):
        m.call(FILTER_KNOB, -1)
    assert edges(m, CW) == (50 - 700, 250 - 700)                 # stops with its lower edge at 50 Hz audio
    m.call(FILTER_KNOB, 1)
    assert edges(m, CW) == (100 - 700, 300 - 700)                # and comes back at once
    for _ in range(60):
        m.call(FILTER_KNOB, 1)
        assert edges(m, CW)[1] - edges(m, CW)[0] == 200
    assert edges(m, CW) == (500, 700)
    m.call(FILTER_KNOB, 0)
    assert label(m, 1) == "> W1234"


@pytest.mark.parametrize("cls", [SSB, DIGITAL])
def test_simple_ssb(cls):
    m = simple(MODES[cls])
    lo, hi = edges(m, cls)
    for _ in range(9):
        m.call(FILTER_KNOB, -1)
    assert edges(m, cls) == (lo + 450, hi - 450)
    m.call(FILTER_KNOB, 0)
    m.call(FILTER_KNOB, 3)                                       # a fast turn moves several steps
    assert edges(m, cls) == (lo + 600, hi - 300)
    for _ in range(99):
        m.call(FILTER_KNOB, 5)
    assert edges(m, cls)[1] == 4600
    for _ in range(99):
        m.call(FILTER_KNOB, -5)
    assert edges(m, cls)[0] == 50


@pytest.mark.parametrize("cls", [NFM, AM])
def test_simple_am_and_fm_only_change_width(cls):
    m = simple(MODES[cls])
    for delta in (1, 0, 1, -1, -1, 0, -1, 9):
        m.call(FILTER_KNOB, delta)
        lo, hi = edges(m, cls)
        assert lo == -hi and hi - lo <= STOCK_WIDTH[cls]
    assert label(m, 1) == "> W1234"


def test_edges_move_one_at_a_time():
    m = simple(2, 2)
    assert (label(m, 1), label(m, 0)) == ("> L300", "300-3000")
    for delta, low in ((1, 350), (1, 400), (-1, 350), (-3, 200), (-1, 150), (-5, 50), (-1, 50), (2, 150)):
        m.call(FILTER_KNOB, delta)
        assert edges(m, SSB) == (low, 3000) and label(m, 1) == f"> L{low}"
    m.call(FILTER_KNOB, 0)                                       # press: now the high end
    for delta, high in ((-1, 2900), (-1, 2800), (3, 3100), (5, 3600), (5, 4100), (5, 4600), (1, 4600), (-1, 4500)):
        m.call(FILTER_KNOB, delta)
        assert edges(m, SSB) == (150, high) and (label(m, 1), label(m, 0)) == (f"> H{high}", f"150-{high}")
    m.call(FILTER_KNOB, 0)
    assert label(m, 1) == "> L150"


def test_edges_are_shown_as_you_hear_them():
    m = simple(4, 2, pitch=650)
    assert (label(m, 1), label(m, 0)) == ("> L400", "400-900")
    m.call(FILTER_KNOB, 0), m.call(FILTER_KNOB, 1)
    assert edges(m, CW) == (-250, 300) and label(m, 1) == "> H950"
    low, high, _ = sent_edges(m)
    assert (50 + 50 * low, 50 + 50 * high) == (400, 950)         # and that is what the main unit gets


@pytest.mark.parametrize("cls", [SSB, DIGITAL, CW])
@pytest.mark.parametrize("pitch", [300, 550, 700, 1100])
def test_an_edge_only_stops_at_a_limit(cls, pitch):
    """At random: the other one never moves. Steps are 50 Hz, and 100 above 1 kHz if the passband is wider than that, too."""
    m, rng = simple(MODES[cls], 2, pitch=pitch), random.Random(pitch + cls)
    bottom, top = (max(-700, 50 - pitch // 50 * 50), 700) if cls == CW else (50, 4600)
    selected, steps = 0, set()
    for _ in range(150):
        if rng.random() < 0.3:
            m.call(FILTER_KNOB, 0)
            selected ^= 1
        up = rng.random() < 0.5
        for _ in range(rng.choice((1, 3, 30))):
            before = edges(m, cls)
            m.call(FILTER_KNOB, 1 if up else -1)
            after = edges(m, cls)
            limits = (bottom, before[1] - 50) if selected == 0 else (before[0] + 50, top)
            step = after[selected] - before[selected]
            assert after[1 - selected] == before[1 - selected] and limits[0] <= after[selected] <= limits[1] and after[selected] % 50 == 0
            if step == 0:
                assert after[selected] == limits[up]
                continue
            assert (step > 0) == up
            edge, width = max(before[selected], after[selected]), max(b - a for a, b in (before, after))
            assert abs(step) == 50 or (edge > 1000 and width > 1000 and abs(step) == 100 and after[selected] % 100 == 0)
            assert abs(step) == 100 or edge <= 1000 or width <= 1050 or before[selected] % 100 == 50 or after[selected] in limits
            steps.add(abs(step))
    assert steps == ({50} if cls == CW else {50, 100})


@pytest.mark.parametrize("cls", [NFM, AM])
def test_am_and_fm_have_a_width_in_edges_mode(cls):
    a, b = simple(MODES[cls], 2), simple(MODES[cls])
    for delta in (1, 0, 1, -1, -1, 0, -1, 9, -9):
        a.call(FILTER_KNOB, delta), b.call(FILTER_KNOB, delta)
        assert windows(a, cls) == windows(b, cls) and (label(a, 1), label(a, 0)) == ("> W1234", "W1234")


def test_from_simple_to_edges_and_back_keeps_the_passband():
    m = simple(2)
    m.call(FILTER_KNOB, -3), m.call(FILTER_KNOB, 0), m.call(FILTER_KNOB, 4)
    want = edges(m, SSB)
    for n in (2, 1, 2, 1):
        m.write(SIMPLE, bytes([n])), m.call("mode_chosen", 0)
        assert edges(m, SSB) == want


@pytest.mark.parametrize("touched", [0, 1])
def test_a_centre_that_was_pushed_along_counts_until_an_edge_is_set(touched):
    m = simple(4)
    m.call(FILTER_KNOB, 0), m.call(FILTER_KNOB, -5)
    assert edges(m, CW) == (-500, 0)
    m.call(FILTER_KNOB, 0), m.call(FILTER_KNOB, 4), m.call(FILTER_KNOB, 4)
    assert edges(m, CW) == (-650, 250)                           # pushed up by 50 Hz
    if touched:                                                  # "Filter Low" on the other knob
        m.call("filter_step", 1, 2), m.call("filter_step", -1, 2)
    assert edges(m, CW) == (-650, 250)
    m.call(FILTER_KNOB, -4)
    assert edges(m, CW) == ((-550, 150) if touched else (-600, 100))


def test_edges_follow_the_tone():
    m = simple(4, 2)
    m.call(FILTER_KNOB, -2)
    assert edges(m, CW) == (-350, 250) and label(m, 0) == "350-950"
    assert set_tone(m, 600) == 600 and edges(m, CW) == (-350, 250) and label(m, 0) == "250-850"


TONE, SHOW = 0x0800B614, 0x08009A54


def set_tone(m, hz):
    """Turn the stock CW tone setting to hz."""
    m.stub(SHOW, SHOW, lambda *_: 0)
    m.write(0x20006D1E, b"\1")                                   # the popup is on its second page: tone
    while (now := m.word(SETTINGS + 0x50) >> 4 & 0xFFF) != hz:
        m.call(TONE, 1 if hz > now else -1)
        if m.word(SETTINGS + 0x50) >> 4 & 0xFFF == now:
            return now
    return now


def test_a_lower_tone_does_not_freeze_the_filter():
    """Seen on the radio: with the passband low and the tone then lowered, neither width nor centre could be changed."""
    m = simple(4)
    m.call(FILTER_KNOB, 0)
    for _ in range(8):
        m.call(FILTER_KNOB, -1)
    assert edges(m, CW) == (-650, -150)                          # 50 to 550 Hz with a tone of 700
    m.write(SETTINGS + 0x50, 500 << 4)                           # as if something else had set it
    for selected in (1, 0):
        m.write(m.word(0x20000014 + 4 * CW), selected)
        for delta in (1, 1, -1):
            before = edges(m, CW)
            m.call(FILTER_KNOB, delta)
            assert edges(m, CW) != before and edges(m, CW)[0] >= 50 - 500


def test_the_filter_follows_the_tone():
    m = simple(4)
    m.call(FILTER_KNOB, 0)
    for _ in range(8):
        m.call(FILTER_KNOB, -1)
    assert set_tone(m, 500) == 500
    assert edges(m, CW) == (-450, 50)                            # still 50 to 550 Hz
    before = head("filter-head", mode=4)
    set_tone(before, 500)
    assert edges(before, CW) == (-250, 250)                      # stock mode, and filters that fit, stay as they are


def test_cw_tone_range():
    for patches, lowest in ((("head",), 500), (("tone-head",), 300), (("filter-head", "tone-head"), 300)):
        m = head(*patches)
        m.write(SETTINGS + 0x50, 0xABCD0007 | 700 << 4)
        assert set_tone(m, 100) == lowest and set_tone(m, 1200) == 1100 and set_tone(m, 700) == 700
        assert m.word(SETTINGS + 0x50) & 0xFFFFFFFF == 0xABCD0007 | 700 << 4  # the neighbouring settings are untouched
    assert edges(m, CW) == (-250, 250)
    m = simple(4, pitch=300)
    m.call(FILTER_KNOB, 1), m.call(FILTER_KNOB, 1)
    low, high, _ = sent_edges(m)
    assert (50 + 50 * low, 50 + 50 * high) == (50, 650)          # 600 wide: the centre moved up


@pytest.mark.parametrize("cls", [SSB, DIGITAL, CW])
@pytest.mark.parametrize("pitch", [300, 550, 700, 1100])
def test_the_knob_only_stops_at_a_limit(cls, pitch):
    """At random: width always moves unless it is at its limit. Centre does unless an edge of the passband is, and keeps the width."""
    m, rng = simple(MODES[cls], pitch=pitch), random.Random(pitch + cls)
    bottom, top = (max(-700, 50 - pitch // 50 * 50), 700) if cls == CW else (50, 4600)
    centre = lambda lo, hi: lo + (hi - lo) // 100 * 50
    selected = 0
    for _ in range(120):
        if rng.random() < 0.3:
            m.call(FILTER_KNOB, 0)
            selected ^= 1
        up = rng.random() < 0.5
        for _ in range(rng.choice((1, 3, 30))):
            lo, hi = edges(m, cls)
            m.call(FILTER_KNOB, 1 if up else -1)
            lo2, hi2 = edges(m, cls)
            assert bottom <= lo2 < hi2 <= top and (hi2 - lo2) % 50 == 0
            if selected:
                assert hi2 - lo2 == hi - lo
                assert centre(lo2, hi2) - centre(lo, hi) == (50 if up else -50) or (hi2 == hi == top if up else lo2 == lo == bottom)
            else:
                assert (hi2 - lo2 > hi - lo or hi2 - lo2 == top - bottom) if up else (hi2 - lo2 < hi - lo or hi2 - lo2 == 50)


def test_width_gives_the_centre_back():
    m = simple(4)
    m.call(FILTER_KNOB, 0)
    for _ in range(6):
        m.call(FILTER_KNOB, 1)
    assert edges(m, CW) == (50, 550)                             # centre 1000 Hz
    m.call(FILTER_KNOB, 0)
    for _ in range(30):
        m.call(FILTER_KNOB, 1)
    assert edges(m, CW) == (-650, 700)
    while edges(m, CW)[1] - edges(m, CW)[0] > 500:
        m.call(FILTER_KNOB, -1)
    assert edges(m, CW) == (50, 550)


@pytest.mark.parametrize("mode", [1, 2])
def test_simple_reset_keys(mode):
    for handler in (0x0800B090, 0x0800B0D0):
        m = simple(4, mode)
        m.call(FILTER_KNOB, -4)
        m.call(handler, 0)
        assert edges(m, CW) == (-250, 250)


def sent_edges(m):
    """What the real frame builder sends the main unit: (low index, high index), and whether the frame CRC word was ours."""
    frames = []
    m.stub(0x080137D8, 0x080137D8, lambda buf, size, *_: frames.append(m.read(buf, size)))
    enable, state, busy = (struct.unpack("<I", m.read(a, 4))[0] for a in (0x0800FBB8, 0x0800FBBC, 0x0800FBC0))
    m.write(enable, b"\1"), m.write(state, 0), m.write(busy, b"\0")
    m.stub(0x0800E674, 0x0800E674, lambda *_: 0)
    m.call(0x0800F914)
    f = frames[0]
    vfo = f[0x36] & 1
    return f[0x0D + 16 * vfo], f[0x0C + 16 * vfo], f


def test_main_unit_gets_the_edges_and_zoom_but_not_the_mode_flag():
    m = simple(4)
    m.call(FILTER_KNOB, -4)                                      # 300 Hz around 700
    m.write(ZOOM, 26)
    low, high, frame = sent_edges(m)
    assert (50 + 50 * low, 50 + 50 * high) == (550, 850)
    assert struct.unpack_from("<I", frame, 0x58)[0] == 26
    assert struct.unpack_from("<I", frame, 0x5C)[0] != 1         # the CRC goes here


def power_cycle(m, *patches):
    """Save with the stock routine's layout, then run the stock settings loader in a fresh machine."""
    if not hasattr(m, "flash"):
        m.returns(0, 0x08005404, 0x0800542C, 0x0800541C)         # flash unlock, erase, lock
        m.stub(0x080054F8, 0x080054F8, lambda addr, value, *_: m.flash.append((addr, value)))
    m.flash = []
    m.call(0x0800FF44)
    assert len(m.flash) > 20
    fresh = Machine(*patches)
    for addr, value in m.flash:
        fresh.write(addr, value)
    fresh.call(0x0800FFE0)
    return fresh


def test_settings_survive_a_power_cycle_and_going_back_to_stock():
    both = ("zoom-head", "filter-head")
    m = head(*both, simple=1)
    m.stub(0x08009B30, 0x08009B30, lambda *_: 0)
    m.write(SETTINGS, struct.pack("<h", -0x55AB))
    m.call(FILTER_KNOB, 0), m.call(FILTER_KNOB, -5)
    m.write(ZOOM, 30)
    again = power_cycle(m, *both)
    assert edges(again, CW) == edges(m, CW) == (-100, 150)
    assert edges(again, SSB) == (300, 3000)
    assert (again.word(ZOOM), again.word(SIMPLE)) == (30, 1)
    stock = power_cycle(m, "head")                               # stock firmware puts its own window back
    assert windows(stock, CW)[3:] == (-250, 250, -250, 250)
    m.write(SIMPLE, b"\2"), m.call("mode_chosen", 0), m.call(FILTER_KNOB, 0), m.call(FILTER_KNOB, 2)
    again = power_cycle(m, *both)
    assert edges(again, CW) == (-100, 250) and again.read(SIMPLE, 1) == b"\2" and label(again, 1) == "> H950"


@pytest.mark.parametrize("junk", [3, 0xFFFFFFFF])
def test_bad_saved_values(junk):
    m = head("filter-head", simple=junk)
    m.write(SETTINGS, struct.pack("<h", -0x55AB))
    again = power_cycle(m, "filter-head")
    assert again.read(SIMPLE, 1) == b"\0"
    m.write(SIMPLE, 1)
    for cls, bad in ((CW, (17, 99)), (SSB, (3000, 300)), (AM, (-100, 4500)), (NFM, (-2**31, 2**31 - 1))):
        p = m.word(0x20000014 + 4 * cls)
        m.write(p + 12, struct.pack("<4i", *bad, *bad))
    again = power_cycle(m, "filter-head")
    for cls in MODES:
        lo, hi = edges(again, cls)
        assert hi - lo == STOCK_WIDTH[cls]


def test_switching_modes_from_the_menu():
    m = head("filter-head")
    p = m.word(0x20000014 + 4 * CW)
    m.write(p + 12, struct.pack("<4i", -400, 100, -100, 400))    # stock windows slid apart: 200 Hz left
    choose = lambda n: (m.write(SIMPLE, bytes([n, 3])), m.call("mode_chosen", m.word(SIMPLE)))       # the battery is in the next byte
    choose(0)
    assert windows(m, CW)[3:] == (-400, 100, -100, 400)          # Stock chosen again: nothing changes
    choose(1)
    assert edges(m, CW) == (-100, 100)
    choose(1)
    assert edges(m, CW) == (-100, 100)
    choose(0)
    assert windows(m, CW)[3:] == (-250, 250, -250, 250)


def test_patches_refuse_the_wrong_image():
    with pytest.raises(SystemExit):
        g90fw.apply(build("head")[0], [ROOT / "patches/zoom-main"])
    with pytest.raises(SystemExit):
        g90fw.apply(build("zoom-head")[0], [ROOT / "patches/zoom-head"])


# ---- the transmit line ----

def line_at(h, transmit=False):
    """Column of the amber line in the drawn spectrum, None without one."""
    h.lcd[:] = 0
    h.spectrum([5] * 160, transmit)
    columns = np.flatnonzero(np.count_nonzero(h.lcd == 0x05FF, axis=0) > 15)          # labels may cover part of it
    assert len(columns) <= 1
    return int(columns[0]) if len(columns) else None


@pytest.mark.parametrize("code", [0, 45, 50, 55])
@pytest.mark.parametrize("mode,pitch,offset", [(2, 700, 0), (4, 700, 700), (4, 400, 400), (5, 700, -700), (6, 700, -100)])
def test_line_marks_the_transmit_frequency(code, mode, pitch, offset):
    for rit in (0, 500, -500):
        h = Head("zoom-head", mode=mode, pitch=pitch)
        h.write(SETTINGS + 0x58, code), h.write(SETTINGS + 0x54, rit & 0xFFFF)
        for transmit in (False, True):
            assert line_at(h, transmit) == (80 if code else int(80 + offset / 300))                # RIT leaves it alone


@pytest.mark.parametrize("code,up", [(0, 3000), (0, -20000), (45, 1000), (45, -2000), (0, 30000), (55, 5000), (55, -5000), (0, 10_000_000)])
def test_line_follows_the_other_vfo_in_split(code, up):
    h = Head("zoom-head")
    h.write(SETTINGS + 0x58, code), h.write(SETTINGS + 0x14, 14_025_000 + up)
    assert line_at(h) == int(middle(code, 700))                           # split is off
    h.write(SETTINGS + 0x24, h.word(SETTINGS + 0x24) | 2)
    x = column(up, code, 700)
    assert line_at(h) == (x if 0 <= x < 160 else None)
    assert line_at(h, transmit=True) == int(middle(code, 700))                                # the radio is tuned to it now


def test_everything_but_the_line_is_stock():
    pictures = []
    for patch in ("head", "zoom-head"):
        h = Head(patch, mode=2)
        line_at(h)
        pictures.append(h.lcd.copy())
    differs = np.argwhere(pictures[0] != pictures[1])
    assert len(differs) and set(differs[:, 1]) == {80}


# ---- the receive line ----

def lines_at(mode=4, code=0, rit=0, xit=0, split=None, transmit=False, pitch=700, cw=None):
    """Where the receive frequency belongs, and the columns of the light blue and of the amber line in the picture."""
    h = Head("zoom-head", mode=mode, pitch=pitch)
    h.write(SETTINGS + 0x58, code), h.write(SETTINGS + 0x54, (2 * xit & 0xFFFF) << 16 | rit & 0xFFFF)
    if split is not None:
        h.write(SETTINGS + 0x14, 14_025_000 + split), h.write(SETTINGS + 0x24, h.word(SETTINGS + 0x24) | 2)
    if cw:                                                       # both windows of the CW filter, Hz from the dial
        h.write(h.word(0x20000014 + 8) + 12, struct.pack("<4i", *cw, *cw))
    h.lcd[:] = 0
    h.spectrum([5] * 160, transmit)
    blue, amber = (np.flatnonzero(np.count_nonzero(h.lcd == colour, axis=0) > 8).tolist() for colour in (0xFE4C, 0x05FF))   # labels cover part
    dial = {4: pitch, 5: -pitch, 6: -100, 7: -100}.get(mode, 0)
    return column(rit, code, dial), blue, amber


@pytest.mark.parametrize("code", [0, 45, 50, 55])
@pytest.mark.parametrize("mode", range(8))
def test_a_line_at_the_receive_frequency_while_xit_is_on(mode, code):
    for rit, xit in ((0, 300), (0, -500), (400, -20), (-500, 10)):
        x, blue, amber = lines_at(mode, code, rit, xit)
        if 0 <= x < 160:
            assert blue == [x] or blue == [] and amber == [x]              # the amber line is on top
        else:
            assert blue == []


def test_it_stays_where_the_dial_was_whatever_the_filter_is():
    """As the owner has it: CW tone 390, center 290, width 450. The middle of the passband is 75 Hz lower."""
    for cw in ((-300, 150), (-50, 50), (0, 500), (-300, -100)):
        for code in (48, 50, 53, 55):
            before = lines_at(code=code, pitch=390, cw=cw)[2]
            for xit in (60, -200, 500):
                x, blue, amber = lines_at(code=code, xit=xit, pitch=390, cw=cw)
                assert [x] == before and (blue == before or amber == before)


def test_the_receive_line_is_only_there_while_the_radio_transmits_somewhere_else():
    for rit, xit in ((0, 0), (120, 120), (-500, -500)):
        assert lines_at(code=50, rit=rit, xit=xit)[1] == []
        assert lines_at(code=50, rit=rit, xit=xit, split=0)[1] == []
    for kw in (dict(xit=250), dict(rit=250), dict(rit=250, xit=-250), dict(split=1500), dict(split=-1500), dict(split=30_000), dict(split=250, rit=-250)):
        x, blue, _ = lines_at(code=50, **kw)
        assert blue == [x]
        assert lines_at(code=50, transmit=True, **kw)[1] == []             # the receiver is off
    assert lines_at(code=50, split=250, rit=250)[1] == []                  # the other VFO is where the receiver is


def test_the_lines_change_nothing_else():
    """The same picture as without XIT, but for the two lines and the X with its number."""
    pictures = []
    for xit in (0, 500):
        h = Head("zoom-head")
        h.write(SETTINGS + 0x58, 50), h.write(SETTINGS + 0x54, 2 * xit << 16)
        h.lcd[:] = 0
        h.spectrum([5] * 160)
        pictures.append(h.lcd.copy())
    _, blue, amber = lines_at(code=50, xit=500)
    assert set(np.argwhere(pictures[0] != pictures[1])[:, 1]) <= {*blue, *amber, *lines_at(code=50)[2]}
