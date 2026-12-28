"""The SWR on the screen: what the sensors show with a real mismatch, and what the radio makes of it."""
import struct

import numpy as np
import pytest
from unicorn.arm_const import UC_ARM_REG_S0
from antenna import Tuner
from emu import Machine
from test_keyer import MAIN

CONVERTER, STOCKS, FRAME, METER, SETTINGS = 0x200016A0, 0x2000D694, 0x2000D7F0, 0x2000EFF0, 0x2000D968


class Meter:
    def __init__(self, *patches, noise=0.7):
        self.m, self.noise, self.random = Machine(*(patches or MAIN)), noise, np.random.default_rng(1)
        self.m.returns(0, 0x08012504, 0x08011C14, 0x08011C2C, 0x08007020, 0x0800709C)            # pins, sums, the link
        self.m.write(STOCKS, struct.pack("<f", 1))

    def send(self, watts, swr, ms=200):
        """The converter while it transmits, with the diodes as they were measured."""
        m = (swr - 1) / (swr + 1)
        forward = 0.8 * (watts / 5) ** 0.5                       # V on the line: 0.62 V from the sensor at 5 W, as in the logs
        volts = [Tuner.SOFT * np.logaddexp(0, (v - Tuner.KNEE) / Tuner.SOFT) for v in (forward, Tuner.GAIN * m * forward)] if watts else (0, 0)
        for _ in range(ms):
            steps = [min(4095, max(0, round(v * 1241 + 3.5 + n))) for v, n in zip(volts, self.random.normal(0, self.noise, 2))]
            self.m.write(CONVERTER, struct.pack("<3H", 1800, *steps)), self.m.call(0x0800E31C)
        return self

    @property
    def shown(self):
        """What the head gets, as it turns it into a number."""
        self.m.write(0x2000D74C, 0), self.m.call(0x0800E65C)
        return 1 + self.m.read(FRAME + 2, 1)[0] / 14.66

    @property
    def stocks(self):
        return struct.unpack("<f", self.m.read(STOCKS, 4))[0]


@pytest.mark.parametrize("watts,blind", ((1, 2), (5, 1.45), (10, 1.35), (20, 1.25)))
def test_the_swr_is_right(watts, blind):
    """From where the sensor begins to see something."""
    meter = Meter()
    for swr in (1.5, 1.7, 2, 2.5, 3, 4):
        shown = meter.send(watts, swr).shown
        assert swr < blind + 0.1 or abs(shown - min(swr, 4)) < 0.07 * swr, (watts, swr, shown)
    for swr in (1, 1.1):
        assert meter.send(watts, swr).shown < 1.15


def test_stock_shows_much_less():
    stock, ours = Meter("main"), Meter()
    for swr, most in ((1.5, 1.1), (2, 1.45), (3, 2.3)):
        assert stock.send(5, swr).shown < most and abs(ours.send(5, swr).shown - swr) < 0.12


def test_the_protection_still_has_stocks_number():
    stock, ours = Meter("main"), Meter()
    for watts, swr in ((5, 1), (5, 2), (20, 1.4), (20, 3), (0, 1), (10, 6)):
        assert ours.send(watts, swr, 30).stocks == stock.send(watts, swr, 30).stocks
    for at, size in ((0x2000D690, 0x44),):
        assert ours.m.read(at, size) == stock.m.read(at, size)


def test_it_stays_between_the_elements_and_goes_after_half_a_second():
    meter = Meter()
    for _ in range(12):
        meter.send(5, 2, 50), meter.send(0, 1, 50)
    assert abs(meter.shown - 2) < 0.2
    meter.send(0, 1, 400)
    assert abs(meter.shown - 2) < 0.2
    assert meter.send(0, 1, 120).shown == 1


@pytest.mark.parametrize("junk", (b"\xff" * 16, b"\x5a" * 16, bytes(16), struct.pack("<2f2I", 1.7, -3, 7, 2000), struct.pack("<2f2I", 3, 1e20, 0, 0),
                                  struct.pack("<2f2I", 7, 1.5, 0, 3001), struct.pack("<2f2I", 7, 1.5, 0, 0xFFFF)))
def test_memory_after_power_on(junk):
    meter = Meter()
    meter.m.write(METER, junk)
    assert meter.send(0, 1, 1).shown == 1 and abs(meter.send(5, 2.5).shown - 2.5) < 0.15


def test_nothing_comes_back_from_nothing():
    meter = Meter(noise=0)
    assert abs(meter.send(5, 1e6, 300).shown - 4) < 0.01                    # the head's scale ends there
    assert meter.send(0.2, 3, 300).shown < 4.01


def tuned(meter, swr):
    m = meter.m
    m.u.reg_write(UC_ARM_REG_S0, struct.unpack("<I", struct.pack("<f", swr))[0])
    m.call("show_swr")
    return meter


@pytest.mark.parametrize("swr", (1, 1.06, 1.33, 2.4, 3.7, 19))
def test_after_tuning_it_is_what_the_tuner_says(swr):
    """While the power fades, and for 3 s. The sensors would show 1.0 for most of these."""
    meter = Meter().send(5, 1)
    tuned(meter, swr).send(5, 1, 60), meter.send(0, 1, 30)
    for _ in range(4):
        assert abs(meter.shown - min(swr, 4.0)) <= 0.036
        meter.send(0, 1, 700)
    assert meter.send(0, 1, 200).shown == 1


def test_what_is_sent_next_counts():
    meter = tuned(Meter().send(5, 1), 1.2).send(5, 1, 40).send(0, 1, 200)
    assert abs(meter.shown - 1.2) < 0.04
    assert abs(meter.send(5, 2.5, 200).shown - 2.5) < 0.15
    assert abs(meter.send(0, 1, 100).shown - 2.5) < 0.15             # and not the tuner's again
