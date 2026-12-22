"""Volume: even steps down to a whisper, the bar, and the second user-defined function on the volume knob."""
import math
import struct

import numpy as np
import pytest
from emu import (SETTINGS, UC_ARM_REG_LR, UC_ARM_REG_R4, UC_ARM_REG_R5, UC_ARM_REG_R8, UC_ARM_REG_SP, UC_HOOK_CODE, Head, Machine, build)
from test_keyer import HEAD, MAIN
from test_xit import DIAL, FUNC_KEY, Desk

VOL, SAVE, EXIT, BITS = 0x104, 0x12, 0x24, 0xF00FF
STEPS = 39
FUNCTIONS = "Freq 100k", "SQL Level", "PO Level", "Key Speed", "FFT Span", "RF Gain"


class Knob(Desk):
    """Someone at the volume knob."""

    def volume(self, steps):
        self.h.turn("volume", steps), self.passes(2)

    @property
    def word(self):
        return self.h.word(SETTINGS + 0x30) & 0xFFFFFFFF

    @word.setter
    def word(self, value):
        self.h.write(SETTINGS + 0x30, value)
        self.h.write(0x200071A4, self.h.word(0x200071A4) | 0x40)

    @property
    def bar(self):
        """(lit pixels, colour of the lit part) of the row in the middle of the bar."""
        self.h.spectrum(np.full(160, 3))
        row = self.h.lcd[17, 107:158]
        lit = int(np.count_nonzero(row != row[-1])) if len(set(row)) > 1 else 0 if row[0] == GREY else 51
        assert len(set(row[:lit])) <= 1 and len(set(row[lit:])) <= 1
        return lit, int(row[0])

    @property
    def phones(self):
        return bool(self.h.word(SETTINGS + 0x24) & 4)

    @property
    def filter_icon(self):
        self.h.spectrum(np.full(160, 3))
        return self.h.lcd[22:52, 106:].copy()

    def user_define_2(self, n):
        self.h.write(0x20007FD8, n)


GREY, HALF, WHITE = 0x4208, 0x8410, 0xFFFF


class Main(Machine):
    """The parts of the main unit's loop that set the volume, and what they send to the audio chip."""
    STATE, SAFE, AUDIO = 0x2000D968, 0x20001000, 0x200001CC
    PLACES = {"changed": (0x0800BC30, 0x0800BC56), "started": (0x0800B70E, 0x0800B734), "received": (0x0800C1AC, 0x0800C1CC),
              "retuned": (0x0800C34E, 0x0800C36C)}

    def __init__(self, *names, word=6, mode=4):
        super().__init__(*(names or MAIN))
        self.db, self.loudest, self.writes, self.audio = -math.inf, -math.inf, 0, 1.0
        self.stub(0x0800667C, 0x0800667C, self._codec)
        self.write(0x200001CC, struct.pack("<f", 1))
        self.set(word, mode)

    def set(self, word, mode=4):
        self.write(0x2000D754 + 0x30, word)
        self.write(0x2000D754 + 9, bytes([mode]))

    def _codec(self, chip, data, n, _):
        register, value = self.read(data, 2)
        assert chip == 0x30 and n == 2
        self._heard()
        if register == 0x13:                                     # right line driver: speaker and phones
            self.db = -math.inf if value & 0x40 else (value & 63) - 64 * (value >> 5 & 1)
            self.writes += 1
        else:
            assert (register, value) == (0, 1)                   # register page 1
        self._heard()

    def _heard(self):
        self.audio = struct.unpack("<f", self.read(self.AUDIO, 4))[0]
        self.loudest = max(self.loudest, self.level)

    @property
    def level(self):
        """dB that the received audio gets on its way to the speaker."""
        return self.db + 20 * math.log10(self.audio)

    def run(self, place):
        first, last = self.PLACES[place]
        sp = self.stack - 0x100
        self.write(sp + 0x24, self.AUDIO)
        for r, v in ((UC_ARM_REG_R4, self.STATE), (UC_ARM_REG_R5, 0x2000D754), (UC_ARM_REG_R8, 0x2000D754), (UC_ARM_REG_SP, sp)):
            self.u.reg_write(r, v)
        self.loudest, self.writes = -math.inf, 0
        self.u.emu_start(first | 1, last, count=20000)
        assert self.u.reg_read(UC_ARM_REG_SP) == sp and self.u.reg_read(UC_ARM_REG_R4) == self.STATE
        self._heard()
        return self.level


