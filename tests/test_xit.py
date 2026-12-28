"""XIT: the head sets it, the main unit transmits there, and both pictures agree."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R5, UC_HOOK_CODE, Head, Machine
from test_head import line_at
from test_keyer import HEAD, MAIN
import test_zoom_main as zoom
from test_zoom_main import AM, CW, CWR, SPANS, SSB

DIAL, FUNC_KEY, TX_OK = 0x101, 0x21, 0x20000


class Desk:
    """The head with someone at the controls; its real main loop looks up keys and knobs."""

    def __init__(self, *patches, **kw):
        h = self.h = Head(*(patches or HEAD), **kw)
        self.shown = []
        h.call(0x0800D2B8)

    def passes(self, n=1):
        for _ in range(n):
            for _ in range(10):
                self.h.call(0x0800BFC4)                          # the 1 ms timer that measures how long a key is held
            self.h.call(0x0800D2B8)

    def press(self, key, passes=3):
        self.h.write(Head.KEYS, key), self.passes(passes)
        self.h.write(Head.KEYS, 0), self.passes(3)

    def hold(self, key):
        self.press(key, 110)

    def turn(self, steps):
        self.h.turn("dial", steps), self.passes(2)

    def menu(self, key, *acts, func=True):
        """FUNC, then hold a key that opens a menu, and do this in it: press a key, or (knob, clicks), or (key, knob, clicks) if the clicks
        come as the key is let go, or [a, b] for two knobs in the same pass, the dial last. Keys and knobs are set where the interrupts leave
        them, and the firmware reads them there. Returns the screen after each act but the last, which has to close it."""
        if not hasattr(self, "seen"):
            u, self.todo = self.h.u, None
            u.hook_add(UC_HOOK_CODE, self._poll, begin=0x08012EA4, end=0x08012EA4)
            for name in ("system_menu", "define_choice", "define_knob"):
                at = self.h.syms[name] & ~1
                u.hook_add(UC_HOOK_CODE, self._opened, begin=at, end=at)
            u.hook_add(UC_HOOK_CODE, self._opened, begin=0x0800BF96, end=0x0800BF96)           # POW is held; the menu can open that page, too
            u.hook_add(UC_HOOK_CODE, self._closed, begin=0x0800BCC0, end=0x0800BCC0)          # the main screen again
        self.acts, self.seen, self.polls, self.next = acts, [], 0, []
        if func:
            self.press(FUNC_KEY)
        self.hold(key)
        assert self.polls and self.todo is None, "it did not open"
        return self.seen

    def system(self, *acts):
        return self.menu(FUNC_KEY, *acts, func=False)

    def _opened(self, *_):
        assert self.todo is None, "a menu that nobody expected"
        self.todo, self.polls = [0], 0
        for act in self.acts:
            if callable(act):                                    # something happens outside the radio
                self.todo += [act, "look"]
            elif not isinstance(act, int) and act[0] == "go":
                self.todo += self._way(act[1]) + ["look"]
            else:
                self.todo += [act, 0, "look"] if isinstance(act, int) else [act[0], act[1:], "look"] if len(act) == 3 else [act, "look"]

    def _way(self, name):
        """From where the system menu opens to a topic, by the page of all topics, or to a line, with the dial from where its topic was left."""
        topic, inside, *lines = self.h.read(Head.PLACE, 2 + len(Head.TOPICS))
        to, = (n for n, (tab, names) in enumerate(Head.TOPICS.items()) if name == tab or name in names)
        way = [] if inside and topic == to and name not in Head.TOPICS else [0x24, 0] * inside + [("dial", to - topic), 0x12, 0]
        return way + ([] if name in Head.TOPICS else [("dial", list(Head.TOPICS.values())[to].index(name) - lines[to])])

    def _closed(self, *_):
        if self.todo is not None:
            assert self.todo == ["look"], "it closed too early"  # the last key closes it
            self.todo = None

    def _poll(self, uc, *_):
        if self.todo is None or uc.reg_read(UC_ARM_REG_R0) != 2:  # the main dial comes last
            return
        self.polls += 1
        assert self.polls < 4000, "the menu stays open"
        if self.next:
            self.h.turn(*self.next.pop())
        if self.polls % 4 or not self.todo:
            return
        act = self.todo.pop(0)
        if self.todo and self.todo[0] == "look" and not isinstance(act, int) and self.h.word(Head.KEYS):
            self.h.write(Head.KEYS, 0)
        if callable(act):
            act()
        elif act == "look":
            self.seen.append(self.h.lcd.copy())
        elif isinstance(act, int):
            self.h.write(Head.KEYS, act)
        elif isinstance(act, list):                              # the others have been read in this pass, but the dial has not
            self.h.turn(*act[0])
            self.next = act[1:]
        else:
            self.h.turn(*act)

    @property
    def rit(self):
        return struct.unpack("<h", self.h.read(SETTINGS + 0x54, 2))[0]

    @property
    def xit(self):
        twice = struct.unpack("<h", self.h.read(SETTINGS + 0x56, 2))[0]
        return 0 if twice & 1 else twice // 2

    @property
    def freq(self):
        return self.h.word(SETTINGS + 4)

    @property
    def may_transmit(self):
        return bool(self.h.word(SETTINGS + 0x24) & TX_OK)


def test_func_and_hold_the_dial():
    d = Desk()
    start = d.freq
    d.hold(DIAL), d.turn(40)
    assert (d.rit, d.xit, d.freq) == (40, 0, start)
    d.press(DIAL), d.turn(3)                                     # back to tuning
    assert (d.rit, d.xit) == (40, 0) and d.freq != start
    start = d.freq
    d.press(FUNC_KEY)
    assert d.h.read(0x200071A9, 1) == b"\1"
    d.hold(DIAL)
    assert d.h.read(0x200071A9, 1) == b"\0"                      # FUNC is used up, and letting go of the dial did nothing else
    d.turn(-120), d.turn(-7)
    assert (d.rit, d.xit, d.freq) == (40, -127, start)
    d.press(DIAL), d.turn(1)
    assert (d.rit, d.xit) == (40, -127) and d.freq != start
    d.hold(DIAL), d.turn(-90)                                    # RIT again, below zero: stock would spoil the high half here
    assert (d.rit, d.xit) == (-50, -127)
    for steps, want in ((900, 500), (-1200, -500), (500, 0)):
        d.press(DIAL), d.press(FUNC_KEY), d.hold(DIAL), d.turn(steps)
        assert (d.rit, d.xit) == (-50, want)


@pytest.mark.parametrize("hz", [-60, 0, 500, -500])
def test_rit_works_as_in_stock_and_the_popup_adds_the_unit(hz):
    pictures = []
    for patches in (("head",), ("colour-head", "xit-head")):
        d = Desk(*patches)
        d.hold(DIAL), d.turn(hz)
        assert d.rit == hz
        if patches == ("head",):                                 # stock's popup, with the text it should have now
            d.h.write(0x20009000, f"RIT\0{hz} Hz\0".encode())
            d.h.call(0x08009A54, 0x20000224, 0x20009000, 0x20009004)
        pictures.append(d.h.lcd.copy())
    assert (pictures[0] == pictures[1]).all()


@pytest.mark.parametrize("left", [0xFFFF, 0, 0x7FFE, 0x8000, 0x0055])
def test_what_stock_left_there_is_not_an_offset(left):
    d = Desk()
    d.h.write(SETTINGS + 0x54, left << 16 | 25)
    assert line_at(d.h) == 82
    d.press(FUNC_KEY), d.hold(DIAL)
    assert (d.rit, d.xit) == (25, 0)


@pytest.mark.parametrize("dial,xit,allowed", [(14_349_900, 0, True), (14_349_900, 200, False), (14_350_100, -200, True), (14_350_100, 0, False),
                                              (14_000_100, -200, False), (14_000_100, 200, True)])
def test_the_band_limit_applies_to_the_transmitted_frequency(dial, xit, allowed):
    d = Desk(freq=dial)
    d.press(FUNC_KEY), d.hold(DIAL), d.turn(xit)
    assert d.xit == xit and d.may_transmit == allowed
    d.turn(-xit)
    assert d.may_transmit == (14_000_000 <= dial <= 14_350_000)


def tuned_to(m, dial):
    """Run the stock instructions that turn the frequency into what the synthesizer gets."""
    m.u.reg_write(UC_ARM_REG_R5, dial), m.run_code(0x0800BFAC, 0x0800BFB2, m.stack - 0x100)
    return struct.unpack("<d", struct.pack("<II", m.u.reg_read(UC_ARM_REG_R0), m.u.reg_read(UC_ARM_REG_R1)))[0]


@pytest.mark.parametrize("patches", [("main",), MAIN])
def test_the_main_unit_transmits_there(patches):
    m = Machine(*patches)
    for word, xit in ((0, 0), (0xFFFF0000 | -300 & 0xFFFF, 0), (2 * 250 << 16, 250), ((-2 * 499 & 0xFFFF) << 16 | 77, -499)):
        m.write(0x2000D968 + 0x54, word)
        assert tuned_to(m, 28_123_456) == 28_123_456 + (xit if patches == MAIN else 0)


@pytest.mark.parametrize("code", [0, 45, 50, 55])
@pytest.mark.parametrize("mode", [SSB, CW, CWR, AM])
def test_line_and_carrier_agree(code, mode):
    """The line does not move when the key goes down, and the transmitted carrier appears on it."""
    for xit in (-500, -90, 60, 400):
        h = Head(*HEAD, mode=mode)
        h.write(SETTINGS + 0x58, code), h.write(SETTINGS + 0x54, (2 * xit & 0xFFFF) << 16 | 123)
        x = line_at(h)
        want = zoom.column(xit, code, zoom.dial(mode))
        assert x == line_at(h, transmit=True) == (want if 0 <= want < 160 else None)
        if x is not None and 2 < x < 157:
            m = zoom.setup(code, mode, rit=123, xit=xit)
            assert abs(int(zoom.show(m, [zoom.tone(0)], transmit=True).argmax()) - x) <= (code == 0 or xit % (SPANS[code] / 160) != 0)


@pytest.mark.parametrize("mode", [SSB, CW, CWR])
def test_xit_does_not_touch_reception(mode):
    signals = [zoom.tone(700), zoom.tone(-2000, 1e-3)]
    for code in (0, 50):
        a, b = (zoom.show(zoom.setup(code, mode, rit=50, xit=xit), signals) for xit in (0, 300))
        assert (a == b).all()


# ---- the label under the signal strength ----

BOX = ["#####", "#.#.#", "#.#.#", "##.##", "#.#.#", "#.#.#", "#####"]
X_SIGN = np.array([[c == "#" for c in row] for row in BOX])


def label(patches, rit, xit, transmit=False):
    """The green pixels of its line, from x = 90 on."""
    h = Head(*patches)
    h.write(SETTINGS + 0x54, (2 * xit & 0xFFFF) << 16 | rit & 0xFFFF)
    h.spectrum([0] * 160, transmit)
    return h.lcd[76 + 9:76 + 17, 90:] == 0x07E0


def stock(rit):
    return label(("head",), rit, 0)


OLD_LOOK = tuple(n for n in HEAD if n != "usual-head")           # which gives them colours: test_usual.py


@pytest.mark.parametrize("patches", [("colour-head", "xit-head"), OLD_LOOK])
def test_label(patches):
    column = lambda x: x - 90
    digits, sign = slice(column(134), column(160)), slice(column(128), column(133))
    assert not label(patches, 0, 0).any()
    for value in (-500, -7, 60, 500):
        assert (label(patches, value, 0) == stock(value)).all()              # RIT alone, as in stock
        only = label(patches, 0, value)                                      # XIT alone: the same place, another sign
        assert (only[:7, sign] == X_SIGN).all() and (only[:, digits] == stock(value)[:, digits]).all()
        assert not only[:, :column(128)].any()
        both = label(patches, value, value)                                  # the same offset: once, with both signs
        assert (both[:, column(128):] == only[:, column(128):]).all()
        assert (both[:, column(122):column(128)] == stock(value)[:, column(128):column(134)]).all() and not both[:, :column(122)].any()
        two = label(patches, -value, value)
        assert (two[:, column(128):] == only[:, column(128):]).all()
        assert (two[:, column(94):column(124)] == stock(-value)[:, column(128):column(158)]).all()
        assert not two[:, column(124):column(128)].any() and not two[:, :column(94)].any()


def test_no_label_while_transmitting():                          # stock uses that line for ALC then
    assert (label(OLD_LOOK, 250, -300, transmit=True) == label(("head",), 0, 0, transmit=True)).all()
    assert (label(HEAD, 250, -300, transmit=True) == label(HEAD, 0, 0, transmit=True)).all()
