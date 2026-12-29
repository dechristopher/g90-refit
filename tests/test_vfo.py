"""VFO A/B Split in the system menu: what each VFO has for itself, and what they share."""
import functools
import random
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_HOOK_CODE, Head
from screen import page
from test_cwview import Focus, readout
from test_keyer import HEAD
from test_menu import CLOSE, EXIT, desk, dial, go, knob, marked
from test_notch import saving_and_power_on
from test_xit import DIAL, FUNC_KEY
from unicorn import UC_HOOK_MEM_WRITE
from unicorn.arm_const import UC_ARM_REG_PRIMASK

OFF, BASIC, FULL, NEVER = range(4)
AB, AGC, LOCK, FILTER, NB_KEY, KEY_PRE = 0x42, 0x24, 0x81, 0x102, 0x11, 0x14
SAVED, STATE, OTHER, LOST = 0x20008880, 0x20008900, 0x20008880 + 88, 0x2000892C
NEWER_VOLUME = 0x20008948 + 6
VFO, FLAGS, SPLIT = SETTINGS + 0x36, SETTINGS + 0x24, 2
SSB, DIGITAL, IN_CW, AM, NFM = range(5)
CODES = [0, *range(41, 56)]                                      # of the spans

# Where each of them is, and which bits of it: this is all that may change with the VFO, besides what stock has for each.
OFFSETS = {"RIT": (SETTINGS + 0x54, 2, None), "RIT, the button": (0x20008860, 2, None)}
SENDS = {"XIT": (SETTINGS + 0x56, 2, None), "XIT, the button": (0x20008862, 2, None)}
IN_BASIC = {"span": (SETTINGS + 0x58, 1, None), "span before Span Wide": (SETTINGS + 0x5F, 1, 0x7F), "averaging": (SETTINGS + 0x32, 1, 0xF0),
            "filters": None, "volume": None}
IN_FULL = {"notch, saved": (SAVED, 8, None), "notch": (STATE, 24, None), "notch on": (STATE + 24, 1, None), "peak on": (0x20008874, 1, None),
           "peak width": (SETTINGS + 0x5C, 1, 0x0C), "NR": (SETTINGS + 0x59, 1, 0xE0), "auto notch": (SETTINGS + 0x5A, 1, 1), "NB": (FLAGS, 1, 0x10),
           "NB level and width": (SETTINGS + 0x2E, 1, None), "step": (SETTINGS + 0x34, 1, None), "scroll": (SETTINGS + 0x5A, 1, 6)}
ALL = OFFSETS | SENDS | IN_BASIC | IN_FULL


def separate(how):
    return {OFF: {}, NEVER: {}, BASIC: OFFSETS | SENDS | IN_BASIC, FULL: ALL}[how]


def filters(d):
    return [d.h.word(0x20000014 + 4 * n) for n in range(5)]


@functools.cache
def volumes():
    """What the radio makes of each step"""
    h, out = Head(*HEAD), []
    for step in range(40):
        h.write(SETTINGS + 0x30, 0), h.call("change_volume", step)
        out.append(h.word(SETTINGS + 0x30) & 0xF00FF)
    return out


def get(d, name):
    if name == "volume":
        return d.h.word(SETTINGS + 0x30) & 0xF00FF
    if name == "filters":
        return b"".join(d.h.read(f, 4) + d.h.read(f + 12, 16) for f in filters(d))
    at, size, mask = ALL[name]
    value = d.h.read(at, size)
    return bytes([value[0] & mask]) if mask else value


def put(d, name, value):
    if name == "volume":
        d.h.write(SETTINGS + 0x30, d.h.word(SETTINGS + 0x30) & 0xFFF0FF00 | value)
        return
    if name == "filters":
        for n, f in enumerate(filters(d)):
            d.h.write(f, value[20 * n:20 * n + 4]), d.h.write(f + 12, value[20 * n + 4:20 * n + 20])
        return
    at, size, mask = ALL[name]
    d.h.write(at, bytes([d.h.read(at, 1)[0] & ~mask | value[0]]) if mask else value)


def settings(d):
    return {name: get(d, name) for name in ALL}