def words():
    """What the head stores for each step, from off to full."""
    d = Knob()
    d.volume(-60)
    seen = [d.word & BITS]
    for _ in range(STEPS):
        d.volume(1)
        seen.append(d.word & BITS)
    d.volume(1)
    assert d.word & BITS == seen[-1]                             # that was the last one
    return seen


@pytest.fixture(scope="module")
def steps():
    return words()


def test_steps_are_even_from_a_whisper_to_stocks_loudest(steps):
    m = Main()
    levels = [(m.set(w), m.run("changed"))[1] for w in steps]
    assert levels[0] == -math.inf
    assert levels[1:] == pytest.approx([28 - 1.5 * (STEPS - n) for n in range(1, STEPS + 1)], abs=0.01)
    assert levels[1] == pytest.approx(-29, abs=0.01)             # 23 dB below the quietest step of the stock radio

    stock = Main("main")
    before = [(stock.set(w), stock.run("changed"))[1] for w in range(29)]
    assert before == [-math.inf, *range(-6, 15), 16, 18, 20, 22, 24, 26, 28]


@pytest.mark.parametrize("place", Main.PLACES)
def test_the_volume_is_right_wherever_it_is_set(steps, place):
    m = Main()
    for n, w in enumerate(steps):
        m.set(w)
        assert m.run(place) == (pytest.approx(28 - 1.5 * (STEPS - n), abs=0.01) if n else -math.inf)


def test_a_change_is_never_louder_than_before_and_after(steps):
    m = Main()
    m.set(steps[1]), m.run("started")
    for n in [2, 1, 0, 1, 16, 17, 16, 39, 1, 39, 38, 0, 39, 0, 1, 20, 1]:
        before = m.level
        m.set(steps[n])
        for place in ("changed", "received", "retuned"):
            m.run(place)
            assert m.loudest <= max(before, m.level) + 0.01


def test_the_volume_is_only_set_when_it_changes(steps):
    m = Main()
    for w in (steps[3], steps[4], steps[30], steps[31]):         # 3 and 4, and 30 and 31, only differ in the cut
        m.set(w), m.run("changed")
        assert m.writes == 1
        m.run("changed")
        assert m.writes == 0
        m.set(w | 0x0A200A00), m.run("changed")                  # microphone gain, averaging and QSK time are in the same word
        assert m.writes == 0
        m.run("received")
        assert m.writes == 1
        m.run("changed")
        assert m.writes == 0
    m.set(steps[31] | 0x0A200A00, mode=1), m.run("changed")
    assert m.writes == 1 and m.level == 16                       # data mode
    m.run("changed")
    assert m.writes == 0


@pytest.mark.parametrize("mode", [1, 3])
def test_aux_out_does_not_depend_on_the_volume(steps, mode):
    """In the data modes it is fed by the same converter channel, so the audio itself has to stay as it is."""
    m = Main()
    for n in (1, 5, 16, 20, 30, 39, 0):
        m.set(steps[n], mode)
        for place in Main.PLACES:
            m.run(place)
            assert m.audio == 1
        assert m.level == (-math.inf if n == 0 else -6 if n < 17 else pytest.approx(28 - 1.5 * (STEPS - n), abs=1.51))


