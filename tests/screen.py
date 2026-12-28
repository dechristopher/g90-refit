"""Reads the menus off the screen, with the firmware's own fonts. A cell that is not a letter in one colour on another one is an error."""
import functools
from collections import namedtuple

import numpy as np
from emu import Head

WHITE, BLACK, GREEN, GRAY = 0xFFFF, 0, 0x07E0, 0x9492
SMALL, LARGE = (0x08022E34, 6, 8), (0x080210AC, 8, 14)
AMBER, BROWN, LIGHT = 0x4DDE, 0x0397, 0xCE79
TOPICS = Head.TOPICS
NAMES = sorted(sum(TOPICS.values(), []), key=len, reverse=True)
# lines: (name, value), as far as they are on the screen; at: the marked one; digit: which letter of its value is the other way round;
# help: (text, colour); editing: the bar is only on the value
Page = namedtuple("Page", "tab lines at digit keys help bar pinned editing")
Topics = namedtuple("Topics", "names at version help keys")
List = namedtuple("List", "title names was at keys bar")         # names: columns of names; was, at: the green one, the marked one


@functools.cache
def letters(font):
    h, (address, width, height), known = Head("head"), font, {}
    h.call(0x080153C4, address), h.call(0x080153E0, 0xFFFFFF), h.call(0x080153DC, 0)
    for c in range(32, 127) if height < 25 else b" .0123456789":                           # that one is for the frequency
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
    """What the four keys below the screen do: PREV, PIN, EXIT, NEXT."""
    assert not picture[126:].any() and not picture[112:, :2].any() and not picture[112:, 158:].any()
    whole = [text(picture, x, 112, n)[0].strip() for x, n in ((2, 4), (126, 4))]
    middle = [max((read(picture, middle - 4 * n, n) for n in range(1, 6)), key=len) for middle in (60, 102)]
    return " ".join(k or "-" for k in (whole[0], *middle, whole[1]))


def read(picture, x, count):
    """A word of so many letters below the screen, or "" if it is not there or longer."""
    try:
        word = text(picture, x, 112, count)[0]
    except AssertionError:
        return ""
    return word if " " not in word and not picture[112:126, x - 2:x].any() and not picture[112:126, x + 8 * count:x + 8 * count + 2].any() else ""


def helped(picture, rows=3):
    """The text below the settings: [(line, its colour)]."""
    assert not picture[83, :].any() and not picture[84:112, :2].any() and not picture[84:112, 158:].any()
    lines = []
    for y in range(84, 84 + 9 * rows, 9):
        line, ink, paper = text(picture, 2, y, 26, SMALL)
        assert set(paper) == {BLACK} and len(ink) < 2 and not picture[y + 8, :].any()
        lines.append((line.rstrip(), *ink))
    while lines and not lines[-1][0]:
        lines.pop()
    assert all(line for line, *_ in lines) and (rows < 3 or not picture[111].any())
    return lines


def topics(picture):
    """The page of all topics."""
    title, ink, _ = text(picture, 2, 1, 4, SMALL)
    assert (title, ink) == ("Menu", {WHITE}) and (picture[11] == GRAY).all() and not picture[82].any()
    names, at = [], None
    for n in range(10):
        x, y = n // 5 * 82, 12 + n % 5 * 14
        name, (ink,), paper = text(picture, x + 4, y, 9)
        assert len(set(paper)) == 1 and (picture[y:y + 14, x:x + 4] == paper[0]).all() and (picture[y:y + 14, x + 76:x + 78] == paper[0]).all()
        names.append(name.strip())
        if paper[0] == WHITE:
            assert at is None and ink == BLACK
            at = names[-1]
        else:
            assert (ink, paper[0]) == (WHITE, BLACK)
    assert at and not picture[12:82, 78:82].any()
    return Topics(names, at, text(picture, 80, 1, 13, SMALL)[0].strip(), helped(picture), keys(picture))


