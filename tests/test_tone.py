"""The tone that is heard when the CW volume or the CW tone changes."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_PC, UC_ARM_REG_R0, UC_HOOK_CODE, UC_HOOK_MEM_WRITE
from test_define import OUR_CHOICE
from test_keyer import MAIN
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


def turned(m, volume=None, ms=1, tone=None):
    """The knob has moved: the main loop sees it, and then the 1 ms timer starts the tone."""
    choose(m, tone, volume), m.passes(1, ms=ms), m.interrupt(0x0800ADD8)


def is_on(m):
    return m.read(ON, 1) == b"\1"


def length(m):
    ms = 0
    while is_on(m):
        m.interrupt(0x0800ADD8)
        ms += 1
        assert ms < 1000, "it never ends"
    return ms


@pytest.mark.parametrize("knob", ["volume", "tone"])
def test_it_has_the_pitch_and_the_level_of_the_sidetone(knob):
    m = Main()
    m.passes(2)
    for n, hz in enumerate((300, 440, 610, 700, 850, 1100)):
        if knob == "volume":
            choose(m, tone=hz), m.passes(30)
            assert not is_on(m)
            turned(m, 5 + n)
        else:
            turned(m, tone=hz)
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


def test_a_new_tone_is_heard_for_as_long_as_a_new_volume():
    m, stock = Main(), Main("main")
    for one in (m, stock):
        one.passes(2)
        turned(one, tone=710)
    assert length(m) in (100, 101) and not is_on(stock)
    for n in range(12):                                          # the knob goes on turning
        turned(m, tone=720 + 10 * n, ms=30)
        assert is_on(m)
    assert length(m) in (100, 101)
    turned(m, tone=300, volume=9)                                # both at once
    assert length(m) in (100, 101)


@pytest.mark.parametrize("knob", ["volume", "tone"])
def test_a_turning_knob_does_not_click(knob):
    """The second difference of a pure tone is small. Stock starts the sine again for every step."""
    def clicks(m):
        choose(m, tone=730), m.passes(2)                         # a step is not a whole number of waves
        sound = []
        for n in range(6):
            choose(m, tone=740 + 10 * n) if knob == "tone" else choose(m, volume=3 + n)
            m.passes(1, ms=1)
            sound += [m.samples(1)[0] for _ in range(60)]
        sound = np.concatenate(sound)
        pitches = [pitch(sound[n * 1920 + 300:(n + 1) * 1920]) for n in range(6)]
        return np.count_nonzero(np.abs(np.diff(sound, 2)) > 1e-4), pitches
    n, pitches = clicks(Main())
    assert n == 0
    assert pitches == pytest.approx([740 + 10 * n for n in range(6)] if knob == "tone" else [730] * 6, abs=2)
    if knob == "volume":
        assert clicks(Main("main"))[0] >= 5


@pytest.mark.parametrize("knob", ["volume", "tone"])
def test_the_sidetone_goes_on_when_the_knob_is_turned_while_sending(knob):
    def sending(m, turn=True):
        m.passes(2), m.key(0xFF, True)
        sound = []
        for n in range(8):
            if turn:
                choose(m, tone=710 + 10 * n) if knob == "tone" else choose(m, volume=3 + n)
            m.passes(3), sound.append(m.samples(9)[0])
            m.passes(3)
            assert m.paddle
        return np.concatenate(sound)
    old = tuple(name for name in MAIN if name != "tone-main")
    ours, without = sending(Main()), sending(Main(*old))
    dahs = np.abs(ours).reshape(8, -1).max(axis=1)
    assert np.count_nonzero(dahs > 0.0045) >= 5                  # the rest may be a gap between two dahs
    if knob == "tone":
        assert (ours == without).all()                           # as if there were no test tone
    else:                                                        # the volume itself is made in the amplifier
        assert (ours == sending(Main(), turn=False)).all() and (ours != without).any()


def test_other_changes_make_no_sound_and_tune_as_before():
    """The same few instructions store the frequency, the mode, RIT and the tone."""
    rng, ours, old = np.random.default_rng(5), Main(), Main(*(name for name in MAIN if name != "tone-main"))
    tuned = {ours: [], old: []}
    for m in (ours, old):
        m.u.hook_add(UC_HOOK_CODE, lambda uc, *_, to=tuned[m]: to.append(uc.reg_read(UC_ARM_REG_R0)), begin=0x0800BA54, end=0x0800BA54)
        m.passes(2)
    for _ in range(60):
        what, value = rng.integers(4), int(rng.integers(1, 40))
        for m in (ours, old):
            if what == 0:
                struct.pack_into("<I", m.settings, 4, 14_000_000 + 1000 * value)
            elif what == 1:
                m.settings[9] = value % 8
            elif what == 2:
                struct.pack_into("<h", m.settings, 0x54, 10 * value - 200)
            else:
                choose(m, tone=300 + 20 * value)
            before = m.word(0x2000BCD4)
            m.passes(1, ms=1), m.interrupt(0x0800ADD8)
            assert is_on(m) == (m is ours and m.word(0x2000BCD4) != before)
            length(m)
    assert tuned[ours] == tuned[old] and len(set(tuned[ours])) > 30
    assert ours.read(0x2000BCB8, 0x40) == old.read(0x2000BCB8, 0x40)


def test_it_lasts_as_long_as_in_stock_also_when_the_knob_turns_fast():
    seen = []
    for m in (Main("main"), Main()):
        m.passes(2)
        for volumes in ((3,), (6, 7, 8, 9), (10,)):
            for v in volumes:
                assert v in (3, 6, 10) or is_on(m)
                turned(m, v, ms=30)
            seen.append(length(m))
    assert all(100 <= ms <= 101 for ms in seen)


def test_nothing_is_heard_at_power_on():
    for tone, volume in ((300, 0), (700, 9), (800, 15), (1100, 1)):               # stock's own start value is 800 Hz
        m = Main()
        for _ in range(3):                                       # what the head sends first is not a change
            turned(m, volume, tone=tone)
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
    m.passes(2)
    d.h.write(OUR_CHOICE, CW_TONE), d.hold(VOL), d.volume(-13)
    m.settings = bytearray(d.h.read(SETTINGS, 0x60))
    m.passes(1, ms=1), m.interrupt(0x0800ADD8)
    assert is_on(m) and pitch(m.samples(90)[0]) == pytest.approx(570, abs=1)
    length(m)
    d.press(VOL), d.h.write(OUR_CHOICE, CW_VOLUME), d.hold(VOL)
    for clicks in (1, -1):
        d.volume(clicks)
        m.settings = bytearray(d.h.read(SETTINGS, 0x60))
        m.passes(1, ms=1), m.interrupt(0x0800ADD8)               # not turned(): the volume is the head's
        assert is_on(m) and pitch(m.samples(90)[0]) == pytest.approx(570, abs=1)
        length(m)
