"""The CW decoder's line on the head unit: a ticker that enters at the right, below a strip of waterfall."""
import random

import numpy as np
import pytest
from emu import SETTINGS, Head
from test_keyer import HEAD, SIGNS

SCOPE, TOP, STOCK_TOP = 76, 107, 113                             # first row of the spectrum, and of the waterfall with and without the decoder
BAR, LINE, GREEN = 118, 127, 0x07E0                              # first row of the bar below it; underline of prosigns
rng = np.random.default_rng(5)
FRAMES = [np.clip(rng.normal(12, 6, 160), 0, 60).astype(int) for _ in range(40)]


def switch(h):
    h.call(0x0800AE44, 1)                                        # the stock key handler that turns the decoder on and off


def show(h, text, frames=1):
    for levels in FRAMES[:frames]:
        h.write(0x2000568C, text.encode().ljust(28, b"\0"))
        h.spectrum(levels)


def glyphs(text):
    """The same characters, printed by the firmware's own font at a known place."""
    h = Head(*HEAD)
    h.lcd[:] = 0
    h.call(0x080153C4, 0x08022E34), h.call(0x080153E0, 0xFF00)
    for i, c in enumerate(text):
        h.call(0x08016F54, ord(c), 6 * i, 0)
    return h.lcd[:8, :6 * len(text)] == GREEN


@pytest.mark.parametrize("text", ["", "E", "CQ CQ DE", "CQ CQ DE N0CALL/P PSE K ,", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "0CQ CQ DE N0CALL/P PSE K ,;"])
def test_the_text_ends_at_the_right_in_whole_characters(text):
    h = Head(*HEAD)
    switch(h), show(h, text)
    bar, shown = h.lcd[BAR:], text[-25:]
    assert not bar[0].any() and not bar[9].any() and not bar[:, :5].any() and not bar[:, 155:].any()
    assert set(np.unique(bar)) <= {0, GREEN}
    left = 155 - 6 * len(shown)
    assert not bar[:, 5:left].any() and (not shown or ((bar[1:9, left:155] == GREEN) == glyphs(shown)).all())


def expected(text):
    """The 25 columns, and the underlined pixels of the screen's width. A prosign that does not fit at the left is not there at all."""
    shown, line = "", np.zeros(160, bool)
    for c in reversed(text):
        letters = SIGNS.get(c, c)
        if len(shown) + len(letters) > 25:
            break
        shown = letters + shown
        if c in SIGNS:
            x = 155 - 6 * len(shown)
            line[x:x + 6 * len(letters) - 1] = True              # one pixel between two prosigns
    return shown.rjust(25), line


def test_prosigns_are_underlined_and_never_cut():
    h, r = Head(*HEAD), random.Random(1)
    switch(h)
    texts = ["TU \1", "\6\3 \2\5\4", "\1" + "X" * 23, "\1" + "X" * 24, "\6" + "X" * 23, "\6" + "X" * 22, "\6" * 9, "A\2" + "X" * 24, "\7\x1f"]
    texts += ["".join(r.choice([*SIGNS, " ", "E", "5"]) for _ in range(27)) for _ in range(25)]
    for text in texts:
        show(h, text)
        shown, line = expected(text)
        if text != texts[8]:                                     # those are no prosigns, and have no letters
            assert ((h.lcd[BAR + 1:LINE, 5:155] == GREEN) == glyphs(shown)).all()
        assert ((h.lcd[LINE] == GREEN) == line).all() and not h.lcd[BAR].any()


def test_each_new_character_moves_the_text_one_place_to_the_left():
    h, text = Head(*HEAD), "CQ TEST DE N0CALL/P N0CALL/P TEST"
    switch(h)
    show(h, "A")
    old = h.lcd[BAR:].copy()
    for n in range(1, len(text) + 1):
        show(h, ("A" + text[:n])[-27:])
        new = h.lcd[BAR:].copy()
        assert (new[:, 5:149] == old[:, 11:155]).all() and (new[1:, 149:155] == GREEN).any() == (text[n - 1] != " ")
        old = new


def test_nothing_is_left_behind_when_the_decoder_is_switched_on():
    h = Head(*HEAD)
    show(h, "", 20)                                              # the waterfall fills all of it
    assert (h.lcd[STOCK_TOP:] != 0).any(axis=1).all()
    switch(h), show(h, "\1")
    shown = np.zeros((10, 160), bool)
    shown[1:9, 143:155], shown[9, 143:154] = glyphs("SK"), True
    assert ((h.lcd[BAR:] == GREEN) == shown).all() and set(np.unique(h.lcd[BAR:])) == {0, GREEN}


def test_nothing_is_left_behind_when_the_text_gets_shorter():
    h = Head(*HEAD)
    switch(h), show(h, "W" * 27), show(h, "")
    assert not h.lcd[BAR:].any()


def test_the_waterfall_goes_on_above_it():
    ours, stock = Head(*HEAD), Head("head")
    for h in (ours, stock):
        show(h, "", 5)
    assert (ours.lcd[STOCK_TOP:] == stock.lcd[STOCK_TOP:]).all()
    switch(ours)
    for levels in FRAMES[5:30]:
        ours.write(0x2000568C, b"CQ".ljust(28, b"\0"))
        ours.spectrum(levels), stock.spectrum(levels)
        assert (ours.lcd[TOP:BAR] == stock.lcd[STOCK_TOP:STOCK_TOP + 11]).all() and len(np.unique(ours.lcd[TOP:BAR])) > 20
    switch(ours)                                                  # off again: all of it is back, with what happened meanwhile
    ours.spectrum(FRAMES[30]), stock.spectrum(FRAMES[30])
    assert (ours.lcd[STOCK_TOP:] == stock.lcd[STOCK_TOP:]).all()


