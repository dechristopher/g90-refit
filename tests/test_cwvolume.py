"""CW volume in percent, far below stock's quietest: made half in the amplifier and half in the samples, without a click."""
import math
import struct

import numpy as np
import pytest
from emu import SETTINGS, Head
from test_keyer import HEAD, MAIN
from test_menu import CLOSE, desk, go, knob, marked
from test_volume import VOL, Knob, Main

PERCENT = [0, *range(5, 10), *range(10, 20, 2), *range(20, 101, 5)]
STEPS, USUAL, BITS, OTHERS = len(PERCENT) - 1, PERCENT.index(50), 0xF0000F, 0xAB06320A & ~0xF0000F
WORD, GAIN, STOCK_GAIN, SEEN = 0x50, 0x2000017C, 0.005, 0x2000BCEB        # SEEN: what the main loop has set last
CW, FUNC_KEY, KEY = 4, 0x21, 0x82


def called(n):
    return f"{PERCENT[n]} %" if n else "Off"


def loudness(percent):
    """The gain, in dB, that makes it: 10 dB less sound half as loud."""
    return 23 + 10 * math.log2(percent / 100) if percent else -math.inf


def db(word):
    """What it asks for. The first test compares that with what there is."""
    stock, cut = word & 15, word >> 20 & 15
    return -math.inf if not stock else 2 * stock - 7 - cut * (1.5 if stock == 1 else 0.5)


def words():
    """What the head stores for each step, by the clicks of a knob from off to full."""
    d = desk()
    d.h.write(SETTINGS + WORD, struct.pack("<I", OTHERS | 5))
    seen = []
    for clicks in [-99] + [1] * STEPS:
        shown = marked(d.system(go("CW Volume"), knob(clicks), CLOSE)[-1])
        assert shown == ("CW Volume", called(len(seen)))
        word = d.h.word(SETTINGS + WORD) & 0xFFFFFFFF
        assert word & ~BITS == OTHERS
        seen.append(word & BITS)
    return seen


@pytest.fixture(scope="module")
def steps():
    return words()


class Cw(Main):
    def cw(self, word, tone=700):
        """The next frame from the head has this."""
        old, = struct.unpack_from("<I", self.settings, WORD)
        struct.pack_into("<I", self.settings, WORD, old & ~(BITS | 0xFFF0) | word | tone << 4)

    @property
    def gain(self):
        return struct.unpack("<f", self.read(GAIN, 4))[0]

    @property
    def sidetone_db(self):
        return self.amplifier(0x12) + 20 * math.log10(self.gain / STOCK_GAIN)


def settled(m, word):
    """The test tone of 0.1 s is over, and has faded."""
    m.cw(word), m.passes(13), m.samples(25)
    return m.sidetone_db


# ---- the steps ----

def test_a_percent_is_what_the_ear_makes_of_it(steps):
    m = Cw()
    levels = [settled(m, w) for w in steps]
    assert levels == pytest.approx([db(w) for w in steps], abs=0.02)
    assert levels[1:] == pytest.approx([loudness(p) for p in PERCENT[1:]], abs=0.85)
    clicks = np.diff(levels[1:])
    assert 0.45 < clicks.min() and clicks.max() < 3.3 and len(steps) > 1.5 * 16 and sum(level < -5.01 for level in levels[1:]) == 7
    assert levels[1] == pytest.approx(-20, abs=0.02) and levels[USUAL] == pytest.approx(13, abs=0.001) and levels[-1] == pytest.approx(23, abs=0.001)
    stock = Cw("main")
    assert [settled(stock, v) for v in range(16)] == pytest.approx([-math.inf, *range(-5, 24, 2)])


@pytest.mark.parametrize("left", [0, 15])
def test_what_is_set_now_stays_as_loud(left):
    """The four bits beside it are 0, or 15 if the flash was erased. The number is the nearest one, and the first click goes the right way."""
    stock, ours, d = Cw("main"), Cw(), desk()
    for v in range(16):
        before = settled(stock, v)
        assert settled(ours, v | left << 20) == before or settled(ours, v | left << 20) == pytest.approx(before, abs=1e-3)
        for click in (0, 1, -1):
            d.h.write(SETTINGS + WORD, struct.pack("<I", OTHERS | v | left << 20))
            shown = marked(d.system(go("CW Volume"), knob(click), CLOSE)[1 if click else 0])[1]
            after = settled(ours, d.h.word(SETTINGS + WORD) & BITS)
            if click:
                assert (after - before) * click > 0 or v == (0 if click < 0 else 15) and after == before
            else:
                assert after == before
                percent = int(shown.removesuffix(" %")) if v else 0
                assert abs(loudness(percent) - before) <= 1.6 if v else shown == "Off"


