"""Details of the usual screen: what the head draws for those who do not use CW Focus, and when the dial tunes again."""
import re
import struct

import numpy as np
import pytest
from emu import SETTINGS
from screen import SMALL, text
from test_cwview import AMBER, BLUE, GREEN, LARGE, RED, TITLES, USB, WHITE, Focus, same
from test_define import power_on
from test_menu import CLOSE, desk, go, knob, marked

FUNC, POW, KEY, LOCK, DIAL, KNOB, VOL, NB = 0x21, 0x84, 0x82, 0x81, 0x101, 0x102, 0x104, 0x11
FLAGS, DIAL_FUNCTION, DIAL_TIME, REDRAW, OTHER = SETTINGS + 0x24, 0x200071B0, 0x200071BC, 0x200071A4, 0x200088D8
TILE, WINDOW, TOP = (slice(1, 11), slice(41, 59)), (slice(22, 51), slice(106, 160)), slice(76, 112)


def usual(**kw):
    d = Focus(on=0, decoder=False, **kw)
    return d.frame(2)


# ---- TX ----

def tile(d):
    """Is it there? All of it, or nothing."""
    part = d.h.lcd[TILE]
    if not part.any():
        return False
    assert same(int(part[0, 0]), RED) and text(d.h.lcd, 44, 2, 2, SMALL)[0] == "TX" and set(np.unique(part).tolist()) == {int(part[0, 0]), 0xFFFF}
    return True


def test_the_tile_is_there_as_long_as_it_transmits():
    d = usual()
    assert not tile(d)
    before = d.picture
    for _ in range(2):
        d.tx = 1
        d.frame(3)
        assert tile(d)
        d.tx = 0
        d.frame(6)
        assert not tile(d) and (d.picture[:12] == before[:12]).all()


def icons(d):
    """Everything on that stock has a sign for: attenuator, noise blanker, tuner, compressor, squelch, VOX, and Digital NR."""
    d.h.write(SETTINGS + 0x24, d.h.word(FLAGS) | 1 << 3 | 1 << 4 | 1 << 5 | 1 << 19 | 1 << 18 | 1 << 1 | 1)
    d.h.write(SETTINGS + 0x59, bytes([d.h.read(SETTINGS + 0x59, 1)[0] | 0x20])), d.h.write(SETTINGS + 0x2D, b"\3"), d.h.write(SETTINGS + 8, b"\2")
    d.h.write(REDRAW, d.h.word(REDRAW) | 0x3FFF)
    return d.frame(3).picture[:12]


def test_it_takes_the_place_of_squelch_only():
    """That is about receiving. The others stay as they are, and it is back afterwards."""
    d = usual()
    before = icons(d)
    signs = [before[:, a:b].any() for a, b in ((2, 10), (12, 20), (22, 30), (33, 39), (41, 59), (61, 80), (83, 113), (118, 125), (129, 158))]
    assert all(signs) and not before[:, 39:41].any() and not before[:, 59:61].any()
    d.tx = 1
    d.frame(3)
    now = d.picture[:12]
    assert tile(d) and (now[:, :41] == before[:, :41]).all() and (now[:, 59:] == before[:, 59:]).all()
    assert (icons(d) == now).all()                               # also when stock paints the whole line meanwhile: a button, the menu
    d.tx = 0
    d.frame(6)
    assert (d.picture[:12] == before).all()


