"""The peak filter: what it does to the sound in the main unit, and its button, its popup and its icon in the head."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_HOOK_MEM_WRITE
from screen import page
from test_button import AB, CMP, FILTER_MODE, NB, PEAK, PRE, Desk
from test_cw import Receiver, sent
from test_define import power_on
from test_keyer import HEAD, MAIN
from test_keyer import Radio as Both
from test_notch import AM, CW, CWR, DB, USB, with_patches
from test_settle import AUTO, Radio
from test_xit import DIAL, FUNC_KEY
from test_xit import Desk as Plain
from unicorn import UC_HOOK_MEM_READ
from unicorn.arm_const import UC_ARM_REG_PC, UC_ARM_REG_S0

EXTRA, WIDTHS, DEFAULT = 0x37, (40, 80, 150), 80
STATE, SWITCH, MODE = 0x2002CC40, 0x20008874, SETTINGS + 0x5C


def setting(width):
    return WIDTHS.index(width) + 1


# ---- the filter, main unit ----

def response(tone, width, n=6000):
    """What the filter does to a single 1 among zeros, as a function of the pitch in Hz."""
    r = Radio()
    frame = bytearray(r.settings)
    frame[9] = CW
    frame[EXTRA] = setting(width)
    struct.pack_into("<I", frame, 0x50, tone << 4)
    r.write(r.FRAME, bytes(frame))
    out = []
    for i in range(20 + n):
        r.u.reg_write(UC_ARM_REG_S0, struct.unpack("<I", struct.pack("<f", i == 20))[0])
        r.call("peak_filter")
        out.append(struct.unpack("<f", struct.pack("<I", r.u.reg_read(UC_ARM_REG_S0)))[0])
    assert out[:20] == [0] * 20 and max(map(abs, out[-100:])) < 1e-6
    out = np.array(out[20:])
    return lambda hz: (out * np.exp(-2j * np.pi * hz * np.arange(n) / 12000)).sum()


@pytest.mark.parametrize("width", WIDTHS)
@pytest.mark.parametrize("tone", [400, 700, 1000])
def test_the_shape(tone, width):
    gain = response(tone, width)
    assert abs(gain(tone) - 1) < 0.003                           # the station itself stays as it is, its phase too
    for side in (-1, 1):
        assert -3.6 < DB(gain(tone + side * width / 2)) < -2.4
        assert DB(gain(tone + side * 300)) < (-9 if width == 150 else -12)
    curve = [DB(gain(hz)) for hz in range(50, 5900, 25)]
    assert max(curve) < 0.01 and -15.7 < min(curve) and curve[-1] < -15.4              # and never less than a sixth is left


def test_it_begins_anew_after_it_was_off():
    """Else it would play what was left in it from the last time."""
    r = Radio()
    frame = bytearray(r.settings)
    frame[9] = CW
    struct.pack_into("<I", frame, 0x50, 700 << 4)
    out = []
    for on, value, n in (1, 1.0, 50), (0, 0.0, 1), (1, 0.0, 50):
        frame[EXTRA] = setting(80) * on
        r.write(r.FRAME, bytes(frame))
        for _ in range(n):
            r.u.reg_write(UC_ARM_REG_S0, struct.unpack("<I", struct.pack("<f", value))[0])
            r.call("peak_filter")
            out.append(struct.unpack("<f", struct.pack("<I", r.u.reg_read(UC_ARM_REG_S0)))[0])
    assert any(out[:50]) and out[50:] == [0] * 51


def tone(x, hz):
    x, t = x - x.mean(), np.arange(len(x)) / 48000
    w = np.hanning(len(x))
    return DB((x * w * np.exp(-2j * np.pi * hz * t)).sum() / w.sum() * 2)


def radio(bits, mode=CW, names=MAIN, stations=((1e-4, 700), (1e-4, 900)), passes=60, edges=(4, 24), agc=AUTO):
    r = Radio.__new__(Radio)
    r.__init__(mode=mode, edges=edges, agc=agc) if names == MAIN else None
    if names != MAIN:
        r = with_patches(names)
        r.settings[9], r.settings[0xC], r.settings[0xD] = mode, edges[1], edges[0]
    r.ready()
    r.stations = list(stations)
    r.settings[EXTRA] = bits
    r.log = []
    r.passes(passes)
    return np.concatenate([row[3] for row in r.log[-500:]])


@pytest.mark.parametrize("mode", [CW, CWR])
def test_at_the_speaker_the_others_get_quieter(mode):
    plain, on = radio(0, mode), radio(setting(80), mode)
    between = lambda x: tone(x, 700) - tone(x, 900)
    assert abs(between(plain)) < 2 and between(on) > between(plain) + 10
    assert tone(on, 700) > tone(plain, 700) - 1                  # the AGC makes up for the rest, if anything


@pytest.mark.parametrize("mode,bits", [(CW, 0), (CWR, 0), (CW, 4), (USB, 2), (AM, 2), (USB, 1)])
def test_otherwise_the_sound_is_the_same_to_the_last_bit(mode, bits):
    """Off, and outside CW."""
    without = tuple(n for n in MAIN if n != "peak-main")
    assert (radio(bits, mode, passes=12) == radio(bits, mode, without, passes=12)).all()


def test_an_older_main_unit_ignores_it():
    without = tuple(n for n in MAIN if n != "peak-main")
    assert (radio(setting(40), names=without, passes=12) == radio(0, names=without, passes=12)).all()
    assert not (radio(setting(40), passes=12) == radio(0, passes=12)).all()


def test_the_decoder_and_auto_tune_do_not_notice():
    x, seen = sent("K1ABC", 35, offset=80, fs=48000, lead=0.4, tail=1), []
    for bits in (0, setting(40)):
        m = Receiver()
        m.settings[EXTRA] = bits
        m.tune(700)
        m.feed(x)
        seen.append((m.text, m.read(0x20021000, 0xB000)))
    assert seen[0] == seen[1] and seen[0][0].strip() == "K1ABC"


def test_switching_makes_no_click():
    """On, another width, off, while a tone at the middle is heard: no step is larger than the tone's own."""
    r = Radio()
    frame = bytearray(r.settings)
    frame[9] = CW
    struct.pack_into("<I", frame, 0x50, 700 << 4)
    out = []
    for i in range(6000):
        if i % 1000 == 0:
            frame[EXTRA] = (0, setting(80), setting(40), setting(150), setting(80), 0)[i // 1000]
            r.write(r.FRAME, bytes(frame))
        r.u.reg_write(UC_ARM_REG_S0, struct.unpack("<I", struct.pack("<f", np.sin(2 * np.pi * 700 * i / 12000)))[0])
        r.call("peak_filter")
        out.append(struct.unpack("<f", struct.pack("<I", r.u.reg_read(UC_ARM_REG_S0)))[0])
    out = np.array(out)
    own = np.abs(np.diff(out[:1000])).max()
    assert np.abs(np.diff(out[2000:5000])).max() < 1.3 * own     # between widths it goes on from where it is
    assert np.abs(out).max() < 1.2


def test_starts_clean_whatever_the_memory_holds():
    outs = []
    for junk in (bytes(64), bytes([0, 0, 0xC0, 0x7F] * 16), np.full(16, 1e20, "<f4").tobytes()):
        r = Radio()
        r.settings[EXTRA], r.settings[9] = setting(80), CW
        struct.pack_into("<I", r.settings, 0x50, 700 << 4)
        r.write(r.FRAME, bytes(r.settings)), r.write(STATE, junk)
        out = []
        for i in range(50):
            r.u.reg_write(UC_ARM_REG_S0, struct.unpack("<I", struct.pack("<f", np.sin(i)))[0]), r.call("peak_filter")
            out.append(r.u.reg_read(UC_ARM_REG_S0))
        outs.append(out)
    assert outs[0] == outs[1] == outs[2]


def test_its_ram_is_its_own():
    r, who = Radio(mode=CW).ready(), set()
    r.u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, *_: who.add(uc.reg_read(UC_ARM_REG_PC)), begin=STATE, end=STATE + 63)
    r.settings[EXTRA] = setting(80)
    r.passes(3), r.key(0xFF, True), r.passes(3)
    start = r.syms["peak_filter"] & ~1
    assert who and all(start - 0x200 < pc < start + 0x200 for pc in who)


