"""Switching on and off: the moving pictures, the choices for them, and "dit dit"."""
import ctypes
import functools
import struct

import numpy as np
import pytest
from emu import FAST, SETTINGS, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_ARM_REG_R3, UC_ARM_REG_SP, UC_HOOK_CODE, \
    UC_HOOK_MEM_WRITE, Head
from test_colour import head as painted
from test_keyer import HEAD
from test_menu import CMP, desk
from test_sidetone import CW, MAIN, USB, Ear, dits, ear, parts
from test_tone import pitch
from test_xit import Desk

CRT, OTHER, STOCK, NOISE, FADE = range(5)                        # the last two: when switching on only
MORE, COUNTRY = SETTINGS + 0x59, 0x20008880 + 86                 # menu.h, saved.h
OURS, BEEP, TICKS, KEEPING, NEW_FRAME = SETTINGS + 0x5C, 0x20008070, 0x200055D4, 0x20008876, 0x20000334
PIXELS, PICTURE, HIGH, COLOURS = 0x20008968, 0x200097C8, 0x200098C0, 0x2000B4E0
FLAGS, SWITCH_OFF, EXTRA, DIT_DIT, TOGETHER = SETTINGS + 0x24, 0x8000, SETTINGS + 0x37, 8, 0x80
WATERFALL = 0x20005A5C                                           # stock's; at power-on it has the last rows of the picture
START_UP, LOGO, CLEAR, RESET_MENU = 0x0800A494, 0x0800A5B8, 0x0800A640, 0x0800A680
PAINT, RESTART, LIGHT, BYE = 0x0800C170, 0x0800C0BE, 0x08013114, 0x08009978
WIDTH, HEIGHT = 160, 128
KEPT = 8                                                         # of what is played once for several tests: with pictures and machine, up to 10 MB each


def choose(h, off=CRT, on=CRT):
    h.write(OURS, bytes([h.read(OURS, 1)[0] & 15 | off << 4 | (on & 3) << 6]))
    h.write(MORE + 1, bytes([h.read(MORE + 1, 1)[0] & ~8 | (on == FADE) << 3]))


class Clock:
    """The head's ms counter. Time passes while it waits, 1 us for every pixel it sends, and for the code: 64 MHz, 1.8 clocks an
    instruction, of 2.6 bytes. Keeps the screen as it is whenever the code waits, or begins a new picture around the middle."""

    def __init__(self, h, slower=1):
        self.h, self.frames, self.then = h, [], lambda ms: None
        self.clock = h.clock(lambda ms: self.then(ms), TICKS, slower)
        h.u.hook_add(UC_HOOK_CODE, self.window, begin=0x080118A4, end=0x080118A4)
        h.on_delay = self.wait

    @property
    def ms(self):
        return self.clock.us / 1000

    def add(self, us):
        FAST.clock_add(self.h.u._uch, ctypes.byref(self.clock), us)

    def window(self, uc, *_):
        x0, x1, y0, y1 = (uc.reg_read(UC_ARM_REG_R0 + i) for i in range(4))
        if (x0, x1) == (0, WIDTH - 1) and y0 + y1 in (HEIGHT - 1, HEIGHT):                       # HEIGHT: an odd number of rows
            self.keep()

    def wait(self, ms):
        self.keep()
        self.add(1000 * ms)

    def keep(self):
        if not self.frames or (self.frames[-1][1] != self.h.lcd).any():
            self.frames.append((self.ms, self.h.lcd.copy()))


def run(h, start, stop):
    """Code that does not come back."""
    h.run_code(start, stop, h.stack)
    assert h.u.reg_read(UC_ARM_REG_PC) == stop


def calls(h, *where):
    seen = []
    for at in where:
        h.u.hook_add(UC_HOOK_CODE, lambda uc, a, *_: seen.append(a), begin=at, end=at)
    return seen


# ---- the picture that is kept ----

LEVELS = np.clip(np.random.default_rng(4).gamma(4, 0.9, (30, WIDTH)) + 25 * (np.arange(WIDTH) % 37 == 5), 0, 39).astype(int)


def busy(what):
    """A screen with something on it, and the levels of a new frame already there."""
    kw = {"colours": what} if isinstance(what, int) else {}
    if what in ("decoder", "all"):
        kw["decoder"] = True
    if what in ("offsets", "all"):
        kw["offsets"] = 0x00640032
    h = painted(frames=LEVELS[:20], **kw)
    h.call(0x0800BCC0)
    for levels in LEVELS[20:]:
        h.spectrum(levels, transmit=what == "transmitting")
    return h


def kept(h):
    """What squeeze() has to work with, as a picture."""
    whole, colours, _ = struct.unpack("<3i", h.read(PICTURE, 12))
    pixels = np.frombuffer(h.read(PIXELS, 23 * WIDTH) + h.read(HIGH, 41 * WIDTH), "u1").reshape(64, WIDTH)
    assert whole == 1 and 0 < pixels.max() + 1 <= colours <= 128
    return np.frombuffer(h.read(COLOURS, 2 * colours), "<u2")[pixels], slice(0, HEIGHT, 2)


def keep_only(h):
    """Switch off, but stop once the picture is there. Whether the screen is still as it was."""
    choose(h, off=CRT)
    before, untouched = h.lcd.copy(), []

    def stop(uc, kind, at, size, value, _):
        if not value:
            untouched.append(bool((h.lcd == before).all()))
            uc.emu_stop()

    h.u.hook_add(UC_HOOK_MEM_WRITE, stop, begin=KEEPING, end=KEEPING)
    with pytest.raises(AssertionError):                          # it has not come back
        h.call("switch_off")
    return untouched


@pytest.mark.parametrize("what", [*range(10), "decoder", "offsets", "all", "transmitting"])
def test_the_picture_is_the_screen(what):
    """The same radio paints the next frame for the screen, and then once more to keep it."""
    h = busy(what)
    ram, before = h.read(0x20000000, 0xC000), h.lcd.copy()
    h.write(NEW_FRAME, b"\1"), h.call(PAINT)
    want = h.lcd.copy()
    assert (want != before).any()
    h.write(0x20000000, ram)
    h.lcd[:] = before
    untouched = keep_only(h)
    picture, rows = kept(h)
    assert untouched == [True] and rows == slice(0, HEIGHT, 2) and (picture == want[rows]).all()


def test_a_popup_is_closed_first():
    """Then the filter icon is in its place, as it is once the popup has gone."""
    d = Desk()
    for levels in LEVELS[:12]:
        d.h.spectrum(levels), d.passes(1)
    d.hold(CMP), d.h.spectrum(LEVELS[12])                       # the peak filter
    icon = np.s_[22:52:2, 106:]
    popup, ram, screen = d.h.lcd[icon].copy(), d.h.read(0x20000000, 0xC000), d.h.lcd.copy()
    d.passes(320)                                                # it stays for 3 s
    gone = d.h.lcd.copy()
    assert (gone[icon] != popup).sum() > 50
    d.h.write(0x20000000, ram)
    d.h.lcd[:] = screen
    keep_only(d.h)
    picture, rows = kept(d.h)
    assert (picture[11:26, 106:] == gone[icon]).all() and (picture[:29, :106] == screen[:58:2, :106]).all()


