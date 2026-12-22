import re
import struct

import numpy as np
import pytest
from emu import ROOT, UC_ARM_REG_S0, Machine

SPANS = [int(n) for n in re.search(r"span_hz\[\] = \{.*?\n(.*?)\}", (ROOT / "patches/zoom.h").read_text(), re.S)[1].split(",")]
FRAME, PIXELS, FLAG = 0x2000D968, 0x20005B0C, 0x2000BC5C
SSB, CW, CWR = 2, 4, 5


def tone(hz, level=1e-2):                                       # on the display, +hz is right of centre
    return lambda n: level * np.exp(-2j * np.pi * hz * n / 48000)


def noise(level):                                               # a fixed function of the sample number
    rng = np.random.default_rng(1)
    x = level * (rng.normal(size=16384) + 1j * rng.normal(size=16384))
    return lambda n: x[n % 16384]


def frame(m, code, mode, pitch, ave=1):
    f = bytearray(0x60)
    f[9] = mode
    for off, word in ((0x50, pitch << 4), (0x30, ave << 20), (0x58, code)):
        struct.pack_into("<I", f, off, word)
    m.write(FRAME, bytes(f))
    m.write(0x200001CA, bytes([mode]))
    m.write(0x200003B2, struct.pack("<H", pitch))


def setup(code, mode=SSB, pitch=700, ave=1, patch="zoom-main"):
    m = Machine(patch)
    m.write(0x20009C5C, np.repeat(0.5 - 0.5 * np.cos(2 * np.pi * np.arange(1024) / 1024), 2).astype("<f4").tobytes())
    frame(m, code, mode, pitch, ave)
    return m


def show(m, signals, receive=True):
    """Receive long enough to fill the ring, then run the firmware's spectrum routine; returns the 160 levels."""
    if receive and "feed" in m.syms:
        n = 0
        while n < 36 or n < 36 * m.word(0x20018008):              # struct zoom: rate
            m.write(0x200058FC, block(signals, 32 * n, 32))
            m.call("feed")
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
    assert m.word(0x20018008) == rate
    inside = max_bin(m, code)
    worst = 0
    for hz in (48000 / rate - 300, -48000 / rate + 300, 48000 / rate + 200, 17000, -23000):
        m = setup(code, SSB)
        show(m, [tone(hz, 1e-3)])
        worst = max(worst, max_bin(m, code))
    assert 20 * np.log10(worst / inside) < -80


def max_bin(m, code):
    m_avg = np.frombuffer(m.read(0x20018000 + 28 + 3 * (58 + 32) * 8 + 8192, 4096), "<f4")
    hz = (np.arange(1024) + 512) % 1024 - 512
    return m_avg[abs(hz) * 48000 / m.word(0x20018008) / 1024 <= SPANS[code] / 2].max()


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


def test_transmit_falls_back_to_the_stock_fft():
    m = setup(39, SSB)
    show(m, [tone(300)])
    p = show(m, [tone(-400)], receive=False)                       # the transmit path fills only the stock buffer
    assert abs(p.argmax() - (80 - 400 / (1500 / 160))) <= 46.9 / (1500 / 160) + 1


def test_changing_zoom_while_running():
    m = setup(39, CW)
    show(m, [tone(700)])
    for code in (20, 0, 12, 39, 1):
        frame(m, code, CW, 700)
        assert abs(show(m, [tone(700)]).argmax() - 82) <= 1