# ---- the button ----

def state(d):
    """The width that goes to the main unit, None = off."""
    d.h.write(0x20007604, d.h.read(SETTINGS, 0x60))
    d.h.call("before_crc")
    frame, own = d.h.read(0x20007604, 0x58), d.settings[:0x58]
    assert frame[:EXTRA] + frame[EXTRA + 1:] == own[:EXTRA] + own[EXTRA + 1:] and own[EXTRA] == 0                # nothing else changes on the way
    return WIDTHS[frame[EXTRA] - 1] if frame[EXTRA] else None


def shows(d, text):
    return d.shows("PEAK", text)


@pytest.mark.parametrize("mode", [CW, CWR])
@pytest.mark.parametrize("key", [CMP, AB])
def test_hold_switches_and_press_sets_the_width(key, mode):
    d = Desk(**{"on_cmp" if key == CMP else "on_ab": PEAK if key == AB else 0}, mode=mode)
    before = d.h.read(MODE, 1)
    assert state(d) is None
    d.hold(key)
    assert state(d) == DEFAULT and shows(d, "80 Hz") and d.stock == []
    for width in (150, 40, 80, 150):
        d.press(key)
        assert state(d) == width and shows(d, f"{width} Hz") and d.stock == []
    d.hold(key)
    assert state(d) is None and shows(d, "OFF")
    d.press(key)
    assert len(d.stock) == 1 and state(d) is None                # when it is off, a press is stock's
    d.hold(key)
    assert state(d) == 150                                       # the width is remembered
    d.press(key), d.press(key)
    assert state(d) == 80 and d.h.read(MODE, 1) == before


