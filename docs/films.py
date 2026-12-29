"""Makes the films in web/films, for the page that flashes. As with the pictures, the firmware itself draws every frame, in the emulator of the tests, and the
band has been made up. A film is one picture with all its different frames at 160 x 128, four in a row, and a list: a frame, for how many ms, the next frame ...

  uv run --with pytest --with unicorn --with numpy --with cryptography --with pillow --with playwright python docs/films.py [NAME...]
"""
import json
import struct
import sys

import numpy as np
from PIL import Image

from pictures import NEWER, PALETTE, REDRAW, ROOT, SCREEN, SPANS, Band, contact, day, desk, dial, go, knob, many, screen, test_sweep
from emu import SETTINGS
from test_cwview import CW_VIEW, Focus
from test_menu import CLOSE, EXIT, OPEN, PIN
from test_scroll import MORE, SCOPE

CALLED = 22                                                      # letters of the CQ that are there when the film begins
OUT, FRAME = ROOT / "web/films", 90                              # ms; the main unit sends one every 85
FUNC, LOCK, HZ = 0x21, 0x81, 14_061_500


class Film:
    """What the radio shows, for as long as it does."""

    def __init__(self):
        self.steps = []

    def add(self, lcd, ms=FRAME):
        now = np.asarray(lcd)[:128].astype(np.uint16).copy()
        if self.steps and (self.steps[-1][0] == now).all():
            self.steps[-1][1] += ms
        else:
            self.steps.append([now, ms])

    def save(self, name):
        frames, order = [], []
        for picture, ms in self.steps:
            n = next((i for i, other in enumerate(frames) if (other == picture).all()), len(frames))
            if n == len(frames):
                frames.append(picture)
            order += n, round(ms)
        wide = 4                                                 # frames side by side: a picture may not be higher than 16383
        sheet = Image.new("RGB", (160 * wide, 128 * -(-len(frames) // wide)))
        for i, picture in enumerate(frames):
            sheet.paste(screen(picture), (i % wide * 160, i // wide * 128))
        OUT.mkdir(exist_ok=True)
        sheet.save(OUT / f"{name}.webp", lossless=True, quality=100, method=6)
        (OUT / f"{name}.json").write_text(json.dumps(order, separators=(",", ":")) + "\n")
        print(name, len(frames), "frames,", round(sum(order[1::2]) / 1000, 1), "s,", (OUT / f"{name}.webp").stat().st_size, "bytes")


class Radio(Focus):
    """With the band in front of it, and somebody at its knobs."""

    def __init__(self, span=16000, way=0, before=80, **kw):
        kw.setdefault("freq", HZ)
        super().__init__(big=0, **kw)
        self.film, self.band, self.span = Film(), Band(), span
        self.h.write(PALETTE, b"\0"), self.h.write(SETTINGS + 0x58, bytes([40 + SPANS.index(span) if span != 48000 else 0]))
        self.h.write(MORE, struct.pack("<H", way << 9))
        self.go(before, False)

    def send(self, **data):
        super().send(**data)
        if getattr(self, "label", 0):
            self.h.write(0x20005688, struct.pack("<I", self.label))

    def go(self, frames=1, seen=True):
        for _ in range(frames):
            code = self.h.read(SETTINGS + 0x58, 1)[0]
            span, way = SPANS[code - 40 if code else 0], self.h.read(MORE + 1, 1)[0] >> 1 & 3
            place = self.h.word(SCOPE + 4)
            middle = place * (span // 20) / 8 - HZ if way else self.h.word(SETTINGS + 4) - HZ
            self.label = way and 1 << 31 | code << 16 | place & 0xFFFF
            self.levels = self.band.levels(span, middle)
            self.frame(signal=256 - 73)
            if seen:
                self.film.add(self.h.lcd)
        return self

    def tune(self, hz):
        self.h.write(SETTINGS + 4, self.h.word(SETTINGS + 4) + hz)

    def again(self):
        self.h.write(REDRAW, 0x3FFF), self.h.call(SCREEN)


def zoom():
    """The span, by FUNC and LOCK and the dial, down to a few stations."""
    d = Radio(48000, on=0, decoder=False)
    d.go(16), d.press(FUNC), d.press(LOCK), d.go(4)
    for n in range(15):
        d.turn(1), d.go(4 if n < 14 else 24)
    return d.film


def cw():
    """CW Focus: a contact, from the end of the CQ on, and at last the same text in large letters."""
    d, count = Radio(8000, on=1, decoder=True), []

    def seen():
        count.append(1)
        if len(count) > 2 * CALLED:
            d.film.add(d.h.lcd, 72)
    contact(d, lambda n: d.go(n, False), each=2, seen=seen)
    d.tx = 0
    d.data.clear()
    d.go(5), d.h.write(CW_VIEW, b"\3"), d.again(), d.go(20)
    return d.film


def tune():
    """VFO Scroll on Push: the scope stands still, and the filter moves across it."""
    d = Radio(16000, way=2, on=1, decoder=False)
    d.go(6)
    for hz, frames in ((100, 8), (200, 13), (0, 7), (-200, 8), (-300, 17), (0, 7), (200, 9), (100, 14), (0, 14)):
        for _ in range(frames):
            d.tune(hz), d.go(1)
    return d.film


def sweep():
    """The SWR of one band, a look along the curve, and then all bands."""
    film, station = Film(), test_sweep.station(many, 7_061_500)
    wait, every = station.wait, [85]

    def watched(ms):
        for _ in range(ms):
            wait(1)
            if station.ms % every[0] == 0:
                film.add(station.d.h.lcd, 85)

    def look(ms, then=85):
        return lambda: (film.add(station.d.h.lcd, ms), every.__setitem__(0, then))
    station.d.h.on_delay = watched
    along = [act for way, n in ((1, 16), (-1, 26), (1, 9)) for act in [("dial", way), look(70)] * n]
    station.page(look(900), test_sweep.SWEEP, look(900), *along, look(900, then=255), test_sweep.DIAL_KEY, look(500, then=255), test_sweep.SWEEP, look(2200), EXIT)
    return film


def menu():
    """Finds CW Focus, turns it on, and pins it to the favorites."""
    d, film = desk(), Film()
    down = 14                                                    # from Speed to CW Focus
    acts = [go("RIT"), EXIT] + [("dial", -1)] * 3 + [OPEN] + [("dial", 1)] * down + [knob(1), PIN, CLOSE]
    for i, picture in enumerate(d.system(*acts)[1:]):
        film.add(picture, 900 if i == 0 else 330 if i < 3 else 900 if i in (3, 4) else 210 if i < 4 + down else 1300)
    return film


def colors():
    """More contrast, four of the palettes, and Daylight. The waterfall begins anew each time, so it has to fill first."""
    d = Radio(16000, on=1, decoder=False)
    contrast = lambda n: d.h.write(NEWER + 4, bytes([d.h.read(NEWER + 4, 1)[0] & 15 | (n | (2 - n) << 2) << 4]))
    contrast(0), d.again(), d.go(75, False), d.go(14)
    for palette in (0, 2, 3, 4, 5):
        contrast(2), d.h.write(PALETTE, bytes([palette])), d.again(), d.go(75, False), d.go(14 if palette == 0 else 11)
    d.h.write(PALETTE, b"\0"), day(d.h), d.again(), d.go(75, False), d.go(22)
    return d.film


FILMS = {f.__name__: f for f in (zoom, cw, tune, sweep, menu, colors)}

if __name__ == "__main__":
    for which in sys.argv[1:] or FILMS:
        FILMS[which]().save(which)
