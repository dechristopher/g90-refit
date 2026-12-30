"""The notch filter: its settings and its place on the scope in the head, the filter in the main unit, and the way from one to the other."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_R1, UC_ARM_REG_SP, UC_HOOK_CODE, Head
from screen import choices, page
from test_button import AB, CMP, LAST_ZOOM, MW, NB_KEY, NOTCH, PRE, SPAN, Desk
from test_define import power_on
from test_keyer import HEAD, MAIN
from test_keyer import Radio as Both
from test_settle import AUTO, SLOW, Radio
from test_xit import DIAL, FUNC_KEY
from unicorn.arm_const import UC_ARM_REG_S0

LSB, L_D, USB, U_D, CW, CWR, FM, AM = range(8)
STATE, SAVED, OURS, ZOOM, WORD = 0x20008900, 0x20008880, 0x20005848, SETTINGS + 0x58, 0x58
NARROW, WIDE = (50, 100, 200, 300), (500, 700, 1000, 1500)
WIDTHS = NARROW + WIDE
MODE, MODE_UP = 0x18, 0x28
BLACK, WHITE, GRAY, AMBER = 0, 0xFFFF, 0x9492, 0x05FF
DB = lambda ratio: 20 * np.log10(np.abs(ratio) + 1e-12)


# ---- the filter, main unit ----

def setting(pitch, width):
    n = WIDTHS.index(width)
    return pitch // 2 << 10 | (n & 3) << 22 | (n >> 2) << 27


CODE = setting(8190, 1500)                                       # all bits of it


def response(pitch, width, n=6000):
    """What the filter itself does to a single 1 among zeros, once it has taken a new setting; as a function of the pitch in Hz."""
    r = Radio()
    r.write(r.FRAME + WORD, struct.pack("<I", setting(pitch, width) | 25))
    out = []
    for i in range(100 + n):
        r.u.reg_write(UC_ARM_REG_S0, struct.unpack("<I", struct.pack("<f", i == 100))[0])
        r.call("notch")
        out.append(struct.unpack("<f", struct.pack("<I", r.u.reg_read(UC_ARM_REG_S0)))[0])
    assert out[:100] == [0] * 100 and max(map(abs, out[-100:])) < 1e-6
    out = np.array(out[100:])
    return lambda hz: DB((out * np.exp(-2j * np.pi * hz * np.arange(n) / 12000)).sum())


@pytest.mark.parametrize("width", NARROW)
@pytest.mark.parametrize("pitch", [300, 850, 1500, 2700, 4400])
def test_the_shape(pitch, width):
    gain = response(pitch, width)
    for hz in np.linspace(-0.2, 0.2, 9) * width:
        assert gain(pitch + hz) < -27                            # deep enough to miss the middle by a fifth of the width
    for side in (-1, 1):
        assert -7 < gain(pitch + side * width / 2) < -2.5
        assert -1.6 < gain(pitch + side * width) < 0.2
    for hz in (50, 5900, *(pitch + side * k * width for side in (-1, 1) for k in (2, 3, 5))):
        if 40 < hz < 5950 and abs(hz - pitch) >= 2 * width:
            assert -0.5 < gain(hz) < 0.3


@pytest.mark.parametrize("width", WIDE)
@pytest.mark.parametrize("pitch", [300, 850, 1500, 2700, 4400])
def test_a_wide_one_is_deep_over_most_of_its_width(pitch, width):
    gain = response(pitch, width)
    low, high = max(pitch - width / 2, 30), pitch + width / 2
    steps = np.array([gain(hz) for hz in range(0, 6001, 10)])
    deep = 10 * np.flatnonzero(steps < -40)
    assert len(deep) * 10 > 0.6 * (high - low) and (np.diff(deep) == 10).all()                                # without a gap
    assert deep[0] < pitch + 20 and deep[-1] > pitch - 20 and max(steps[deep[0] // 10:deep[-1] // 10]) < -40
    middle = steps[deep[len(deep) // 10] // 10:deep[-1 - len(deep) // 10] // 10]
    assert -43.8 < max(middle) < -43.2                           # all of it as deep as it was designed
    for edge in (low, high):
        assert -2.8 < gain(edge) < -2.3                          # 3 dB below the highest, which is 0.5 dB up
    beside = [steps[hz // 10] for hz in range(0, 6001, 10) if hz > high + width / 8 or hz < low - width / 8]
    assert min(beside) > -0.1 and max(beside) < 0.6


@pytest.mark.parametrize("pitch,width", [(40, 500), (40, 1500), (700, 1500), (5800, 500), (5800, 1500)])
def test_a_wide_one_near_the_end_of_the_range(pitch, width):
    """Half of it would be below 0 Hz, or above 6 kHz. It is just narrower there."""
    gain = response(pitch, width, 9000)
    low, high = max(pitch - width / 2, 30), min(pitch + width / 2, 5900)
    assert -3.3 < gain(low) < -2.3 and -2.8 < gain(high) < -2.3
    middle = {40: 100, 700: 700, 5800: 5800}[pitch]
    assert gain(middle) < -40 and gain(3500) > -0.1


def test_the_wide_filter_is_as_good_as_the_radio_can_calculate():
    """A tone in it is gone to the last bit that matters, and noise does not build up over 10 s."""
    r = Radio()
    r.write(r.FRAME + WORD, struct.pack("<I", setting(300, 1500)))
    out = []
    for i in range(24000):
        r.u.reg_write(UC_ARM_REG_S0, struct.unpack("<I", struct.pack("<f", 0.1 * np.sin(2 * np.pi * 300 * i / 12000) if i < 12000 else 0))[0])
        r.call("notch")
        out.append(struct.unpack("<f", struct.pack("<I", r.u.reg_read(UC_ARM_REG_S0)))[0])
    out = np.abs(np.array(out))
    assert out[9000:12000].max() < 0.1 / 100 and out[20000:].max() < 1e-7


def tone(x, hz):
    x, t = x - x.mean(), np.arange(len(x)) / 48000
    w = np.hanning(len(x))
    return DB((x * w * np.exp(-2j * np.pi * hz * t)).sum() / w.sum() * 2)


def heard(mode, wanted, carrier=None, louder=0, word=0, agc=AUTO, passes=80):
    """The level of the wanted tone, -95 dB at the antenna, and that of the carrier at the speaker."""
    r = Radio(mode=mode, edges=(9, 19) if mode == CW else (4, 54), agc=agc).ready()
    r.stations = [(10 ** (-95 / 20), wanted)] + ([(10 ** ((louder - 95) / 20), carrier)] if carrier else [])
    r.settings[WORD:WORD + 4] = struct.pack("<I", word | r.settings[WORD] & 63)
    r.log = []
    r.passes(passes)
    x = np.concatenate([row[3] for row in r.log[-500:]])
    return tone(x, wanted), tone(x, carrier or 3000)


@pytest.mark.parametrize("mode,wanted,carrier,louder,width,agc", [
    (CW, 700, 850, 40, 100, AUTO), (CW, 700, 820, 60, 100, AUTO), (CW, 700, 780, 40, 50, AUTO), (USB, 800, 1500, 40, 200, AUTO),
    (USB, 800, 1500, 60, 200, SLOW), (USB, 1500, 400, 40, 300, AUTO)])
def test_a_carrier_no_longer_turns_the_receiver_down(mode, wanted, carrier, louder, width, agc):
    alone, _ = heard(mode, wanted, agc=agc)
    covered, there = heard(mode, wanted, carrier, louder, agc=agc)
    notched, gone = heard(mode, wanted, carrier, louder, setting(carrier, width), agc)
    assert covered < alone - 25 and there > alone                # what is wrong without it
    assert abs(notched - alone) < 2.5 and gone < alone - 25


@pytest.mark.parametrize("pitch,width,stations", [(2000, 700, (1800, 2000, 2200)), (2300, 1000, (2000, 2150, 2300, 2450, 2600)),
                                                  (2400, 1500, (2000, 2200, 2400, 2600, 2850))])
def test_a_neighboring_station_no_longer_turns_the_receiver_down(pitch, width, stations):
    """Speech is wider than any carrier: here some tones, 40 dB louder than the wanted one altogether."""
    def noisy(word):
        r = Radio(mode=USB, edges=(4, 54), agc=AUTO).ready()
        r.stations = [(10 ** (-95 / 20), 800)] + [(10 ** (-55 / 20) / len(stations), hz) for hz in stations if word is not None]
        r.settings[WORD:WORD + 4] = struct.pack("<I", (word or 0) | r.settings[WORD] & 63)
        r.log = []
        r.passes(80)
        x = np.concatenate([row[3] for row in r.log[-500:]])
        return tone(x, 800), max(tone(x, hz) for hz in stations)
    (alone, _), (covered, there), (notched, gone) = noisy(None), noisy(0), noisy(setting(pitch, width))
    assert covered < alone - 20 and there > alone - 8
    assert abs(notched - alone) < 2.5 and gone < alone - 10
    assert noisy(setting(pitch, 300))[0] < alone - 15            # what V1.108 could do


@pytest.mark.parametrize("width,off,left", [(50, 10, 4), (100, 20, 5), (200, 30, 2), (300, 50, 5)])
def test_how_far_off_it_may_be(width, off, left):
    alone, _ = heard(CW, 700)
    notched, _ = heard(CW, 700, 850 + off, 40, setting(850, width))
    assert notched > alone - left


def blocks(names, word, stations=((1e-3, 700), (3e-2, 850)), passes=12):
    r = Radio.__new__(Radio)
    r.__init__(stock=False)
    if names != MAIN:
        r = with_patches(names)
    r.ready()
    r.stations = list(stations)
    r.settings[WORD:WORD + 4] = struct.pack("<I", word)
    r.log = []
    r.passes(passes)
    return np.concatenate([row[3] for row in r.log])


def with_patches(names):
    import test_settle
    old, test_settle.MAIN = test_settle.MAIN, names
    try:
        return Radio()
    finally:
        test_settle.MAIN = old


def test_switched_off_the_sound_is_the_same_to_the_last_bit():
    without = tuple(n for n in MAIN if n != "notch-main")
    assert (blocks(MAIN, 10) == blocks(without, 10)).all()
    assert not (blocks(MAIN, 10 | setting(850, 100)) == blocks(without, 10 | setting(850, 100))).all()      # an older main unit ignores it


def test_it_moves_when_the_carrier_gets_there():
    """The dial moves by 10 Hz 25 times a second. A new frequency and a new pitch arrive in the same frame."""
    r = Radio(mode=CW, edges=(9, 19)).ready()
    pitch, station, carrier = 850, (10 ** (-95 / 20), 700), 10 ** (-55 / 20)
    r.stations = [station, (carrier, pitch)]
    r.settings[WORD:WORD + 4] = struct.pack("<I", setting(pitch, 100) | 10)
    r.passes(50)
    r.log = []
    for i in range(12):
        new = pitch + (10 if i < 6 else -10)
        carrier *= np.exp(-2j * np.pi * (pitch - new) * r.at / 48000)      # retuning does not make the phase jump
        pitch = new
        r.stations = [station, (carrier, pitch)]
        r.settings[WORD:WORD + 4] = struct.pack("<I", setting(pitch, 100) | 10)
        r.write(r.FRAME + WORD, bytes(r.settings[WORD:WORD + 4]))
        r.run_for(40)
    x = np.concatenate([row[3] for row in r.log])
    levels = np.array([tone(part, 700) for part in x[:len(x) // 480 * 480].reshape(-1, 480)])
    assert np.median(levels) > -54 and levels.min() > -60       # -53 without a carrier, -85 with it and without the notch


def test_a_message_does_not_move_it():
    """Its text is in the same bits."""
    r = Radio()
    say = lambda word: (r.write(r.FRAME + WORD, struct.pack("<I", word)), [r.call("notch") for _ in range(80)], r.word(0x2002C604))[-1]
    for width in (200, 1000):
        code = say(setting(850, width))
        assert code == 850 // 2 | WIDTHS.index(width) << 12
        for text in (0x123450, 0xFFFFC0, 0):
            for part in (2, 8, 30, 31):                          # some have the bit of the wide ones, others not
                assert say(3 << 29 | part << 24 | text) == code
        assert say(30 << 24 | setting(1200, 50)) == code         # the editor is open: the same bit says so
        assert say(30 << 24) == code
    assert say(0) == 0


@pytest.mark.parametrize("rubbish", [b"\x5a", b"\xff", b"\x3f"])
def test_whatever_is_in_ram_at_power_on(rubbish):
    """Nothing clears it there. 3f is a number near 1 everywhere, so it would be a filter."""
    def notch(*settings):
        r, out = Radio(), []
        r.write(0x2002C600, rubbish * 0x80 if settings[0] is None else bytes(0x80))
        for word in settings[1:]:
            r.write(r.FRAME + WORD, struct.pack("<I", word))
            for i in range(200):
                r.u.reg_write(UC_ARM_REG_S0, struct.unpack("<I", struct.pack("<f", np.sin(i)))[0])
                r.call("notch")
                out.append(r.u.reg_read(UC_ARM_REG_S0))
        return out
    dirty = notch(None, 0, setting(850, 100))
    assert dirty == notch(0, 0, setting(850, 100))
    assert dirty[:200] == [struct.unpack("<I", struct.pack("<f", np.sin(i)))[0] for i in range(200)]


def test_from_one_kind_to_the_other():
    """While it runs. The fourth section has never been used, or holds what was there long ago."""
    r, rng, out = Radio(), np.random.default_rng(2), []
    r.write(0x2002C600, b"\x3f" * 0x100)
    for width in (200, 1000, 100, 1500, 500, 50):
        r.write(r.FRAME + WORD, struct.pack("<I", setting(1500, width)))
        for i in range(700):
            r.u.reg_write(UC_ARM_REG_S0, struct.unpack("<I", struct.pack("<f", 0.1 * np.sin(2 * np.pi * 1500 * len(out) / 12000)))[0])
            r.call("notch")
            out.append(struct.unpack("<f", struct.pack("<I", r.u.reg_read(UC_ARM_REG_S0)))[0])
    out = np.abs(np.array(out)).reshape(-1, 700)
    assert out.max() < 0.25 and out[1:5, 600:].max() < 0.1 / 50 and out[3, 400:].max() < 0.1 / 90


def test_the_decoder_and_the_speaker_get_the_same():
    r = Radio(mode=CW, edges=(9, 19)).ready()
    r.stations = [(1e-3, 700), (3e-2, 850)]
    r.settings[WORD:WORD + 4] = struct.pack("<I", setting(850, 100))
    r.passes(10)
    decoder, speaker = [], []
    r.u.hook_add(UC_HOOK_CODE, lambda uc, *_: decoder.append(uc.reg_read(UC_ARM_REG_S0)), begin=r.syms["heard"] & ~1, end=r.syms["heard"] & ~1)
    r.u.hook_add(UC_HOOK_CODE, lambda uc, *_: speaker.append(r.word(uc.reg_read(UC_ARM_REG_SP) + 0x30 + uc.reg_read(UC_ARM_REG_R1)) & 0xFFFFFFFF),
                 begin=0x080098FE, end=0x080098FE)
    r.passes(5)
    assert len(decoder) > 500 and decoder == speaker


# ---- the settings, head unit ----

def group(mode):
    return 0 if mode in (CW, CWR) else 1 if mode in (LSB, USB) else 2 if mode in (L_D, U_D) else 3


def mode_of(d):
    return d.h.read(SETTINGS + 9, 1)[0]


def state(d):
    """(on, page, pitch it was set to), for the mode it is in."""
    g = group(mode_of(d))
    values = struct.unpack("<4i4h2B", d.h.read(STATE, 26))
    return values[8] >> g & 1, values[9], values[4 + g]


def saved(d):
    """(pitch, width, does it follow) for CW, SSB, data and AM; None = never."""
    return [None if word == 0xFFFF else (2 * (word & 0xFFF), WIDTHS[word >> 12 & 7], not word >> 15)
            for word in struct.unpack("<4H", d.h.read(SAVED, 8))]


def go(d, page):
    """Opens the settings at this one: 0 on/off, 1 pitch, 2 width, 3 follow."""
    d.hold(NB_KEY)
    for _ in range(page):
        d.press(NB_KEY)


def sent(d):
    """(pitch, width) that the head puts into its frame, None = off."""
    d.h.write(0x20007604, d.h.read(SETTINGS, 0x60))
    d.h.call("before_crc")
    word = d.h.word(0x20007604 + WORD)
    assert word & 63 == d.h.word(ZOOM) and word & 0xF7000000 == 0 and (word & CODE == 0 or word >> 10 & 0xFFF)
    return (2 * (word >> 10 & 0xFFF), WIDTHS[word >> 22 & 3 | word >> 25 & 4]) if word >> 10 & 0xFFF else None


def dials(d):
    return d.h.word(0x200071B0) == 14


def ready(mode=CW, pitch=850, **kw):
    """On, at this pitch, and the settings are closed."""
    d = Desk(mode=mode, **kw)
    d.hold(NB_KEY), d.turn(1), d.press(NB_KEY)
    d.turn((pitch - state(d)[2]) // 10)
    d.hold(NB_KEY)
    assert not dials(d) and state(d)[::2] == (1, pitch) and sent(d)[0] == pitch
    return d


def test_the_settings_one_after_the_other():
    """As for the noise blanker: hold, the dial changes, a press goes on, and after the last one the dial tunes again."""
    d = Desk()
    start, icon = d.freq, d.filter_icon
    shows = lambda title, text: d.shows(title, text)
    assert sent(d) is None
    d.hold(NB_KEY)
    assert shows("NOTCH", "OFF") and dials(d) and sent(d) is None
    d.turn(1)
    assert shows("NOTCH", "ON") and sent(d) == (900, 100)        # 200 Hz beside the station
    d.press(NB_KEY)
    assert shows("N PITCH", "900 Hz")
    d.turn(-7)
    assert shows("N PITCH", "830 Hz") and sent(d) == (830, 100)
    d.press(NB_KEY)
    assert shows("N WIDTH", "100 Hz")
    d.turn(1)
    assert shows("N WIDTH", "200 Hz") and sent(d) == (830, 200)
    for width in (300, *WIDE, 1500):
        d.turn(1)
        assert shows("N WIDTH", f"{width} Hz") and sent(d) == (830, width)
    d.turn(-9)
    assert shows("N WIDTH", "50 Hz") and sent(d) == (830, 50)
    d.press(NB_KEY)
    assert shows("N FOLLOW", "ON")
    d.turn(1)
    assert shows("N FOLLOW", "OFF")
    d.turn(1)
    assert shows("N FOLLOW", "ON") and d.freq == start
    d.press(NB_KEY), d.passes(3)
    assert not dials(d) and (d.filter_icon == icon).all() and sent(d) == (830, 50)
    d.turn(3)
    assert d.freq != start
    d.hold(NB_KEY), d.turn(1)
    assert sent(d) is None and shows("NOTCH", "OFF") and d.stock == []


@pytest.mark.parametrize("end", ["hold", "wait"])
def test_other_ways_to_close_them(end):
    d = Desk()
    icon, start = d.filter_icon, d.freq
    d.hold(NB_KEY), d.press(NB_KEY), d.turn(2)
    d.wait(29_000)
    assert dials(d)
    d.turn(1), d.wait(28_000)                                    # every turn gives it another 30 s
    assert dials(d)
    d.hold(NB_KEY) if end == "hold" else d.wait(2100)
    d.passes(3)
    assert not dials(d) and (d.filter_icon == icon).all()
    d.press(NB_KEY)
    assert d.stock == ["NB"]                                     # a press is stock's again
    d.h.write(0x200071B0, 0), d.turn(1)
    assert d.freq != start


@pytest.mark.parametrize("key,name", [(MW, "MW"), (AB, "A/B"), (PRE, "PRE"), (CMP, "CMP"), (NB_KEY, "NB")])
def test_on_any_button_and_only_that_one_goes_on(key, name):
    d = Desk(*[NOTCH if k == key else SPAN for k in (MW, AB, PRE, CMP, NB_KEY)])
    d.hold(key)
    for page in (1, 2, 3):
        d.press(key)
        assert dials(d) and state(d)[1] == page and d.stock == []
    d.press(key), d.passes(3)
    assert not dials(d) and d.stock == []
    d.press(key)
    assert d.stock == [name]
    d.passes(3), d.hold(key)
    other = {PRE: CMP}.get(key, PRE)
    d.press(other)
    assert dials(d) and state(d)[1] == 0 and d.stock == [name, {PRE: "PRE", CMP: "CMP"}[other]]


def test_another_function_on_the_dial_closes_them():
    d = Desk()
    d.hold(NB_KEY), d.turn(1), d.hold(DIAL), d.turn(40)
    assert d.rit == 40 and not dials(d) and sent(d) is not None
    d.press(NB_KEY)
    assert d.stock == ["NB"]


def test_it_can_be_switched_by_one_button():
    d = Desk(on_pre=9)
    for want in ("ON", "OFF", "ON"):
        d.hold(PRE)
        assert d.shows("NOTCH", want) and not dials(d) and (sent(d) == (900, 100)) == (want == "ON")
    d.h.write(SETTINGS + 9, bytes([USB]))                        # the one for CW is on
    for want in ("ON", "OFF", "ON"):
        d.hold(PRE)
        assert d.shows("NOTCH", want) and (sent(d) == (1000, 200)) == (want == "ON")


@pytest.mark.parametrize("mode,low,high", [(CW, 450, 950), (CWR, 450, 950), (USB, 300, 3000), (LSB, 300, 3000), (U_D, 100, 3100), (AM, 50, 3000),
                                           (FM, 50, 4500)])
def test_the_pitch_stays_where_something_is_heard(mode, low, high):
    d = Desk(mode=mode, simple=0)
    d.hold(NB_KEY), d.turn(1)
    assert sent(d) == ((900, 100) if mode in (CW, CWR) else (1000, 200))
    d.press(NB_KEY), d.turn(-700)
    assert sent(d)[0] == low and d.shows("N PITCH", f"{low} Hz")
    d.turn(700)
    assert sent(d)[0] == high


# ---- it follows a carrier, or stays at one pitch ----

def pitch_of(on_air, d, mode, tone=700):
    """What a carrier sounds like. Written down mode by mode, from what these modes are."""
    zero = d.freq + d.rit
    return {USB: on_air - zero, U_D: on_air - zero, LSB: zero - on_air, L_D: zero - on_air, CW: on_air - zero + tone, CWR: zero - on_air + tone}[mode]


@pytest.mark.parametrize("mode,pitch", [(USB, 1500), (U_D, 1500), (LSB, 1500), (L_D, 1500), (CW, 850), (CWR, 850)])
def test_it_follows_the_carrier(mode, pitch):
    d = ready(mode, pitch)
    side = -1 if mode in (LSB, L_D, CWR) else 1
    on_air = d.freq + side * (pitch - (700 if mode in (CW, CWR) else 0))
    assert pitch_of(on_air, d, mode) == pitch
    moves = [lambda: d.turn(5), lambda: d.turn(-9), lambda: (d.hold(DIAL), d.turn(130)), lambda: d.turn(-270), lambda: (d.press(DIAL), d.turn(3))]
    seen = {pitch}
    for move in moves:
        move()
        want = pitch_of(on_air, d, mode)
        assert abs(sent(d)[0] - want) <= 1                       # 2 Hz a step on the way
        seen.add(want)
    assert len(seen) > 4


def test_it_follows_through_a_change_of_the_mode_or_the_cw_tone():
    """From one side to the other: each kind of mode has a notch of its own, test_each_kind_of_mode_has_its_own()."""
    for modes in ((USB, LSB, USB), (U_D, L_D, U_D), (CW, CWR, CW)):
        d = ready(modes[0], 850)
        on_air = d.freq + 850 - (700 if modes[0] == CW else 0)
        d.h.write(SETTINGS + 4, struct.pack("<I", on_air - 100))
        for mode in modes:
            d.h.write(SETTINGS + 9, bytes([mode]))
            want = pitch_of(on_air, d, mode)
            assert want == {CW: 800, CWR: 600, LSB: -100, L_D: -100}.get(mode, 100)
            assert sent(d) == ((want, 100 if mode in (CW, CWR) else 200) if want > 0 else None)
    d.h.write(SETTINGS + 0x50, d.h.word(SETTINGS + 0x50) & ~0xFFF0 | 600 << 4)
    assert sent(d)[0] == pitch_of(on_air, d, CW, 600) == 700


def test_off_while_the_carrier_cannot_be_heard_and_back_with_it():
    d = ready(USB, 1500)
    home = d.freq
    for away, want in ((1500, None), (1470, None), (1440, 60), (-4200, 5700), (-4500, None), (7_000_000, None), (-14_000_000, None), (0, 1500)):
        d.h.write(SETTINGS + 4, struct.pack("<I", home + away))
        assert sent(d) == (want and (want, 200))
    d.h.write(SETTINGS + 4, struct.pack("<I", home + 100_000))
    d.hold(NB_KEY), d.press(NB_KEY)
    assert d.shows("N PITCH", "---")
    d.turn(-1)                                                   # the dial fetches it
    assert sent(d) == (3000 if sent(d)[0] > 1000 else 300, 200)


def test_switching_it_on_finds_a_place_that_can_be_heard():
    d = ready(USB, 1500)
    d.hold(NB_KEY), d.turn(1), d.hold(NB_KEY)
    d.turn(2)                                                    # still near: it is where it was
    moved = pitch_of(d.freq, d, USB)
    d.hold(NB_KEY), d.turn(1)
    near = sent(d)[0]
    assert near != 1500 and abs(near - 1500) < 300 and moved == 0
    d.turn(1), d.hold(NB_KEY)
    for mhz, last in ((7_030_000, 1500), (3_700_000, 2200)):       # out of reach: where the dial had put it last
        d.h.write(SETTINGS + 4, struct.pack("<I", mhz))
        d.hold(NB_KEY), d.turn(1)
        assert sent(d) == (last, 200)
        d.press(NB_KEY), d.turn(70), d.hold(NB_KEY)
        assert sent(d) == (last + 700, 200)
        d.hold(NB_KEY), d.turn(1), d.hold(NB_KEY)
        assert sent(d) is None


@pytest.mark.parametrize("mode,pitch", [(USB, 1500), (CWR, 850), (AM, 1500)])
def test_or_it_stays_at_one_pitch(mode, pitch):
    d = ready(mode, pitch)
    if mode != AM:                                               # there it always does
        d.hold(NB_KEY), d.press(NB_KEY), d.press(NB_KEY), d.press(NB_KEY), d.turn(1), d.press(NB_KEY), d.passes(3)
    start = d.freq
    d.turn(20), d.hold(DIAL), d.turn(200), d.press(DIAL)
    assert d.freq != start and d.rit == 200 and sent(d)[0] == pitch


def test_the_pitch_belongs_to_the_frequency_in_the_same_frame():
    """The dial, the mode or RIT may change between the copy that is sent and the next one."""
    d = ready(USB, 1500)
    d.h.write(0x20007604, d.h.read(SETTINGS, 0x60))
    word = lambda: (d.h.call("before_crc"), d.h.word(0x20007604 + WORD) >> 10)[1]
    before = word()
    assert before == setting(1500, 200) >> 10 != 0
    for at, new in ((4, struct.pack("<I", d.freq + 300)), (0x54, struct.pack("<h", 100)), (9, bytes([CW]))):
        d.h.write(SETTINGS + at, new)
        assert word() == before


def test_following_starts_from_where_it_is():
    d = ready(USB, 1500)
    follow = lambda: (d.hold(NB_KEY), d.press(NB_KEY), d.press(NB_KEY), d.press(NB_KEY), d.turn(1), d.press(NB_KEY), d.passes(3))
    d.h.write(SETTINGS + 4, struct.pack("<I", d.freq + 200))
    follow()
    assert sent(d)[0] == 1300
    d.h.write(SETTINGS + 4, struct.pack("<I", d.freq + 5000))
    assert sent(d)[0] == 1300
    follow()
    assert sent(d)[0] == 1300
    d.h.write(SETTINGS + 4, struct.pack("<I", d.freq - 100))
    assert sent(d)[0] == 1400


def test_each_kind_of_mode_has_its_own():
    """On or off, the pitch, the width, and whether it follows. LSB and USB share one, and so do the others with two."""
    d = Desk(mode=CW)
    into = lambda mode: d.h.write(SETTINGS + 9, bytes([mode]))
    want = {CW: (870, 50), USB: (1500, 1000), U_D: (2100, 500), AM: (1230, 300)}
    for mode, (pitch, width) in want.items():
        into(mode)
        assert sent(d) is None                                   # the one before was on
        go(d, 0), d.turn(1), d.press(NB_KEY), d.turn((pitch - state(d)[2]) // 10), d.press(NB_KEY)
        d.turn(WIDTHS.index(width) - WIDTHS.index(sent(d)[1])), d.press(NB_KEY)
        if mode in (USB, AM):
            d.turn(1)                                            # these do not follow
        d.press(NB_KEY), d.passes(3)
        assert sent(d) == (pitch, width) and not dials(d)
    assert saved(d) == [(870, 50, True), (1500, 1000, False), (2100, 500, True), (1230, 300, False)]
    for mode, twin in ((CW, CWR), (USB, LSB), (U_D, L_D), (AM, FM)):
        into(mode)
        assert sent(d) == want[mode]
        into(twin)
        assert sent(d) == {CWR: (530, 50), L_D: None}.get(twin, want[mode])            # what follows is lower there, or on the other side
    into(USB), d.turn(30)
    assert sent(d) == want[USB]                                  # it stays at its pitch
    d.turn(-30), into(U_D), d.turn(30)
    assert sent(d)[0] < want[U_D][0]                             # and this one with its carrier
    d.turn(-30)
    into(USB), go(d, 0), d.turn(1), d.hold(NB_KEY)               # off
    for mode in want:
        into(mode)
        assert sent(d) == (None if mode == USB else want[mode])


def saving_and_power_on(d):
    """Stock's own saving when it is switched off, then from the start: RAM is cleared, and it loads. Without its screen."""
    d.h.call(0x0800FD6C), d.h.call(0x0800FF44)
    d.h.write(SETTINGS, bytes(0x60))
    d.h.run_code(0x08011818, 0x08011842, d.h.stack)
    assert d.h.read(SAVED, 0x28) == bytes(0x28)
    power_on(d.h)


