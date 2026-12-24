"""CW Auto Tune: how the main unit finds the station (finder.h, on simulated bands and inside the firmware), and what the head does with it."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, STOP, UC_ARM_REG_LR, UC_ARM_REG_PC, UC_ARM_REG_S0, UC_ARM_REG_SP, UC_HOOK_MEM_WRITE
from test_button import AUTO_TUNE, FLAGS, MW, Desk
from test_cw import FS, OPEN, RECEIVER, TONE, add, host, keying, message, sent, with_noise
from test_keyer import FRAME, MAIN, REPLY, main_unit, tick
from test_notch import AM, CW, CWR, USB
from test_xit import DIAL

SEARCH, ANSWER, ASK, EXTRA = 0x2002CC80, 1 << 27, 4, 0x37
ON_HEAD = 0x20005680                                             # the reply, there


# ---- the finder ----

def search(x, low=-250, high=250, tone=TONE):
    """{found, Hz} every 32 ms; found is -1 as long as there is no answer."""
    x, out = np.ascontiguousarray(x, "<f4"), np.zeros((len(x) // 384, 2), "<i4")
    host().search(tone, low, high, x.ctypes.data, len(x), out.ctypes.data)
    return out


def steady(hz, seconds, level=1.0):
    return level * np.cos(2 * np.pi * (TONE + hz) * np.arange(int(FS * seconds)) / FS)


def right(offset, snr, others=lambda seconds, seed: [], low=-250, high=250, wpm=None, seeds=6, **kw):
    """How often the answer is within 5 Hz of the station, from 1.5 s after it began to send."""
    rows = []
    for seed in range(seeds):
        x = sent(message(seed, 40), wpm or 14 + 4 * seed, seed, offset=offset, lead=1, **kw)
        rows.append(search(with_noise(add(x, *others(len(x) / FS, seed)), snr, seed), low, high)[78:-64])
    rows = np.concatenate(rows)
    return np.mean((rows[:, 0] == 1) & (np.abs(rows[:, 1] - offset) <= 5))


@pytest.mark.parametrize("least,signal", [
    (1, dict(offset=0, snr=20)), (1, dict(offset=37, snr=20)), (1, dict(offset=-240, snr=10)),
    (1, dict(offset=495, snr=20, low=-650, high=900)), (1, dict(offset=-450, snr=20, low=-650, high=900)),
    (1, dict(offset=-160, snr=5)), (0.99, dict(offset=-160, snr=0)), (0.95, dict(offset=120, snr=-3)),
    (1, dict(offset=90, snr=5, wpm=8, seeds=3)), (1, dict(offset=90, snr=5, wpm=40)), (0.9, dict(offset=90, snr=10, fading=20)),
    (0.99, dict(offset=60, snr=10, uneven=0.15))], ids=str)
def test_finds_a_station(least, signal):
    assert right(**signal) >= least


@pytest.mark.parametrize("least,others", [
    (0.99, lambda s, n: [steady(150, s, 10)]), (0.99, lambda s, n: [steady(-140, s, 100)]),        # carriers: 20 and 40 dB louder
    (0.95, lambda s, n: [sent(message(n + 50, 60), 20, n + 9, offset=-200)]),                      # as loud, but further away
    (0.99, lambda s, n: [3 * sent(message(n + 50, 60), 20, n + 9, offset=300)]),                   # louder, but the filter keeps it out
    (0.99, lambda s, n: [30 * sent(message(n + 50, 60), 20, n + 9, offset=300)])],
    ids=["carrier", "loud carrier", "another", "outside", "loud outside"])
def test_prefers_what_is_meant(least, others):
    assert right(50, 15, others) >= least


def test_much_louder_wins_over_near():
    assert right(-200, 15, lambda s, n: [0.1 * sent(message(n + 50, 60), 20, n + 9, offset=20)]) > 0.99


def test_only_noise_is_nothing():
    for seed in range(5):
        rows = search(with_noise(np.zeros(FS * 60), 0, seed), -500, 500)
        assert (rows[:20, 0] <= 0).all() and rows[25:, 0].max() == 0
    assert search(np.zeros(FS * 10))[:, 0].max() == 0


def test_a_carrier_on_its_own_is_better_than_nothing():
    rows = search(with_noise(steady(77, 20), 5))[25:]
    assert (rows[:, 0] == 1).all() and np.abs(rows[:, 1] - 77).max() <= 2


def test_static_crashes():
    def crashes(seconds, seed):
        r, x = np.random.default_rng(seed), np.zeros(int(seconds * FS))
        for at in r.integers(0, len(x) - 600, int(seconds)):
            x[at:at + 600] += 30 * r.normal(size=600) * np.exp(-np.arange(600) / 150)
        return [x]
    assert right(100, 15, crashes) > 0.9


@pytest.mark.parametrize("scale", [1e-6, 1e3])
def test_only_ratios_matter(scale):
    x = with_noise(sent(message(2, 30), 22, offset=-70), 10)
    a, b = search(x * scale)[78:], search(x)[78:]
    assert (a[:, 0] == b[:, 0]).all() and b[:, 0].min() == 1 and np.abs(a[:, 1] - b[:, 1]).max() <= 1         # rounding


# ---- both units, and a band ----

class Band:
    """The head with its keys, the main unit with what it hears, and the link: its real frames one way, answers 11 times a second. The pitch of a
    station is what it is on such a radio: with the dial on it, it is at the CW tone. In CWR a higher frequency has a lower pitch."""

    def __init__(self, stations=(), mode=CW, tone=TONE, names=MAIN, noise=0.02, **kw):
        self.d, self.m = Desk(**{"on_mw": AUTO_TUNE} | kw, mode=mode, pitch=tone), main_unit(*names)
        self.h, self.noise, self.now = self.d.h, np.random.default_rng(1).normal(size=FS * 60) * noise, 0
        self.stations = [(hz, np.resize(key, FS * 60)) for hz, key in stations]
        self.phase = [0.0] * len(self.stations)
        self.ended, self.deaf = 0, False
        h, self.sent = self.h, b""
        h.write(0x20007601, b"\1"), h.write(0x20007602, b"\0")
        h.returns(0, 0x0800E674, 0x080137FC, 0x08005324)
        h.stub(0x080137D8, 0x080137D8, lambda p, n, *_: setattr(self, "sent", h.read(p, n)))                 # start sending
        h.stub(0x08005308, 0x08005308, lambda flag, *_: flag == 0x2000)                                      # "sent"
        while not self.sent:
            self.timer()
        self.m.write(FRAME, self.sent)
        h.on_delay = self.run

    def timer(self):
        """The head's interrupt that sends the frames, every ms, also in the middle of something."""
        u = self.h.u
        was, stack = u.context_save(), u.reg_read(UC_ARM_REG_SP)
        u.reg_write(UC_ARM_REG_SP, (stack or self.h.stack) - 0x100 & ~7), u.reg_write(UC_ARM_REG_LR, STOP | 1)
        u.emu_start(0x0800F914 | 1, STOP)
        u.context_restore(was)

    def pitch(self, hz):
        """Of a frequency on the air, with the settings that the main unit has now."""
        at, rit = struct.unpack_from("<i", self.sent, 4 + 16 * (self.sent[0x36] & 1))[0], struct.unpack_from("<h", self.sent, 0x54)[0]
        away, tone = hz - at - rit, struct.unpack_from("<I", self.sent, 0x50)[0] >> 4 & 0xFFF
        return tone + (away if self.sent[9 + 16 * (self.sent[0x36] & 1)] != CWR else -away)

    def run(self, ms):
        m = self.m
        for _ in range(ms):
            self.now += 1
            self.timer()
            m.write(FRAME, self.sent)
            if self.now % 90 == 0:
                self.h.write(ON_HEAD, m.word(REPLY))
            t = np.arange(12 * self.now, 12 * self.now + 12)
            x = self.noise[t % len(self.noise)].copy()
            for i, (hz, key) in enumerate(self.stations):
                step = 2 * np.pi * self.pitch(hz) / FS
                x += key[t % len(key)] * np.cos(self.phase[i] + step * np.arange(12))
                self.phase[i] += 12 * step
            tick(m)
            for sample in (x * 1e-3).astype("<f4").view("<u4") if not self.deaf else ():
                m.u.reg_write(UC_ARM_REG_S0, int(sample)), m.call("heard")
            m.call("turn")

    def tune(self, key=MW):
        """Hold the button. What the popup says."""
        self.run(150)
        start = self.now
        self.d.hold(key)
        self.took = self.now - start
        return self.h.text(0x20000224 + 0x4C)


