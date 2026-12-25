"""Voice messages: recorded from the microphone, kept in the flash and sent by the whole emulated main unit; then the head's page and keys."""
import functools
import itertools
import struct
import time

import numpy as np
import pytest
import test_settle
from emu import RUNNING, SETTINGS, STOP as END, UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_SP, UC_HOOK_MEM_WRITE, Head
from screen import LARGE, SMALL, text
from test_keyer import FLASH, HEAD, MAIN, edit, saved, store
from test_limiter import Sender, voice
from test_settle import AM, CW, FM, USB, Radio
from unicorn import UC_HOOK_MEM_READ

LSB, L_D, U_D = 0, 1, 3
LOOK, SEND, RECORD, STOP, HEAR, SAVE, DELETE = range(7)
TALK = RECORD | 8                                                # with the microphone's key
NOTHING, SAVED, UNSAVED, RECORDS, PLAYS, WRITES, FAILED, STRANGE = range(8)
SECTORS, SIZE, ROOM, STATE = 0x08080000, 0x20000, 0x10000000, 0x2002E000
CONTROLLER, REPLY = 0x40023C00, 0x2000D7F8
AT, SAMPLES, LOUDEST = STATE + 24, STATE + 32, STATE + 36      # of voice-main's: samples so far, of the recording; the loudest of them
RATE, FULL = 48000, 0.75
MIC_KEY = 0x400                                                  # in the head's word of the keys that are down
PTT = 0x20                                                       # PC13, as `paddle` has the pins from 8 on


class Flash:
    """The controller and the memory behind it. Anything the real one would not take is an error here."""
    def __init__(self, machine, kb=1024, options=0x0FFFAAED):
        self.m, self.erased, self.words, self.keys, self.locked = machine, [], 0, [], True
        self.control, self.status, self.fail, self.broken = 0, 0, None, 0
        self.m.write(0x1FFF7A20, struct.pack("<2H", 0, kb)), self.m.write(CONTROLLER + 0x14, options), self.m.write(CONTROLLER, 0x705)
        self.m.write(CONTROLLER + 0x10, 0x80000000), self.m.write(CONTROLLER + 0xC, 0)
        self.m.u.hook_add(UC_HOOK_MEM_WRITE, self.registers, begin=CONTROLLER, end=CONTROLLER + 0x17)
        self.m.u.hook_add(UC_HOOK_MEM_WRITE, self.program, begin=0x08000000, end=0x080FFFFF)
        self.m.u.hook_add(UC_HOOK_MEM_READ, self.read, begin=CONTROLLER, end=CONTROLLER + 0x17)

    def read(self, uc, access, at, *_):
        if at == CONTROLLER + 0xC:
            self.m.write(at, self.status)
            if self.broken:
                self.m.write(self.broken, 0x12345678)
        elif at == CONTROLLER + 0x10:
            self.m.write(at, self.control | self.locked << 31)

    def registers(self, uc, access, at, size, value, _):
        value &= 0xFFFFFFFF
        at -= CONTROLLER
        assert size == 4 and at in (0, 4, 0xC, 0x10)
        if at == 0:
            assert value & ~0x1800 | 0x400 == 0x705
        elif at == 4:
            self.keys = (self.keys + [value])[-2:]
            self.locked = self.locked and self.keys != [0x45670123, 0xCDEF89AB]
        elif at == 0xC:
            self.status &= ~value
        else:
            assert not self.locked
            self.locked, self.control = bool(value >> 31), value & 0x7FFFFFFF & ~(1 << 16)
            if value & 1 << 16:
                sector = value >> 3 & 15
                assert value & ~(0xF << 3) == 0x10202 and 8 <= sector <= 11
                if self.fail != "erase":
                    self.m.write(0x08000000 + sector * SIZE - 0x80000, b"\xff" * SIZE)
                self.erased.append(sector)

    def program(self, uc, access, at, size, value, _):
        assert size == 4 and at % 4 == 0 and at >= SECTORS and not self.locked and self.control == 0x201
        old = self.m.word(at) & 0xFFFFFFFF
        assert old == 0xFFFFFFFF, "written twice"
        self.words += 1
        self.broken = at if self.fail == self.words else self.broken           # as if this cell were worn out


class Station(Sender):
    """Somebody speaks into its microphone all the time: self.mic, or silence. say() is what the head does."""
    speech, spoken, out, lost = None, 0, [], False

    def block(self):
        self.mic = np.zeros(32) if self.speech is None else self.speech[self.spoken:self.spoken + 32]
        self.mic = np.concatenate([self.mic, np.zeros(32 - len(self.mic))])
        self.spoken += 32
        self.position = 0
        super().block()
        raw = np.frombuffer(self.read(self.BUFFERS[0], 256), "<u4")
        self.out.append((raw >> 16 | raw << 16).astype("<u4").view("<i4").reshape(-1, 2) / 2**31)              # sidetone, received audio

    def antenna(self, n):                                        # called first: now the microphone's buffer can be filled for receiving, too
        z = super().antenna(n)
        self.pending = True
        return z

    def write(self, at, data):
        if getattr(self, "pending", False) and at == self.BUFFERS[1]:
            self.pending = False
            x = np.clip(np.stack([self.mic, self.mic], 1).ravel() * 2**31, -2**31, 2**31 - 1).astype(np.int64) & 0xFFFFFFFF
            data = (x >> 16 | (x & 0xFFFF) << 16).astype("<u4").tobytes()
        super().write(at, data)

    def say(self, action, n=0, pause=0, number=None):
        self.count = self.count % 7 + 1 if number is None else self.count           # the head never takes the last number again
        self.number = self.count if number is None else number
        word = self.number << 29 | 29 << 24 | n << 6 | action << 8 | pause << 11
        struct.pack_into("<I", self.settings, 0x58, word if self.number else 0)

    @property
    def answer(self):
        word = self.word(REPLY)
        assert word & 1 << 27 and word & 7 == self.number
        return word >> 4 & 7, (word >> 7 & 255) / 10, word >> 15 & 15, bool(word & 8)        # state, seconds, level, busy

    def talks(self, speech, seconds=0.0):
        """With the microphone's key. What is sent."""
        self.sent, self.paddle, self.speech, self.spoken = [], PTT, None, 0
        self.until(lambda: self.transmitting), self.passes(7)
        self.speech, self.spoken = speech, 0
        self.until(lambda: self.spoken >= len(speech) + seconds * RATE)
        self.speech, self.paddle = None, 0
        self.until(lambda: not self.transmitting)
        return self.on_air()

    def passes(self, n=1, ms=10, settings=True):
        super().passes(n, ms, settings and not self.lost)
        self.write(0x2000D752, bytes([self.lost]))               # the link's own 1 ms code does not run here

    def on_air(self):
        return np.concatenate([z for z, _, on in self.sent if on])

    def send(self, n=0):
        self.sent, self.out = [], []
        self.say(SEND, n), self.passes(3)
        assert self.answer[3]
        self.until(lambda: not self.answer[3])
        self.say(LOOK, number=0)
        self.until(lambda: not self.transmitting)
        return self.on_air()

    @property
    def requests(self):
        return self.word(0x2000BCA4)

    def switch(self, what, on=True):
        """The microphone's key, a lever of the paddle, the socket on the back; or leave the band, change to CW, lose the link."""
        if what in ("left", "right", "socket"):
            bit = {"left": 1, "right": 2, "socket": PTT}[what]
            self.paddle = self.paddle & ~bit | bit * on
        elif what == "mode":
            self.settings[9] = CW if on else USB
        elif what == "link":
            self.lost = on
        else:
            word, bits = struct.unpack_from("<I", self.settings, 0x24)[0], {"key": 0x80, "band": 0x30000}[what]
            struct.pack_into("<I", self.settings, 0x24, word | bits if on != (what == "band") else word & ~bits)

    def until(self, done, limit=2000):
        for n in range(limit):
            if done():
                return n
            self.passes(1)
        assert False, "it takes too long"

    def record(self, speech, n=0, save=True):
        self.say(LOOK, n), self.passes(3)
        self.say(RECORD, n), self.passes(3)
        self.until(lambda: self.answer[1] > 0)
        self.speech, self.spoken = speech, 0
        self.until(lambda: self.spoken >= len(speech))
        self.speech = None
        self.passes(16)
        self.say(STOP, n), self.passes(3)
        if save:
            self.say(SAVE, n), self.passes(3)
            self.until(lambda: not self.answer[3])
        return self.answer


