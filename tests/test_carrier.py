"""The power of the first dits in CW: main loop, timer and audio interrupt of the main unit, with an amplifier and its power sensor."""
import struct

import numpy as np
import pytest
from test_keyer import MAIN
from test_limiter import CONTROL, Sender, sender
from test_settle import AM, CW, USB

BLOCKS, FOUND = 90, 0x2002DC80                                   # of 0.67 ms in a dit at 20 WPM; the memory of carrier.h
BANDS = 1_840_000, 3_530_000, 5_352_000, 7_030_000, 10_110_000, 14_030_000, 18_080_000, 21_030_000, 24_900_000, 28_030_000


class Keyed(Sender):
    """late: blocks until the sensor shows what the amplifier does. slow: how much of the way up it does not get in a block."""
    late, slow, before = 0, 0, 0

    def block(self):
        if not hasattr(self, "sensor"):
            self.sensor = []
        super().block()
        if self.slow and self.volts > self.before:
            self.volts += (self.before - self.volts) * self.slow
        self.before = self.volts
        if self.late:                                            # what it shows now belongs to an older block
            self.sensor.append(self.volts)
            self.volts = self.sensor.pop(0) if len(self.sensor) > self.late else 0

    def tune_to(self, hz, small_signal=None):
        struct.pack_into("<I", self.settings, 4, hz)
        self.small_signal = small_signal or self.small_signal
        self.passes(5)

    def key(self, dits=1, down=6, up=6):
        """The power in W at the end of each block from the first dit on."""
        self.mic, self.position, self.sent = np.zeros(1 << 18), 0, []
        for _ in range(dits):
            self.paddle = 0xFF
            self.passes(down)
            self.paddle = 0
            self.passes(up)
        z, self.gains, on = (np.array(x) for x in zip(*self.sent))
        first = np.flatnonzero(np.abs(z).max(1) > 0)[0]          # the relay of the antenna comes before it
        self.gains = self.gains[first:]
        p = self.small_signal * np.abs(z[first:]).max(1) ** 2
        return p / np.sqrt(1 + (p / self.ends_at) ** 2)


def radio(names=MAIN, mode=CW, watts=20, small_signal=4000, ends_at=30, late=0):
    r = sender(names, mode, 0, watts)
    r.__class__ = Keyed
    r.small_signal, r.ends_at, r.late = small_signal, ends_at, late
    return r


AMPLIFIERS = pytest.mark.parametrize("small_signal,ends_at", [(4000, 30), (300, 30), (12000, 60), (700, 24)])


@AMPLIFIERS
def test_the_first_dit_after_power_on(small_signal, ends_at):
    p = radio(small_signal=small_signal, ends_at=ends_at).key(3)
    assert p[54:82].min() > 17                                   # 36 ms after its start
    assert p.max() < 22
    assert p[2 * BLOCKS + 15:3 * BLOCKS - 10].min() > 19


@AMPLIFIERS
def test_stock_needs_eight(small_signal, ends_at):
    p = radio(("main",), small_signal=small_signal, ends_at=ends_at).key(3)
    assert p[:80].max() < 6 and p[180:260].max() < 13


def reset(r, how):
    if how == "mode":
        r.settings[9] = USB
        r.passes(5)
        r.settings[9] = CW
    else:
        r.settings[0x2C] = 5
        r.passes(5)
        r.settings[0x2C] = 20
    r.passes(5)
    assert struct.unpack("<f", r.read(CONTROL + 0x24, 4)) == (-40,)


@AMPLIFIERS
@pytest.mark.parametrize("how", ["mode", "power"])
def test_after_that_it_is_known(how, small_signal, ends_at):
    r = radio(small_signal=small_signal, ends_at=ends_at)
    r.key(8)
    reset(r, how)
    p = r.key(2)
    assert p[12:18].min() > 13.5 and p[27:82].min() > 17.5 and p.max() < 22                           # 8 ms, 18 ms


@pytest.mark.parametrize("small_signal,ends_at", [(4000, 30), (1500, 16), (300, 12)])
@pytest.mark.parametrize("watts", [1, 5, 10])
def test_less_power_never_starts_with_too_much(watts, small_signal, ends_at):
    r = radio(small_signal=small_signal, ends_at=ends_at)
    r.key(8)
    r.settings[0x2C] = watts
    r.passes(5)
    p = r.key(2)
    assert p.max() < 1.12 * (watts + 0.5) and p[30:82].min() > 0.85 * watts


def test_every_band_has_its_own():
    r = radio()
    amplifier = dict(zip(BANDS, (9000, 7000, 6000, 5000, 4000, 3000, 2200, 1600, 1100, 700)))
    for hz, gain in amplifier.items():
        r.tune_to(hz, gain)
        r.key(3)
    for hz in (BANDS[0], BANDS[9], BANDS[5], BANDS[3], BANDS[8], BANDS[1]):
        r.tune_to(hz + 5000, amplifier[hz])
        p = r.key(1)
        assert p.max() < 22 and p[12:18].min() > 13.5 and p[27:82].min() > 17.5


@pytest.mark.parametrize("small_signal", [700, 15000])
def test_a_new_band_is_never_worse_than_stock(small_signal):
    """Stock goes on with the gain of the last band."""
    def new(names):
        r = radio(names, small_signal=3000)
        r.key(14)
        r.tune_to(BANDS[8], small_signal)
        return r.key(2)
    ours, stock = new(MAIN), new(("main",))
    assert ours.max() < max(stock.max() * 1.05, 21.5)
    assert ours[36:80].min() > 17 and ours[36:80].min() > stock[36:80].min() - 1