@pytest.mark.parametrize("at", [0x0801345C, 0x080134AC, 0x080134F8])
def test_what_goes_to_the_screen_goes_there_as_in_stock(at):
    """Up to where stock's own code goes on, everything is the same but r3's way there."""
    seen = []
    for patches in (["head"], HEAD):
        h = Head(*patches)
        assert not any(h.read(KEEPING, 1))
        h.write(0x20003000, b"\x55\xAA" * 8)

        def look(uc, *_):
            sp = uc.reg_read(UC_ARM_REG_SP)
            registers = [uc.reg_read(r) for r in range(UC_ARM_REG_R0, UC_ARM_REG_R0 + 13)]
            seen.append(registers + [sp, h.read(sp - 4, 4)])     # the emulated screen has taken r4 back already

        h.u.hook_add(UC_HOOK_CODE, look, begin=at + 4, end=at + 4)
        for r in range(UC_ARM_REG_R0, UC_ARM_REG_R0 + 13):
            h.u.reg_write(r, 0x1111 * (r - UC_ARM_REG_R0))
        h.call(at, 0x20003000, 2)
    assert seen[0] == seen[1] and seen[0][UC_ARM_REG_R3 - UC_ARM_REG_R0] == 0x40013000


# ---- off ----

@functools.lru_cache(KEPT)
def switched_off(choice, patches=HEAD, answer=None, slow=False, dark=False):
    """The stock routine that switches off, with POWER held. The main unit answers so many ms after it has been asked: 1.05 s, but with CRT
    it is asked to do so at once."""
    answer = answer or (150 if choice in (CRT, NOISE) else 1050)
    h = painted(frames=LEVELS[:12], patches=patches) if patches == HEAD else Head(*patches)
    h.write(0x2000800C, 80), h.write(0x4000082C, struct.pack("<H", 999)), h.write(0x4000802C, 0)
    h.call(0x08013130, 80)
    bright, = struct.unpack("<H", h.read(0x40000840, 2))
    choose(h, off=choice)
    before, events, paints = h.lcd.copy(), [], []
    c = Clock(h)

    def link(ms):
        if h.word(FLAGS) & SWITCH_OFF and "asked" not in dict(events):
            events.append(("asked", ms))
        if ms >= dict(events).get("asked", 1e9) + answer:
            h.write(0x2000567C, h.word(0x2000567C) | 4)

    c.then = link
    for name, at in (("saved", 0x0800FF44), ("BYE", BYE)):
        h.u.hook_add(UC_HOOK_CODE, lambda *_, name=name: events.append((name, int(c.ms))), begin=at, end=at)
    h.stub(0x08005A00, 0x08005A00, lambda *_: 0)

    def light(on, *_):
        events.append((("dark", "light")[on], int(c.ms)))
        h.write(0x40010808, 4)                                   # POWER is let go

    h.stub(LIGHT, LIGHT, light)
    h.u.hook_add(UC_HOOK_CODE, lambda *_: paints.append((c.ms, h.lcd.copy(), h.read(0x20005678, 1)[0])), begin=PAINT, end=PAINT)
    width = []
    h.u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, k, a, s, v, _: width.append(v), begin=0x40000840, end=0x40000841)
    h.write(0x200071C2, bytes(2)), h.write(0x20000288, b"\0"), h.write(0x40010808, 0)
    if dark:
        h.write(SCREEN_OFF, b"\1"), h.write(h.KEYS, 0x200)
    run(h, 0x0800D2B8 if dark else 0x0800C02C, RESTART)
    return dict(before=before, frames=c.frames, events=events, paints=paints, width=width, bright=bright, end=c.ms, h=h, last=h.lcd.copy())


# ---- with the screen off ----

SCREEN_OFF, HOLDING = 0x200071C9, 0x200071C2


@pytest.mark.parametrize("choice", (CRT, OTHER, STOCK))
def test_holding_power_with_the_screen_off_switches_off(choice):
    """And the light stays off: there is no picture that nobody can see, and nothing to wait for but the main unit."""
    r = switched_off(choice, dark=True)
    assert names(r["events"]) == ["saved", "asked", "dark"] and (r["last"] == r["before"]).all() and not r["paints"] and not r["width"]
    asked, off = r["events"][1][1], r["events"][2][1]
    assert asked <= 210 and off - asked < (150 if choice == CRT else 1050) + 120                 # it answers after that time, and stock looks every 0.1 s


