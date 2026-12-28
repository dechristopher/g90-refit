"""SSB with the look-ahead limiter: its core alone with many amplifiers, and the whole emulated radio with a made-up voice."""
import ctypes
import functools
import struct
import subprocess
from pathlib import Path

import numpy as np
import pytest
import test_settle
from emu import SETTINGS, UC_ARM_REG_PC, UC_HOOK_CODE, UC_HOOK_MEM_WRITE
from test_keyer import MAIN, PLAY, Radio as Link
from test_menu import CLOSE, OURS, desk, go, knob, marked
from test_settle import AM, CW, FM, USB, Radio

LSB, U_D = 0, 3
FULL, MOST, STATE, CONTROL = 0.75, 0.971348, 0x2002C700, 0x20002010
OFF = 1 << 26


def voice(seconds, pauses=((1.2, 2.0),), seed=1):
    """I and Q of something like speech: a buzz with formants, syllables, and pauses with a little noise. Largest: 1."""
    n, rng = int(seconds * 48000) // 32 * 32, np.random.default_rng(seed)
    t = np.arange(n) / 48000
    phase = 2 * np.pi * np.cumsum(120 + 25 * np.sin(2 * np.pi * 0.7 * t + seed)) / 48000
    z = np.zeros(n, complex)
    for h in range(3, 23):
        f = 120 * h
        size = 1 / (1 + ((f - 600) / 250) ** 2) + 0.5 / (1 + ((f - 1700) / 300) ** 2) + 0.05
        z += size * np.exp(1j * (h * phase + rng.uniform(0, 6.28)))
    shape = np.clip(0.15 + np.sin(2 * np.pi * 2.3 * t) * (0.7 + 0.3 * np.sin(2 * np.pi * 0.9 * t)), 0, None)
    for a, b in pauses:
        shape[(t > a) & (t < b)] = 0
    shape = np.convolve(shape, np.hanning(960) / np.hanning(960).sum(), "same")
    z = z / np.abs(z).max() * shape + 1e-4 * (rng.normal(size=n) + 1j * rng.normal(size=n))
    return z / np.abs(z).max()