def any_value(name, r):
    """Something that the controls could have set there. The filters are for Filter Mode Simple."""
    if name == "filters":
        out = b""
        for low, high, step in ((50, 4600, 50), (50, 4600, 50), (-700, 700, 50), (-3000, 3000, 0), (-4500, 4500, 0)):
            if step:
                a, b = sorted(r.sample(range(low, high + 1, step), 2))
            else:
                b = r.randrange(50, high + 1, 50)
                a = -b
            out += struct.pack("<5i", r.randrange(2) if step else 0, a, b, a, b)
        return out
    if name == "notch":
        return struct.pack("<4i4h", *(r.randrange(1_800_000, 30_000_000) for _ in range(4)), *(r.randrange(-6000, 6000) for _ in range(4)))
    rit, xit = (lambda: struct.pack("<h", r.randint(-500, 500))), (lambda: struct.pack("<h", 2 * r.randint(-500, 500)))
    return {"RIT": rit, "XIT": xit, "RIT, the button": rit, "XIT, the button": xit,
            "volume": lambda: r.choice(volumes()),
            "span": lambda: bytes([r.choice(CODES)]), "span before Span Wide": lambda: bytes([r.choice(CODES)]),
            "averaging": lambda: bytes([r.randint(1, 10) << 4]), "notch, saved": lambda: r.randbytes(8),
            "notch on": lambda: bytes([r.randrange(16)]), "peak on": lambda: bytes([r.randrange(2)]),
            "peak width": lambda: bytes([r.randrange(4) << 2]), "NR": lambda: bytes([r.randrange(8) << 5]),
            "auto notch": lambda: bytes([r.randrange(2)]), "NB": lambda: bytes([r.randrange(2) << 4]),
            "NB level and width": lambda: bytes([r.randint(0, 10) << 4 | r.randint(0, 10)]), "step": lambda: bytes([r.randrange(5)]),
            "scroll": lambda: bytes([r.randrange(4) << 1])}[name]()


def having(how, mode=None):
    """A radio in Filter Mode Simple where each VFO may have its own."""
    d = desk()
    d.h.write(SETTINGS + 0x5C, b"\1"), d.h.write(SETTINGS + 0x5F, b"\0"), d.h.call("mode_chosen", 0)
    put(d, "volume", volumes()[20])                              # stock's own is half a dB beside a step
    if mode is not None:
        d.h.write(SETTINGS + 9, bytes([mode])), d.h.write(SETTINGS + 25, bytes([mode]))
    choose(d, how)
    return d


def choose(d, how):
    chosen = d.h.read(OTHER + 37, 1)[0]
    d.h.write(OTHER + 37, bytes([chosen & ~3 | how])), d.passes()


def func(d, key):
    """FUNC, then the key. FUNC stays on until it is pressed again."""
    d.press(FUNC_KEY), d.press(key), d.press(FUNC_KEY)
    assert d.h.read(0x200071A9, 1) == b"\0"


def set_xit(d, hz):
    d.press(FUNC_KEY), d.hold(DIAL), d.turn(hz), d.press(DIAL)


def active(d):
    return d.h.read(VFO, 1)[0] & 1


def mirror(d):
    """Everything on the screen that is there after drawing all of it anew, and what was there."""
    d.passes(5)
    was = d.h.lcd.copy()
    d.h.call(0x0800BCC0), d.passes(5)
    return was, d.h.lcd.copy()


# ---- all of it against a model ----

