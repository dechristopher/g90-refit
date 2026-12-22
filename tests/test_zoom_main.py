import re
import struct

import numpy as np
import pytest
from emu import ROOT, UC_ARM_REG_S0, Machine

SPANS = [int(n) for n in re.search(r"span_hz\[\] = \{.*?\n(.*?)\}", (ROOT / "patches/zoom.h").read_text(), re.S)[1].split(",")]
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


def setup(code, mode=SSB, pitch=700, ave=1, patch="zoom-main", rit=0, xit=0):
    m = Machine(patch)
    m.write(0x20009C5C, np.repeat(0.5 - 0.5 * np.cos(2 * np.pi * np.arange(1024) / 1024), 2).astype("<f4").tobytes())
    frame(m, code, mode, pitch, ave, rit, xit)
    return m


Z, TAP = 0x20018000, 12 + 3 * (58 + 32) * 8 + 8192 + 4096       # struct zoom and struct tap in the hook
RX, TX = Z + 20, Z + 20 + TAP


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


def test_spans_are_a_fine_monotonic_scale():
    assert SPANS[0] == 48000 and SPANS[-1] == 1500 and len(SPANS) == 40
    assert all(0.85 <= b / a < 1 for a, b in zip(SPANS, SPANS[1:]))


@pytest.mark.parametrize("mode", [SSB, CW, CWR])
def test_zoom_off_is_identical_to_stock(mode):
    signals = [tone(700), tone(-9000, 1e-3), noise(1e-4)]
    stock = show(setup(0, mode, ave=3, patch="main"), signals)
    assert stock.max() > 0
    for code in (0, 40, 0xFFFFFFFF):                            # nonsense from flash also means stock
        assert (show(setup(code, mode, ave=3), signals) == stock).all()


