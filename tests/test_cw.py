"""The CW decoder: decoder.h, compiled for this computer, on simulated bands, and then inside the firmware."""
import atexit
import ctypes
import functools
import random
import re
import shutil
import struct
import subprocess
import tempfile
from pathlib import Path

import numpy as np
import pytest
import test_keyer
from emu import ROOT, UC_ARM_REG_S0, UC_HOOK_CODE
from test_keyer import CODES, DECODER, FRAME, LINE, MAIN, Line
from test_sidetone import WARM, Ear, choose, ear, samples
from test_volume import Main

FS, TONE = 12000, 700
RECEIVER, STATE, SIDETONE = 0x2000D390, 0x20021000, 0x2000DC2C
OPEN = 0x4F50454E
HOST = """
#include <math.h>
#include <stdlib.h>
#define root sqrtf
#define sine sinf
#define cosine cosf
static char meaning(unsigned code);
#include "%s/patches/prosign.h"
#include "%s/patches/decoder-main/decoder.h"
#include "%s/patches/decoder-main/finder.h"
static struct finder *finder;
static void wide(complex z) { if (finder) collect(finder, z); }
static char meaning(unsigned code)
{
    for (unsigned i = 1; i < 64 && !prosign(code); i++) if (morse[i] == code) return (char)(' ' + i);
    return prosign(code);
}
struct both { struct front f; struct decoder d; };
struct both *start(float tone, float from, float to, unsigned at)
{
    struct both *b = malloc(sizeof *b);
    prepare(&b->d), allow(&b->d, from, to), restart(&b->d, &b->f, tone);
    b->f.in = b->d.done = b->d.read = at;
    for (int i = 0; i < SPEEDS; i++) b->d.path[i].at = at;
    return b;
}
void hear(struct both *b, const float *x, int n, char *out)
{
    for (int i = 0; i < n; i++) {
        received(&b->f, x[i]);
        while (decode(&b->d, &b->f, 0)) {}
        for (; b->d.text.out != b->d.text.in; b->d.text.out++) *out++ = b->d.text.c[b->d.text.out %% TEXT];
    }
    *out = 0;
}
void only_filter(struct both *b, const float *x, int n) { while (n--) received(&b->f, *x++); }
/* Noise, then so often a gap in our own keying that is heard, and then the rest: what comes out of that? */
void again(struct both *b, const float *x, int before, int gaps, int gap, int n, char *out)
{
    for (int i = 0; i < before; i++) { received(&b->f, x[i]); while (decode(&b->d, &b->f, 0)) {} }
    for (; gaps >= 0; gaps--) {
        b->d.text.any = 1;
        for (int i = 0; i < 640 * 24; i++) { received(&b->f, 0); while (decode(&b->d, &b->f, 1)) {} }
        for (int i = 0; gaps && i < gap; i++) { received(&b->f, x[before++]); while (decode(&b->d, &b->f, 0)) {} }
    }
    b->d.text.out = b->d.text.in;
    hear(b, x + before, n - before, out);
}
void search(float tone, float from, float to, const float *x, int n, int *out)       /* out: {found, hz} every 384 samples, 0 = not yet */
{
    static struct finder w;
    struct both *b = start(tone, from, to, 0);
    finder = &w, w.in = w.done = 0, begin(finder);
    for (int i = 0; i < n; i++) {
        received(&b->f, x[i]);
        find(&w, &b->d, from, to);
        if (i %% 384 == 383) *out++ = w.heard < SOON ? -1 : w.found, *out++ = w.hz;
    }
    finder = 0;
    free(b);
}
"""