def test_a_cut_left_by_another_version_does_not_count():
    """An older head changes stock's bits and leaves the others. Only below its 1 do they say so much."""
    ours = Cw()
    for v in (2, 10, 15):
        assert settled(ours, v | 9 << 20) == pytest.approx(2 * v - 7, abs=1e-3)


def test_a_factory_reset_and_a_new_radio_have_stocks_volume(steps):
    """And no cut is left from before: stock keeps these bits."""
    assert steps[USUAL] == 10 and called(USUAL) == "50 %"
    for start in (0x08010208, 0x0800FFE0):                       # the reset, and loading settings that were never saved
        for old in (steps[1], 0xFFFFFFFF):
            words = []
            for names in (HEAD, ("head",)):
                h = Head(*names)
                h.returns(0, 0x080138A8, 0x08005A00, 0x0800E4E0, 0x080108AC, 0x080138C8)
                h.write(0x0803E000, b"\xFF" * 0x60), h.write(0x0803E000 + WORD, struct.pack("<I", old))
                h.call(start) if start == 0x0800FFE0 else h.run_code(start, 0x080102E8, h.stack)
                words.append(h.word(SETTINGS + WORD) & 0xFFFFFFFF)
            ours, stock = words
            assert ours == stock & ~0xF00000 and ours & BITS == steps[USUAL] and stock >> 20 == old >> 20


def test_a_stock_main_unit_makes_the_nearest_louder_step(steps):
    m = Cw("main")
    for n, w in enumerate(steps[1:], 1):
        assert -1e-3 <= settled(m, w) - max(db(w), -5) < 2, n


# ---- on the head ----

def popup(h):
    """The text that stock's popup has drawn last."""
    return h.read(0x20000224 + 0x4C, 16).split(b"\0")[0].decode()


def test_key_after_func_shows_the_number_and_the_dial_changes_it():
    """Until something is turned nothing is changed, not even what only looks odd."""
    d = Knob()
    for left in (0, 15):
        d.h.write(SETTINGS + WORD, struct.pack("<I", OTHERS | 9 | left << 20))
        d.press(FUNC_KEY), d.press(KEY)
        assert popup(d.h) == "45 %" and d.h.word(SETTINGS + WORD) & 0xFFFFFFFF == OTHERS | 9 | left << 20
        for turn, want in ((1, "50 %"), (-3, "35 %"), (99, "100 %"), (-99, "Off"), (1, "5 %"), (6, "12 %")):
            d.turn(turn)
            assert popup(d.h) == want and d.h.word(SETTINGS + WORD) & ~BITS & 0xFFFFFFFF == OTHERS
        d.press(FUNC_KEY)
        d.h.write(0x200071BC, bytes(4)), d.passes(20)


def test_a_knob_that_gets_this_function_shows_the_same_percent():
    """Before anything is turned."""
    d = Knob()
    d.user_define_2(13), d.h.write(SETTINGS + WORD, struct.pack("<I", OTHERS | 10))
    d.hold(VOL)
    assert popup(d.h) == "50 %"
    d.volume(-1)
    assert popup(d.h) == "45 %"


# ---- what is heard ----

def test_the_converter_gets_the_cut_while_sending_and_for_the_test_tone(steps):
    stock, ours = Cw("main"), Cw()
    loud = []
    for m in (stock, ours):
        settled(m, 10)
        m.key(0xFF, True), m.samples(40)
        loud.append(np.abs(m.samples(200)[0]).max())
        m.key(0, False), m.samples(60)
    assert loud[0] == pytest.approx(loud[1], rel=0.001) == pytest.approx(STOCK_GAIN, rel=0.01)
    for n in (1, 2, 5, 7, 8, 9, 11, 14, 18, STEPS):
        settled(ours, steps[n])
        cut = 10 ** ((db(steps[n]) - ours.amplifier(0x12)) / 20)
        ours.key(0xFF, True), ours.samples(40)
        side, speaker = ours.samples(200)
        assert np.abs(side).max() == pytest.approx(loud[0] * cut, rel=0.005) and not speaker.any()
        ours.key(0, False), ours.samples(60)
        ours.cw(steps[n], tone=710 + n), ours.passes(1, ms=1), ours.interrupt(0x0800ADD8)                                # a new pitch sounds
        assert np.abs(ours.samples(90)[0]).max() == pytest.approx(loud[0] * cut, rel=0.005)
        ours.passes(12), ours.samples(60)


