"""Switching on and off: the moving pictures, the choices for them, and "dit dit"."""
import functools
import struct
import time

import numpy as np
import pytest
from emu import RUNNING, SETTINGS, STOP, UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_ARM_REG_R3, UC_ARM_REG_SP, UC_HOOK_CODE, \
    UC_HOOK_MEM_WRITE, Head
from test_colour import head as painted
from test_keyer import HEAD
from test_menu import CMP, desk
from test_sidetone import CW, MAIN, USB, dits, ear, parts
from test_tone import pitch
from test_xit import Desk
from unicorn import UC_HOOK_BLOCK

CRT, OTHER, STOCK, NOISE = range(4)                              # NOISE: when switching on only
OURS, BEEP, TICKS, KEEPING, NEW_FRAME = SETTINGS + 0x5C, 0x20008070, 0x200055D4, 0x20008876, 0x20000334
PIXELS, PICTURE, HIGH, COLOURS = 0x20008880, 0x20009780, 0x200098C0, 0x2000B440
FLAGS, SWITCH_OFF, EXTRA, DIT_DIT = SETTINGS + 0x24, 0x8000, SETTINGS + 0x37, 8
START_UP, LOGO, CLEAR, RESET_MENU = 0x0800A494, 0x0800A5B8, 0x0800A640, 0x0800A680
PAINT, RESTART, LIGHT, BYE = 0x0800C170, 0x0800C0BE, 0x08013114, 0x08009978
WIDTH, HEIGHT = 160, 128


def choose(h, off=CRT, on=CRT):
    h.write(OURS, bytes([h.read(OURS, 1)[0] & 15 | off << 4 | on << 6]))


class Clock:
    """The head's ms counter. Time passes while it waits, 1 us for every pixel it sends, and for the code: 64 MHz, 1.8 clocks an
    instruction, of 2.6 bytes. Keeps the screen as it is whenever the code waits, or begins a new picture around the middle."""

    def __init__(self, h, slower=1):
        self.h, self.us, self.frames, self.at, self.then = h, 0.0, [], None, lambda ms: None
        h.u.hook_add(UC_HOOK_BLOCK, lambda uc, a, size, _: self.add(size / 2.6 * 1.8 / 64 * slower))
        h.u.hook_add(UC_HOOK_CODE, self.window, begin=0x080118A4, end=0x080118A4)
        h.on_delay, send = self.wait, h._pixels
        h._pixels = lambda data: (send(data), self.add(len(data) / 2))
        h.u.ctl_flush_tb()

    @property
    def ms(self):
        return self.us / 1000

    def add(self, us):
        self.us += us
        if int(self.ms) != self.at:
            self.at = int(self.ms)
            self.h.write(TICKS, self.at)
            self.then(self.at)

    def window(self, uc, *_):
        x0, x1, y0, y1 = (uc.reg_read(UC_ARM_REG_R0 + i) for i in range(4))
        if (x0, x1, y0 + y1) == (0, WIDTH - 1, HEIGHT - 1):
            self.keep()

    def wait(self, ms):
        self.keep()
        self.add(1000 * ms)

    def keep(self):
        if not self.frames or (self.frames[-1][1] != self.h.lcd).any():
            self.frames.append((self.ms, self.h.lcd.copy()))


def run(h, start, stop):
    """Code that does not come back."""
    h.u.hook_add(UC_HOOK_CODE, lambda uc, *_: uc.emu_stop(), begin=stop, end=stop), h.u.ctl_flush_tb()
    h.u.reg_write(UC_ARM_REG_SP, h.stack)
    RUNNING[h.u] = time.monotonic()                              # not for ever
    h.u.emu_start(start | 1, 0)
    del RUNNING[h.u]
    assert h.u.reg_read(UC_ARM_REG_PC) == stop


def calls(h, *where):
    seen = []
    for at in where:
        h.u.hook_add(UC_HOOK_CODE, lambda uc, a, *_: seen.append(a), begin=at, end=at)
    h.u.ctl_flush_tb()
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
    top, step, rows, colours, _ = struct.unpack("<5i", h.read(PICTURE, 20))
    pixels = np.frombuffer(h.read(PIXELS, 24 * WIDTH) + h.read(HIGH, (rows - 24) * WIDTH), "u1").reshape(rows, WIDTH)
    assert 0 < pixels.max() + 1 <= colours <= 128
    return np.frombuffer(h.read(COLOURS, 2 * colours), "<u2")[pixels], slice(top, top + rows * step, step)