@pytest.mark.parametrize("how", [OFF, BASIC, FULL, NEVER])
@pytest.mark.parametrize("seed", range(4))
def test_any_order(how, seed):
    """Changes, the A/B key, split and A=B, as they come. Each VFO has its own of what is separate, XIT that of the VFO that sends."""
    r, d = random.Random(seed), having(how)
    own, both = [settings(d), settings(d)], settings(d)
    split = 0
    for n in range(60):
        vfo, sends = active(d), active(d) ^ split
        act = r.choice(["change", "change", "A/B", "A/B", "split", "A=B"])
        if act == "change":
            for name in r.sample(sorted(ALL), r.randint(1, 6)):
                value = any_value(name, r)
                put(d, name, value)
                if name in separate(how):
                    own[sends if name in SENDS else vfo][name] = value
                else:
                    both[name] = value
        elif act == "A/B":
            d.press(AB)
            assert active(d) == vfo ^ 1
        elif act == "split":
            if r.randrange(2):
                func(d, AGC)
            else:                                                # as the CAT and the menu do it, or the microphone
                d.h.write(FLAGS, bytes([d.h.read(FLAGS, 1)[0] ^ SPLIT]))
            split ^= 1
        else:
            func(d, AB)
            own[vfo ^ 1] = dict(own[vfo])
            assert d.h.read(SETTINGS + 4, 16) == d.h.read(SETTINGS + 20, 16)
        d.passes()
        assert bool(d.h.read(FLAGS, 1)[0] & SPLIT) == split
        vfo, sends = active(d), active(d) ^ split
        want = {name: own[sends if name in SENDS else vfo][name] if name in separate(how) else both[name] for name in ALL}
        now = settings(d)
        assert {k: v for k, v in now.items() if v != want[k]} == {}, (n, act)


@pytest.mark.parametrize("how", [OFF, NEVER, BASIC, FULL])
def test_nothing_else_changes(how):
    """Power, CW, microphone, compressor and all the rest are the same for both."""
    d = having(how)
    r = random.Random(1)
    for name in ALL:
        put(d, name, any_value(name, r))
    beside = {0x24: 0x04, 0x59: 0x1F, 0x5A: 0xF8, 0x5C: 0xF1, 0x5F: 0x80}                           # bits that are something else's
    for at, bits in beside.items():
        d.h.write(SETTINGS + at, bytes([d.h.read(SETTINGS + at, 1)[0] | bits]))
    mask = np.zeros(0x60, bool)
    for at, size, bits in [w for w in ALL.values() if w] + [(VFO, 1, None)]:
        if SETTINGS <= at < SETTINGS + 0x60:
            mask[at - SETTINGS:at - SETTINGS + size] = True
    mask[0x30] = how in (BASIC, FULL)                            # the volume, and 0x32 has the rest of it
    before, ours = d.h.read(SETTINGS, 0x60), d.h.read(SAVED + 8, 80)
    d.press(AB), d.passes(3)
    after = d.h.read(SETTINGS, 0x60)
    rest = np.array(list(before)) != np.array(list(after))
    assert not rest[~mask].any() and d.h.read(SAVED + 8, 80) == ours and active(d) == 1
    assert all((before[at] ^ after[at]) & bits == 0 for at, bits in beside.items())
    assert (settings(d) != {}) and (how in (BASIC, FULL)) == rest[0x54:0x60].any()
    d.press(AB), d.passes(3)
    assert d.h.read(SETTINGS, 0x60) == before


# ---- with the real controls ----

def controls(d, rit, span, average, width):
    d.hold(DIAL), d.turn(rit), d.press(DIAL)
    d.press(FUNC_KEY), d.press(LOCK), d.turn(span), d.press(LOCK), d.turn(average), d.press(FUNC_KEY), d.press(DIAL)
    if not d.h.read(0x200071A8, 1)[0]:                           # a press sets the center else
        d.press(FILTER)
    d.h.turn("filter", width), d.passes(3)


def shown(d):
    """The numbers that the system menu shows."""
    names = "RIT", "Span", "Averaging", "Filter Width", "Digital NR", "Noise Blanker", "Notch", "Peak Filter"
    return {name: marked(d.system(go(name), CLOSE)[0])[1] for name in names}


