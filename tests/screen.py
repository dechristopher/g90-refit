"""Reads the menus off the screen, with the firmware's own fonts. A cell that is not a letter in one colour on another one is an error."""
import functools
from collections import namedtuple

import numpy as np
from emu import Head

WHITE, BLACK, GREEN, GRAY = 0xFFFF, 0, 0x07E0, 0x9492
SMALL, LARGE = (0x08022E34, 6, 8), (0x080210AC, 8, 14)
TABS = {"Radio": 7, "Screen": 6, "Audio": 6, "Mic": 5, "User": 7}                              # and the number of lines
Page = namedtuple("Page", "tab lines at digit keys")             # lines: (name, value); digit: which letter of the value is marked
List = namedtuple("List", "title names was at keys bar")         # names: columns of names; was, at: the green one, the marked one


@functools.cache
def letters(font):
    h, (address, width, height), known = Head("head"), font, {}
    h.call(0x080153C4, address), h.call(0x080153E0, 0xFFFFFF), h.call(0x080153DC, 0)
    for c in range(32, 127):
        h.lcd[:] = 0
        h.call(0x08016F54, c, 0, 0)
        assert not h.lcd[height:].any() and not h.lcd[:, width:].any()
        known.setdefault((h.lcd[:height, :width] != 0).tobytes(), chr(c))
    return known


def cell(picture, x, y, font):
    """(letter, its colour, the colour around it)"""
    known, part = letters(font), picture[y:y + font[2], x:x + font[1]]
    colours = [int(c) for c in np.unique(part)]
    if len(colours) == 1:
        return " ", None, colours[0]
    assert len(colours) == 2, f"no letter at {x}, {y}"
    found = [(known[(part == ink).tobytes()], ink, paper) for ink, paper in (colours, colours[::-1]) if (part == ink).tobytes() in known]
    assert len(found) == 1, f"no letter at {x}, {y}"
    return found[0]


def text(picture, x, y, count, font=LARGE):
    """(text, colour of its letters, colours around them)"""
    cells = [cell(picture, x + font[1] * i, y, font) for i in range(count)]
    inks = {ink for _, ink, _ in cells} - {None}
    return "".join(c for c, _, _ in cells), inks, [paper for _, _, paper in cells]


def keys(picture):
    """What the four keys below the screen do: PREV, SAVE, EXIT, NEXT."""
    assert not picture[126:].any()
    whole = [text(picture, x, 112, n)[0].strip() for x, n in ((0, 4), (42, 4), (86, 4), (128, 4))]
    if not whole[0]:                                             # OK is in the middle of its place
        whole[1:3] = [max((text(picture, x, 112, n)[0].strip() for x, n in places), key=len) for places in (((42, 4), (50, 2)), ((86, 4),))]
    return " ".join(k or "-" for k in whole)


def page(picture):
    """A page of the system menu. Everything on it has to be in its place, with nothing at the edges but the bars."""
    x, tabs, here = 2, [], None
    gaps = (156 - 6 * sum(map(len, TABS))) // (len(TABS) - 1)
    for name in TABS:
        shown, ink, paper = text(picture, x, 1, len(name), SMALL)
        assert shown == name
        if ink == {BLACK}:
            assert here is None and set(paper) == {WHITE} and (picture[0, x - 2:x + 6 * len(name) + 2] == WHITE).all()
            here = name
        else:
            assert ink == {GRAY} and set(paper) == {BLACK}
        x += 6 * len(name) + gaps
    assert (picture[11] == GRAY).all()
    count = TABS[here]
    top, pitch = (12, 14) if count == 7 or here == "Screen" else (16, 15)                  # there is a sample of the colours below
    lines, at, digit = [], None, None
    for n in range(count):
        y = top + n * pitch
        row = [cell(picture, x, y, LARGE) for x in range(4, 156, 8)]
        paper = int(picture[y, 0])
        assert (picture[y:y + 14, :4] == paper).all() and (picture[y:y + 14, 156:] == paper).all()
        assert (picture[y + 14:y + pitch] == paper).all()
        shown = "".join(c for c, _, _ in row)
        name = next(name for name in NAMES[here] if shown.startswith(name + " "))
        value = shown[len(name):].strip()
        start = 19 - len(value)
        assert shown == name + value.rjust(19 - len(name))
        inks = {ink for _, ink, p in row[:start] if p == paper} - {None}, {ink for _, ink, p in row[start:] if p == paper} - {None}
        if paper == WHITE:
            assert at is None and inks[0] == {BLACK} and inks[1] <= {BLACK}
            at = n
            marked = [i for i, (_, _, p) in enumerate(row) if p != paper]
            assert len(marked) < 2 and all(row[i][1:] == (WHITE, BLACK) and i >= start for i in marked)
            digit = marked[0] - start if marked else None
        else:
            assert paper == BLACK and inks == ({WHITE}, {GREEN})
        lines.append((name, value))
    return Page(here, lines, at, digit, keys(picture))