@functools.cache
def _ready(names, mode, freq):
    r = Station.__new__(Station)
    r.zero = (0, 0)
    keep, test_settle.MAIN = test_settle.MAIN, names
    try:
        Radio.__init__(r, mode=mode, edges=(4, 54) if mode < AM else (2, 80))
    finally:
        test_settle.MAIN = keep
    r.u.mem_map(ROOM, 0x10000), r.u.mem_map(0x1FFF7000, 0x1000)
    r.flash = Flash(r)
    struct.pack_into("<I", r.settings, 4, freq)
    struct.pack_into("<I", r.settings, 0x24, struct.unpack_from("<I", r.settings, 0x24)[0] | 1 << 17)
    struct.pack_into("<I", r.settings, 0x58, 0)
    r.settings[0x2C] = 20
    r.ready()
    r.first = r.at, r.since
    raw = np.frombuffer(r.read(r.BUFFERS[2], 256), "<u4")
    r.zero = ((raw >> 16 | raw << 16).astype("<u4").view("<i4").reshape(-1, 2) / 2**31)[0]
    return r


def station(mode=USB, names=MAIN, freq=14_225_000):
    """Receiving for a while, with empty flash and whatever in the extra RAM."""
    r = _ready(names, mode, freq)
    r.write(0x20000000, r.saved[0]), r.u.context_restore(r.saved[1])
    r.settings[:] = r.saved[2]
    r.write(ROOM, np.random.default_rng(7).bytes(0x10000)), r.write(SECTORS, b"\xff" * 4 * SIZE)
    r.write(STATE, np.random.default_rng(8).bytes(0x400)), r.write(0x40023830, r.word(0x40023830) & ~(1 << 20))
    r.log, r.out, r.half, r.jolt, r.stations, (r.at, r.since) = [], [], 0, None, [], r.first
    r.noise, r.speech, r.spoken, r.sent, r.number, r.count, r.paddle, r.volts, r.lost = np.random.default_rng(1), None, 0, None, 0, 0, 0, 0, False
    f = r.flash
    f.erased, f.words, f.fail, f.broken, f.keys, f.locked, f.control, f.status = [], 0, None, 0, [], True, 0, 0
    r.write(0x1FFF7A20, struct.pack("<2H", 0, 1024)), r.write(CONTROLLER + 0x14, 0x0FFFAAED)
    r.passes(2)
    return r


SPEECH = voice(2, ((0.8, 1.1),)).real * 0.3


def whistle(hz, samples):
    return np.sin(2 * np.pi * hz * np.arange(samples) / RATE)



def bands(z):
    """The level in dB of every 500 Hz, from -4 to 4 kHz."""
    whole = sum(np.abs(np.fft.fft(z[i:i + 4096] * np.hanning(4096))) ** 2 for i in range(0, len(z) - 4096, 2048))
    f = np.fft.fftfreq(4096, 1 / RATE)
    return np.array([10 * np.log10(whole[(f >= a) & (f < a + 500)].sum()) for a in range(-4000, 4000, 500)])


def outline(z):
    """The level of every 10 ms, without what is 40 dB below the loudest."""
    p = np.convolve(np.abs(z) ** 2, np.ones(1920) / 1920, "same")[::480]
    return 10 * np.log10(p + p.max() * 1e-4)


def alike(a, b, level=True):
    """How much the outlines of two recordings differ, in dB, where they fit best; level: does it matter which one is louder?"""
    a, b, found = outline(a if level else a / np.abs(a).max()), outline(b if level else b / np.abs(b).max()), []
    for shift in range(-60, 60):
        x, y = a[max(0, shift):], b[max(0, -shift):]
        n = min(len(x), len(y))
        if n > 0.8 * min(len(a), len(b)):
            found.append(np.sqrt(np.mean((x[:n] - y[:n]) ** 2)))
    return min(found)


# ---- sending ----

@pytest.mark.parametrize("mode", [LSB, USB, AM, FM])
def test_a_message_goes_on_the_air_like_live_speech(mode):
    r = station(mode, freq=29_600_000 if mode == FM else 14_225_000)
    r.talks(SPEECH[:24000])                                      # stock's power control has to find its gain after power-on, for both
    live = r.talks(SPEECH)
    state, seconds, _, busy = r.record(SPEECH)
    assert (state, busy) == (SAVED, False) and abs(seconds - len(SPEECH) / RATE) < 0.25
    for _ in range(2):                                           # as often as you like
        sent = r.send()
        a, b = bands(live), bands(sent)
        heard = a > a.max() - 30
        assert heard.sum() >= 4 and np.abs(a - b)[heard].max() < 2
        assert alike(live, sent) < 1.5 and 0.85 < np.abs(sent).max() / np.abs(live).max() < 1.15
        assert abs(len(sent) - len(SPEECH)) < 0.4 * RATE
    assert r.flash.erased == []                                  # it was empty: nothing to erase


def test_one_hears_what_is_sent():
    """At the level and with the volume of the sidetone. The receiver is off, as always when transmitting."""
    r = station()
    r.record(SPEECH)
    r.send()
    out = np.concatenate(r.out)
    assert 0.3 < np.abs(out[:, 0]).max() / 0.005 < 0.7           # the sidetone has 0.005, if it is not a soft one
    assert alike(out[:, 0], SPEECH, level=False) < 2


STOPS = {"key": 80, "left": 30, "right": 30, "socket": 30, "band": 40, "mode": 40, "link": 40, "button": 40}


@pytest.fixture(scope="module")
def recorded():
    """The contents of the flash with a message of 2 s in it."""
    r = station()
    r.record(SPEECH)
    return r.read(SECTORS, 4 * SIZE)


