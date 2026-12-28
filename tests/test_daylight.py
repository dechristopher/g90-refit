"""Daylight: every page of the radio in dark on light, and the pictures when switching on and off."""
import re

import numpy as np
import pytest
from emu import ROOT, UC_HOOK_CODE, Head
from test_colour import head as painted
from test_decoder import switch
from test_keyer import HEAD
from test_menu import AB, CLOSE, EXIT, NEXT, OK, VOL, desk, dial, go, knob
from test_power import CRT, KEEPING, LEVELS, NEW_FRAME, PAINT, busy, choose, keep_only, kept

NEWER, CLEAR_SCREEN, MAIN_SCREEN, PIXELS, REPEAT = 0x20008948, 0x0801720C, 0x0800BCC0, 0x080134F8, 0x080134AC
WHITE = 0xFFFF


AMBERS, BURNT_ORANGE = (0x05FF, 0x4DDE, 0x45DE), 25 | 18 << 5     # in which text is written


def by_day(colours):
    """What patches/daylight-head has to make of a picture."""
    c = np.asarray(colours).astype(int)
    red, green, blue = (c & 31) << 1 | (c & 31) >> 4, c >> 5 & 63, c >> 11 << 1 | c >> 15
    most = np.maximum(red, green)
    most = most + np.maximum(blue - most, 0) // 4
    least = np.minimum(np.minimum(red, green), blue)
    light, rest = 63 - most - least, 256 - (most - least) * 15 // 8
    turned = (red + light) * rest // 512 | (green + light) * rest // 256 << 5 | np.minimum(blue + light, 63) * rest // 512 << 11
    return np.where(np.isin(c, AMBERS), BURNT_ORANGE, turned).astype("<u2")


def luminance(colours):
    c = np.asarray(colours).astype(int)
    x = np.stack([(c & 31) / 31, (c >> 5 & 63) / 63, (c >> 11) / 31], -1)
    return np.where(x <= 0.04045, x / 12.92, ((x + 0.055) / 1.055) ** 2.4) @ [0.2126, 0.7152, 0.0722]


def contrast(a, b):
    a, b = luminance(a) + 0.05, luminance(b) + 0.05
    return np.maximum(a, b) / np.minimum(a, b)


def day(h, on=True):
    h.write(NEWER, bytes([on])), h.call("use_daylight"), h.call(CLEAR_SCREEN)
    return h


def test_all_colours():
    h, every = day(Head(*HEAD)), np.arange(0x10000, dtype="<u2")
    for part in np.split(every, 4):                              # 16384 pixels each
        h.write(0x20020000, part.tobytes())
        h.call(0x080118A4, 0, 159, 0, 127), h.call(0x08011AB0), h.call(PIXELS, 0x20020000, len(part))
        assert (h.lcd.ravel()[:len(part)] == by_day(part)).all()
        assert h.read(0x20020000, 2 * len(part)) == part.tobytes()               # they may be needed again


def test_what_is_dark_gets_light_and_colours_stay_what_they_are():
    assert by_day([0, WHITE]).tolist() == [WHITE, 0]
    green, amber, red, yellow, sky = 63 << 5, 31 | 47 << 5, 31, 31 | 63 << 5, 12 | 50 << 5 | 31 << 11
    for colour, least in ((green, 4.5), (amber, 4.5), (red, 7), (yellow, 3.5), (sky, 4.5), (16 | 32 << 5 | 16 << 11, 4)):
        assert contrast(by_day(colour), WHITE) > least
    parts = lambda c: (int(c) & 31, int(c) >> 6 & 31, int(c) >> 11)
    for colour in (green, amber, red, yellow, sky):
        before, after = parts(colour), parts(by_day(colour))
        assert np.argmax(before) == np.argmax(after) and np.argmin(before) == np.argmin(after)
    greys = [n | (n << 1 | n >> 4) << 5 | n << 11 for n in range(32)]
    assert (np.diff(luminance(by_day(greys))) < 0).all()