def keep_only(h):
    """Switch off, but stop once the picture is there. Whether the screen is still as it was."""
    choose(h, off=CRT)
    before, untouched = h.lcd.copy(), []

    def stop(uc, kind, at, size, value, _):
        if not value:
            untouched.append(bool((h.lcd == before).all()))
            uc.emu_stop()

    h.u.hook_add(UC_HOOK_MEM_WRITE, stop, begin=KEEPING, end=KEEPING), h.u.ctl_flush_tb()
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

        h.u.hook_add(UC_HOOK_CODE, look, begin=at + 4, end=at + 4), h.u.ctl_flush_tb()
        for r in range(UC_ARM_REG_R0, UC_ARM_REG_R0 + 13):
            h.u.reg_write(r, 0x1111 * (r - UC_ARM_REG_R0))
        h.call(at, 0x20003000, 2)
    assert seen[0] == seen[1] and seen[0][UC_ARM_REG_R3 - UC_ARM_REG_R0] == 0x40013000


# ---- off ----

@functools.cache
def switched_off(choice, patches=HEAD, answer=1050, slow=False):
    """The stock routine that switches off, with POWER held. The main unit answers so many ms after it has been asked."""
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
    run(h, 0x0800C02C, RESTART)
    return dict(before=before, frames=c.frames, events=events, paints=paints, width=width, bright=bright, end=c.ms, h=h, last=h.lcd.copy())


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
    assert when["asked"] - when["saved"] < 5 and 700 < when["dark"] < 1000
    assert ours["end"] < stock["end"] + 5
    assert not ours["last"].any() and not ours["h"].read(KEEPING, 1)[0]


@pytest.mark.parametrize("choice", [CRT, OTHER])
def test_it_waits_for_a_main_unit_that_needs_longer(choice):
    """1.5 s for slow dits, and with none at all as long as stock."""
    for answer, most in ((1550, 1700), (1e9, 4200)):
        ours = switched_off(choice, answer=answer)
        assert answer == 1e9 or ours["end"] >= answer
        assert ours["end"] < most and names(ours["events"])[-1] == "dark"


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
        was = h.u.context_save()
        h.u.reg_write(UC_ARM_REG_SP, h.u.reg_read(UC_ARM_REG_SP) - 0x100 & ~7), h.u.reg_write(UC_ARM_REG_LR, STOP | 1)
        h.u.emu_start(0x0800F914 | 1, STOP)
        h.u.context_restore(was)
        taking.append(max(np.frombuffer(h.read(0x200056A8, 2 * WIDTH), "<u2")))

    h.write(0x200075F4, 1)
    interrupt(1)
    assert taking == [30]                                        # as usual
    h.on_delay = interrupt
    h.u.hook_add(UC_HOOK_CODE, lambda *_: strongest.append(max(np.frombuffer(h.read(0x200056A8, 2 * WIDTH), "<u2"))), begin=PAINT, end=PAINT)
    h.u.ctl_flush_tb()
    h.call("switch_off")                                         # the clock stands still here, so it waits in full
    assert len(taking) > 800 and len(strongest) == 20 and h.read(0x20005678, 1)[0] == 120
    assert all(a + 1 >= b for a, b in zip(strongest, strongest[1:])) and strongest[0] > 26 and strongest[-1] <= 2 and taking[-1] <= 2
    interrupt(1), interrupt(1)
    assert taking[-1] == 30                                      # and then again: its answer comes in such a frame


# ---- on ----

@functools.cache
def started(choice, callsign="", patches=HEAD, key=(None, 0), slower=1, mark=0):
    """Stock's start-up routine from its first line until the screen is cleared for the main screen. key: (which, after so many ms)."""
    h = Head(*patches)
    h.lcd[:] = 0
    h.call(0x08017280), h.call(0x0801720C)
    h.returns(0, 0x0801315C, 0x08006F68, 0x080072D0, 0x080101A8, 0x08010D40, 0x08013130, LIGHT, 0x0800F8E8, 0x08005980)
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
    return dict(frames=c.frames, end=c.ms, last=h.lcd.copy(), h=h)


