"""Dim After: the light goes down when nothing is touched, and is back before the radio has seen the key."""
import struct

import pytest
from emu import Head
from screen import page
from test_keyer import HEAD
from test_menu import CLOSE, desk, go, knob

DIM_AFTER, HANDS, TICKS, REPLY = 0x20008949, 0x20008950, 0x200055D4, 0x20005680
PERIOD, WIDTH, LIGHT, LOCK = 0x4000082C, 0x40000840, 0x08013130, 0x0800A94C
TIMER, COUNTS_DOWN, POPUP_MS = 0x08009034, 0x08009038, 0x200071BC
CHOICES = {0: None, 1: 15, 2: 30, 3: 60, 4: 120, 5: 300, 6: 600, 7: None, 255: None}
TOUCHES = {"a button": (Head.KEYS, 0x84), "the microphone": (Head.KEYS, 0x400), "volume": (0x200003B4, 1), "filter": (0x20000390, -1),
           "dial": (0x2000036C, 1), "transmitting": (REPLY, 1 << 30)}


class Lamp:
    """The timer interrupt from where the light is looked after until its next call, every half ms."""

    def __init__(self, choice, bright=80, start=0):
        self.h = h = Head(*HEAD)
        h.write(DIM_AFTER, bytes([choice])), h.write(PERIOD, struct.pack("<H", 999)), h.write(HANDS, bytes(8))
        h.write(0x2000800C, bright), h.call(LIGHT, bright), h.write(REPLY, 0)
        self.at(start), h.write(HANDS, start & 0xFFFFFFFF)
        self.full = self.width

    @property
    def width(self):
        return struct.unpack("<H", self.h.read(WIDTH, 2))[0]

    def at(self, ticks):
        self.now = ticks & 0xFFFFFFFF
        self.h.write(TICKS, self.now)

    def look(self, ticks=1):
        self.h.run_code(TIMER, COUNTS_DOWN, self.h.stack)
        self.at(self.now + ticks)
        return self.width

    def until(self, seconds, step=1000):
        """Look now and then until so much time has gone by."""
        left = round(2000 * seconds)
        while left > 0:
            self.look(min(step, left))
            left -= step
        return self.look(0)


@pytest.mark.parametrize("choice,seconds", CHOICES.items())
def test_the_light_goes_down_after_the_time(choice, seconds):
    lamp = Lamp(choice)
    assert lamp.full == 999 * 80 // 125
    if seconds is None:
        assert lamp.until(1300, 20000) == lamp.full
        return
    assert lamp.until(seconds) == lamp.full
    assert lamp.full * 0.5 < lamp.until(0.5, 100) < lamp.full * 0.6
    assert lamp.until(0.5, 100) == 999 * 10 // 125 == lamp.until(2000, 100000)           # as low as stock's own 10 %


def test_it_goes_down_smoothly():
    lamp = Lamp(1, 100)
    lamp.until(15)
    seen = [lamp.look() for _ in range(2100)]
    steps = [a - b for a, b in zip(seen, seen[1:])]
    assert min(steps) == 0 and max(steps) == 1 and seen[-1] == 79


@pytest.mark.parametrize("bright", [10, 11, 50, 100])
def test_a_dark_screen_does_not_get_brighter(bright):
    lamp = Lamp(1, bright)
    assert lamp.full == 999 * bright // 125
    widths = {lamp.width}
    for _ in range(5):                                           # LOCK's steps go below 10 % if the brightest one is dark
        lamp.h.call(LOCK)
        before = lamp.width
        widths.add(before)
        lamp.h.write(Head.KEYS, 0x84), lamp.look(), lamp.h.write(Head.KEYS, 0)
        assert lamp.until(20) == min(before, 79)
        lamp.h.write(Head.KEYS, 0x84)
        assert lamp.look() == before
    assert min(widths) < 79 or bright == 100


@pytest.mark.parametrize("what", TOUCHES)
@pytest.mark.parametrize("seconds", [15.4, 40])
def test_any_touch_brings_it_back_at_once(what, seconds):
    lamp = Lamp(1)
    assert lamp.until(seconds) < lamp.full
    at, value = TOUCHES[what]
    before = lamp.h.word(at)
    lamp.h.write(at, value)
    assert lamp.look() == lamp.full
    lamp.h.write(at, before)                                     # let go, or the main loop has counted the click
    lamp.look()
    assert lamp.until(14.9) == lamp.full and lamp.until(2) < lamp.full


@pytest.mark.parametrize("what", ["a button", "transmitting"])
def test_it_stays_while_a_key_is_held(what):
    lamp = Lamp(1)
    lamp.h.write(*TOUCHES[what])
    assert lamp.until(100, 5000) == lamp.full
    lamp.h.write(TOUCHES[what][0], 0)
    assert lamp.until(14.9) == lamp.full and lamp.until(2) < lamp.full


def test_a_click_that_nobody_has_counted_is_one_touch():
    """Some pages do not look at all of the knobs."""
    lamp = Lamp(1)
    lamp.h.write(*TOUCHES["volume"])
    lamp.look()
    assert lamp.until(14.9) == lamp.full and lamp.until(3) < lamp.full


def test_the_clock_goes_round():
    """After 25 days. One moment late or early does not matter, but the light must not stay down or up."""
    lamp = Lamp(1, start=-20000)
    assert lamp.until(14.9) == lamp.full and lamp.until(2) < lamp.full
    lamp.h.write(*TOUCHES["dial"])
    assert lamp.look() == lamp.full


def test_the_lock_key_finds_the_step_that_was_there():
    seen = []
    for wait in (0, 20):
        lamp = Lamp(1)
        steps = []
        for _ in range(6):
            lamp.until(wait)
            lamp.h.write(Head.KEYS, 0x21), lamp.look()
            lamp.h.call(LOCK), lamp.look()
            steps.append(lamp.width)
            lamp.h.write(Head.KEYS, 0), lamp.look()
        seen.append(steps)
    assert seen[0] == seen[1] and len(set(seen[0])) == 5


def test_the_first_touch_does_what_it_always_does():
    d = desk()
    d.h.write(HANDS, bytes([0] * 6 + [0, 1]))                    # the light is down
    d.press(0x84)
    assert d.h.word(0x200071B0) == 1 and d.h.word(POPUP_MS) > 1000            # the window of POW is open


def test_stocks_own_times_still_count_down():
    lamp = Lamp(0)
    lamp.h.write(POPUP_MS, 100)
    for left in (99, 98, 97):
        lamp.look()
        assert lamp.h.word(POPUP_MS) == left


def test_it_is_chosen_in_the_menu():
    d = desk()
    values = [page(p).lines[page(p).at] for p in d.system(go("Dim After"), *[knob(1)] * 7, CLOSE)]
    assert values == [("Dim After", v) for v in ("Off", "15 s", "30 s", "1 min", "2 min", "5 min", "10 min", "Off")]
