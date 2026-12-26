"""The sound of the sidetone: its curves and harmonics as the converter gets them, the choice in the system menu, and the sample of it."""
import functools
import struct

import numpy as np
import pytest
import test_settle
from emu import SETTINGS, UC_ARM_REG_PC, UC_HOOK_CODE, UC_HOOK_MEM_WRITE
from screen import choices, page
from test_keyer import MAIN, PLAY, Radio as Link
from test_menu import LINES, OURS, desk, dial, go, knob
from test_settle import AM, CW, USB, Radio
from test_tone import pitch
from test_volume import EXIT, SAVE

SOFT, WARM, STRAIGHT = range(3)
STATE, ON, TOP = 0x2000DC18, 0x2000301C, 0.005                   # TOP: the level of stock's, of full scale
BEFORE = tuple(name for name in MAIN if name not in ("sidetone-main", "voice-main"))
UNIT = 90 * 32                                                   # samples in a dit of the sample


def samples(raw):
    raw = np.frombuffer(raw, "<u4")
    return (raw >> 16 | raw << 16).astype("<u4").view("<i4").reshape(-1, 2) / 2**31


class Ear(Radio):
    """Keeps all that goes to the two converters."""
    heard = None

    def block(self):
        super().block()
        if self.heard is not None:
            self.heard.append([samples(self.read(self.BUFFERS[n], 256)) for n in (0, 2)] + [self.read(ON, 1)[0], self.transmitting])

    def take(self):
        """(sidetone, speaker, what is sent, is stock's oscillator on, transmitting), and forget them."""
        audio, sent, on, transmitting = zip(*self.heard)
        self.heard = []
        audio = np.concatenate(audio)
        return audio[:, 0], audio[:, 1], np.concatenate(sent), np.array(on), np.array(transmitting)


def ear(sound=SOFT, names=MAIN, hz=600, volume=8, way=1, mode=CW):
    """way: the QSK time in units of 0.1 s, or QSK is "off", or the "editor" for messages is open. These two only make sidetone."""
    r = Ear.__new__(Ear)
    keep, test_settle.MAIN = test_settle.MAIN, names
    try:
        Radio.__init__(r, mode=mode)
    finally:
        test_settle.MAIN = keep
    struct.pack_into("<I", r.settings, 4, 14_025_000)
    flags, = struct.unpack_from("<I", r.settings, 0x24)
    struct.pack_into("<I", r.settings, 0x24, flags & ~(1 << 16) | 1 << 17 | (way != "off") << 16)
    r.settings[0x33] = way if way in range(16) else 1
    struct.pack_into("<I", r.settings, 0x50, hz << 4 | volume)
    choose(r, sound)
    r.ready()
    if way == "editor":
        struct.pack_into("<I", r.settings, 0x58, 30 << 24)
        r.passes(2)
    r.heard = []
    return r


def choose(r, sound):
    struct.pack_into("<I", r.settings, 0x58, sound << 24)


def dits(r, *passes, gap=6):
    for n in passes:
        r.paddle = 0xFF
        r.passes(n)
        r.paddle = 0
        r.passes(gap)
    r.passes(10)
    return r.take()


def parts(x):
    """The elements in it, each from its first sample to its last."""
    at = np.flatnonzero(x)
    return [x[a[0]:a[-1] + 1] for a in np.split(at, np.flatnonzero(np.diff(at) > 200) + 1)]


def expected(on, hz, sound):
    """An element for which the oscillator was on for so many samples."""
    up, down = (240, 240) if sound == STRAIGHT else (384, 576)
    n = np.arange(1, on + down)
    p = np.where(n <= on, np.minimum(n / up, 1), 1 - (n - on) / down)
    s = np.sin(2 * np.pi * hz * n / 48000)
    if sound == WARM:
        s = s + 0.1 * np.cos(4 * np.pi * hz * n / 48000) + 0.03 * np.sin(6 * np.pi * hz * n / 48000)
    return TOP * s * (p if sound == STRAIGHT else p * p * (3 - 2 * p))


@functools.cache
def keyed(sound, way, names=MAIN):
    return dits(ear(sound, names, way=way), 2, 6, 6, 12)