def test_with_split_it_is_the_band_of_the_other_vfo():
    r = radio()
    r.tune_to(BANDS[3], 9000), r.key(4)
    r.tune_to(BANDS[5], 900), r.key(4)
    struct.pack_into("<I", r.settings, 0x14, BANDS[3]), struct.pack_into("<I", r.settings, 0x18, struct.unpack_from("<I", r.settings, 8)[0])
    struct.pack_into("<I", r.settings, 0x24, struct.unpack_from("<I", r.settings, 0x24)[0] | 2)
    r.small_signal = 9000                                        # receives on 20 m and sends on 40 m
    r.passes(5)
    p = r.key(1)
    assert p.max() < 22 and p[12:18].min() > 13.5 and p[27:82].min() > 17.5


@pytest.mark.parametrize("late", [1, 2, 4, 6])
def test_a_slow_sensor_does_not_make_it_too_much(late):
    r = radio(late=late)
    p = r.key(4)
    assert p.max() < 24 and p[60:82].min() > 14
    reset(r, "mode")
    assert r.key(2).max() < 24


@pytest.mark.parametrize("slow", [0.6, 0.75, 0.85])
def test_nor_does_one_that_rises_slowly(slow):
    r = radio()
    r.slow = slow
    p = r.key(4)
    assert p.max() < 24 and p[60:82].min() > 14
    reset(r, "mode")
    assert r.key(2).max() < 23


@pytest.mark.parametrize("reflected", [0.5, 0.77])
@pytest.mark.parametrize("new_mode", [False, True])
def test_a_bad_match_gets_no_more_than_from_stock(reflected, new_mode):
    """The gain is known from a good antenna, and then that is gone."""
    def bad(names):
        r = radio(names)
        r.key(14)
        r.reflected = reflected
        if new_mode and names == MAIN:                           # stock starts from nothing then
            reset(r, "mode")
        return r.key(4)
    ours, stock = bad(MAIN), bad(("main",))
    assert ours.max() < stock.max() * 1.05 and ours[40:].max() < stock[60:].max() * 1.12


@pytest.mark.parametrize("new_mode", [False, True])
def test_a_low_supply_gets_no_more_than_from_stock(new_mode):
    def low(names):
        r = radio(names)
        r.key(14)
        r.supply = 3000
        if new_mode and names == MAIN:
            reset(r, "mode")
        return r.key(4)
    ours, stock = low(MAIN), low(("main",))
    assert ours.max() < stock.max() * 1.05 and ours[22 if new_mode else 40:].max() < stock[60:].max() * 1.12


def test_after_some_dits_it_is_stocks_control_again():
    def end(names):
        r = radio(names)
        r.key(20)
        return r.key(4), r.gains
    (ours, gain), (stock, gain0) = end(MAIN), end(("main",))
    assert np.abs(np.median(gain) - np.median(gain0)) < 0.2 and np.ptp(gain[20:]) < 0.5 and abs(ours.max() - stock.max()) < 0.4


def test_an_amplifier_at_its_end_is_not_driven_further_than_by_stock():
    """20 W are set, and it has 12. Stock goes on up to 0 dB while the key is down. That is not where the next start is."""
    r = radio(small_signal=1500, ends_at=12)
    starts = []
    for _ in range(4):
        r.key(8)
        starts.append(r.gains[40])
        assert r.gains[-1] > -2
        reset(r, "mode")
    assert max(starts) < -10 and np.ptp(starts[1:]) < 0.1        # it would do with -15


def test_a_new_power_while_the_key_is_down():
    r = radio()
    r.key(8)
    def press(watts):
        r.settings[0x2C] = watts
        r.sent = []
        r.passes(10)
        z, _, on = (np.array(x) for x in zip(*r.sent))
        p = 4000 * np.abs(z).max(1) ** 2
        return p / np.sqrt(1 + (p / 30) ** 2)
    r.mic, r.position, r.paddle = np.zeros(1 << 18), 0, 0xFF
    r.passes(5)
    p = press(10)
    assert p[-1] == pytest.approx(10.5, rel=0.08) and p[40:].min() > 9 and p[60:].max() < 11.5
    p = press(20)
    assert p[-1] == pytest.approx(20.5, rel=0.08) and p[40:].min() > 17


def test_what_was_in_the_memory_does_not_matter():
    a = radio().key(2)
    r = radio()
    for rest in (b"\xff", b"\x42"):                              # not a number, and 48.6
        r.write(FOUND, rest * 0x200)
        assert (r.key(2) == a).all()
        reset(r, "mode")


def test_tune_up_and_the_other_modes_do_not_use_it():
    """TUNE sends its carrier in AM."""
    r = radio(mode=AM)
    r.write(FOUND, b"\xaa" * 0x200)
    r.talk(np.zeros(9600))
    assert r.read(FOUND, 0x100) == b"\xaa" * 0x100               # behind it is what belongs to the power below 1 W, for all modes


def test_the_first_dit_is_as_narrow_as_the_others():
    def beside(z):
        one = np.concatenate(list(z) + [np.zeros(1 << 15)])
        power, hz = np.abs(np.fft.fft(one)) ** 2, np.abs(np.fft.fftfreq(len(one), 1 / 48000))
        return 10 * np.log10(power[(hz > 1000) & (hz < 5000)].sum() / power.sum())
    r = radio()
    r.key(8)
    reset(r, "mode")
    r.key(8)
    z = np.array([s[0] for s in r.sent])
    sent = np.flatnonzero(np.abs(z).max(1) > 1e-6)
    starts = [sent[0], *(b for a, b in zip(sent, sent[1:]) if b > a + 5)]
    assert len(starts) == 8
    first, *others = (beside(z[at - 2:at + 115]) for at in starts)
    assert max(others) < -90 and first < -70                     # stock has -58