@functools.cache
def host():
    folder = Path(tempfile.mkdtemp())
    atexit.register(shutil.rmtree, folder)
    (folder / "host.c").write_text(HOST % (ROOT, ROOT, ROOT))
    subprocess.run(["clang", "-O2", "-Wall", "-Wextra", "-Werror", "-shared", "-o", folder / "host.dylib", folder / "host.c", "-lm"], check=True)
    lib = ctypes.CDLL(str(folder / "host.dylib"))
    lib.start.restype, lib.start.argtypes = ctypes.c_void_p, [ctypes.c_float] * 3 + [ctypes.c_uint]
    lib.hear.argtypes = [ctypes.c_void_p, ctypes.c_void_p, ctypes.c_int, ctypes.c_char_p]
    lib.only_filter.argtypes = [ctypes.c_void_p, ctypes.c_void_p, ctypes.c_int]
    lib.again.argtypes = [ctypes.c_void_p] * 2 + [ctypes.c_int] * 4 + [ctypes.c_char_p]
    lib.search.argtypes = [ctypes.c_float] * 3 + [ctypes.c_void_p, ctypes.c_int, ctypes.c_void_p]
    return lib


def decode(audio, tone=TONE, low=-100, high=100, at=0):
    x, out = np.ascontiguousarray(audio, "<f4"), ctypes.create_string_buffer(1000 + len(audio) // 100)
    host().hear(host().start(tone, low, high, at), x.ctypes.data, len(x), out)
    return out.value.decode()


def test_the_samples_that_the_decoder_gets():
    """Two filters make 500 samples a second out of 12000. All of their taps have the samples that belong to them, which a decoder that works does not prove:
    it would not mind if the last four were old ones."""
    source = (ROOT / "patches/decoder-main/decoder.h").read_text()
    first, second = (np.array([float(v) for v in re.findall(r"-?[\d.]+(?:e-?\d+)?(?=f)", re.search(rf"{name}\[.*?\] = {{(.*?)}}", source, re.S)[1])])
                     for name in ("first_half", "second_half"))
    first, second = np.r_[first, first[::-1]], np.r_[second, second[::-1]]
    assert (len(first), len(second)) == (36, 56)
    x = np.random.default_rng(1).standard_normal(4800).astype("<f4")
    both = host().start(TONE, -100, 100, 0)
    host().only_filter(both, x.ctypes.data, len(x))              # the decoder would limit what crackles
    at = 8 * 2 + 4 * 2 + 8 * (36 + 6) + 8 * (56 + 4)             # struct front
    count, = struct.unpack("<I", ctypes.string_at(both + at, 4))
    got = np.frombuffer(ctypes.string_at(both + at + 4, 8 * count), "<c8")
    z = np.r_[np.zeros(35), x * np.exp(-2j * np.pi * TONE / FS * np.arange(len(x)))]
    y = np.r_[np.zeros(55), [first @ z[n:n + 36] for n in range(5, len(x), 6)]]
    want = np.array([second @ y[n:n + 56] for n in range(3, len(x) // 6, 4)])
    assert count == len(want) == 200 and abs(got - want).max() < 5e-5 < 0.1 < abs(want).max()


def errors(sent, printed):
    """How many characters to change, add or remove. Spaces count; those at the ends do not."""
    a, b = sent.strip(), printed.strip()
    row = list(range(len(b) + 1))
    for i, c in enumerate(a, 1):
        last, row = row, [i]
        for j, d in enumerate(b, 1):
            row.append(min(last[j] + 1, row[-1] + 1, last[j - 1] + (c != d)))
    return row[-1]


def keying(text, wpm, rng, uneven=0.0, weight=0.0, spread=1.0):
    """[(down, seconds)]. uneven: relative spread of the lengths; weight: dits added to marks and taken from gaps; spread: of the gaps
    between letters and words."""
    dit, out = 1.2 / wpm, []
    length = lambda n: n * np.exp(rng.normal(0, uneven))
    for word in text.split():
        if out:
            out.append((0, length(7 * spread) * dit))
        for i, c in enumerate(word):
            if i:
                out.append((0, length(3 * spread) * dit))
            for k, e in enumerate(CODES[c]):
                if k:
                    out.append((0, max(0.2, length(1) - weight) * dit))
                out.append((1, (length(1 if e == "." else 3) + weight) * dit))
    return out


def sent(text, wpm=20, seed=1, offset=0.0, drift=0.0, fading=0.0, lead=1.5, tail=2.0, tone=TONE, fs=FS, **kw):
    """A station, 1 with the key down. fading in dB, five seconds from one peak to the next; drift in Hz a second."""
    rng = np.random.default_rng(seed)
    keys = keying(text, wpm, rng, **kw)
    x, t = np.zeros(int(fs * (lead + tail + sum(s for _, s in keys)))), lead
    for down, s in keys:
        if down:
            x[int(t * fs):int((t + s) * fs)] = 1
        t += s
    shape = np.hanning(fs // 200 + 2)
    n = np.arange(len(x)) / fs
    x = np.convolve(x, shape / shape.sum(), "same") * 10 ** (-fading / 40 * (1 - np.cos(2 * np.pi * 0.2 * n + seed)))
    return x * np.cos(2 * np.pi * ((tone + offset) * n + drift * n**2 / 2) + seed)


def with_noise(x, snr, seed=1):
    """snr: dB, a mark against the noise in 500 Hz."""
    return x + np.random.default_rng(seed + 1000).normal(size=len(x)) * np.sqrt(FS / 2 / 500 / 2) * 10 ** (-snr / 20)


def add(x, *others):
    x = x.copy()
    for y in others:
        x[:len(y)] += y[:len(x)]
    return x


WORDS = "CQ DE TEST QRZ TU 73 5NN UR RST 599 NAME IS QTH ANT RIG WX FB OM TNX ES PSE K BK R THE AND WE ARE HOT COLD TEXAS OHIO MAINE".split()


def message(seed, n=70):
    r, text = random.Random(seed), ""
    while len(text) < n:
        call = r.choice(["K", "W", "N", "VE", "DL", "JA", "OH"]) + r.choice("0123456789") + "".join(r.choices("ABCDEFGHIJKLMNOPQRSTUVWXYZ", k=3))
        text += (call if r.random() < 0.35 else r.choice(WORDS)) + " "
    return text.strip()


def rate(seeds=12, snr=15, wpm=None, **kw):
    """Errors in percent of the characters, over several messages at different speeds."""
    wrong = total = 0
    for seed in range(seeds):
        text, speed = message(seed), wpm or 11 + 23 * (seed + 0.5) / seeds
        wrong += errors(text, decode(with_noise(sent(text, speed, seed, **kw), snr, seed)))
        total += len(text)
    return 100 * wrong / total


@pytest.mark.parametrize("most,signal", [
    (0.5, dict(snr=40)),                                         # by machine
    (0.5, dict(snr=15, offset=60)), (0.5, dict(snr=15, offset=-90)),
    (0.5, dict(wpm=8.5, seeds=6)), (1, dict(wpm=42, seeds=6)),
    (0.5, dict(snr=10)), (1, dict(snr=5)), (4, dict(snr=1)),       # weak: stock gives up at none of these, but only by luck
    (0.5, dict(uneven=0.08)), (4, dict(uneven=0.15)),            # by hand
    (3, dict(weight=0.25, uneven=0.05)), (3, dict(weight=-0.2, uneven=0.05)),
    (4, dict(spread=1.6)),                                       # letters far apart
    (1, dict(fading=15)), (1, dict(drift=2, offset=-40)),
], ids=str)
def test_reads_a_station(most, signal):
    assert rate(**signal) <= most


PROSIGNS = "W4XYZ \5 5NN \2 \3 QRZ \4 & \6 DE K1ABC TU \1"


@pytest.mark.parametrize("wpm", [12, 18, 25, 33, 40])
def test_prosigns_are_read_as_one(wpm):
    wrong = sum(errors(PROSIGNS, decode(with_noise(sent(PROSIGNS, wpm, seed, uneven=0.08), 12, seed))) for seed in range(6))
    assert wrong <= 2                                            # a stray E in the noise after it, once at 40 WPM


def test_what_is_longer_than_any_character_is_left_out():
    CODES["*"] = ""
    for code in ("........", "..........", "...---....", "...---..--"):
        CODES["*"] = code
        assert decode(with_noise(sent("DE K1ABC * K1ABC K", 20), 20)).split() == ["DE", "K1ABC", "K1ABC", "K"]


def test_prints_nothing_when_there_is_only_noise():
    assert len(decode(with_noise(np.zeros(FS * 120), 0)).strip()) <= 2
    assert decode(np.zeros(FS * 10)) == ""


def test_a_carrier_is_not_a_station_and_does_not_keep_one_away():
    n = np.arange(FS * 40) / FS
    for offset, level in ((-80, 1), (60, 3), (90, 10)):
        carrier = level * np.cos(2 * np.pi * (TONE + offset) * n)
        text = message(3)
        assert errors(text, decode(with_noise(add(sent(text, 22), carrier), 15))) <= 1
    assert len(decode(with_noise(carrier, 15)).strip()) <= 1


def test_the_stronger_of_two_stations_is_read_and_kept():
    text = message(4)
    for offset in (-90, 80):
        other = 0.3 * sent(message(5, 120), 27, 5, offset=offset, lead=0.7)
        assert errors(text, decode(with_noise(add(sent(text, 20), other), 15))) <= 4


def test_static_crashes_do_little_harm():
    rng, wrong = np.random.default_rng(2), 0
    for seed in range(6):
        text = message(seed)
        x = with_noise(sent(text, 20, seed), 15, seed)
        for at in rng.integers(0, len(x) - 1000, len(x) // FS):
            n = rng.integers(60, 600)
            x[at:at + n] += rng.normal(size=n) * 15 * np.exp(-np.arange(n) / n * 4)
        wrong += errors(text, decode(x))
    assert wrong <= 0.15 * 6 * 70


def test_both_sides_of_a_contact():
    """Other speed, strength and frequency, 0.7 s after each other."""
    overs = ["CQ CQ DE W4XYZ W4XYZ K", "W4XYZ DE JA1ABC JA1ABC K", "JA1ABC UR 599 5NN OHIO BK", "R TU UR 579 73 K"]
    x = [np.zeros(FS)]
    for i, text in enumerate(overs):
        x.append((0.3 if i % 2 else 1) * sent(text, (20, 26)[i % 2], i, offset=(0, -45)[i % 2], lead=0.35, tail=0.35))
    assert errors(" ".join(overs), decode(with_noise(np.concatenate(x + [np.zeros(FS * 2)]), 20))) <= 3


def test_follows_the_attenuator():
    a, b = "CQ CQ DE K1ABC K1ABC", "K1ABC DE W4XYZ UR 599 OHIO"
    for db in (-20, 20):
        x = np.concatenate([with_noise(sent(a, 20, 1, tail=1), 20), 10 ** (db / 20) * with_noise(sent(b, 20, 2, lead=1), 20)])
        assert errors(a + " " + b, decode(x)) <= 4


@pytest.mark.parametrize("scale", [1e-5, 1e4])
def test_only_ratios_matter(scale):
    x = with_noise(sent("CQ DE K1ABC", 20), 20)
    assert decode(x * scale) == decode(x) != ""


def test_stays_inside_the_filter():
    a, b = sent("CQ DE K1ABC", 20, 1, offset=-60), 2 * sent("TEST W4XYZ", 24, 2, offset=70)
    x = with_noise(add(np.concatenate([a, np.zeros(FS)]), b), 20)
    assert errors("CQ DE K1ABC", decode(x, low=-100, high=20)) <= 2
    assert errors("TEST W4XYZ", decode(x, low=-20, high=100)) <= 1


@pytest.mark.parametrize("at", [2**24 - 2048, 2**31 - 2048])       # after 9.3 hours a counter of 1/256 samples would be full
def test_runs_for_days(at):
    x = with_noise(sent(message(6), 25), 20)
    assert decode(x, at=at) == decode(x, at=2**20) and errors(message(6), decode(x, at=at)) <= 4


def after_keying(x, gaps=0, ms=0):
    """What is printed when x begins with 3 s of noise and then we send, with so many gaps of so many ms in which the receiver is on."""
    x, out = np.ascontiguousarray(x, "<f4"), ctypes.create_string_buffer(1000)
    host().again(host().start(TONE, -100, 100, 0), x.ctypes.data, 3 * FS, gaps, ms * 12, len(x), out)
    return out.value.decode()


@pytest.mark.parametrize("ms", [100, 200, 400, 750])
def test_noise_is_still_noise_after_our_own_keying(ms):
    """Half silence in what the noise is measured by made letters of it, up to three times out of four."""
    assert {after_keying(np.random.default_rng(seed).normal(size=9 * FS), 3, ms) for seed in range(60)} == {""}


def test_an_answer_that_comes_at_once():
    for seed in range(20):
        x = sent("N0CALL UR 5NN", 16 + seed % 12, seed, offset=8 * seed - 80, lead=3.05, tail=1.5)
        assert after_keying(with_noise(x, 6, seed)).strip() == "N0CALL UR 5NN"


# ---- in the firmware ----

class Receiver(Main):
    """The main unit from start-up on. It is fed with samples from its own codec, 48 kHz I/Q."""
    watched = False

    def __init__(self, *names, tone=TONE, edges=(450, 950), mode=4):
        super().__init__(*names, mode=mode)
        self.tune(tone, edges)
        self.write(0x20003028, 1)                                # nearly done with the mute at start-up
        self.text = ""

    def tune(self, tone, edges=(450, 950)):
        word = struct.unpack_from("<I", self.settings, 0x50)[0]
        struct.pack_into("<I", self.settings, 0x50, word & ~0xFFF0 | tone << 4)
        self.settings[0xC], self.settings[0xD] = edges[1] // 50 - 1, edges[0] // 50 - 1
        self.passes(2)

    def ring(self):
        """What has been printed since the last time."""
        at, end = self.read(DECODER + 0x17C5, 2)
        self.write(DECODER + 0x17C5, bytes([end]))
        return "".join(chr(self.read(DECODER + 0x1740 + i % 128, 1)[0]) for i in range(at, end + 128 * (end < at)))

    def feed(self, audio, turns=1):
        """A tone of f Hz is what the receiver makes of a signal f Hz below its centre."""
        n = np.arange(len(audio)) / 48000
        analytic = np.fft.ifft(np.fft.fft(audio) * np.where(np.fft.fftfreq(len(audio)) > 0, 2, 0))
        iq = np.conj(analytic) * 1e-3
        iq = iq[:len(n) // 32 * 32]
        raw = (np.stack([iq.real, iq.imag], 1) * 2**31).astype("<i4").view("<u4")
        raw = (raw >> 16 | raw << 16).astype("<u4")
        for i in range(0, len(raw), 32):
            for buffer in self.BUFFERS[1::2]:
                self.write(buffer, raw[i:i + 32].tobytes())
            self.write(0x20001EA8, struct.pack("<4I", *self.BUFFERS))
            self.interrupt(0x0800880C)
            if i // 32 % 3:                                      # a block is 2/3 ms
                self.interrupt(0x0800ADD8)
            for _ in range(turns if "turn" in self.syms else 0):
                self.call("turn")
            self.text += self.ring()


CALL = "CQ DE K1ABC K"


@pytest.mark.parametrize("wpm,tone,offset,snr", [(13, 700, 0, 20), (28, 700, 60, 10), (20, 400, -70, 10), (35, 1000, 0, 20)])
def test_receives_in_the_firmware(wpm, tone, offset, snr):
    m = Receiver(tone=tone, edges=(tone - 250, tone + 250))
    x = sent(CALL, wpm, offset=offset, tone=tone, fs=48000, lead=0.7, tail=1.4)
    x += np.random.default_rng(1).normal(size=len(x)) * np.sqrt(48000 / 2 / 500 / 2) * 10 ** (-snr / 20)
    m.feed(x)
    assert m.text.strip() == CALL


def test_the_stock_decoder_needs_the_exact_tone():
    """So the signal above does arrive as on a radio, and there was something to improve."""
    for offset, most, least in ((0, 4, 0), (60, 99, 8)):
        m = Receiver("main")
        m.feed(sent(CALL, 20, offset=offset, fs=48000, lead=0.7, tail=1))
        assert least <= errors(CALL, m.text) <= most, m.text


class Air(Line):
    """The main unit with a paddle and something to hear, which it does not while it transmits. Time goes on in steps of 1 ms."""

    def __init__(self, audio=(), noise=0.05, tone=TONE, **kw):
        super().__init__(**kw)
        self.audio = np.concatenate([audio, np.zeros(FS * 60)]) + np.random.default_rng(1).normal(size=len(audio) + FS * 60) * noise
        self.audio = (self.audio * 1e-3).astype("<f4").view("<u4")
        self.m.write(FRAME + 0x50, tone << 4), self.m.write(FRAME + 0xC, bytes([950 // 50 - 1, 450 // 50 - 1]))
        self.stalled = False

    def run(self, ms, paddle=0):
        m = self.m
        for _ in range(ms):
            now = len(self.log)
            super().run(1, paddle)
            transmitting = self.log[-1][1]
            m.write(0x20005AE8, bytes([transmitting]))
            if not transmitting:
                for sample in self.audio[12 * now:12 * now + 12]:
                    m.u.reg_write(UC_ARM_REG_S0, int(sample)), m.call("heard")
            if not self.stalled:
                m.call("turn")


def test_the_same_in_the_firmware_as_here():
    x = with_noise(sent(CALL + " 5NN TU", 24, offset=33, lead=0.6), 8)
    a = Air(x, noise=0)
    a.run(len(x) // 12)
    assert a.line.strip() == decode(x).strip() == CALL + " 5NN TU"


@pytest.mark.parametrize("wait,wpm", [(40, 25), (400, 25), (40, 50)])
def test_what_came_before_our_own_keying_is_printed_before_it(wait, wpm):
    x = sent("DE N0CALL", 25, lead=0.5, tail=0)
    a = Air(x, wpm=wpm)
    a.run(len(x) // 12 + wait)
    assert a.line.strip() != "DE N0CALL" and a.m.word(RECEIVER) == OPEN              # so the end has yet to come out
    a.paddles("E R", wpm), a.run(300)
    assert a.line.strip() == "DE N0CALL E R"


def test_hears_nothing_in_the_gaps_of_our_own_keying():
    """With the fastest QSK, on a frequency with someone else on it."""
    a = Air(np.tile(sent("EISH5 TEST", 30, lead=0, tail=0), 8), wpm=18, hang=0)
    a.paddles("CQ TEST DE N0CALL", 18)
    assert a.line.strip() == "CQ TEST DE N0CALL" and {tx for _, tx in a.log} == {0, 1}


def test_stops_listening_when_the_firmware_itself_transmits():
    m = Receiver()
    for paddle, transmitting, state in ((0, False, (OPEN,)), (0xFF, True, (OPEN + 1, OPEN + 2))):
        m.key(paddle, transmitting), m.passes()
        assert m.transmitting == transmitting and m.word(RECEIVER) in state
    m.key(0, False), m.passes()
    assert m.word(RECEIVER) != OPEN                              # not at once: it could be a gap in our keying
    m.feed(np.zeros(48000 * 7 // 10))                           # 8 dits of 80 ms
    assert m.word(RECEIVER) == OPEN


class Leaky(Air):
    """With QSK off the receiver goes on while we key, and gets a trace of the sidetone, exactly at the CW tone."""
    pass_ms = 1

    def run(self, ms, paddle=0):
        for _ in range(ms):
            now = len(self.log)
            own = (self.log[-1][0] if self.log else 0) * np.cos(2 * np.pi * TONE * np.arange(12 * now, 12 * now + 12) / FS)
            part = self.audio[12 * now:12 * now + 12]
            part[:] = (part.view("<f4") + own * 3e-4).astype("<f4").view("<u4")
            self.stalled = (now + 1) % self.pass_ms > 0
            super().run(1, paddle)
            self.m.write(SIDETONE, struct.pack("<f", self.log[-1][0]))
            for _ in range(0 if self.stalled else self.pass_ms // 8):                     # so it does not fall behind
                self.m.call("turn")


@pytest.mark.parametrize("wpm,qsk", [(8, 0), (8, 1), (13, 0), (13, 1), (28, 0)])
def test_nothing_gets_between_our_own_words(wpm, qsk):
    """Neither from ourselves nor from a station that goes on meanwhile. Slow gaps between words are longer than the 0.3 s after keying."""
    a = Leaky(np.tile(sent("EISH5 TEST DE W4XYZ ", 25, lead=0, tail=0.3, offset=40), 6), wpm=wpm, qsk=qsk, hang=0)
    a.run(2500), a.paddles("CQ DE K1ABC", wpm)
    assert a.line.strip().endswith(" CQ DE K1ABC") and a.line.strip().startswith("ISH5")
    a.run(8 * 1200 // wpm + 2500)
    assert " CQ DE K1ABC " in a.line and a.line.split("K1ABC ")[1].strip()        # and then it is heard again


def test_a_busy_main_loop_sees_the_sidetone_too_late():
    """Drawing takes up to 60 ms, longer than a dit. What the receiver hears until then does not get into the decoder at all."""
    a = Leaky(wpm=30, qsk=0)
    a.pass_ms = 60
    a.run(1500)
    for text in "E", "I", "T", "A":
        a.paddles(text, 30), a.run(2500)
    assert a.line.split() == ["E", "I", "T", "A"]


@pytest.mark.parametrize("wpm,ms", [(8, 1200), (20, 480), (40, 300)])
def test_listens_again_after_a_gap_between_words(wpm, ms):
    a = Leaky(wpm=wpm, qsk=0)
    a.run(300), a.paddles("E", wpm), a.run(1)
    a.log.clear()                                                # paddles() has waited for 7 dits
    shut = 7 * 1200 // wpm
    while a.m.word(RECEIVER) != OPEN:
        a.run(1)
        shut += 1
    assert abs(shut - max(ms, 7 * 1200 // wpm)) <= 6, shut


def test_tuning_up_with_a_straight_key_does_not_make_it_deaf():
    """Ten seconds and three are no dah and dit of an operator, but the keyer takes them for that. Two seconds are the most it waits."""
    a = Leaky(mode=0, qsk=0)
    a.pass_ms = 100                                              # saves time
    a.run(9000, 1), a.run(200), a.run(3000, 1)
    a.pass_ms = 1
    a.run(1800)
    assert a.m.word(RECEIVER) != OPEN
    a.run(200)
    assert a.m.word(RECEIVER) == OPEN


class Whole(Ear):
    """The whole main unit with QSK off. A part of what it gives to the sidetone's amplifier comes back into its receiver."""
    part, tone = 0, np.zeros(32)

    def antenna(self, n):
        return super().antenna(n) + self.part * self.tone

    def block(self):
        super().block()
        self.tone = samples(self.read(self.BUFFERS[0], 256))[:, 0]

    def spend(self, ms):
        for _ in range(ms // 10):
            self.passes(5, 2), self.write(0x2000BC78, struct.pack("<I", 1001))          # stock asks for a letter every 1000 passes
            assert not self.transmitting

    def send(self, text, dit=60):
        for c in text:
            for e in CODES[c]:
                self.paddle = 1
                self.spend(dit if e == "." else 3 * dit)
                self.paddle = 0
                self.spend(dit)
            self.spend(2 * dit)

    @property
    def line(self):
        return self.read(LINE, 27).decode().strip()


def whole(part):
    r = ear(way="off", hz=TONE, make=Whole)
    r.settings[0xC], r.settings[0xD], r.settings[0x26] = 950 // 50 - 1, 450 // 50 - 1, r.settings[0x26] | 0x10        # the decoder is on
    r.heard, r.part = None, part
    r.spend(200)
    return r


@pytest.mark.parametrize("part", [0.1, 1e-3, 1e-4])
def test_with_qsk_off_nothing_is_decoded_twice(part):
    """The owner saw the last letter again, or one like it: 0.6 s after its end, when what comes from the receiver is no longer dropped."""
    r = whole(part)
    r.send("RK"), r.spend(1200)
    assert r.line == "RK" and r.word(RECEIVER) == OPEN


def test_the_sample_of_a_sidetone_is_not_decoded_either():
    r = whole(1e-2)
    choose(r, WARM), r.spend(2000)
    assert r.line == ""


def test_hears_the_answer():
    a = Air(wpm=25)
    a.paddles("N0CALL", 25)
    start = 12 * len(a.log) + 3600
    x = sent("N0CALL UR 5NN BK", 22, offset=-50, lead=0.5, tail=1.5)
    a.audio[start:start + len(x)] = ((x + np.random.default_rng(3).normal(size=len(x)) * 0.05) * 1e-3).astype("<f4").view("<u4")
    a.run(300 + len(x) // 12)
    assert a.line.strip() == "N0CALL N0CALL UR 5NN BK"


def test_new_tone_and_new_filter():
    m = Receiver()
    for tone in (700, 500):
        m.tune(tone), m.feed(sent(CALL, 25, tone=tone, fs=48000, lead=0.5, tail=1.2))
    assert m.text.split() == (CALL + " " + CALL).split()
    m.tune(500, (450, 550)), m.feed(sent("TEST", 25, tone=590, fs=48000, lead=0.5, tail=1.2))
    assert m.text.split()[:8] == (CALL + " " + CALL).split() and "T" not in m.text.split(CALL)[2]


def test_recovers_when_the_main_loop_was_away():
    x = sent("CQ CQ CQ CQ CQ DE N0CALL", 25, lead=0.5)
    a = Air(x)
    a.run(1000)
    a.stalled = True
    a.run(3000)
    a.stalled = False
    a.run(len(x) // 12 - 4000 + 1000)
    assert a.line.strip().endswith("CQ DE N0CALL")


# The notch and the peak filter, which are off here, need the decoder's hook.
WITHOUT = tuple(n for n in MAIN if n not in ("decoder-main", "notch-main", "peak-main", "noise-main", "voice-main"))


@pytest.mark.parametrize("mode", range(1, 8))
def test_the_audio_is_undisturbed(mode):
    """audio_hook stands for two instructions."""
    x, heard = sent("TE", 40, fs=48000, lead=0, tail=0), []
    for names in (MAIN, WITHOUT):
        m, out = Receiver(*names, mode=mode), []
        m.u.hook_add(UC_HOOK_CODE, lambda uc, *_, m=m, out=out: out.append(m.read(m.BUFFERS[0], 256) + m.read(m.BUFFERS[2], 256)),
                     begin=0x0800880C, end=0x0800880C)
        m.feed(x)
        heard.append(out)
    assert heard[0] == heard[1] and len(set(heard[0])) > len(heard[0]) // 2       # the same, and it is not silence


def test_the_rest_of_the_main_loop_is_undisturbed():
    """turn_hook stands for one instruction."""
    with_us, without = Main(*MAIN), Main(*WITHOUT)
    for unit in (with_us, without):
        unit.passes(5)
    assert with_us.read(0x20000000, 0xD000) == without.read(0x20000000, 0xD000)
    assert with_us.chip == without.chip


@pytest.mark.parametrize("last,end", [("decoder-main", 0x2002E000), ("voice-main", 0x2002E400)])
def test_leaves_the_ram_of_the_others_alone(monkeypatch, last, end):
    """The stack comes from above, and needs under 2 KB."""
    if last != "voice-main":
        monkeypatch.setattr(test_keyer, "MAIN", tuple(n for n in MAIN if n != "voice-main"))
    a = Air()
    a.m.write(0x20018000, b"\x5a" * 0x9000), a.m.write(end, b"\x5a" * 0x1000)
    a.run(1500)
    assert ("voice" in a.m.syms) == (last == "voice-main")
    assert set(a.m.read(0x20018000, 0x9000)) == set(a.m.read(end, 0x1000)) == {0x5A}
