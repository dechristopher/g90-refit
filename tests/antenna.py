"""An antenna, the tuner's parts, its relays and the sensors behind it, for the main unit's firmware in the emulator.

The schematic says how the parts are connected, not how large they are. These sizes are from the log of a real radio (2026-12-28): with them,
half of its 212 readings come out right within 0.006, and the mean square of what is left is 0.016. The antennas are those of that day."""
import struct

import numpy as np
from unicorn import UC_HOOK_CODE
from unicorn.arm_const import UC_ARM_REG_S0

PARTS = 8


class Tuner:
    """8 coils in series, and 8 capacitors to ground on the transmitter's side of them or on the antenna's."""
    COILS = np.array([0.033, 0.0587, 0.0978, 0.1547, 0.3368, 0.6983, 1.2547, 3.7286]) * 1e-6
    CAPACITORS = np.array([12.7, 32.4, 57.4, 137.5, 237.6, 553.4, 1111.4, 2060.7]) * 1e-12
    STRAY_COIL, STRAY_CAPACITOR, AT_RADIO, AT_ANTENNA, ACROSS = 0.0691e-6, 43.3e-12, 40.8e-12, 8.1e-12, 1.2e-12
    LEAK, SOURCE, GAIN, KNEE, SOFT = 0.0775 - 0.0562j, 0.0167 + 0.0325j, 1.0567, 0.1825, 0.024
    ANTENNAS = {28_060_000: -0.5163 - 0.3982j, 7_204_000: -0.7468 + 0.4310j, 14_045_900: -0.2882 - 0.7715j, 10_117_100: 0.3780 + 0.6735j,
                7_057_300: -0.7745 + 0.3844j}                    # Hz: reflection of what was connected

    def __init__(self, hz, impedance, coils=1.0, capacitors=1.0, leak=1.0, tolerance=0.0, seed=1):
        random = np.random.default_rng(seed)
        self.hz, self.omega, self.impedance, self.leak, self.known = hz, 2 * np.pi * hz, impedance, leak * self.LEAK, {}
        self.coils = self.COILS * coils * (1 + tolerance * random.uniform(-1, 1, PARTS))
        self.capacitors = self.CAPACITORS * capacitors * (1 + tolerance * random.uniform(-1, 1, PARTS))

    def gamma(self, coils, capacitors, at_antenna, tuner_in=True):
        w = self.omega

        def chosen(number, parts):
            return (np.asarray(number)[..., None] >> np.arange(PARTS) & 1) @ parts
        x = chosen(coils, 1 / (1 / (w * self.coils * (1j + 0.0017)) + 1j * w * self.ACROSS)) + 1j * w * self.STRAY_COIL
        y, load = 1j * w * (chosen(capacitors, self.capacitors) + self.STRAY_CAPACITOR) * (1 - 0.02j), 1 / self.impedance + 1j * w * self.AT_ANTENNA
        z = 1 / (1 / (1 / (load + y) + x) + 1j * w * self.AT_RADIO) if at_antenna else 1 / (1 / (1 / load + x) + y + 1j * w * self.AT_RADIO)
        z = z if tuner_in else np.asarray(self.impedance)
        return (z - 50) / (z + 50)

    def reflections(self, coils, capacitors, at_antenna):
        return np.abs(self.gamma(coils, capacitors, at_antenna))

    def seen(self, word):
        """(what the sensors make of it: reflected to forward, how much goes forward with this load)"""
        g = self.gamma(word & 255, word >> 8 & 255, word >> 23 & 1, word >> 22 & 1)
        band = (self.hz / 14e6) ** -0.512
        return float(self.GAIN * abs(g + self.leak * band) / abs(1 + self.SOURCE * band * g)), float(1 / abs(1 - 0.3 * g))

    def reflection(self, word):
        """With this word for the relays. Bit 22: the tuner is in."""
        word &= 0xC0FFFF
        if word not in self.known:
            self.known[word] = float(abs(self.gamma(word & 255, word >> 8 & 255, word >> 23 & 1, word >> 22 & 1)))
        return self.known[word]

    def best(self):
        """What the best of all 131,072 settings would give."""
        coils, capacitors = np.meshgrid(np.arange(256), np.arange(256), indexing="ij")
        return min(float(self.reflections(coils, capacitors, side).min()) for side in (0, 1))


def swr(reflection):
    return (1 + reflection) / (1 - reflection) if reflection < 0.9999 else 9999.0


def antenna(reflection, degrees=None):
    """The impedance with this reflection at 50 ohms."""
    g = reflection if degrees is None else reflection * np.exp(1j * np.radians(degrees))
    return 50 * (1 + g) / (1 - g)