def keyed(text="CQ CQ DE N0CALL N0CALL K", wpm=24, seed=1):
    """1 with the key down, soft edges, at 12 kHz."""
    x = np.concatenate([np.full(int(s * FS), float(down)) for down, s in keying(text, wpm, np.random.default_rng(seed))] + [np.zeros(FS // 3)])
    shape = np.hanning(62)
    return np.convolve(x, shape / shape.sum(), "same")


def shows(b, text):
    return (b.d.filter_icon == b.d.popup("CW TUNE", text)).all()


@pytest.mark.parametrize("mode,tone,away", [(CW, 700, 130), (CW, 700, -170), (CWR, 700, 130), (CWR, 700, -170), (CW, 500, 90), (CWR, 1000, -200)])
def test_the_dial_goes_to_the_station(mode, tone, away):
    b = Band([(14_025_000 + away, keyed())], mode=mode, tone=tone)
    b.d.h.write(b.h.word(0x20000014 + 8) + 12, struct.pack("<4i", -250, 250, -250, 250))
    b.run(1500)
    before = b.d.settings
    said = b.tune()
    assert b.d.freq == 14_025_000 + away and said == f"{away:+d} Hz" and shows(b, said)
    after = b.d.settings
    assert before[:4] + before[8:] == after[:4] + after[8:] and b.d.stock == []                    # nothing but the dial
    b.run(1500)
    assert b.tune() == "0 Hz" and b.d.freq == 14_025_000 + away and b.took < 200


def test_to_the_nearest_10_hz():
    b = Band([(14_025_126, keyed())], freq=14_025_003)
    b.run(1500)
    assert b.tune() == "+127 Hz" and b.d.freq == 14_025_130      # the dial was between two steps


def test_with_rit_only_the_receiver_moves():
    b = Band([(14_025_190, keyed())])
    b.d.hold(DIAL), b.d.turn(60), b.d.press(DIAL)
    b.run(1500)
    assert b.d.rit == 60 and b.tune() == "+130 Hz" and b.d.rit == 190 and b.d.freq == 14_025_000 and b.d.xit == 0


def test_xit_is_not_touched():
    b = Band([(14_025_190, keyed())])
    b.h.write(SETTINGS + 0x54, struct.pack("<hh", -30, 2 * 250))
    b.run(1500)
    b.tune()
    assert (b.d.rit, b.d.xit, b.d.freq) == (190, 250, 14_025_000)


def test_rit_has_a_limit():
    b = Band([(14_025_560, keyed())])
    b.h.write(SETTINGS + 0x54, struct.pack("<h", 400))
    b.run(1500)
    before = b.d.settings
    assert b.tune() == "TOO FAR" and shows(b, "TOO FAR") and b.d.settings == before


def test_a_memory_is_tuned_with_rit():
    """Stock does not let the dial move there."""
    b = Band([(14_024_880, keyed())])
    b.h.write(FLAGS, b.h.word(FLAGS) | 0x40)
    b.run(1500)
    assert b.tune() == "-120 Hz" and b.d.rit == -120 and b.d.freq == 14_025_000


def test_nothing_there():
    b = Band()
    b.run(1500)
    before = b.d.settings
    assert b.tune() == "NO SIG" and shows(b, "NO SIG") and b.d.settings == before and b.took < 200


@pytest.mark.parametrize("mode", [USB, AM])
def test_only_in_cw(mode):
    b = Band([(14_025_100, keyed())], mode=mode)
    before = b.d.settings
    assert b.tune() == "CW ONLY" and shows(b, "CW ONLY") and b.d.settings == before and b.took == 0


@pytest.mark.parametrize("case", ["older main unit", "link lost"])
def test_without_an_answer_it_gives_up(case):
    names = tuple(n for n in MAIN if n not in ("decoder-main", "notch-main", "peak-main", "noise-main", "voice-main"))
    b = Band([(14_025_100, keyed())], names=names if case == "older main unit" else MAIN)
    if case == "link lost":
        b.run = lambda ms: setattr(b, "now", b.now + ms)
        b.h.on_delay = b.run
    else:
        b.m.stub(FRAME - 0x100, FRAME - 0x100, lambda *_: 0)
        b.m.syms |= {"heard": 0x0801356C, "turn": 0x0801356C}    # do nothing
    before = b.d.settings
    assert b.tune() == "NO SIG" and b.d.settings == before and b.took == 1500
    assert b.h.read(0x20008875, 1) == b"\0"


def test_right_after_the_dial_has_moved():
    """What was heard before does not count, and the answer comes within the second that the button is held."""
    b = Band([(14_025_100, keyed()), (14_027_050, keyed("TEST DE K1ABC", 20, seed=3))])
    b.run(1500)
    b.h.write(SETTINGS + 4, struct.pack("<I", 14_027_000))
    assert b.tune() == "+50 Hz" and b.d.freq == 14_027_050 and b.took < 900


@pytest.mark.parametrize("at,new,said", [
    (0x54, struct.pack("<h", 150), "-50 Hz"), (9, bytes([CWR]), "+100 Hz"), (0x50, struct.pack("<I", 600 << 4), "+100 Hz")], ids=["RIT", "mode", "tone"])
def test_right_after_something_else_has_moved_the_pitch(at, new, said):
    b = Band([(14_025_100, keyed())])
    b.run(1500)
    b.h.write(SETTINGS + at, new)
    assert b.tune() == said and 500 < b.took < 900


def test_the_editor_and_messages_have_the_word_as_before():
    """The answer is only there while the head asks, and never while the editor is open."""
    b = Band([(14_025_100, keyed())])
    b.run(1500)
    m, plain = b.m, b.m.word(REPLY)
    assert plain & ANSWER == 0
    m.write(FRAME + EXTRA, bytes([ASK])), b.m.call("turn")
    ask = lambda: (tick(m), m.word(REPLY))[1]
    m.write(FRAME + EXTRA, bytes([ASK]))
    answer = ask()
    assert answer & ANSWER and (answer >> 4 & 0x7FF) - 1024 == pytest.approx(100, abs=3) and answer & 15 == plain & 15
    m.write(FRAME + 0x58, struct.pack("<I", 30 << 24))           # the editor is open
    assert ask() & ANSWER == 0
    m.write(FRAME + 0x58, struct.pack("<I", 0)), m.write(FRAME + EXTRA, b"\0")
    assert ask() == plain
    m.write(REPLY, struct.pack("<I", 0xF0000005)), ask()
    assert m.word(REPLY) & 0xFFFFFFFF == 0xF0000000 | plain      # stock's bits stay


def test_our_own_signal_does_not_count():
    """While we transmit nothing is taken in, and the station is still where it was."""
    b = Band([(14_025_100, keyed())])
    b.run(1500)
    b.m.write(0x20005AE8, b"\1")
    b.stations = [(14_025_000, np.full(FS * 60, 30.0))]
    b.run(1000)
    assert b.m.word(RECEIVER) != OPEN
    b.stations = []
    b.m.write(0x20005AE8, b"\0")
    b.phase = []
    b.run(350)
    assert b.tune() == "+100 Hz"


def test_after_transmitting_a_carrier_still_does_not_count():
    """The silence that the decoder gets while we send would make every carrier look like keying."""
    b = Band([(14_025_100, keyed())])
    b.stations.append((14_024_900, np.full(FS * 60, 4 * np.abs(b.stations[0][1]).max())))
    b.phase = [0.0, 0.0]
    b.run(1500)
    b.m.write(0x20005AE8, b"\1")
    b.run(700)
    b.m.write(0x20005AE8, b"\0")
    b.run(400)
    assert b.tune() == "+100 Hz"


def test_recovers_from_nonsense():
    """An overflow somewhere ahead of it, and a main loop that was away."""
    b = Band([(14_025_100, keyed())])
    b.run(300)
    for bits in (0x7F800000, 0x7FC00000):
        b.m.u.reg_write(UC_ARM_REG_S0, bits), b.m.call("heard")
    b.run(300)
    b.m.returns, saved = None, b.m.syms["turn"]
    b.m.syms["turn"] = 0x0801356C
    b.run(700)
    b.m.syms["turn"] = saved
    b.run(1)
    assert b.m.word(SEARCH + 16 + 2048) - b.m.word(SEARCH + 16 + 2052) < 128         # goes on with what is new, not with what it has missed
    b.run(1500)
    assert b.tune() == "+100 Hz"


def test_its_ram_is_its_own():
    b, who = Band([(14_025_100, keyed())]), set()
    b.m.write(0x2002D800, b"\x5a" * 0x800)
    b.m.u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, *_: who.add(uc.reg_read(UC_ARM_REG_PC)), begin=SEARCH, end=0x2002D7FF)
    b.run(800)
    start = b.m.syms["heard"] & ~1
    assert who and all(abs(pc - start) < 0x3000 for pc in who) and set(b.m.read(0x2002D800, 0x800)) == {0x5A}
