"""How long the filter knob is for the filter: from a press until it is held, and nothing else ends that."""
import struct

import pytest
from emu import SETTINGS, Head
from test_cwview import AMBER, BLUE, SELECTED, Focus, first_row, idle, readout, same, strength, whole
from test_keyer import HEAD
from test_menu import EXIT, desk, knob
from test_xit import FUNC_KEY

KNOB, POW, KEY, LOCK, AGC, PRE, NB, AB, DIAL, VOL, MODE, TUNE = 0x102, 0x84, 0x82, 0x81, 0x24, 0x14, 0x11, 0x42, 0x101, 0x104, 0x28, 0x41
EDITING, WARM = 0x20009814, 0x46494C54


def edits(d):
    """Does the knob change the filter? Else it steps the frequency by 100 kHz, which is its User define."""
    width, hz = d.passband[0], d.freq
    d.filter(1)
    changed, tuned = d.passband[0] != width, d.freq != hz
    assert changed != tuned
    d.filter(-1)
    assert d.passband[0] == width and d.freq == hz
    return changed


def label(d):
    return d.h.text(0x20000270)


OTHERS = {"POW": lambda d: d.press(POW), "KEY": lambda d: d.press(KEY), "NB": lambda d: d.press(NB), "RF gain": lambda d: d.hold(AGC),
          "RIT": lambda d: d.hold(DIAL), "a button": lambda d: d.hold(AB), "span": lambda d: (d.press(FUNC_KEY), d.press(LOCK), d.press(FUNC_KEY)),
          "FUNC": lambda d: (d.press(FUNC_KEY), d.press(FUNC_KEY)), "volume": lambda d: d.volume(2), "phones": lambda d: d.press(VOL),
          "the volume knob's own": lambda d: d.hold(VOL), "tuning": lambda d: (d.turn(3), d.turn(-3)), "lock": lambda d: (d.press(LOCK), d.press(LOCK))}


@pytest.mark.parametrize("on", (0, 1))
@pytest.mark.parametrize("simple", (0, 1, 2))
@pytest.mark.parametrize("name", OTHERS)
def test_nothing_else_ends_it(name, on, simple):
    """Stock does, when the window of the other setting closes, which can be 15 s later, and then a click is 100 kHz."""
    if simple == 0 and name != "POW":
        return
    d = Focus(on=on, decoder=False, simple=simple)
    assert not edits(d)
    d.press(KNOB), d.frame()
    assert edits(d) if simple == 1 else d.h.read(SELECTED, 1) == b"\1"
    OTHERS[name](d)
    d.frame()
    for ms in 1000, 1000, 15000:
        idle(d, ms)
        assert d.h.read(SELECTED, 1) == b"\1" and (edits(d) if simple == 1 else True)
    if not on:
        assert label(d).startswith("> ")                         # and the icon says so, as after the press
    d.hold(KNOB), d.frame()
    assert d.h.read(SELECTED, 1) == b"\0" and not edits(d)
    idle(d, 1000)
    assert not edits(d)


def test_stock_ends_it_behind_ones_back():
    d = desk_of_stock()
    d.press(KNOB), d.press(POW)
    assert d.h.read(SELECTED, 1) == b"\1"
    for _ in range(30001):
        d.h.call(0x0800BFC4)
    d.passes(3)
    assert d.h.read(SELECTED, 1) == b"\0"
    hz = d.freq
    d.h.turn("filter", 1), d.passes(3)
    assert abs(d.freq - hz) == 100_000


def desk_of_stock():
    from test_xit import Desk
    return Desk("head")


def test_func_and_a_held_knob_still_open_its_list():
    """Also while the knob is for the filter. After that it is not."""
    d = desk()
    d.press(KNOB)
    assert d.h.read(SELECTED, 1) == b"\1"
    seen = d.menu(KNOB, knob(0), EXIT)
    assert len(seen) == 1 and d.h.read(SELECTED, 1) == b"\0" and d.h.word(EDITING) == 0


@pytest.mark.parametrize("junk", (b"\0", b"\xff", struct.pack("<I", WARM)))
def test_after_power_on_it_is_off(junk):
    """The memory is not cleared, and a head that starts anew without losing its supply still has the word there."""
    h = Head(*HEAD)
    h.write(EDITING, (junk * 8)[:8])
    h.call("load_filters")
    assert h.read(EDITING, 5) == bytes(5)


# ---- the corner of CW Focus ----

def width_box(d):
    """Is the width at the top the other way round?"""
    return same(int(d.h.lcd[1, 83]), BLUE)


def test_it_stays_in_the_corner_while_one_edits():
    d = Focus()
    d.press(KNOB), d.frame()
    assert readout(d) == ("WIDTH", "500Hz", "350-850 Hz")         # before anything has been changed
    idle(d, 40000)
    assert readout(d) == ("WIDTH", "500Hz", "350-850 Hz")
    d.filter(3), d.frame()
    now = readout(d)
    idle(d, 5000)
    assert readout(d) == now and now[1] != "500Hz"
    d.press(KNOB), d.frame(), idle(d, 2000)
    assert readout(d)[0] == "CENTER"
    whole(d)
    d.hold(KNOB), d.frame()
    assert readout(d) is None and strength(d) == "S8"
    whole(d)


def test_the_volume_only_covers_it_for_a_moment():
    d = Focus()
    d.press(KNOB), d.filter(2), d.frame()
    filter_ = readout(d)
    d.volume(1), d.frame()
    assert readout(d)[0] == "SPEAKER"
    d.rest(800), d.frame()
    assert readout(d) == filter_
    whole(d)


@pytest.mark.parametrize("name", ("tuning", "POW", "RIT", "a button", "span", "send", "A/B"))
def test_something_else_takes_the_corner_for_good(name):
    """Until the filter knob is touched again. It is still for the filter, and the line at the top says so."""
    d = Focus()
    d.h.write(SETTINGS + 0x14, struct.pack("<I", 14_030_000))
    d.press(KNOB), d.filter(1), d.frame()
    if name == "send":
        d.rest(800), d.frame()
        d.tx = 1
        d.frame(2)
        assert readout(d) is None and strength(d, AMBER) == "10W"
        d.tx = 0
    elif name == "A/B":
        d.press(AB)
    elif name == "tuning":
        d.turn(1)
    else:
        OTHERS[name](d)
    d.frame()
    idle(d, 1000)
    assert readout(d) is None                                    # and not as soon as the value of the other setting has gone
    idle(d, 15000)
    assert readout(d) is None and strength(d) == "S8" and first_row(d) == "" and d.h.read(SELECTED, 1) == b"\1"
    for _ in range(8):
        d.rest(250), d.frame()
        assert width_box(d)                                      # it does not blink any more
    d.filter(1), d.frame()
    assert readout(d)[0] == "WIDTH"
    whole(d)


def test_the_width_at_the_top_blinks_while_one_edits():
    """Half a second each. A click begins with the part that can be seen, so it is there while the knob turns."""
    d = Focus()
    d.press(KNOB), d.frame()
    seen = []
    for _ in range(40):
        d.rest(100), d.frame()
        seen.append(width_box(d))
    turns = [i for i in range(1, 40) if seen[i] != seen[i - 1]]
    assert len(turns) >= 5 and all(2 <= b - a <= 6 for a, b in zip(turns, turns[1:])) and seen[0]
    for _ in range(12):
        d.filter(1), d.rest(200), d.frame()
        assert width_box(d)
    d.hold(KNOB), d.frame()
    for _ in range(12):
        d.rest(100), d.frame()
        assert not width_box(d)
    whole(d)