@pytest.mark.parametrize("callsign", ["", "N0CALL", "W1AW/P", "N0CALL/QRP"])
def test_all_of_them_end_with_the_logo_and_the_name(callsign):
    stock = started(STOCK, callsign)
    assert len(stock["frames"]) == 1 and (stock["last"] != 0).sum() > 600
    for choice in (CRT, OTHER, NOISE):
        r = started(choice, callsign)
        assert (r["last"] == stock["last"]).all() and len(r["frames"]) > 10
        assert not r["h"].read(KEEPING, 1)[0]
        settled = next(t for t, f in r["frames"] if (f == stock["last"]).all())
        assert settled < 850                                     # and there is time to look at it


@pytest.mark.parametrize("callsign", ["", "N0CALL"])
def test_starting_takes_as_long_as_in_stock(callsign):
    stock = started(STOCK, callsign, ("head",))["end"]
    for choice in range(4):
        assert started(choice, callsign)["end"] == pytest.approx(stock, abs=25)


@pytest.mark.parametrize("choice", [CRT, OTHER, NOISE])
def test_it_also_ends_on_a_much_slower_processor(choice):
    """Then there is no time left to wait, and less than none must not become a wait without end."""
    r = started(choice, "N0CALL", slower=80)
    assert 1500 < r["end"] < 12000 and (r["last"] == started(STOCK, "N0CALL")["last"]).all()


def test_a_line_opens():
    frames = [f for _, f in started(CRT, "N0CALL")["frames"]]
    wide, high = [int(f.any(0).sum()) for f in frames], [int(f.any(1).sum()) for f in frames]
    assert all(a < b for a, b in zip(wide[:5], wide[1:5])) and all(h <= 16 for h in high[:6])
    assert all(a < b for a, b in zip(high[6:10], high[7:11])) and max(high) > 80


@pytest.mark.parametrize("callsign,left", [("", 59), ("W1AW/P", 55), ("N0CALL", 55), ("N0CALL/QRP", 39)])
def test_the_dish_sends_and_then_the_name_comes(callsign, left):
    """left: where stock begins to write it."""
    count = len(callsign or "XIEGU")
    final = started(OTHER, callsign)["last"]
    frames = [f for _, f in started(OTHER, callsign)["frames"]]
    gold = np.bincount(final[89:].ravel())[1:].argmax() + 1
    waves = [int((f[:89] == gold).sum()) for f in frames]
    assert (final[:89] == gold).sum() == 0 and sum(w > 0 for w in waves) == 6
    sent = [w for w in waves if w]
    assert sent[:3] == sent[3:] and sent[0] < sent[1] < sent[2]
    lit = [int((f[:89] != 0).sum()) for f in frames]
    sending = [n for n, w in zip(lit, waves) if w]
    assert lit[-1] == max(lit) and sending[0] < sending[1] < sending[2] == lit[-1] and sending[:3] == sending[3:]          # one more each time
    name = [int(f[89:].any(0).sum()) for f in frames]
    grows = [n for n in name if n]
    assert not any(n for n, w in zip(name, waves) if w) and grows == sorted(set(grows)) and len(grows) == count
    for n, f in enumerate(frames[-count:]):                      # a letter at a time, and each of them whole
        assert (f[89:, :left + 8 * n + 8] == final[89:, :left + 8 * n + 8]).all() and not f[89:, left + 8 * n + 8:].any()


@pytest.mark.parametrize("callsign", ["", "N0CALL/QRP"])
def test_the_noise_clears_and_the_logo_is_in_it(callsign):
    r = started(NOISE, callsign)
    times, frames = zip(*r["frames"][1:])                        # the first is still empty
    final = r["last"]
    assert not r["frames"][0][1].any() and len(frames) == 18 and np.ptp(np.diff(times)) < 2 and times[-1] < 600
    back = final == 0
    noisy = [float((f[back] != 0).mean()) for f in frames]       # the darkest grains are black
    assert noisy[0] > 0.9 and all(a > b for a, b in zip(noisy, noisy[1:])) and noisy[-1] == 0
    there = [float((f == final)[~back].mean()) for f in frames]
    assert there[0] < 0.02 and there[-1] == 1 and there[8] > 0.3 and np.corrcoef(there, noisy)[0, 1] < -0.99
    for f in frames[:12]:                                        # static has no pattern: not across, not down, and below not from one to the next
        grains = f[:36:2, ::2].astype(int) >> 5 & 63             # above the logo, by their green
        assert (f[:36:2, ::2] == f[1:36:2, 1::2]).all()
        for a, b in ((grains[:, 1:], grains[:, :-1]), (grains[1:], grains[:-1]), (grains[:, 2:], grains[:, :-2])):
            assert abs(np.corrcoef(a.ravel(), b.ravel())[0, 1]) < 0.12
        red, blue = f[:36] & 31, f[:36] >> 11
        assert red.max() <= blue.max() <= 24                     # a cold grey, and not glaring
    greens = [(f[:36:2, ::2].astype(int) >> 5 & 63).ravel() for f in frames[:12]]
    assert all(abs(np.corrcoef(a, b)[0, 1]) < 0.12 for a, b in zip(greens, greens[1:]))


