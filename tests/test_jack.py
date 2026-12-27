"""System menu, Side Jack: the page that shows what a key in the jack on the side of the head does."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, g90fw
from screen import AMBER, BLACK, GREEN, LARGE, LIGHT, SMALL, keys, page, text
from test_menu import CLOSE, desk, dial, go, knob, marked, stored

PINS, GPIOC, CAT, TICKS, EXIT, OPEN = 0x0801315C, 0x40011000, 0x40004800, 0x200055D4, 0x24, 0x101
CONTROL, LISTENS = 0x202C, 0x24                                  # as stock leaves it: on, sends and listens, an interrupt for what comes in


class Jack:
    """A radio with something in the jack. close() and let_go() take ms, which pass before the next look at the screen."""

    def __init__(self, down=0):
        self.d, self.now, self.down = desk(), 1000, 0
        self.h = self.d.h
        self.h.write(PINS, self.h.image[PINS - g90fw.BASE:][:0x60])               # power_on() has put a stub there
        self.h.u.ctl_remove_cache(PINS, PINS + 0x60)
        self.h.call(PINS, 0)                                     # as at power-on
        self.h.write(CAT + 12, struct.pack("<I", CONTROL))
        self.set(down, 0)
        self.before = self.h.read(GPIOC, 8), self.h.word(CAT + 12), stored(self.d)

    def set(self, down, ms):
        self.now += ms
        self.d.polls = 0                                         # it may stay open as long as this goes on
        self.h.write(GPIOC + 8, struct.pack("<I", 0xFFFF & ~(down << 10)))
        self.h.write(TICKS, struct.pack("<I", self.now))

    def contacts(self, down, ms=60):
        return lambda: self.set(down, ms)

    def page(self, *acts):
        """The screen after each of them."""
        return self.d.system(go("Side Jack"), OPEN, *acts, EXIT, CLOSE)[2:-1]


def contact(picture, which):
    """(is it closed, the line below it)"""
    y = 48 + 25 * which
    assert text(picture, 3, y, 9)[0] == f"Contact {which + 1}"
    word, (ink,), papers = text(picture, 100, y, 6)
    assert (word, ink, papers[0]) in (("CLOSED", BLACK, GREEN), ("open  ", 0x9492, BLACK))
    return word == "CLOSED", text(picture, 3, y + 15, 26, SMALL)[0].rstrip()


def test_the_line_in_the_menu():
    p = page(desk().system(go("Side Jack"), knob(3), knob(-1), CLOSE)[-1])
    assert p.lines[p.at] == ("Side Jack", "Test")
    assert " ".join(t for t, _ in p.help) == "Tests a key in the jack on the side. Open this first, then plug the key in."


def test_what_it_shows():
    j = Jack()
    seen = j.page(j.contacts(0), j.contacts(1), j.contacts(1, 500), j.contacts(0, 58), j.contacts(2, 200), j.contacts(3), j.contacts(1), j.contacts(0, 100))
    got = [(contact(p, 0), contact(p, 1)) for p in seen]
    nothing = False, ""
    assert got[0] == (nothing, nothing) and got[1] == ((True, "Closed: 1"), nothing) and got[2] == got[1]
    assert got[3] == ((False, "Closed: 1. Last: 558 ms"), nothing)
    assert [(a[0], b[0]) for a, b in got[4:]] == [(False, True), (True, True), (True, False), (False, False)]
    assert got[-1] == ((False, "Closed: 2. Last: 160 ms"), (False, "Closed: 1. Last: 120 ms"))
    lines = [text(seen[0], 2, y, 26, SMALL)[0].rstrip() for y in (18, 27, 36, 100)]
    assert text(seen[0], 3, 0, 14)[0] == "Side Jack Test" and keys(seen[0]) == "- - EXIT -"
    assert lines == ["Plug in your key and press", "it. Nothing is sent, and", "CAT is off on this page.", "Unplug it before you EXIT."]


def test_a_dit_that_is_shorter_than_a_redraw_counts():
    """It looks all the time, and draws 20 times a second at most."""
    j = Jack()
    dit = lambda: [f for _ in range(5) for f in (j.contacts(1, 5), j.contacts(0, 5))]
    assert contact(j.page(j.contacts(0), *dit(), j.contacts(0))[-1], 0) == (False, "Closed: 5. Last: 5 ms")


def test_the_highest_numbers_fit():
    j = Jack()
    picture = j.page(j.contacts(0), *[f for _ in range(1010) for f in (j.contacts(1, 1), j.contacts(0, 1))], j.contacts(1), j.contacts(0, 20000))[-1]
    assert contact(picture, 0) == (False, "Closed: 999. Last: 9999 ms") and not picture[60:76, 159:].any()


def test_the_pins_are_inputs_only_while_it_is_open():
    j, seen = Jack(), []
    look = lambda: seen.append((j.h.read(GPIOC, 8), j.h.word(GPIOC + 0x10) & 0xFFFF, j.h.word(CAT + 12)))
    high = lambda registers: struct.unpack("<2I", registers)[1] >> 8 & 0xFF
    assert high(j.before[0]) == 0x8B                             # what stock makes of them: PC10 an output, PC11 listens
    j.page(look, j.contacts(3), look, j.contacts(0), look)
    assert len(seen) == 3 and all(high(r) == 0x88 for r, _, _ in seen)            # inputs with a pull-up
    assert all(control == CONTROL & ~LISTENS for _, _, control in seen)           # so what the key does is no command
    others = lambda registers: (registers[:5], registers[6:])
    assert all(others(r) == others(j.before[0]) for r, _, _ in seen)
    assert (j.h.read(GPIOC, 8), j.h.word(CAT + 12)) == j.before[:2] and stored(j.d) == j.before[2]


@pytest.mark.parametrize("down", (1, 2, 3))
@pytest.mark.parametrize("key", (EXIT, CLOSE))
def test_it_does_not_close_with_the_key_down(down, key):
    """PC10 sends high again then, against the ground of the key."""
    j = Jack()
    seen = j.d.system(go("Side Jack"), OPEN, j.contacts(down), key, j.contacts(down), key, j.contacts(0), key, CLOSE)[2:-1]
    warning = [text(p, 2, 100, 26, SMALL) for p in seen]
    assert [(w.strip(), inks) for w, inks, _ in warning[:2]] == [("Unplug it before you EXIT.", {LIGHT}), ("First unplug the key.", {AMBER})]
    assert [contact(p, 0)[0] for p in seen[:4]] == [bool(down & 1)] * 4
    assert (j.h.read(GPIOC, 8), j.h.word(CAT + 12)) == j.before[:2]


def test_a_key_that_is_down_from_the_start():
    """Or a plug with two contacts only, which connects one of ours to ground."""
    j = Jack(2)
    seen = j.page(j.contacts(2), j.contacts(2), j.contacts(0))
    assert [contact(p, 1)[0] for p in seen] == [True, True, False]


def test_afterwards_the_menu_goes_on():
    j = Jack()
    seen = j.d.system(go("Side Jack"), OPEN, EXIT, dial(1), CLOSE)
    assert marked(seen[2]) == ("Side Jack", "Test") and marked(seen[3])[0] == "Version" and (seen[0] == seen[2]).all()
    assert j.h.read(SETTINGS, 0x60) == j.before[2][1] and np.count_nonzero(seen[1] != seen[2])