def test_squelch_is_as_in_stock():
    d = usual()
    sign = icons(d)[2:10, 41:59] != 0
    size = struct.unpack("<HH", d.h.read(0x08020E84, 4))
    bits = d.h.read(d.h.word(0x08020E84 + 8), size[1] * ((size[0] + 7) // 8))
    assert size == (18, 8) and sign.any() and bits
    d.h.write(SETTINGS + 0x2D, b"\0"), d.h.write(REDRAW, d.h.word(REDRAW) | 0x3FFF), d.frame()
    assert not d.picture[:12, 41:59].any()


def test_it_comes_back_with_the_screen():
    """A menu or a page of stock has been in front of it. And whatever is in the memory after power-on."""
    for tx in 1, 0:
        d = usual()
        d.tx = tx
        d.frame(2)
        for junk in 0, 1, 255:
            d.h.write(0x200098BA, bytes([junk])), d.h.call(0x0800BCC0), d.frame()
            assert tile(d) == tx


def test_cw_focus_has_none():
    d = Focus()
    d.tx = 1
    d.frame(3)
    assert not d.picture[TILE].any() or not same(int(d.picture[1, 41]), RED)


# ---- the small windows ----

def window(d):
    """(name, value without its spaces, where the mark of the bar is or None)"""
    part = d.h.lcd[WINDOW]
    assert not part[:, 52:].any()                                # away from the edge
    lines = []
    for n in range(1, 9):
        try:
            said, ink, _ = text(part, 52 - 6 * n, 1, n, SMALL)
        except AssertionError:
            continue
        if said.strip() == said and not part[1:9, :52 - 6 * n].any():
            lines.append(said)
            assert same(*ink, GREEN)
    value = None
    for n, m in [(n, m) for m in range(5) for n in range(1, 7)]:
        for gap in (0, 1) if m else (0,):
            x = 52 - 6 * m - gap - 8 * n
            if x < 0 or part[9:23, :x].any() or (m and part[9:14, 52 - 6 * m:].any()):
                continue
            try:
                number, unit = text(part, x, 9, n, LARGE)[0], text(part, 52 - 6 * m, 14, m, SMALL)[0] if m else ""
            except AssertionError:
                continue
            if number.strip() == number and unit.strip() == unit and (not m or number[-1].isdigit()):
                value = value or number + unit
    row = part[25]
    mark = [x for x in range(52) if same(int(row[x]), WHITE)]
    return lines[0], value, mark[0] - 8 if mark else None


@pytest.mark.parametrize("n", TITLES)
def test_the_value_is_large_and_the_bar_shows_where_it_is(n):
    d = usual(on_filter=n)
    icon = d.picture[WINDOW].copy()
    d.filter(2), d.frame()
    name, value, mark = window(d)
    assert name == TITLES[n] and value == d.h.text(0x20000270).replace(" ", "") and (mark is None) == (n == 12)
    d.filter(9), d.frame()
    assert mark is None or window(d)[2] > mark
    for _ in range(35):
        d.rest(500), d.frame()
    assert (d.picture[WINDOW] == icon).all()                     # the filter icon is back, without a trace


def test_a_window_without_a_number_has_no_bar():
    """Also right after something that had one."""
    d = usual(on_filter=2)
    d.filter(3), d.volume(2), d.frame()
    d.hold(0x42), d.frame()
    assert window(d) == ("Break-In", "OFF", None)
    d.press(NB), d.frame()
    assert window(d)[:2] == ("NB SW", "OFF")


def test_the_swr_of_the_tuner_is_large():
    """With a small word in front."""
    d = usual()
    d.h.write(0x2000B000, b"MATCHED\0"), d.h.write(0x2000B010, b"SWR 1.2\0")
    d.h.call(0x08009A54, 0x20000224, 0x2000B000, 0x2000B010)
    part = d.h.lcd[WINDOW]
    assert text(part, 10, 1, 7, SMALL)[0] == "MATCHED" and text(part, 28, 9, 3, LARGE)[0] == "1.2" and text(part, 6, 14, 3, SMALL)[0] == "SWR"
    assert not part[9:14, :28].any() and not part[23:].any() and not part[:, 52:].any() and not part[9:, 24:28].any()


def test_nothing_around_the_window_changes():
    d = usual()
    before = d.picture
    d.press(POW), d.frame()
    changed = d.picture != before
    changed[WINDOW] = False
    assert not changed[:76].any()


# ---- the filter's label ----

@pytest.mark.parametrize("simple,label", [(0, "B500"), (1, "W500"), (2, "L350")])
def test_the_label_is_marked_while_the_knob_is_for_it(simple, label):
    d = usual(simple=simple)
    icon = d.picture[WINDOW].copy()
    d.press(KNOB), d.frame()
    now = d.picture[WINDOW]
    said = d.h.text(0x20000270).removeprefix("> ")
    assert re.fullmatch(label[0] + r"\d+", said)
    x = (54 - 6 * len(said)) // 2
    got, ink, paper = text(now, x, 2, len(said), SMALL)
    assert got == said and ink == {0} and all(same(p, BLUE) for p in paper) and (simple == 0 or (now[11:] == icon[11:]).all())
    box = now[1:10, x - 2:x + 6 * len(said) + 1]
    assert all(same(int(v), BLUE) for v in np.concatenate((box[0], box[-1], box[:, 0]))) and not now[:11, :x - 2].any()
    d.hold(KNOB), d.frame()
    assert (d.picture[WINDOW] == icon).all()


# ---- the numbers on the scope ----

def on_scope(d, row, ink, count=12):
    """A line of text on the scope that ends 2 columns before the edge, in this colour, and nothing but black right around it."""
    part = d.h.lcd[TOP][row:row + 7]
    mask = np.array([[same(int(v), ink) for v in line] for line in part])
    said = ""
    from screen import letters
    known = letters(SMALL)
    for i in range(1, count + 1):
        x = 158 - 6 * i
        cell = np.zeros((8, 6), bool)
        cell[:7] = mask[:, x:x + 6]
        letter = known.get(cell.tobytes())
        if letter is None:
            break
        said = letter + said
    return said.strip()


@pytest.mark.parametrize("dbm", (-80, -121, -23, -9))
def test_the_signal_has_no_zeros_in_front(dbm):
    d = usual()
    d.levels = np.zeros(160, int)
    d.frame(4, signal=dbm + 256)
    assert on_scope(d, 1, GREEN) == f"{dbm} dBm"


@pytest.mark.parametrize("power,said,alc,percent", ((100, "10.0 W", 0, 0), (4, "0.4 W", 64, 25), (9, "1.0 W", 255, 100), (195, "19.5 W", 8, 3)))
def test_the_power_and_the_alc(power, said, alc, percent):
    d = usual()
    d.levels, d.tx = np.zeros(160, int), 1
    d.frame(4, power=power, alc=alc)
    assert on_scope(d, 1, GREEN) == said and on_scope(d, 9, GREEN) == f"ALC {percent}"


@pytest.mark.parametrize("rit,xit,want", [
    (0, 0, []), (120, 0, [(128, BLUE)]), (0, -50, [(134, AMBER)]), (5, 0, [(140, BLUE)]), (-500, 490, [(93, BLUE), (128, AMBER)]),
    (30, -5, [(111, BLUE), (140, AMBER)]), (250, 250, [(122, BLUE), (128, AMBER)])])
def test_rit_and_xit_have_the_colours_of_their_lines(rit, xit, want):
    """Each with its box in front. If they are the same, both boxes with one number."""
    d = usual(rit=rit, xit=xit)
    d.levels = np.zeros(160, int)
    d.frame(3)
    row = d.picture[TOP][9:17]
    boxes = [(x, ink) for x in range(80, 156) for ink in (BLUE, AMBER) if all(same(int(v), ink) for y in (0, 6) for v in row[y, x:x + 5])]
    assert boxes == want
    said = [f"{hz:+d}" for hz in ([rit] if rit and rit != xit else []) + ([xit] if xit else [])]
    for (x, ink), number in zip(want[-len(said):] if said else [], said):
        got = "".join(text(np.where(row != 0x4208, row, 0), x + 6 + 6 * i, 0, 1, SMALL)[0] for i in range(len(number)))
        assert got == number and all(v in (0, 0x4208) or same(int(v), ink) for v in row[:, x + 6:x + 6 + 6 * len(number)].flat)


def test_a_strong_signal_does_not_run_into_the_numbers():
    """Each letter has black around it, whatever is behind."""
    d = usual(rit=120)
    d.levels = np.full(160, 36)
    d.frame(8)
    part = d.picture[TOP][:18, 90:160]
    lit = np.array([[same(int(v), BLUE) for v in line] for line in part])
    for y, x in np.argwhere(lit[10:16]) + [10, 0]:
        for dy, dx in ((0, 1), (0, -1), (1, 0), (-1, 0)):
            assert lit[y + dy, x + dx] or part[y + dy, x + dx] == 0


# ---- the frequency and the voltage ----

@pytest.mark.parametrize("hz,grey", ((7_030_000, True), (1_810_120, True), (9_999_990, True), (10_000_000, False), (14_061_500, False)))
@pytest.mark.parametrize("on", (0, 1))
def test_the_zero_in_front_is_grey(hz, grey, on):
    """In the same place and of the same shape as the others."""
    d = Focus(on=on, decoder=False, freq=hz)
    d.frame(2)
    digits, white = d.picture[13:37, 24:96], Focus(on=on, decoder=False, freq=7_030_000).frame(2).picture[13:37, 48:54]
    first = digits[:, :6]
    if grey:
        assert ((first != 0) == (white != 0)).all() and set(np.unique(first).tolist()) == {0, 0x630C}
    assert set(np.unique(digits[:, 6:]).tolist()) == {0, 0xFFFF} and (grey or set(np.unique(first).tolist()) == {0, 0xFFFF})


def test_the_voltage_keeps_away_from_the_edge_and_from_the_sign_beside_it():
    """Whatever has been there before. The sign for noise reduction and Auto Notch at once ends at column 128."""
    d = usual(mode=USB)
    for tenths, said in ((132, "13.2V"), (98, " 9.8V"), (100, "10.0V"), (99, " 9.9V"), (138, "13.8V")):
        d.frame(2, volts=tenths)
        assert text(d.h.lcd, 129, 2, 5, SMALL)[0] == said and not d.picture[:12, 158:].any() and not d.picture[:12, 129].any()


# ---- Dial Returns ----

def after(d, seconds, tx=0):
    d.tx = tx
    for _ in range(2 * seconds):
        d.rest(500), d.frame()


@pytest.mark.parametrize("choice,seconds", ((0, 3), (1, 5), (2, 10), (3, 15)))
@pytest.mark.parametrize("on", (0, 1))
def test_the_dial_tunes_again_after(choice, seconds, on):
    d = Focus(on=on, decoder=False)
    d.h.write(OTHER + 36, bytes([d.h.read(OTHER + 36, 1)[0] & 31 | (choice + 1) % 4 << 5]))
    d.press(POW), d.turn(1)
    after(d, seconds - 1)
    d.turn(1)                                                    # and each click begins it anew
    after(d, seconds - 1)
    assert d.h.word(DIAL_FUNCTION) == 1
    after(d, 2)
    hz = d.freq
    d.turn(1)
    assert d.h.word(DIAL_FUNCTION) == 0 and d.freq != hz and d.h.read(SETTINGS + 0x2C, 1) == b"\3"


@pytest.mark.parametrize("key,func", ((POW, 0), (KEY, 0), (LOCK, 1), (NB, 0)))
def test_it_tunes_again_after_an_over(key, func):
    """3 s into it, unless it is turned: whoever turns the dial while sending wants to see what the power or the speed does."""
    d = usual()
    if func:
        d.press(FUNC)
    d.press(key)
    after(d, 2, 1)
    assert d.h.word(DIAL_FUNCTION)
    d.turn(1), after(d, 2, 1)
    assert d.h.word(DIAL_FUNCTION)
    after(d, 2, 1)
    assert d.h.word(DIAL_FUNCTION) == 0


@pytest.mark.parametrize("open_,number", ((lambda d: d.hold(DIAL), 3), (lambda d: (d.press(FUNC), d.hold(DIAL)), 13), (lambda d: d.hold(NB), 14)))
def test_what_is_set_by_ear_has_its_time(open_, number):
    d = usual()
    d.h.write(OTHER + 36, bytes([d.h.read(OTHER + 36, 1)[0] & 31 | 1 << 5]))
    open_(d)
    after(d, 5, 1), after(d, 8)
    assert d.h.word(DIAL_FUNCTION) == number
    after(d, 3)
    assert d.h.word(DIAL_FUNCTION) == 0


def test_the_line_in_the_menu():
    d = desk()
    values = [marked(p) for p in d.system(go("Dial Returns"), knob(-3), knob(1), knob(1), knob(5), CLOSE)]
    assert values == [("Dial Returns", v) for v in ("15 s", "3 s", "5 s", "10 s", "15 s")]
    d.system(go("Dial Returns"), knob(-2), CLOSE)
    d.h.call(0x0800FF44), power_on(d.h)
    assert marked(d.system(go("Dial Returns"), CLOSE)[0]) == ("Dial Returns", "5 s")


@pytest.mark.parametrize("junk", (0, 4, 5, 6, 7))
def test_never_saved_is_stocks(junk):
    d = desk()
    d.h.write(OTHER + 36, bytes([d.h.read(OTHER + 36, 1)[0] & 31 | junk << 5]))
    assert marked(d.system(go("Dial Returns"), CLOSE)[0])[1] == "15 s"
