"""Palettes for the scope and the waterfall, and the colour of the decoder's text."""
import numpy as np
import pytest
from emu import SETTINGS, Head
from test_decoder import BAR, FRAMES, LINE, SCOPE, STOCK_TOP, TOP, switch
from screen import choices, page
from test_define import power_on
from test_keyer import HEAD
from test_menu import CLOSE, EXIT, FLASH, STORED, desk, dial, go, knob, marked
from test_xit import DIAL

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
    old_look = tuple(n for n in HEAD if n != "usual-head")       # which has colours for RIT and XIT
    ours, stock = head(colours, patches=old_look), head(patches=("zoom-head",))      # which adds the amber line, and changes no colour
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


# ---- contrast, and Daylight's own colours ----

CONTRAST, STOCKS, MEDIUM, HIGH = 0x20008948 + 4, 0, 1, 2
NOISE = np.random.default_rng(8).normal(8, 1.7, (16, 160)).clip(2, 14).round().astype(int)     # as the main unit sends it: 1 % of it above 12


def shown(palette=0, contrast=None, on=False, levels=None):
    """The waterfall as the eye sees it: its lowest four rows. contrast: chosen, else never."""
    h = Head(*HEAD)
    h.write(COLOURS, bytes([palette]))
    if on:
        from test_daylight import day
        day(h)
    raw = 15 if contrast is None else contrast | (2 - contrast) << 2
    h.write(CONTRAST, bytes([raw << 4]))
    for row in np.tile(np.arange(160) // 4, (16, 1)) if levels is None else levels:
        h.spectrum(row)
    return h.rgb()[124:128].astype(int), h


def ladder(*args, **kw):
    """The colours of the levels 0 to 39."""
    return shown(*args, **kw)[0][0, ::4]


@pytest.mark.parametrize("n", range(PALETTES))
def test_contrast_pushes_the_noise_down_and_weak_stations_up(n):
    stock, medium, high = (light(ladder(n, c)) if n else np.arange(40) for c in (STOCKS, MEDIUM, HIGH))
    if not n:                                                    # stock's are not in the order of their brightness: which level is it?
        plain = ladder(0, STOCKS)
        medium, high = (np.array([np.abs(plain - c).sum(axis=1).argmin() for c in ladder(0, k)]) for k in (MEDIUM, HIGH))
    away = lambda a, b: (a[b] - a[8])
    assert away(high, 13) > away(medium, 13) > 1.2 * away(stock, 13) > 0                       # a weak station and the noise
    assert high[8] < medium[8] < stock[8] and high[6] <= medium[6] <= stock[6]
    assert high[13] > stock[13] - 3 and high[20] > stock[20] and high[37] == medium[37] == stock[37] or not n
    for curve in medium, high:
        assert (np.diff(curve[:37]) > -2.6).all()


def test_contrast_is_stocks_as_long_as_nobody_chooses():
    want = ladder(0, STOCKS)
    assert (ladder(0) == want).all()
    for raw in (0, 0x03, 0x30, 0xC0, 0xF0, 0xFF):                # never saved, from an older version, and only Daylight's
        h = Head(*HEAD)
        h.write(CONTRAST, bytes([raw]))
        for _ in range(16):
            h.spectrum(np.arange(160) // 4)
        assert (h.rgb()[124, ::4] == want).all()


@pytest.mark.parametrize("n", range(PALETTES))
def test_in_daylight_stations_are_ink_on_paper(n):
    """High is what it begins with. The noise is nearly white, and each stronger level is darker."""
    seen = light(ladder(n, on=True))
    assert (ladder(n, on=True) == ladder(n, HIGH, on=True)).all()
    assert seen[0] > 235 and seen[8] > 222 and seen[13] < 190 and (seen[20:] < 125).all()       # some end in yellow, which is not quite so dark
    assert (np.diff(seen[:18]) < 4).all()
    noise = light(shown(n, on=True, levels=NOISE)[0]).ravel()
    assert np.median(noise) > 222 and np.percentile(noise, 3) > seen[13] - 1
    before = light(ladder(n, STOCKS, on=True))
    assert seen[8] - seen[13] > 1.5 * (before[8] - before[13]) > 0


def test_the_empty_band_is_no_longer_dark_in_classic():
    """Up to V1.142 it was a dark teal, because stock's blue was turned round."""
    for contrast, least in ((STOCKS, 170), (MEDIUM, 205), (HIGH, 235)):
        band = shown(0, contrast, True, np.full((16, 160), 8))[0]
        assert light(band).min() > least and (band[..., 2] >= band[..., 0]).all()


@pytest.mark.parametrize("n", range(PALETTES))
def test_the_scope_in_daylight(n):
    """A dark trace, the same colour for the signal strength, and a grid that keeps in the background."""
    levels = np.full(160, 10)
    levels[60:100] = 24
    _, h = shown(n, on=True, levels=np.tile(levels, (24, 1)))
    ground = h.rgb()[76:113].astype(int)
    trace = ground[36 - 24, 70]
    contrast_ = lambda a, b: (max(light(a), light(b)) / 255 + 0.05) / (min(light(a), light(b)) / 255 + 0.05)
    assert contrast_(trace, np.array([255] * 3)) > 2.4 and light(trace) < 130
    grid = ground[6, 5:18]
    assert (grid == grid[0]).all() and 222 < light(grid[0]) < 240
    fill_ = ground[36 - 12, 70]
    assert light(trace) + 60 < light(fill_) < 225                # and what is below it is between the two
    from test_daylight import by_day
    _, dark = shown(n, STOCKS, levels=np.tile(levels, (24, 1)))
    below = slice(76 + 36 - 22, 76 + 36), slice(63, 78)          # half transparent as in the dark, so that grid and passband can be seen
    rows = [r for r in range(22) if (r + 14) % 6]
    assert (h.lcd[below][rows] == by_day(dark.lcd[below][rows])).all()


def test_the_line_for_contrast():
    """The dark screen and Daylight have one each. The sample shows what it does."""
    d = desk()
    said = lambda *acts: [marked(p)[1] for p in d.system(go("Contrast"), *acts, CLOSE)]
    first, second, third, back = d.system(go("Contrast"), knob(1), knob(1), knob(-2), CLOSE)
    assert [marked(p) for p in (first, second, third, back)] == [("Contrast", v) for v in ("Stock", "Medium", "High", "Stock")]
    assert (first[98:112] != second[98:112]).any() and (second[98:112] != third[98:112]).any() and (first == back).all()
    d.system(go("Daylight"), knob(1), CLOSE), d.system(go("Contrast"), knob(-1), CLOSE)          # one down from High
    d.h.call(0x0800FF44), power_on(d.h)
    assert d.h.read(CONTRAST, 1)[0] >> 4 == 1 << 2 | 0
    d.system(go("Daylight"), knob(-1), CLOSE)
    assert said(knob(1)) == ["Stock", "Medium"]
    d.system(go("Stuck Key"), knob(1), CLOSE)
    assert said(knob(1)) == ["Medium", "High"] and marked(d.system(go("Stuck Key"), CLOSE)[0])[1] == "20 s"
    assert d.h.read(CONTRAST, 1)[0] == 1 << 6 | 2 << 4 | 4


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
    assert label.sum() > 70 and (colour == colour[0]).all()      # the signal strength is as bright as the trace ...
    for line in (AMBER, LIGHT_BLUE):                             # ... and RIT, XIT and their lines keep their colours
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
    d = desk()
    d.h.write(STORED, bytes([5, 2, 3, 0])), d.h.call(0x0800FD6C)               # the user defines are beside them
    seen = d.system(go("Palette"), *[knob(1)] * PALETTES, CLOSE)
    assert len({p[105].tobytes() for p in seen[:PALETTES]}) == PALETTES and (seen[PALETTES] == seen[0]).all()          # and round again
    assert all(not p[98:110, :16].any() and not p[98:110, 144:].any() for p in seen)
    d.system(knob(-1), CLOSE)
    assert d.h.read(STORED, 4) == bytes([5, 2, 3, PALETTES - 1]) == d.h.read(FLASH, 4)
    d.system(dial(2), *[knob(1)] * 3, CLOSE)
    assert d.h.read(STORED, 4) == bytes([5, 2, 3, 3 << 4 | PALETTES - 1])
    d.h.write(STORED, bytes(4)), d.h.call(0x0800FD58), d.h.call(0x08010D40)               # as at power-on
    assert d.h.read(STORED, 4) == bytes([5, 2, 3, 3 << 4 | PALETTES - 1])


def test_a_choice_that_was_never_saved():
    for line, clicks, want in (("Palette", 1, b"\1"), ("Decoder", 2, b"\x20")):
        d = desk()
        d.h.write(COLOURS, b"\xff"), d.h.call(0x0800FD6C)
        d.system(go(line), knob(clicks), CLOSE)
        assert d.h.read(COLOURS, 1) == want


def test_the_samples_are_what_the_scope_and_the_decoder_look_like():
    d, h = desk(), Head(*HEAD)
    seen = d.system(go("Palette"), DIAL, *[dial(1)] * PALETTES, EXIT, CLOSE)[1:-1]
    names = sum(choices(seen[0]).names, [])
    assert len(names) == PALETTES
    for n, picture in enumerate(seen[:PALETTES]):
        assert choices(picture).at == names[n]
        h.lcd[:] = picture
        shown = h.rgb()[100, 16:144][[level * 128 // 37 for level in range(37)]].astype(int)
        assert np.abs(shown - ramp(n)[:37]).max() <= 9           # the library rounds in its way
    seen = d.system(dial(2), DIAL, *[dial(1)] * TEXTS, EXIT, CLOSE)[1:-1]
    for n, picture in enumerate(seen[:TEXTS]):
        h.lcd[:] = picture
        colour, = {tuple(int(v) for v in c) for c in h.rgb()[78:90].reshape(-1, 3)} - {(0, 0, 0)}
        letters = head(n << 4, True).rgb()[BAR:LINE]
        assert colour in {tuple(int(v) for v in c) for c in letters.reshape(-1, 3)}
