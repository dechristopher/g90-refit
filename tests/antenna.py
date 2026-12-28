"""An antenna, the tuner's parts, its relays and the sensors behind it, for the main unit's firmware in the emulator.

The schematic says how the parts are connected, not how large they are. So sizes, losses, strays, the time that the relays take and the noise
are guesses, and the tests try others, too."""
import struct

import numpy as np
from unicorn import UC_HOOK_CODE
from unicorn.arm_const import UC_ARM_REG_S0

PARTS = 8


class Tuner:
    """8 coils in series, and 8 capacitors to ground on the transmitter's side of them or on the antenna's."""

    def __init__(self, hz, impedance, coil=0.05e-6, capacitor=10e-12, tolerance=0.08, seed=1, q=120, stray_coil=0.04e-6, stray_capacitor=15e-12):
        random = np.random.default_rng(seed)
        self.omega, self.impedance, self.q, self.stray_coil, self.stray_capacitor = 2 * np.pi * hz, impedance, q, stray_coil, stray_capacitor
        self.coils = coil * 2.0 ** np.arange(PARTS) * (1 + tolerance * random.uniform(-1, 1, PARTS))
        self.capacitors = capacitor * 2.0 ** np.arange(PARTS) * (1 + tolerance * random.uniform(-1, 1, PARTS))
        self.known = {}

    def reflections(self, coils, capacitors, at_antenna):
        total = lambda number, parts: (np.asarray(number)[..., None] >> np.arange(PARTS) & 1) @ parts
        x = self.omega * (total(coils, self.coils) + self.stray_coil)
        x = x * (1j + 1 / self.q)
        y = 1j * self.omega * (total(capacitors, self.capacitors) + self.stray_capacitor) * (1 - 1j / 500)
        z = 1 / (1 / self.impedance + y) + x if at_antenna else 1 / (1 / (self.impedance + x) + y)
        return np.abs((z - 50) / (z + 50))

    def reflection(self, word):
        """With this word for the relays. Bit 22: the tuner is in."""
        word &= 0xC0FFFF
        if word not in self.known:
            self.known[word] = float(self.reflections(word & 255, word >> 8 & 255, word >> 23 & 1)) if word >> 22 & 1 else \
                abs((self.impedance - 50) / (self.impedance + 50))
        return self.known[word]

    def best(self):
        """What the best of all 131,072 settings would give."""
        coils, capacitors = np.meshgrid(np.arange(256), np.arange(256), indexing="ij")
        return min(float(self.reflections(coils, capacitors, side).min()) for side in (0, 1))


def swr(reflection):
    return (1 + reflection) / (1 - reflection) if reflection < 0.9999 else 9999.0


def antenna(reflection, degrees):
    """The impedance with this reflection at 50 ohms."""
    g = reflection * np.exp(1j * np.radians(degrees))
    return 50 * (1 + g) / (1 - g)


def volts(watts, bend=3.5):
    """What a sensor gives, from stock's own power meter: P = V (7 V + 3.5)."""
    return (-bend + np.sqrt(bend * bend + 28 * watts)) / 14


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

    def connect(self, tuner, slowest=4.0, noise=2.0, bend=3.5, ramp=30.0, seed=1, supply=True):
        """slowest: ms that a relay takes at most. Each has its own time, and another one to let go. noise: steps of the converter."""
        random = np.random.default_rng(seed)
        self.tuner, self.noise, self.bend, self.ramp, self.random, self.supply = tuner, noise, bend, ramp, random, supply
        self.times = random.uniform(0.5, 1, (2, 24)) * slowest
        self.ms, self.watts, self.on_since, self.changes, self.words, self.moves = 0.0, 5.0, 0.0, [], [], 0
        self.contacts = self.told = self.m.word(self.RELAYS) & 0xFFFFFF
        self.stock = [0.0] * 5, [0.0] * 5, [0], [0.0]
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
        if not (self.tuner and self.supply):
            return 0, 0
        watts = self.watts * min(1.0, ((self.ms - self.on_since) / self.ramp) ** 2)
        g, noise = self.tuner.reflection(self.contacts), self.random.normal(0, self.noise, 2)
        return [min(4095, max(0, round(volts(p, self.bend) * 1241 + n))) for p, n in zip((watts, watts * g * g), noise)]

    def wait(self, ms):
        while ms > 0:
            part = min(ms, 0.978)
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