NAMES = {"Radio": ["Filter Mode", "Fast Dial", "Key Debounce", "Battery", "Band Stack", "RCLK Tune", "Version"],
         "Screen": ["Backlight", "VFO Scroll", "Scope", "Decoder", "Power On", "Power Off"],
         "Audio": ["AUX IN Volume", "AUX OUT Volume", "ON/OFF Beep", "Sidetone", "Digital NR", "Auto Notch"],
         "Mic": ["Up Down", "F1", "F2", "Clean TX", "License"],
         "User": ["KNOB", "VOL", "MW", "A/B", "PRE", "CMP", "NB"]}


def choices(picture):
    """A list of choices. bar: the part of the line below the title that is white, if it is a scroll bar."""
    title, ink, paper = text(picture, 3, 0, 19)
    assert ink == {WHITE} and set(paper) == {BLACK} and not picture[:14, :3].any()
    line = [int(c) for c in picture[16]]
    white = [x for x, c in enumerate(line) if c == WHITE]
    bar = (white[0], white[-1] + 1) if white else None
    assert (picture[15] == np.where(picture[16] == WHITE, WHITE, 0)).all() and len(set(line)) == (2 if bar else 1)
    if bar:
        assert len(white) == bar[1] - bar[0]
    else:
        assert line[0] == GRAY
    title = title.strip()
    rows, places = 6, [(0, 160, 8, 18)]                          # left, right, where the text starts, and room for so many letters
    pitch, height, down, font = 15, 14, 0, LARGE
    if title not in ("Filter Mode", "Battery", "Power On", "Power Off", "ON/OFF Beep", "Sidetone", "Up Down", "F1", "F2", "Fast Dial", "License",
                     "Digital NR", "Auto Notch"):
        rows, places = {"Scope": 5, "Decoder": 4}.get(title, 7), [(0, 81, 2, 13), (82, 160, 83, 12)]
        pitch, height, down, font = 13, 12, 2, SMALL
    names, was, at = [], None, None
    for left, right, x, most in places:
        names.append([])
        for y in range(20, 20 + rows * pitch, pitch):
            assert not picture[y + height:y + pitch, left:right].any()                         # nothing between the lines
            if not picture[y:y + height, left:right].any():
                assert not picture[y:20 + rows * pitch, left:right].any()
                break
            name, ink, paper = text(picture, x, y + down, most, font)
            name, (ink,), (paper,) = name.strip(), ink, set(paper)
            around = picture[y:y + height, left:right].copy()
            around[down:down + font[2], x - left:x - left + font[1] * most] = paper
            assert (around == paper).all()
            if paper != BLACK:
                assert at is None and ink == BLACK and paper in (WHITE, GREEN)
                at = name
            if GREEN in (ink, paper):
                assert was is None
                was = name
            names[-1].append(name)
    return List(title, names, was, at, keys(picture), bar)