@pytest.mark.parametrize("how", [BASIC, FULL])
def test_what_is_set_on_one_vfo_stays_there(how):
    d = having(how, mode=4)
    controls(d, 120, 5, 4, -4)
    d.system(go("Digital NR"), knob(2), CLOSE), d.system(go("Notch"), knob(1), CLOSE), d.system(go("Peak Filter"), knob(1), CLOSE)
    a = shown(d)
    assert a == {"RIT": "120 Hz", "Span": "16 kHz", "Averaging": "5", "Filter Width": "300", "Digital NR": "Medium", "Noise Blanker": "Off",
                 "Notch": "On", "Peak Filter": "On"}
    d.press(AB)
    rest = {k: a[k] for k in ("Digital NR", "Noise Blanker", "Notch", "Peak Filter")}
    b = {"RIT": "00 Hz", "Span": "48 kHz", "Averaging": "1", "Filter Width": "500"}
    assert shown(d) == b | (rest if how == BASIC else {k: "Off" for k in rest})
    controls(d, -50, 2, 1, 5), d.press(NB_KEY), d.turn(1), d.press(NB_KEY), d.press(NB_KEY), d.press(NB_KEY)
    b = shown(d)
    assert (b["RIT"], b["Span"], b["Averaging"], b["Filter Width"], b["Noise Blanker"]) == ("-50 Hz", "32 kHz", "2", "750", "On")
    d.press(AB)
    assert shown(d) == (a if how == FULL else a | {"Noise Blanker": "On"})
    d.press(AB)
    assert shown(d) == b


@pytest.mark.parametrize("split", [False, True])
@pytest.mark.parametrize("mode", [2, 4])
def test_the_screen_is_right_at_once(mode, split):
    """After the A/B key everything looks as if it had always been so: filter, signs, RIT and XIT, the line of the tuning step."""
    r, d = random.Random(mode), having(FULL, mode)
    for vfo in (0, 1):
        for name in ALL:
            put(d, name, any_value(name, r))
        d.press(AB)
    if split:
        func(d, AGC)
    pictures = []
    for _ in range(4):
        d.press(AB)
        was, fresh = mirror(d)
        assert (was == fresh).all()
        pictures.append(was)
    assert (pictures[0] == pictures[2]).all() and (pictures[0] != pictures[1]).sum() > 100
    d.h.write(VFO, bytes([active(d) ^ 1]))                       # the CAT: stock takes what is to be drawn from there
    d.h.write(0x200071A4, struct.pack("<I", 0x2027))
    was, fresh = mirror(d)
    assert (was == fresh).all() and (was == pictures[0]).all()


def test_the_cat_is_faster_than_the_main_loop():
    """It changes the VFO after the main loop has looked for that, and before it draws: with the old settings. So all is drawn once more."""
    r, d = random.Random(6), having(FULL, mode=4)
    for vfo in (0, 1):
        for name in ALL:
            put(d, name, any_value(name, r))
        d.press(AB)
    d.h.write(VFO, b"\1"), d.h.write(0x200071A4, struct.pack("<I", 0x2027)), d.h.call(0x0800C170)
    was, fresh = mirror(d)
    assert (was == fresh).all()


def test_notch_settings_close_when_the_vfo_changes():
    """They were the other VFO's. In Basic both have the same notch, so there they stay open as in V1.112."""
    for how in (BASIC, FULL):
        d = having(how, mode=2)
        d.hold(NB_KEY), d.turn(1)
        assert d.h.word(0x200071B0) == 14
        d.press(AB), d.passes(3)
        assert d.h.word(0x200071B0) == (14 if how == BASIC else 0)
        d.hold(DIAL)
        d.press(AB), d.turn(7)
        assert d.rit == 7 and d.h.word(0x200071B0) == 3          # RIT goes on, with the one of this VFO


def test_a_notch_comes_back_with_its_vfo():
    """It follows the carrier on its own VFO, and the other one's dial does not matter to it."""
    d = having(FULL, mode=2)
    d.h.write(SETTINGS + 4, struct.pack("<I", 7_100_000)), d.h.write(SETTINGS + 20, struct.pack("<I", 14_200_000))
    d.system(go("Notch"), knob(1), CLOSE)
    word = lambda: (d.h.write(0x20007604, d.h.read(SETTINGS, 0x60)), d.h.call("before_crc"), d.h.word(0x20007604 + 0x58) >> 10 & 0xFFF)[2]
    assert word() == 500
    d.press(AB)
    assert word() == 0
    d.turn(3)
    d.press(AB)
    assert word() == 500
    d.turn(1)
    assert 0 < word() < 500


# ---- XIT and split ----