def test_small_amber_letters_are_neither_black_nor_white():
    """Turned round like the others they were dark brown, and small ones looked black. Each amber of our patches is among them."""
    h = day(Head(*HEAD))
    for rgb in (0x00BFFF, 0x46BCF6, 0x45BCF6):                   # 0xBBGGRR
        h.lcd[:] = 0
        h.call(0x080153E0, rgb), h.call(0x080161EC, 0, 0, 9, 9)
        assert (h.lcd[:10, :10] == BURNT_ORANGE).all()
    assert contrast(BURNT_ORANGE, WHITE) > 4.5 and contrast(BURNT_ORANGE, 0) > 4.4
    red, green, blue = BURNT_ORANGE & 31, BURNT_ORANGE >> 6 & 31, BURNT_ORANGE >> 11
    assert red > 2.5 * green and blue == 0 and red > 1.4 * (int(by_day(31)) & 31)            # a warning in red is another colour
    used = {int(v, 16) for p in (ROOT / "patches").rglob("*.[ch]") for v in re.findall(r"(?:AMBER|GOLD)\s*=?\s*(0x\w{6})\b", p.read_text())}
    assert used == {0x00BFFF, 0x46BCF6, 0x45BCF6}


@pytest.mark.parametrize("palette", range(10))
def test_stations_are_dark_on_a_light_waterfall(palette):
    """In the dark it is the other way round. The empty band has to be light in both ways of looking at it, for each of the palettes."""
    levels = np.full((30, 160), 8)
    levels[:, 40:44] = 34
    h = painted(frames=levels, colours=palette)
    rows = h.lcd[118:124]
    band, station = luminance(by_day(rows[:, 100:120])).mean(), luminance(by_day(rows[:, 41:43])).mean()
    assert band > 2.2 * station and band > 0.25 and luminance(rows[:, 100:120]).mean() < luminance(rows[:, 41:43]).mean()


# ---- all pages ----

def main_screen(d):
    switch(d.h)
    for levels in LEVELS:
        d.h.write(0x2000568C, b"CQ CQ DE N0CALL K".ljust(28, b"\0")), d.h.spectrum(levels)
    yield d.h.lcd
    for key in (0x84, 0x11, 0x24):                               # the windows of POW, KEY and AGC
        d.press(key)
        yield d.h.lcd
    d.h.write(0x200071BC, 0), d.passes(3)
    yield d.h.lcd
    for levels in LEVELS[:5]:
        d.h.spectrum(levels, transmit=True)
    yield d.h.lcd


def menus(d):
    yield from d.system(go("Receive"), *[NEXT, 0x101] * 9, CLOSE)
    yield from d.system(go("Palette"), knob(3), 0x101, EXIT, CLOSE)


def lists(d):
    yield from d.menu(VOL, dial(9), EXIT)
    yield from d.menu(AB, dial(3), OK)
    yield d.h.lcd


def editor(d):
    h = d.h
    acts, seen = [(2, 3), (2, 1), None], []
    h.on_delay = lambda ms: None

    def turned(which, *_):
        if which != 2:
            return 0
        if len(seen) == 4:
            h.write(Head.KEYS, 0x22)
        seen.append(h.lcd.copy())
        return acts[len(seen) - 1][1] if len(seen) < 3 else 0

    h.stub(0x08012EA4, 0x08012EA4, turned)
    h.stub(h.syms["leave_page"] & ~1, h.syms["leave_page"] & ~1, lambda *_: 0)
    h.call("edit_message", 1)
    yield from seen


@pytest.mark.parametrize("pages,own", [(main_screen, range(76, 128)), (menus, range(78, 112)), (lists, ()), (editor, ())])
def test_every_page_is_the_same_in_other_colours(pages, own):
    """own: the rows of scope and waterfall, and of the samples of their colours. There Daylight has some of its own: test_colour.py."""
    seen = []
    for on in (False, True):
        d = desk()
        day(d.h, on), d.h.call(MAIN_SCREEN)
        d.h.write(NEWER, b"\0"), d.h.write(NEWER + 4, b"\x80")    # so that its own line says the same, and that of Contrast
        seen.append([picture.copy() for picture in pages(d)])
    assert len(seen[0]) == len(seen[1]) >= 3
    for dark, light in zip(*seen):
        assert set(np.flatnonzero((light != by_day(dark)).any(axis=1)).tolist()) <= set(own) and (light != dark).mean() > 0.9