def test_the_cut_reaches_the_speaker_but_not_the_sidetone():
    """The output half of the audio interrupt, from the samples of both channels to the converter's buffer."""
    out = {}
    for audio in (1.0, 0.07):
        m = Main()
        sp, block, buffers = m.stack - 0x100, m.SAFE, m.SAFE + 0x100
        m.stub(0x08010B70, 0x08010B70, lambda s, src, dst, n: m.write(dst, m.read(src, 4 * n)))          # a tone filter
        m.write(0x20004BE8, np.full(32, 0.01, "<f4").tobytes()), m.write(0x20002F9C, np.full(32, 0.02, "<f4").tobytes())
        for a in (0x200001C4, 0x20000180, 0x2000017C):
            m.write(a, struct.pack("<f", 1))
        m.write(m.AUDIO, struct.pack("<f", audio))
        m.write(block, struct.pack("<3I", buffers, 0, buffers + 0x200))
        m.write(sp + 8, struct.pack("<2I", block, 0x20004BE8 + 128)), m.write(sp + 0x18, 0x20000180)
        m.u.reg_write(UC_ARM_REG_SP, sp)
        m.u.emu_start(0x0800957A | 1, 0x0800963E, count=20000)
        raw = np.frombuffer(m.read(buffers, 256), "<u4")
        out[audio] = ((raw >> 16 | raw << 16).astype("<i4") / 2**31).reshape(-1, 2)
    assert np.allclose(out[1.0], [0.02, 0.01], rtol=1e-3) and np.allclose(out[0.07], [0.02, 0.0007], rtol=1e-3)


def test_a_stock_main_unit_makes_the_nearest_louder_step(steps):
    m = Main("main")
    for n, w in enumerate(steps[1:], 1):
        m.set(w)
        assert 0 <= m.run("changed") - max(28 - 1.5 * (STEPS - n), -6) < 2


@pytest.mark.parametrize("left", [0, 15])
def test_the_volume_hardly_moves_when_this_is_first_flashed(left):
    """The byte that stock saved is still there, and the four bits above it are 0, or 15 after a factory reset."""
    stock, ours, d = Main("main"), Main(), Knob()
    for v in range(29):
        d.word = v | left << 16
        for m in (stock, ours):
            m.set(d.word & BITS), m.run("changed")
        if v != 1 or not left:
            assert stock.level == ours.level or 0 <= stock.level - ours.level <= 0.51
        shown = d.bar[0]
        for steps in (1, -1):
            d.word = v | left << 16
            before = ours.set(d.word & BITS) or ours.run("changed")
            d.volume(steps)
            ours.set(d.word & BITS), ours.run("changed")
            assert (ours.level - before) * steps > 0 or v in (0, 28) and ours.level == before
            assert (d.bar[0] - shown) * steps > 0 or v in (0, 28) and d.bar[0] == shown


def test_other_settings_in_the_same_word_are_left_alone():
    d = Knob()
    for others in (0, 0xFFF0FF00, 0x02100A00):
        d.word = others | 6
        for turn in (1, 1, -30, 1, 50, -3):
            d.volume(turn)
            assert d.word & ~BITS == others


def test_every_step_shows_in_the_bar():
    d = Knob()
    d.volume(-60)
    assert d.bar == (0, GREY)
    seen = []
    for _ in range(STEPS):
        d.volume(1)
        seen.append(d.bar[0])
        assert d.bar[1] == WHITE
    assert seen[0] == 1 and seen[-1] == 51 and all(b - a in (1, 2) for a, b in zip(seen, seen[1:]))
    column = d.h.lcd[12:24, 130]
    assert (column == WHITE).tolist() == [False] * 3 + [True] * 6 + [False] * 3
    assert not d.h.lcd[14:22, 105:107].any() and not d.h.lcd[14:22, 158:].any()


def test_nothing_else_on_the_screen_has_moved():
    ours, stock = Knob(), Desk(*HEAD[:-1])
    for d in (ours, stock):
        d.press(VOL)
        d.h.spectrum(np.full(160, 3))
    same = ours.h.lcd == stock.h.lcd
    same[14:22, 105:] = True
    assert same.all() and ours.phones


def test_microphone_keys_change_the_volume():
    d = Knob()
    before = d.bar[0]
    d.h.call(0x0800A9B8, 1)
    louder = d.bar[0]
    d.h.call(0x0800A9B8, -1), d.h.call(0x0800A9B8, -1)
    assert d.bar[0] < before < louder