def test_xit_is_that_of_the_vfo_that_sends():
    d = having(BASIC)
    split = lambda: func(d, AGC)
    set_xit(d, 100), d.hold(DIAL), d.turn(-30), d.press(DIAL)
    assert (d.rit, d.xit) == (-30, 100)
    split()                                                      # listens on A, sends on B
    assert (d.rit, d.xit) == (-30, 0)
    set_xit(d, 250)
    split()
    assert (d.rit, d.xit) == (-30, 100)
    d.press(AB)
    assert (d.rit, d.xit) == (0, 250)
    split()                                                      # listens on B, sends on A
    assert (d.rit, d.xit) == (0, 100)
    d.press(AB)
    assert (d.rit, d.xit) == (-30, 250)


def test_split_in_the_menu():
    """The XIT below it is the other VFO's at once, not when the menu closes."""
    d = having(BASIC)
    set_xit(d, 100)
    seen = d.system(go("Split"), knob(1), 0x22, dial(-9), dial(1), knob(4), CLOSE)
    assert [marked(p) for p in seen[1:]] == [("Split", "On"), marked(seen[2]), ("RIT", "00 Hz"), ("XIT", "00 Hz"), ("XIT", "40 Hz")]
    assert d.xit == 40
    d.system(go("Split"), knob(-1), CLOSE)
    assert d.xit == 100


def test_split_and_xit_side_by_side():
    """On Favorites both can be seen. The number beside it is right at once, by a knob and by a press."""
    d = having(BASIC)
    set_xit(d, 100)
    d.system(go("Split"), 0x12, CLOSE), d.system(go("XIT"), 0x12, CLOSE)
    seen = [dict(page(p).lines) for p in d.system(go("Favorites"), dial(-9), knob(1), knob(-1), DIAL, DIAL, CLOSE)[1:]]
    assert [(p["Split"], p["XIT"]) for p in seen] == [("Off", "100 Hz"), ("On", "0 Hz"), ("Off", "100 Hz"), ("On", "0 Hz"), ("Off", "100 Hz")]


def test_the_band_is_checked_with_the_new_xit():
    """100 Hz below the end of 20 m, on both VFOs. A sends 200 Hz higher."""
    d = having(BASIC)
    for vfo in (4, 20):
        d.h.write(SETTINGS + vfo, struct.pack("<I", 14_349_900))
    d.passes(2)
    set_xit(d, 200)
    assert not d.may_transmit
    d.press(AB)
    assert d.xit == 0 and d.may_transmit
    func(d, AGC), d.passes(3)
    assert d.xit == 200 and not d.may_transmit


# ---- one frame has either the old or the new ----

@pytest.mark.parametrize("by", ["the key", "the CAT"])
def test_an_interrupt_cannot_come_in_between(by):
    """The frame for the main unit is built by one. From the new VFO on, all that changes is written with interrupts off, and not for long."""
    d = having(FULL)
    r = random.Random(5)
    for name in ALL:
        put(d, name, any_value(name, r))
    if by == "the key":
        act = lambda: d.h.call(0x0800A9F8, 1)
    else:                                                        # an interrupt itself. The main loop finds it with its next pass
        d.h.write(VFO, b"\1")
        act = lambda: d.h.call("before_knobs", 0)
    before = d.h.read(0x20000000, 0xC000)
    act()
    after = d.h.read(0x20000000, 0xC000)
    d.h.write(0x20000000, before)
    seen, count = [], [0]
    u = d.h.u
    hooks = [u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, t, at, size, value, _: seen.append((at, uc.reg_read(UC_ARM_REG_PRIMASK)))
                        if at < d.h.stack - 0x1000 else None, begin=0x20000000, end=0x20008FFF),
             u.hook_add(UC_HOOK_CODE, lambda uc, *_: count.__setitem__(0, count[0] + uc.reg_read(UC_ARM_REG_PRIMASK)))]
    act()
    for hook in hooks:
        u.hook_del(hook)
    assert d.h.read(0x20000000, 0xB000) == after[:0xB000]
    print("instructions with interrupts off:", count[0])
    outside = [a for a, off in seen if not off]
    assert u.reg_read(UC_ARM_REG_PRIMASK) == 0 and outside == [0x200071A4 if by == "the key" else 0x200003B4]  # stock's: what to draw, the clicks of the knob
    assert (VFO in [a for a, _ in seen]) == (by == "the key") and SETTINGS + 0x54 in [a for a, _ in seen] and 500 < count[0] < 6000


