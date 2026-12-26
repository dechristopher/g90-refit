import math
import re
import struct
from fractions import Fraction

import numpy as np
import pytest
from emu import ROOT, UC_ARM_REG_S0, Machine

TABLE = [int(n) for n in re.search(r"span_hz\[\] = \{.*?\n(.*?)\}", (ROOT / "patches/zoom.h").read_text(), re.S)[1].split(",")]
SPANS = {40 + i if i else 0: span for i, span in enumerate(TABLE)}                   # by code; 1 to 39 were other spans before V1.107
FRAME, PIXELS, FLAG = 0x2000D968, 0x20005B0C, 0x2000BC5C
SSB, CW, CWR, AM, FM = 2, 4, 5, 6, 7


def tone(hz, level=1e-2):                                       # on the display, +hz is right of centre
    return lambda n: level * np.exp(-2j * np.pi * hz * n / 48000)


def noise(level):                                               # a fixed function of the sample number
    rng = np.random.default_rng(1)
    x = level * (rng.normal(size=16384) + 1j * rng.normal(size=16384))
    return lambda n: x[n % 16384]


def frame(m, code, mode, pitch, ave=1, rit=0, xit=0):
    f = bytearray(0x60)
    f[9] = mode
    for off, word in ((0x50, pitch << 4), (0x30, ave << 20), (0x58, code), (0x54, (2 * xit & 0xFFFF if xit else 0xFFFF) << 16 | rit & 0xFFFF)):
        struct.pack_into("<I", f, off, word)
    m.write(FRAME, bytes(f))
    m.write(0x200001CA, bytes([mode]))
    m.write(0x200003B2, struct.pack("<H", pitch))


def middle(code, offset):
    """Where the dial is, in pixels from the left edge. offset: of the dial from the receiver."""
    return 80.5 if code else 80 + offset / 300


def column(away, code, offset):
    """The column of what is so many Hz from the dial, on the screen or not."""
    return math.floor(Fraction(away * 160, SPANS[code]) + (Fraction(161, 2) if code else 80 + Fraction(offset, 300)))


def setup(code, mode=SSB, pitch=700, ave=1, patch="zoom-main", rit=0, xit=0):
    m = Machine(*([patch] if isinstance(patch, str) else patch))
    m.write(0x20009C5C, np.repeat(0.5 - 0.5 * np.cos(2 * np.pi * np.arange(1024) / 1024), 2).astype("<f4").tobytes())
    frame(m, code, mode, pitch, ave, rit, xit)
    return m


Z, TAP = 0x20018000, 16 + 3 * (58 + 32) * 8 + 8192 + 4096 + 296  # struct zoom and struct tap in the hook
RX, TX = Z + 24, Z + 24 + TAP


def show(m, signals, transmit=False):
    """Run long enough to fill the ring, then run the firmware's spectrum routine; returns the 160 levels."""
    name, at, scale, tap = ("feed_transmitted", 0x200056F8, 1000, TX) if transmit else ("feed_received", 0x200058FC, 1, RX)
    if name in m.syms:
        n = 0
        while n < 36 or n < 36 * m.word(tap + 4):                 # struct tap: rate
            m.write(at, block([lambda k: scale * sum(s(k) for s in signals)], 32 * n, 32))
            m.call(name)
            n += 1
    m.write(0x20007C5C, block(signals, 0, 1024))
    m.write(FLAG, b"\1")
    m.call(0x08008034)
    return np.frombuffer(m.read(PIXELS, 320), "<u2").astype(int)


def block(signals, first, count):
    n = np.arange(first, first + count)
    x = sum(s(n) for s in signals)
    return np.stack([x.real, x.imag], 1).astype("<f4").tobytes()


def test_spans_are_an_even_scale():
    assert TABLE[0] == 48000 and TABLE[-1] == 1600 and len(SPANS) == 16 and max(SPANS) < 64
    assert all(0.78 <= b / a <= 0.84 for a, b in zip(TABLE, TABLE[1:]))


@pytest.mark.parametrize("mode", [SSB, CW, CWR])
def test_zoom_off_is_identical_to_stock(mode):
    signals = [tone(700), tone(-9000, 1e-3), noise(1e-4)]
    stock = show(setup(0, mode, ave=3, patch="main"), signals)
    assert stock.max() > 0
    for code in (0, 1, 39, 40, 56, 0xFFFFFFFF):                 # an older version's spans, or nonsense from flash, also mean stock
        assert (show(setup(code, mode, ave=3), signals) == stock).all()


