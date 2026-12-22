"""Volume: even steps down to a whisper, the bar, and the second user-defined function on the volume knob."""
import math
import struct
import time

import numpy as np
import pytest
from emu import RUNNING, SETTINGS, UC_ARM_REG_PC, UC_ARM_REG_SP, UC_HOOK_CODE, UC_HOOK_MEM_WRITE, Head, Machine
from test_keyer import HEAD, MAIN
from test_xit import DIAL, FUNC_KEY, Desk

VOL, SAVE, EXIT, BITS = 0x104, 0x12, 0x24, 0xF00FF
STEPS = 39
WITHOUT = tuple(name for name in HEAD if name not in ("define-head", "volume-head", "button-head"))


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
    """The main unit from start-up on, in its own main loop, with the settings where the link puts them. Nothing here says where the
    firmware looks for them: a patch once read the volume from another address, and a test that made the same mistake let it pass."""
    FRAME, TOP, AUDIO = 0x2000D968, 0x0800B87E, 0x200001CC       # settings from the head; top of the loop; gain of received audio
    PLACES = {"changed": 0x0800BC52, "started": 0x0800B730, "received": 0x0800C368, "tuned": 0x0800C1C8}       # calls of the amplifier
    BUFFERS = 0x20014000, 0x20014200, 0x20014400, 0x20014600     # audio out, in, out, in

    def __init__(self, *names, word=6, mode=4):
        super().__init__(*(names or MAIN))
        self.settings = bytearray(Head(*HEAD).read(SETTINGS, 0x60))
        self.settings[0x33] = 1                                  # shortest QSK time
        self.settings[0x2B] &= ~8                                # no beep at start-up: it waits for the timer
        self.chip, self.page, self.audio, self.loudest, self.writes, self.paddle, self.been = {}, 0, 1.0, -math.inf, 0, 0, set()
        self.returns(0, 0x0800DFAC, 0x0800DF84, 0x0801418C)      # delays, printf
        self.returns(0, 0x0800AEC8, 0x08006F24, 0x080065DC, 0x0800ACCC, 0x0800E5B8, 0x08005CA0, 0x08005BE8, 0x0800EAE4, 0x08006FC4,
                     0x08006F7C, 0x08013524, 0x080134E4, 0x080052FC, 0x0800F078, 0x080073D4, 0x0800E9A4,
                     0x080075F8, 0x0800DEB0)                     # other hardware, antenna tuner
        self.returns(1, 0x0801356C), self.returns(0, 0x080135C0, 0x0800E65C, 0x0800E31C)                            # timers, link
        self.write(0x2000BC68, struct.pack("<2I", 0x080057A9, 0x080057A9))
        self.write(0x2000D754, np.random.default_rng(3).bytes(0x9C))              # calibration: anything, as on a real radio
        self.stub(0x08012504, 0x08012504, lambda port, pin, *_: 0 if self.paddle & pin >> 8 else 1)
        self.stub(0x0800667C, 0x0800667C, self._codec)
        self.u.hook_add(UC_HOOK_MEM_WRITE, self._gain, begin=self.AUDIO, end=self.AUDIO + 3)
        for site in self.PLACES.values():
            self.u.hook_add(UC_HOOK_CODE, lambda uc, at, *_: self.been.add(at), begin=site, end=site)
        self.set(word, mode)
        self.run("started")

    def set(self, word, mode=4):
        """What the head sends from now on; run() decides when the first of it arrives."""
        struct.pack_into("<I", self.settings, 0x30, word & 0xFFFFFF | 1 << 24)
        self.settings[9] = mode

    def _codec(self, chip, data, n, _):
        register, value = self.read(data, 2)
        if chip == 0x30 and register == 0:
            self.page = value
        elif chip == 0x30 and self.page == 1:
            self.chip[register] = value
            self.writes += register == 0x13
            self.loudest = max(self.loudest, self.level)

    def _gain(self, uc, access, at, size, value, _):
        self.audio = struct.unpack("<f", struct.pack("<I", value & 0xFFFFFFFF))[0]
        self.loudest = max(self.loudest, self.level)

    def amplifier(self, register):                               # dB; 0x13 speaker and phones, 0x12 sidetone, 0x11 AUX OUT
        value = self.chip.get(register, 0x40)
        return -math.inf if value & 0x40 else (value & 63) - 64 * (value >> 5 & 1)

    @property
    def level(self):
        """dB that the received audio gets on its way to the speaker."""
        return self.amplifier(0x13) + 20 * math.log10(self.audio)

    @property
    def transmitting(self):
        return self.read(0x20005AE8, 1) == b"\1"

    def _go(self, start):
        RUNNING[self.u] = time.monotonic() - 50                  # the watchdog waits 60 s
        self.u.emu_start(start | 1, self.TOP)
        del RUNNING[self.u]
        at = self.u.reg_read(UC_ARM_REG_PC)
        assert at == self.TOP, f"the main loop hangs at {at:#x}"

    def interrupt(self, where):
        loop = self.u.context_save()
        self.call(where)
        self.u.context_restore(loop)

    def passes(self, n=1, ms=10):
        """The main loop, with a frame from the head for every pass, and its 1 ms timer."""
        for _ in range(n):
            for _ in range(ms):
                self.interrupt(0x0800ADD8)
            self.write(self.FRAME, bytes(self.settings)), self.write(0x2000D751, b"\1")
            self.u.emu_start(self.TOP | 1, 0, count=1)
            self._go(self.u.reg_read(UC_ARM_REG_PC))

    def key(self, paddle, transmitting):
        self.paddle = paddle
        for _ in range(100):
            if self.transmitting == transmitting:
                return
            self.passes()
        assert False, "it does not " + ("transmit" if transmitting else "receive")

    def run(self, place):
        """Let the settings arrive at this point, and return the level that this leads to."""
        new = self.settings
        if place == "received":                                  # turned while transmitting
            self.settings = bytearray(self.read(self.FRAME, 0x60))
            self.key(0xFF, True)
            self.settings = new
        self.loudest, self.writes = -math.inf, 0
        self.been.clear()
        if place == "started":
            self.chip.clear()
            self.u.reg_write(UC_ARM_REG_SP, self.stack - 0x200)
            self.write(self.FRAME, bytes(new))
            self._go(0x0800B57C)
        elif place == "received":
            self.key(0, False)
        else:
            new[0x25] |= 0x20 if place == "tuned" else 0         # start the antenna tuner
            self.passes()
            new[0x25] &= ~0x20
        assert place == "changed" or self.PLACES[place] in self.been
        return self.level

    def samples(self, blocks=60):
        """What the converter gets, (sidetone, speaker), from the audio interrupt. A tone replaces what the AGC lets through."""
        out, tone = [], 0.01 * np.sin(2 * np.pi * np.arange(32) / 32)
        agc = self.u.hook_add(UC_HOOK_CODE, lambda *_: self.write(0x20004BE8, tone.astype("<f4").tobytes()), begin=0x0800957A, end=0x0800957A)
        self.write(0x20003028, 1)                                # the rest of the half second of silence after start-up
        for n in range(blocks):
            if n % 3 != 2:
                self.interrupt(0x0800ADD8)
            self.write(0x20001EA8, struct.pack("<4I", *self.BUFFERS))
            self.interrupt(0x0800880C)
            raw = np.frombuffer(self.read(self.BUFFERS[0], 256), "<u4")
            out.append((raw >> 16 | raw << 16).astype("<u4").view("<i4").reshape(-1, 2) / 2**31)
        self.u.hook_del(agc)
        return np.concatenate(out[blocks // 2:]).T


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
        for place in ("changed", "received", "tuned"):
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
        for place in ("received", "tuned"):
            m.run(place)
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
    m.settings[0x53] |= 0xA0                                     # AUX OUT volume
    assert m.amplifier(0x11) == -math.inf
    for n in (1, 5, 16, 20, 30, 39, 0):
        m.set(steps[n], mode)
        for place in Main.PLACES:
            m.run(place)
            assert m.audio == 1 and m.amplifier(0x11) == (17 if place != "started" else -math.inf)
        assert m.level == (-math.inf if n == 0 else -6 if n < 17 else pytest.approx(28 - 1.5 * (STEPS - n), abs=1.51))


def test_the_knob_on_the_head_moves_the_speaker_level_on_the_main_unit():
    """Both units: everything the head has in its settings, after every click, into the main unit's own main loop."""
    d, m = Knob(), Main()
    d.volume(-60)
    levels = []
    for click in [0] + [1] * STEPS + [-1] * STEPS:
        d.volume(click)
        m.settings = bytearray(d.h.read(SETTINGS, 0x60))
        levels.append(m.run("changed"))
        assert click == 0 or len(m.been) == 1
    up = [28 - 1.5 * (STEPS - n) for n in range(1, STEPS + 1)]
    assert levels[0] == levels[-1] == -math.inf
    assert levels[1:-1] == pytest.approx(up + up[-2::-1], abs=0.01)


def test_the_cut_reaches_the_speaker_but_not_the_sidetone(steps):
    stock, ours = Main("main"), Main()
    loud = stock.samples()
    assert np.ptp(loud[1]) > 1e-4 and not loud[0].any()
    for n in (1, 10, 16, 17, 18, 39):
        ours.set(steps[n]), ours.run("changed")
        cut = 10 ** ((ours.level - ours.amplifier(0x13)) / 20)
        assert np.allclose(ours.samples()[1], loud[1] * cut, atol=2e-8)
        assert (cut < 0.1) == (n == 1)


def test_the_sidetone_is_as_loud_as_in_stock_at_any_volume(steps):
    """Its amplifier for every CW volume, and what the converter gets while the paddle is held."""
    stock, ours = Main("main"), Main()
    for cw in [*range(16), 10]:
        for n in (0, 1, 17, 39):
            for m in (stock, ours):
                m.settings[0x50] = m.settings[0x50] & 0xF0 | cw
                m.set(steps[n])
                for place in ("changed", "received"):
                    m.run(place)
            assert ours.amplifier(0x12) == stock.amplifier(0x12) == (2 * cw - 7 if cw else -math.inf)
    for n in (0, 1, 39):
        heard = []
        for m in (stock, ours):
            m.set(steps[n]), m.key(0xFF, True)
            heard.append(m.samples())
            m.key(0, False)
        assert (heard[0] == heard[1]).all() and np.ptp(heard[0][0]) > 0.009 and not heard[0][1].any()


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
    ours, stock = Knob(), Desk(*WITHOUT)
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
    stock, ours = Desk(*WITHOUT), Knob()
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

def choose(d, turns, key, knob_key=VOL):
    """FUNC, hold the volume knob or a button, or just hold the filter knob, turn the dial in the menu, then SAVE or EXIT. Returns the menu's picture before the last key."""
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
    if knob_key != 0x102:
        d.press(FUNC_KEY)
    d.h.stub(0x08012EA4, 0x08012EA4, knob), d.h.u.ctl_flush_tb()
    d.hold(knob_key)
    assert opened and pictures
    return pictures[0]


def test_func_and_hold_opens_the_menu():
    d = Knob()
    d.user_define_2(2)
    main_screen = d.filter_icon
    picture = choose(d, 1, SAVE)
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
    d = Desk(*WITHOUT)
    before = d.h.read(SETTINGS, 0x60)
    d.hold(VOL)
    assert d.h.read(SETTINGS, 0x60) == before