@pytest.mark.parametrize("way", [0, 1, 5, "off", "editor"])
@pytest.mark.parametrize("sound", [SOFT, WARM, STRAIGHT])
def test_the_curve_and_the_harmonics(sound, way):
    side, _, _, on, transmitting = keyed(sound, way)
    lengths = [32 * len(run) for run in np.split(on, np.flatnonzero(np.diff(on)) + 1) if run[0]]
    elements = parts(side)
    assert len(elements) == len(lengths) == 4 and transmitting.any()
    for x, n in zip(elements, lengths):
        want = expected(n, 600, sound)
        assert abs(len(x) - len(want)) < 6                       # nothing cuts off the end: neither the receiver nor the volume
        size = min(len(x), len(want))
        assert np.abs(x[:size] - want[:size]).max() < 0.004 * TOP


@pytest.mark.parametrize("way", [0, 1, "off", "editor"])
def test_stock_still_sounds_like_stock(way):
    ours, old = keyed(STRAIGHT, way)[0], keyed(SOFT, way, BEFORE)[0]
    assert np.abs(ours - old).max() < 0.01 * TOP and np.abs(old).max() > 0.99 * TOP


@pytest.mark.parametrize("sound", [SOFT, WARM, STRAIGHT])
def test_clean_tx_off_does_not_change_the_sound(sound):
    """Its bit is the next one in the same word."""
    ours, alone = keyed(sound | 4, 1)[0], keyed(sound, 1)[0]
    assert np.abs(alone).max() > 0.9 * TOP and (ours == alone).all()


def clicks(x, hz=600):
    """dB of what is more than 150 Hz away from the tone and its harmonics, against all."""
    power, f = np.abs(np.fft.rfft(x * np.blackman(len(x)))) ** 2, np.fft.rfftfreq(len(x), 1 / 48000)
    away = np.min([np.abs(f - n * hz) for n in (1, 2, 3)], axis=0) > 150
    return [10 * np.log10(power[away & part].sum() / power.sum()) for part in (np.abs(f - hz) < 1000, np.abs(f - hz) >= 1000)]


@pytest.mark.parametrize("sound", [SOFT, WARM])
def test_the_clicks_are_weaker(sound):
    (near, far), (old_near, old_far) = clicks(keyed(sound, 1)[0]), clicks(keyed(SOFT, 1, BEFORE)[0])
    assert near < old_near - 6 and far < old_far - 6


@pytest.mark.parametrize("sound", [SOFT, WARM, STRAIGHT])
def test_all_else_is_the_same_to_the_bit(sound):
    """What is received, and what is sent."""
    for way in (0, 1, "off", "editor"):
        ours, old = keyed(sound, way), keyed(SOFT, way, BEFORE)
        assert ours[1].any() and (ours[1] == old[1]).all() and (ours[2] == old[2]).all()
        assert (ours[3] == old[3]).all() and (ours[4] == old[4]).all()


def test_the_scope_gets_every_sample():
    """Our code is in the place of a copy that only the scope needs."""
    r, same = ear(SOFT), []
    look = lambda *_: same.append(r.read(0x200058FC, 256) == r.read(0x200057F8, 256) != bytes(256))
    r.u.hook_add(UC_HOOK_CODE, look, begin=0x08008D7E, end=0x08008D7E)
    r.passes(5)
    assert len(same) > 50 and all(same)


def test_the_time_that_it_takes():
    """Instructions in one block of 0.67 ms, or 112,000 clock cycles. Stock's receiver uses some 40,000."""
    for sound in (SOFT, WARM):
        r, count, seen = ear(sound), [0], []
        at = r.syms["sidetone"] & ~1
        r.u.hook_add(UC_HOOK_CODE, lambda *_: count.__setitem__(0, count[0] + 1), begin=at, end=at + 0x400)
        r.u.hook_add(UC_HOOK_CODE, lambda *_: count.__setitem__(0, count[0] + 1), begin=0x08010EE0, end=0x08010F67)
        r.paddle = 0xFF
        for _ in range(6):
            count[0] = 0
            r.block()
            seen.append(count[0])
            r.passes(1)
        assert 500 < max(seen) < 6000


# ---- the sample ----

def morse(x):
    """[(start, length)] in dits of the sample, of what is louder than half."""
    loud = np.convolve(np.abs(x), np.ones(480) / 480, "same") > TOP / np.pi
    edges = np.flatnonzero(np.diff(loud.astype(int))).reshape(-1, 2)
    return [(round((a - edges[0][0]) / UNIT, 1), round((b - a) / UNIT, 1)) for a, b in edges]