def test_after_the_popup_a_press_is_stocks_again():
    d = Desk()
    d.hold(CMP), d.wait(2700)
    d.press(CMP)
    assert state(d) == 150 and d.stock == []
    d.wait(2700)                                                 # every press gives it another 3 s
    d.press(CMP)
    assert state(d) == 40 and d.stock == []
    d.wait(3100)
    d.press(CMP)
    assert state(d) == 40 and d.stock == ["CMP"]


@pytest.mark.parametrize("other", ["qsk", "dial", "same words", "another button"])
def test_only_its_own_popup_takes_the_press(other):
    d = Desk(on_pre=NB)
    d.hold(CMP)
    if other == "qsk":
        d.hold(PRE)
    elif other == "dial":
        d.hold(DIAL)
    elif other == "same words":                                  # the dial sets something that is 80 Hz, too
        d.h.write(0x200071B0, struct.pack("<i", 1))
    d.press(PRE if other == "another button" else CMP)
    assert state(d) == 80 and d.stock == ["PRE" if other == "another button" else "CMP"]


def test_the_dial_still_tunes():
    d = Desk()
    d.hold(CMP)
    start = d.freq
    d.turn(3)
    assert d.freq != start and state(d) == 80


def test_only_in_cw():
    d = Desk(mode=USB)
    d.hold(CMP)
    assert shows(d, "CW ONLY") and state(d) is None
    d.press(CMP)
    assert d.stock == ["CMP"]
    d.h.write(SETTINGS + 9, bytes([CW])), d.passes(3)
    d.hold(CMP)
    d.h.write(SETTINGS + 9, bytes([USB])), d.passes(3)
    d.hold(CMP)                                                  # does not switch what cannot be heard
    d.h.write(SETTINGS + 9, bytes([CW])), d.passes(3)
    assert state(d) == 80