def header(picture):
    """The topic, and those of PREV and NEXT."""
    names = list(TOPICS)
    white = np.flatnonzero(picture[0] == WHITE)
    left, right = int(white[0]), int(white[-1]) + 1
    here, ink, paper = text(picture, left + 4, 1, (right - left - 8) // 6, SMALL)
    assert ink == {BLACK} and set(paper) == {WHITE} and here in names and (picture[0, left:right] == WHITE).all() and (picture[11] == GRAY).all()
    before, after = names[names.index(here) - 1], names[(names.index(here) + 1) % len(names)]
    for name, x in ((before, 2), (after, 158 - 6 * len(after))):
        shown, ink, paper = text(picture, x, 1, len(name), SMALL)
        assert shown == name and ink == {GRAY} and set(paper) == {BLACK}
    assert 2 + 6 * len(before) + 3 < left and right + 3 < 158 - 6 * len(after)                  # and not too close
    assert not picture[:11, 2 + 6 * len(before):left].any() and not picture[:11, right:158 - 6 * len(after)].any()
    return here


STAR = np.array([[int(c) for c in row] for row in ("00100", "00100", "11111", "01110", "01010")], bool)


def name_in(row):
    """The value has a grid of its own, so the letters are only there up to the end of the name."""
    shown = ""
    try:
        while len(shown) < 18:
            shown += cell(row, 3 + 8 * len(shown), 0, LARGE)[0]
    except AssertionError:
        pass
    return next(name for name in NAMES if (shown + " ").startswith(name) and (row[:, 3 + 8 * len(name)] == row[0, 0]).all())


def page(picture):
    """A topic. Everything on it has to be in its place, with nothing at the edges but the bars."""
    here = header(picture)
    lines, at, digit, pinned, editing = [], None, None, [], False
    for y in range(12, 82, 14):
        row = picture[y:y + 14, :156].copy()
        if not row.any():
            assert lines or text(picture, 2, 28, 26, SMALL)[0].strip() == "Nothing is pinned yet." and here == "Favorites"
            assert not picture[y if lines else 36:82, :158].any()
            break
        paper, there = int(row[0, 0]), int(row[0, 155])          # around the name, and around the value
        assert (row[:, :3] == paper).all() and (row[:, 154:] == there).all() and not picture[y:y + 14, 156:158].any()
        assert there == paper or (paper, there) == (BLACK, GREEN)
        name = name_in(row)
        assert here == "Favorites" or name in TOPICS[here]
        end = 3 + 8 * len(name)
        ink = text(row, 3, 0, len(name))[1]
        star = row[4:9, end + 1:end + 6]
        if (star == (BROWN if paper == WHITE else AMBER)).any():
            assert ((star != paper) == STAR).all()
            pinned.append(name)
            star[:] = paper
        start = None
        if there == GREEN:                                       # the bar begins one pixel before the value
            assert at is None and not editing and ink == {WHITE}
            editing, start = True, int(np.flatnonzero(row[0] == GREEN)[0]) + 1
            assert (row[:, start - 1] == GREEN).all() and start > end + 1 and not (154 - start) % 8
            row[:, start - 1] = BLACK
        cells = [cell(row, 154 - 8 * (i + 1), 0, LARGE) for i in range((154 - end) // 8)][::-1]
        assert (row[:, end:154 - 8 * len(cells)] == paper).all()
        value = "".join(c for c, _, _ in cells).strip()
        if editing and start:
            assert len(value) == (154 - start) // 8 and all(p == BLACK for _, _, p in cells[:-len(value)])
            cells = cells[-len(value):]
        inks = {ink for _, ink, p in cells if p == there} - {None}
        if there != BLACK:
            assert at is None and (editing or ink == {BLACK}) and inks <= {BLACK}
            at = len(lines)
            marked = [i - len(cells) + len(value) for i, (_, _, p) in enumerate(cells) if p != there]
            assert len(marked) < 2 and all(cells[i - len(value)][1:] == (there, BLACK) for i in marked)
            digit = marked[0] if marked else None
        else:
            assert paper == BLACK and (ink, inks) == ({WHITE}, {GREEN})
        lines.append((name, value))
    bar = None
    if picture[12:82, 158:].any():
        assert (picture[12:82, 158] == picture[12:82, 159]).all() and len(lines) == 5
        white = np.flatnonzero(picture[12:82, 159] == WHITE)
        bar = int(white[0]), int(white[-1]) + 1
        assert len(white) == bar[1] - bar[0] and len(set(picture[12:82, 159].tolist())) == 2
    sample = lines and lines[at][0] in ("Palette", "Contrast", "Decoder")
    return Page(here, lines, at, digit, keys(picture), helped(picture, 1 if sample else 3), bar, pinned, editing)


LARGE_LISTS = {"Filter Mode": 3, "Digital NR": 4, "Sidetone": 3, "License": 5, "Fast Dial": 4, "Contrast": 3, "VFO Scroll": 4,
               "VFO A/B Split": 3, "Mic Up/Dn": 3, "Mic F1": 5, "Mic F2": 5, "Battery": 4, "Power On": 5, "Power Off": 3,
               "ON/OFF Beep": 3, "AGC": 4, "PRE/ATT": 3, "Key Type": 3, "Side Jack": 3}
SILENT = ("License", "Mic Up/Dn", "Contrast")                                # what their choices mean needs no more words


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
    rows, places = LARGE_LISTS.get(title), [(0, 160, 8, 18)]     # left, right, where the text starts, and room for so many letters
    pitch, height, down, font = 15, 14, 0, LARGE
    if not rows:
        rows, places = {"Palette": 5, "Decoder": 4}.get(title, 7), [(0, 81, 2, 13), (82, 160, 83, 12)]
        pitch, height, down, font = 13, 12, 2, SMALL
    elif title not in SILENT:                                               # what the marked one does is below
        end = 84 if rows < 5 else 102
        assert not picture[20 + rows * pitch:end].any() and picture[end:end + 8].any() and not picture[110:112].any()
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