@pytest.mark.parametrize("code", [1, 8, 12, 20, 26, 32, 39])
@pytest.mark.parametrize("mode,pitch", [(SSB, 700), (CW, 700), (CWR, 700), (CW, 400), (CWR, 1200)])
def test_tones_land_where_they_should(code, mode, pitch):
    """In CW the tuned signal must keep its stock pixel at every zoom, and offsets from it must scale with the span."""
    sign = {SSB: 0, CW: 1, CWR: -1}[mode]
    per_pixel, tuned = SPANS[code] / 160, sign * pitch
    for px in (-60, 0, 45):
        got = show(setup(code, mode, pitch), [tone(tuned + (px + 0.5) * per_pixel - tuned % 300 / 300 * per_pixel)]).argmax()
        assert abs(got - (80 + tuned // 300 + px)) <= 1, (px, got)


def test_two_cw_signals_50_hz_apart():
    pair = [tone(700), tone(750)]
    assert np.count_nonzero(show(setup(0, CW), pair) > 30) <= 4                       # stock: one blob
    p = show(setup(39, CW), pair)                                                     # 9.4 Hz per pixel
    a, b = 82, 82 + round(50 / (1500 / 160))
    assert min(p[a - 1:a + 2].max(), p[b - 1:b + 2].max()) - p[a + 2:b - 1].min() >= 5, p[78:94]


@pytest.mark.parametrize("code,rate", [(12, 2), (20, 4), (39, 8)])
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
    m_avg = np.frombuffer(m.read(RX + TAP - 4096, 4096), "<f4")
    hz = (np.arange(1024) + 512) % 1024 - 512
    return m_avg[abs(hz) * 48000 / m.word(RX + 4) / 1024 <= SPANS[code] / 2].max()


def test_level_of_a_signal_hardly_changes_with_zoom():
    """Compare in the firmware's own units before the display reference is subtracted: call the pixel function directly."""
    peak = {}
    for code in (4, 12, 20, 26, 39):
        m = setup(code, CW)
        show(m, [tone(700)])
        best = 0
        for px in range(79, 86):
            m.call("pixel", px)
            best = max(best, struct.unpack("<f", struct.pack("<I", m.u.reg_read(UC_ARM_REG_S0)))[0])
        peak[code] = 20 * np.log10(best)
    assert max(peak.values()) - min(peak.values()) < 9, peak


def test_changing_zoom_while_running():
    m = setup(39, CW)
    show(m, [tone(700)])
    for code in (20, 0, 12, 39, 1):
        frame(m, code, CW, 700)
        assert abs(show(m, [tone(700)]).argmax() - 82) <= 1



# ---- RIT ---- The main unit retunes the receiver by the RIT offset, so a station moves the other way on the stock display.

def dial(mode, pitch=700):                                      # where a station on the dial frequency is, with RIT 0
    return {CW: pitch, CWR: -pitch, AM: -100, FM: -100}.get(mode, 0)


@pytest.mark.parametrize("code", [0, 1, 12, 26, 39])
@pytest.mark.parametrize("mode", [SSB, CW, CWR, AM, FM])
def test_stations_stand_still_when_rit_moves(code, mode):
    per_pixel, home = SPANS[code] / 160, 80 + dial(mode) / 300
    for px in (-40, 0, 50):
        hz = dial(mode) + px * per_pixel
        for rit in (-500, -130, 0, 10, 500):
            got = show(setup(code, mode, rit=rit), [tone(hz - rit)]).argmax()
            assert abs(got + 0.5 - (home + px)) <= 1.6, (px, rit, got)


def test_rit_at_full_span_only_slides_the_picture():
    """Noise over the whole band: no holes or spikes at the edges, where the view runs past the FFT."""
    signals = [noise(1e-3)]
    stock = show(setup(0, SSB, ave=1), signals)
    for rit in (-500, 500):
        got = show(setup(0, SSB, rit=rit), signals)
        assert abs(got.mean() - stock.mean()) < 1.5 and got[:3].max() <= stock.max() + 4 and got[-3:].max() <= stock.max() + 4


# ---- transmitting ---- The radio retunes to exactly the dial frequency, so the carrier is at 0 whatever the mode or the pitch.

@pytest.mark.parametrize("code", [0, 1, 12, 26, 39])
@pytest.mark.parametrize("mode,pitch", [(SSB, 700), (CW, 700), (CW, 1200), (CWR, 700), (AM, 700), (FM, 700)])
def test_the_carrier_is_sent_where_a_station_on_the_dial_was_heard(code, mode, pitch):
    here = show(setup(code, mode, pitch), [tone(dial(mode, pitch))]).argmax()
    for rit in (0, 400):
        there = show(setup(code, mode, pitch, rit=rit), [tone(0)], transmit=True).argmax()
        assert abs(here - there) <= 1 and abs(there + 0.5 - (80 + dial(mode, pitch) / 300)) <= 1.1, (here, there)


def test_transmitted_carrier_is_as_sharp_as_a_received_one():
    wide = lambda p: np.count_nonzero(p > p.max() - 20)
    assert wide(show(setup(39, CW), [tone(0)], transmit=True)) <= wide(show(setup(39, CW), [tone(700)])) + 1


def test_the_two_rings_do_not_mix():
    m = setup(30, CW)
    alone = show(m, [tone(1200)])
    show(m, [tone(0)], transmit=True)
    m.call("feed_received")
    assert m.word(Z + 4) == 0
    again = show(m, [tone(1200)])
    assert abs(int(alone.argmax()) - int(again.argmax())) <= 1 and again[82] < again.max() - 20


def test_real_cw_transmitter():
    """The stock interrupt itself, transmitting with the key down: the carrier is at 0, and the hook sees it."""
    m = setup(30, CW)
    m.write(0x20001EAC, struct.pack("<III", 0x20028000, 0x20028000, 0x20028400))      # audio buffers
    m.write(0x200001C8, bytes([CW])), m.write(0x20005AE8, b"\1")
    for _ in range(36 * 8):
        m.write(0x20004B58, struct.pack("<f", 0.5))                                   # the keyer's envelope: down
        m.call(0x0800880C)
    assert m.word(Z + 4) == 1 and m.word(TX + 4) == 8
    ring = np.frombuffer(m.read(TX + 12 + 3 * 90 * 8, 8192), "<f4")
    assert abs(np.fft.fft(ring[::2] + 1j * ring[1::2])).argmax() == 0
    m.write(FLAG, b"\1")
    m.call(0x08008034)
    assert abs(int(np.frombuffer(m.read(PIXELS, 320), "<u2").argmax()) - 82) <= 1


ISR, INPUT = 0x0800880C, 0x20028400


def received(code, pictures, dc=0.0, patch="zoom-main", pitch=700):
    """White noise, through the firmware's own receive interrupt. Returns the mean level of each pixel."""
    m = setup(code, CW, pitch, patch=patch)
    window = m.read(0x20009C5C, 8192)
    buffers = struct.pack("<III", INPUT - 0x400, INPUT - 0x400, INPUT)
    m.write(0x20001EAC, buffers), m.call(0x08007BFC), m.write(0x20001EAC, buffers)
    m.write(0x20009C5C, window)
    m.write(0x200001C8, b"\4"), m.write(0x20005AE8, b"\0")
    rng, rows, rate = np.random.default_rng(3), [], {12: 2, 20: 4, 39: 8}[code]
    for n in range(32 * rate * (pictures + 1)):
        x = np.clip(rng.normal(size=64) * 0.01 + dc, -1, 1) * 2**31
        v = x.astype(np.int64) & 0xFFFFFFFF
        m.write(INPUT, (v >> 16 | (v & 0xFFFF) << 16).astype("<u4").tobytes()), m.call(ISR)
        if n % (32 * rate) == 32 * rate - 1 and n > 32 * rate:
            rows.append(10 ** (levels(m) / 20))
    return np.mean(rows, 0)


@pytest.mark.parametrize("dc", [0, 0.003])                      # a third of the noise in a sample, but over 20 dB above it in a bin
@pytest.mark.parametrize("code,pictures", [(12, 40), (20, 30), (39, 20)])
def test_no_hole_where_the_receiver_is_tuned(code, pictures, dc):
    """Stock removes DC from the samples, and 38 Hz around it. The noise must be level there, and a DC offset must not show."""
    level = 20 * np.log10(received(code, pictures, dc))
    hole = 80 + 700 / 300 - 700 / (SPANS[code] / 160)             # the dial's stock pixel, less one pitch
    near = level[int(hole) - 2:int(hole) + 3]
    assert len(near) == 5 and abs(near - np.median(level)).max() < 3


def levels(m):
    out = []
    for i in range(160):
        m.call(m.syms["pixel"], i)
        out.append(struct.unpack("<f", struct.pack("<I", m.u.reg_read(UC_ARM_REG_S0)))[0])
    return 20 * np.log10(np.maximum(out, 1e-12))


def test_a_transmitted_picture_is_not_corrected():
    """Transmitted samples have not been through the DC filter, and the carrier is right where the correction would be."""
    m, pictures = setup(39, CW), []
    x = noise(10)
    for n in range(256 * 12):
        m.write(0x200056F8, block([x], 32 * n % 16384, 32)), m.call("feed_transmitted")
        if n % 256 == 255 and n > 256:
            pictures.append(levels(m))
    level = np.mean(pictures, 0)
    assert abs(level[79:86] - np.median(level)).max() < 6         # it would be 20 dB


@pytest.mark.parametrize("code,hz", [(c, sign * hz) for c in (12, 20, 39) for hz in (12, 25, 60) for sign in (-1, 1)
                                     if (c, hz) != (12, 12)])          # that is less than a bin from DC
def test_a_station_where_the_hole_was_has_its_true_strength(code, hz):
    def strongest(hz):
        z = np.exp(-2j * np.pi * hz / 48000)
        m = setup(code, CW)
        show(m, [tone(hz, 1e-3 * abs((1 - z) / (1 - 0.995 * z)))])    # what the DC filter leaves of it
        return levels(m).max()
    assert abs(strongest(hz) - strongest(700)) < 3