def test_the_rest_of_the_screen_is_as_in_stock():
    ours, stock = Head("colour-head", "decoder-head"), Head("head")
    for h in (ours, stock):
        switch(h), show(h, "CQ CQ DE N0CALL", 8)
    assert (ours.lcd[:SCOPE] == stock.lcd[:SCOPE]).all()
    assert ours.read(SETTINGS, 0x60) == stock.read(SETTINGS, 0x60)


def test_it_also_works_while_transmitting():
    h = Head(*HEAD)
    switch(h)
    h.write(0x2000568C, b"TU 5NN".ljust(28, b"\0")), h.spectrum(FRAMES[0], transmit=True)
    assert ((h.lcd[BAR + 1:LINE, 119:155] == GREEN) == glyphs("TU 5NN")).all()


# ---- the spectrum above it: one section of six less ----

CLEAR = slice(1, 75)                                             # no label, passband or transmit line; stock has another colour for column 0


def trace(h, bottom):
    """How many rows the trace, the greenest pixel of its column, is above the bottom row."""
    green = h.lcd[SCOPE:bottom + 1, CLEAR] >> 5 & 63
    assert ((green > 44).sum(axis=0) == 1).all()
    return bottom - SCOPE - green.argmax(axis=0)


def test_the_trace_is_squeezed_and_not_cut_off():
    off, on = Head(*HEAD), Head(*HEAD)
    switch(on)
    for levels in (np.arange(160) % 45, np.zeros(160, int), np.full(160, 500)):
        for h in (off, on):
            show(h, "")                                          # something else before
            for _ in range(12):                                  # the trace falls slowly
                h.spectrum(levels)
        full, less = trace(off, 112), trace(on, 106)
        assert (full == np.minimum(levels[CLEAR], 35)).all()
        assert (less == np.minimum((levels[CLEAR] * 5 + 3) // 6, 29)).all()


def test_grid_and_labels_stay_where_they_are():
    off, on = Head(*HEAD), Head(*HEAD)
    switch(on)
    for h in (off, on):
        h.write(SETTINGS + 0x54, 2 * -250 << 16 | 120)           # XIT and RIT
        for _ in range(3):
            h.spectrum(np.zeros(160, int))
    assert (off.lcd[:SCOPE + 29] == on.lcd[:SCOPE + 29]).all()   # five sections; the trace, at 0, tints the last row above it
    assert np.flatnonzero(on.lcd[SCOPE:TOP, 5]).tolist() == [0, 6, 12, 18, 24, 29, 30]                # 29 is that tint
    grey = on.lcd[SCOPE, 5]
    label = (on.lcd[SCOPE:SCOPE + 24, 94:158] != 0) & (on.lcd[SCOPE:SCOPE + 24, 94:158] != grey)
    label &= ~np.isin(np.arange(94, 158), [x for x in range(94, 158) if label[17:, x - 94].any()])               # the lines for RIT and XIT
    assert np.flatnonzero(label.any(axis=1)).max() == 15         # the last row of the lower one


def test_noise_stays_below_the_labels():
    """The levels that the main unit really sends for noise: half of them 8, 1 % above 12, zoomed in all the way 1 % above 16."""
    h = Head(*HEAD)
    switch(h)
    for level in (8, 12, 16):
        for _ in range(8):
            h.spectrum(np.full(160, level))
        row = 30 - trace(h, 106)[0]
        assert row > 15


@pytest.mark.parametrize("patches", [HEAD, ("colour-head", "decoder-head")])
def test_nothing_is_different_once_the_decoder_is_off_again(patches):
    used, never = Head(*patches), Head(*patches)
    locks = used.word(0x2000870C + 0x1C)
    for n in range(4):
        switch(used)
        for levels in FRAMES[8 * n:8 * n + 6]:
            used.write(0x2000568C, b"CQ DE N0CALL \1".ljust(28, b"\0"))
            used.spectrum(levels), never.spectrum(levels)
            assert not (used.lcd == never.lcd).all()
        switch(used)
        for levels in FRAMES[8 * n + 6:8 * n + 8]:
            used.spectrum(levels), never.spectrum(levels)
            assert (used.lcd == never.lcd).all()
    assert used.word(0x2000870C + 0x1C) == locks


def test_comm_lost_uses_the_same_rows():
    """No frames for eight seconds. The message is drawn by the same painter, and must not cover the waterfall."""
    h = Head(*HEAD)
    switch(h), show(h, "CQ", 12)
    below = h.lcd[TOP:].copy()
    h.write(0x20000286, b"\0\0"), h.call(0x0800C170)
    seen = []
    for _ in range(120):
        h.call(0x0800C170)
        assert (h.lcd[TOP:] == below).all()
        seen.append(h.lcd[SCOPE:TOP].any(axis=1).tolist())
    text = [15 <= row < 22 for row in range(31)]
    assert text in seen and [False] * 31 in seen                 # it blinks
    show(h, "CQ")
    assert (h.lcd[SCOPE:TOP] != 0).any(axis=1).all()
