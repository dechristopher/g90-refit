"""Makes the pictures in docs/images. They are what the firmware itself draws, in the emulator that the tests use, with a band that has been made up.

  uv run --with pytest --with unicorn --with numpy --with cryptography --with pillow python docs/pictures.py [NAME...]
"""
import struct
import sys
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parent.parent
sys.path[:0] = [str(ROOT / "tests"), str(ROOT)]
import test_sweep                                                # noqa: E402
from emu import SETTINGS, Head                                   # noqa: E402
from test_cwview import Focus                                    # noqa: E402
from test_daylight import day                                    # noqa: E402
from test_menu import CLOSE, EXIT, desk, dial, go, knob          # noqa: E402

OUT, SPANS = ROOT / "docs/images", [48000, 40000, 32000, 25000, 20000, 16000, 12800, 10000, 8000, 6400, 5000, 4000, 3200, 2500, 2000, 1600]
PALETTE, NEWER, SCREEN, REDRAW = 0x20007FDB, 0x20008948, 0x0800BCC0, 0x200071A4
GOLD, BACK, BEZEL = (246, 188, 69), (16, 17, 19), (34, 36, 40)


class Band:
    """Stations in CW, each keyed at its own speed, two in SSB, and noise as the main unit sends it: at 8 of 36, 1 % of it above 12."""
    CW = ((-7300, 17, 1.1), (-5200, 13, .7), (-3400, 29, 1.), (-2150, 14, .9), (-1100, 21, .8), (-420, 16, 1.3), (250, 13, .6), (700, 25, .9),
          (1350, 18, 1.2), (2300, 13, .6), (3600, 20, 1.1), (5300, 33, .75), (6800, 15, 1.))
    SSB = ((-17500, 24), (13500, 27), (19800, 20))

    def __init__(self, seed=4):
        self.random, self.tick = np.random.default_rng(seed), 0

    def levels(self, span, middle=0):
        r, self.tick = self.random, self.tick + 1
        level = np.clip(r.normal(8, 1.6, 160), 3, 13)
        hz = (np.arange(160) - 80) * span / 160 + middle
        for at, top, speed in self.CW:
            if np.sin((self.tick + at) * .9 * speed) + .5 * np.sin(self.tick * .23 * speed + at) > -.35:
                away = np.abs(hz - at) / max(span / 160, 45)
                level = np.maximum(level, top - 9 * away ** 1.6)
        for at, top in self.SSB:
            loud = max(0, np.sin(self.tick * .31 + at) + .6)
            inside = (hz > at + 200) & (hz < at + 2800)
            level[inside] = np.maximum(level[inside], (top - 6 * np.abs(hz[inside] - at - 900) / 2000 - r.random(inside.sum()) * 9) * min(1, .5 + loud))
        return np.clip(level, 0, 36).round().astype(int)