@pytest.mark.parametrize("mode,pitch,start", [(CW, 860, 900), (USB, 1700, 1000), (L_D, 1700, 1000), (AM, 1700, 1000)])
@pytest.mark.parametrize("follow", [True, False])
def test_what_is_saved(mode, pitch, start, follow):
    """What the dial has set, that it is on, and where on the air. V1.153 only saved the first."""
    d = Desk(mode=mode)
    others = d.h.read(OURS, 4)
    go(d, 0), d.turn(1)
    assert sent(d) == (start, 100 if mode == CW else 200) and d.h.read(SAVED, 8) == b"\xff" * 8          # only looked at
    d.press(NB_KEY), d.turn((pitch - start) // 10), d.press(NB_KEY), d.turn(3), d.press(NB_KEY), d.turn(0 if follow else 1), d.press(NB_KEY)
    want = pitch, 500 if mode == CW else 700
    assert sent(d) == want
    ours = [(*want, follow) if g == group(mode) else None for g in range(4)]
    assert saved(d) == ours and d.h.read(OURS, 4) == others      # what V1.108 had saved stays, for a way back
    freq, there = d.freq, d.h.read(STATE, 25)
    saving_and_power_on(d)
    assert saved(d) == ours and d.h.read(STATE, 28) == there + bytes(3) and sent(d) == want and d.freq == freq
    pages, d = d.h.read(0x0803E000, 0x1000), Desk(mode=mode)     # one with a screen
    d.h.write(0x0803E000, pages), d.h.call(0x080101A8)
    assert saved(d) == ours and sent(d) == want
    d = Desk(mode=mode)
    d.h.write(0x0803E000, pages[:0x4C0].ljust(0x1000, b"\xff")), d.h.call(0x080101A8)         # as V1.153 leaves it
    assert saved(d) == ours and sent(d) is None
    d.h.write(SETTINGS + 4, struct.pack("<I", freq + 50_000))    # another frequency: the pitch is where it starts
    go(d, 0)
    assert sent(d) is None and state(d) == (0, 0, pitch)
    d.turn(1)
    assert sent(d) == want
    d.passes(3), d.hold(NB_KEY)
    d.h.write(SETTINGS + 4, struct.pack("<I", freq + 50_100))
    assert (sent(d) == want) == (not follow or mode == AM)


def test_nothing_else_in_the_page_changes():
    """Stock's settings are saved as before, and what is between them and ours and behind ours stays erased."""
    pages, steps = [], []
    for names in (HEAD, ("zoom-head",)):                         # that one has nothing to do with saving
        h = Head(*names)
        steps.append([])
        for name, at in (("open", 0x08005404), ("close", 0x0800541C), ("erase", 0x0800542C), ("write", 0x080054F8)):
            h.u.hook_add(UC_HOOK_CODE, lambda *_, name=name: steps[-1].append(name), begin=at, end=at)
        h.write(0x0803E000, b"\xA5" * 0x800), h.write(0x0803E800, b"\x12" * 16)
        h.write(SETTINGS, bytes(range(1, 97))), h.write(0x200071DC, bytes(range(256)) * 2 + bytes(range(160)))
        h.write(0x20008880, bytes(range(100, 228))), h.write(0x20008948, bytes(range(1, 9)))         # ours, in both places
        h.write(0x2000587C, bytes(range(200, 228)))              # the callsign: V1.149 had a copy behind them
        h.call(0x0800FF44)
        pages.append(h.read(0x0803E000, 0x810))
    ours, stock = pages
    assert ours[:0x400] == stock[:0x400] and stock[0x38C:0x800] == b"\xff" * 0x474 and ours[0x5B4:] == stock[0x5B4:]
    assert ours[0x4A0:0x4BC] == b"\xff" * 24 + struct.pack("<I", 1)              # the filters before; room for more; the number, and a sum
    assert ours[0x400:0x488] == bytes(range(100, 228)) + bytes(range(1, 9))
    assert len(set(stock[0x60:0x300])) == 256 and stock[0x800:] == b"\x12" * 16
    more = sum(word != 0xFFFFFFFF for word, in struct.iter_unpack("<I", ours[0x400:0x5B4]))              # the others are there already
    assert steps[1] == ["open", "erase"] + ["write"] * 227 + ["close"] and steps[0] == steps[1][:-1] + ["write"] * more + ["close"]


def test_a_factory_reset_leaves_them():
    """As the other settings of ours. It loads, puts its own back to their defaults, saves and loads again."""
    d = Desk(mode=USB)
    go(d, 2), d.turn(3), d.hold(NB_KEY)
    before, ours = saved(d), d.h.read(OURS, 4)
    assert before == [None, (0, 700, True), None, None]
    d.h.call(0x0800FF44), d.h.write(SAVED, bytes(8))
    d.h.returns(0, 0x0800E4E0, 0x080108AC)
    d.h.call(0x08010208)
    assert saved(d) == before and d.h.read(OURS, 4) == ours


@pytest.mark.parametrize("cw", range(4))
@pytest.mark.parametrize("other", range(4))
@pytest.mark.parametrize("last", [0x80, 0x21, 0xFF])
def test_what_an_older_version_has_saved_goes_on(cw, other, last):
    """A width for CW and one for the rest, XOR their defaults, and whether it follows; 255 = never saved."""
    d = Desk(mode=CW)
    d.h.write(OURS + 2, bytes([other << 6 | cw << 4 | 7, last]))
    for mode in (CW, USB, U_D, AM):
        width, follow = NARROW[cw ^ 1 if mode == CW else other ^ 2], "OFF" if last == 0x80 else "ON"
        d.h.write(SETTINGS + 9, bytes([mode]))
        go(d, 0), d.turn(1)
        assert sent(d)[1] == width
        d.press(NB_KEY), d.press(NB_KEY), d.press(NB_KEY)
        assert d.shows("N FOLLOW", follow)
        d.press(NB_KEY), d.passes(3)
    assert saved(d) == [None] * 4 and d.h.read(OURS + 2, 2) == bytes([other << 6 | cw << 4 | 7, last])
    go(d, 1), d.turn(-1), d.hold(NB_KEY)                         # in AM. From now on it is in the new place
    assert saved(d) == [None] * 3 + [(990, NARROW[other ^ 2], last != 0x80)]


def test_only_what_can_be_heard_is_saved():
    d = ready(USB, 1500)
    assert saved(d)[1] == (1500, 200, True)
    d.h.write(SETTINGS + 4, struct.pack("<I", d.freq + 1600))    # now the carrier is 100 Hz on the other side
    go(d, 3), d.turn(1), d.hold(NB_KEY)
    assert saved(d)[1] == (1500, 200, False) and sent(d) is None
    d = ready(USB, 1500)
    d.h.write(SETTINGS + 4, struct.pack("<I", d.freq + 301))
    go(d, 3), d.turn(1), d.hold(NB_KEY)
    assert saved(d)[1] == (1198, 200, False) and sent(d) == (1198, 200)                  # here it stays


def test_the_mode_may_change_while_they_are_open():
    d = Desk(mode=USB)
    go(d, 1), d.turn(5)
    assert saved(d)[1][0] == 1050
    d.press(MODE), d.passes(2)
    assert mode_of(d) == L_D and d.shows("N PITCH", "1000 Hz") and dials(d) and saved(d)[2] is None
    d.press(MODE_UP), d.passes(2)
    assert mode_of(d) == USB and d.shows("N PITCH", "1050 Hz")
    d.wait(28_000)
    assert dials(d)
    d.wait(2_100), d.passes(3)
    assert not dials(d)
    icon = d.filter_icon
    d.press(MODE), d.passes(3), d.press(MODE_UP), d.passes(3)
    assert not dials(d) and (d.filter_icon == icon).all()        # closed: nothing appears
    go(d, 1)
    d.h.write(SETTINGS + 9, bytes([CW])), d.turn(1)
    assert d.shows("N PITCH", "910 Hz") and [s and s[0] for s in saved(d)] == [910, 1050, None, None]
    d.press(NB_KEY)
    assert d.shows("N WIDTH", "100 Hz")


def test_the_other_settings_in_the_same_bytes_leave_it_alone():
    d = Desk(on_mw=SPAN)
    d.h.write(OURS + 2, bytes([0xB0, 0x80]))
    d.h.write(ZOOM, 51), d.hold(MW)
    assert d.h.read(OURS + 2, 2) == bytes([0xB0, 0x80 | 51]) and d.h.word(ZOOM) == 0
    d.hold(MW)
    assert d.h.word(ZOOM) == 51
    h = Head(*HEAD)
    h.write(OURS + 2, b"\xB0")
    h.system_menu("Key Debounce", ("turn", 1), 0x21)                      # from 5 to 6 ms
    assert h.read(OURS + 2, 1)[0] == 0xB0 | 6 ^ 5


def test_a_radio_that_never_saved_anything():
    d = Desk(on_mw=SPAN)
    d.h.write(LAST_ZOOM, b"\xFF")
    d.hold(NB_KEY), d.turn(1)
    before = sent(d)[0]
    d.h.write(SETTINGS + 4, struct.pack("<I", d.freq + 40))
    assert sent(d)[0] == before - 40                             # it follows


# ---- both units together ----

def test_from_the_dial_to_the_filter():
    r = Both({1: ("PARIS", 0)}, mode=CW)
    code = lambda: r.main.word(0x2000D968 + WORD) & CODE if not r.main.word(0x2000D968 + WORD) >> 29 else "message"
    r.head.write(0x200071C7, b"\0")
    r.head.write(Head.KEYS, NB_KEY), r.run(1200), r.head.write(Head.KEYS, 0), r.run(100)
    assert code() == 0
    r.head.turn("dial", 1), r.run(150)
    assert code() == setting(900, 100)
    r.press(NB_KEY), r.head.turn("dial", -5), r.run(150)
    assert code() == setting(850, 100)
    r.press(NB_KEY), r.head.turn("dial", 3), r.run(150)          # a wide one
    assert code() == setting(850, 500)
    r.head.turn("dial", -3), r.run(150)
    assert code() == setting(850, 100)
    r.hold(1), r.run(400)
    assert r.playing and code() == "message"
    r.run(9000)
    assert not r.playing and code() == setting(850, 100)


# ---- on the scope ----

def scope(d, transmit=False):
    """The columns of the picture with a flat trace at the bottom, as LCD colours, from row 5 of the scope: no grid line, no label."""
    d.h.lcd[:] = 0
    for _ in range(30):
        d.h.spectrum(np.zeros(160, int), transmit)
    return d.h.lcd[76 + 20].copy()


def edges(d):
    """First and last column of the passband."""
    row = scope(d)
    at = np.flatnonzero((row >> 11 > 7) & (row & 31 < 5))        # blue and green, hardly any red; brighter on a grid line
    return at.min(), at.max()


@pytest.mark.parametrize("mode,low,high", [(USB, 300, 3000), (LSB, 300, 3000), (CW, 450, 950), (CWR, 450, 950)])
@pytest.mark.parametrize("zoom,rit", [(0, 0), (50, 0), (50, 300), (55, -120)])
def test_it_is_drawn_where_the_passband_has_that_pitch(mode, low, high, zoom, rit):
    """tests of the zoom check the passband against the signals of the main unit, so this ties the line to them."""
    d = Desk(mode=mode, simple=0)
    d.h.write(ZOOM, zoom), d.h.write(SETTINGS + 0x54, struct.pack("<h", rit))
    left, right = edges(d)
    d.hold(NB_KEY), d.turn(1), d.press(NB_KEY)
    for steps, column in ((-700, left), (700, right)):
        d.turn(steps)
        if mode in (LSB, CWR):
            column = left + right - column
        row = scope(d)
        white = np.flatnonzero(row == WHITE)
        if 2 < column < 157:                                     # else the passband goes on beyond the edge of the screen
            assert len(white) == 1 and abs(white[0] - column) <= 1 or AMBER in row[column - 1:column + 2]          # the dial comes first
        else:
            assert len(white) <= 1


@pytest.mark.parametrize("width,columns", [(50, 7), (100, 11), (200, 21), (300, 31)])            # both halves rounded, and the line
def test_the_gap_is_as_wide_as_the_notch(width, columns):
    d = ready(CW, 850)
    d.h.write(ZOOM, 55)                                          # 1.6 kHz: 10 Hz a column
    d.h.write(SAVED, struct.pack("<H", WIDTHS.index(width) << 12 | 425))
    d.h.write(SETTINGS + 4, struct.pack("<I", d.freq + 100))     # to the middle of the passband
    row = scope(d)
    line, = np.flatnonzero(row == WHITE)
    passband = np.flatnonzero((row >> 11 > 7) & (row & 31 < 4) & (row != AMBER))
    before, after = passband[passband < line].max(), passband[passband > line].min()       # there is some on both sides
    assert after - before - 1 == columns and line - before == after - line


@pytest.mark.parametrize("mode", [USB, LSB])
@pytest.mark.parametrize("width", WIDE)
def test_a_wide_gap(mode, width):
    d = ready(mode, 1600)
    without = Desk(mode=mode)
    for x in (d, without):
        x.h.write(ZOOM, 50)                                      # 5 kHz: 31.25 Hz a column
    d.h.write(SAVED + 2, struct.pack("<H", WIDTHS.index(width) << 12 | 800))
    row, before = scope(d), scope(without)
    gap = np.flatnonzero(row != before)
    assert abs(len(gap) - width / 31.25) <= 2 and (np.diff(gap) == 1).all()
    line, = np.flatnonzero(row == WHITE)
    assert abs((gap[0] + gap[-1]) / 2 - line) <= 0.5 and set(row[gap].tolist()) == {BLACK, WHITE}
    assert abs(line - (80 + (1 if mode == USB else -1) * 1600 / 31.25)) <= 1


@pytest.mark.parametrize("mode,pitch", [(USB, 400), (LSB, 400), (AM, 400)])
def test_a_wide_gap_ends_at_0_hz(mode, pitch):
    d, without = ready(mode, pitch), Desk(mode=mode)
    for x in (d, without):
        x.h.write(ZOOM, 50)
        x.h.write(SETTINGS + 0x54, struct.pack("<h", 300 if mode == USB else -300 if mode == LSB else 0))      # so the dial is elsewhere
    d.h.write(SAVED + 2 * group(mode), struct.pack("<H", 7 << 12 | pitch // 2))
    if mode != AM:                                               # it follows, and was moved with RIT
        go(d, 1), d.turn(-300), d.turn((pitch - 300) // 10), d.hold(NB_KEY), d.passes(3)
    assert sent(d) == (pitch, 1500)
    zero = 80 + {USB: 300 / 31.25, LSB: -300 / 31.25, AM: 0}[mode]
    a, b = ((scope(x), x.h.lcd[76:113].copy())[1] for x in (d, without))
    changed = np.flatnonzero((a[1:36] != b[1:36]).any(axis=0))
    if mode == USB:
        assert 0 <= changed[0] - zero <= 1.5 and abs(changed[-1] - zero - 1150 / 31.25) <= 1.5
    elif mode == LSB:
        assert 0 <= zero - changed[-1] <= 1.5 and abs(zero - changed[0] - 1150 / 31.25) <= 1.5
    else:
        assert abs(changed[0] - 80 + 1050 / 31.25) <= 1.5 and abs(changed[-1] - 80 - 1250 / 31.25) <= 1.5   # the receiver is 100 Hz higher


def test_from_far_away_there_is_only_the_line():
    d = ready(USB, 1500)
    d.h.write(ZOOM, 0)
    row = scope(d)
    x, = np.flatnonzero(row == WHITE)
    assert x == 85 and row[x - 1] and row[x + 1]


def test_gray_while_it_does_nothing():
    d = Desk(mode=USB)
    plain = scope(d)
    assert GRAY not in plain and WHITE not in plain
    d.hold(NB_KEY)                                               # off, but the settings are open: where it would be
    row = scope(d)
    assert (row == GRAY).sum() == 1 and WHITE not in row and (row != plain).sum() == 1
    d.hold(NB_KEY), d.passes(3)
    assert (scope(d) == plain).all()
    d.hold(NB_KEY), d.turn(1), d.hold(NB_KEY)
    assert (scope(d) == WHITE).sum() == 1
    d.h.write(ZOOM, 0), d.h.write(SETTINGS + 4, struct.pack("<I", d.freq + 3000))          # below 0 Hz
    row = scope(d)
    assert (row == GRAY).sum() == 1 and WHITE not in row


def test_the_one_of_another_mode_is_not_drawn():
    d, plain = Desk(mode=USB), scope(Desk(mode=USB))
    d.hold(NB_KEY), d.hold(NB_KEY), d.passes(3)                  # looked at once, so it has a place; it is off
    d.h.write(SETTINGS + 9, bytes([CW]))
    d.hold(NB_KEY), d.turn(1), d.hold(NB_KEY), d.passes(3)
    assert (scope(d) == WHITE).sum() == 1
    d.h.write(SETTINGS + 9, bytes([USB]))
    assert (scope(d) == plain).all()
    d.hold(NB_KEY)
    row = scope(d)
    assert (row == GRAY).sum() == 1 and WHITE not in row and (row != plain).sum() == 1                       # no gap either


def test_the_rest_of_the_picture_stays():
    d, without = ready(CW, 850), Desk(mode=CW)
    for x in (d, without):
        x.h.write(ZOOM, 50), x.h.write(SETTINGS + 0x54, 2 * 300 << 16)                     # XIT, so there is a light blue line
        scope(x), x.passes(3)
    a, b = d.h.lcd[76:113], without.h.lcd[76:113]
    changed = np.flatnonzero((a != b).any(axis=0))
    assert 1 <= len(changed) <= 6 and changed[-1] - changed[0] == len(changed) - 1
    assert (scope(d, transmit=True) == scope(without, transmit=True)).all()


def test_am_has_two_and_fm_none():
    for mode, lines in ((AM, 2), (FM, 0)):
        d = Desk(mode=mode)
        d.hold(NB_KEY), d.turn(1)
        at = np.flatnonzero(scope(d) == WHITE)
        assert len(at) == lines and (lines == 0 or at.sum() == 160)
        assert sent(d) == (1000, 200)
        d.h.write(ZOOM, 50)                                      # 31.25 Hz a column. The receiver is 100 Hz above the dial
        assert np.flatnonzero(scope(d) == WHITE).tolist() == [80 - 900 * 160 // 5000 - 1, 80 + 1100 * 160 // 5000][:lines]


def test_func_and_hold_is_the_menu_and_not_the_notch():
    d = Desk()
    titles = [choices(d.menu(key, ("dial", 0), 0x24)[0]).title for key in (MW, AB, PRE, CMP, NB_KEY)]
    assert titles == ["User define 3: MW", "User define 4: A/B", "User define 5: PRE", "User define 6: CMP", "User define 7: NB"] and not dials(d)


# ---- the same in the system menu ----

@pytest.mark.parametrize("mode", [CW, CWR, USB, LSB, U_D, AM, FM])
@pytest.mark.parametrize("on,pitch,width,follow", [(1, 13, 0, 0), (1, -11, 3, 1), (0, 4, 0, 0), (1, 999, -1, 1), (1, -999, 99, 0)])
def test_in_the_menu_as_with_its_button(mode, on, pitch, width, follow):
    """All four settings, for the mode that is set: afterwards the radio is in the same state."""
    button, menu = Desk(mode=mode), Desk(mode=mode)
    go(button, 0)
    for steps in (on, pitch, width, follow):
        if steps:
            button.turn(steps)
        button.press(NB_KEY)
    knob, dial = lambda n: ("filter", n), lambda n: ("dial", n)
    acts = knob(on), dial(1), knob(pitch), dial(1), knob(width), dial(1), knob(-follow)
    seen = menu.menu(FUNC_KEY, ("go", "Notch"), *acts, 0x21, func=False)
    assert saved(menu) == saved(button) and sent(menu) == sent(button) and (sent(menu) is None) == (not on)
    assert menu.h.read(STATE, 0x18) == button.h.read(STATE, 0x18)
    lines = dict(sum((page(p).lines for p in seen), []))
    assert lines["Notch"] == ("Off", "On")[on] and lines["Notch Pitch"] == f"{state(button)[2]} Hz" 
    assert lines["Notch Follow"] == ("On", "Off")[follow]
    menu.turn(3), button.turn(3)
    assert menu.freq == button.freq and sent(menu) == sent(button)


def test_the_menu_shows_what_the_button_has_set():
    d = ready(USB, 1700)
    d.hold(NB_KEY), d.press(NB_KEY), d.press(NB_KEY), d.turn(2), d.hold(NB_KEY)
    lines = dict(page(d.menu(FUNC_KEY, ("go", "Notch Width"), 0x21, func=False)[0]).lines)
    assert (lines["Notch"], lines["Notch Pitch"], lines["Notch Width"], lines["Notch Follow"]) == ("On", "1700 Hz", "500 Hz", "On")
    before = saved(d), d.h.read(STATE, 0x18), sent(d)
    d.menu(FUNC_KEY, ("go", "Digital NR"), *[("dial", 1)] * 6, 0x21, func=False)
    assert (saved(d), d.h.read(STATE, 0x18), sent(d)) == before  # looking at them changes nothing
    d.hold(NB_KEY)
    assert d.shows("NOTCH", "ON")