# ---- user define 2 ----

def changes(d, before):
    after = d.h.read(SETTINGS, 0x60)
    return {i: after[i] for i in range(0x60) if after[i] != before[i]}


@pytest.mark.parametrize("n", range(6))
def test_it_does_what_the_stock_one_does_on_the_filter_knob(n):
    want, got = [], []
    stock, ours = Desk(*HEAD[:-1]), Knob()
    stock.h.write(0x20007FEC, n), ours.user_define_2(n)
    stock.h.write(0x200071A8, b"\0")
    ours.hold(VOL)
    before = stock.h.read(SETTINGS, 0x60)
    assert ours.h.read(SETTINGS, 0x60) == before                 # holding only shows it
    for steps in (3, -1, 1, 200, -300):
        stock.h.turn("filter", steps), stock.passes(2), want.append(changes(stock, before))
        ours.volume(steps), got.append(changes(ours, before))
    assert got == want and want[0]


@pytest.mark.parametrize("n", range(6))
def test_popup_and_grey_bar_while_it_is_on(n):
    d = Knob()
    d.user_define_2(n)
    icon, (lit, colour) = d.filter_icon, d.bar
    d.hold(VOL)
    assert colour == WHITE and d.bar == (lit, HALF)
    assert not (d.filter_icon == icon).all() and not d.phones
    d.press(VOL)
    assert d.bar == (lit, WHITE) and (d.filter_icon == icon).all() and not d.phones
    d.volume(1)
    assert d.bar[0] > lit


def test_the_dial_goes_on_tuning():
    for n in range(6):
        d = Knob()
        d.user_define_2(n)
        d.hold(VOL), d.volume(1)
        start, others = d.freq, d.h.read(SETTINGS + 0x20, 0x40)
        d.turn(2)
        assert d.freq != start and d.h.read(SETTINGS + 0x20, 0x40) == others


def speed(d):
    return d.h.read(SETTINGS + 0x3C, 1)[0]


@pytest.mark.parametrize("ending", ["press", "hold", "time", "rit", "message"])
def test_ways_back_to_the_volume(ending):
    d = Knob()
    d.user_define_2(3)
    lit, wpm = d.bar[0], speed(d)
    d.hold(VOL), d.volume(2)
    assert speed(d) == wpm + 2 and d.bar == (lit, HALF)
    if ending == "press":
        d.press(VOL)
    elif ending == "hold":
        d.hold(VOL)
    elif ending == "time":
        for ms, want in ((29000, HALF), (1100, WHITE)):
            for _ in range(ms):
                d.h.call(0x0800BFC4)
            d.passes(2)
            assert d.bar == (lit, want)
    elif ending == "rit":
        d.hold(DIAL)
    else:
        d.hold(0x18)                                             # an empty message: a popup of its own, for two seconds
        for _ in range(2100):
            d.h.call(0x0800BFC4)
        d.passes(2)
    assert d.bar == (lit, WHITE) and not d.phones
    d.volume(1)
    assert speed(d) == wpm + 2 and d.bar[0] > lit
    if ending == "rit":
        d.turn(7)
        assert d.rit == 7


def test_rit_is_left_alone_when_the_volume_knob_takes_the_popup():
    d = Knob()
    d.user_define_2(3)
    d.hold(DIAL), d.turn(30), d.hold(VOL), d.volume(1)
    start = d.freq
    d.turn(1)
    assert d.rit == 30 and d.freq != start and d.bar[1] == HALF


@pytest.mark.parametrize("n,handler", [(1, 0x0800B2A5), (2, 0x0800B519), (5, 0x0800B209)])
def test_taking_over_what_the_dial_is_setting(n, handler):
    """Stock closes the popup when a function is asked for twice."""
    d = Knob()
    icon = d.filter_icon
    d.user_define_2(n)
    d.h.call(handler, 0)
    assert d.h.word(0x200071B0)
    popup = d.filter_icon
    d.hold(VOL)
    assert (d.filter_icon == popup).all() and not (popup == icon).all() and d.bar[1] == HALF