def test_the_speaker_does_not_depend_on_it(steps):
    m, heard = Cw(), []
    for n in (USUAL, 1, 8, STEPS, 0):
        settled(m, steps[n]), m.samples(60)
        heard.append(m.samples()[1])
    assert np.ptp(heard[0]) > 1e-4 and all(np.allclose(h, heard[0], atol=1e-9) for h in heard)


def test_every_step_sounds_the_test_tone(steps):
    """Also those that only differ in the cut. The same again does not."""
    m = Cw()
    m.passes(2), m.cw(steps[0]), m.passes(30)
    for n in [*range(1, STEPS + 1), *range(STEPS - 1, -1, -1)]:
        m.cw(steps[n]), m.passes(1, ms=1), m.interrupt(0x0800ADD8)
        assert m.read(0x2000301C, 1) == b"\1", n
        m.passes(12)
        assert m.read(0x2000301C, 1) == b"\0"
        writes = m.chip.get(0x12)
        m.passes(3)
        assert m.read(0x2000301C, 1) == b"\0" and m.chip.get(0x12) == writes


@pytest.mark.parametrize("way", [1, -1])
def test_turning_it_does_not_click(steps, way):
    """The second difference of a pure tone is small. Without the slow change the lower steps are seen in it."""
    m = Cw()
    first, last = (1, 8)[::way]                                  # the samples do all of it here, and the amplifier nothing
    m.passes(2), settled(m, steps[first])
    sound = []
    for n in range(7):
        m.cw(steps[first + (n + 1) * way]), m.passes(1, ms=1)
        sound += [m.samples(1)[0] for _ in range(50)]
    sound = np.concatenate(sound[8:])
    top = np.array([np.abs(sound[i:i + 480]).max() for i in range(0, len(sound) - 480, 480)])
    bend = np.abs(np.diff(sound, 2))
    around = np.array([top[min(i // 480, len(top) - 1)] for i in range(len(bend))])
    pure = (2 * math.pi * 700 / 48000) ** 2
    assert (bend / around).max() < 2.2 * pure                    # a step of 1.5 dB at its top would be 19 times that
    assert top[-1] / top[0] == pytest.approx(10 ** ((db(steps[last]) - db(steps[first + way])) / 20), rel=0.2)


def test_a_change_is_not_louder_than_before_and_after(steps):
    """While a tone goes on. The amplifier and the cut change one after the other: at most by a step for a moment."""
    m = Cw()
    m.passes(2), settled(m, steps[1]), m.key(0xFF, True)
    for n in [2, 1, 0, 1, 7, 8, 9, 8, 10, 11, 12, 11, 1, STEPS, 1, 9, 7, 0, USUAL]:
        before, loudest = m.sidetone_db, -math.inf
        m.cw(steps[n])
        for _ in range(400):
            m.write(m.FRAME, bytes(m.settings)), m.samples(1)
            loudest = max(loudest, m.sidetone_db)
            if _ == 20:                                          # the main loop looks at it every 10 ms or so
                m.passes(1, ms=1)
        assert m.sidetone_db == pytest.approx(db(steps[n]), abs=0.02)
        assert loudest <= max(before, db(steps[n])) + 1.6


def test_the_tune_at_power_on_is_as_quiet(steps):
    """The first sound there is. Stock sets the level of it once, after the first settings have come."""
    for n in (1, 8, USUAL):
        m = Cw()
        m.cw(steps[n]), m.write(0x2000D751, b"\1"), m.run("started")
        m.samples(3)
        assert m.sidetone_db == pytest.approx(db(steps[n]), abs=0.02)
        m.call(0x0800F124, 0x08017F9C), m.interrupt(0x0800ADD8)
        assert 0 < np.abs(m.samples(40)[0]).max() == pytest.approx(STOCK_GAIN * 10 ** ((db(steps[n]) - m.amplifier(0x12)) / 20), rel=0.01)


def test_without_the_patches_nothing_changes():
    """Every setting stock can have sounds as before, sample by sample."""
    old = tuple(name for name in MAIN if name not in ("cwvolume-main",))
    for v in (1, 10, 15):
        heard = []
        for names in (MAIN, old):
            m = Cw(*names)
            settled(m, v), m.key(0xFF, True)
            heard.append((m.samples(120), m.amplifier(0x12)))
        assert (heard[0][0] == heard[1][0]).all() and heard[0][1] == heard[1][1]
