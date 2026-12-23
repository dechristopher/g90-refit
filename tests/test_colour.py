"""Palettes for the scope and the waterfall, and the colour of the decoder's text."""
import numpy as np
import pytest
from emu import SETTINGS, Head
from test_decoder import BAR, FRAMES, LINE, SCOPE, STOCK_TOP, TOP, switch
from test_keyer import HEAD, LINES_BACK
from test_menu import EXIT, PREV, SAVE, Menus

COLOURS = 0x20007FDB                                             # bits 0 to 3 the palette, 4 to 7 the text
PALETTES, TEXTS = 10, 8
GREEN, AMBER, LIGHT_BLUE = (0, 255, 0), (255, 190, 0), (106, 206, 255)


def head(colours=0, decoder=False, text="CQ \1 DE", offsets=0, patches=HEAD, frames=FRAMES[:16]):
    h = Head(*patches)
    h.write(COLOURS, bytes([colours])), h.write(SETTINGS + 0x54, offsets)
    if decoder:
        switch(h)
    for levels in frames:
        h.write(0x2000568C, text.encode().ljust(28, b"\0") if decoder else bytes(28))
        h.spectrum(levels)
    return h


def ramp(colours, decoder=False):
    """The colours of the waterfall for the levels 0 to 39."""
    h = head(colours, decoder, frames=[np.arange(160) // 4] * 16)
    rows = h.rgb()[TOP:BAR] if decoder else h.rgb()[STOCK_TOP:]
    assert (rows == rows[0]).all() and (rows[0].reshape(40, 4, 3) == rows[0, ::4, None]).all()
    return rows[0, ::4].astype(int)


def light(rgb):
    return rgb @ (0.299, 0.587, 0.114)


@pytest.mark.parametrize("colours", [0, 0xFF, 0x0F, 0xF0, 0x9A])
def test_without_a_choice_everything_looks_like_stock(colours):
    ours, stock = head(colours), head(patches=("zoom-head",))    # which adds the amber line, and changes no colour
    assert (ours.lcd[SCOPE:] == stock.lcd[SCOPE:]).all() and len(np.unique(ours.lcd[STOCK_TOP:])) > 20
    with_text, usual = head(colours, True), head(0, True)
    assert (with_text.lcd == usual.lcd).all()
    text = with_text.rgb()[BAR:]
    assert {tuple(c) for c in text.reshape(-1, 3)} == {(0, 0, 0), GREEN}


def test_the_classic_waterfall_is_stocks_with_and_without_the_decoder():
    stock = Head("head")
    for _ in range(16):
        stock.spectrum(np.arange(160) // 4)
    want = stock.rgb()[STOCK_TOP, ::4]
    assert (ramp(0) == want).all() and (ramp(0, True) == want).all()


@pytest.mark.parametrize("n", range(1, PALETTES))
def test_a_palette_gets_brighter_with_the_level(n):
    colours = ramp(n)
    assert (colours == ramp(n, True)).all()
    steps = np.diff(light(colours[:37]))
    assert (steps > -2.5).all() and light(colours[0]) < 12 and light(colours[36]) > 190       # 5 or 6 bits a colour: not quite even
    assert (colours[36:] == colours[36]).all()
    noise, weak = colours[8], colours[14]
    assert light(noise) < 60 and np.abs(weak - noise).sum() > 60


def test_palettes_and_texts_differ():
    ramps = [ramp(n).tobytes() for n in range(PALETTES)]
    assert len(set(ramps)) == PALETTES
    texts = [head(n << 4, True, frames=FRAMES[:2]).rgb()[LINE].max(axis=0).tobytes() for n in range(1, TEXTS)]
    assert len(set(texts)) == TEXTS - 1


@pytest.mark.parametrize("n", range(PALETTES))
def test_only_the_scope_changes(n):
    offsets = 2 * 300 << 16 | 120                                # XIT +300, RIT +120
    usual, ours = head(0, offsets=offsets), head(n, offsets=offsets)
    assert (ours.lcd[:SCOPE] == usual.lcd[:SCOPE]).all()
    a, b = usual.rgb()[SCOPE:STOCK_TOP], ours.rgb()[SCOPE:STOCK_TOP]
    label = (a[:16, 90:] == GREEN).all(axis=2)
    colour = b[:16, 90:][label]
    assert label.sum() > 150 and (colour == colour[0]).all()     # dBm, RIT and XIT are as bright as the trace ...
    for line in (AMBER, LIGHT_BLUE):                             # ... and the lines keep their colours
        at = np.abs(a.astype(int) - line).sum(axis=2) < 40
        assert at.sum() > 5 and (a[at] == b[at]).all()
        assert np.abs(b[at].astype(int) - colour[0]).sum(axis=1).min() > 60
    empty = (a == b).all(axis=2)
    assert empty[:4, :60].all()                                  # the grid


@pytest.mark.parametrize("n", range(PALETTES))
@pytest.mark.parametrize("text", [0, 2, 5])
def test_the_text_has_its_own_colour_or_that_of_the_trace(n, text):
    h = head(text << 4 | n, True, frames=FRAMES[:2])
    letters = h.rgb()[BAR:LINE]
    seen = {tuple(int(v) for v in c) for c in letters.reshape(-1, 3)} - {(0, 0, 0)}
    line = {tuple(int(v) for v in c) for c in h.rgb()[LINE]} - {(0, 0, 0)}
    assert len(seen) == 1 == len(line)
    assert np.abs(np.array(*seen) - np.array(*line)).max() <= 9  # prosigns are underlined in the same one; the library rounds in its way
    label = h.rgb()[SCOPE:SCOPE + 9, 114:]
    trace = max(({tuple(int(v) for v in c) for c in label.reshape(-1, 3)}), key=lambda c: light(np.array(c)))
    assert seen == ({trace} if text == 0 else {(255, 255, 255)} if text == 2 else {(0, 222, 255)})


def test_choosing_them_in_the_system_menu():
    d = Menus(choices=0x030205)
    here = [PREV] * 4                                            # Version, Battery, Decoder Color, Scope Colors
    seen = d.system(*here, *[("dial", 1)] * PALETTES, ("filter", 0), EXIT)
    assert seen[3][0] == "12.Scope Colors:" and d.h.read(COLOURS, 1) == b"\0"
    pictures = [p for _, p in seen[3:]]
    assert len({p[48:80].tobytes() for p in pictures[:PALETTES]}) == PALETTES == len({p[85].tobytes() for p in pictures[:PALETTES]})
    assert (pictures[PALETTES] == pictures[0]).all()             # and round again
    assert all(not p[81:95, :16].any() and not p[81:95, 144:].any() for p in pictures)
    d.system(("dial", -1), SAVE)
    assert d.h.read(COLOURS - 3, 4) == bytes([5, 2, 3, PALETTES - 1]) == d.h.read(0x0803E803 - 3, 4)
    seen = d.system(PREV, PREV, *[0x22] * 3, *[("dial", 1)] * 3, SAVE)
    assert seen[4][0] == "13.Decoder Color:" and d.h.read(COLOURS - 3, 4) == bytes([5, 2, 3, 3 << 4 | PALETTES - 1])
    d.h.write(COLOURS - 3, bytes(4)), d.h.call(0x0800FD58), d.h.call(0x08010D40)               # as at power-on
    assert d.h.read(COLOURS - 3, 4) == bytes([5, 2, 3, 3 << 4 | PALETTES - 1])


def test_a_choice_that_was_never_saved():
    d = Menus(choices=0xFFFFFFFF)
    d.system(*[PREV] * 4, ("dial", 1), SAVE)
    assert d.h.read(COLOURS, 1) == b"\1"
    d = Menus(choices=0xFFFFFFFF)
    d.system(*[PREV] * 3, ("dial", 2), SAVE)
    assert d.h.read(COLOURS, 1) == b"\x20"


def test_the_sample_is_gone_on_the_next_line():
    plain, d = Menus(), Menus()
    battery, = [p for t, p in plain.system(PREV, PREV, EXIT) if "Battery" in t]
    seen = d.system(*[PREV] * 4, 0x22, 0x22, EXIT)
    assert [t.split(".")[1] for t, _ in seen] == ["Version:", "Battery:", "Decoder Color:", "Scope Colors:", "Decoder Color:", "Battery:"]
    assert (seen[-1][1][16:104] == battery[16:104]).all() and (seen[4][1] == seen[2][1]).all()
    text, = {tuple(c) for c in d_rgb(d, seen[4][1])[84:92].reshape(-1, 3)} - {(0, 0, 0)}
    assert text == GREEN


def d_rgb(d, picture):
    d.h.lcd[:] = picture
    return d.h.rgb()


def test_the_order_of_our_lines():
    seen = Menus().system(*[PREV] * max(LINES_BACK.values()), EXIT)
    assert {name: [t.split(".")[1] for t, _ in seen].index(name) + 1 for name in LINES_BACK} == LINES_BACK
