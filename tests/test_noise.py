"""Noise reduction and automatic notch: what one hears of a noisy band with stations and whistles, through the whole main unit; then the
settings, the buttons and the sign on the head."""
import struct

import numpy as np
import pytest
import test_settle
from emu import SETTINGS, UC_ARM_REG_PC, UC_HOOK_CODE, UC_HOOK_MEM_WRITE
from test_button import CMP, PRE, Desk
from test_keyer import HEAD, MAIN
from test_peak import EXTRA
from test_settle import AM, AUTO, CW, FM, JOLTS, NOISE, OFF, SLOW, USB, Radio, level
from test_xit import DIAL
from unicorn.arm_const import UC_ARM_REG_S0

LSB, LSB_DATA, USB_DATA, CWR = 0, 1, 3, 5
STATE, SIZE = 0x20014800, 0x3800
WHISTLES = 0x40
WIDE, NARROW = (4, 54), (9, 19)
RATE = 48000


def reduction(n):
    return n << 4


def voice(seconds, seed=1, high=125):
    """Something like speech, as the antenna gets it in USB: a pitch that is never still, its overtones, and syllables."""
    rng, t = np.random.default_rng(seed), np.arange(int(seconds * RATE)) / RATE
    pitch = high * (1 + 0.144 * np.sin(2 * np.pi * 0.7 * t) + 0.072 * np.sin(2 * np.pi * 2.3 * t + 1))
    turn, x = np.cumsum(pitch) / RATE, np.zeros(len(t), complex)
    for k in range(1 if high > 200 else 3, 2600 // high):
        strength = np.exp(-((k * pitch - 600 - 250 * np.sin(2 * np.pi * 1.1 * t)) / 350) ** 2) + 0.4 * np.exp(-((k * pitch - 1700) / 400) ** 2)
        x += strength * np.exp(-2j * np.pi * (k * turn + rng.random()))
    x *= np.clip(np.sin(2 * np.pi * 3.1 * t) * 2 + 0.6, 0, 1)
    return x / np.sqrt(np.mean(np.abs(x) ** 2))


def keying(wpm, seconds):
    """CQ, over and over: 1 while the key is down."""
    units = [int(c) for c in "11101011101000111011101011100000000"]
    n = (np.arange(int(seconds * RATE)) / RATE / (1.2 / wpm)).astype(int) % len(units)
    ramp = np.hanning(481)
    return np.convolve(np.array(units, float)[n], ramp / ramp.sum(), "same")


class Air(Radio):
    """The radio with any signal at the antenna, besides what test_settle has. The names are the patches of the main unit."""
    source = None

    def __init__(self, names=MAIN, **kw):
        old, test_settle.MAIN = test_settle.MAIN, names
        try:
            super().__init__(**kw)
        finally:
            test_settle.MAIN = old

    def antenna(self, n):
        z = super().antenna(n)
        return z if self.source is None or self.transmitting else z + self.source[(n - self.start) % len(self.source)]

    def listen(self, seconds, bits=None, source=None, stations=()):
        """The sound of so many seconds, as one array."""
        if bits is not None:
            self.settings[EXTRA] = bits
        self.source, self.stations, self.start, self.log = source, list(stations), self.at, []
        self.passes(round(seconds * 100))
        return np.concatenate([row[3] for row in self.log])


ready = {}


def air(names=MAIN, **kw):
    """A radio that has been receiving noise for a while; the same one, put back, for all tests that want it so."""
    key = names, tuple(sorted(kw.items()))
    if key not in ready:
        r = Air(names, **kw).ready()
        r.at_first = r.at, r.since
        ready[key] = r
    r = ready[key]
    r.write(0x20000000, r.saved[0]), r.u.context_restore(r.saved[1])
    r.settings[:], r.log, r.half, r.jolt = r.saved[2], [], 0, None
    r.source, r.stations, (r.at, r.since) = None, [], r.at_first
    r.noise = np.random.default_rng(1)
    return r


def db(x):
    return 20 * np.log10(np.sqrt(np.mean(np.square(x))) + 1e-12)


def tone(x, hz):
    """The level of one tone, in dB, and with that window nothing of those beside it."""
    w = np.blackman(len(x))
    return 20 * np.log10(abs(np.sum(w * x * np.exp(-2j * np.pi * hz * np.arange(len(x)) / RATE))) * 2 ** 0.5 / w.sum() + 1e-12)


# ---- noise reduction ----

@pytest.mark.parametrize("mode,edges", [(USB, WIDE), (LSB, WIDE), (CW, NARROW), (CWR, WIDE), (AM, (2, 80))])
@pytest.mark.parametrize("n,least,most", [(1, 5.5, 8.5), (2, 8.5, 12.5), (3, 13, 19)])
def test_noise_gets_quieter(mode, edges, n, least, most):
    r = air(mode=mode, edges=edges)
    carrier = [(2e-4, -100)] * (mode == AM)
    if mode == AM:
        r.listen(0.8, stations=carrier)
    before = db(r.listen(0.3, stations=carrier))
    after = db(r.listen(1.3, reduction(n), stations=carrier)[-RATE // 2:])
    assert least < before - after < most


@pytest.mark.parametrize("n,most", [(1, 1), (2, 1.5), (3, 2.5)])
def test_a_voice_stays_as_loud(n, most):
    x, out = voice(1.5) * NOISE * 1.5, []
    for bits in (0, reduction(n)):
        r = air(mode=USB, edges=WIDE)
        r.listen(0.7, bits)
        out.append(r.listen(1.5, source=x))
    assert -0.5 < db(out[0]) - db(out[1]) < most


@pytest.mark.parametrize("wpm,snr,n,most", [(20, 10, 2, 1.5), (20, 5, 1, 2), (20, 5, 2, 3), (35, 10, 2, 2), (35, 10, 3, 2.5), (45, 15, 3, 1.5)])
def test_morse_stays_as_loud_and_as_long(wpm, snr, n, most):
    """In a filter of 500 Hz. The signal is told from the noise by taking the same noise with the opposite signal."""
    key = keying(wpm, 1.2)
    strength = NOISE * np.sqrt(500 / RATE * 2) * 10 ** (snr / 20)
    x = key * strength * np.exp(-2j * np.pi * 700 * np.arange(len(key)) / RATE)
    out = []
    for bits in (0, reduction(n)):
        both = []
        for sign in (1, -1):
            r = air(mode=CW, edges=NARROW, agc=OFF)
            r.listen(0.5, bits)
            both.append(r.listen(1.2, source=sign * x))
        signal = (both[0] - both[1]) / 2 * np.exp(-2j * np.pi * 700 * np.arange(len(key)) / RATE)
        out.append(np.abs(np.convolve(signal, np.ones(137) / 137, "same")))              # two waves
    late = max(range(0, 2000, 20), key=lambda d: np.dot(out[0][:-2000], out[1][d:len(key) - 2000 + d]))
    stock, ours = out[0][4800:-4800], out[1][4800 + late:len(key) - 4800 + late]
    assert abs(late / 48 - 28) < 2.5                             # without AGC stock does not delay it; with AGC by 10 ms
    on, off = stock > 0.95 * np.median(stock[stock > stock.max() / 2]), stock < 0.05 * stock.max()
    lost = db(stock[on]) - db(ours[on])
    assert -0.3 < lost < most and db(ours[off]) < db(ours[on]) - 20
    half = [np.mean(s > np.median(s[on]) / 2) for s in (stock, ours)]                    # how much of the time the key seems to be down
    assert half[1] == pytest.approx(half[0], abs=0.05)


def test_the_noise_does_not_swell_when_a_strong_station_stops():
    """If the reduction were ahead of the AGC, that would make up for it."""
    out = []
    for bits in (0, reduction(2)):
        r = air(mode=USB, edges=WIDE)
        r.listen(0.8, bits)
        r.listen(0.3, stations=[(1e-3, 1000)])
        x = r.listen(0.6)
        out.append([db(x[int(t * RATE):int((t + 0.05) * RATE)]) for t in np.arange(0.2, 0.6, 0.05)])
    assert (np.array(out[0]) - out[1] > 8).all()


def test_morse_in_the_noise_is_not_taken_for_noise_in_time():
    """As loud as the noise in a filter of 500 Hz."""
    key, out = keying(18, 2.4), []
    x = key * NOISE * np.sqrt(500 / RATE * 2) * np.exp(-2j * np.pi * 700 * np.arange(len(key)) / RATE)
    for bits in (0, reduction(2)):
        r = air(mode=CW, edges=NARROW, agc=OFF)
        r.listen(0.6, bits)
        out.append(tone(r.listen(2.4, source=x)[RATE:], 700))
    assert out[0] - out[1] < 6


def test_the_gain_of_the_agc_fits_the_sound():
    """A station that gets 20 dB louder at once: ours is stock's, 18 ms later, every 5 ms. Too early, and there would be a hole."""
    x, out = 1e-4 * np.exp(-2j * np.pi * 1000 * np.arange(int(0.8 * RATE)) / RATE), []
    x[RATE // 2:] *= 10
    for bits, late in ((0, 0), (reduction(1), 882)):
        r = air(mode=USB, edges=WIDE)
        r.listen(0.6, bits)
        y = r.listen(0.8, source=x)
        out.append(np.array([db(y[i:i + 240]) for i in range(int(0.45 * RATE) + late, int(0.6 * RATE) + late, 240)]))
    assert np.abs(out[0] - out[1]).max() < 1.5


def test_it_gets_used_to_noise_that_is_much_louder():
    """20 dB: it takes 3 s."""
    more = np.random.default_rng(5).normal(size=(2, 3 * RATE)) * NOISE * 10
    x, r = more[0] + 1j * more[1], air(mode=USB, edges=WIDE)
    r.listen(0.8, reduction(2))
    ours, plain = r.listen(3, source=x)[-RATE // 5:], air(mode=USB, edges=WIDE).listen(0.6, source=x)[-RATE // 5:]
    assert db(plain) - db(ours) > 7


@pytest.mark.parametrize("change", ["louder", "quieter", "filter"])
def test_it_gets_used_to_other_noise(change):
    r = air(mode=USB, edges=WIDE if change != "filter" else (9, 19))
    r.listen(0.8, reduction(2))
    n = 2.2 * RATE
    more = np.random.default_rng(5).normal(size=(2, int(n))) * NOISE * 3
    if change == "quieter":
        r.listen(1.2, source=more[0] + 1j * more[1])
    if change == "filter":
        r.settings[0x0D], r.settings[0x0C] = WIDE
    x = r.listen(2.2 if change == "louder" else 0.8, source=more[0] + 1j * more[1] if change == "louder" else None)[-RATE // 5:]
    plain = air(mode=USB, edges=WIDE)
    y = plain.listen(0.6, source=more[0] + 1j * more[1] if change == "louder" else None)[-RATE // 5:]
    assert db(y) - db(x) > 8


# ---- automatic notch ----

@pytest.mark.parametrize("mode", [USB, LSB])
@pytest.mark.parametrize("bits", [WHISTLES, WHISTLES | reduction(2)])
@pytest.mark.parametrize("pitches,louder", [((1503.7,), 30), ((812.5, 1300, 2210.3), 10), ((415,), 0)])
def test_whistles_vanish(mode, bits, pitches, louder):
    """And the voice is as loud again as without them, because they no longer turn the receiver down."""
    side, x = (1 if mode == USB else -1), voice(2) * NOISE * 10
    x = x if mode == USB else x.conj()
    stations = [(NOISE * 10 * 10 ** (louder / 20), side * hz) for hz in pitches]
    clean = air(mode=mode, edges=WIDE).listen(2, 0, x)
    whistling = air(mode=mode, edges=WIDE).listen(1.2, 0, x, stations)
    ours = air(mode=mode, edges=WIDE).listen(2, bits, x, stations)
    for hz in pitches:
        assert tone(ours[int(0.8 * RATE):], hz) < tone(whistling[int(0.6 * RATE):], hz) - (35 if louder else 20)
    assert db(ours[RATE:]) == pytest.approx(db(clean[RATE:]), abs=2)


@pytest.mark.parametrize("high", [125, 170, 230, 280])
def test_a_voice_is_no_whistle(high):
    """Not a bit of the sound changes. The higher the voice, the more its overtones look like whistles."""
    x = voice(2, 2, high) * NOISE * 30
    out = [air(mode=USB, edges=WIDE).listen(2, bits, x) for bits in (0, WHISTLES)]
    assert (out[0] == out[1]).all()


def test_it_lets_go_when_the_whistle_stops():
    """A new one at the same pitch, too short to be sure of, is as loud as if there had never been one."""
    r, out = air(mode=USB, edges=WIDE), []
    r.listen(1, WHISTLES, stations=[(1e-4, 1000)])
    r.listen(0.7)
    out.append(r.listen(0.12, stations=[(1e-4, 1000)]))
    r = air(mode=USB, edges=WIDE)
    r.listen(1.7, WHISTLES)
    out.append(r.listen(0.12, stations=[(1e-4, 1000)]))
    after, never = (tone(x[-2400:], 1000) for x in out)
    assert after == pytest.approx(never, abs=1) and after > -52


def test_it_follows_a_whistle_that_drifts():
    n = np.arange(2 * RATE) / RATE
    x = 1e-4 * np.exp(-2j * np.pi * (1000 * n + 10 * n * n))      # 20 Hz a second
    r, plain = air(mode=USB, edges=WIDE), air(mode=USB, edges=WIDE)
    ours, whistle = r.listen(2, WHISTLES, x), plain.listen(0.5, 0, x)
    assert db(ours[RATE:]) < db(whistle[RATE // 4:]) - 20


# ---- when it is off, and where it does nothing ----

@pytest.mark.parametrize("mode,bits", [(USB, 0), (CW, 0), (AM, 0), (FM, 0), (USB_DATA, 0x70), (LSB_DATA, 0x70), (CW, WHISTLES), (AM, WHISTLES)])
def test_otherwise_the_sound_is_the_same_to_the_last_bit(mode, bits):
    out = []
    for names, sent in ((MAIN, bits), (tuple(n for n in MAIN if n not in ("noise-main", "voice-main")), 0)):
        r = air(names, mode=mode, edges=(4, 30))
        out.append(r.listen(0.4, sent, stations=[(1e-3, -100 if mode >= AM else 700), (1e-4, 1200)]))
    assert (out[0] == out[1]).all() and np.abs(out[0]).max() > 1e-4


def test_afterwards_it_is_the_same_again():
    out = []
    for bits in (0, 0x70):
        r = air(mode=USB, edges=WIDE)
        r.listen(0.4, bits)
        r.listen(0.1, 0)
        out.append(r.listen(0.2, 0))
    assert (out[0] == out[1]).all()


def test_the_decoder_hears_the_noise_as_it_is():
    """Its own filters are made for it."""
    seen = {}
    for bits in (0, reduction(3)):
        r = air(mode=CW, edges=NARROW)
        got = seen[bits] = []
        hook = r.u.hook_add(UC_HOOK_CODE, lambda uc, *_: got.append(uc.reg_read(UC_ARM_REG_S0)), begin=r.syms["heard"] & ~1, end=r.syms["heard"] & ~1)
        r.u.ctl_flush_tb()
        r.listen(0.3, bits, stations=[(1e-4, 700)])
        r.u.hook_del(hook), r.u.ctl_flush_tb()
    assert seen[0] == seen[reduction(3)] and len(seen[0]) > 3000


# ---- switching, transmitting, memory ----

@pytest.mark.parametrize("first,then", [(0, reduction(3)), (reduction(3), 0), (reduction(1), reduction(3)), (0, WHISTLES), (0x70, 0x20)])
def test_switching_makes_no_click_and_no_gap(first, then):
    r = air(mode=USB, edges=WIDE)
    r.listen(1, first)
    x = np.concatenate([r.listen(0.1), r.listen(0.25, then)])
    levels = [db(x[i:i + 480]) for i in range(0, len(x) - 480, 240)]
    assert min(levels) > min(np.mean(levels[:15]), np.mean(levels[-15:])) - 5
    assert max(levels) < max(np.mean(levels[:15]), np.mean(levels[-15:])) + 4.5
    rough = np.abs(np.diff(x, 3))                                # a click is much steeper than what the filter lets through
    assert rough[4800:].max() < 1.5 * max(rough[:4000].max(), rough[-4000:].max())


def after_transmitting(bits, jolt):
    """The level of the noise before, and from the end of the mute on every 10 ms."""
    r = air(mode=USB, edges=WIDE)
    r.settings[EXTRA] = bits
    r.write(r.FRAME, bytes(r.settings))
    r.passes(80)
    quiet = level(r.log[-300:])
    r.log = []
    r.key(0xFF, True), r.passes(5)
    r.jolt = JOLTS[jolt]
    r.key(0, False), r.passes(60)
    on = max(i for i, row in enumerate(r.log) if row[2]) + 1      # MUTED is 0 from here on
    x = np.concatenate([row[3] for row in r.log[on:]])
    return quiet, np.array([db(x[i:i + 480]) for i in range(0, len(x) - 480, 480)])


@pytest.mark.parametrize("jolt", JOLTS)
def test_after_transmitting_there_is_nothing_that_stock_does_not_play(jolt):
    """Without noise reduction (0) the last of a jolt can be heard for some ms. With it, it is no louder, and the noise is quiet at once."""
    (quiet, plain), (low, ours), (_, both) = (after_transmitting(bits, jolt) for bits in (0, reduction(2), 0x70))
    assert ours.max() < max(plain.max() + 3, low + 4) and both.max() < max(plain.max() + 3, low + 4)
    assert (ours[12:] < low + 4).all() and (ours[12:] > low - 5).all() and quiet - low > 8
    if jolt == "none":                                           # the silence of the mute has not been taken for noise
        assert np.mean(ours[2:9]) < low + 1.8


@pytest.mark.parametrize("junk", ["zeros", "ones", "random", "huge", "not numbers"])
def test_whatever_is_in_ram_at_power_on(junk):
    data = {"zeros": bytes(SIZE), "ones": b"\xff" * SIZE, "random": np.random.default_rng(4).bytes(SIZE),
            "huge": np.full(SIZE // 4, 1e30, "<f4").tobytes(), "not numbers": np.full(SIZE // 4, np.nan, "<f4").tobytes()}[junk]
    r = air(mode=USB, edges=WIDE)
    r.write(STATE, data)
    ours = r.listen(0.8, 0x70, stations=[(1e-4, 700)])
    assert (ours == same()).all()


def same(kept=[]):
    if not kept:
        kept.append(air(mode=USB, edges=WIDE).listen(0.8, 0x70, stations=[(1e-4, 700)]))
    return kept[0]


def test_one_bad_number_does_not_silence_the_radio():
    """Stock's filter behind it would keep it for good."""
    r = air(mode=USB, edges=WIDE)
    r.listen(0.5, reduction(2))
    r.write(STATE + 0x400, np.full(2200, np.nan, "<f4").tobytes())
    x = r.listen(1.5, 0)
    assert db(x[-RATE // 5:]) == pytest.approx(db(air(mode=USB, edges=WIDE).listen(0.3, 0)), abs=1)


def test_its_memory_is_its_own():
    r, who, code = air(mode=USB, edges=WIDE), set(), []
    start = min(r.syms[s] & ~1 for s in ("filtered", "gained", "without_whistles"))
    r.u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, *_: who.add(uc.reg_read(UC_ARM_REG_PC)), begin=STATE, end=STATE + SIZE - 1)
    r.u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, kind, at, *_: code.append(at), begin=0x20018000, end=0x2002FFFF)
    r.u.ctl_flush_tb()
    r.listen(0.5, 0x70, stations=[(1e-4, 700)])
    assert who and all(start - 0x800 < pc < start + 0x2000 or 0x0800FE00 < pc < 0x08010300 for pc in who)     # and stock's interpolator
    del ready[(MAIN, (("edges", WIDE), ("mode", USB)))]


@pytest.mark.parametrize("bits,most", [(0, 200), (reduction(3), 12000), (0x70, 13000)])
def test_no_block_takes_too_long(bits, most):
    """In instructions, on top of the 43,000 or so of a block. There is time for about 80,000 (findings.md)."""
    cost = {}
    for names, sent in ((MAIN, bits), (tuple(n for n in MAIN if n not in ("noise-main", "voice-main")), 0)):
        r, count = air(names, mode=USB, edges=WIDE), [0]
        r.listen(0.6, sent, stations=[(1e-4, 700), (1e-4, 1300), (1e-4, 2100)])
        hook = r.u.hook_add(UC_HOOK_CODE, lambda *_: count.__setitem__(0, count[0] + 1))
        r.u.ctl_flush_tb()
        cost[names] = []
        for _ in range(48):
            count[0] = 0
            r.block()
            cost[names].append(count[0])
        r.u.hook_del(hook), r.u.ctl_flush_tb()
    assert max(np.array(cost[MAIN]) - min(cost[tuple(n for n in MAIN if n not in ("noise-main", "voice-main"))])) < most + 2100


# ---- the head ----

MORE = 0x20005845
NR, NOTCH = 12, 13                                               # as the buttons save them


def bits_of(d):
    """What goes to the main unit."""
    d.h.write(0x20007604, d.h.read(SETTINGS, 0x60))
    d.h.call("before_crc")
    return d.h.read(0x20007604 + EXTRA, 1)[0]


def shows(d, title, text):
    return (d.filter_icon == d.popup(title, text)).all()


@pytest.mark.parametrize("key,mode", [(CMP, USB), (PRE, CW), (CMP, AM)])
def test_hold_switches_and_press_sets_how_much(key, mode):
    d = Desk(**{"on_cmp" if key == CMP else "on_pre": NR}, mode=mode)
    assert bits_of(d) == 0
    d.hold(key)
    assert bits_of(d) == reduction(2) and shows(d, "NR", "MEDIUM") and d.stock == []
    for n, name in ((3, "HIGH"), (1, "LOW"), (2, "MEDIUM"), (3, "HIGH")):
        d.press(key)
        assert bits_of(d) == reduction(n) and shows(d, "NR", name) and d.stock == []
    d.hold(key)
    assert bits_of(d) == 0 and shows(d, "NR", "OFF")
    d.press(key)
    assert len(d.stock) == 1 and bits_of(d) == 0
    d.hold(key)
    assert bits_of(d) == reduction(3)                            # it is remembered
    d.wait(3100)
    d.press(key)
    assert bits_of(d) == reduction(3) and len(d.stock) == 2


def test_the_notch_goes_on_and_off():
    d = Desk(on_cmp=NOTCH, mode=USB)
    d.hold(CMP)
    assert bits_of(d) == WHISTLES and shows(d, "A-NOTCH", "ON")
    d.press(CMP)
    assert d.stock == ["CMP"] and bits_of(d) == WHISTLES
    d.hold(CMP)
    assert bits_of(d) == 0 and shows(d, "A-NOTCH", "OFF")


@pytest.mark.parametrize("mode,noise,notch", [(LSB, "MEDIUM", "ON"), (LSB_DATA, "DATA:OFF", "SSB ONLY"), (USB_DATA, "DATA:OFF", "SSB ONLY"),
                                              (CW, "MEDIUM", "SSB ONLY"), (FM, "MEDIUM", "SSB ONLY")])
def test_where_it_does_nothing_it_says_so(mode, noise, notch):
    d = Desk(on_cmp=NR, on_pre=NOTCH, mode=mode)
    d.hold(CMP)
    assert shows(d, "NR", noise)
    d.hold(PRE)
    assert shows(d, "A-NOTCH", notch)
    assert bits_of(d) == (reduction(2) if noise == "MEDIUM" else 0) | (WHISTLES if notch == "ON" else 0)


def picture(d):
    d.h.spectrum(np.full(160, 3)), d.passes(3)
    return d.h.lcd.copy()


def test_the_sign_says_what_is_at_work():
    d = Desk(mode=USB)
    plain, seen = picture(d), []
    for more, mode in ((b"\x20\0", USB), (b"\0\1", USB), (b"\x20\1", USB), (b"\x20\1", CW), (b"\x20\1", USB_DATA), (b"\0\0", USB)):
        d.h.write(MORE, more), d.h.write(SETTINGS + 9, bytes([mode]))
        seen.append(picture(d))
        other = seen[-1][:12] != plain[:12]
        assert not other[:2].any() and not other[10:].any() and not other[:, :114].any() and not other[:, 129:].any()
    n, notch, both, cw, data, off = (p[2:10, 114:129] > 0 for p in seen)
    assert n.any() and notch.any() and both.any() and (n != notch).any() and n.sum() + notch.sum() < 1.2 * both.sum()
    assert (cw == n).all() and not data.any() and not off.any()
    assert not both[:, 0].all() and (both[1:7, 0] & both[1:7, 14]).all()                     # 2 columns away from the AGC and from the voltage
    assert not plain[2:10, 112:114].any() and not plain[2:10, 129:131].any()


def test_what_a_radio_has_that_never_saved_it_and_what_is_kept():
    d = Desk(on_cmp=NR, mode=USB)
    assert d.h.read(MORE, 2) == b"\0\0" and bits_of(d) == 0
    d.h.write(MORE, b"\xff\xff")                                 # and nothing else is sent, whatever is in there
    assert bits_of(d) & ~0x70 == 0 and bits_of(d) >> 4 & 3 in (1, 2, 3)
    for n in (1, 2, 3):
        d.h.write(MORE, b"\0\0")
        d.hold(CMP)
        for _ in range(3):
            if bits_of(d) != reduction(n):
                d.press(CMP)
        d.hold(CMP)
        off = d.h.read(MORE, 2)
        again = Desk(on_cmp=NR, mode=USB)
        again.h.write(MORE, off)
        assert bits_of(again) == 0
        again.hold(CMP)
        assert bits_of(again) == reduction(n)


def test_from_the_head_to_the_ear():
    """The byte that the head makes, given to the main unit."""
    d = Desk(on_cmp=NR, on_pre=NOTCH, mode=USB)
    d.hold(CMP), d.hold(PRE)
    r = air(mode=USB, edges=WIDE)
    before = r.listen(0.3, 0, stations=[(1e-4, 1000)])
    after = r.listen(1.2, bits_of(d), stations=[(1e-4, 1000)])
    assert tone(after[-RATE // 3:], 1000) < tone(before, 1000) - 40


def test_the_dial_and_the_other_patches_do_not_mind():
    d = Desk(on_cmp=NR, mode=USB)
    d.hold(CMP)
    start = d.freq
    d.turn(3)
    assert d.freq != start and bits_of(d) == reduction(2) and "noise-head" in HEAD
    d.hold(DIAL)
    d.press(CMP)
    assert bits_of(d) == reduction(2) and d.stock == ["CMP"]
