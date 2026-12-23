"""The edges of CW: a key held down for so many passes of the main loop, and what the converter for the transmitter gets."""
import functools
import struct

import numpy as np
import pytest
from emu import UC_ARM_REG_APSR, UC_ARM_REG_S0, Machine
from test_keyer import MAIN
from test_settle import CW, Radio

RAMP, KEY, GAIN = 0x20004B5C, 0x20004B58, 0x2000202C
BEFORE = tuple(name for name in MAIN if name != "clean-main")


class Sender(Radio):
    sent = None

    def block(self):
        super().block()
        if self.sent is not None:
            raw = np.frombuffer(self.read(self.BUFFERS[2], 256), "<u4")
            iq = (raw >> 16 | raw << 16).astype("<u4").view("<i4").reshape(-1, 2) / 2**31
            gain, = struct.unpack("<f", self.read(GAIN, 4))
            self.sent.append((np.full(32, self.transmitting), (iq - self.zero) @ (1, 1j) / 10 ** (gain / 20)))


@functools.cache
def sent(patches, dit, qsk, count=16):
    """(transmitting, what is sent), 48 to the ms, without what the power control does to it."""
    r = Sender.__new__(Sender)
    names = {"stock": ("main",)}.get(patches, patches)
    import test_settle
    keep, test_settle.MAIN = test_settle.MAIN, names
    try:
        Radio.__init__(r, mode=CW)
    finally:
        test_settle.MAIN = keep
    struct.pack_into("<I", r.settings, 4, 14_025_000)
    struct.pack_into("<I", r.settings, 0x24, struct.unpack_from("<I", r.settings, 0x24)[0] | 1 << 17)
    r.settings[0x33] = qsk
    r.ready()
    r.write(0x200016A2, struct.pack("<3H", 0, 0, 3700))          # no power comes back, so the control soon stays at its maximum
    raw = np.frombuffer(r.read(r.BUFFERS[2], 256), "<u4")
    r.zero = ((raw >> 16 | raw << 16).astype("<u4").view("<i4").reshape(-1, 2) / 2**31)[0]
    r.sent = []
    for _ in range(count):
        r.paddle = 0xFF
        r.passes(dit)
        r.paddle = 0
        r.passes(dit)
    r.passes(60)
    return [np.concatenate(part) for part in zip(*r.sent)]


def dits(patches, dit, qsk):
    """The last eight, as levels."""
    on, z = sent(patches, dit, qsk)
    level = np.where(np.abs(z) < 1e-5, 0, np.abs(z)) * on
    edges = np.flatnonzero(np.diff(level > 0))
    assert len(edges) == 32
    return [level[a + 1:b + 1] for a, b in edges.reshape(-1, 2)][8:]


CASES = pytest.mark.parametrize("dit,qsk", [(2, 1), (6, 1), (6, 0), (12, 5)])


@CASES
def test_the_curve(dit, qsk):
    p = np.arange(1, 289) / 288
    curve = 6 * p**5 - 15 * p**4 + 10 * p**3
    top = max(one.max() for one in dits("stock", dit, qsk))
    for one in dits(MAIN, dit, qsk):
        assert abs(one.max() / top - 1) < 1e-5
        one = one / top
        for edge in (one, one[::-1]):                            # up, and down in the same way
            half = np.argmax(edge > 0.5001)
            assert 140 < half < 145                              # all of it is there: the receiver is not back before the end
            assert min(np.abs(edge[:270] - curve[n:n + 270]).max() for n in range(140 - half, 150 - half) if n >= 0) < 1e-3
        assert np.abs(np.diff(one)).max() < 1.875 / 288 * 1.01


@CASES
def test_elements_are_as_long_as_before(dit, qsk):
    long = lambda patches: [np.ptp(np.flatnonzero(one > one.max() / 2)) / 48 for one in dits(patches, dit, qsk)]
    assert np.abs(np.subtract(long(MAIN), long(BEFORE))).max() < 0.1
    if qsk:                                                      # without QSK the straight key's debounce takes a little off
        assert np.abs(np.subtract(long(MAIN), long("stock"))).max() < 0.1
    fast = lambda patches: [(np.argmax(one > 0.9 * one.max()) - np.argmax(one > 0.1 * one.max())) / 48 for one in dits(patches, dit, qsk)]
    assert max(fast(MAIN)) < min(fast("stock"))


@pytest.mark.parametrize("dit", [2, 6])
def test_what_is_beside_the_carrier(dit):
    def beside(patches):
        one = np.concatenate([np.concatenate([d, np.zeros(960 * dit - len(d))]) for d in dits(patches, dit, 1)])
        power = np.abs(np.fft.rfft(np.tile(one, 4) * np.blackman(4 * len(one)))) ** 2
        hz = np.fft.rfftfreq(4 * len(one), 1 / 48000)
        return np.array([10 * np.log10(power[(hz >= a) & (hz < b)].sum() / power.sum()) for a, b in ((200, 500), (500, 1000), (1000, 2000), (2000, 5000))])
    better = beside("stock") - beside(MAIN)
    assert better[0] > 0 and better[1] > 18 and (better[2:] > 28).all()


def test_only_one_register_changes():
    m = Machine(*MAIN)
    code = 0x2000B000
    m.write(code, bytes.fromhex("7047"))
    for p in (0.0, 1 / 288, 0.25, 0.5, 0.75, 287 / 288, 1.0):
        for flags in (0, 0xF0000000, 0x80000000, 0x20000000):
            registers = [float(n) + 0.5 for n in range(32)]
            registers[15] = p
            for n, value in enumerate(registers):
                m.u.reg_write(UC_ARM_REG_S0 + n, struct.unpack("<I", struct.pack("<f", value))[0])
            m.u.reg_write(UC_ARM_REG_APSR, flags)
            m.call("edge")
            after = [struct.unpack("<f", struct.pack("<I", m.u.reg_read(UC_ARM_REG_S0 + n)))[0] for n in range(32)]
            assert after[14] == pytest.approx(0.75 * (6 * p**5 - 15 * p**4 + 10 * p**3), abs=1e-6)
            assert [round(a, 6) for n, a in enumerate(after) if n != 14] == [round(b, 6) for n, b in enumerate(registers) if n != 14]
            assert m.u.reg_read(UC_ARM_REG_APSR) & 0xF0000000 == flags
