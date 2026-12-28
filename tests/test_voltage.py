"""The supply voltage at the top right of the screen: its colour, from a sample in the main unit to the pixels of the head."""
import random
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_R3, UC_HOOK_CODE, Head, Machine
from screen import page
from test_head import head, power_cycle, sent_edges
from test_keyer import HEAD, MAIN
from test_menu import CLOSE, desk, go, knob
from test_volume import Main

WHITE, AMBER, RED = 0xFFFFFF, 0x00BFFF, 0x4040FF
FRAME_MS = 85                                                    # test_power.py has seen it
SECOND = 1000 // FRAME_MS + 1
OLD_LOOK = tuple(p for p in HEAD if p != "usual-head")          # which moves it: test_usual.py
WITHOUT = tuple(p for p in OLD_LOOK if p not in ("voltage-head", "cwview-head", "tuner-head", "scroll-head", "vfo-head", "menu-head"))    # it needs it
OURS = SETTINGS + 0x5C                                           # a byte each for the filter mode, the battery and the debounce time
LIFEPO4, LI_ION, LEAD, OFF = range(4)
CLOSE = 0x21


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
    ours, stock = screen(Head(*OLD_LOOK), data, 10 * SECOND), Head(*WITHOUT)
    before = screen(stock, data, 10 * SECOND)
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

    def __init__(self, battery=LIFEPO4):
        self.h, self.colour = Head(*HEAD), None
        self.h.write(OURS + 1, bytes([battery]))
        self.h.stub(0x080153E0, 0x080153E0, lambda colour, *_: setattr(self, "colour", colour))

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


def test_it_takes_about_four_seconds_and_comes_back_with_a_margin():
    s = Supply()
    assert s.run(12.6, 5) == [WHITE] and s.run(11.8, 3.8) == [WHITE] and s.run(11.8, 0.5)[-1] == AMBER
    assert s.run(12.1, 20) == [AMBER] and s.run(12.2, 5) == [AMBER, WHITE]
    assert s.run(11.0, 10) == [WHITE, AMBER, RED]
    assert s.run(11.6, 20) == [RED] and s.run(11.7, 20) == [RED, AMBER] and s.run(13.8, 5) == [AMBER, WHITE]


@pytest.mark.parametrize("battery,amber,red", [(LIFEPO4, 12.0, 11.5), (LI_ION, 11.1, 10.8), (LEAD, 12.2, 11.8), (255, 12.0, 11.5)])
def test_every_battery_has_its_limits(battery, amber, red):
    s = Supply(battery)
    assert s.run(13.6, 5) == [WHITE] == s.run(amber, 5) and s.run(amber - 0.1, 5) == [WHITE, AMBER]
    assert s.run(red, 5) == [AMBER] and s.run(red - 0.1, 5) == [AMBER, RED] and s.run(13.6, 10) == [RED, AMBER, WHITE]


def test_no_colours_without_a_battery():
    assert Supply(OFF).run(10.5, 60) == [WHITE]


def test_the_sag_while_transmitting_does_not_count():
    s = Supply()
    assert s.run(12.4, 3) == [WHITE] and s.run(10.6, 60, True) == [WHITE]
    assert s.run(11.2, 0.5) == [WHITE] and s.run(12.3, 5) == [WHITE]                      # still recovering just after
    for _ in range(100):                                         # CW: back to receiving between the letters
        assert s.run(10.8, 0.4, True) == [WHITE] and s.run(11.3, 0.3) == [WHITE]
    assert s.run(11.7, 5) == [WHITE, AMBER] and s.run(10.6, 10, True) == [AMBER]          # a warning stays while transmitting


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
    assert h.word(0x08009518) == 0x20008968                      # the heap starts here; keyer-head and volume-head use up to 5d, button-head 60
                                                                 # to 63, 64 to 73 are free, peak-head 74, autotune-head 75, power-head 76, license-head 77, dial-head 78 to 7f,
                                                                 # saved-head 80 to ff, notch-head 8900 to 1b, menu-head 1c to 2b,
                                                                 # vfo-head 2c to 47, saved-head 48 to 4f, dim-head 50 to 57
    before = h.read(0x20008858, 6)
    h.write(0x20005678, struct.pack("<III", 110 << 24, 0, 0))
    for _ in range(100):
        h.call("voltage_colour")
    assert h.read(0x20008858, 6) == before and h.read(0x2000885E, 2) != b"\0\0"
    h.write(0x20008850, b"\xaa" * 0x120)
    h.run_code(0x08011818, 0x08011842)                           # from reset until main
    assert h.read(0x20008850, 0x120) == bytes(0x118) + b"\xaa" * 8