def screen(lcd):
    v = np.asarray(lcd)[:128].astype(int) & 0xFFFF
    return Image.fromarray(np.stack([(v & 31) * 255 // 31, (v >> 5 & 63) * 255 // 63, (v >> 11 & 31) * 255 // 31], -1).astype(np.uint8))


def framed(picture, zoom=3, edge=14):
    """In a frame like the radio's."""
    big = picture.resize((160 * zoom, 128 * zoom), Image.NEAREST)
    w, h = big.width + 2 * edge, big.height + 2 * edge
    mask = Image.new("L", (4 * w, 4 * h))
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, 4 * w - 1, 4 * h - 1), 4 * edge, 255)
    made = Image.new("RGBA", (w, h), BEZEL + (0,))
    made.paste(Image.new("RGB", (w, h), BEZEL), mask=mask.resize((w, h), Image.LANCZOS))
    made.paste(big, (edge, edge))
    return made


def radio(focus=0, span=16000, frames=80, decoder=False, light=False, palette=0, contrast=None, power=None, tx=False, hear=(), then=lambda d, feed: None, **kw):
    kw.setdefault("freq", 14_061_500)
    d, band = Focus(on=focus, decoder=decoder, **kw), Band()
    d.h.write(PALETTE, bytes([palette])), d.h.write(SETTINGS + 0x58, bytes([40 + SPANS.index(span) if span != 48000 else 0]))
    if contrast is not None:
        d.h.write(NEWER + 4, bytes([(contrast | (2 - contrast) << 2) << 4]))
    if light:
        day(d.h), d.h.write(REDRAW, 0x3FFF), d.h.call(SCREEN)

    def feed(n):
        for _ in range(n):
            d.levels = band.levels(span)
            d.frame(signal=256 - 73)
    feed(frames)
    for text, own in hear:
        for letter in text:                                      # a letter at a time, while the band goes on
            d.levels = band.levels(span)
            d.hear(letter, own=own), feed(1)
    if tx:
        d.tx = 1
        d.frame(8, power=power, swr=3)
    then(d, feed)
    return screen(d.h.lcd)


def stock(frames=40, span=48000):
    """The same band as stock V1.81 shows it."""
    h, band = Head("head", mode=4, freq=14_061_500), Band()
    h.write(SETTINGS + 0x14, 14_061_500), h.write(SETTINGS + 0x18, h.read(SETTINGS + 8, 4)), h.write(SETTINGS + 0x50, struct.pack("<I", 600 << 4 | 9))
    h.write(REDRAW, 0x3FFF), h.call(SCREEN)
    for _ in range(frames):
        h.write(0x200056A8, np.asarray(band.levels(span), "<u2").tobytes()), h.write(0x20005688, 0)
        h.write(0x20005678, struct.pack("<BBBBHHI", 256 - 73, 0, 0, 132, 0, 0x181, 0)), h.write(0x20000334, b"\1"), h.write(0x200071C7, b"\0")
        h.call(0x0800C170)
    return screen(h.lcd)


def stock_menu():
    """Its system menu, on the line for the backlight."""
    h, polls = Head("head"), []

    def turned(which, *_):
        polls.append(which)
        if len(polls) > 30:
            pictures.append(h.lcd.copy())
            h.u.emu_stop()
        return 0
    pictures = []
    h.stub(0x08012EA4, 0x08012EA4, turned)
    try:
        h.call(0x08010F18)
    except Exception:
        pass
    return screen(pictures[0])


def menu(*acts, light=False):
    d = desk()
    if light:
        day(d.h)
    return screen(d.system(*acts, CLOSE)[-1])


def many(hz):
    """An antenna with traps: which part of it counts depends on the band."""
    parts = ((2.5, 3.3, 9, 62), (4.5, 3.62, 9, 62), (6, 4.6, 6, 62), (8.5, 7.12, 9, 62), (12, 9.2, 8, 62), (16, 14.18, 9, 62), (19.5, 16.8, 9, 62),
             (23, 21.3, 9, 80), (26.5, 24.2, 9, 62), (99, 27.4, 9, 62))
    _, at, quality, ohms = next(p for p in parts if hz < p[0] * 1e6)
    return test_sweep.dipole(at * 1e6, quality=quality, ohms=ohms)(hz)


def sweep(*acts, hz=7_061_500, antenna=test_sweep.dipole(7.12e6, quality=14, ohms=56), n=0):
    return screen(test_sweep.station(antenna, hz).page(*acts, EXIT)[n])


def zoom():
    """From stock's only view of the band down to a few stations, with the small window that says how much of it one sees."""
    d, band, pictures = Focus(on=0, decoder=False, freq=14_061_500, on_filter=4), Band(), []
    for span in (48000, 25000, 12800, 6400, 3200, 1600):
        d.h.write(SETTINGS + 0x58, bytes([40 + SPANS.index(span) if span != 48000 else 0]))
        for n in range(26):
            d.levels = band.levels(span)
            d.frame(signal=256 - 73)
            if n % 2 == 1 and (n > 14 or span != 48000):
                pictures.append(framed(screen(d.h.lcd), 2, 10))
    flat = []
    for p in pictures:
        q = Image.new("RGB", p.size, (13, 17, 23))
        q.paste(p, mask=p)
        flat.append(q.quantize(64, dither=Image.Dither.NONE))
    flat[0].save(OUT / "zoom.gif", save_all=True, append_images=flat[1:], duration=140, loop=0, optimize=True)


def banner():
    """The head of the README."""
    w, h, s = 1280, 420, 2
    made = Image.new("RGB", (w * s, h * s), BACK)
    draw, font = ImageDraw.Draw(made), lambda size, index=0: ImageFont.truetype("/System/Library/Fonts/HelveticaNeue.ttc", size * s, index=index)
    for i, name in enumerate(("swr-bands", "refit-main", "cw-focus")):
        p = Image.open(OUT / f"{name}.png")
        p = p.resize([round(v * s * (.62, .62, .78)[i]) for v in p.size], Image.LANCZOS)
        x, y = ((548, 18), (930, 18), (690, 82))[i]
        made.paste(p, (x * s, y * s), p)
    draw.text((56 * s, 118 * s), "G90", font=font(76, 1), fill=GOLD)
    draw.text((214 * s, 118 * s), "Refit", font=font(76), fill=GOLD)
    draw.text((60 * s, 212 * s), "An open-source patch set", font=font(25), fill=(236, 235, 231))
    draw.text((60 * s, 244 * s), "for the Xiegu G90", font=font(25), fill=(236, 235, 231))
    draw.text((60 * s, 300 * s), "Refit 2.0 for OEM 1.81  ·  by KF1BER", font=font(17), fill=(150, 153, 160))
    made.save(OUT / "banner.png", optimize=True)


CQ = (("CQ POTA DE N0CALL ", False), ("N0CALL K ", False), ("TU 5NN IN IN ", True))
PICTURES = {
    "stock-main": stock,
    "refit-main": lambda: radio(rit=120, xit=0),
    "stock-menu": stock_menu,
    "refit-menu": lambda: menu(go("CW Tone")),
    "refit-menu-topics": lambda: menu(go("RIT"), EXIT),
    "cw-focus": lambda: radio(1, 8000, decoder=True, hear=CQ),
    "transmit": lambda: radio(tx=True, power=100),
    "swr-band": lambda: sweep(test_sweep.SWEEP),
    "swr-bands": lambda: sweep(test_sweep.DIAL_KEY, test_sweep.SWEEP, hz=14_061_500, antenna=many, n=1),
    "daylight": lambda: radio(1, 8000, decoder=True, light=True, hear=CQ),
    "daylight-usual": lambda: radio(light=True, rit=120),
    "contrast": lambda: radio(1, 16000, contrast=2),
    "contrast-stock": lambda: radio(1, 16000, contrast=0),
    "window": lambda: radio(then=lambda d, feed: (d.press(0x84), d.turn(9), feed(1))),
}


def main():
    OUT.mkdir(exist_ok=True)
    for name in sys.argv[1:] or [*PICTURES]:
        if name in PICTURES:
            framed(PICTURES[name]()).save(OUT / f"{name}.png", optimize=True)
            print(name)
    for name, make in (("zoom", zoom), ("banner", banner)):      # the banner is made of others
        if name in (sys.argv[1:] or ("zoom", "banner")):
            make(), print(name)


if __name__ == "__main__":
    main()
