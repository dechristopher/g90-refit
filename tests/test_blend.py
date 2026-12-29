"""The see-through columns of the scope: every pixel as stock's graphics library has it, and in a fraction of the time."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_R3, UC_HOOK_CODE, Head
from test_keyer import HEAD

COLUMN, ONE_PIXEL = 0x0801588C, 0x08015820                       # stock's functions
CONTEXT, KEEPS_ALPHA, ALPHA = 0x200003DC, 0x200086ED, 0x20008460
SCREEN = (80 + 25 * np.random.default_rng(1).standard_normal(160)).clip(0, 360).astype(int)


class Both:
    """Stock and ours in the middle of a picture, with the same memory."""

    def __init__(self):
        self.stock, self.ours = Head("head"), Head("blend-head")
        h, seen = self.stock, []

        def look(uc, *_):
            if len(seen) < 1:
                seen.append((h.read(0x20000000, 0xB800), *(uc.reg_read(r) for r in (UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_R3))))

        h.u.hook_add(UC_HOOK_CODE, look, begin=COLUMN, end=COLUMN)
        h.spectrum(SCREEN)
        (self.ram, self.device, *_), = seen
        self.slow = [0]
        for m in (self.stock, self.ours):
            m.write(0x20000000, self.ram)
        self.ours.u.hook_add(UC_HOOK_CODE, lambda *_: self.slow.__setitem__(0, self.slow[0] + 1), begin=ONE_PIXEL, end=ONE_PIXEL)
        w = h.word
        self.context, objects = w(CONTEXT), w(0x20008740)
        self.picture = w(objects + 8 * w(self.context + 0x60) + 4) + 8
        self.marks = w(objects + 8 * w(self.picture + 0x14) + 4) + 8
        self.wide, self.high = struct.unpack("<2h", h.read(self.picture + 8, 4))

    def draw(self, x, y0, y1, change=lambda m: None):
        """The memory of both after this column, and how many pixels ours has left to stock."""
        out, self.slow[0] = [], 0
        for m in (self.stock, self.ours):
            m.write(0x20000000, self.ram)
            change(m)
            m.call(COLUMN, self.device, x, y0, y1)
            out.append(m.read(0x20000000, 0xB800))
        return *out, self.slow[0]


@pytest.fixture(scope="module")
def both():
    return Both()


@pytest.mark.parametrize("seed", range(6))
def test_every_pixel_is_as_in_stock(both, seed):
    """Any colours, any transparency, any column, on any picture. And so are the marks for what has been drawn."""
    rng = np.random.default_rng(seed)
    for _ in range(40):
        few = rng.integers(0, 65536, 1 + rng.integers(0, 6), dtype="<u2")
        few = np.append(few, few ^ (1 << rng.integers(0, 16))).astype("<u2")                # some that are nearly the same
        pixels = rng.choice(few, both.wide * both.high) if rng.random() < 0.6 else rng.integers(0, 65536, both.wide * both.high, dtype="<u2")
        ink, alpha, marks = int(rng.integers(0, 65536)), int(rng.integers(0, 256)), rng.bytes(20 * both.high)
        x, (y0, y1) = int(rng.integers(0, both.wide)), sorted(rng.integers(0, both.high, 2).tolist())
        if rng.random() < 0.1:
            y0, y1 = y1 + 1, y0                                  # nothing to draw
        corners = rng.integers(-40, 41, 4).tolist()              # of the picture, and of the marks: these may begin further out
        corners[2], corners[3] = corners[0] - corners[2] % 8, corners[1]

        def change(m):
            m.write(both.picture + 0x18, pixels.tobytes()), m.write(both.marks + 0x14, marks)
            m.write(both.picture + 4, struct.pack("<2h", *corners[:2])), m.write(both.marks, struct.pack("<2h", *corners[2:]))
            m.write(m.word(both.context + 0x3C), struct.pack("<I", ink)), m.write(ALPHA + m.word(m.word(0x200086FC) + 0x18), bytes([alpha]))

        stock, ours, slow = both.draw(x + corners[0], y0 + corners[1], y1 + corners[1], change)
        assert stock == ours and slow == 0
        assert y0 > y1 or stock != both.ram


@pytest.mark.parametrize("why,change", [
    ("inverts", lambda b, m: m.write(b.context + 0x10, bytes([m.read(b.context + 0x10, 1)[0] | 1]))),
    ("keeps the transparency", lambda b, m: m.write(KEEPS_ALPHA, b"\1")),
])
def test_what_it_does_not_know_is_left_to_stock(both, why, change):
    stock, ours, slow = both.draw(20, 3, 30, lambda m: change(both, m))
    assert stock == ours != both.ram and (slow == 28 or why == "inverts")


def test_without_marks(both):
    stock, ours, slow = both.draw(20, 3, 30, lambda m: (m.write(both.picture + 0x14, bytes(4)), m.write(both.marks + 0x14, bytes(20 * both.high))))
    assert stock == ours and slow == 0


def test_a_line_that_goes_straight_to_the_screen():
    """No picture in memory: stock's code draws it."""
    screens = []
    for names in (("head",), ("blend-head",)):
        h = Head(*names)
        h.lcd[:] = 0
        h.call(0x080153E0, 0x40FF20), h.call(0x08015488, 0x60)
        for x in range(30, 60):
            h.call(0x080164A4, x, 20, 90 + x % 7)
        screens.append(h.lcd.copy())
    assert (screens[0] == screens[1]).all() and screens[0][20:90, 30:60].all() and not screens[0][:, 60:].any()


@pytest.mark.parametrize("mode", [4, 2, 7])
def test_whole_pictures(mode):
    """With all other patches, at any span, received and sent."""
    rng = np.random.default_rng(mode)
    without, ours = Head(*(n for n in HEAD if n != "blend-head"), mode=mode), Head(*HEAD, mode=mode)
    for k in range(12):
        levels = (80 + 30 * rng.standard_normal(160) + (k % 5 == 0) * rng.integers(0, 200, 160)).clip(0, 360).astype(int)
        for h in (without, ours):
            h.write(SETTINGS + 0x58, bytes([33 + k % 7 if k % 3 else 0]))
            h.spectrum(levels, transmit=k % 8 == 7)
        assert (without.lcd == ours.lcd).all()


def milliseconds(h, pictures=3):
    h.time = h.clock(lambda ms: None, 0x20000FF0) if not hasattr(h, "time") else h.time
    before = h.time.us
    for _ in range(pictures):
        h.spectrum(SCREEN)
    return (h.time.us - before) / 1000 / pictures


def test_there_is_time_left_for_everything_else():
    """A new picture comes every 85 ms. Painting it took 82 of them with noise as it is on the air: the main unit puts that at level 8."""
    without, ours = Head(*(n for n in HEAD if n != "blend-head")), Head(*HEAD)
    assert milliseconds(without) > 70 and milliseconds(ours) < 36
    ours.call(ours.word(ours.syms["cw_view"] + 8) & ~1, 0, 1), ours.call(0x0800BCC0), ours.spectrum(SCREEN)
    assert milliseconds(ours) < 18                               # CW Focus