class Bench:
    """A main unit with a tuner and an antenna. It only runs the search and what belongs to it."""
    TIMES = {0x0800DFAC: lambda n: max(n - 1, 0) * 0.978, 0x0800DF84: lambda n: n * 0.978e-3}               # ms that these wait
    CONVERTER, RELAYS, SEND, CYCLES, TIMER = 0x200016A0, 0x20001ED0, 0x080073FA, 0xE0001004, 0x0800E31C

    def __init__(self, machine):
        self.m = m = machine
        m.returns(0, 0x080130FC)                                 # a byte to the relays' shift registers ...
        m.u.hook_add(UC_HOOK_CODE, self._sent, begin=0x080073F2, end=0x080073F2)   # ... and the word is known here
        for place, ms in self.TIMES.items():
            m.stub(place, place, lambda n, *_, ms=ms: self.wait(ms(n)))
        m.stub(0x0800AA84, 0x0800AA84, self._power)
        for place in (0x40015408,):                              # the port is always ready
            m.write(place, 2)
        self.connect(None)

    def connect(self, tuner, slowest=6.0, noise=0.7, late=32.0, seed=1, supply=True):
        """slowest: ms that a relay takes at most. Each has its own time, and another one to let go. noise: steps of the converter. late: ms
        until the power comes."""
        random = np.random.default_rng(seed)
        self.tuner, self.noise, self.late, self.random, self.supply = tuner, noise, late, random, supply
        self.times = random.uniform(0.5, 1, (2, 24)) * slowest
        self.ms, self.watts, self.on_since, self.changes, self.words, self.moves = 0.0, 5.0, 0.0, [], [], 0
        self.contacts = self.told = self.m.word(self.RELAYS) & 0xFFFFFF
        self.stock = [0.0] * 5, [0.0] * 5, [0], [0.0]
        self.drive, self.sensors = 0.0, np.zeros(2)
        self.m.write(self.CYCLES, 0)

    def _power(self, *_):
        """W in s0"""
        self.watts, self.on_since = float(np.frombuffer(struct.pack("<I", self.m.u.reg_read(UC_ARM_REG_S0) & 0xFFFFFFFF), np.float32)[0]), self.ms

    def _sent(self, *_):
        word = self.m.word(self.RELAYS) & 0xFFFFFF
        changed = (word ^ self.told) & 0xC0FFFF
        for bit in range(24):
            if changed >> bit & 1:
                on = word >> bit & 1
                self.changes.append((self.ms + self.times[on][bit], bit, on))
                self.moves += 1
        if changed:
            self.words.append((self.ms, word))
        self.told = word

    def values(self):
        """Forward and reflected, as the converter has them now."""
        for change in [c for c in self.changes if c[0] <= self.ms]:
            self.changes.remove(change)
            self.contacts = self.contacts & ~(1 << change[1]) | change[2] << change[1]
        if self.tuner:
            return self._sensors()
        return 0, 0

    def _sensors(self):
        """The power is there after 40 ms, too much of it at first, and then it creeps up. The sensors rise at once, and fade with 1.45 ms."""
        t, dt = self.ms - self.on_since, self.part
        ratio, load = self.tuner.seen(self.contacts)
        goal = 0.8 * (self.watts / 5) ** 0.5
        if t < self.late or not self.supply:
            self.drive = 0
        elif t < self.late + 14:
            self.drive = goal * 1.05 * (t - self.late) / 14
        else:                                                    # quick when it is too much, else slow
            error = goal - self.drive * load
            self.drive += error * (1 - np.exp(-dt / (6 if error < 0 else 90)))
        forward = self.drive * load
        there = self.tuner.SOFT * np.logaddexp(0, (np.array([forward, ratio * forward]) - self.tuner.KNEE) / self.tuner.SOFT)
        self.sensors += (there - self.sensors) * (1 - np.exp(-dt / np.where(there > self.sensors, 0.3, 1.45)))
        return [min(4095, max(0, round(v * 1241 + 3.5 + n))) for v, n in zip(self.sensors, self.random.normal(0, self.noise, 2))]

    def wait(self, ms):
        while ms > 0:
            part = self.part = min(ms, 0.978)
            ms -= part
            self.ms += part
            forward, back = self.values()
            self.m.write(self.CONVERTER + 2, struct.pack("<2H", forward, back))
            if part > 0.5:
                self._tick(forward, back)
        self.m.write(self.CYCLES, int(self.ms * 180_000) & 0xFFFFFFFF)

    def _tick(self, forward, back):
        """What stock makes of it every ms, for its own search: 0x0800e31c."""
        f, b, at, smooth = self.stock
        f[at[0]], b[at[0]] = forward, back
        at[0] = (at[0] + 1) % 5
        smooth[0] = (smooth[0] + (sum(b) / sum(f) if sum(f) > 10 else 0)) / 2
        self.m.write(0x2000D69C, struct.pack("<f", smooth[0]))