# ---- choosing the battery ----

def test_the_battery_is_chosen_in_the_system_menu():
    h = Head(*HEAD)
    h.write(OURS, 1)                                             # filter mode "Simple"
    seen = h.system_menu("Battery", "look", ("turn", 1), "look", ("turn", 1), "look", ("turn", 1), "look", ("turn", 1), "look", ("turn", -2), "look", CLOSE)
    assert h.read(OURS, 4) == bytes([1, LEAD, 0, 0])
    assert [page(p).lines[0][1] for p in seen] == ["LiFePO4", "Li-ion 3S", "Lead-acid", "Off", "LiFePO4", "Lead-acid"]


@pytest.mark.parametrize("before,clicks", [(0, 1), (0, 5), (1, -1), (2, -1)])
def test_the_filter_mode_is_chosen_beside_it(before, clicks):
    h = Head(*HEAD)
    h.write(OURS, bytes([before, LEAD, 0, 0]))
    h.system_menu("Filter Mode", ("turn", clicks), CLOSE)
    assert h.read(OURS, 4) == bytes([(before + clicks) % 3, LEAD, 0, 0])


def test_a_new_battery_starts_from_white():
    s = Supply(LEAD)
    assert s.run(11.7, 10) == [WHITE, AMBER, RED]
    s.h.system_menu("Battery", ("turn", -1), CLOSE)               # Li-ion
    assert s.h.read(OURS + 1, 1)[0] == LI_ION and s.run(11.7, 10) == [WHITE]


def test_the_battery_survives_a_power_cycle():
    m = head(*HEAD, simple=LI_ION << 8 | 1)
    m.write(SETTINGS, struct.pack("<h", -0x55AB))
    assert power_cycle(m, *HEAD).read(OURS, 2) == bytes([1, LI_ION])


def test_the_choice_does_not_reach_the_main_unit():
    """The frame ends with a CRC in the place of our bytes."""
    frames = []
    for battery in (LIFEPO4, OFF):
        m = head(*HEAD)
        m.write(OURS + 1, bytes([battery]))
        frames.append(sent_edges(m)[2])
    assert frames[0] == frames[1]


# ---- less power from a low battery ----

POW, LOW_POWER, WATTS, POPUP_TIME, DIAL_FUNCTION = 0x84, 0x2000894A, SETTINGS + 0x2C, 0x200071BC, 0x200071B0


class Low(Supply):
    def __init__(self, limit, watts=20, battery=LIFEPO4):
        super().__init__(battery)
        self.h.write(LOW_POWER, bytes([limit])), self.h.write(WATTS, bytes([watts]))

    @property
    def sent(self):
        """The power in a frame to the main unit, built by the head's own code."""
        self.h.write(0x20007604, self.h.read(SETTINGS, 0x60))
        self.h.call("before_crc")
        frame, want = self.h.read(0x20007604, 0x54), self.h.read(SETTINGS, 0x54)
        assert [i for i in range(0x54) if frame[i] != want[i] and i not in (0x2C, 0x37, 0x35)] == []
        return frame[0x2C]


@pytest.mark.parametrize("limit,watts,low", [(5, 20, 5), (5, 5, 5), (5, 3, 3), (1, 20, 1), (20, 20, 20), (0, 20, 20), (255, 20, 20), (21, 20, 20)])
def test_a_low_battery_sends_less(limit, watts, low):
    s = Low(limit, watts)
    assert s.run(13.2, 5) == [WHITE] and s.sent == watts
    assert s.run(11.7, 5)[-1] == AMBER and s.sent == watts
    assert s.run(11.3, 5)[-1] == RED and s.sent == low
    assert s.h.read(WATTS, 1)[0] == watts                        # what was set stays