def test_the_width_is_saved_and_that_it_is_on():
    d = Desk()
    d.hold(CMP), d.press(CMP)
    d.h.call(0x0800FD6C), d.h.call(0x0800FF44)                   # saved, reset, power on
    d.h.write(SETTINGS, bytes(0x60))
    d.h.run_code(0x08011818, 0x08011842, d.h.stack)
    power_on(d.h)
    assert state(d) == 150 and d.h.read(MODE, 1) == bytes([1 | (2 ^ 1) << 2])
    pages, d = d.h.read(0x0803E000, 0x1000), Desk()
    d.h.write(0x0803E000, pages), d.h.call(0x080101A8)
    assert state(d) == 150
    d.hold(CMP)
    assert state(d) is None


def test_the_filter_mode_in_the_same_byte():
    """Neither changes the other, also in the menu and with the button for it. And damaged settings do no harm."""
    d = Desk(on_pre=FILTER_MODE)
    d.hold(CMP), d.press(CMP)
    byte = d.h.read(MODE, 1)[0]
    assert byte & 3 == 1 and byte > 3
    seen = [(d.hold(PRE), d.h.read(MODE, 1)[0])[1] for _ in range(4)]
    assert [n & 3 for n in seen] == [2, 0, 1, 2] and {n & ~3 for n in seen} == {byte & ~3} and state(d) == 150
    d.h.system_menu("Filter Mode", ("turn", -1), 0x21)
    assert d.h.read(MODE, 1)[0] == byte and state(d) == 150
    d.h.write(MODE, b"\xff"), d.h.call("load_filters")           # never written
    assert d.h.read(MODE, 1) == b"\0" and state(d) == 80
    for junk in range(256):
        d.h.write(MODE, bytes([junk])), d.h.call("load_filters")
        assert d.h.read(MODE, 1)[0] & 3 < 3 and d.h.call("peak_bits") in (1, 2, 3)
    assert d.h.call("mode_chosen", 0) is not None


def test_the_knob_still_sees_stocks_filter_mode():
    """filter-head's own test for it, in assembler, is for the lower bits only."""
    a, b = Desk(simple=0), Desk(simple=0)
    b.h.write(MODE, b"\x08")
    for d in (a, b):
        d.h.write(0x200071A8, b"\1"), d.filter(3)                 # the knob is active
    assert a.filters == b.filters != Desk(simple=0).filters


@pytest.mark.parametrize("mode", range(8))
def test_stocks_main_unit_never_reads_the_byte_in_the_frame(mode):
    r, read = Radio(stock=True, mode=mode), set()
    r.u.hook_add(UC_HOOK_MEM_READ, lambda uc, kind, at, size, *_: read.update(range(at, at + size)), begin=r.FRAME, end=r.FRAME + 0x5F)
    r.ready(), r.passes(2), r.key(0xFF, mode in (CW, CWR)), r.passes(2)
    assert r.FRAME + 9 in read and r.FRAME + EXTRA not in read


def test_stocks_head_never_sets_it():
    """Whatever is done with the keys and knobs."""
    d = Plain("head")
    for key in (0x42, 0x14, 0x12, 0x11, 0x24, 0x22, 0x21, 0x41, 0x84, 0x82, 0x81, 0x18, 0x28, 0x48, 0x88, 0x101, 0x102, 0x104):
        d.press(key), d.turn(2)
        d.h.turn("filter", 1), d.h.turn("volume", 1), d.passes(2)
        assert d.h.read(SETTINGS + EXTRA, 1) == b"\0"


def test_it_is_in_the_frames_of_a_message_too():
    r = Both({1: ("CQ", 0)})
    r.head.write(SWITCH, b"\1")
    r.run(100), r.hold(1), r.run(300)
    assert r.playing and r.main.word(0x2000D968 + 0x58) >> 29 and r.main.read(0x2000D968 + EXTRA, 1)[0] == 2