def test_the_dial_frequency_does_not_move_in_a_memory():
    d = Knob()
    d.h.write(SETTINGS + 0x24, d.h.word(SETTINGS + 0x24) | 0x40)
    start = d.freq
    d.hold(VOL), d.volume(3)
    assert d.freq == start


# ---- choosing it ----

def choose(d, turns, key):
    """FUNC, hold the knob, turn it in the menu, then SAVE or EXIT. Returns the menu's picture before the last key."""
    polls, script, pictures = [], [None, "turn", None, "picture", key, 0, 0], []
    opened = []
    d.h.u.hook_add(UC_HOOK_CODE, lambda *a: opened.append(1), begin=0x080108DC, end=0x080108DC)

    def knob(which, *_):
        if not opened or which != 2:
            return real(which)
        polls.append(1)
        if len(polls) < 5:
            d.h.write(Head.KEYS, 0)                              # let go of the knob that opened it
            return 0
        act = script.pop(0) if len(polls) % 4 == 0 and script else None
        assert len(polls) < 200, "the menu stays open"
        if act == "turn":
            return turns & 0xFFFFFFFF
        if act == "picture":
            pictures.append(d.h.lcd.copy())
        elif act is not None:
            d.h.write(Head.KEYS, act)
        return 0

    def real(which):
        address = 0x2000036C if which == 2 else 0x20000390 if which == 1 else 0x200003B4
        steps, last = d.h.word(address), seen.get(which, d.h.word(address))
        seen[which] = steps
        return steps - last & 0xFFFFFFFF

    seen = {}
    d.press(FUNC_KEY)
    d.h.stub(0x08012EA4, 0x08012EA4, knob), d.h.u.ctl_flush_tb()
    d.hold(VOL)
    assert opened and pictures
    return pictures[0]


def test_func_and_hold_opens_the_menu():
    d = Knob()
    main_screen = d.filter_icon
    picture = choose(d, 3, SAVE)
    assert d.h.word(0x20007FD8) == 3 and d.h.word(0x0803E800) == 3          # and in flash, with the rest of that page
    assert d.h.word(0x20007FEC) in (0, -1)                       # the stock one is not touched
    assert d.h.read(0x200071A9, 1) == b"\0" and (d.filter_icon == main_screen).all() and not d.phones
    assert picture[:16, :112].any() and picture[48:80, 16:].any()
    assert d.bar[1] == WHITE and d.h.word(0x200071B0) == 0       # still the volume, and not stock's volume menu of FUNC + press
    d.h.write(0x20007FD8, 0), d.h.call(0x0800FD58)               # as at power-on
    assert d.h.word(0x20007FD8) == 3
    wpm = speed(d)
    d.hold(VOL), d.volume(1)
    assert speed(d) == wpm + 1


def test_exit_keeps_the_old_choice():
    d = Knob()
    d.user_define_2(5), d.h.call(0x0800FD6C)                     # stock's save
    choose(d, -2, EXIT)
    assert d.h.word(0x20007FD8) == 5 == d.h.word(0x0803E800)


def test_the_menu_shows_the_same_names_as_the_stock_one():
    pictures = []
    for n in range(6):
        d = Knob()
        d.user_define_2(n), d.h.call(0x0800FD6C)
        pictures.append(choose(d, 0, EXIT))
    names = [p[48:80] for p in pictures]
    assert all((a[:16] == b[:16]).all() for a, b in zip([p for p in pictures], pictures[1:]))
    assert all(not (a == b).all() for i, a in enumerate(names) for b in names[:i])


def test_a_radio_that_never_saved_one_starts_with_100_khz():
    d = Knob()
    d.user_define_2(-1)
    start = d.freq
    d.hold(VOL), d.volume(1)
    assert d.freq == start + 100_000


def test_without_the_volume_patch_holding_the_knob_does_nothing():
    d = Desk(*HEAD[:-1])
    before = d.h.read(SETTINGS, 0x60)
    d.hold(VOL)
    assert d.h.read(SETTINGS, 0x60) == before