class Holding:
    """Someone at the power button. Its pin and the keys as the interrupts leave them, and stock's count of the time, a pass every 10 ms."""

    def __init__(self, *patches):
        self.d = desk() if not patches else Desk(*patches)
        self.h, self.lit, self.off = self.d.h, True, False
        self.h.stub(LIGHT, LIGHT, lambda on, *_: setattr(self, "lit", bool(on)))
        self.h.u.hook_add(UC_HOOK_CODE, self.switches_off, begin=0x0800C072, end=0x0800C072)
        self.h.write(0x20000288, b"\0"), self.wait(100)

    class Off(Exception):
        pass

    def switches_off(self, *_):
        raise self.Off

    def wait(self, ms, key=0):
        for _ in range(ms // 10):
            self.h.write(self.h.KEYS, key), self.h.write(0x40010808, 0 if key == 0x200 else 4)
            for _ in range(20):
                self.h.call(0x0800BFC4)                          # every half ms
            try:
                self.off or self.h.call(0x0800D2B8)
            except self.Off:                                     # it does not come back from there
                self.off = True
        return self.lit, self.off

    def click(self, key=0x200):
        self.wait(100, key)
        return self.wait(100)


def test_a_click_a_hold_and_the_keys_that_wake_it():
    p = Holding()
    assert p.click() == (False, False) and p.wait(5000) == (False, False)                   # off, and it stays off
    assert p.click() == (True, False)                            # a click is on again, however long it has been off
    p.click()
    assert p.click(0x84) == (True, False)                        # so is another key
    p.click()
    assert p.wait(600, 0x200) == (False, False) and p.wait(300, 0x200)[1]                    # and holding it for 0.75 s switches the radio off
    p = Holding()
    assert p.wait(600, 0x200) == (True, False) and p.wait(300, 0x200)[1]                     # as with the screen on


def test_stock_did_nothing():
    p = Holding("head")
    p.click()
    assert p.wait(5000, 0x200) == (False, False) and p.wait(100) == (True, False)


def names(events):
    return [name for name, _ in events]


def test_stock_is_stocks_own():
    ours, stock = switched_off(STOCK), switched_off(STOCK, ("head",))
    assert names(ours["events"]) == names(stock["events"]) == ["saved", "BYE", "asked", "dark"]
    assert (ours["last"] == stock["last"]).all() and 400 < (stock["last"] != 0).sum() < 10000
    assert [t for _, t in ours["events"]] == pytest.approx([t for _, t in stock["events"]], abs=5)
    assert not ours["paints"] and not ours["width"]


@pytest.mark.parametrize("choice", [CRT, OTHER])
def test_it_takes_no_longer_than_bye(choice):
    ours, stock = switched_off(choice), switched_off(STOCK)
    assert names(ours["events"]) == ["saved", "asked", "dark", "dark"]                         # stock's own at the end
    when = dict(ours["events"][:3])
    assert when["asked"] - when["saved"] < 5 and 700 < when["dark"] < 1050
    assert ours["end"] < stock["end"] + 5
    assert not ours["last"].any() and not ours["h"].read(KEEPING, 1)[0]


@pytest.mark.parametrize("choice", [CRT, OTHER])
def test_it_waits_for_a_main_unit_that_needs_longer(choice):
    """1.6 s for slow dits, and with none at all stock's 3 s. The CRT collapses when it comes, or after 2.2 s."""
    crt = 900 if choice == CRT else 0
    for answer, most in ((1650, 1800 + crt), (1e9, 4200 + crt + 2 * crt)):
        ours = switched_off(choice, answer=answer)
        assert answer == 1e9 or ours["end"] >= answer
        assert ours["end"] < most and names(ours["events"])[-1] == "dark"


@pytest.mark.parametrize("answer", [60, 150, 300, 1050, 1650])
def test_the_screen_collapses_when_the_supply_is_cut(answer):
    """Until then it stands still. 1050: an older main unit."""
    r = switched_off(CRT, answer=answer)
    asked = dict(r["events"])["asked"]
    times, frames = zip(*r["frames"])
    first = next(t for t, f in r["frames"] if not (f == r["before"])[:58].all())               # kept when the next one begins: 20 ms later
    assert asked + answer <= first < asked + answer + 45
    assert dict(r["events"][:3])["dark"] - (asked + answer) == pytest.approx(800, abs=60)
    assert all(b - a < 45 for a, b in zip(times[1:], times[2:]))


def test_the_screen_shrinks_to_a_line_and_then_a_dot():
    times, frames = zip(*switched_off(CRT)["frames"])
    lit, wide = [np.flatnonzero(f.any(1)) for f in frames], [np.flatnonzero(f.any(0)) for f in frames]
    height, width = [len(rows) for rows in lit], [len(columns) for columns in wide]
    dark = height.index(0)
    assert dark == len(frames) - 1 and 30 < dark < 42 and (frames[0] == switched_off(CRT)["before"])[:58].all()
    assert height[1] >= 116 and height[3:11] == [112, 102, 90, 75, 60, 42, 23, 2]              # once the white shows where it ends
    for rows in lit[3:dark]:
        assert abs(rows.mean() - 63.5) <= 0.5 and rows[-1] - rows[0] == len(rows) - 1          # always in the middle, and in one piece
    line = range(11, dark)
    assert width[11] == WIDTH and width[19] == 10 and width[dark - 1] == 4 and all(height[i] <= 10 for i in line)
    assert all(width[i] >= width[i + 1] and abs(wide[i].mean() - 79.5) <= 0.5 for i in line[:-1])
    light = [painted_light(frames[i]) for i in line]
    assert all(a > b for a, b in zip(light, light[1:]))
    assert all(15 < b - a < 45 for a, b in zip(times[1:dark], times[2:]))


def painted_light(lcd):
    return int((lcd & 31).sum() + (lcd >> 5 & 63).sum() / 2 + (lcd >> 11).sum())


def test_the_white_is_white():
    """In the empty part of the screen: as much red as green and blue."""
    for _, f in switched_off(CRT)["frames"][:9]:
        colour = np.bincount(f[f.any(1)][:, :WIDTH // 2].ravel()).argmax()
        assert colour & 31 == colour >> 11 and abs((colour >> 5 & 63) - 2 * (colour & 31)) <= 1


def test_the_band_fades_and_nothing_else_moves():
    r = switched_off(OTHER)
    paints = [p for _, p, _ in r["paints"]] + [r["frames"][-2][1]]
    signal = [s for *_, s in r["paints"]]
    assert len(r["paints"]) == 20 and all(a > b or a == b == 129 for a, b in zip(signal, signal[1:])) and signal[-1] == 129
    assert all((p[8:58, :104] == paints[0][8:58, :104]).all() for p in paints[:20])            # the frequency
    scope = [painted_light(p[78:98]) for p in paints[1:20]]
    assert scope[-1] < scope[0] and scope[9] < scope[0]
    fall = [painted_light(p[114:116]) for p in paints[1:20]]
    assert fall[-1] < 0.7 * fall[0]
    width = [r["bright"]] + r["width"]
    assert r["bright"] == 639 and all(a > b for a, b in zip(width, width[1:])) and width[-1] == 0 and width[1] > 560
    assert r["h"].word(0x200075F4) == 0                          # it takes frames again


def test_frames_from_the_main_unit_do_not_bring_the_band_back():
    """The real interrupt runs every ms, and there is always a good frame in its buffer, with the band as it was."""
    h = painted(frames=LEVELS[:12])
    choose(h, off=OTHER)
    h.write(0x20007601, b"\1"), h.write(0x20007602, b"\0")
    h.returns(0, 0x0800E674, 0x080137FC, 0x080137D8, 0x08005324, 0x080052DC, 0x080052E8), h.returns(1, 0x08005308)
    h.stub(LIGHT, LIGHT, lambda *_: 0)
    buffer = bytearray(0x174)
    buffer[0] = 120                                              # -136 dBm: weaker than where the S-meter goes to
    buffer[0x30:0x30 + 2 * WIDTH] = np.full(WIDTH, 30, "<u2").tobytes()
    h.write(0x20007664, bytes(buffer))
    strongest, taking = [], []

    def interrupt(ms):
        h.interrupt(0x0800F914, stack=h.u.reg_read(UC_ARM_REG_SP) - 0x100 & ~7)
        taking.append(max(np.frombuffer(h.read(0x200056A8, 2 * WIDTH), "<u2")))

    h.write(0x200075F4, 1)
    interrupt(1)
    assert taking == [30]                                        # as usual
    h.on_delay = interrupt
    h.u.hook_add(UC_HOOK_CODE, lambda *_: strongest.append(max(np.frombuffer(h.read(0x200056A8, 2 * WIDTH), "<u2"))), begin=PAINT, end=PAINT)
    h.call("switch_off")                                         # the clock stands still here, so it waits in full
    assert len(taking) > 800 and len(strongest) == 20 and h.read(0x20005678, 1)[0] == 120
    assert all(a + 1 >= b for a, b in zip(strongest, strongest[1:])) and strongest[0] > 26 and strongest[-1] <= 2 and taking[-1] <= 2
    interrupt(1), interrupt(1)
    assert taking[-1] == 30                                      # and then again: its answer comes in such a frame


# ---- on ----

@functools.lru_cache(KEPT)
def started(choice, callsign="", patches=HEAD, key=(None, 0), slower=1, mark=0, bright=80):
    """Stock's start-up routine from its first line until the screen is cleared for the main screen. key: (which, after so many ms)."""
    h = Head(*patches)
    h.lcd[:] = 0
    h.call(0x08017280), h.call(0x0801720C)
    h.returns(0, 0x0801315C, 0x08006F68, 0x080072D0, 0x080101A8, 0x08010D40, 0x0800F8E8, 0x08005980)
    h.write(0x4000082C, struct.pack("<H", 999)), h.write(0x40000840, struct.pack("<H", 300)), h.write(0x2000800C, bright)
    for at, rows in (PIXELS, 23), (HIGH, 45), (WATERFALL, 4):    # nobody clears this memory at power-on
        h.write(at, b"\x5A" * WIDTH * rows)
    h.write(COLOURS, b"\x5A" * 0x200)                            # and the colours that they stand for
    width, lit, at_logo = [], [], []
    h.stub(LIGHT, LIGHT, lambda on, *_: lit.append((c.ms, on)))
    h.u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, k, a, s, v, _: width.append((c.ms, v)), begin=0x40000840, end=0x40000841)
    h.u.hook_add(UC_HOOK_CODE, lambda *_: at_logo.append(struct.unpack("<H", h.read(0x40000840, 2))[0]), begin=LOGO, end=LOGO)
    choose(h, on=choice)
    if callsign:
        h.write(0x2000587C, struct.pack("<2I", 0xAA, len(callsign)) + callsign.encode() + b"\0")
    c = Clock(h, slower)

    def press(ms):
        if key[0] is not None and ms >= key[1]:
            h.write(Head.KEYS, key[0])

    c.then = press
    if mark:
        h.write(mark, b"\xA5" * (h.stack - mark))
    run(h, START_UP, CLEAR)
    return dict(frames=c.frames, end=c.ms, last=h.lcd.copy(), h=h, width=width, lit=lit, width_at_logo=at_logo[0], clock=c)


@pytest.mark.parametrize("callsign", ["", "N0CALL", "W1AW/P", "N0CALL/QRP"])
def test_all_of_them_end_with_the_logo_and_the_words(callsign):
    stock = started(STOCK, callsign)
    assert len(stock["frames"]) == 1 and (stock["last"] != 0).sum() > 600
    lit = np.flatnonzero(stock["last"].any(1))
    assert (lit[0], lit[-1]) == ((19, 107) if callsign else (28, 99))             # in the middle
    for choice in (CRT, OTHER, NOISE, FADE):
        r = started(choice, callsign)
        if choice == FADE:                                       # it does not move, and has its own test
            assert (r["last"] == stock["last"]).all() and len(r["frames"]) == 1
            continue
        assert (r["last"] == stock["last"]).all() and len(r["frames"]) > 10
        assert not r["h"].read(KEEPING, 1)[0]


@pytest.mark.parametrize("callsign", ["", "N0CALL"])
def test_there_is_time_to_read_it(callsign):
    """At least 0.7 s when nothing moves any more, and no less in all than stock's 1.1 s."""
    stock = started(STOCK, callsign, ("head",))["end"]
    for choice in range(5):
        r = started(choice, callsign)
        ready = r["width"][-1][0] if choice == FADE else next(t for t, f in r["frames"] if (f == r["last"]).all())
        assert r["end"] - ready > 690 and stock - 25 < r["end"] < 1680
        if choice in (CRT, STOCK):
            assert r["end"] == pytest.approx(stock, abs=25)


@pytest.mark.parametrize("choice", [CRT, OTHER, NOISE, FADE])
def test_it_also_ends_on_a_much_slower_processor(choice):
    """Then there is no time left to wait, and less than none must not become a wait without end."""
    r = started(choice, "N0CALL", slower=80)
    assert 1100 < r["end"] < 12000 and (r["last"] == started(STOCK, "N0CALL")["last"]).all()


def test_a_line_opens():
    frames = [f for _, f in started(CRT, "N0CALL")["frames"]]
    wide, high = [int(f.any(0).sum()) for f in frames], [int(f.any(1).sum()) for f in frames]
    assert all(a < b for a, b in zip(wide[:5], wide[1:5])) and all(h <= 16 for h in high[:6])
    assert all(a < b for a, b in zip(high[6:10], high[7:11])) and max(high) > 80


@pytest.mark.parametrize("callsign,left", [("", 0), ("W1AW/P", 55), ("N0CALL", 55), ("N0CALL/QRP", 39)])
def test_the_logo_is_put_together_and_then_the_words_come(callsign, left):
    """G, 9, 0, then REFIT from the bottom to the top, then the line in the zero. left: where stock would begin to write the name."""
    top, below = (19, 101) if callsign else (28, 93)
    name, detail = slice(81, 95) if callsign else slice(0, 0), slice(below, below + 8)
    final = started(OTHER, callsign)["last"]
    frames = [f for _, f in started(OTHER, callsign)["frames"]]
    line = np.s_[top + 16:top + 34, 94:97]
    parts = {**{letter: np.s_[top:top + 50, 25 + 29 * i:50 + 29 * i] for i, letter in enumerate("G90")}, "REFIT": np.s_[top:top + 50, 114:135]}
    masked = lambda f: np.where(np.isin(np.arange(128 * 160).reshape(128, 160), np.arange(128 * 160).reshape(128, 160)[line]), 0, f)
    begun = {part: next(n for n, f in enumerate(frames) if masked(f)[at].any()) for part, at in parts.items()}
    ready = {part: next(n for n, f in enumerate(frames) if (masked(f)[at] == masked(final)[at]).all()) for part, at in parts.items()}
    begun["line"], ready["line"] = (next(n for n, f in enumerate(frames) if test(f[line])) for test in (np.any, lambda f: (f == final[line]).all()))
    order = ["G", "9", "0", "REFIT", "line"]
    assert all(ready[a] < begun[b] for a, b in zip(order, order[1:])) and final[line].all()
    for part in "G90":                                           # each comes up as a whole, in 5 steps
        steps = [f[parts[part]] for f in frames[begun[part]:ready[part] + 1]]
        assert len(steps) == 5 and [int(f.max() & 31) for f in steps] == sorted({int(f.max() & 31) for f in steps})
    grows = [int(np.flatnonzero(f[parts["REFIT"]].any(1))[0]) for f in frames[begun["REFIT"]:ready["REFIT"] + 1]]
    assert grows == sorted(grows, reverse=True) and len(set(grows)) == 10 and grows[-1] == 0
    runs = [np.flatnonzero(f[line].any(1)) for f in frames[begun["line"]:ready["line"] + 1]]
    assert [len(r) for r in runs] == [*range(2, 19, 2)] and all(r[0] + r[-1] == 17 for r in runs)                             # out of its middle
    writing = [f for f in frames if f[name].any() and not f[detail].any()]
    assert len(writing) == len(callsign) and not any(f[name].any() for f in frames[:ready["line"] + 1])
    for f, end in zip(writing, range(1, 99)):                    # a letter at a time, and each of them whole
        assert (f[name, :left + 8 * end] == final[name, :left + 8 * end]).all() and not f[name, left + 8 * end:].any()
    small = [f[detail] for f in frames if f[detail].any()]       # then the small line comes up, all of it
    assert len(small) == 5 and all(((f != 0) == (final[detail] != 0)).all() for f in small) and (small[-1] == final[detail]).all()
    greens = [int(f.max() >> 5 & 63) for f in small]
    assert greens == sorted(set(greens))


@pytest.mark.parametrize("callsign", ["", "N0CALL"])
@pytest.mark.parametrize("after", [30, 150, 330, 480, 650, 800])
def test_a_key_leaves_the_whole_logo_there(callsign, after):
    """FUNC leads to stock's reset, which asks its question below what is there then."""
    assert (started(OTHER, callsign, key=(0x21, after))["last"] == started(OTHER, callsign)["last"]).all()


@pytest.mark.parametrize("callsign", ["", "N0CALL/QRP"])
def test_the_noise_clears_and_the_logo_is_in_it(callsign):
    r = started(NOISE, callsign)
    times, frames = zip(*r["frames"][1:])                        # the first is still empty
    final, free = r["last"], 18 if callsign else 24                # rows above the logo
    assert not r["frames"][0][1].any() and len(frames) == 18 and np.ptp(np.diff(times)) < 2 and times[-1] < 600
    back = final == 0
    noisy = [float((f[back] != 0).mean()) for f in frames]       # the darkest grains are black
    assert noisy[0] > 0.9 and all(a > b for a, b in zip(noisy, noisy[1:])) and noisy[-1] == 0
    there = [float((f == final)[~back].mean()) for f in frames]
    assert there[0] < 0.02 and there[-1] == 1 and there[8] > 0.3 and np.corrcoef(there, noisy)[0, 1] < -0.99
    for f in frames[:12]:                                        # static has no pattern: not across, not down, and below not from one to the next
        grains = f[:free:2, ::2].astype(int) >> 5 & 63             # by their green
        assert (f[:free:2, ::2] == f[1:free:2, 1::2]).all()
        for a, b in ((grains[:, 1:], grains[:, :-1]), (grains[1:], grains[:-1]), (grains[:, 2:], grains[:, :-2])):
            assert abs(np.corrcoef(a.ravel(), b.ravel())[0, 1]) < 0.12
        red, blue = f[:free] & 31, f[:free] >> 11
        assert red.max() <= blue.max() <= 24                     # a cold grey, and not glaring
    greens = [(f[:free:2, ::2].astype(int) >> 5 & 63).ravel() for f in frames[:12]]
    assert all(abs(np.corrcoef(a, b)[0, 1]) < 0.12 for a, b in zip(greens, greens[1:]))


@pytest.mark.parametrize("bright", [10, 45, 100])
def test_the_light_comes_up_and_the_logo_is_there(bright):
    """From dark to what "Backlight" says. Nothing is seen before: the light is off when it is switched on, while the screen is still empty."""
    r = started(FADE, "N0CALL", bright=bright)
    full = 999 * bright // 125
    times, width = zip(*r["width"])
    assert width[0] == 0 and times[0] <= r["lit"][0][0] and len(r["lit"]) == 1
    assert (r["width_at_logo"], width[-1]) == (0, full) and all(a <= b for a, b in zip(width, width[1:])) and len(set(width)) > min(60, full // 2)
    begins, ends = times[1], times[-1]
    assert 650 < ends - begins < 750 and r["end"] - ends > 300 and max(b - a for a, b in zip(times[1:], times[2:])) < 13
    half = width[1 + len(width[1:]) // 2]
    assert 0.2 * full <= half <= 0.3 * full + 1                  # to the eye that is about half


def test_the_others_have_their_light_at_once():
    for choice in (CRT, OTHER, STOCK, NOISE):
        r = started(choice, "N0CALL", bright=45)
        assert [w for _, w in r["width"]] == [999 * 45 // 125]


@pytest.mark.parametrize("after", [0, 300])
def test_a_key_makes_it_light_at_once(after):
    r = started(FADE, "N0CALL", key=(0x101, after), bright=80)
    assert r["width"][-1][1] == 999 * 80 // 125 and r["end"] < max(after, 100) + 70


# ---- and from there to the main screen ----

MAIN_SCREEN, LOOP, ONE_PASS, KEYS_EVERY_MS, WIDTH_OF_LIGHT, LAST_KEYS = 0x0800A7E6, 0x08009414, 0x0800D2B8, 0x080132C0, 0x40000840, 0x200071A0
DARK = 300


def light(h):
    return struct.unpack("<H", h.read(WIDTH_OF_LIGHT, 2))[0]


def frame(h, n):
    """What the link does with one from the main unit."""
    h.write(0x200056A8, LEVELS[n].astype("<u2").tobytes()), h.write(0x20005678, struct.pack("<III", 0x3000A0C8, 0x01810010, 0))
    h.write(NEW_FRAME, b"\1")


@functools.lru_cache(KEPT)
def leaving(choice=CRT, bright=80, data=0, last_keys=0, loops=True, view=0, first=False):
    """Every ms from the end of the start-up screen on, in the interrupt that comes then: (ms, light, screen). data: when the first frame comes;
    view: CW Focus. first: nobody has set the country yet, and EXIT is pressed half a second after the radio asks for it."""
    r = started.__wrapped__(choice, "N0CALL", bright=bright)
    h, c, seen = r["h"], r["clock"], []
    h.returns(0, 0x0800597C, KEYS_EVERY_MS)
    h.write(LAST_KEYS, last_keys), h.write(0x2000894B, bytes([view])), h.write(COUNTRY, bytes([0x80 * (not first)]))
    start, waits, n, inside, asked, answered = c.ms, [], 0, [], [], []

    def interrupt(_):
        if not inside:
            inside.append(1)
            h.interrupt("each_ms", stack=h.u.reg_read(UC_ARM_REG_SP) - 0x100 & ~7)
            same = seen and (seen[-1][2] == h.lcd).all()         # mostly: a copy of every ms would need 1 GB for all these tests
            seen.append((c.ms - start, light(h), seen[-1][2] if same else h.lcd.copy()))
            if asked:
                h.write(Head.KEYS, 0x24 if 500 < c.ms - start - asked[0] < 550 else 0)
            inside.clear()

    c.then = interrupt
    h.u.hook_add(UC_HOOK_CODE, lambda *_: waits.append(c.ms - start), begin=0x0801720C, end=0x0801720C)
    if first:
        at = h.syms["first_start"] & ~1
        h.u.hook_add(UC_HOOK_CODE, lambda *_: asked or asked.append(c.ms - start), begin=at, end=at)
        at = h.syms["country_is_set"] & ~1
        h.u.hook_add(UC_HOOK_CODE, lambda *_: answered.append(c.ms - start), begin=at, end=at)
    if data == 0:
        frame(h, 0)
    run(h, CLEAR, MAIN_SCREEN)
    now = lambda: c.ms - start
    passes = calls(h, ONE_PASS)
    while now() < waits[0] + DARK + (1400 if first else 400):
        if data is not None and now() >= data + 85 * n:
            frame(h, n)
            n += 1
        if loops:
            run(h, LOOP, LOOP + 4)
        h.u.reg_write(UC_ARM_REG_SP, h.stack)
        c.add(1000)
    assert not loops or len(passes) > 100
    c.then = lambda ms: None
    return dict(seen=seen, cleared=waits[0], h=h, logo=r["last"], asked=asked, answered=answered)


@pytest.mark.parametrize("choice,bright", [(CRT, 80), (OTHER, 80), (STOCK, 45), (NOISE, 100), (FADE, 10)])
def test_it_fades_to_the_main_screen(choice, bright):
    """Down on the start-up screen, up on a main screen that is complete, and nothing changes at once in between."""
    r, full = leaving(choice, bright), 999 * bright // 125
    before = [(ms, w) for ms, w, _ in r["seen"] if ms < r["cleared"] - 1]
    after = [(ms, w, f) for ms, w, f in r["seen"] if ms > r["cleared"] + 1]
    assert 140 < r["cleared"] < 175 and before[0][1] > 0.8 * full and before[-1][1] <= 0.01 * full + 1
    assert all(a >= b and a - b < 0.13 * full + 1 for (_, a), (_, b) in zip(before, before[1:]))
    assert all((f == r["logo"]).all() for ms, _, f in r["seen"] if ms < r["cleared"] - 1)
    dark = [ms for ms, w, _ in after if not w]
    assert dark[-1] - r["cleared"] < 120                         # what the head needs to draw the main screen, and the first steps
    lit = [(ms, w) for ms, w, _ in after if w]
    assert all(a <= b for (_, a), (_, b) in zip(lit, lit[1:])) and lit[-1][1] == full
    done = next(ms for ms, w in lit if w == full)
    assert done < 500 and (bright < 20 or 190 < done - lit[0][0]) and done - lit[0][0] < 245
    assert all(b - a <= 0.05 * full + 1 for (_, a), (_, b) in zip(lit, lit[1:]))
    half = next(w for ms, w in lit if ms > (lit[0][0] + done) / 2)
    assert 0.15 * full <= half <= 0.45 * full + 1                # to the eye that is about half


@pytest.mark.parametrize("data", [0, 260, 400, None])
def test_the_light_waits_for_the_main_unit_but_not_for_long(data):
    """Or one would see 00.0V and -256dBm, which stock shows until the first frame is there."""
    r = leaving(data=data)
    empty = leaving(data=None)["seen"][-1][2]                    # what a head shows that hears nothing
    dark = [ms for ms, w, _ in r["seen"] if ms > r["cleared"] + 1 and not w][-1] - r["cleared"]
    first = next(f for ms, w, f in r["seen"] if ms > r["cleared"] + 1 and w)
    volts, dbm = np.s_[:12, 118:], np.s_[76:88, 100:]
    if data is None:
        assert DARK < dark < DARK + 40 and (first[volts] == empty[volts]).all()
    else:
        assert dark < max(120, data - r["cleared"] + 60) and (first[volts] != empty[volts]).any() and (first[dbm] != empty[dbm]).any()
    assert r["seen"][-1][1] == 639


def test_the_first_start_asks_when_the_light_is_up():
    """Once, on a main screen that is complete. After EXIT it is there again, as if nothing had been asked."""
    from screen import text
    r, usual = leaving(first=True), leaving()
    (asked,), (answered,) = r["asked"], r["answered"]
    question = next(f for ms, _, f in r["seen"] if ms > asked + 200)[:14, 3:59]
    title = lambda f: (f[:14, 3:59] == question).all()
    assert next(ms for ms, w, _ in r["seen"] if ms > r["cleared"] + 1 and w == 639) <= asked < 700 and 500 < answered - asked < 600
    before, during, after = ([f for ms, _, f in r["seen"] if a < ms < b] for a, b in ((0, asked), (asked + 60, answered - 1), (answered + 120, 1e9)))
    assert text(during[0], 3, 0, 7)[0] == "Country" and len(during) > 400 and len(after) > 300
    assert not any(map(title, before)) and all(map(title, during)) and not any(map(title, after))
    assert all(w == 639 for ms, w, _ in r["seen"] if ms > asked)
    volts, mode = np.s_[:12, 118:], np.s_[:12, :118]
    assert all((after[-1][part] == usual["seen"][-1][2][part]).all() for part in (volts, mode)) and after[-1][volts].any()
    assert r["h"].call("is_set_up")


def test_the_light_does_not_depend_on_the_main_loop():
    """A menu, say, is a loop of its own. The interrupt goes on in it."""
    r = leaving(data=None, loops=False)
    assert DARK < next(ms for ms, w, _ in r["seen"] if ms > r["cleared"] + 1 and w) - r["cleared"] < DARK + 40
    assert r["seen"][-1][1] == 639


@pytest.mark.parametrize("key,fades", [(0, True), (0x200, True), (0x101, False), (0x21, False)])
def test_with_a_key_down_it_goes_on_at_once(key, fades):
    """As in stock, and the light stays for the question of its reset. POWER is still down when it was held to switch on."""
    r = leaving(last_keys=key)
    widths = {w for _, w, _ in r["seen"]}
    assert (0 in widths and r["cleared"] > 140) if fades else (widths == {639} and r["cleared"] < 5)


def test_then_the_light_is_left_alone():
    """Backlight can be set again, and the keys are looked at every ms as before."""
    h = leaving.__wrapped__(STOCK)["h"]
    h.write(WIDTH_OF_LIGHT, struct.pack("<H", 123))
    writes, looks, passes = [], calls(h, KEYS_EVERY_MS), calls(h, ONE_PASS)
    h.u.hook_add(UC_HOOK_MEM_WRITE, lambda *a: writes.append(a), begin=WIDTH_OF_LIGHT, end=WIDTH_OF_LIGHT + 1)
    for _ in range(400):
        h.call("each_ms")
    for _ in range(20):
        run(h, LOOP, LOOP + 4)
    assert light(h) == 123 and not writes and len(looks) == 400 and len(passes) == 20


def test_a_choice_that_only_exists_for_switching_on_is_crt_when_switching_off():
    assert all((a == b).all() for (_, a), (_, b) in zip(switched_off(NOISE)["frames"], switched_off(CRT)["frames"], strict=True))


@pytest.mark.parametrize("choice", [CRT, OTHER, STOCK, NOISE, FADE])
@pytest.mark.parametrize("after", [0, 150, 400, 700])
def test_a_key_ends_it_but_power_does_not(choice, after):
    """Stock looks at the keys when 100 ms have passed. FUNC held then leads to its reset."""
    for key in (0x21, 0x101):
        ended = started(choice, "N0CALL", key=(key, after))["end"]
        assert ended < max(after, 100) + 70
    assert started(choice, "N0CALL", key=(0x200, after))["end"] == pytest.approx(started(choice, "N0CALL")["end"], abs=5)


# ---- the choices, and the memory ----

def test_the_list_ends_with_stock():
    """It is saved as 2 all the same, also where there are four. When switching off, 3 does not exist."""
    for on, wanted in ((False, (0, 1, 2, 0)), (True, (0, 1, 4, 2, 3))):
        for n, want in enumerate(wanted):
            h = Head(*HEAD)
            choose(h, **{"on" if on else "off": n})
            _, last, now = struct.unpack("<2hI", h.read(h.syms["power_on" if on else "power_off"], 8))
            assert last == 2 + 2 * on and h.call(now & ~1, on) == want


def test_any_choice_can_follow_any_other():
    """One of them is saved in another place than the rest."""
    h = Head(*HEAD)
    _, last, now, change = struct.unpack("<2h2I", h.read(h.syms["power_on"], 12))
    for n in (3, 4, 3, 0, 3, 1, 3, 2, 4, 2, 3, 3, 0):
        off = h.read(OURS, 1)[0] & 0x3F
        h.call(change & ~1, 1, n)
        assert h.call(now & ~1, 1) == n and h.read(OURS, 1)[0] & 0x3F == off


def test_the_memory_for_the_picture_is_used_by_nothing_else():
    """A pattern in it is still there after a session with menus, lists and the main screen, and the stack stays clear of it."""
    d = desk()
    free = [(PIXELS, 23 * WIDTH), (PICTURE, 0x28), (HIGH, 45 * WIDTH), (COLOURS, 0x200)]
    for at, size in free:
        d.h.write(at, b"\xA5" * size)
    d.h.write(KEEPING, b"\0")
    d.system(("volume", 8), 0x101, 0x101, ("dial", 1), 0x101, 0x12, 0x22, 0x21), d.passes(5), d.menu(0x44, ("dial", 1), 0x24)
    for levels in LEVELS:
        d.h.spectrum(levels)
        d.passes(1)
    assert all(d.h.read(at, size) == b"\xA5" * size for at, size in free) and not d.h.read(KEEPING, 1)[0]


@pytest.mark.parametrize("day", [False, True])
@pytest.mark.parametrize("choice", [CRT, OTHER])
def test_there_is_room_for_the_stack(choice, day):
    """Down to the colours. The interrupts need up to 400 bytes on top of it."""
    h = busy("all")
    h.write(0x20008948, bytes([day])), h.call("use_daylight")
    end = COLOURS + 0x200
    h.write(end, b"\xA5" * (0x2000C000 - end))
    choose(h, off=choice)
    h.stack = 0x2000C000 - 0x100                                 # the main loop's own share
    h.stub(LIGHT, LIGHT, lambda *_: 0)
    Clock(h)
    h.call("switch_off")
    used = np.frombuffer(h.read(end, 0x2000C000 - end), "u1") != 0xA5
    assert np.flatnonzero(used)[0] > 600


@pytest.mark.parametrize("choice", [CRT, OTHER, NOISE, FADE])
def test_there_is_room_for_the_stack_at_the_start(choice):
    end = COLOURS + 0x200
    h = started(choice, "N0CALL/QRP", mark=end)["h"]
    used = np.frombuffer(h.read(end, h.stack - end), "u1") != 0xA5
    assert used.any() and np.flatnonzero(used)[0] > 600


# ---- dit dit ----

def beep(h, n):
    h.write(BEEP, n == 1)
    h.write(OURS + 1, bytes([h.read(OURS + 1, 1)[0] & 0x7F | (n == 2) << 7]))


def test_the_head_asks_for_it():
    """And for the cut together with the picture, if that is CRT."""
    d = Desk()
    h, frames = d.h, []
    h.write(0x20007601, b"\1"), h.write(0x20007602, b"\0")
    h.returns(0, 0x0800E674, 0x080137FC, 0x08005324, 0x08005308)
    h.stub(0x080137D8, 0x080137D8, lambda p, n, *_: frames.append(h.read(p, n)))
    for n in range(3):
        beep(h, n)
        frames.clear()
        h.write(0x200075FC, 0), h.call(0x0800F914)
        frame, = frames
        assert (frame[0x37] & DIT_DIT > 0) == (n == 2) and (frame[0x2B] & 8 > 0) == (n == 1)
        flags = h.word(FLAGS)
        for off in (CRT, OTHER, STOCK, NOISE):
            for leaving in (0, SWITCH_OFF):                      # the rest of the time the byte is as it was
                choose(h, off=off), h.write(FLAGS, flags | leaving), h.write(0x200075FC, 0), h.call(0x0800F914)
                assert frames[-1][0x37] == (n == 2) * DIT_DIT | (off in (CRT, NOISE) and leaving > 0) * TOGETHER
                assert frames[-1][0x25] >> 7 == (leaving > 0)
        h.write(FLAGS, flags)
    h.write(BEEP, 1), h.write(0x200075FC, 0), h.call(0x0800F914)                               # an older head has saved "Enable" since
    assert not frames[-1][0x37] & DIT_DIT and frames[-1][0x2B] & 8


@functools.cache
def farewell(wpm=20, hz=700, extra=DIT_DIT, tune=False, patches=MAIN, mode=CW, volume=8, make=Ear, later=0, more=0):
    """The main unit from the frame that switches it off until it has been switched on again for a while: the sounds of the sidetone and of the
    speaker, when it answers and when it is switched on (ms), and how often it saved the calibration."""
    r = ear(hz=hz, names=patches, mode=mode, volume=volume, make=make)
    r.settings[0x3C] = wpm
    r.settings[0x2B] = r.settings[0x2B] & ~8 | tune << 3
    r.passes(10), r.run_for(later)
    r.settings[0x25] |= SWITCH_OFF >> 8
    r.settings[0x37] |= extra
    r.returns(0, 0x08005030)                                     # saves the calibration
    waits, when, began, goes_on = [], {"saved": 0}, r.at, r.run_for

    def wait(ms):
        """One of its delays, or a pass of its main loop."""
        waits.append(ms)
        if r.word(0x2000D7F4) & 4 and "on" not in when:
            when.setdefault("answers", (r.at - began) / 48)
            if waits[-9:] == [100] * 9:                          # it waits for POWER, and there it is
                r.settings[0x25] &= ~(SWITCH_OFF >> 8)
                r.settings[0x37] &= ~(DIT_DIT | TOGETHER)
                when["on"] = (r.at - began) / 48
                r.write(r.FRAME, bytes(r.settings)), r.write(0x2000D751, b"\1")
        goes_on(ms)

    def playing(uc, *_):
        """Stock asks if the tune is over, again and again: 1 ms each time."""
        r.wait = 1
        uc.reg_write(UC_ARM_REG_R0, r.word(0x2000D9D4) == 0)
        uc.emu_stop()

    r.run_for = wait
    r.u.hook_add(UC_HOOK_CODE, lambda *_: when.update(saved=when["saved"] + 1), begin=0x0800EA84, end=0x0800EA84)
    r.u.hook_add(UC_HOOK_CODE, playing, begin=0x0800F1E8, end=0x0800F1E8)
    for name, at in (("amplifier off", 0x0800C4B6), ("cut", 0x0800C4C6)):
        r.u.hook_add(UC_HOOK_CODE, lambda *_, name=name: when.setdefault(name, (r.at - began) / 48), begin=at, end=at)
    r.take(), r.log.clear()
    r.passes(60 + more)
    side, speaker, *_ = r.take()
    when["audible"] = np.concatenate([row[3] for row in r.log])                                 # what is left of it behind the amplifier
    when["frames"] = [((sent - began) / 48, (done - began) / 48, frame) for sent, done, frame in getattr(r, "frames", []) if done and done > began]
    return side, speaker, when


@pytest.mark.parametrize("wpm,hz,mode", [(5, 600, CW), (12, 440, CW), (20, 700, CW), (20, 700, USB), (35, 850, CW), (50, 600, CW)])
def test_two_dits_at_the_tone_and_the_speed_of_the_operator(wpm, hz, mode):
    side, speaker, when = farewell(wpm, hz, mode=mode)
    dit = 48 * 1200 / wpm
    first, second = parts(side)
    assert len(first) == len(second) == pytest.approx(dit + 576, abs=60)                       # sidetone-main lets it fade for 12 ms
    starts = np.flatnonzero(side)[0], len(side) - np.flatnonzero(side[::-1])[0] - len(second)
    assert starts[1] - starts[0] == pytest.approx(4 * dit, abs=100)                            # a dit and the space between two letters
    if wpm <= 35:
        assert pitch(first) == pytest.approx(hz, abs=2)
    ends = (starts[1] + len(second)) / 48
    assert when["saved"] == 1 and starts[0] / 48 < 60 and ends + 50 < when["answers"] < max(1200, ends + 250)         # it is over before the head switches off


def test_it_is_as_loud_as_the_sidetone():
    assert np.abs(farewell()[0]).max() == pytest.approx(np.abs(dits(ear(hz=700), 6)[0]).max(), rel=0.02)


def test_only_when_it_is_asked_for():
    """Not for the other two choices, not from an older head, and never when it is switched on."""
    side, _, when = farewell()
    assert not side[int(48 * when["on"]):].any() and side.any()
    assert not farewell(extra=0)[0].any()
    side, _, when = farewell(extra=0, tune=True)                 # "Enable": stock's tunes, as in stock
    off, on = side[:int(48 * when["on"])], side[int(48 * when["on"]):]
    assert off.any() and on.any()
    older = tuple(name for name in MAIN if name != "power-main")
    assert not farewell(patches=older)[0].any()
    again, _, before = farewell(extra=0, tune=True, patches=older)
    assert (side == again).all() and {k: v for k, v in when.items() if k != "audible"} == {k: v for k, v in before.items() if k != "audible"}


def test_the_other_choices_switch_off_as_fast_as_ever():
    older = tuple(name for name in MAIN if name != "power-main")
    ours, old = farewell(extra=0)[2], farewell(extra=0, patches=older)[2]
    assert ours["answers"] == old["answers"] and ours["on"] == old["on"] and (ours["audible"] == old["audible"]).all()
    assert farewell()[2]["answers"] == pytest.approx(farewell(extra=0)[2]["answers"], abs=2)


# ---- the cut together with the picture ----

class Linked(Ear):
    """With stock's own code that sends the frames to the head, at 115200 baud."""
    stuck = False

    def returns(self, value, *where):
        if 0x0800E65C in where:
            where = tuple(a for a in where if a != 0x0800E65C)
            self.frames = []
            self.stub(0x08007020, 0x08007020, self.send), self.stub(0x08012194, 0x08012194, self.sent)
            super().returns(0, 0x0800709C, 0x0801220C, 0x08012504, 0x08011C14, 0x08011C2C)
        super().returns(value, *where)

    def send(self, where, count, *_):
        self.frames.append([self.at, 0, self.read(where, count)])

    def sent(self, channel, *_):
        if channel != 0x400264A0 or self.stuck or self.at - self.frames[-1][0] < 0x174 * 10 / 115200 * 48000:
            return 0
        self.frames[-1][1] = self.frames[-1][1] or self.at
        return 1


class Stuck(Linked):
    def send(self, *a):
        self.stuck = self.at > 48000 * 0.3
        super().send(*a)


def says_so(when):
    """When the first whole frame with the answer is with the head."""
    return next(done for _, done, frame in when["frames"] if frame[4] & 4)


def test_a_frame_goes_to_the_head_every_85_ms():
    began = [sent for sent, *_ in farewell(extra=0, make=Linked)[2]["frames"]]
    assert len(began) > 10 and np.diff(began) == pytest.approx(85, abs=2)


@pytest.mark.parametrize("later", range(0, 88, 8))
def test_the_cut_comes_with_the_answer(later):
    """Wherever the frames are at that moment. One hears the band until then, and nothing after it."""
    side, _, when = farewell(extra=TOGETHER, make=Linked, later=later)
    speaker = when["audible"]
    assert 0 <= when["cut"] - says_so(when) < 5 and when["amplifier off"] <= when["cut"] < 220 and when["saved"] == 1
    cut = int(48 * when["cut"])
    assert all(speaker[i:i + 480].any() for i in range(0, cut - 960, 480))
    assert not speaker[cut:int(48 * when["on"])].any() and not side[:int(48 * when["on"])].any()


@pytest.mark.parametrize("later", [0, 30, 60])
@pytest.mark.parametrize("wpm,tune,length", [(5, False, 1200), (20, False, 300), (20, True, 300), (50, False, 120)])
def test_the_dits_or_the_tune_are_over_before_the_cut(wpm, tune, length, later):
    """And the band is silent as soon as they begin."""
    kw = dict(extra=TOGETHER | (0 if tune else DIT_DIT), tune=tune, make=Linked)
    side, _, when = farewell(wpm, later=later, **kw)
    whole = farewell(wpm, make=Linked, extra=kw["extra"] & ~TOGETHER, tune=tune, later=later)[0]
    on = int(48 * when["on"])
    last = np.flatnonzero(side[:on])[-1] / 48
    assert last == pytest.approx(length + 14, abs=16) and np.count_nonzero(side[:on]) == pytest.approx(np.count_nonzero(whole[:on]), abs=32)
    assert 0 <= when["cut"] - says_so(when) < 5 and last < when["cut"] < last + 160
    assert not when["audible"][960:on].any()


def test_without_an_answer_on_its_way_the_cut_comes_all_the_same():
    """The link is stuck. Then it is over after 0.3 s, and the head goes on by its own clock."""
    when = farewell(extra=TOGETHER, make=Stuck)[2]
    assert 290 < when["cut"] < 420 and not any(frame[4] & 4 for *_, frame in when["frames"])


def test_other_pictures_and_older_heads_have_stocks_timing():
    """The answer and the cut after 1 s, the band silent at once."""
    older = tuple(name for name in MAIN if name != "power-main")
    for tune in (False, True):
        ours, old = (dict(farewell(extra=0, tune=tune, patches=p)[2]) for p in (MAIN, older))
        sound, old_sound = ours.pop("audible"), old.pop("audible")
        assert ours == old and (sound == old_sound).all() and 1000 <= ours["cut"] < 1030 and not sound[960:48 * 1000].any()


def test_it_can_be_switched_on_again():
    """As after stock's way: the same sound, the same level."""
    heard = []
    for extra in (0, TOGETHER):
        _, _, when = farewell(extra=extra, make=Linked, more=100)
        after = when["audible"][int(48 * when["on"]) + 48 * 700:]
        heard.append(np.sqrt((after ** 2).mean()))
        frame = when["frames"][-1][2]
        assert len(after) > 4800 and not frame[4] & 4
    assert heard[0] > 0 and heard[1] == pytest.approx(heard[0], rel=0.1)