def test_a_choice_that_only_exists_for_switching_on_is_crt_when_switching_off():
    assert all((a == b).all() for (_, a), (_, b) in zip(switched_off(NOISE)["frames"], switched_off(CRT)["frames"], strict=True))


@pytest.mark.parametrize("choice", [CRT, OTHER, STOCK, NOISE])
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
    for on, wanted in ((False, (0, 1, 2, 0)), (True, (0, 1, 3, 2))):
        for n, want in enumerate(wanted):
            h = Head(*HEAD)
            choose(h, **{"on" if on else "off": n})
            _, last, now = struct.unpack("<3I", h.read(h.syms["power_on" if on else "power_off"], 12))
            assert last == 2 + on and h.call(now & ~1, on) == want


def test_the_memory_for_the_picture_is_used_by_nothing_else():
    """A pattern in it is still there after a session with menus, lists and the main screen, and the stack stays clear of it."""
    d = desk()
    free = [(PIXELS, 24 * WIDTH), (PICTURE, 0x80), (HIGH, 44 * WIDTH), (COLOURS, 0x200)]
    for at, size in free:
        d.h.write(at, b"\xA5" * size)
    d.h.write(KEEPING, b"\0")
    d.system(("volume", 9), 0x101, ("dial", 1), 0x101, 0x24), d.passes(5), d.menu(0x44, ("dial", 1), 0x24)
    for levels in LEVELS:
        d.h.spectrum(levels)
        d.passes(1)
    assert all(d.h.read(at, size) == b"\xA5" * size for at, size in free) and not d.h.read(KEEPING, 1)[0]


@pytest.mark.parametrize("choice", [CRT, OTHER])
def test_there_is_room_for_the_stack(choice):
    """Down to the colours. The interrupts need up to 400 bytes on top of it."""
    h = busy("all")
    end = COLOURS + 0x200
    h.write(end, b"\xA5" * (0x2000C000 - end))
    choose(h, off=choice)
    h.stack = 0x2000C000 - 0x100                                 # the main loop's own share
    h.stub(LIGHT, LIGHT, lambda *_: 0)
    Clock(h)
    h.call("switch_off")
    used = np.frombuffer(h.read(end, 0x2000C000 - end), "u1") != 0xA5
    assert np.flatnonzero(used)[0] > 600


@pytest.mark.parametrize("choice", [CRT, OTHER, NOISE])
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
    h.write(BEEP, 1), h.write(0x200075FC, 0), h.call(0x0800F914)                               # an older head has saved "Enable" since
    assert not frames[-1][0x37] & DIT_DIT and frames[-1][0x2B] & 8


@functools.cache
def farewell(wpm=20, hz=700, extra=DIT_DIT, tune=False, patches=MAIN, mode=CW, volume=8):
    """The main unit from the frame that switches it off until it has been switched on again for a while: the sounds of the sidetone and of the
    speaker, when it answers and when it is switched on (ms), and how often it saved the calibration."""
    r = ear(hz=hz, names=patches, mode=mode, volume=volume)
    r.settings[0x3C] = wpm
    r.settings[0x2B] = r.settings[0x2B] & ~8 | tune << 3
    r.passes(10)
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
                r.settings[0x37] &= ~DIT_DIT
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
    r.u.hook_add(UC_HOOK_CODE, playing, begin=0x0800F1E8, end=0x0800F1E8), r.u.ctl_flush_tb()
    r.take()
    r.passes(60)
    side, speaker, *_ = r.take()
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
    assert (side == again).all() and when == before


def test_the_other_choices_switch_off_as_fast_as_ever():
    older = tuple(name for name in MAIN if name != "power-main")
    assert farewell(extra=0)[2] == farewell(extra=0, patches=older)[2]
    assert farewell()[2]["answers"] == pytest.approx(farewell(extra=0)[2]["answers"], abs=2)