# ---- choosing it ----

def test_split_in_the_menu_changes_the_xit_at_once():
    """It belongs to the VFO that sends, and that is the other one now. The radio may be made to transmit while the menu is still open."""
    d = having(BASIC)
    d.system(go("XIT"), knob(30), CLOSE)
    xit = lambda: struct.unpack("<h", d.h.read(SETTINGS + 0x56, 2))[0] // 2
    seen = []
    d.system(go("XIT"), lambda: seen.append(xit()), CLOSE)
    d.system(go("Split"), knob(1), lambda: seen.append(xit()), knob(-1), lambda: seen.append(xit()), CLOSE)
    assert seen[0] == seen[2] != 0 == seen[1]


def test_passing_off_in_the_menu_loses_nothing():
    d = having(FULL)
    d.hold(DIAL), d.turn(80), d.press(AB)
    seen = d.system(go("VFO A/B Split"), knob(-2), knob(1), knob(1), CLOSE)
    assert [marked(p) for p in seen] == [("VFO A/B Split", n) for n in ("Full", "Off", "Basic", "Full")]
    assert d.rit == 0
    d.press(AB)
    assert d.rit == 80
    d.system(go("VFO A/B Split"), knob(-2), dial(1), dial(-1), knob(2), CLOSE)             # but this was a decision
    d.press(AB)
    assert d.rit == 80


@pytest.mark.parametrize("start", [NEVER, OFF])
@pytest.mark.parametrize("split", [0, 1])
def test_they_start_out_the_same(start, split):
    r, d = random.Random(3), having(start)
    if split:
        func(d, AGC)
    for name in ALL:
        put(d, name, any_value(name, r))
    want = settings(d)
    d.system(go("VFO A/B Split"), knob(1), CLOSE), d.press(AB)
    assert settings(d) == want
    new = any_value("NR", r), any_value("notch, saved", r)
    put(d, "NR", new[0]), put(d, "notch, saved", new[1])         # in Basic, so both have it when Full begins
    want |= {"NR": new[0], "notch, saved": new[1]}
    d.system(go("VFO A/B Split"), knob(1), CLOSE), d.press(AB)
    assert settings(d) == want
    put(d, "NR", any_value("NR", random.Random(8)))
    d.press(AB)
    assert settings(d) == want


def test_back_to_off_keeps_what_is_in_use():
    d = having(FULL)
    d.hold(DIAL), d.turn(80), d.press(DIAL), d.press(AB), d.hold(DIAL), d.turn(-20), d.press(DIAL)
    d.system(go("VFO A/B Split"), knob(-2), CLOSE)
    assert d.rit == -20
    d.press(AB)
    assert d.rit == -20


def test_the_line_in_the_menu():
    seen = [page(p) for p in desk().system(go("VFO A/B Split"), knob(1), knob(1), CLOSE)]
    assert [p.lines[p.at] for p in seen] == [("VFO A/B Split", n) for n in ("Off", "Basic", "Full")] and {p.tab for p in seen} == {"Tuning"}
    assert [[t for t, _ in p.help] for p in seen] == [
        ["The A/B key switches:", "frequency, mode, PRE/ATT,", "AGC. All else is shared"],
        ["The A/B key switches:", "also volume, RIT, XIT,", "span, averaging, filters"],
        ["The A/B key switches:", "all of Basic, plus notch,", "peak, noise, step, scroll"]]


@pytest.mark.parametrize("how,others,mine", [(OFF, "Push", "Page"), (BASIC, "Push", "Page"), (FULL, "Center", "Push")])
def test_vfo_scroll_in_the_menu(how, others, mine):
    """Push for A, then Page for B. With Full B has not noticed the first, and A not the second."""
    d = having(how)

    def scroll(clicks=0):
        return marked(d.system(go("VFO Scroll"), knob(clicks), CLOSE)[-1])[1]
    assert scroll(2) == "Push"
    d.press(AB)
    assert scroll() == others and scroll(1 if others == "Push" else 3) == "Page"
    d.press(AB)
    assert scroll() == mine


