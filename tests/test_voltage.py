"""The supply voltage at the top right of the screen: its colour, from a sample in the main unit to the pixels of the head."""
import random
import struct

import numpy as np
import pytest
from emu import Head, Machine
from test_keyer import HEAD, MAIN
from test_volume import Main

WHITE, AMBER, RED = 0xFFFFFF, 0x00BFFF, 0x4040FF
FRAME_MS = 43
SECOND = 1000 // FRAME_MS + 1
WITHOUT = tuple(p for p in HEAD if p != "voltage-head")


def frame(volts):
    """The start of what the main unit's own code sends for a voltage at its converter, which reads 1/8 of it with 3.3 V = 4096."""
    m = Machine(*MAIN)
    m.returns(0, 0x08007020, 0x080073D4)                         # the serial port
    m.returns(1, 0x08012504)
    m.write(0x200016A0, struct.pack("<H", round(volts / 8 / 3.3 * 4096) + 1))
    m.call(0x0800E31C), m.call(0x0800E65C)
    return m.read(0x2000D7F0, 12)


def screen(h, data, n):
    for _ in range(n):
        h.write(0x20005678, data)
        h.write(0x20000334, b"\1")
        h.call(0x0800C170)
    return h.lcd.copy()


@pytest.mark.parametrize("volts,colour", [(13.8, WHITE), (12.0, WHITE), (11.9, AMBER), (11.5, AMBER), (11.4, RED), (10.5, RED)])
def test_the_number_has_its_colour_and_nothing_else_changes(volts, colour):
    data = frame(volts)
    assert data[3] == round(volts * 10)
    ours, stock = screen(Head(*HEAD), data, 6 * SECOND), Head(*WITHOUT)
    before = screen(stock, data, 6 * SECOND)
    other = screen(stock, data[:3] + bytes([data[3] ^ 0x3F]) + data[4:], 1)
    y, x = np.nonzero((before != other)[:20])                    # that is where stock prints this byte
    assert len(x) >= 10 and x.min() >= 131 and y.max() <= 8
    place = np.zeros(ours.shape, bool)
    place[2:9, 131:160] = True
    assert (ours[~place] == before[~place]).all()
    lit = before[place] > 0
    assert lit.sum() > 40 and ((ours[place] > 0) == lit).all()   # the same digits
    full = (colour >> 19 & 31) << 11 | (colour >> 10 & 63) << 5 | (colour >> 3 & 31)
    assert (ours[place][before[place] == 0xFFFF] == full).all() and (before[place] == 0xFFFF).sum() > 20


class Supply:
    """The colour that the hook chooses, frame by frame."""

    def __init__(self):
        self.h, self.colour = Head(*HEAD), None
        self.h.stub(0x080153E0, 0x080153E0, lambda colour, *_: setattr(self, "colour", colour))
        self.h.u.ctl_flush_tb()                                  # it may have run already

    def run(self, volts, seconds, transmitting=False):
        """`volts` is a number or a function. Returns the colours, without repeats."""
        seen = []
        for _ in range(round(seconds * 1000 / FRAME_MS)):
            v = volts() if callable(volts) else volts
            self.h.write(0x20005678, struct.pack("<III", round(v * 10) << 24 | 0xA0C8, 0x01810010, transmitting << 30))
            self.h.call("voltage_colour")
            if not seen or seen[-1] != self.colour:
                seen.append(self.colour)
        return seen


def test_it_takes_about_two_seconds_and_comes_back_with_a_margin():
    s = Supply()
    assert s.run(12.6, 5) == [WHITE] and s.run(11.8, 1.9) == [WHITE] and s.run(11.8, 0.3)[-1] == AMBER
    assert s.run(12.1, 20) == [AMBER] and s.run(12.2, 3) == [AMBER, WHITE]
    assert s.run(11.0, 10) == [WHITE, AMBER, RED]
    assert s.run(11.6, 20) == [RED] and s.run(11.7, 20) == [RED, AMBER] and s.run(13.8, 5) == [AMBER, WHITE]


def test_the_sag_while_transmitting_does_not_count():
    s = Supply()
    assert s.run(12.4, 3) == [WHITE] and s.run(10.6, 60, True) == [WHITE]
    assert s.run(11.2, 0.5) == [WHITE] and s.run(12.3, 5) == [WHITE]                      # still recovering just after
    for _ in range(100):                                         # CW: back to receiving between the letters
        assert s.run(10.8, 0.4, True) == [WHITE] and s.run(11.3, 0.3) == [WHITE]
    assert s.run(11.7, 4) == [WHITE, AMBER] and s.run(10.6, 10, True) == [AMBER]          # a warning stays while transmitting


def test_the_main_unit_marks_the_frames_of_a_transmission():
    m = Main()
    for paddle, transmitting in ((0xFF, True), (0, False)):
        m.key(paddle, transmitting)
        m.passes()
        assert (m.word(0x2000D7F8) >> 30 & 1) == transmitting


@pytest.mark.parametrize("limit", [12.0, 11.5])
def test_it_does_not_flicker_at_a_limit(limit):
    s, rng = Supply(), random.Random(int(limit * 10))
    s.run(limit + 0.05, 10)
    seen = s.run(lambda: limit - 0.05 + rng.choice((-0.1, 0, 0, 0.1)), 300)
    assert len(seen) <= 2


def test_single_bad_samples_and_a_missing_main_unit_are_ignored():
    s, rng = Supply(), random.Random(1)
    assert s.run(0, 10) == [WHITE]                               # nothing has arrived yet
    assert s.run(lambda: 9.0 if rng.random() < 0.2 else 12.8, 120) == [WHITE]


def test_our_ram_is_free_and_cleared():
    h = Head(*HEAD)
    assert h.word(0x08011864) == 0x20008860                      # start-up clears up to here; keyer-head and volume-head use up to 5d
    before = h.read(0x20008858, 6)
    h.write(0x20005678, struct.pack("<III", 110 << 24, 0, 0))
    for _ in range(100):
        h.call("voltage_colour")
    assert h.read(0x20008858, 6) == before and h.read(0x2000885E, 2) != b"\0\0"