@pytest.mark.parametrize("code", list(SPANS)[1:])
@pytest.mark.parametrize("mode,pitch", [(SSB, 700), (CW, 700), (CWR, 700), (CW, 400), (CWR, 1200), (AM, 700)])
def test_tones_land_where_they_should(code, mode, pitch):
    """A station on the dial is on pixel 80, the middle line of the grid, and the others so many pixels beside it as they are Hz away."""
    offset = dial(mode, pitch)
    for px in (-60, 0, 45):
        assert show(setup(code, mode, pitch), [tone(offset + px * SPANS[code] / 160)]).argmax() == 80 + px


def test_two_cw_signals_50_hz_apart():
    pair = [tone(700), tone(750)]
    assert np.count_nonzero(show(setup(0, CW), pair) > 30) <= 4                       # stock: one blob
    p = show(setup(55, CW), pair)                                                     # 10 Hz per pixel
    a, b = 80, 85
    assert min(p[a - 1:a + 2].max(), p[b - 1:b + 2].max()) - p[a + 2:b - 1].min() >= 5, p[76:92]


@pytest.mark.parametrize("code,rate", [(45, 2), (48, 4), (55, 8)])
def test_strong_signals_outside_the_view_do_not_fold_in(code, rate):
    m = setup(code, SSB)
    show(m, [tone(300, 1e-3)])
    assert m.word(RX + 4) == rate
    inside = max_bin(m, code)
    worst = 0
    for hz in (48000 / rate - 300, -48000 / rate + 300, 48000 / rate + 200, 17000, -23000):
        m = setup(code, SSB)
        show(m, [tone(hz, 1e-3)])
        worst = max(worst, max_bin(m, code))
    assert 20 * np.log10(worst / inside) < -80


def max_bin(m, code):
    m_avg = np.frombuffer(m.read(RX + TAP - 4096 - 296, 4096), "<f4")
    hz = (np.arange(1024) + 512) % 1024 - 512
    return m_avg[abs(hz) * 48000 / m.word(RX + 4) / 1024 <= SPANS[code] / 2].max()


def test_level_of_a_signal_hardly_changes_with_zoom():
    """Compare in the firmware's own units before the display reference is subtracted: call the pixel function directly."""
    peak = {}
    for code in (42, 45, 48, 50, 55):
        m = setup(code, CW)
        show(m, [tone(700)])
        best = 0
        for px in range(77, 84):
            m.call("pixel", px)
            best = max(best, struct.unpack("<f", struct.pack("<I", m.u.reg_read(UC_ARM_REG_S0)))[0])
        peak[code] = 20 * np.log10(best)
    assert max(peak.values()) - min(peak.values()) < 9, peak


def test_changing_zoom_while_running():
    m = setup(55, CW)
    show(m, [tone(700)])
    for code in (48, 0, 45, 55, 41):
        frame(m, code, CW, 700)
        assert show(m, [tone(700)]).argmax() == (80 if code else 82)


# ---- RIT ---- The main unit retunes the receiver by the RIT offset, so a station moves the other way on the stock display.

def dial(mode, pitch=700):                                      # where a station on the dial frequency is, with RIT 0
    return {CW: pitch, CWR: -pitch, AM: -100, FM: -100}.get(mode, 0)


@pytest.mark.parametrize("code", [0, 41, 45, 51, 55])
@pytest.mark.parametrize("mode", [SSB, CW, CWR, AM, FM])
def test_stations_stand_still_when_rit_moves(code, mode):
    per_pixel, home = SPANS[code] / 160, middle(code, dial(mode))
    for px in (-40, 0, 50):
        hz = dial(mode) + px * per_pixel
        for rit in (-500, -130, 0, 10, 500):
            got = show(setup(code, mode, rit=rit), [tone(hz - rit)]).argmax()
            assert abs(got + 0.5 - (home + px)) <= (1.6 if code == 0 else 0), (px, rit, got)