@pytest.mark.parametrize("junk", (0, 5, 6, 7))
@pytest.mark.parametrize("way", range(4))
def test_the_scroll_of_a_radio_that_had_full_before(junk, way):
    """Nobody has written these bits then. What is set stays, and from then on each has its own."""
    d = having(FULL)
    put(d, "scroll", bytes([way << 1]))
    d.h.write(OTHER + 37, bytes([d.h.read(OTHER + 37, 1)[0] & 15 | junk << 4]))
    d.press(AB)
    assert get(d, "scroll") == bytes([way << 1])
    put(d, "scroll", bytes([(way ^ 1) << 1])), d.press(AB)
    assert get(d, "scroll") == bytes([way << 1])
    d.press(AB)
    assert get(d, "scroll") == bytes([(way ^ 1) << 1])


def test_the_volume():
    d = having(BASIC)
    put(d, "volume", volumes()[30]), d.press(AB)
    assert get(d, "volume") != volumes()[30]                     # it started out with what there was
    put(d, "volume", volumes()[8]), d.h.write(0x200071A4, d.h.word(0x200071A4) & 0xFFFFFFFF | 0x40), d.passes()
    d.press(AB)
    was, new = mirror(d)                                         # the bar shows it, too
    assert get(d, "volume") == volumes()[30] and (was == new).all()
    d = off_and_on(d)
    assert get(d, "volume") == volumes()[30]
    d.press(AB)
    assert get(d, "volume") == volumes()[8]


@pytest.mark.parametrize("junk", (0, 41, 255))
def test_the_volume_of_a_radio_that_had_basic_before(junk):
    d = having(BASIC)
    put(d, "volume", volumes()[17]), d.h.write(NEWER_VOLUME, bytes([junk]))
    d.press(AB)
    assert get(d, "volume") == volumes()[17] and d.h.read(NEWER_VOLUME, 1) == b"\x12"
    put(d, "volume", volumes()[0]), d.press(AB), d.press(AB)
    assert get(d, "volume") == 0


def test_cw_focus_shows_no_card_for_it():
    f = Focus(decoder=False)
    f.h.write(OTHER + 37, bytes([f.h.read(OTHER + 37, 1)[0] & ~3 | BASIC])), f.frame(3)
    f.h.write(SETTINGS + 0x30, f.h.word(SETTINGS + 0x30) & 0xFFF0FF00 | volumes()[25]), f.frame(30)
    f.press(AB), f.frame(2)
    assert get(f, "volume") != volumes()[25] and readout(f) is None
    f.turn_volume(3) if hasattr(f, "turn_volume") else (f.h.turn("volume", 3), f.frame(2))
    assert readout(f)[0] == "SPEAKER"


# ---- filters that would not fit any more ----

@pytest.mark.parametrize("mode", ["Stock", "Simple", "Edges"])
def test_the_filter_mode_changes_while_the_other_vfo_waits(mode):
    """It is for both. The passband stays as far as the mode allows, just as on the VFO in use."""
    d = having(BASIC, mode=2)
    d.press(FILTER), d.h.turn("filter", -9), d.passes(3)
    mine = get(d, "filters")
    d.press(AB)
    d.h.write(SETTINGS + 0x5C, bytes([["Stock", "Simple", "Edges"].index(mode)])), d.h.call("mode_chosen", 0)
    d.press(AB)
    low, high = struct.unpack("<ii", get(d, "filters")[4:12])
    if mode == "Stock":
        assert high - low == 2700
    else:
        assert get(d, "filters") == mine