def test_the_full_power_comes_back_with_a_good_battery_only():
    s = Low(5)
    s.run(11.3, 10)
    assert s.sent == 5
    assert s.run(11.8, 20)[-1] == AMBER and s.sent == 5          # it has only recovered a little
    assert s.run(11.3, 10)[-1] == RED and s.sent == 5
    assert s.run(13.3, 10)[-1] == WHITE and s.sent == 20
    s.run(11.8, 10)
    assert s.sent == 20                                          # amber on the way down is no reason yet


def test_it_does_not_change_while_transmitting():
    s = Low(5)
    s.run(12.5, 3)
    assert s.run(10.8, 60, True) == [WHITE] and s.sent == 20
    s.run(11.3, 12)
    assert s.sent == 5 and s.run(13.8, 30, True) == [RED] and s.sent == 5


def test_another_battery_starts_again():
    s = Low(5)
    s.run(11.3, 10)
    s.h.call(s.h.word(s.h.syms["battery_type"] + 12) & ~1, 0, LI_ION)
    assert s.sent == 20 and s.run(11.3, 20) == [WHITE] and s.sent == 20
    s.h.call(s.h.word(s.h.syms["battery_type"] + 12) & ~1, 0, OFF)
    assert s.run(10.5, 60) == [WHITE] and s.sent == 20


def desk_with(limit, volts=11.3, seconds=12):
    d = desk()
    d.h.write(LOW_POWER, bytes([limit])), d.h.write(WATTS, bytes([20]))
    d.told = []
    d.h.u.hook_add(UC_HOOK_CODE, lambda uc, *_: d.told.append((d.h.text(uc.reg_read(UC_ARM_REG_R1)), d.h.text(uc.reg_read(UC_ARM_REG_R2)),
                                                               uc.reg_read(UC_ARM_REG_R3))), begin=0x08009A54, end=0x08009A54)
    screen(d.h, frame(volts), seconds * SECOND)
    return d


def test_the_radio_says_so_once():
    d = desk_with(5)
    assert d.told == []
    before, freq = d.h.lcd.copy(), d.freq
    d.passes(3)
    assert d.told == [("LOW BATT", "MAX %dW", 5)] and 7900 < d.h.word(POPUP_TIME) <= 8000 and d.h.word(DIAL_FUNCTION) == 0
    y, x = np.nonzero(d.h.lcd != before)
    assert x.min() >= 106 and y.min() >= 23 and y.max() <= 50    # where stock has all of its windows
    d.h.write(POPUP_TIME, 5), d.passes(3)
    screen(d.h, frame(11.3), 10), d.passes(20)
    assert len(d.told) == 1 and d.freq == freq and (d.h.lcd[20:52, 100:] == before[20:52, 100:]).all()


@pytest.mark.parametrize("limit,volts", [(0, 11.3), (20, 11.3), (5, 11.7), (5, 12.5)])
def test_it_says_nothing_if_nothing_changes(limit, volts):
    d = desk_with(limit, volts)
    d.passes(5)
    assert d.told == []


def test_it_waits_until_nobody_is_in_the_middle_of_something():
    d = desk_with(5, seconds=0)
    d.press(POW)
    screen(d.h, frame(11.3), 12 * SECOND), d.passes(5)
    assert [title for title, *_ in d.told] == ["POWER"] and d.h.word(DIAL_FUNCTION) == 1
    d.h.write(POPUP_TIME, 0), d.passes(5)
    assert [title for title, *_ in d.told] == ["POWER", "LOW BATT"]


@pytest.mark.parametrize("limit,volts,text", [(5, 11.3, (20, "%d>%dW")), (5, 13.0, (20, "%dW")), (0, 11.3, (20, "%dW")), (20, 11.3, (20, "%dW"))])
def test_the_power_window_shows_both(limit, volts, text):
    d = desk_with(limit, volts)
    d.press(POW)
    assert d.told[-1] == ("POWER", text[1], text[0])
    d.turn(0), d.h.turn("filter", -17), d.passes(2)
    assert d.h.read(WATTS, 1)[0] in (3, 20)


def test_the_menu_wants_a_battery_first():
    d = desk()
    low, = d.system(go("Low Batt Power"), CLOSE)
    d.system(go("Battery"), knob(-1), CLOSE)
    off, = d.system(go("Low Batt Power"), CLOSE)
    assert [text for text, _ in page(off).help][:2] == [text for text, _ in page(low).help] and page(off).help[-1][0] == "Set Battery first"