def test_rit_at_full_span_only_slides_the_picture():
    """Noise over the whole band: no holes or spikes at the edges, where the view runs past the FFT."""
    signals = [noise(1e-3)]
    stock = show(setup(0, SSB, ave=1), signals)
    for rit in (-500, 500):
        got = show(setup(0, SSB, rit=rit), signals)
        assert abs(got.mean() - stock.mean()) < 1.5 and got[:3].max() <= stock.max() + 4 and got[-3:].max() <= stock.max() + 4


# ---- transmitting ---- The radio retunes to exactly the dial frequency, so the carrier is at 0 whatever the mode or the pitch.

@pytest.mark.parametrize("code", [0, 41, 45, 51, 55])
@pytest.mark.parametrize("mode,pitch", [(SSB, 700), (CW, 700), (CW, 1200), (CWR, 700), (AM, 700), (FM, 700)])
def test_the_carrier_is_sent_where_a_station_on_the_dial_was_heard(code, mode, pitch):
    here = show(setup(code, mode, pitch), [tone(dial(mode, pitch))]).argmax()
    for rit in (0, 400):
        there = show(setup(code, mode, pitch, rit=rit), [tone(0)], transmit=True).argmax()
        assert here == there == 80 if code else abs(here - there) <= 1 and abs(there + 0.5 - middle(0, dial(mode, pitch))) <= 1.1, (here, there)


def test_transmitted_carrier_is_as_sharp_as_a_received_one():
    wide = lambda p: np.count_nonzero(p > p.max() - 20)
    assert wide(show(setup(55, CW), [tone(0)], transmit=True)) <= wide(show(setup(55, CW), [tone(700)])) + 1


