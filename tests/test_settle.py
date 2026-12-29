"""The receiver just after transmitting, after the tuner's relays and at power-on: main loop, timer and audio interrupt of the main unit, all
in step."""
import struct

import numpy as np
import pytest
from emu import DATA, UC_ARM_REG_LR, UC_ARM_REG_R0, UC_HOOK_CODE, UC_HOOK_MEM_WRITE, build, g90fw
from test_keyer import MAIN
from test_volume import Main

USB, CW, FM, AM = 2, 4, 6, 7
OFF, SLOW, AUTO = 0, 1, 3                                        # AGC
NOISE = 3e-6                                                     # of full scale, a quiet band
MUTED, DELAY, MAKES_A_PICTURE = 0x20003028, 0x0800DFAC, 0x2000BC5C


class Radio(Main):
    """What the antenna gets while receiving: noise, stations (level, Hz from the dial) and a jolt, which starts when the receiver is
    switched on and fades: ("dc", I, Q, ms) or ("burst", level, 0, ms). Every block of audio leaves a row in self.log."""
    watched = False

    def __init__(self, stock=False, mode=CW, edges=(9, 19), agc=AUTO, ave=1, unequal=(0, 1)):
        self.at, self.half, self.wait, self.running, self.live, self.log = 0, 0, None, False, False, []
        self.stations, self.jolt, self.since, self.unequal = [], None, None, unequal
        self.noise = np.random.default_rng(1)
        super().__init__(*(("main",) if stock else MAIN), word=10 | ave << 20, mode=mode)
        self.settings[0x0A], self.settings[0x0C], self.settings[0x0D] = agc, edges[1], edges[0]
        self.u.hook_add(UC_HOOK_CODE, self._delay, begin=DELAY, end=DELAY)
        self.u.hook_add(UC_HOOK_CODE, lambda *_: setattr(self, "running", True), begin=0x0800B60E, end=0x0800B60E)       # the converter

    def _delay(self, uc, *_):
        self.wait = uc.reg_read(UC_ARM_REG_R0)
        uc.emu_stop()

    def _go(self, start):
        """Code until the next pass of the main loop. Audio and timer go on during its delays."""
        if not self.live:
            return super()._go(start)
        while True:
            at = self.go(start, self.top)
            if self.wait is None:
                assert at == self.TOP
                return
            ms, self.wait = self.wait, None
            start = self.u.reg_read(UC_ARM_REG_LR) & ~1
            self.run_for(ms)

    def run_for(self, ms):
        for _ in range(ms if self.running else 0):
            self.interrupt(0x0800ADD8)
            self.half += 3
            while self.half >= 2:
                self.half -= 2
                self.block()

    def antenna(self, n):
        # transmitting, or the first settings are not in yet: the receiver is off
        if self.transmitting or self.read(0x200001C8, 1) == b"\x08" or not any(self.read(self.FRAME + 4, 4)):
            self.since = None
            return np.zeros(32, complex)
        if self.since is None:
            self.since = n[0]
        noise = self.noise.normal(size=32) + 1j * self.noise.normal(size=32)
        z = NOISE * noise + sum(level * np.exp(-2j * np.pi * hz * n / 48000) for level, hz in self.stations)
        if self.jolt:
            kind, i, q, ms = self.jolt
            z = z + ((i + 1j * q) if kind == "dc" else i * noise) * np.exp(-(n - self.since) / 48 / ms)
        phase, gain = self.unequal
        return z.real + 1j * gain * (z.imag + phase * z.real)

    def block(self):
        n = np.arange(self.at, self.at + 32)
        self.at += 32
        for buffer, z in ((self.BUFFERS[3], self.antenna(n)), (self.BUFFERS[1], np.zeros(32, complex))):
            x = np.clip(np.stack([z.real, z.imag], 1).ravel() * 2**31, -2**31, 2**31 - 1).astype(np.int64) & 0xFFFFFFFF
            self.write(buffer, (x >> 16 | (x & 0xFFFF) << 16).astype("<u4").tobytes())
        self.write(0x20001EA8, struct.pack("<4I", *self.BUFFERS))
        self.interrupt(0x0800880C)
        raw = np.frombuffer(self.read(self.BUFFERS[0], 256), "<u4")
        speaker = (raw >> 16 | raw << 16).astype("<u4").view("<i4").reshape(-1, 2)[:, 1] / 2**31
        self.log.append((self.at / 48, self.transmitting, self.word(MUTED), 10 ** (self.amplifier(0x13) / 20) * speaker,
                         struct.unpack("<b", self.read(0x2000D7F0, 1))[0]))

    def passes(self, n=1, ms=10, settings=True):
        if not self.live:
            return super().passes(n, ms)
        for _ in range(n):
            self.run_for(ms)
            if settings:
                self.write(self.FRAME, bytes(self.settings))
            self.write(0x2000D751, bytes([settings]))
            self._go(self.TOP)

    def power_on(self, late=0):
        """From reset. The first settings are there in time, or only come some ms after the main loop has started."""
        load, size, _ = DATA["main"]
        self.write(0x20000000, bytes(0x14000)), self.write(0x20000000, self.image[load - g90fw.BASE:load - g90fw.BASE + size])
        self.write(0x2000BC68, struct.pack("<2I", 0x080057A9, 0x080057A9))
        self.write(0x2000D754, np.random.default_rng(3).bytes(0x9C))
        self.live, self.log = True, []
        settings = self.settings
        if late:
            self.settings = bytearray(0x60)
        self.run("started")
        self.settings, self.begun = settings, len(self.log)      # the main loop goes round now
        self.passes(late // 10, settings=False)

    def ready(self):
        """Receiving, long after power-on."""
        self.power_on()
        self.passes(3)
        self.write(MUTED, 1)
        if "rise" in self.syms:
            self.write(0x2002C500 + 4 + 48 + 12 + 4, struct.pack("<f", 1))
        self.passes(3)
        self.saved = self.read(0x20000000, 0x30000), self.u.context_save(), bytes(self.settings)
        return self

    def after_transmitting(self, jolt=None, stations=(), then=None, agc=AUTO, ms=300):
        """Receive for 0.2 s, transmit, receive again. Returns the times since the sound came back, and per block the level in dB
        above what it was before, and the S-meter's reading."""
        self.write(0x20000000, self.saved[0]), self.u.context_restore(self.saved[1])
        self.settings[:] = self.saved[2]
        self.settings[0x0A], self.jolt, self.stations, self.log, self.half = agc, None, list(stations), [], 0
        self.passes(20)
        before = level(self.log[-150:])
        meter = self.log[-1][4]
        self.key(0xFF, True)
        self.passes(3)
        self.jolt, self.stations = jolt, list(stations if then is None else then)
        self.key(0, False)
        self.passes(ms // 10 + 6)
        off = max(n for n, row in enumerate(self.log) if row[1]) + 1
        on = off + [row[2] for row in self.log[off:]].index(0)
        assert on - off == 79                                    # stock's 53 ms
        t = np.array([row[0] - self.log[on][0] for row in self.log])
        return t[off:], np.array([level([row]) - before for row in self.log[off:]]), np.array([row[4] for row in self.log[off:]]) - meter


def level(rows):
    return 20 * np.log10(np.sqrt(np.mean([row[3] ** 2 for row in rows])) + 1e-9)


def smooth(t, x, first, last):
    """The mean level of every 10 ms from first to last."""
    return np.array([10 * np.log10(np.mean(10 ** (x[(t >= a) & (t < a + 10)] / 10))) for a in np.arange(first, last, 10)])


radios = {}


def radio(**kw):
    key = tuple(sorted(kw.items()))
    if key not in radios:
        radios[key] = Radio(**kw).ready()
    return radios[key]


JOLTS = {"none": None, "I": ("dc", 0.05, 0.005, 5), "Q": ("dc", 0.005, 0.05, 5), "both": ("dc", 0.05, 0.05, 20), "slow": ("dc", 0.0002, 0.002, 100)}
BIG = ("dc", 0.05, 0.5, 20)
FILTERS = {"cw": dict(mode=CW, edges=(9, 19)), "narrow": dict(mode=CW, edges=(13, 15)), "ssb": dict(mode=USB, edges=(6, 54))}


# ---- after transmitting ----

@pytest.mark.parametrize("jolt", JOLTS)
@pytest.mark.parametrize("name", FILTERS)
@pytest.mark.parametrize("agc", [SLOW, AUTO])
def test_a_quiet_band_is_quiet_again_at_once(name, agc, jolt):
    t, x, _ = radio(**FILTERS[name]).after_transmitting(JOLTS[jolt], agc=agc)
    x = smooth(t, x, 0, 300)
    assert x.max() < 12 and np.median(x) == pytest.approx(0, abs=5)


@pytest.mark.parametrize("jolt", JOLTS)
@pytest.mark.parametrize("name", FILTERS)
def test_a_station_is_as_loud_as_before(name, jolt):
    station = [(1e-5, 700)]
    t, x, _ = radio(**FILTERS[name]).after_transmitting(JOLTS[jolt], station)
    assert abs(smooth(t, x, 10, 300)).max() < 2


def test_stock_takes_long():
    """The same jolts, so that it is known that they do something."""
    stock = radio(stock=True, **FILTERS["cw"])
    loud = {name: smooth(*stock.after_transmitting(jolt)[:2], 0, 300) for name, jolt in JOLTS.items()}
    assert loud["none"].max() < 8
    assert loud["I"][0] > 20 and loud["Q"].min() > 9 and loud["slow"].min() > 9 and np.median([loud["Q"], loud["slow"]]) > 14
    deaf = smooth(*stock.after_transmitting(JOLTS["I"], agc=SLOW)[:2], 100, 300)
    assert deaf.max() < -30


@pytest.mark.parametrize("agc", [SLOW, AUTO])
def test_a_weak_station_after_a_strong_one(agc):
    """The gain does not have to come up slowly from where the other station had left it."""
    weak, strong = [(2e-5, 700)], [(3e-2, 700)]
    r = radio(**FILTERS["cw"])
    alone = r.after_transmitting(None, weak, agc=agc)[1][-60:].mean()                                  # 0: as before
    t, x, _ = r.after_transmitting(None, strong, weak, agc)
    late = x[-60:].mean()
    assert abs(alone) < 1 and abs(smooth(t, x, 20, 300) - late).max() < 2
    stock = radio(stock=True, **FILTERS["cw"])
    t, y, _ = stock.after_transmitting(None, strong, weak, agc)
    assert agc != SLOW or smooth(t, y, 20, 300).max() < late - 25


@pytest.mark.parametrize("agc", [SLOW, AUTO])
def test_a_strong_station_is_never_louder_than_usual(agc):
    """One that was not there before transmitting: the AGC still sees it coming."""
    r = radio(**FILTERS["cw"])
    t, x, _ = r.after_transmitting(None, [(1e-6, 700)], [(3e-2, 700)], agc)
    x = x[t >= 0]
    assert x.max() < x[-60:].mean() + 2.5                        # while it recovers fast, the AGC settles a little higher


def test_the_slow_agc_is_slow_again_soon():
    """A strong station that stops 0.3 s after the end of a transmission holds the gain down, as it should with this setting."""
    r = radio(**FILTERS["cw"])
    r.after_transmitting(None, [(3e-2, 700)], agc=SLOW)
    loud, r.stations = level(r.log[-60:]), [(1e-3, 700)]
    r.passes(30)
    assert level(r.log[-60:]) < loud - 25


def test_a_burst_is_gone_quickly():
    """Not DC, but noise in the audio itself while the radio switches over. The slow AGC must not stay down after it."""
    t, x, _ = radio(**FILTERS["cw"]).after_transmitting(("burst", 0.02, 0, 5), agc=SLOW)
    x = smooth(t, x, 0, 300)
    assert x[0] < 25 and abs(x[4:]).max() < 9


@pytest.mark.parametrize("ave", [1, 10])
@pytest.mark.parametrize("jolt", [*JOLTS.values(), BIG], ids=[*JOLTS, "big"])
def test_the_meter_does_not_jump(jolt, ave):
    r = radio(ave=ave, **FILTERS["ssb"])
    t, _, meter = r.after_transmitting(jolt, [(1e-5, 1000)])
    if ave == 1:
        assert abs(meter).max() <= 1
    else:                                                        # still on its way up from noise to the station
        assert meter.min() >= -3 and 0 < meter[-1] < 8 and meter.max() <= meter[-1] + 1


@pytest.mark.parametrize("jolt", [BIG, ("burst", 0.02, 0, 5)], ids=["big", "burst"])
def test_nor_on_a_quiet_band(jolt):
    _, _, meter = radio(**FILTERS["ssb"]).after_transmitting(jolt)
    assert meter.max() < 12


def test_stocks_meter_jumps():
    _, _, meter = radio(stock=True, **FILTERS["ssb"]).after_transmitting(JOLTS["Q"], [(1e-4, 1000)])
    assert meter.max() > 20


# ---- the I/Q correction ----

@pytest.mark.parametrize("unequal", [(0, 1), (0.04, 1.03), (-0.06, 0.94)])
def test_the_other_side_of_the_band_stays_away(unequal):
    """A strong station at the image frequency, on a receiver whose I and Q are not equal, before and just after transmitting."""
    r = radio(unequal=unequal, **FILTERS["cw"])
    wanted = r.after_transmitting(None, [(1e-3, 700)], agc=OFF)
    wanted = level(r.log[-60:])
    t, x, _ = r.after_transmitting(JOLTS["Q"], [(1e-3, -700)], agc=OFF)
    image = [level(r.log[n:n + 15]) for n in range(len(r.log) - 300, len(r.log), 15)]
    assert max(image) < wanted - 45


@pytest.mark.parametrize("jolt", [JOLTS["Q"], BIG], ids=["Q", "big"])
def test_a_relay_does_not_upset_it(jolt):
    """A jolt while receiving, with nothing muted, as when the band changes. Stock is far too loud long after it."""
    after = {}
    for stock in (True, False):
        r = radio(stock=stock, **FILTERS["cw"])
        r.write(0x20000000, r.saved[0]), r.u.context_restore(r.saved[1])
        r.settings[:], r.jolt, r.stations, r.log, r.since = r.saved[2], None, [], [], None
        r.passes(20)
        before = level(r.log[-150:])
        r.jolt, r.since = jolt, r.at
        r.passes(30)
        after[stock] = level(r.log[-150:]) - before
    assert after[True] > 13 and abs(after[False]) < 5


@pytest.mark.parametrize("ms", [0, 400])
def test_it_is_still_exact_after_a_jolt(ms):
    """The image of a strong station, from 80 ms after a relay (0) or after a transmission of 400 ms on."""
    r = radio(unequal=(0.04, 1.03), **FILTERS["cw"])
    r.after_transmitting(None, [(1e-3, 700)], agc=OFF)
    wanted = level(r.log[-60:])
    r.after_transmitting(JOLTS["Q"] if ms else None, [(1e-3, -700)], agc=OFF)
    if not ms:
        r.jolt, r.since = JOLTS["Q"], r.at
        r.passes(8)
        r.log.clear(), r.passes(20)
    image = [level(r.log[n:n + 15]) for n in range(len(r.log) - 300, len(r.log), 15)]
    assert max(image) < wanted - (50 if ms else 25)


@pytest.mark.parametrize("mode,edges,hz", [(CW, (9, 19), 500), (CW, (9, 19), 900), (USB, (2, 54), 200), (USB, (2, 54), 1000), (USB, (2, 54), 2500),
                                           (AM, (2, 80), 937), (FM, (2, 80), -100)])
def test_otherwise_the_audio_is_stocks(mode, edges, hz):
    out = []
    for stock in (True, False):
        r = Radio(stock=stock, mode=mode, edges=edges)
        r.stations = [(1e-3, hz)] + [(4e-3, -100), (1e-3, -1137)] * (mode == AM)
        r.ready()
        r.passes(20 if mode < AM else 80)
        out.append(level(r.log[-150:]))
    assert out[0] == pytest.approx(out[1], abs=0.5 if mode != FM else 1.5)                            # FM: noise


# ---- power-on ----

@pytest.mark.parametrize("late", [0, 600])
@pytest.mark.parametrize("station", [0, 1e-3])
def test_the_sound_fades_in(late, station):
    r = Radio(**FILTERS["cw"])
    r.stations, r.jolt = [(station, 700)], ("dc", 0.05, 0.5, 50)
    r.power_on(late)
    r.passes(380 if station and late else 130)
    tuned = next(n for n, row in enumerate(r.log) if row[2] and any(row[3]) or row[2] in range(1, 740))
    x = np.array([level(r.log[n:n + 75]) for n in range(tuned, len(r.log) - 75, 75)])                  # per 50 ms
    assert x[:9].max() < -150                                    # half a second of silence, counted from the settings
    end = level(r.log[-300:])
    if station and late:
        assert x[10] < end - 40 and x.max() < end + 1
        opened = next(n for n in range(tuned, len(r.log)) if not r.log[n][2])
        assert max(level([row]) for row in r.log[opened:opened + 300]) < end - 35                     # not a single block is loud
        assert (np.diff(x[14:65]) > 0).all() and np.diff(x[11:]).max() < 1.5 and abs(x[72:] - end).max() < 0.5
    else:
        assert x.max() < (-75 if station else -95)               # where stock is at -45 or, with late settings, -35


def test_stock_is_loud_at_power_on_when_the_settings_come_late():
    r = Radio(stock=True, **FILTERS["cw"])
    r.jolt = ("dc", 0.05, 0.5, 100)
    r.power_on(600)
    r.passes(230)
    x = np.array([level(r.log[n:n + 75]) for n in range(0, len(r.log) - 75, 75)])
    assert x.max() > level(r.log[-150:]) + 25


@pytest.mark.parametrize("late", [0, 600])
def test_the_meter_starts_low(late):
    r = Radio(**FILTERS["cw"])
    r.stations, r.jolt = [(1e-4, 700)], ("dc", 0.05, 0.5, 50)
    r.power_on(late)
    r.passes(70)
    meter = [row[4] for row in r.log]
    assert meter[-1] > -110 and max(meter[r.begun + 600:]) <= meter[-1] + 1                              # 0 dB is a very strong signal


def test_no_sound_without_settings():
    r = Radio(**FILTERS["cw"])
    r.power_on(1500)
    assert level(r.log) < -170 and r.word(MUTED) > 700


def test_transmitting_during_the_fade_does_not_end_it():
    r = Radio(**FILTERS["cw"])
    r.stations = [(1e-3, 700)]
    r.power_on()
    r.passes(100)
    before = level(r.log[-30:])
    r.key(0xFF, True), r.passes(3), r.key(0, False), r.passes(12)
    assert before < -65 and before - 1 < level(r.log[-30:]) < before + 8


# ---- the tuner's relays ----

PIXELS, TUNER_ON, SPI, RELAYS = 0x20005B0C, 0x20, 0x40015400, 0x080073D4
TUNINGS = {140: b"\x35\x12\xa1", 141: b"\x31\x10\xa1", 142: b"\x31\x10\xa1"}         # saved for 14.0, 14.1 and 14.2 MHz: coils, capacitors, side
SMALL, LARGE = ("dc", 1e-5, 1e-4, 30), ("dc", 1e-4, 1e-3, 30)


class Tuner(Radio):
    """Real relays: they move some ms after they have been told something new, and that jolts the receiver."""
    late, jolted, moved, byte, words, tunings = 5, None, None, [], [], TUNINGS

    def __init__(self, stock, mode=CW, zoom=0):
        super().__init__(stock=stock, mode=mode)
        self.u.hook_add(UC_HOOK_MEM_WRITE, self._shift, begin=SPI + 12, end=SPI + 13)
        self.stub(0x0800EAC4, 0x0800EAC4, self._saved)
        self.write(SPI + 8, b"\2\0")                            # ready for the next byte
        struct.pack_into("<I", self.settings, 0x58, zoom)
        self.dial(14_025_000)
        self.ready()

    def returns(self, value, *at):
        super().returns(value, *(a for a in at if a not in (RELAYS, 0x080075F8)))

    def _shift(self, uc, access, at, size, value, _):
        self.byte = self.byte + [value & 0xFF]
        if len(self.byte) == 3:
            word, self.byte = int.from_bytes(bytes(self.byte), "big"), []
            if self.words and word != self.words[-1]:
                self.moved = self.at + self.late * 48
            self.words = self.words + [word]

    def _saved(self, data, n, band, _):
        self.write(data, self.tunings.get(band + 5, b"\xff" * 3)[:n])
        return 0

    def antenna(self, n):
        self.jolt, self.since = (self.jolted, self.moved) if self.moved is not None and n[0] >= self.moved else (None, n[0])
        return super().antenna(n)

    def dial(self, hz):
        struct.pack_into("<I", self.settings, 4, hz)

    def tuner(self, on):
        self.settings[0x24] = self.settings[0x24] & ~TUNER_ON | (TUNER_ON if on else 0)

    def pictures(self, n):
        """The strongest pixel of all that are shown in n passes, and its place."""
        seen = []
        for _ in range(n):
            self.passes(1)
            seen.append(np.frombuffer(self.read(PIXELS, 320), "<u2").astype(int))
        best = max(seen, key=max)
        return int(best.max()), int(np.argmax(best))


def lines(r, jolt, lates=(2, 6, 9, 12)):
    """What switching the tuner adds to the strongest pixel at most, and where. Stock makes a picture of 21 ms in every 30, so it is luck
    whether a jolt gets into one."""
    r.passes(60)
    quiet, r.jolted, found = r.pictures(40)[0], jolt, []
    for n, r.late in enumerate(lates):
        r.tuner(not n & 1)
        found.append(r.pictures(60))
        assert r.moved > r.at - 60 * 480
    above, where = max(found)
    return above - quiet, where


@pytest.mark.parametrize("mode,zoom", [(CW, 0), (USB, 0), (CW, 48), (USB, 55)])
@pytest.mark.parametrize("jolt", [SMALL, LARGE], ids=["small", "large"])
def test_the_tuner_leaves_no_line(mode, zoom, jolt):
    """The strongest pixel is one of the noise, as it is if the relays do not jolt the receiver at all."""
    still = lines(Tuner(False, mode, zoom), ("dc", 0, 0, 30))[0]
    assert still < 8 and lines(Tuner(False, mode, zoom), jolt)[0] <= still + 1


@pytest.mark.parametrize("mode,zoom,where", [(CW, 0, 80), (USB, 0, 80), (CW, 48, 66), (USB, 55, 80)])
def test_without_the_mute_there_is_a_line(mode, zoom, where):
    """It is where the receiver is tuned: on the dial, or one pitch from it in CW."""
    r = Tuner(False, mode, zoom)
    r.write(r.syms["relays"] & ~1, bytes.fromhex("000c 00f0ff01 7047"))       # lsrs r0,r0,#16; and r1,r0,#255; bx lr: what stock does there
    r.u.ctl_flush_tb()
    level, at = lines(r, SMALL)
    assert level > 10 and abs(at - where) <= 1


def test_stock_has_the_line():
    level, at = lines(Tuner(True), SMALL)
    assert level > 10 and abs(at - 80) <= 1


def test_nor_does_the_next_tuning():
    r = Tuner(False)
    r.passes(20), r.tuner(True), r.passes(60)
    quiet, r.jolted = r.pictures(40)[0], LARGE
    for hz in (14_125_000, 14_025_000) * 2:
        r.dial(hz)
        assert r.pictures(60)[0] < quiet + 6 and r.moved > r.at - 60 * 480


def test_the_relays_are_told_the_same():
    told = {}
    for stock in (True, False):
        r = Tuner(stock)
        r.words = []
        for act in (lambda: r.tuner(True), lambda: r.dial(14_125_000), lambda: r.dial(14_225_000), lambda: r.dial(7_025_000),
                    lambda: r.tuner(False), lambda: r.dial(14_025_000), lambda: r.key(0xFF, True), lambda: r.key(0, False)):
            act(), r.passes(8)
            r.words = r.words + [None]
        told[stock] = r.words
    assert told[False] == told[True]
    assert {0x840000, 0x840035, 0x841235, 0xC41235, 0xC41031} < set(told[True])


def test_only_muted_if_a_relay_of_the_tuner_moves():
    r = Tuner(False)
    r.passes(20)

    def muted(act):
        act()
        r.log.clear()
        r.passes(12)
        return sum(row[2] > 0 for row in r.log)

    assert muted(lambda: r.tuner(True)) in (79, 80)                # stock's 53 ms
    assert muted(lambda: r.dial(14_099_990)) == 0                  # the same 100 kHz
    assert muted(lambda: r.dial(14_100_010)) in (79, 80)
    assert muted(lambda: r.dial(14_200_010)) == 0                  # the same tuning saved there
    assert muted(lambda: r.tuner(False)) in (79, 80)
    assert muted(lambda: r.dial(7_025_000)) == 0                   # another band, which only moves the band filter
    assert muted(lambda: r.tuner(True)) == 0                       # nothing saved for it: no relay moves
    assert muted(lambda: None) == 0


def test_the_sound_is_back_after_the_tuner():
    """And not too loud: a jolt used to upset the AGC and the balance of I and Q."""
    r = Tuner(False)
    r.stations = [(1e-4, 700)]
    r.passes(40)
    before, r.jolted = level(r.log[-150:]), LARGE
    r.tuner(True)
    r.passes(9)
    r.log.clear(), r.passes(20)
    assert abs(level(r.log[:75]) - before) < 3 and abs(level(r.log[-75:]) - before) < 1


def test_the_meter_does_not_jump_with_the_tuner():
    r = Tuner(False)
    r.passes(60)
    r.log.clear(), r.passes(40)
    before, r.jolted = max(row[4] for row in r.log), LARGE
    for n, r.late in enumerate((2, 9)):
        r.log.clear(), r.tuner(not n & 1), r.passes(50)
        assert max(row[4] for row in r.log) <= before + 2


def test_how_long_the_picture_waits():
    """Until a station shows that was not there before. After the tuner it waits longer, but only that once."""
    def wait(r, act):
        side = r.stations[0][1] if r.stations else 3000
        r.stations = [(1e-4, -side)]
        act()
        start = max([r.at - 480] + [round(row[0] * 48) for row in r.log if row[1]])
        while True:
            r.passes(1)
            picture = np.frombuffer(r.read(PIXELS, 320), "<u2").astype(int)
            if (picture[85:] if side < 0 else picture[:75]).max() > 10:
                return (r.at - start) / 48

    def transmit():
        r.log.clear(), r.key(0xFF, True), r.passes(3), r.key(0, False)

    waits = {}
    for tuner in (False, True):
        r = Tuner(False)
        r.passes(60)
        if tuner:
            assert 250 < wait(r, lambda: r.tuner(True)) < 350
            r.passes(60)
        waits[tuner] = wait(r, transmit), wait(r, transmit)
        if tuner:
            r.passes(60), r.tuner(False), r.passes(1), wait(r, transmit)                                  # the key goes down in the mute
            r.passes(60)
            waits["again"] = wait(r, transmit),
    assert max(sum(waits.values(), ())) < 150


def test_the_tuner_does_not_mute_a_transmission_or_shorten_the_mute_at_power_on():
    r = Tuner(False)
    old = r.words[-1]
    for transmitting, muted, wanted in ((1, 0, 0), (0, 0, 80), (0, 30, 80), (0, 700, 700), (0, 80, 80)):
        old ^= 0x400000
        r.write(0x20005AE8, bytes([transmitting])), r.write(MUTED, muted)
        r.call(RELAYS, old)
        assert r.word(MUTED) == wanted and r.words[-1] == old


def test_the_key_is_as_quick_right_after_the_tuner():
    delay = {}
    for stock in (True, False):
        r = Tuner(stock)
        r.passes(20)
        r.tuner(True), r.passes(1)
        r.key(0xFF, True)
        start = r.at
        while not r.transmitting:
            r.passes(1)
            assert r.at - start < 48000
        delay[stock] = r.at - start
    assert delay[False] == delay[True]


@pytest.mark.parametrize("mode", [USB, CW])
def test_what_our_code_costs_in_every_block(mode):
    """The audio interrupt has 0.67 ms, and stock needs more than half of it. Ours took 6,500 instructions up to V1.149, with all of our filters
    switched off, and 4,600 since then."""
    r, count = Radio(mode=mode).ready(), [0]
    first = g90fw.BASE + len(build("main")[0])
    blocks = [0, 0]
    r.u.hook_add(UC_HOOK_CODE, lambda *_: blocks.__setitem__(0, 1), begin=0x0800880C, end=0x0800880C)
    r.u.hook_add(UC_HOOK_CODE, lambda *_: count.__setitem__(0, count[0] + blocks[0]), begin=first, end=first + 0x10000)
    for _ in range(24):
        blocks[0] = 0
        r.block()
        blocks[1] += 1
    assert 2000 < count[0] / blocks[1] < 5000