@pytest.mark.parametrize("what", STOPS)
def test_a_message_stops_at_once(recorded, what):
    r = station()
    r.write(SECTORS, recorded)
    r.sent = []
    r.say(SEND, pause=2), r.passes(30)
    assert r.transmitting and r.answer[3] and r.requests & 0x40
    if what == "button":
        r.say(0, number=0)
    else:
        r.switch(what)
    live = what in ("key", "socket")
    if live:
        r.speech, r.spoken = whistle(1250, 48000) * 0.2, 0
    r.until(lambda: not (r.requests & 0x40 if what == "button" else r.answer[3]), STOPS[what] // 10)
    r.passes(3)
    assert r.transmitting == (live or what in ("left", "right"))             # stock keys the transmitter in this mode, too
    if live:                                                     # and there is no gap
        first = next(i for i, row in enumerate(r.sent) if row[2])
        assert all(row[2] for row in r.sent[first:])
        r.sent = []
        r.passes(20)
        z = r.on_air()
        assert bands(z).argmax() == 5 and bands(z)[5] > np.delete(bands(z), 5).max() + 25      # that is what one says now
    if what != "button":
        r.switch(what, False)
        r.passes(5)
        assert not r.answer[3] and not r.requests & 0x40
    r.passes(120)                                                # nor does it come again
    assert not r.transmitting and not r.requests & 0x40


def test_what_is_down_already_does_not_stop_it(recorded):
    """A straight key that rests on its contact, or a socket that is wired to ground, and is then let go."""
    r = station()
    r.write(SECTORS, recorded)
    r.switch("left"), r.passes(5)
    r.say(SEND), r.passes(20)
    assert r.answer[3] and r.transmitting
    r.switch("left", False), r.passes(5)
    assert r.answer[3]
    r.switch("left"), r.passes(3)
    assert not r.answer[3]


def test_the_microphone_key_was_down_first(recorded):
    """Then the message goes out, and after it what one says."""
    r = station()
    r.write(SECTORS, recorded)
    r.switch("key"), r.passes(15)
    r.speech, r.spoken = whistle(1250, 10**6) * 0.2, 0
    r.say(SEND), r.passes(3)
    r.until(lambda: not r.answer[3])
    r.passes(5)
    r.sent = []
    r.passes(20)
    assert all(on for _, _, on in r.sent) and bands(r.on_air()).argmax() == 5


def test_it_repeats_after_the_pause(recorded):
    r = station()
    r.write(SECTORS, recorded)
    r.say(SEND, pause=3)
    on = []
    while len(on) < 900 and sum(b and not a for a, b in zip(on, on[1:])) < 2:
        r.passes(1)
        on.append(r.transmitting)
    first, off, again = on.index(True), on.index(False, on.index(True)), len(on) - 1
    assert 140 <= again - off <= 160                             # 1.5 s
    assert abs(off - first - 100 * len(SPEECH) / RATE) < 40
    r.say(0, number=0), r.passes(3)
    assert not r.transmitting


@pytest.mark.parametrize("what", ["left", "key", "voice"])
def test_one_can_answer_during_the_pause(recorded, what):
    r = station()
    r.write(SECTORS, recorded)
    word, = struct.unpack_from("<I", r.settings, 0x24)
    struct.pack_into("<2I", r.settings, 0x24, word | 1 << 19, 60 | 5 << 14)                    # VOX is on
    r.say(SEND, pause=4), r.passes(10)
    r.until(lambda: not r.transmitting)
    r.passes(30)
    assert r.answer[3]
    if what == "voice":
        r.speech, r.spoken = whistle(500, 24000) * 0.3, 0
    else:
        r.switch(what), r.passes(5), r.switch(what, False)
    r.passes(20)
    assert not r.answer[3] and r.transmitting == (what == "voice")
    r.passes(250)
    assert not r.transmitting


def test_vox_does_not_listen_to_the_message(recorded):
    """The microphone hears the loudspeaker. With VOX on, that would keep the transmitter on after the message."""
    r = station()
    r.write(SECTORS, recorded)
    word, = struct.unpack_from("<I", r.settings, 0x24)
    struct.pack_into("<2I", r.settings, 0x24, word | 1 << 19, 60 | 20 << 14)
    r.passes(5)
    r.speech, r.spoken = whistle(700, 9600) * 0.3, 0                # it does work
    r.passes(15)
    assert r.transmitting
    r.until(lambda: not r.transmitting)
    r.speech, r.spoken = whistle(700, len(SPEECH)) * 0.3, 0
    r.sent = []
    r.say(SEND), r.passes(3)
    r.until(lambda: not r.answer[3] or r.spoken >= len(SPEECH))
    r.speech = None
    r.until(lambda: not r.answer[3])
    r.passes(3)
    assert not r.transmitting


@pytest.mark.parametrize("mode", [CW, 5, L_D, U_D])
def test_only_in_the_voice_modes(recorded, mode):
    r = station()
    r.write(SECTORS, recorded)
    r.settings[9] = mode
    r.passes(3), r.say(SEND), r.passes(20)
    assert not r.transmitting and not r.answer[3] and not r.requests & 0x40


# ---- recording ----

def test_nothing_is_sent_and_nothing_heard_while_recording():
    r = station()
    r.stations = [(0.01, -1000)]
    r.passes(5)
    assert np.abs(r.out[-1][:, 1]).max() > 1e-4
    r.sent = []
    r.say(RECORD), r.passes(3)
    r.out, r.speech, r.spoken = [], SPEECH, 0
    loud = []
    for _ in range(75):
        r.passes(1)
        loud.append(r.answer[2])
    assert 10 <= max(loud) <= 13                                 # it peaks at -12 dB
    assert r.answer[0] == RECORDS and r.answer[3] and 0.3 < r.answer[1] < 0.6
    assert not np.concatenate(r.out).any() and not any(on for _, _, on in r.sent)
    r.say(STOP), r.passes(4)
    assert r.answer[0] == UNSAVED
    r.say(0, number=0), r.passes(4)
    assert np.abs(r.out[-1][:, 1]).max() > 1e-4 and not r.requests & 0x40
    r.say(LOOK), r.passes(3)
    assert r.answer[:2] == (NOTHING, 0)                          # without SAVE it is gone


def test_listening_to_it():
    """Out of the loudspeaker, through the volume control, like a station. Before and after it is saved."""
    r = station()
    r.record(SPEECH, save=False)
    heard = []
    for action in (HEAR, SAVE, HEAR):
        r.out, r.sent = [], []
        r.say(action), r.passes(3)
        assert r.answer[0] == (PLAYS if action == HEAR else WRITES) and r.answer[3]
        r.until(lambda: not r.answer[3])
        if action == HEAR:
            heard.append(np.concatenate(r.out)[:, 1])
        assert not any(on for _, _, on in r.sent)
    assert all(alike(h, SPEECH, level=False) < 2 for h in heard)
    n = min(map(len, heard))
    assert np.abs(heard[0][:n]).max() == np.abs(heard[1][:n]).max() > 1e-3
    r.say(HEAR), r.passes(20)
    assert r.answer[0] == PLAYS
    r.say(STOP), r.passes(3)
    assert r.answer[0] == SAVED


def loudness(x):
    """dB, weighted like the ear (A), of the louder half of the 50 ms pieces."""
    f = np.fft.rfftfreq(len(x), 1 / RATE) ** 2 + 1e-9
    ear = 12194**2 * f**2 / ((f + 20.6**2) * np.sqrt((f + 107.7**2) * (f + 737.9**2)) * (f + 12194**2))
    y = np.fft.irfft(np.fft.rfft(x - x.mean()) * ear, len(x))
    power = np.sort((y[:len(y) // 2400 * 2400].reshape(-1, 2400) ** 2).mean(1))
    return 10 * np.log10(power[len(power) // 2:].mean())


@pytest.fixture(scope="module")
def a_station():
    """The loudness of the same words, received."""
    r = station()
    z, start, antenna = np.conj(voice(2, ((0.8, 1.1),))) * 1e-3, r.at + 4800, r.antenna

    def receive(n):
        k, noise = n - start, antenna(n) + 0j
        said = (k >= 0) & (k < len(z))
        noise[said] += z[k[said]]
        return noise
    r.antenna, r.out = receive, []
    r.passes(210)
    del r.antenna                                                # station() always gives the same one
    return loudness(np.concatenate(r.out)[12000:, 1])


@pytest.mark.parametrize("mic,quieter", [(3, 0), (1, 0), (0.25, 5.4), (0.05, 19.4)])
def test_play_is_as_loud_as_a_station_or_as_much_quieter_as_the_transmitter(a_station, mic, quieter):
    """SPEECH has 0.3 of full scale at its loudest, and 0.14 is enough for full power."""
    r = station()
    r.record(SPEECH * mic, save=False)
    r.out = []
    r.say(HEAR), r.passes(3)
    r.until(lambda: not r.answer[3])
    assert abs(a_station - quieter - loudness(np.concatenate(r.out)[:, 1])) < 1.5


def test_a_recording_ends_by_itself_when_it_is_full():
    r = station()
    r.say(RECORD), r.passes(40)
    at = r.word(AT)
    assert 0 < at < 8000 and r.answer[1] == at // 800 / 10
    r.write(AT, 15 * 8000 - 400)                                 # nearly
    r.speech, r.spoken = whistle(600, 24000) * 0.2, 0
    r.passes(8)
    assert r.answer == (UNSAVED, 15.0, r.answer[2], False) and abs(r.word(LOUDEST) - 0.2 * 32768) < 300
    r.say(SAVE), r.passes(3)
    r.until(lambda: not r.answer[3])
    assert r.answer[:2] == (SAVED, 15.0) and r.flash.words == 15000 + 5


def test_with_the_microphone_key_it_starts_at_once():
    """REC clicks, and that shall not be in it. With PTT somebody speaks already."""
    r = station()
    for pause, least, most in ((0, 0.28, 0.33), (1, 0.04, 0.09)):
        r.say(RECORD, pause=pause), r.passes(80)
        assert r.answer[0] == RECORDS and least <= 0.8 - r.word(AT) / 8000 * 1.0 <= most, pause
        r.say(STOP), r.passes(3)


def test_the_keys_are_not_in_it():
    """One hears them being pressed, right at the start and right before the end. They would be louder than the voice."""
    r = station()
    click = np.random.default_rng(1).normal(size=960) * 0.3
    for _ in range(2):                                           # the second time after the clicks of the first
        r.say(RECORD), r.passes(3)
        r.speech, r.spoken = np.concatenate([np.zeros(960), click, np.zeros(9600), whistle(600, 24000) * 0.02, click, click]), 0
        r.passes(24 + 50 + 4)
        r.say(STOP), r.passes(3)
        assert r.answer[0] == UNSAVED and 0.3 <= r.answer[1] <= 0.4 and abs(r.word(LOUDEST) - 0.02 * 32768) < 40
    r.out = []
    r.say(HEAR), r.passes(3), r.until(lambda: not r.answer[3])
    heard = np.concatenate(r.out)[:, 1]
    assert np.abs(heard).max() < 1.5 * np.abs(heard[len(heard) // 2 - 2400:][:4800]).max()


def test_all_of_it_goes_out_and_without_clicks():
    """It starts when the transmitter is on and stock lets the sound through, softly, and ends softly."""
    r = station()
    r.talks(SPEECH[:24000])
    r.speech, r.spoken = whistle(1000, 10**6) * 0.1, 0
    r.say(RECORD), r.passes(80), r.say(STOP), r.passes(3)
    seconds = r.word(SAMPLES) / 8000
    r.say(SAVE), r.passes(3), r.until(lambda: not r.answer[3])
    z = np.abs(r.send())
    assert z[-1440:].max() < 1e-4 < z[-4800:].max()              # there is time for what is still on its way through the filters
    level = np.convolve(z, np.ones(48) / 48, "same")
    level /= np.median(level[level > level.max() / 2])
    on = np.flatnonzero(level > 0.5)
    assert abs((on[-1] - on[0]) / RATE - (seconds - 0.02)) < 0.01
    for edge in (level[on[0] - 1500:on[0] + 1500], level[on[-1] - 1500:on[-1] + 1500][::-1]):
        assert 0.01 < (np.flatnonzero(edge > 0.9)[0] - np.flatnonzero(edge > 0.1)[0]) / RATE < 0.03


@pytest.mark.parametrize("how", ["ends", "button", "band"])
def test_the_live_microphone_is_never_on_the_air(recorded, how):
    """Not before the message, not in the moment after it until the transmitter is off, and not after it was stopped."""
    r = station()
    r.write(SECTORS, recorded)
    r.write(SECTORS + 20, bytes(1 << 15))                        # its first 8 s: silence
    r.speech, r.spoken, r.sent = whistle(1000, 10**6) * 0.3, 0, []
    r.say(SEND), r.passes(20)
    assert r.transmitting
    if how == "button":
        r.say(0, number=0)
    elif how == "band":
        r.switch("band")
    r.until(lambda: not r.transmitting)
    r.passes(3)
    assert np.abs(r.on_air()).max() < 1e-5


def test_the_meter():
    """In steps of 3 dB from -45, whatever DC the converter adds."""
    r = station()
    r.say(LOOK), r.passes(3)
    for loud in (0, 0.01, 0.1, 0.8):
        r.speech, r.spoken = 0.1 + whistle(800, 24000) * loud, 0
        r.passes(40)
        wanted = 0 if not loud else (20 * np.log10(loud) + 45.2) // 3 + 1
        assert abs(r.answer[2] - wanted) <= (loud > 0), loud


def test_the_extra_ram_has_its_clock():
    r = station()
    r.write(0x40023830, 0x12), r.write(STATE, bytes(4))          # as after power-on, if something had switched it off
    r.passes(1)
    assert r.word(0x40023830) == 0x100012 and r.word(STATE) == 0x564F4943


def test_too_short_is_nothing():
    r = station()
    r.say(RECORD), r.passes(45), r.say(STOP), r.passes(3)        # the key's noise at the end is cut off, too
    assert r.answer[:2] == (NOTHING, 0)


# ---- the flash ----

def test_every_message_has_its_own_place():
    r = station()
    short = [whistle(500 + 300 * n, 24000) * 0.2 for n in range(4)]
    for n in (2, 0, 3, 1):
        before = r.read(SECTORS, 4 * SIZE)
        r.record(short[n], n)
        after = r.read(SECTORS, 4 * SIZE)
        assert before[:n * SIZE] == after[:n * SIZE] and before[(n + 1) * SIZE:] == after[(n + 1) * SIZE:]
    assert r.flash.erased == []
    r.record(whistle(2500, 24000) * 0.2, 2)                         # a new one instead of the old one
    assert r.flash.erased == [10]
    for n, hz in enumerate((500, 800, 2500, 1400)):
        z = r.send(n)[9600:-9600]
        spectrum = np.abs(np.fft.fft(z * np.hanning(len(z))))
        assert abs(abs(np.fft.fftfreq(len(z), 1 / RATE)[spectrum.argmax()]) - hz) < 10
    r.say(DELETE, 1), r.passes(3)
    assert r.answer[0] == WRITES
    r.until(lambda: not r.answer[3])
    assert r.answer[:2] == (NOTHING, 0) and r.read(SECTORS + SIZE, SIZE) == b"\xff" * SIZE and r.flash.erased == [10, 9]
    r.say(LOOK, 3), r.passes(3)
    assert r.answer[0] == SAVED
    r.sent = []
    r.say(SEND, 1), r.passes(10)
    assert r.answer[0] == NOTHING and not r.answer[3] and not r.transmitting


def test_delete_drops_a_new_recording_first(recorded):
    r = station()
    r.write(SECTORS, recorded)
    r.record(whistle(500, 24000) * 0.2, save=False)
    r.say(DELETE), r.passes(5)
    assert r.answer[0] == SAVED and r.answer[1] > 1.5 and r.read(SECTORS, SIZE) == recorded[:SIZE] and not r.flash.erased


def test_something_else_in_that_place_stays():
    r = station()
    other = np.random.default_rng(3).bytes(SIZE)
    for spot in (0, SIZE - 4):                                   # anything counts, wherever it is
        r.write(SECTORS, b"\xff" * SIZE), r.write(SECTORS + spot, other[:4])
        r.say(LOOK), r.passes(5)
        assert r.answer[0] == STRANGE
    r.write(SECTORS, other)
    r.record(whistle(500, 24000) * 0.2)
    assert r.answer[0] == FAILED and r.read(SECTORS, SIZE) == other and not r.flash.erased and not r.flash.words
    r.say(SEND), r.passes(10)
    assert not r.transmitting and r.answer[0] == STRANGE
    r.say(DELETE), r.passes(3)
    r.until(lambda: not r.answer[3])
    assert r.answer[0] == NOTHING and r.flash.erased == [8]


@pytest.mark.parametrize("kb,options,works", [(1024, 0x0FFFAAED, True), (2048, 0x0FFFAAED, True), (2048, 0x4FFFAAED, True), (512, 0x0FFFAAED, False),
                                              (1024, 0x4FFFAAED, False)])
def test_only_on_a_chip_whose_sectors_are_as_expected(kb, options, works):
    """With 1 MB and the option for two banks, sector 8 is a small one somewhere else."""
    r = station()
    r.write(0x1FFF7A20, struct.pack("<2H", 0, kb)), r.write(CONTROLLER + 0x14, options)
    r.record(whistle(500, 24000) * 0.2)
    assert (r.answer[0], bool(r.flash.words)) == ((SAVED, True) if works else (FAILED, False)) and r.flash.locked


def test_a_worn_out_cell_is_noticed():
    r = station()
    r.flash.fail = 300
    r.record(whistle(500, 24000) * 0.2, save=False)
    r.say(SAVE), r.passes(3)
    r.until(lambda: not r.answer[3])
    assert r.answer[0] == FAILED and r.flash.locked
    r.say(HEAR), r.passes(3)
    assert r.answer[0] == PLAYS                                  # it is still there, in RAM
    r.say(STOP), r.passes(3)
    r.say(0, number=0), r.passes(3), r.say(LOOK), r.passes(3)
    assert r.answer[0] == NOTHING                                # half a message is none


def test_the_loudspeaker_is_silent_while_the_processor_waits(recorded):
    """The converter goes on playing the last two blocks for the second or two that an erase takes. And the head knows by then."""
    r = station()
    r.write(SECTORS, recorded)
    r.stations = [(0.01, -1000)]
    r.passes(5)
    seen, now = [], r.flash.registers

    def registers(uc, access, at, size, value, _):
        if at == CONTROLLER + 0x10 and value & 1 << 16:
            seen.append((r.read(0x20001AA8, 0x200), told, r.transmitting))
    r.u.hook_add(UC_HOOK_MEM_WRITE, registers, begin=CONTROLLER, end=CONTROLLER + 0x17), r.u.ctl_flush_tb()
    told = 0
    r.say(DELETE), r.passes(1)
    r.passes(1)
    for _ in range(40):
        r.passes(1)
        told += r.answer[0] == WRITES
        if seen:
            break
    r.u.hook_add(UC_HOOK_MEM_WRITE, now, begin=0, end=0)
    assert seen == [(bytes(0x200), seen[0][1], False)] and seen[0][1] >= 12


# ---- everything else stays as it is ----

BEFORE = tuple(name for name in MAIN if name != "voice-main")


@pytest.mark.parametrize("mode", [USB, CW, AM])
def test_without_a_message_nothing_changes(mode):
    seen = []
    for names in (BEFORE, MAIN):
        r = station(mode, names)
        r.stations = [(0.02, -1000)]
        r.passes(10)
        r.sent = []
        r.speech, r.spoken = SPEECH, 0
        r.switch("key" if mode != CW else "left"), r.passes(30)
        r.switch("key" if mode != CW else "left", False), r.passes(20)
        sent = np.concatenate([z for z, _, _ in r.sent]).tobytes()
        seen.append((np.concatenate(r.out).tobytes(), sent, [on for _, _, on in r.sent], r.word(REPLY)))
    assert seen[0] == seen[1] and any(seen[0][2]) and len(seen[0][0]) > 10000


def test_after_the_page_the_receiver_sounds_as_before():
    r = station()
    r.stations = [(0.02, -1000)]
    r.record(whistle(500, 24000) * 0.2, save=False)
    r.say(0, number=0), r.passes(5)
    assert r.read(STATE + 4, 1) == b"\0" and r.word(REPLY) & 1 << 27 == 0
    before = [r.read(ROOM, 0x100), r.read(STATE, 0x100)]
    r.passes(5)
    assert [r.read(ROOM, 0x100), r.read(STATE, 0x100)] == before          # it does nothing any more


def test_lost_frames_do_no_harm(recorded):
    r = station()
    r.write(SECTORS, recorded)
    r.say(SEND)
    for n in range(40):                                          # the same command arrives again and again: it is sent once
        r.passes(1)
    assert r.transmitting
    r.until(lambda: not r.answer[3])
    r.passes(30)
    assert not r.transmitting and not r.answer[3]


# ---- the head: keys and page ----

PLAY, HEARD, FUNC = 0x20008858, 0x20005680, 0x200071A9
DIAL, FILTER = 0x101, 0x102
K_SAVE, K_REC, K_DEL, K_PLAY, K_QUIT = 0x14, 0x12, 0x11, 0x24, 0x22
SLOT = {1: 0x18, 2: 0x28, 3: 0x48, 4: 0x88}                      # MODE -, MODE +, BAND -, BAND +


class Page:
    """The head with a main unit that only answers. what = (state, tenths of a second, level); script goes on once a millisecond."""
    def __init__(self, mode=USB, freq=14_225_000):
        self.h = Head(*HEAD, mode=mode, freq=freq)
        self.what, self.next, self.commands, self.answers, self.ms = (NOTHING, 0, 0), None, [], True, 0

    def frame(self):
        """What the timer puts into the frame: (number, part, message, action, pause)."""
        page, = self.h.read(PLAY + 4, 1)
        return self.h.read(PLAY + 1, 1)[0], page >> 7, page & 3, page >> 2 & 15

    def answer(self):
        number, _, n, action = self.frame()
        if not self.commands or self.commands[-1][0] != number:
            self.commands.append((number, n, action))
            self.what, self.next = self.next or self.what, None
        if self.answers:
            state, tenths, loud = self.what
            self.h.write(HEARD, number | (state in (RECORDS, PLAYS, WRITES)) << 3 | state << 4 | tenths << 7 | loud << 15 | 1 << 27)

    def open(self, n, script):
        """script yields how many ms to wait."""
        h, wait, steps, wrong = self.h, [1], iter(script), []

        def delay(ms):
            self.ms += 1
            self.answer()
            wait[0] -= 1
            if wait[0] <= 0 and not wrong:
                try:
                    wait[0] = next(steps, 10**4)
                except AssertionError as error:                  # not through the emulator
                    wrong.append(error)
                    self.answers = False
            if wrong:
                h.write(Head.KEYS, K_QUIT if self.ms % 4 < 2 else 0)
        h.write(FUNC, b"\1")
        h.on_delay = lambda ms: None
        h.call(0x0800D2B8), h.write(Head.KEYS, SLOT[n]), h.call(0x0800D2B8)
        h.on_delay = delay
        h.write(Head.KEYS, 0), h.call(0x0800D2B8)
        h.on_delay = lambda ms: None
        if wrong:
            raise wrong[0]
        assert next(steps, None) is None, "the page was left before the end"

    def press(self, key):
        self.h.write(Head.KEYS, key)
        yield 5
        self.h.write(Head.KEYS, 0)
        yield 5

    def shown(self):
        return shown(self.h.lcd)


def shown(picture):
    """(state, repeat, hint, time, pixels of the bright bar and of the dark one, how many lamps of the meter are lit)"""
    def centred(y, letters, font):
        x, width = 80 - letters * font[1] // 2, font[1]
        found = []
        for shift in (0, width // 2):
            try:
                found.append(text(picture, x + shift, y, letters - (shift > 0), font)[0].strip())
            except AssertionError:                               # half a letter
                continue
        assert found
        return found[0]
    bar, lamps = picture[40, 5:155], picture[69, 29:149:8]
    dark = 0x4208
    assert not picture[40, :5].any() and not picture[40, 155:].any()
    return (centred(16, 14, LARGE), centred(84, 20, SMALL), centred(98, 25, SMALL), text(picture, 119, 2, 6, SMALL)[0],
            int(((bar != 0) & (bar != dark)).sum()), int((bar == dark).sum()), int((lamps != dark).sum()))


def test_the_page():
    """Every key does what it says, and the main unit gets each command once."""
    p = Page()
    h = p.h
    h.write(FLASH, b"\xff" * 2048)

    def does(key, *commands, state=None):
        before = len(p.commands)
        p.next = state                                           # with its first answer to the command
        yield from p.press(key)
        assert [c[1:] for c in p.commands[before:]] == [(2, c) for c in commands], (hex(key), p.what)

    def script():
        yield 10
        assert p.commands == [(1, 2, LOOK)] and p.shown()[0] == "EMPTY"
        for key in (K_DEL, K_PLAY, DIAL, FILTER, 0x104):         # there is nothing yet
            yield from does(key)
        yield from does(K_REC, RECORD, state=(RECORDS, 12, 9))
        assert p.shown() == ("RECORDING", "NO REPEAT", "ANY KEY STOPS", " 1.2 s", 12, 0, 9)
        yield from does(K_QUIT, STOP, state=(UNSAVED, 34, 2))    # any key: also this one only stops it
        assert p.shown() == ("NOT SAVED YET", "NO REPEAT", "", " 3.4 s", 34, 0, 2)
        yield from does(K_PLAY, HEAR, state=(PLAYS, 10, 0))
        assert p.shown() == ("PLAYING", "NO REPEAT", "ANY KEY STOPS", " 1.0 s", 10, 24, 0)
        yield from does(K_SAVE, STOP, state=(UNSAVED, 34, 2))
        yield from does(K_DEL, DELETE, state=(NOTHING, 0, 0))    # not saved: no need to ask
        yield from does(K_REC, RECORD, state=(RECORDS, 150, 15))
        assert p.shown()[3:] == ("15.0 s", 150, 0, 15)
        p.what = UNSAVED, 150, 0                                 # full: it has stopped by itself
        yield 5
        yield from does(K_REC, RECORD, state=(RECORDS, 1, 0))    # once more
        yield from does(K_REC, STOP, state=(UNSAVED, 50, 0))
        h.turn("dial", 3), h.turn("filter", 2)
        yield 5
        assert p.shown()[:3] == ("NOT SAVED YET", "REPEAT AFTER 2.5s", "")
        h.turn("dial", 99)
        yield 5
        assert p.shown()[1] == "REPEAT AFTER 30.0s"
        h.turn("dial", -55)
        yield 5
        yield from does(K_SAVE, SAVE, state=(WRITES, 0, 0))
        assert p.shown()[:3] == ("ONE MOMENT", "REPEAT AFTER 2.5s", "")
        yield from does(K_QUIT)                                  # wait
        p.what = SAVED, 50, 0
        yield 405
    p.open(3, script())
    assert h.read(PLAY + 4, 1) == b"\0" == h.read(FUNC, 1)
    assert h.read(FLASH, 328) == store({}, (0, 0, 5, 0))


def holds(p, *commands):
    """The commands since the last time."""
    seen, p.seen = p.commands[getattr(p, "seen", 0):], len(p.commands)
    assert [c[2] for c in seen] == list(commands)


def test_holding_the_microphone_key_records():
    p = Page()
    h = p.h
    h.write(FLASH, b"\xff" * 2048)

    def ptt(down, wait=5):
        h.write(Head.KEYS, MIC_KEY * down)
        yield wait

    def script():
        yield 10
        holds(p, LOOK)
        assert p.shown()[2] == "HOLD PTT AND SPEAK"
        p.next = RECORDS, 1, 9
        yield from ptt(True, 200)
        holds(p, TALK)                                           # once, however long
        assert p.shown()[:3:2] == ("RECORDING", "LET GO TO STOP")
        p.next = UNSAVED, 34, 0
        yield from ptt(False)
        holds(p, STOP)
        p.next = PLAYS, 5, 0
        yield from p.press(K_PLAY)
        holds(p, HEAR)
        p.next = RECORDS, 1, 0                                   # again, right out of listening
        yield from ptt(True)
        holds(p, TALK)
        p.what = UNSAVED, 150, 0                                 # full. The key is still down
        yield 50
        yield from ptt(False)
        holds(p)
        p.next = RECORDS, 1, 0
        yield from ptt(True)
        p.next = UNSAVED, 20, 0
        h.write(Head.KEYS, MIC_KEY | K_QUIT)                     # any key, as with REC
        yield 5
        holds(p, TALK, STOP)
        yield from ptt(True, 50)
        yield from ptt(False)
        holds(p)
        p.next = RECORDS, 1, 0
        yield from p.press(K_REC)
        assert p.shown()[2] == "ANY KEY STOPS"
        p.next = UNSAVED, 20, 0
        yield from p.press(K_REC)
        holds(p, RECORD, STOP)
        p.next = WRITES, 0, 0
        yield from p.press(K_SAVE)
        yield from ptt(True, 50)                                 # too late: the page closes, and waits until the key is up
        p.what = SAVED, 20, 0
        yield 600
        assert h.read(PLAY + 4, 1) == b"\0" and not h.read(SETTINGS + 0x24, 1)[0] & 0x80
        holds(p, SAVE)
        yield from ptt(False)
    p.open(3, script())
    assert not h.read(SETTINGS + 0x24, 1)[0] & 0x80


def test_a_short_press_and_an_early_one():
    p = Page()
    h = p.h
    h.write(FLASH, b"\xff" * 2048)

    def script():
        yield 10
        p.answers = False                                        # the frames take a while
        h.write(Head.KEYS, MIC_KEY)
        yield 20
        h.write(Head.KEYS, 0)
        yield 20
        holds(p, LOOK, TALK, STOP)
        h.write(Head.KEYS, MIC_KEY)
        yield 20
        holds(p)                                                 # the last answer is not in yet
        p.answers, p.next = True, (RECORDS, 1, 0)
        p.answer()
        yield 5
        holds(p, TALK)
        p.next = NOTHING, 0, 0
        h.write(Head.KEYS, 0)
        yield 5
        holds(p, STOP)
        p.what = STRANGE, 0, 0                                   # there REC does nothing, either
        yield 5
        h.write(Head.KEYS, MIC_KEY)
        yield 5
        h.write(Head.KEYS, 0)
        yield 5
        holds(p)
        yield from p.press(K_QUIT)
    p.open(1, script())


def visit(what, *script, voice=(0, 0, 0, 0), texts={}, slot=1):
    """Opens a page with this answer, does this: a key, a number of clicks, a wait in ms or a new answer. Returns the page and the pictures."""
    p, seen = Page(), []
    p.what = what
    p.h.write(FLASH, store(texts, voice))

    def steps():
        yield 10
        seen.append(p.shown())
        for kind, value in script:
            if kind == "key":
                yield from p.press(value)
            elif kind == "dial":
                p.h.turn("dial", value)
                yield 5
            elif kind == "wait":
                yield value
            elif kind == "says":
                p.what = value
                yield 5
            elif kind == "then":
                p.next = value
            elif kind == "silent":
                p.answers = not value
            if kind != "then" and p.h.read(PLAY + 4, 1) != b"\0":              # it is still open
                seen.append(p.shown())
    p.open(slot, steps())
    return p, seen


KEYS = {name: ("key", key) for name, key in (("SAVE", K_SAVE), ("REC", K_REC), ("DEL", K_DEL), ("PLAY", K_PLAY), ("QUIT", K_QUIT))}


def test_only_the_pause():
    texts = {1: ("CQ DE N0CALL", 7), 4: ("73", 0)}
    p, seen = visit((SAVED, 62, 0), ("dial", 4), KEYS["SAVE"], texts=texts, voice=(9, 1, 2, 3), slot=2)
    assert [c[1:] for c in p.commands] == [(1, LOOK)]            # the recording stays where it is
    assert seen[0] == ("SAVED", "REPEAT AFTER 0.5s", "", " 6.2 s", 62, 0, 0) and seen[1][1] == "REPEAT AFTER 2.5s"
    assert p.h.read(FLASH, 328) == store(texts, (9, 5, 2, 3))    # and the CW messages, too
    p, seen = visit((SAVED, 62, 0), ("dial", 4), KEYS["QUIT"], texts=texts, voice=(9, 1, 2, 3), slot=2)
    assert p.h.read(FLASH, 328) == store(texts, (9, 1, 2, 3))


def test_the_cw_editor_keeps_the_pauses():
    h = Head(*HEAD)
    h.write(FLASH, store({1: ("E", 0)}, (9, 1, 60, 3)))
    edit(h, 1, [(K_PLAY, 3), (K_SAVE, 3)])
    assert saved(h, (9, 1, 60, 3))[1] == ("E", 1)


def test_delete_asks_first():
    p, seen = visit((SAVED, 62, 0), KEYS["DEL"], ("wait", 4050), KEYS["DEL"], KEYS["PLAY"], KEYS["PLAY"], KEYS["DEL"], ("then", (WRITES, 62, 0)),
                    KEYS["DEL"], ("says", (NOTHING, 0, 0)), KEYS["QUIT"])
    assert [row[0] for row in seen] == ["SAVED", "DELETE IT?", "SAVED", "DELETE IT?", "SAVED", "SAVED", "DELETE IT?", "ONE MOMENT", "EMPTY"]
    assert seen[1][2] == "PRESS DEL AGAIN" and [c[2] for c in p.commands] == [LOOK, HEAR, HEAR, DELETE]


def test_what_is_not_ours_has_to_be_deleted_first():
    p, seen = visit((STRANGE, 0, 0), KEYS["REC"], KEYS["PLAY"], KEYS["SAVE"], KEYS["DEL"], KEYS["DEL"], KEYS["QUIT"])
    assert seen[0][:3] == ("IN USE", "NO REPEAT", "DEL MAKES ROOM FOR IT") and seen[4][0] == "DELETE IT?"
    assert [c[2] for c in p.commands] == [LOOK, DELETE]


def test_a_recording_that_cannot_be_saved():
    p, seen = visit((UNSAVED, 40, 0), ("then", (WRITES, 40, 0)), KEYS["SAVE"], ("says", (FAILED, 40, 0)), KEYS["PLAY"], KEYS["SAVE"], KEYS["DEL"],
                    KEYS["QUIT"])
    assert [row[0] for row in seen[:3]] == ["NOT SAVED YET", "ONE MOMENT", "FAILED"] and seen[2][2] == "IT IS NOT SAVED"
    assert [c[2] for c in p.commands] == [LOOK, SAVE, HEAR, SAVE, DELETE]           # one can still hear it, and try again


def test_a_pause_that_cannot_be_saved():
    p = Page()
    p.what, p.h.on_delay = (SAVED, 40, 0), None
    p.h.write(FLASH, store({}))
    p.h.stub(0x080054F8, 0x080054F8, lambda *_: p.h.write(FLASH + 100, b"\x55"))                # one of them does not stick
    seen = []

    def script():
        yield 10
        p.h.turn("dial", 1)
        yield 5
        p.h.write(Head.KEYS, K_SAVE)
        yield 3
        seen.append(p.shown()[0])
        p.h.write(Head.KEYS, 0)
    p.open(1, script())
    assert seen == ["FAILED"]


def test_a_main_unit_that_cannot_do_it():
    p, seen = visit((NOTHING, 0, 0), ("silent", True), KEYS["REC"], ("wait", 1000), KEYS["REC"], ("silent", False), ("wait", 5), KEYS["QUIT"])
    assert seen[3][:3] == ("NO ANSWER", "NO REPEAT", "FROM THE MAIN UNIT") and seen[-1][0] == "EMPTY"
    assert [c[2] for c in p.commands] == [LOOK, RECORD]          # without an answer the keys do nothing but QUIT
    p, seen = visit((NOTHING, 0, 0), ("silent", True), KEYS["REC"], KEYS["REC"], ("silent", False), ("wait", 5), KEYS["QUIT"])
    assert [c[2] for c in p.commands] == [LOOK, RECORD]

    p = Page()
    p.answer = lambda: p.h.write(HEARD, p.frame()[0] | 8)        # V1.102 takes it for a CW message, and waits for the rest of it
    seen = []

    def script():
        yield 10
        seen.append(p.shown())
        for key in (K_REC, K_PLAY, K_DEL, K_DEL, K_SAVE):
            before = p.h.read(PLAY, 5)
            yield from p.press(key)
            assert p.h.read(PLAY, 5) == before
        p.h.write(Head.KEYS, K_QUIT)
        yield 5
        p.h.write(Head.KEYS, 0)
    p.open(1, script())
    assert seen[0][:3] == ("OLD MAIN UNIT", "NO REPEAT", "IT NEEDS V1.103, TOO")


@pytest.mark.parametrize("mode", [4, 5, L_D, U_D])
def test_in_other_modes_the_keys_belong_to_cw(mode):
    p = Page(mode=mode)
    p.h.write(FLASH, store({}))

    def script():
        yield 10
        assert text(p.h.lcd, 5, 2, 12, SMALL)[0] == "CW MESSAGE 1" and p.h.read(PLAY + 4, 1) == b"\1"
        yield from p.press(K_QUIT)
    p.answers = False
    p.open(1, script())
    if mode not in (4, 5):
        h = p.h
        h.write(Head.KEYS, SLOT[1]), h.call(0x0800D2B8), h.call(h.syms["send_message"], 1)
        assert h.read(PLAY, 1) == b"\0"


def frame(h):
    """(the word for messages, the flags) as they go to the main unit."""
    h.write(0x20007604, h.read(SETTINGS, 0x60))
    h.call(h.syms["before_crc"])
    return h.word(0x20007604 + 0x58) & 0xFFFFFFFF, h.word(0x20007604 + 0x24) & 0xFFFFFFFF


def test_nothing_can_transmit_while_the_page_is_open():
    h = Head(*HEAD, mode=USB)
    h.write(SETTINGS + 0x24, 0x000300B7)                         # inside a band, and the microphone's key is down
    word, flags = frame(h)
    assert word >> 29 == 0 and flags == 0x300B7
    for action, n in ((LOOK, 0), (RECORD, 3), (DELETE, 1)):
        h.write(PLAY + 1, bytes([5])), h.write(PLAY + 4, bytes([0x80 | action << 2 | n]))
        word, flags = frame(h)
        assert word & ~63 == 5 << 29 | 29 << 24 | action << 8 | n << 6 and flags == 0x37
        assert h.word(SETTINGS + 0x24) == 0x300B7                # only in what is sent
    h.write(PLAY + 4, b"\0")
    assert frame(h)[1] == 0x300B7


@pytest.mark.parametrize("mode", [LSB, USB, AM, FM])
def test_holding_a_key_sends_the_message(mode):
    h = Head(*HEAD, mode=mode, freq=14_225_000)
    h.write(FLASH, store({}, (0, 5, 0, 0))), h.write(HEARD, 0)
    shows = []
    h.stub(0x08009A54, 0x08009A54, lambda ctx, title, what, *_: shows.append((h.text(title), h.text(what))))
    for n, pause in ((1, 0), (2, 5)):
        h.call(h.syms["send_message"], n)
        number = h.read(PLAY + 1, 1)[0]
        for _ in range(3):                                       # again and again
            assert frame(h)[0] & ~63 == number << 29 | 29 << 24 | pause << 11 | SEND << 8 | n - 1 << 6
            h.call(0x0800D2B8)
        h.write(HEARD, number | 8 | SAVED << 4 | 1 << 27), h.call(0x0800D2B8)
        assert h.read(PLAY, 1)[0] == n
        h.write(HEARD, number | SAVED << 4 | 1 << 27), h.call(0x0800D2B8)              # it has finished
        assert h.read(PLAY, 1)[0] == 0 and frame(h)[0] >> 29 == 0
    assert shows == [("VOICE 1", "SEND"), ("VOICE 2", "REPEAT")]


@pytest.mark.parametrize("reply,shown", [(NOTHING << 4 | 1 << 27, "EMPTY"), (STRANGE << 4 | 1 << 27, "EMPTY"), (8, "OLD MAIN"), (0, "OLD MAIN")])
def test_why_it_is_not_sent(reply, shown):
    h = Head(*HEAD, mode=USB, freq=14_225_000)
    h.write(FLASH, store({})), h.write(HEARD, 0)
    shows = []
    h.stub(0x08009A54, 0x08009A54, lambda ctx, title, what, *_: shows.append((h.text(title), h.text(what))))
    h.call(h.syms["send_message"], 3), h.call(0x0800D2B8)
    assert h.read(PLAY, 1) == b"\3"
    h.write(HEARD, h.read(PLAY + 1, 1)[0] | reply), h.call(0x0800D2B8), h.call(0x0800D2B8)
    assert shows == [("VOICE 3", "SEND"), ("VOICE 3", shown)] and h.read(PLAY, 1) == b"\0"
    assert h.word(0x200071BC) == 2000                            # long enough to read


def test_a_cw_message_does_not_care_about_the_answers_of_voice():
    h = Head(*HEAD)
    h.write(FLASH, store({1: ("CQ", 0)})), h.write(HEARD, 0)
    h.call(h.syms["send_message"], 1), h.call(0x0800D2B8)
    h.write(HEARD, h.read(PLAY + 1, 1)[0] | 8), h.call(0x0800D2B8)
    assert h.read(PLAY, 1) == b"\1"


def test_any_key_stops_it():
    h = Head(*HEAD, mode=USB, freq=14_225_000)
    h.write(FLASH, store({}))
    for key in (0x14, 0x41, 0x21):
        h.write(HEARD, 0), h.write(Head.KEYS, SLOT[1]), h.call(0x0800D2B8)
        h.call(h.syms["send_message"], 1), h.write(0x200071C1, b"\1"), h.call(0x0800D2B8)          # as stock does when a key is held
        assert h.read(PLAY, 1) == b"\1"                          # it is still down
        h.write(Head.KEYS, 0), h.call(0x0800D2B8)
        before = h.read(SETTINGS, 0x60)
        h.write(Head.KEYS, key), h.call(0x0800D2B8)
        assert h.read(PLAY, 1) == b"\0" and frame(h)[0] >> 29 == 0
        h.write(Head.KEYS, 0), h.call(0x0800D2B8)
        assert h.read(SETTINGS, 0x60) == before, hex(key)                  # and does nothing else


class Both:
    """All of both units, with the link between them. The page waits in short delays; there the time goes on."""
    def __init__(self, mode=USB, freq=14_225_000):
        self.head, self.main, self.now, self.wire = Head(*HEAD, mode=mode, freq=freq), station(mode, freq=freq), 0, []
        h = self.head
        h.write(FLASH, b"\xff" * 2048), h.write(0x20007601, b"\1"), h.write(0x20007602, b"\0")
        h.returns(0, 0x0800E674, 0x080137FC, 0x08005324)
        h.stub(0x080137D8, 0x080137D8, lambda p, n, *_: self.wire.append((self.now + 9, h.read(p, n))))        # start sending
        h.stub(0x08005308, 0x08005308, lambda flag, *_: flag == 0x2000)                                        # "sent"
        self.at, self.left, self.waits = None, 0, False
        h.on_delay = self.delay

    def delay(self, ms):
        self.waits, self.left = True, ms
        self.head.u.emu_stop()

    def interrupt(self, where):
        u = self.head.u
        before, stack = u.context_save(), u.reg_read(UC_ARM_REG_SP)
        u.reg_write(UC_ARM_REG_SP, (stack if self.at else self.head.stack) - 0x80), u.reg_write(UC_ARM_REG_LR, END | 1)
        RUNNING[u] = time.monotonic()
        u.emu_start(where | 1, END)
        del RUNNING[u]
        assert u.reg_read(UC_ARM_REG_PC) == END
        u.context_restore(before)

    def main_loop(self):
        """The head goes on, until it waits or has gone round once."""
        u = self.head.u
        if self.at is None:
            u.reg_write(UC_ARM_REG_SP, self.head.stack), u.reg_write(UC_ARM_REG_LR, END | 1)
            self.at = 0x0800D2B8
        self.waits = False
        RUNNING[u] = time.monotonic()
        u.emu_start(self.at | 1, END)
        del RUNNING[u]
        self.at = u.reg_read(UC_ARM_REG_LR) & ~1 if self.waits else None

    def run(self, ms):
        for _ in range(ms):
            self.now += 1
            self.interrupt(0x0800F914), self.interrupt(0x0800BFC4)                 # the head's 1 ms code
            while self.wire and self.wire[0][0] <= self.now:
                self.main.settings[:] = self.wire.pop(0)[1][:0x60]
            self.main.run_for(1)
            if self.now % 10 == 0:
                self.main.passes(1, ms=0)
            if self.now % 40 == 0:
                self.head.write(HEARD, self.main.word(REPLY))
            if self.at is None:
                self.left = 10 if self.left <= 0 else self.left
            self.left -= 1
            if self.left <= 0:
                self.main_loop()

    def press(self, key, ms=60):
        self.head.write(Head.KEYS, key)
        self.run(ms)
        self.head.write(Head.KEYS, 0)
        self.run(60)


def test_from_the_key_to_the_antenna():
    """Open the page, record, set a pause, save, send it, and stop it, with all of both units."""
    b = Both()
    head, main = b.head, b.main
    head.write(SETTINGS + 0x2C, b"\x14")                         # 20 W; with the 1 W it starts with, the power control flattens everything
    b.run(300)
    head.write(FUNC, b"\1")
    b.press(SLOT[2]), b.run(250)
    assert shown(head.lcd)[0] == "EMPTY" and main.word(REPLY) >> 4 & 7 == NOTHING
    b.press(K_REC), b.run(400)
    main.speech, main.spoken = SPEECH[:33600], 0
    b.run(700)
    assert shown(head.lcd)[0] == "RECORDING" and shown(head.lcd)[4] >= 5 and not main.transmitting
    main.speech = None
    b.run(150), b.press(K_REC), b.run(100)
    assert shown(head.lcd)[0] == "NOT SAVED YET"
    head.turn("dial", 1), b.run(20)
    assert shown(head.lcd)[1] == "REPEAT AFTER 0.5s"
    b.press(K_SAVE)
    b.run(900)
    assert b.at is None and head.read(PLAY + 4, 1) == b"\0" and head.read(FLASH, 328) == store({}, (0, 1, 0, 0))
    assert main.read(SECTORS + SIZE, 4) != b"\xff" * 4 and not main.transmitting

    main.sent = []
    b.press(SLOT[2], 1150)
    b.run(50)
    assert main.transmitting
    while True:
        times = [[z for z, _, _ in row] for on, row in itertools.groupby(main.sent, lambda row: row[2]) if on]
        if len(times) == 3 and len(times[2]) > 150:              # and 0.1 s of the third time
            break
        assert len(main.sent) < 9000
        b.run(20)
    second = np.concatenate(times[1])                            # the first after power-on starts softly
    b.press(0x41)                                                # any key
    b.run(40)
    assert not main.transmitting and head.read(PLAY, 1) == b"\0"
    b.run(700)
    assert not main.transmitting
    live = main.talks(SPEECH[:33600])
    assert alike(second, live) < 2 and np.abs(second).max() > 0.03


@pytest.mark.parametrize("held", [500, 25])
def test_the_microphone_key_takes_over_from_a_message(held):
    """Its key is on the head, and stock does not look at it while the main unit transmits by itself."""
    b = Both()
    head, main = b.head, b.main
    main.record(SPEECH[:33600], 1)
    main.sent = []
    b.run(300)
    for _ in range(2):                                           # also when it has been done before
        b.press(SLOT[2], 1150)
        b.run(300)
        assert main.transmitting and main.word(REPLY) >> 30 & 1 and not head.read(SETTINGS + 0x24, 1)[0] & 0x80
        main.sent = []
        head.write(Head.KEYS, MIC_KEY)
        b.run(held)
        assert all(on for _, _, on in main.sent) and head.read(PLAY, 1) == b"\0" and head.read(SETTINGS + 0x24, 1)[0] & 0x80          # no gap
        assert held < 100 or main.word(REPLY) >> 30 & 1 == 0
        head.write(Head.KEYS, 0)
        b.run(200)
        assert not main.transmitting and not head.read(SETTINGS + 0x24, 1)[0] & 0x80
        b.run(500)
        assert not main.transmitting


def test_recording_with_the_microphone_key():
    """Hold it, speak, let go, save and send, with all of both units. Nothing is on the air before, whatever is down when the page closes."""
    b = Both()
    head, main = b.head, b.main
    head.write(SETTINGS + 0x2C, b"\x14"), head.write(FLASH, b"\xff" * 2048)
    b.run(300)
    main.sent = []
    head.write(FUNC, b"\1")
    b.press(SLOT[1]), b.run(250)
    head.write(Head.KEYS, MIC_KEY)
    b.run(150)
    main.speech, main.spoken = SPEECH[:33600], 0
    b.run(700)
    assert shown(head.lcd)[0] == "RECORDING" and shown(head.lcd)[2] == "LET GO TO STOP"
    main.speech = None
    b.run(150)
    head.write(Head.KEYS, 0)
    b.run(150)
    assert shown(head.lcd)[0] == "NOT SAVED YET"
    length = main.word(SAMPLES) / 8000
    assert 0.75 < length < 0.9                                   # all of the 0.7 s of speech, and little else
    b.press(K_SAVE)
    head.write(Head.KEYS, MIC_KEY)                               # and it stays down
    b.run(1500)
    assert b.at is not None and not any(on for _, _, on in main.sent)
    head.write(Head.KEYS, 0)
    b.run(300)
    assert b.at is None and head.read(PLAY + 4, 1) == b"\0" and not any(on for _, _, on in main.sent)
    b.press(SLOT[1], 1150), b.run(1200)                          # the first after power-on starts softly
    main.sent = []
    b.press(SLOT[1], 1150), b.run(1200)
    sent = main.on_air()
    assert not main.transmitting and alike(sent, main.talks(SPEECH[:33600])) < 2 and np.abs(sent).max() > 0.03


def test_the_microphone_key_only_stops_a_cw_message():
    """Speech has no place there, and nobody would tell stock about the release."""
    h = Head(*HEAD, mode=CW, freq=14_025_000)
    h.write(FLASH, store({2: ("CQ CQ", 0)}))
    h.write(HEARD, 1 << 30), h.write(Head.KEYS, SLOT[2]), h.call(0x0800D2B8)
    h.call(h.syms["send_message"], 2), h.write(0x200071C1, b"\1"), h.call(0x0800D2B8)
    assert h.read(PLAY, 1) == b"\2"
    h.write(Head.KEYS, 0), h.call(0x0800D2B8)
    h.write(Head.KEYS, MIC_KEY), h.call(0x0800D2B8)
    assert h.read(PLAY, 1) == b"\0" and not h.read(SETTINGS + 0x24, 1)[0] & 0x80


def test_the_microphone_key_during_the_pause():
    b = Both()
    head, main = b.head, b.main
    main.record(SPEECH[:16800], 1)
    head.write(FLASH, store({}, (0, 8, 0, 0)))
    b.run(300)
    b.press(SLOT[2], 1150)
    b.run(700)
    assert not main.transmitting and head.read(PLAY, 1) == b"\2"               # it waits
    head.write(Head.KEYS, MIC_KEY)
    b.run(300)
    assert main.transmitting and head.read(PLAY, 1) == b"\0" and main.word(REPLY) >> 30 & 1 == 0
    head.write(Head.KEYS, 0)
    b.run(200)
    assert not main.transmitting and not head.read(SETTINGS + 0x24, 1)[0] & 0x80
    b.run(5000)
    assert not main.transmitting