def test_the_two_rings_do_not_mix():
    m = setup(52, CW)
    alone = show(m, [tone(1200)])
    show(m, [tone(0)], transmit=True)
    m.call("feed_received")
    assert m.word(Z + 4) == 0
    again = show(m, [tone(1200)])
    assert abs(int(alone.argmax()) - int(again.argmax())) <= 1 and max(again[80], again[80 - 700 // 20]) < again.max() - 20


def test_real_cw_transmitter():
    """The stock interrupt itself, transmitting with the key down: the carrier is at 0, and the hook sees it."""
    m = setup(52, CW)
    m.write(0x20001EAC, struct.pack("<III", 0x20028000, 0x20028000, 0x20028400))      # audio buffers
    m.write(0x200001C8, bytes([CW])), m.write(0x20005AE8, b"\1")
    for _ in range(36 * 8):
        m.write(0x20004B58, struct.pack("<f", 0.5))                                   # the keyer's envelope: down
        m.call(0x0800880C)
    assert m.word(Z + 4) == 1 and m.word(TX + 4) == 8
    ring = np.frombuffer(m.read(TX + 16 + 3 * 90 * 8, 8192), "<f4")
    assert abs(np.fft.fft(ring[::2] + 1j * ring[1::2])).argmax() == 0
    m.write(FLAG, b"\1")
    m.call(0x08008034)
    assert abs(int(np.frombuffer(m.read(PIXELS, 320), "<u2").argmax()) - 80) <= 1


ISR, INPUT = 0x0800880C, 0x20028400


def received(code, pictures, dc=0.0, patch="zoom-main", pitch=700):
    """White noise, through the firmware's own receive interrupt. Returns the mean level of each pixel."""
    m = setup(code, CW, pitch, patch=patch)
    window = m.read(0x20009C5C, 8192)
    buffers = struct.pack("<III", INPUT - 0x400, INPUT - 0x400, INPUT)
    m.write(0x20001EAC, buffers), m.call(0x08007BFC), m.write(0x20001EAC, buffers)
    m.write(0x20009C5C, window)
    m.write(0x200001C8, b"\4"), m.write(0x20005AE8, b"\0")
    rng, rows, rate = np.random.default_rng(3), [], {45: 2, 48: 4, 55: 8}[code]
    for n in range(32 * rate * (pictures + 1)):
        x = np.clip(rng.normal(size=64) * 0.01 + dc, -1, 1) * 2**31
        v = x.astype(np.int64) & 0xFFFFFFFF
        m.write(INPUT, (v >> 16 | (v & 0xFFFF) << 16).astype("<u4").tobytes()), m.call(ISR)
        if n % (32 * rate) == 32 * rate - 1 and n > 32 * rate:
            rows.append(10 ** (levels(m) / 20))
    return np.mean(rows, 0)


@pytest.mark.parametrize("dc", [0, 0.003])                      # a third of the noise in a sample, but over 20 dB above it in a bin
@pytest.mark.parametrize("code,pictures", [(45, 40), (48, 30), (55, 20)])
def test_no_hole_where_the_receiver_is_tuned(code, pictures, dc):
    """Stock removes DC from the samples, and 38 Hz around it. The noise must be level there, and a DC offset must not show."""
    level = 20 * np.log10(received(code, pictures, dc))
    hole = middle(code, 700) - 700 / (SPANS[code] / 160)          # one pitch from the dial
    near = level[int(hole) - 2:int(hole) + 3]
    assert len(near) == 5 and abs(near - np.median(level)).max() < 3


# ---- the moment after transmitting ----

def after_transmitting(code, ave=1, xit=0, patch="zoom-main", junk=0.0, new=None, mode=CW):
    """Receive a station 900 Hz below the dial, transmit, receive it (or new) again, through the real interrupt and spectrum
    routine. junk: what the radio's switching adds to the samples while stock mutes the audio. Returns [(ms since the end of the
    transmission, picture)] and [(the volume, 0 = muted, the samples that the receiver works on)]."""
    m = setup(code, mode, patch=patch, ave=ave, xit=xit)
    window, buffers = m.read(0x20009C5C, 8192), struct.pack("<III", INPUT - 0x800, INPUT - 0x400, INPUT)
    m.write(0x20001EAC, buffers), m.call(0x08007BFC), m.write(0x20001EAC, buffers)
    m.write(0x20009C5C, window), m.write(0x200001C8, bytes([mode]))
    rng, pictures, samples, at = np.random.default_rng(3), [], [], 0
    for ms, transmit, station in ((500, 0, -900), (300, 1, 0), (450, 0, new or -900)):
        for block_no in range(ms * 3 // 2):
            n = np.arange(at, at + 32)
            at += 32
            z = tone(station + dial(mode), 1e-3)(n) + 3e-6 * (rng.normal(size=32) + 1j * rng.normal(size=32))
            if transmit:
                z = np.full(32, 0.02 + 0j)                        # the codec: here, a microphone input that is not quite at 0
            elif at > 800 * 48 and block_no < 78:
                z = z + junk * (rng.normal(size=32) + 1j * rng.normal(size=32) + tone(400, 1)(n))
            x = np.stack([z.real, z.imag], 1).ravel() * 2**31
            v = np.clip(x, -2**31, 2**31 - 1).astype(np.int64) & 0xFFFFFFFF
            swapped = (v >> 16 | (v & 0xFFFF) << 16).astype("<u4").tobytes()
            m.write(INPUT - 0x800, swapped), m.write(INPUT, swapped)
            m.write(0x20005AE8, bytes([transmit])), m.write(0x20004B58, struct.pack("<f", 0.5 * transmit))
            m.call(ISR)
            samples.append((struct.unpack("<f", m.read(0x20000180, 4))[0], np.frombuffer(m.read(0x200058FC, 256), "<f4")))
            if m.read(FLAG, 1) != b"\0":
                m.call(0x08008034)
                pictures.append(((at / 48 - 800), np.frombuffer(m.read(PIXELS, 320), "<u2").astype(int)))
    return pictures, samples


def pixel_of(hz, code):                                          # hz from the dial
    return middle(code, 700) + hz / (SPANS[code] / 160)


@pytest.mark.parametrize("junk", [0, 0.1])
@pytest.mark.parametrize("code,ave,xit", [(0, 1, 0), (0, 10, 0), (41, 5, 0), (43, 5, -300), (45, 1, 300), (48, 1, 0), (50, 10, -300), (52, 5, -500)])
def test_the_station_is_back_at_once_after_transmitting(code, ave, xit, junk):
    pictures, _ = after_transmitting(code, ave, xit, junk=junk)
    during = [p for ms, p in pictures if -200 < ms < 0]
    after = [p for ms, p in pictures if ms > 0]
    before = [p for ms, p in pictures if ms < -300][-1]
    assert len(during) >= 9 and len(after) >= 20
    for p in during:
        assert abs(p.argmax() + 0.5 - pixel_of(xit, code)) <= 1.6
    x = np.arange(160) + 0.5
    elsewhere, mirror = abs(x - pixel_of(-900, code)) > 5, abs(x - pixel_of(-500, code)) < 2       # mirror: around the receiver's centre
    for p in after:
        assert abs(p.argmax() + 0.5 - pixel_of(-900, code)) <= 1.6
        assert p[elsewhere & ~mirror].max() <= before[elsewhere].max() + 8
        limit = p.max() - 25 if junk else before[elsewhere].max() + 8                # noise makes stock's I/Q balancer a little less exact
        assert p[elsewhere & mirror].max(initial=0) <= limit
    level = [before.max() - 6] + [p.max() for p in after]           # stock lowers it after transmitting, and lets it rise again
    assert all(abs(b - a) <= (8 if i == 0 else 3) for i, (a, b) in enumerate(zip(level, level[1:])))


def test_stock_shows_a_false_station_there():
    for patch, seen in (("main", True), ("zoom-main", False)):
        after = [p for ms, p in after_transmitting(0, patch=patch)[0] if ms > 0]
        assert (after[0][80] > max(p[80] for p in after[1:]) + 20) == seen


@pytest.mark.parametrize("code,limit", [(0, 130), (45, 150), (48, 195), (55, 285)])
def test_the_picture_is_live_again_soon(code, limit):
    """A station that was not there before the transmission. The first 80 ms are for switching over."""
    shift = SPANS[code] / 160 * 30
    pictures, _ = after_transmitting(code, new=-900 + shift if code < 55 else -100)
    want = pixel_of(-900 + shift if code < 55 else -100, code)
    seen = [ms for ms, p in pictures if ms > 0 and abs(p.argmax() + 0.5 - want) <= 1.6]
    assert seen and seen[0] < limit
    assert all(abs(p.argmax() + 0.5 - want) <= 1.6 for ms, p in pictures if ms >= limit)


def test_received_samples_are_as_in_stock_once_the_sound_is_on():
    """The DC filter is only touched while stock mutes the audio, and that is enough to get the leftovers out of it."""
    stock, ours = (after_transmitting(48, patch=p)[1] for p in ("main", "zoom-main"))
    signal = max(abs(x).max() for _, x in ours[:750])
    assert [volume for volume, _ in stock] == [volume for volume, _ in ours]
    worst = {muted: max(abs(a - b).max() for (v, a), (_, b) in zip(stock, ours) if (v == 0) == muted) for muted in (True, False)}
    assert signal > 5e-4 and worst[True] > 10 * signal and worst[False] < 5e-3 * signal
    assert sum(volume == 0 for volume, _ in ours[1200:]) == 80


def levels(m):
    out = []
    for i in range(160):
        m.call(m.syms["pixel"], i)
        out.append(struct.unpack("<f", struct.pack("<I", m.u.reg_read(UC_ARM_REG_S0)))[0])
    return 20 * np.log10(np.maximum(out, 1e-12))


def test_a_transmitted_picture_is_not_corrected():
    """Transmitted samples have not been through the DC filter, and the carrier is right where the correction would be."""
    m, pictures = setup(55, CW), []
    x = noise(10)
    for n in range(256 * 12):
        m.write(0x200056F8, block([x], 32 * n % 16384, 32)), m.call("feed_transmitted")
        if n % 256 == 255 and n > 256:
            pictures.append(levels(m))
    level = np.mean(pictures, 0)
    assert abs(level[77:84] - np.median(level)).max() < 6         # it would be 20 dB


@pytest.mark.parametrize("code,hz", [(c, sign * hz) for c in (45, 48, 55) for hz in (12, 25, 60) for sign in (-1, 1)
                                     if (c, hz) != (45, 12)])          # that is less than a bin from DC
def test_a_station_where_the_hole_was_has_its_true_strength(code, hz):
    def strongest(hz):
        z = np.exp(-2j * np.pi * hz / 48000)
        m = setup(code, CW)
        show(m, [tone(hz, 1e-3 * abs((1 - z) / (1 - 0.995 * z)))])    # what the DC filter leaves of it
        return levels(m).max()
    assert abs(strongest(hz) - strongest(hz + 40 * SPANS[code] / 160)) < 3    # which is in the same place of its pixel: at an edge it is weaker