# ---- the icon ----

AMBER = 0x45FE                                                   # as the screen has it


def icon(d, on, width=80):
    d.h.write(SWITCH, bytes([on]))
    d.h.write(MODE, bytes([d.h.read(MODE, 1)[0] & 3 | (WIDTHS.index(width) ^ 1) << 2]))
    d.h.call(0x0800BCC0), d.passes(2)
    return d.filter_icon


@pytest.mark.parametrize("simple", [0, 1])
def test_a_spike_in_the_filter_icon(simple):
    plain = Plain(*(n for n in HEAD if n not in ("peak-head", "autotune-head", "button-head", "cwview-head", "usual-head",
                                               "tuner-head", "scroll-head", "vfo-head", "menu-head")))
    plain.h.write(SETTINGS + 0x5C, bytes([simple])), plain.h.call("mode_chosen", 0), plain.h.call(0x0800BCC0), plain.passes(2)
    plain.h.spectrum(np.full(160, 3))
    d = Desk(simple=simple)
    off = icon(d, 0)
    assert (off == plain.h.lcd[22:52, 106:]).all()
    size = []
    for width in WIDTHS:
        on = icon(d, 1, width)
        lit = on != off
        heights = lit.sum(0)
        at = np.flatnonzero(heights)
        assert at.min() >= 15 and at.max() <= 39 and list(heights[22:27]) == list(heights[28:33])[::-1]
        assert len(set(on[lit])) == 1
        assert heights[27] == 0 and heights[26] == heights[28] == heights.max()                                  # the white line stays
        size.append(lit.sum())
    assert size == sorted(size) and len(set(size)) == 3
    assert (icon(d, 0) == off).all()


def test_the_spike_stays_inside_the_passband():
    """Also with a filter beside the tone, whose edge cuts it off."""
    d = Desk()
    for low, high, cut in ((-50, 50, None), (0, 200, None), (100, 300, 0), (-300, -100, -1)):
        cw = d.h.word(0x20000014 + 4 * 2)
        d.h.write(cw + 12, struct.pack("<4i", low, high, low, high))
        off, on = icon(d, 0), icon(d, 1, 150)
        inside = np.flatnonzero(off[27, :53] != off[0, 0])                         # its widest row, above the base line
        lit = np.flatnonzero((on != off).any(0))
        assert len(lit) and lit.min() >= inside.min() and lit.max() <= inside.max()
        assert cut is None or lit[cut] == inside[cut]


def test_no_spike_outside_cw():
    d = Desk(mode=USB)
    assert (icon(d, 0) == icon(d, 1)).all()


@pytest.mark.parametrize("mode", [CW, CWR, USB])
def test_in_the_menu_as_with_its_button(mode):
    """And the menu can set it for later while the mode is not CW."""
    for width in (40, 150, 80):
        d, clicks = Desk(mode=mode), WIDTHS.index(width) - WIDTHS.index(DEFAULT)
        first, *_, last = d.menu(FUNC_KEY, ("go", "Peak Filter"), ("filter", 1), ("dial", 1), ("filter", clicks), 0x21, func=False)
        lines = dict(page(first).lines), dict(page(last).lines)
        assert [(l["Peak Filter"], l["Peak Width"]) for l in lines] == [("Off", "80 Hz"), ("On", f"{width} Hz")]
        assert state(d) == width                                 # the main unit leaves it out in the other modes
        d.h.write(SETTINGS + 9, bytes([CW]))
        d.hold(CMP)
        assert state(d) is None and shows(d, "OFF")              # the button goes on from there
        off, on, again = d.menu(FUNC_KEY, ("go", "Peak Filter"), ("filter", 1), ("filter", -1), 0x21, func=False)
        assert [dict(page(p).lines)["Peak Filter"] for p in (off, on, again)] == ["Off", "On", "Off"] and state(d) is None