def beside(z, low=3300, high=12000):
    """dB of what is outside the channel, against all."""
    size = 2048
    parts = np.lib.stride_tricks.sliding_window_view(z, size)[::size // 2] * np.blackman(size)
    power, f = (np.abs(np.fft.fft(parts, axis=1)) ** 2).sum(0), np.abs(np.fft.fftfreq(size, 1 / 48000))
    return 10 * np.log10(power[(f > low) & (f < high)].sum() / power.sum())


# ---- the core ----

@pytest.fixture(scope="session")
def core(tmp_path_factory):
    path = tmp_path_factory.mktemp("core") / "limiter.dylib"
    source = Path(__file__).with_name("limiter_loop.c")
    subprocess.run(["clang", "-O2", "-Wall", "-Wextra", "-Werror", "-shared", "-o", path, source], check=True)
    return ctypes.CDLL(str(path))


class Loop:
    """An amplifier: W for full scale while it is weak, and where it ends. The sensor falls and rises with these times."""
    NAMES = "watts small_signal ends_at decay_ms attack_ms push on gain smooth volts d0 d1 d2 power".split()

    def __init__(self, core, **given):
        self.core, self.state = core, ctypes.create_string_buffer(core.size())
        core.fresh(self.state)
        values = dict(watts=20, small_signal=4000, ends_at=30, decay_ms=1, attack_ms=0, push=2.5, on=1, gain=-40) | given
        self.values = np.array([values.get(name, 0) for name in self.NAMES], float)

    def set(self, **given):
        for name, value in given.items():
            self.values[self.NAMES.index(name)] = value

    def send(self, z):
        """(drive, dB of gain for each block, W that are transmitted)"""
        blocks = len(z) // 32
        x = np.stack([z.real, z.imag], 1).astype("<f4").copy("C")
        y, gain = np.zeros_like(x), np.zeros(blocks, "<f4")
        self.core.transmit(self.state, self.values.ctypes, x.ctypes, y.ctypes, gain.ctypes, blocks)
        y = y[:, 0] + 1j * y[:, 1]
        k, end = self.values[1:3]
        power = k * np.abs(y) ** 2
        return y, gain, power / np.sqrt(1 + (power / end) ** 2)

    def air(self, y):
        k, end = self.values[1:3]
        return y * np.sqrt(k) / (1 + (k * np.abs(y) ** 2 / end) ** 2) ** 0.25


SPEECH = voice(5, ((1.2, 2.0), (3.1, 3.9))) * 0.3


@pytest.mark.parametrize("push,room,size", [(2.5, 1, 0.3), (2.5, 8, 0.3), (1, 30, 0.9), (2.5, 100, 0.01), (2.5, 1, 1.4), (2.5, 3, 0)])
def test_the_envelope_never_goes_over(core, push, room, size):
    rng = np.random.default_rng(3)
    z = SPEECH / 0.3 * size
    z[70000:70010] += 5 * size                                   # a knock on the microphone
    z[90000:96400] = size * (rng.normal(size=6400) + 1j * rng.normal(size=6400))
    loop = Loop(core)
    loop.send(np.zeros(32, complex))
    x = np.stack([z.real, z.imag], 1).astype("<f4").copy("C")
    y = np.zeros_like(x)
    core.limit_only(loop.state, x.ctypes, y.ctypes, len(z) // 32, ctypes.c_float(push), ctypes.c_float(room))
    y = y[:, 0] + 1j * y[:, 1]
    assert np.abs(y).max() <= FULL * (1 + 1e-6)
    late = np.concatenate([np.zeros(96), z[:-96]])               # 2 ms
    assert (np.abs(y) <= np.abs(late) * room * (1 + 1e-5) + 1e-9).all()
    loud = np.abs(late) > 1e-3 * size if size else np.zeros(len(z), bool)
    ratio = y[loud] / late[loud]
    assert np.abs(ratio.imag).max(initial=0) < 1e-4 * room       # only a gain, and no other phase


def limited(core, z, push=2.5, room=100, loop=None):
    if loop is None:
        loop = Loop(core)
        loop.send(np.zeros(32, complex))
    x = np.stack([z.real, z.imag], 1).astype("<f4").copy("C")
    y = np.zeros_like(x)
    core.limit_only(loop.state, x.ctypes, y.ctypes, len(z) // 32, ctypes.c_float(push), ctypes.c_float(room))
    return y[:, 0] + 1j * y[:, 1]


def noisy(z, below, seed=5):
    """With noise of 3 kHz from a room with a fan, this many dB below the peaks of the speech."""
    rng = np.random.default_rng(seed)
    n = np.fft.fft(rng.normal(size=len(z)) + 1j * rng.normal(size=len(z)))
    n[np.abs(np.fft.fftfreq(len(z), 1 / 48000) - 1500) > 1300] = 0
    n = np.fft.ifft(n)
    return z + n * 0.3 * 10 ** (-below / 20) / np.percentile(np.abs(n), 99)


@pytest.mark.parametrize("below", [40, 30, 24, 18, 14])
def test_a_long_pause_does_not_bring_up_the_noise(core, below):
    z = noisy(np.concatenate([SPEECH[:48000], np.zeros(6 * 48000), SPEECH[96000:144000]]), below)
    y = limited(core, z)
    gain = [np.sqrt(np.mean(np.abs(y[a + 96:a + 24096]) ** 2) / np.mean(np.abs(z[a:a + 24000]) ** 2)) for a in (62400, 180000, 300000)]
    assert gain[0] > 2 and max(gain[1:]) / gain[0] < 1.1


@pytest.mark.parametrize("knock,seconds", [(3, 4), (10, 7), (100, 18)])
def test_a_knock_on_the_microphone_is_forgotten(core, knock, seconds):
    z = noisy(np.concatenate([SPEECH[:48000]] + [SPEECH[96000:144000]] * (seconds + 2)), 35)
    z[60000:60480] *= knock
    y = np.abs(limited(core, z))
    assert np.percentile(y[:48000], 99) > 0.6 and np.percentile(y[-96000:], 99) > 0.93 * np.percentile(y[:48000], 99)


def test_a_quieter_voice_and_a_quieter_computer_come_up_again(core):
    t = np.arange(12 * 48000) / 48000
    for z, push, size in ((noisy(np.concatenate([SPEECH[:48000]] + [SPEECH[96000:144000]] * 11), 35), 2.5, 0.2),
                          (0.3 * np.exp(2j * np.pi * 1500 * t), 1, 0.3), (0.3 * np.exp(2j * np.pi * 1500 * t), 1, 0.03)):
        z[144000:149600] = 0                                     # over to the other station, and back
        z[149600:] *= size
        y = np.abs(limited(core, z, push))
        assert np.percentile(y[-96000:], 99) > 0.9 * np.percentile(y[:144000], 99)


def test_what_is_small_enough_goes_through_unchanged(core):
    loop, z = Loop(core), SPEECH / 0.3 * 0.7
    loop.send(np.zeros(32, complex))
    x = np.stack([z.real, z.imag], 1).astype("<f4").copy("C")
    y = np.zeros_like(x)
    core.limit_only(loop.state, x.ctypes, y.ctypes, len(z) // 32, ctypes.c_float(10), ctypes.c_float(1))
    assert np.abs(y[96 + 3200:] - x[3200:-96]).max() < 1e-6


AMPLIFIERS = [dict(small_signal=k, ends_at=end, decay_ms=decay, attack_ms=attack, watts=watts)
              for k, end, decay, attack, watts in ((1500, 30, 1, 0, 20), (4000, 30, 1, 0, 20), (4000, 60, 0.3, 0, 20), (10000, 40, 5, 0, 20),
                                                   (4000, 30, 20, 0, 20), (4000, 40, 5, 0.5, 20), (4000, 30, 1, 0, 10), (4000, 30, 1, 0, 5),
                                                   (4000, 30, 5, 0, 1), (1000, 25, 1, 0, 10))]


@pytest.mark.parametrize("amplifier", AMPLIFIERS, ids=lambda a: "-".join(str(v) for v in a.values()))
def test_the_power_is_right_and_the_gain_keeps_still(core, amplifier):
    ours, stock = Loop(core, **amplifier), Loop(core, **amplifier, on=0)
    (y, gain, power), (y0, gain0, power0) = ours.send(SPEECH), stock.send(SPEECH)
    watts, late = amplifier["watts"], slice(48000 // 32, None)
    top = lambda p: np.percentile(p[48000:], 99.8)
    most = 1.3 * watts + 0.7 if not amplifier["attack_ms"] else 0.85 * top(power0)            # such a sensor shows too little, also to stock
    assert 0.75 * watts < top(power) < most
    assert np.ptp(gain[late]) < 2.5 and gain0[late].max() > -0.5                               # stock is at its maximum in every pause
    pause = gain[int(1.3 * 1500):int(2 * 1500)]
    assert np.ptp(pause) == 0
    assert np.mean(power[48000:]) > 0.7 * np.mean(power0[48000:])                              # not much less loud
    louder = 10 * np.log10(np.mean(power[48000:]) / np.mean(power0[48000:]))                   # stock is weak after a slow sensor
    assert beside(ours.air(y)[48000:]) < beside(stock.air(y0)[48000:]) + max(louder, 0.3)
    assert (np.abs(y) <= np.concatenate([np.zeros(96), np.abs(SPEECH[:-96])]) * MOST * 1.5).all()


def test_the_signal_is_narrower(core):
    for amplifier, better in ((dict(watts=20), 2.5), (dict(watts=5), 3), (dict(watts=20, small_signal=10000), 3)):
        ours, stock = Loop(core, **amplifier), Loop(core, **amplifier, on=0)
        assert beside(ours.air(ours.send(SPEECH)[0])[48000:]) < beside(stock.air(stock.send(SPEECH)[0])[48000:]) - better


@pytest.mark.parametrize("end", [10, 14, 18])
def test_a_weak_amplifier_is_not_driven_on_and_on(core, end):
    """20 W are set, and it does not have them."""
    ours, stock = Loop(core, ends_at=end), Loop(core, ends_at=end, on=0)
    drive = lambda loop: 4000 * np.abs(loop.send(SPEECH)[0][96000:]) ** 2
    a, b = drive(ours), drive(stock)
    assert a.max() < 3 * end and b.max() > 4 * end


def test_a_new_power_starts_near_the_right_gain(core):
    loop = Loop(core)
    known = loop.send(SPEECH)[1][-1]
    for watts in (5, 20, 10):
        loop.set(watts=watts, gain=-40)                          # what stock does
        gain = loop.send(SPEECH[:24000])[1]
        assert abs(gain[0] - (known + 10 * np.log10((watts + 0.5) / 20.5))) < 3
    fresh = Loop(core)
    assert fresh.send(SPEECH[:24000])[1][0] == -40


def test_from_nothing_it_is_there_after_a_word_or_two(core):
    gain = Loop(core).send(SPEECH)[1]
    assert gain[0] == -40 and abs(gain[750] - gain[-1]) < 3


def test_two_tones_from_a_computer_stay_two_tones(core):
    """push is 1 in the digital modes: the leveller alone keeps such a signal below the limiter, and stands still
    from beat to beat."""
    t = np.arange(4 * 48000) / 48000
    z = 0.2 * (np.exp(2j * np.pi * 1400 * t) + np.exp(2j * np.pi * 1431.25 * t))              # as steep as PSK31
    y = Loop(core, push=1, ends_at=1e6).send(z)[0][96000:]
    power = np.abs(np.fft.fft(y * np.blackman(len(y)))) ** 2
    f = np.fft.fftfreq(len(y), 1 / 48000)
    near = np.min([np.abs(f - 1400), np.abs(f - 1431.25)], axis=0) < 5
    assert 10 * np.log10(power[~near].sum() / power.sum()) < -60


# ---- the whole radio ----

class Sender(Radio):
    """The microphone hears self.mic while it transmits. The amplifier gives small_signal W for full scale, and ends."""
    sent, small_signal, ends_at, volts, position, reflected, supply = None, 4000, 30, 0, 0, 0, 3700

    def block(self):
        n = np.arange(self.at, self.at + 32)
        self.at += 32
        mic = np.zeros(32)
        if self.sent is not None and self.transmitting:
            mic[:] = self.mic[self.position:self.position + 32]
            self.position += 32
        for buffer, z in ((self.BUFFERS[3], self.antenna(n)), (self.BUFFERS[1], mic + 1j * mic)):
            x = np.clip(np.stack([z.real, z.imag], 1).ravel() * 2**31, -2**31, 2**31 - 1).astype(np.int64) & 0xFFFFFFFF
            self.write(buffer, (x >> 16 | (x & 0xFFFF) << 16).astype("<u4").tobytes())
        self.write(0x20001EA8, struct.pack("<4I", *self.BUFFERS))
        count = self.steps(self.volts)
        self.write(0x200016A2, struct.pack("<3H", count, int(count * self.reflected), self.supply))
        if self.reflected:                                       # what its 1 ms timer finds out
            self.write(0x2000D694, struct.pack("<f", (1 + self.reflected) / (1 - self.reflected)))
        self.interrupt(0x0800880C)
        raw = np.frombuffer(self.read(self.BUFFERS[2], 256), "<u4")
        iq = (raw >> 16 | raw << 16).astype("<u4").view("<i4").reshape(-1, 2) / 2**31
        z = (iq - self.zero) @ (1, 1j) if self.sent is not None and self.transmitting else np.zeros(32)
        if self.sent is not None:
            self.sent.append((z, struct.unpack("<f", self.read(CONTROL + 0x1C, 4))[0], self.transmitting))
        for p in self.small_signal * np.abs(z) ** 2:
            p /= np.sqrt(1 + (p / self.ends_at) ** 2)
            self.volts = max(self.sensor_shows(p), self.volts * np.exp(-1 / 48))

    def sensor_shows(self, watts):
        """In V, as stock thinks that it does."""
        return (np.sqrt(12.25 + 28 * watts) - 3.5) / 14

    def steps(self, volts):
        return int(min(4095, volts / 8.05664e-4))

    def talk(self, mic, before=None, after=0.0):
        """Press the microphone key, say this, and let go. (what is sent, dB of gain for each block)"""
        self.mic, self.position, self.sent = np.concatenate([mic, np.zeros(9600) + after]), 0, []
        flags, = struct.unpack_from("<I", self.settings, 0x24)
        struct.pack_into("<I", self.settings, 0x24, flags | 0x80)
        while self.position < len(mic):
            self.passes(1)
            if before:
                before(self)
        struct.pack_into("<I", self.settings, 0x24, flags)
        self.passes(3)
        z, gain, on = zip(*[s for s in self.sent if s[2]])
        return np.concatenate(z), np.array(gain)


def sender(names=MAIN, mode=USB, off=0, watts=20):
    r = Sender.__new__(Sender)
    r.zero = (0, 0)
    keep, test_settle.MAIN = test_settle.MAIN, names
    try:
        Radio.__init__(r, mode=mode)
    finally:
        test_settle.MAIN = keep
    struct.pack_into("<I", r.settings, 4, 14_225_000)
    struct.pack_into("<I", r.settings, 0x24, struct.unpack_from("<I", r.settings, 0x24)[0] | 1 << 17)
    struct.pack_into("<I", r.settings, 0x58, off)
    r.settings[0x2C] = watts
    r.ready()
    raw = np.frombuffer(r.read(r.BUFFERS[2], 256), "<u4")
    r.zero = ((raw >> 16 | raw << 16).astype("<u4").view("<i4").reshape(-1, 2) / 2**31)[0]
    return r


WORDS = voice(2.2, ((0.9, 1.5),)).real * 0.6


@functools.cache
def spoken(names, mode, off):
    return sender(names, mode, off).talk(WORDS)


@pytest.mark.parametrize("mode", [LSB, USB, U_D])
def test_off_is_stock_to_the_bit(mode):
    a, b = spoken(MAIN, mode, OFF), spoken(("main",), mode, 0)
    assert np.abs(a[0]).max() > 0.01 and len(a[0]) == len(b[0]) and (a[0] == b[0]).all() and (a[1] == b[1]).all()


@pytest.mark.parametrize("mode", [LSB, USB, U_D])
def test_the_radio_does_what_the_core_does(mode):
    (ours, gain), (stock, gain0) = spoken(MAIN, mode, 0), spoken(("main",), mode, 0)
    power = lambda z: 4000 * np.abs(z) ** 2
    late = slice(int(0.7 * 1500), None)
    assert power(ours).max() < 34 and power(stock).max() > 55    # 27 are needed for the 20 W that are set
    assert np.ptp(gain[late]) < 2.5 and np.ptp(gain0[late]) > 5
    assert beside(ours[24000:], 6000, 12000) < beside(stock[24000:], 6000, 12000) - 6


def test_in_cw_the_setting_makes_no_difference():
    """Its power control is in test_carrier.py."""
    def sent(off):
        r = sender(mode=CW, off=off)
        r.mic, r.sent = np.zeros(1 << 18), []
        for _ in range(5):
            r.paddle = 0xFF
            r.passes(12)
            r.paddle = 0
            r.passes(6)
        z, gain, _ = zip(*r.sent)
        return np.concatenate(z), np.array(gain)
    (a, gain), (b, gain0) = sent(0), sent(OFF)
    assert np.abs(b).max() > 0.05 and (a == b).all() and (gain == gain0).all()


@pytest.mark.parametrize("mode,close", [(FM, -45), (AM, -32)])
def test_the_other_modes_keep_stocks_control(mode, close):
    """Only the steps of the gain from block to block are slopes now. AM has the largest, while its power comes up."""
    (a, gain), (b, gain0), (c, gain1) = (sender(names, mode, off).talk(WORDS[:24000]) for names, off in ((MAIN, 0), (MAIN, OFF), (("main",), 0)))
    assert len(a) == len(b) and np.abs(b).max() > 0.05 and np.abs(gain - gain0).max() < 0.02
    assert 0 < np.abs(a - b).max() < 10 ** (close / 20) * np.abs(b).max()
    assert (c == b).all() and (gain0 == gain1).all()


@pytest.mark.parametrize("fault", ["match", "supply"])
def test_the_protection_is_as_quick_as_stocks(fault):
    def drive(names):
        r = sender(names)
        def later(r):
            if r.position > 0.4 * 48000:
                r.reflected, r.supply = (0.77, 3700) if fault == "match" else (0, 3000)
        steady = np.tile(WORDS[4800:9600], 8)
        z, gain = r.talk(steady, later)
        at = next(i for i in range(len(gain)) if i * 32 > 0.4 * 48000)
        return [4000 * np.abs(z[32 * (at + a):32 * (at + b)]).max() ** 2 for a, b in ((-150, 0), (15, 75), (75, 300), (300, 550))]
    ours, stock = drive(MAIN), drive(("main",))
    assert ours[0] > 15 and ours[1] < max(1.1 * stock[1], 8) and ours[2] < 6 and ours[3] < 5.5 and stock[3] > 10


def test_nothing_is_left_from_the_last_transmission():
    r, tone = sender(), 0.6 * np.sin(2 * np.pi * 1000 * np.arange(19200) / 48000)
    z, _ = r.talk(tone[:9600], after=tone[9600:])                # let go in the middle of a sound
    line = struct.unpack("<192f", r.read(STATE + 24, 768))
    assert np.abs(z[-320:]).max() > 0.01 and np.abs(line).max() > 0.3
    z, _ = r.talk(np.zeros(9600))
    assert np.abs(z[:96]).max() < 1e-6                           # and then comes what stock's own filters have left, as in stock


@pytest.mark.parametrize("mode", [CW, AM])
def test_another_mode_after_ssb_gets_its_power(mode):
    def sent(first):
        r = sender()
        if first:
            r.talk(WORDS[:9600])
        r.settings[9] = mode
        r.passes(20)
        if mode == AM:
            return r.talk(WORDS[:24000])[1]
        r.mic, r.sent, r.paddle = np.zeros(1 << 18), [], 0xFF
        r.passes(60)
        r.paddle = 0
        return np.array([gain for _, gain, on in r.sent if on])
    a, b = sent(True), sent(False)
    n = min(len(a), len(b))
    assert n > 400 and b[0] < -39 and b[n - 1] > -30 and np.abs(a[:n] - b[:n]).max() < 0.3


def test_two_tones_from_a_computer_through_the_whole_radio():
    t = np.arange(48000 * 6 // 5) / 48000
    tones = 0.4 * (np.sin(2 * np.pi * 1400 * t) + np.sin(2 * np.pi * 1431.25 * t))
    def others(mode):
        z = sender(mode=mode).talk(tones)[0][-28672:-4096]
        power, f = np.abs(np.fft.fft(z * np.blackman(len(z)))) ** 2, np.fft.fftfreq(len(z), 1 / 48000)
        return 10 * np.log10(power[(np.abs(f) < 1385) | (np.abs(f) > 1447)].sum() / power.sum())
    assert others(U_D) < -45 and others(USB) > -40               # speech may be squeezed, and this may not


def test_a_weak_microphone_gets_no_more_than_stocks_highest_gain():
    """But for a moment while the gain is found: it goes up by up to 3 dB while 2 ms of the speech are on their way."""
    def sent(names):
        r = sender(names)
        r.small_signal = 300
        return np.abs(r.talk(WORDS[:28800] * 0.05)[0])
    ours, stock = sent(MAIN), sent(("main",))
    assert 0.9 * stock.max() < ours[9600:].max() < 1.02 * stock.max() and ours.max() < 1.42 * stock.max()


def test_it_is_known_from_one_transmission_to_the_next():
    r = sender()
    _, gain = r.talk(WORDS)
    _, again = r.talk(WORDS[:9600])
    assert abs(again[0] - gain[-1]) < 0.5
    r.settings[0x2C] = 5
    r.passes(3)
    assert struct.unpack("<f", r.read(CONTROL + 0x24, 4)) == (-40,)                           # stock forgets it with every new power
    _, less = r.talk(WORDS[:9600])
    assert abs(less[0] - (gain[-1] + 10 * np.log10(5.5 / 20.5))) < 3


def test_a_change_waits_for_the_next_transmission():
    r, off = sender(), lambda: r.word(STATE + 8)
    seen = []
    def switch(r):
        struct.pack_into("<I", r.settings, 0x58, OFF)
        seen.append(off())
    r.talk(WORDS[:14400], switch)
    assert set(seen) == {0}
    r.talk(WORDS[:4800], lambda r: seen.append(off()))
    assert seen[-1] == 1
    for word in (1 << 29, 1 << 29 | 3 << 24, 30 << 24, 31 << 24):                              # a message, the editor: the bit is something else
        struct.pack_into("<I", r.settings, 0x58, word), r.talk(WORDS[:4800])
        assert off() == 1
    struct.pack_into("<I", r.settings, 0x58, 1 << 24), r.talk(WORDS[:4800])                    # with a sound of the sidetone
    assert off() == 0
    for bit in (OFF, 0):
        struct.pack_into("<I", r.settings, 0x58, 1 << 27 | 1 << 24 | 750 << 10 | bit), r.talk(WORDS[:4800])       # and with a wide notch
        assert off() == (bit > 0)


def test_what_was_in_the_memory_does_not_matter():
    r = sender()
    r.write(STATE, b"\xff" * 0x600)
    a = r.talk(WORDS[:14400])[0]
    b = sender().talk(WORDS[:14400])[0]
    assert np.abs(b).max() > 0.005 and (a == b).all()


def test_the_time_that_it_takes_and_who_writes_its_memory(core):
    r, count, who, seen = sender(), [0, 0, 0], set(), []
    size = core.size()
    r.u.hook_add(UC_HOOK_CODE, lambda *_: count.__setitem__(0, count[0] + 1), begin=0x08004000, end=0x080FFFFF)
    r.u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, *_: who.add(uc.reg_read(UC_ARM_REG_PC)), begin=STATE, end=STATE + size - 1)
    whole = r.block
    def block():
        count[0] = 0
        whole()
        seen.append((count[0], r.transmitting))
    r.block = block
    r.talk(WORDS[:9600])
    count[1:] = sorted((n for n, on in seen if on), reverse=True)[:2]
    assert 15000 < count[1] < 50000                              # the first block. Stock's receiver takes 40,000, and there are 112,000 cycles
    assert 15000 < count[2] < 38000                              # and all others
    assert who and all(pc >= 0x0802E000 for pc in who)           # only patches: stock ends before


# ---- the head ----

def test_the_menu_line():
    d = desk()
    shown = [marked(p) for p in d.system(go("Clean TX"), knob(-1), knob(-1), knob(1), 0x101, CLOSE)]
    assert shown == [("Clean TX", v) for v in ("On", "Off", "Off", "On", "Off")]
    assert d.h.read(OURS + 1, 1) == b"\x40"


def test_battery_sidetone_and_this_share_a_byte():
    d = desk()
    d.system(go("Clean TX"), knob(-1), CLOSE)
    d.system(go("Battery"), knob(-1), CLOSE)
    d.system(go("Sidetone"), knob(1), CLOSE)
    assert d.h.read(OURS + 1, 1)[0] == 0x40 | 1 << 4 | 3
    d.system(go("Clean TX"), knob(1), CLOSE)
    assert d.h.read(OURS + 1, 1)[0] == 1 << 4 | 3


@pytest.mark.parametrize("byte,word", [(0, 0), (0x40, 4), (0x51, 5), (0x62, 6), (0xBF, 0)])
def test_from_the_head_to_the_main_unit(byte, word):
    link = Link({})
    link.head.write(SETTINGS + 0x5D, bytes([byte]))
    link.run(200)
    assert link.main.word(0x2000D968 + 0x58) >> 24 == word
    link.head.write(PLAY + 4, b"\1")                             # the editor
    link.run(200)
    assert link.main.word(0x2000D968 + 0x58) >> 24 == 30