def test_the_windows_of_stock():
    """BPF1 and BPF2, and which of them the knob moves, in Filter Mode Stock."""
    d = desk()
    choose(d, BASIC)
    d.h.write(SETTINGS + 9, b"\2"), d.h.write(SETTINGS + 25, b"\2"), d.passes(3)
    start = get(d, "filters")
    d.press(FILTER), d.press(FILTER), d.h.turn("filter", 4), d.passes(3)
    mine = get(d, "filters")
    assert struct.unpack("<5i", mine[:20]) == (1, 300, 3000, 350, 3050)              # one step in a pass, however fast
    d.press(AB)
    assert get(d, "filters") == start
    d.press(FILTER), d.h.turn("filter", -3), d.passes(3)
    d.press(AB)
    assert get(d, "filters") == mine


def test_the_cw_tone_changes_while_the_other_vfo_waits():
    d = having(BASIC, mode=4)
    put(d, "filters", get(d, "filters")[:40] + struct.pack("<5i", 0, -650, -150, -650, -150) + get(d, "filters")[60:])
    d.press(AB)
    d.system(go("CW Tone"), knob(-30), CLOSE)                    # 500 Hz: the filter would let 0 Hz through
    d.press(AB)
    assert struct.unpack("<5i", get(d, "filters")[40:60]) == (0, -450, 50, -450, 50)


# ---- power-off, other firmware, factory reset ----

def off_and_on(d):
    saving_and_power_on(d)
    assert d.h.read(LOST, 28) == bytes(28)
    page = d.h.read(0x0803E000, 0x800)
    d = desk()                                                   # one with a screen
    d.h.write(0x0803E000, page), d.h.call(0x0800FFE0), d.passes(3)
    return d


@pytest.mark.parametrize("vfo", [0, 1])
@pytest.mark.parametrize("split", [0, 1])
def test_power_off_and_on(vfo, split):
    r, d = random.Random(vfo), having(FULL)
    if split:
        func(d, AGC)
    for _ in range(2):
        for name in ALL:
            put(d, name, any_value(name, r))
        d.press(AB)
    if vfo:
        d.press(AB)
    here = settings(d)
    d.press(AB)
    there = settings(d)
    d.press(AB)
    d = off_and_on(d)
    lost = {"notch": bytes(24), "notch on": b"\0", "peak on": b"\0", "RIT, the button": bytes(2), "XIT, the button": bytes(2)}
    assert settings(d) == here | lost and active(d) == vfo
    d.press(AB)
    assert settings(d) == there | lost
    d.press(AB)
    assert settings(d) == here | lost


def test_what_an_older_firmware_leaves():
    """It erases the page and does not write ours, so all bits are 1. That is Off, whatever VFO is in use."""
    d = having(FULL)
    d.hold(DIAL), d.turn(80), d.press(DIAL), d.press(AB)
    d.h.write(OTHER, b"\xff" * 40), d.passes()
    before = settings(d)
    d.press(AB)
    assert settings(d) == before
    assert marked(d.system(go("VFO A/B Split"), CLOSE)[0]) == ("VFO A/B Split", "Off")


def test_a_factory_reset_is_for_both():
    d = having(FULL)
    r = random.Random(9)
    for _ in range(2):
        for name in ALL:
            put(d, name, any_value(name, r))
        d.press(AB)
    d.press(AB)
    d.h.call(0x0800FF44), d.h.returns(0, 0x0800E4E0, 0x080108AC)
    d.h.call(0x08010208)
    d = off_and_on(d)
    a = settings(d)
    assert active(d) == 0 and (d.rit, a["NB"], a["averaging"], a["NB level and width"]) == (0, b"\0", b"\x10", b"\x50")
    d.press(AB)
    assert settings(d) == a
    assert marked(d.system(go("VFO A/B Split"), CLOSE)[0]) == ("VFO A/B Split", "Full")          # as all the settings of ours


# ---- CAT ----

@pytest.mark.parametrize("how", [OFF, BASIC, FULL])
def test_the_cat_changes_the_vfo(how):
    """Command 07 B0. An interrupt runs it, and the next pass of the main loop does the rest."""
    d = having(how)
    d.hold(DIAL), d.turn(80), d.press(DIAL)
    d.h.write(0x20009000, b"\xB0\xFD"), d.h.call(0x080072D4, 0x20009000, 0x20009010, 0x20009020, 0x20009030)
    assert active(d) == 1 and d.rit == 80
    d.passes(1)
    assert d.rit == (80 if how == OFF else 0)
