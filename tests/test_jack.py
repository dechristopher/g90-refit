"""System menu, CW: Side Jack, and Jack Test, the page that shows what a key in that jack does. test_side_jack.py has the keying."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_SP, g90fw
from screen import AMBER, BLACK, GREEN, LARGE, LIGHT, SMALL, keys, page, text
from test_menu import CLOSE, desk, dial, go, knob, marked, stored

PINS, GPIOC, CAT, TICKS, EXIT, OPEN = 0x0801315C, 0x40011000, 0x40004800, 0x200055D4, 0x24, 0x101
KIND = 0x20008880 + 126                                          # what is saved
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
        """The timer goes on meanwhile: a tick every half ms."""
        self.d.polls = 0                                         # it may stay open as long as this goes on
        self.h.write(GPIOC + 8, struct.pack("<I", 0xFFFF & ~(down << 10)))
        self.now += ms
        self.h.write(TICKS, struct.pack("<I", int(2 * self.now)))
        for _ in range(min(int(2 * ms), 120)):
            self.h.interrupt("link", stack=(self.h.u.reg_read(UC_ARM_REG_SP) or self.h.stack) - 0x100 & ~7)

    def contacts(self, down, ms=60):
        return lambda: self.set(down, ms)

    def page(self, *acts):
        """The screen after each of them."""
        return self.d.system(go("Jack Test"), OPEN, *acts, EXIT, CLOSE)[2:-1]


def contact(picture, which):
    """(is it closed, the line below it)"""
    y = 48 + 25 * which
    assert text(picture, 3, y, 9)[0] == f"Contact {which + 1}"
    word, (ink,), papers = text(picture, 100, y, 6)
    assert (word, ink, papers[0]) in (("CLOSED", BLACK, GREEN), ("open  ", 0x9492, BLACK))
    return word == "CLOSED", text(picture, 3, y + 15, 26, SMALL)[0].rstrip()


def test_the_lines_in_the_menu():
    seen = [page(p) for p in desk().system(go("Side Jack"), knob(1), knob(1), knob(1), dial(1), knob(1), CLOSE)]
    assert [p.lines[p.at] for p in seen] == [("Side Jack", "CAT"), ("Side Jack", "Paddle"), ("Side Jack", "Straight"), ("Side Jack", "CAT"),
                                             ("Jack Test", "Open"), ("Jack Test", "Open")]
    assert [" ".join(t for t, _ in p.help) for p in (*seen[:3], seen[4])] == [
        "What the side jack is for: a computer, for CAT", "What the side jack is for: a second paddle. Set this before you plug it in",
        "What the side jack is for: a straight key or bug. Set this before you plug it in",
        "Counts the presses and bounces of a key in the side jack. Sends nothing."]


@pytest.mark.parametrize("saved,shown", ((0, "CAT"), (1, "Paddle"), (2, "Straight"), (3, "CAT"), (255, "CAT")))
def test_what_is_saved(saved, shown):
    """255: never. It is one byte of ours, and nothing else changes."""
    d = desk()
    d.h.write(KIND, bytes([saved]))
    assert marked(d.system(go("Side Jack"), CLOSE)[0]) == ("Side Jack", shown)
    before = stored(d), d.h.read(0x20008880, 0x80)
    d.system(go("Side Jack"), knob(-2), knob(1), CLOSE)
    after = d.h.read(0x20008880, 0x80)
    assert after[126] == (("CAT", "Paddle", "Straight").index(shown) - 1) % 3 and stored(d)[1] == before[0][1]
    assert after[:126] + after[127:] == before[1][:126] + before[1][127:]


def test_what_it_shows():
    j = Jack()
    seen = j.page(j.contacts(0), j.contacts(1), j.contacts(1, 500), j.contacts(0, 58), j.contacts(2, 200), j.contacts(3), j.contacts(1),
                  j.contacts(0, 100))
    got = [(contact(p, 0), contact(p, 1)) for p in seen]
    nothing, once = "0 presses, 0 bounces", "1 press, 0 bounces"
    assert got[0] == ((False, nothing), (False, nothing)) and got[1] == ((True, once), (False, nothing)) and got[2] == got[1]
    assert got[3] == ((False, once), (False, nothing))
    assert [(a[0], b[0]) for a, b in got[4:]] == [(False, True), (True, True), (True, False), (False, False)]
    assert got[-1] == ((False, "2 presses, 0 bounces"), (False, once))
    lines = [text(seen[0], 2, y, 26, SMALL)[0].rstrip() for y in (18, 27, 36, 100)]
    assert text(seen[0], 3, 0, 14)[0] == "Side Jack Test" and keys(seen[0]) == "- - EXIT -"
    assert lines == ["Plug in your key and press", "it. Nothing is sent, and", "CAT is off on this page.", "Unplug it before you EXIT."]


@pytest.mark.parametrize("apart,presses,bounces", ((2, 1, 4), (9, 1, 4), (10, 5, 0), (30, 5, 0)))
def test_a_contact_that_opens_for_less_than_10_ms_has_bounced(apart, presses, bounces):
    """It looks all the time, and draws 20 times a second at most."""
    j = Jack()
    closed = [f for _ in range(5) for f in (j.contacts(1, apart), j.contacts(0, 3))]
    s = lambda n, what, more: f"{n} {what}" + more * (n != 1)
    assert contact(j.page(j.contacts(0), *closed, j.contacts(0))[-1], 0) == (False, f"{s(presses, 'press', 'es')}, {s(bounces, 'bounce', 's')}")


def test_one_bounce():
    j = Jack()
    assert contact(j.page(j.contacts(0), j.contacts(1), j.contacts(0, 40), j.contacts(1, 1), j.contacts(0))[-1], 0) == (False, "1 press, 1 bounce")


def test_the_highest_numbers_fit():
    j = Jack()
    often = lambda ms, times: [f for _ in range(times) for f in (j.contacts(1, ms), j.contacts(0, 0.5))]
    picture = j.page(j.contacts(0), *often(20, 1010), j.contacts(0))[-1]
    assert contact(picture, 0) == (False, "999 presses, 0 bounces")
    j = Jack()
    picture = j.page(j.contacts(0), *often(20, 1), *often(1, 100), j.contacts(0))[-1]
    assert contact(picture, 0) == (False, "1 press, 100 bounces") and not picture[60:76, 159:].any()


def test_the_pins_are_inputs_while_it_is_open_and_the_port_again_soon_after():
    j, seen = Jack(), []
    look = lambda: seen.append((j.h.read(GPIOC, 8), j.h.word(CAT + 12)))
    high = lambda registers: struct.unpack("<2I", registers)[1] >> 8 & 0xFF
    assert high(j.before[0]) == 0x8B                             # what stock makes of them: PC10 an output, PC11 listens
    j.page(j.contacts(0), look, j.contacts(3), look, j.contacts(0, 40), look)
    assert len(seen) == 3 and all(high(r) == 0x88 for r, _ in seen)               # inputs with a pull-up
    assert all(control == CONTROL & ~LISTENS for _, control in seen)              # so what the key does is no command
    others = lambda registers: (registers[:5], registers[6:])
    assert all(others(r) == others(j.before[0]) for r, _ in seen)
    look()
    j.set(0, 60)
    assert high(seen[3][0]) == 0x88
    assert (j.h.read(GPIOC, 8), j.h.word(CAT + 12)) == j.before[:2] and stored(j.d) == j.before[2]


@pytest.mark.parametrize("down", (1, 2, 3))
@pytest.mark.parametrize("key", (EXIT, CLOSE))
def test_it_does_not_close_with_the_key_down(down, key):
    """PC10 would send high again then, against the ground of the key."""
    j = Jack()
    seen = j.d.system(go("Jack Test"), OPEN, j.contacts(down), key, j.contacts(down), key, j.contacts(0), key, CLOSE)[2:-1]
    warning = [text(p, 2, 100, 26, SMALL) for p in seen]
    assert [(w.strip(), inks) for w, inks, _ in warning[:2]] == [("Unplug it before you EXIT.", {LIGHT}), ("First unplug the key.", {AMBER})]
    assert [contact(p, 0)[0] for p in seen[:4]] == [bool(down & 1)] * 4
    j.set(0, 60)
    assert (j.h.read(GPIOC, 8), j.h.word(CAT + 12)) == j.before[:2]


@pytest.mark.parametrize("kind", (1, 2))
def test_if_the_jack_is_for_a_key_it_may_stay_in(kind):
    j = Jack()
    j.h.write(KIND, bytes([kind]))
    seen = j.d.system(go("Jack Test"), OPEN, j.contacts(3), EXIT, CLOSE)
    assert not text(seen[2], 2, 100, 26, SMALL)[0].strip() and marked(seen[3])[0] == "Jack Test"
    j.set(0, 60)
    assert struct.unpack("<I", j.h.read(GPIOC + 4, 4))[0] >> 8 & 0xFF == 0x88


def test_a_key_that_is_down_from_the_start():
    """Or a plug with two contacts only, which connects one of ours to ground."""
    j = Jack(2)
    seen = j.page(j.contacts(2), j.contacts(2), j.contacts(0))
    assert [contact(p, 1) for p in seen] == [(True, "1 press, 0 bounces"), (True, "1 press, 0 bounces"), (False, "1 press, 0 bounces")]


def test_afterwards_the_menu_goes_on():
    j = Jack()
    seen = j.d.system(go("Jack Test"), OPEN, EXIT, dial(1), CLOSE)
    assert marked(seen[2]) == ("Jack Test", "Open") and marked(seen[3])[0] == "Iambic Mode" and (seen[0] == seen[2]).all()
    assert j.h.read(SETTINGS, 0x60) == j.before[2][1] and np.count_nonzero(seen[1] != seen[2])