@pytest.mark.parametrize("mode", [CW, USB, AM])
def test_a_new_choice_is_heard_at_once(mode):
    r = ear(SOFT, hz=470, mode=mode)
    r.passes(20)
    assert not r.take()[0].any()                                 # nor at power-on
    for sound in (WARM, STRAIGHT, SOFT):
        choose(r, sound)
        r.passes(60)
        side, _, sent, on, transmitting = r.take()
        assert morse(side) == [(0, 1), (2, 3), (6, 1)] and not on.any() and not transmitting.any() and (sent == sent[0]).all()
        dah = parts(side)[1]
        assert np.abs(dah).max() == pytest.approx(np.abs(expected(9600, 470, sound)).max(), rel=0.01)
        assert pitch(dah) == pytest.approx(470, abs=1)
        assert len(dah) == pytest.approx(3 * UNIT + (240 if sound == STRAIGHT else 576), abs=6)


def test_a_quick_change_starts_it_again():
    r = ear(SOFT)
    choose(r, WARM), r.passes(20)                                # in the dah
    choose(r, STRAIGHT), r.passes(60)
    side = r.take()[0]
    lengths = [n for _, n in morse(side)]
    assert lengths[0] == 1 and 2 < lengths[1] < 3 and lengths[2:] == [3, 1]                    # the dah goes on as the new dit
    assert np.abs(np.diff(side)).max() < TOP * (2 * np.pi * 600 / 48000 * 1.3 + 1 / 240)      # no jump


@pytest.mark.parametrize("way", [1, "off"])
def test_the_key_goes_first(way):
    r = ear(SOFT, way=way)
    choose(r, WARM)
    r.passes(18)                                                 # in the dah
    r.paddle = 0xFF
    r.passes(6)
    r.paddle = 0
    r.passes(60)
    side, _, _, on, _ = r.take()
    end = 32 * (np.flatnonzero(on)[-1] + 1)
    assert on.any() and not side[end + 576:].any()               # the rest of it does not come


def test_other_tones_go_first_too():
    r = ear(SOFT)
    choose(r, WARM), r.passes(8)
    r.settings[0x50] ^= 1                                        # the tone for a new CW volume
    r.passes(60)
    side, _, _, on, _ = r.take()
    assert on.any() and not side[32 * (np.flatnonzero(on)[-1] + 1) + 576:].any()


def test_not_while_it_transmits():
    r = ear(SOFT, way=15)                                        # it waits for 1.5 s before it receives again
    dits(r, 6)
    choose(r, WARM), r.passes(60)
    side, _, _, _, transmitting = r.take()
    assert transmitting.all() and not side.any()


def test_a_tune_fades_with_its_own_pitch():
    r = ear(SOFT, hz=600)
    step = np.float32(1200 * 2 * np.pi / 48000)
    r.write(0x20003020, struct.pack("<f", step)), r.write(ON, b"\1"), r.passes(6)
    r.write(ON, b"\0"), r.passes(6)
    side, _, _, on, _ = r.take()
    x, = parts(side)
    want = expected(32 * int(on.sum()), 1200, SOFT)
    size = min(len(x), len(want))
    assert np.abs(x[:size] - want[:size]).max() < 0.004 * TOP


def test_messages_and_the_editor_leave_the_choice_alone():
    """The bits are something else then."""
    r = ear(WARM)
    for play, part in ((1, 0), (1, 1), (3, 2), (3, 0), (7, 31), (0, 30), (0, 31)):
        struct.pack_into("<I", r.settings, 0x58, play << 29 | part << 24)
        r.passes(3)
        assert struct.unpack("<2I", r.read(STATE + 4, 8)) == (WARM, 0)                         # and there is no sample
    choose(r, WARM), r.passes(3)
    assert struct.unpack("<2I", r.read(STATE + 4, 8)) == (WARM, 0)


def test_a_wide_notch_does_not_hold_it_back():
    """Its bit is right above those of the choice and of Clean TX."""
    r = ear(SOFT)
    for sound in (WARM, STRAIGHT, SOFT):
        for clean_off in (0, 4):
            struct.pack_into("<I", r.settings, 0x58, (8 | clean_off | sound) << 24 | 425 << 10)
            r.passes(3)
            assert r.word(STATE + 4) == sound


def test_nothing_is_heard_at_power_on():
    """Whatever it did before, and whether the first settings are there before the converter runs or after."""
    for late in (0, 300):
        r = ear(SOFT)
        choose(r, WARM), r.passes(15)                            # in a sample
        assert r.word(STATE + 8) > 0
        r.heard, r.running = [], False
        r.power_on(late)
        r.passes(30)
        assert not r.take()[0].any() and r.word(STATE + 4) == WARM
        x, = parts(dits(r, 6)[0])
        assert np.abs(x).max() == pytest.approx(np.abs(expected(2880, 600, WARM)).max(), rel=0.01)
    assert r.word(0x0800F244) == STATE + 24                      # start-up clears up to here