def test_the_menu_turns_round_at_once():
    d = desk()
    before, on, off = d.system(go("Daylight"), knob(1), knob(-1), CLOSE)
    assert (off == before).all()
    fresh, = d.system(knob(1), CLOSE)
    assert (on == fresh).all() and (on != before).mean() > 0.9
    again, = d.system(dial(0), CLOSE)
    assert (again == on).all() and d.h.read(KEEPING, 1) == b"\2" and (d.h.lcd == WHITE).mean() > 0.5
    pressed = d.system(0x101, CLOSE)[0]                          # a press flips it, too
    assert (pressed == before).all() and d.h.read(KEEPING, 1) == b"\0"


@pytest.mark.parametrize("never", [0, 2, 255])
def test_it_is_off_until_somebody_wants_it(never):
    h = Head(*HEAD)
    h.write(NEWER, bytes([never])), h.call("use_daylight")
    assert h.read(KEEPING, 1) == b"\0"


# ---- on and off ----

@pytest.mark.parametrize("on", [False, True])
def test_the_start_is_dark_and_then_comes_the_day(on):
    h = Head(*HEAD)
    h.write(NEWER, bytes([on]))
    h.write(KEEPING, b"\0")
    h.stub(0x0800A464, 0x0800A464, lambda *_: 0)
    before = h.lcd.copy()
    dark = []
    h.u.hook_add(UC_HOOK_CODE, lambda *_: dark.append((h.lcd == before).all()), begin=h.syms["use_daylight"] & ~1, end=h.syms["use_daylight"] & ~1)
    h.call("leave_logo")
    assert dark == [True] and (h.lcd == (WHITE if on else 0)).all()


@pytest.mark.parametrize("what", [0, "all", "transmitting"])
def test_the_picture_that_collapses_is_the_one_on_the_screen(what):
    h = busy(what)
    day(h), h.call(MAIN_SCREEN)
    for levels in LEVELS[:10]:
        h.spectrum(levels, transmit=what == "transmitting")
    ram, before = h.read(0x20000000, 0xC000), h.lcd.copy()
    h.write(NEW_FRAME, b"\1"), h.call(PAINT)
    want = h.lcd.copy()
    h.write(0x20000000, ram)
    h.lcd[:] = before
    assert all(keep_only(h))
    picture, rows = kept(h)
    assert (picture == want[rows]).mean() > 0.999 and (picture == WHITE).mean() > 0.3


def test_around_the_picture_the_tube_is_black():
    h = busy(0)
    day(h), h.call(MAIN_SCREEN)
    choose(h, off=CRT)
    ends = []
    h.on_delay = lambda ms: ends.append(h.lcd.copy())
    h.stub(0x08013114, 0x08013114, lambda *_: 0)
    h.write(0x2000567C, 4)                                       # the main unit has cut the supply already
    h.call("switch_off")
    heights = []
    for p in ends:
        lit = np.flatnonzero(p.any(1))
        if len(lit) and not p[0].any():
            assert lit[-1] - lit[0] + 1 == len(lit) and abs(lit[0] + lit[-1] - 127) <= 1              # one piece around the middle
            heights.append(len(lit))
    assert len(heights) > 9 and heights[0] > 120 and heights[:9] == sorted(heights[:9], reverse=True) and not h.lcd.any()


def test_painting_takes_little_longer():
    """The main unit sends a frame every 85 ms, and painting one takes 35 ms in stock. The outlines of the numbers take 2 ms."""
    took = []
    for on in (False, True):
        h = busy("all")
        day(h, on), h.call(MAIN_SCREEN)
        h.spectrum(LEVELS[0])
        clock = h.clock(lambda ms: None, 0x200055D4)
        start = clock.us
        h.spectrum(LEVELS[1])
        took.append((clock.us - start) / 1000)
    assert took[0] < 47 and took[1] - took[0] < 12, took
