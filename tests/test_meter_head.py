"""The SWR as a number on the usual screen, above its bar."""
import struct

import pytest
from screen import text
from test_cwview import TINY, Focus

PLACE = slice(53, 60), slice(114, 159)


def usual():
    d = Focus(on=0, decoder=False, freq=14_060_000)
    return d.frame(3)


def said(d):
    """The word, and the number if there is one."""
    row = d.h.lcd[53:59, 114:159] != 0
    for x, n in (120, 7), (122, 6), (128, 3):
        if row[:, :x - 114].any() or row[:, x + 4 * n - 114:].any():
            continue
        try:
            return text(d.h.lcd, x, 53, n, TINY)[0].strip()
        except AssertionError:
            pass


def send(d, swr, frames=2):
    d.tx = 1
    return d.frame(frames, power=50, swr=round((swr - 1) * 14.66))


@pytest.mark.parametrize("swr,number", ((1, "SWR 1.0"), (1.5, "SWR 1.5"), (2, "SWR 2.0"), (2.3, "SWR 2.3"), (3.9, "SWR 3.9"), (4, "SWR >4")))
def test_the_number(swr, number):
    d = usual()
    assert said(d) == "SWR" and said(send(d, swr)) == number


def test_it_stays_for_two_seconds():
    d = usual()
    send(d, 1.7)
    d.tx = 0
    for _ in range(2 * 1000 // 85 - 2):
        assert said(d.frame()) == "SWR 1.7"
    assert said(d.frame(6)) == "SWR"
    assert said(send(d, 1.2)) == "SWR 1.2"


def test_nothing_else_changes():
    """Next to stock's two functions that it takes the place of a part of."""
    d = usual()
    before = d.h.lcd.copy()
    other = send(d, 2.2).h.lcd != before
    d.tx = 0
    assert other[PLACE].any()
    assert (d.h.lcd[59, 113:159] == before[59, 113:159]).all() and before[59, 113:159].any()         # the top of the box
    after = d.frame(40).h.lcd
    assert (after[:62] == before[:62]).all() and (after[PLACE] == before[PLACE]).all()


@pytest.mark.parametrize("junk", (0, 0xFFFFFFFF, 0x12345678))
def test_memory_after_power_on(junk):
    """It is not cleared. The word is right as soon as the screen is painted, and a menu that covered it leaves nothing behind."""
    d = usual()
    d.h.write(0x200098B6, struct.pack("<I", junk)), d.h.call(0x0800BCC0), d.frame(2)
    assert said(d) == "SWR" and said(send(d, 1.5)) == "SWR 1.5"
    d.h.call(0x0800BCC0), d.frame()
    assert said(d) == "SWR 1.5"