def test_stocks_loop_for_receiving():
    """Without the paddle: the tone for a new CW volume."""
    for sound in (SOFT, WARM, STRAIGHT):
        r = ear(sound)
        r.settings[0x50] ^= 1
        r.passes(20)
        side, _, _, on, transmitting = r.take()
        x, = parts(side)
        want = expected(32 * int(on.sum()), 600, sound)
        size = min(len(x), len(want))
        assert not transmitting.any() and abs(len(x) - len(want)) < 6 and np.abs(x[:size] - want[:size]).max() < 0.004 * TOP


def test_nothing_else_writes_where_it_keeps_its_state():
    r, who = ear(WARM), set()
    at = r.syms["sidetone"] & ~1
    r.u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, *_: who.add(uc.reg_read(UC_ARM_REG_PC) - at), begin=STATE, end=STATE + 23)
    dits(r, 6, 6)
    assert who and all(0 <= pc < 0x400 for pc in who)


# ---- the head ----

def test_the_menu_has_it_and_saves_it():
    d = desk()
    pictures = d.system(go("Sidetone"), dial(1), dial(1), dial(1), dial(-1), EXIT)
    assert [page(p).lines[3] for p in pictures] == [("Sidetone", name) for name in ("Soft", "Warm", "Stock", "Soft", "Stock")]
    assert d.h.read(OURS + 1, 1) == b"\0"
    assert not pictures[0][104:111].any()


def test_the_list_plays_every_choice_and_exit_goes_back():
    d, press = desk(), 0x101
    word = lambda: d.h.call(d.h.syms["sidetone_word"]) >> 24
    said = []
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: said.append(d.h.read(OURS + 1, 1)[0] >> 4), begin=0x080153C4, end=0x080153C4)
    shown = d.system(go("Sidetone"), press, dial(1), dial(1), EXIT, EXIT)
    a = choices(shown[1])
    assert (a.title, a.names, a.was, a.at, a.keys) == ("Sidetone", [["Soft", "Warm", "Stock"]], "Soft", "Soft", "- OK BACK -")
    assert choices(shown[3]).at == "Stock" and {0, 1, 2} <= set(said) and word() == SOFT
    d.system(press, dial(1), SAVE, SAVE)
    assert word() == WARM == d.h.read(OURS + 1, 1)[0] >> 4


def test_the_battery_and_the_sidetone_share_a_byte():
    d, names = desk(), [name for _, name in LINES]
    way = names.index("Sidetone") - names.index("Battery")
    d.system(go("Sidetone"), dial(2), SAVE)
    d.system(knob(-way), dial(-1), SAVE)                         # the menu opens where it was left
    assert d.h.read(OURS + 1, 1)[0] == 3 | STRAIGHT << 4
    battery, sidetone = (page(p) for p in d.system(knob(0), knob(way), EXIT))
    assert battery.lines[3] == ("Battery", "Off") and sidetone.lines[3] == ("Sidetone", "Stock")
    d.system(dial(1), SAVE)
    assert d.h.read(OURS + 1, 1)[0] == 3 | SOFT << 4


@pytest.mark.parametrize("byte,sound", [(0, SOFT), (3, SOFT), (0x12, WARM), (0x21, STRAIGHT), (0x30, SOFT), (0xBF, SOFT)])
def test_from_the_head_to_the_main_unit(byte, sound):
    """The whole word, with a message and the editor in between."""
    link = Link({1: ("E", 0)})
    link.head.write(SETTINGS + 0x5D, bytes([byte]))
    link.run(200)
    assert link.main.word(0x2000D968 + 0x58) >> 24 == sound
    link.hold(1)
    seen = set()
    for _ in range(20):
        link.run(50)
        seen.add(link.main.word(0x2000D968 + 0x58) >> 24)
    assert sound in seen and any(word >> 5 for word in seen)     # the message, and then the choice again


def test_the_editor_is_open_with_every_choice():
    for sound in (SOFT, WARM, STRAIGHT):
        link = Link({})
        link.head.write(SETTINGS + 0x5D, bytes([sound << 4]))
        link.head.write(PLAY + 4, b"\1")
        link.run(200)
        assert link.main.word(0x2000D968 + 0x58) >> 24 == 30
