"""The tone that is heard when the CW volume changes."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_PC, UC_HOOK_MEM_WRITE
from test_define import OUR_CHOICE
from test_volume import Knob, Main, VOL

ON, NOTES = 0x2000301C, 0x2002C580
CW_TONE, CW_VOLUME = 12, 13                                      # in functions[]


def pitch(x):
    spectrum = np.abs(np.fft.rfft((x - x.mean()) * np.hanning(len(x)), 1 << 19))
    return spectrum.argmax() * 48000 / (1 << 19)


def choose(m, tone=None, volume=None):
    word, = struct.unpack_from("<I", m.settings, 0x50)
    if tone is not None:
        word = word & ~0xFFF0 | tone << 4
    if volume is not None:
        word = word & ~15 | volume
    struct.pack_into("<I", m.settings, 0x50, word)


def turned(m, volume, ms=1):
    """The knob has moved: the main loop sees it, and then the 1 ms timer starts the tone."""
    choose(m, volume=volume), m.passes(1, ms=ms), m.interrupt(0x0800ADD8)


def is_on(m):
    return m.read(ON, 1) == b"\1"


def length(m):
    ms = 0
    while is_on(m):
        m.interrupt(0x0800ADD8)
        ms += 1
        assert ms < 1000, "it never ends"
    return ms


def test_it_has_the_pitch_and_the_level_of_the_sidetone():
    m = Main()
    for n, hz in enumerate((300, 440, 610, 700, 850, 1100)):
        choose(m, tone=hz), m.passes(30)
        assert not is_on(m)                                      # a new pitch alone is not heard, as in stock
        turned(m, 5 + n)
        assert is_on(m)
        test = m.samples(90)
        assert length(m) and not m.samples(60)[0].any()
        m.key(0xFF, True)
        side = m.samples(90)
        m.key(0, False)
        assert pitch(test[0]) == pytest.approx(hz, abs=1) and pitch(side[0]) == pytest.approx(hz, abs=1)
        assert np.abs(test[0]).max() == pytest.approx(np.abs(side[0]).max(), rel=0.01)


def test_stock_always_plays_the_same_note():
    m = Main("main")
    m.passes(2)
    for n, hz in enumerate((300, 700)):
        choose(m, tone=hz), turned(m, 6 + n)
        assert pitch(m.samples(90)[0]) == pytest.approx(523.3, abs=1)


def test_it_lasts_as_long_as_in_stock_also_when_the_knob_turns_fast():
    seen = []
    for m in (Main("main"), Main()):
        m.passes(2)
        for volumes in ((3,), (6, 7, 8, 9), (10,)):
            for v in volumes:
                assert v in (3, 6, 10) or is_on(m)
                turned(m, v, ms=30)
            seen.append(length(m))
    assert seen[:3] == seen[3:] and all(100 <= ms <= 101 for ms in seen)


def test_nothing_is_heard_at_power_on():
    m = Main()
    for volume in (9, 9, 9):                                     # what the head sends first is not a change
        turned(m, volume)
        assert not is_on(m)


def test_the_other_tunes_are_stocks():
    for tune in (0x08017F70, 0x08017F9C):
        heard = []
        for m in (Main("main"), Main()):
            m.call(0x0800F124, tune)
            notes = []
            for _ in range(1500):
                m.interrupt(0x0800ADD8)
                notes.append(m.read(0x20003020, 4) if is_on(m) else None)
            heard.append(notes)
        assert heard[0] == heard[1] and len(set(heard[0])) > 2 and heard[0][-1] is None


def test_nothing_else_writes_where_it_keeps_the_notes():
    m, who = Main(), set()
    m.passes(2), choose(m, volume=9), m.passes(3)
    assert struct.unpack("<3i", m.read(NOTES, 12)) == (7000, 100, -1)
    m.u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, *_: who.add(uc.reg_read(UC_ARM_REG_PC)), begin=NOTES, end=NOTES + 15)
    m.passes(5), m.samples(200), m.key(0xFF, True), m.samples(100), m.key(0, False), m.samples(100)
    assert not who


def test_from_the_knob_to_the_tone():
    """Both units: the head's own functions set the tone and the volume, and the main unit gets what it would send."""
    d, m = Knob(), Main()
    d.h.write(OUR_CHOICE, CW_TONE), d.hold(VOL), d.volume(-13)
    d.press(VOL), d.h.write(OUR_CHOICE, CW_VOLUME), d.hold(VOL)
    m.settings = bytearray(d.h.read(SETTINGS, 0x60))
    m.passes(30), length(m)
    for clicks in (1, -1):
        d.volume(clicks)
        m.settings = bytearray(d.h.read(SETTINGS, 0x60))
        m.passes(1, ms=1), m.interrupt(0x0800ADD8)               # not turned(): the volume is the head's
        assert is_on(m) and pitch(m.samples(90)[0]) == pytest.approx(570, abs=1)
        length(m)
