"""The menus with real keys and knobs: the topics of the system menu, its help, the favorites, and the lists of all choices."""
import re
import struct
from pathlib import Path

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_R0, UC_HOOK_CODE, Head
from flash import saved
from screen import AMBER, GREEN, LARGE, LIGHT, SMALL, TOPICS, choices, page, text, topics
from test_about import VERSION, about
from test_define import power_on
from test_volume import VOL
from test_xit import DIAL, FUNC_KEY, Desk
import g90fw

NEXT, PREV, FILTER, MW, AB, PRE, CMP, NB = 0x22, 0x14, 0x102, 0x44, 0x42, 0x14, 0x12, 0x11
PIN = OPEN = OK = 0x12                                           # the second key below the screen
EXIT, CLOSE = 0x24, FUNC_KEY                                     # the third one; and FUNC closes the menu from anywhere
SAVED, FAVORITES, NEWER = 0x20008880, 0x20008888, 0x20008948
STORED, PAGES, FLASH, WORDS, OURS = 0x20007FD8, 0x0803E000, 0x0803E800, 39, SETTINGS + 0x5C
MORE = SETTINGS + 0x59
FIRMWARE, WAS_JACK_TEST = 37, 77                                 # "Version", in the order of topics.h; a page that is gone
MAIN_NUMBER = 0x2000567E                                         # in every frame
LINES = [(tab, name) for tab, names in TOPICS.items() for name in names]
FUNCTIONS = [["Freq 100 kHz", "Freq 10 kHz", "Freq 1 kHz", "RIT", "XIT", "Filter Width", "Filter Center"],
             ["Filter Low", "Filter High", "SQL Level", "PO Level", "RF Gain", "FFT Span", "Key Speed"], ["CW Tone", "CW Volume"]]
SWITCHES = [["Break-In", "Filter Mode", "Noise Blanker", "Sideband", "Key Type", "RIT/XIT", "Span Wide"],
            ["Notch", "Notch On/Off", "Peak Filter", "CW Auto Tune", "Digital NR", "Auto Notch"]]
DEFINES = {"KNOB": (FILTER, "User define: KNOB", FUNCTIONS), "VOL": (VOL, "User define 2: VOL", FUNCTIONS), "MW": (MW, "User define 3: MW", SWITCHES),
           "A/B": (AB, "User define 4: A/B", SWITCHES), "PRE": (PRE, "User define 5: PRE", SWITCHES),
           "CMP": (CMP, "User define 6: CMP", SWITCHES), "NB": (NB, "User define 7: NB", SWITCHES)}


def number(version):
    return "V" + g90fw.number(version)


def dial(n):
    return "dial", n


def knob(n):
    return "filter", n


def desk(ready=[]):
    """A radio with stock's settings, saved."""
    d = Desk()
    if ready:
        d.h.write(0x20000000, ready[0]), d.h.write(PAGES, ready[1])
        d.h.lcd[:] = ready[2]
        return d
    d.h.write(FLASH, b"\xff" * 4 * WORDS)
    for zero in (STORED, 0x20007FDC, 0x20007FEC, 0x20008068):    # our choices, the region, the filter knob, the clock: here -1 would be valid
        d.h.write(zero - STORED + FLASH, bytes(4))
    power_on(d.h)
    d.h.write(SAVED + 86, b"\x80\x80")                           # in the USA, and it has been asked
    d.h.call(0x0800BCC0), d.passes(5), d.h.call("keep_ours")
    d.h.write(0x200098BE, b"\0")                                 # that is no reason to save more slowly
    d.h.write(MAIN_NUMBER, struct.pack("<H", VERSION))
    ready += d.h.read(0x20000000, 0x30000), d.h.read(PAGES, 0x1000), d.h.lcd.copy()
    return d


def stored(d):
    """What a menu can change: stock's words, ours in the settings, and ours beyond them."""
    ram = d.h.read(STORED, 4 * WORDS)
    assert ram == saved(d.h).part(0, WORDS)
    return ram, d.h.read(SETTINGS, 0x60), d.h.read(SAVED, 0x80), d.h.read(NEWER, 8)


def changed(a, b):
    """{address of a byte: its new value}"""
    return {start + i: y for start, old, new in zip((STORED, SETTINGS, SAVED, NEWER), a, b) for i, (x, y) in enumerate(zip(old, new)) if x != y}


def go(name):
    """The way to a line, from wherever the menu opens. Only as the first thing in it."""
    return "go", name


def line(d):
    """The line that the system menu opens with."""
    p = page(d.system(dial(0), CLOSE)[0])
    return p.tab, p.lines[p.at][0]


def marked(picture):
    p = page(picture)
    return p.lines[p.at]


# ---- the topics ----

def test_the_page_of_all_topics():
    """It is what the menu starts with. Any knob goes on, OPEN and a press of a knob open a topic, EXIT there comes back, and here it closes."""
    names = list(TOPICS)
    for which in ("volume", "filter", "dial"):
        seen = [topics(p) for p in desk().system(dial(0), *[(which, 1)] * 10, *[(which, -1)] * 10, EXIT)]
        assert [t.at for t in seen] == [names[i % 10] for i in [*range(11), *range(9, -1, -1)]]
        assert all(t.names == names and t.version == number(VERSION) and t.keys == "- OPEN EXIT -" for t in seen)
        assert all(t.help == seen[names.index(t.at)].help for t in seen)
        assert all({colour for _, colour in t.help} == {LIGHT} for t in seen) and len({str(t.help) for t in seen}) == 10
    for key in (OPEN, DIAL, FILTER, VOL):
        _, inside, back, again = desk().system(dial(2), key, EXIT, key, CLOSE)
        assert (page(inside).tab, page(inside).at, topics(back).at) == ("Noise", 0, "Noise") and (again == inside).all()
    assert topics(desk().system(dial(-3), CLOSE)[0]).at == "Display"             # FUNC closes it, too


def test_all_settings():
    """Every line with what stock starts with, and ours."""
    pages = []
    for n, names in enumerate(TOPICS.values()):
        seen = [page(p) for p in desk().system(dial(n), OPEN, *[dial(1)] * (len(names) - 1), CLOSE)[1:]]
        assert [p.lines[p.at][0] for p in seen if p.lines] == names and {p.tab for p in seen} == {list(TOPICS)[n]}
        assert {p.keys for p in seen} == {"PREV PIN EXIT NEXT" if names else "PREV - EXIT NEXT"}
        assert len(seen) == max(len(names), 1) and all(len(p.lines) == min(len(names), 5) and p.pinned == [] and p.help for p in seen)
        pages.append(dict(sum((p.lines for p in seen), [])))
    assert [list(p.items()) for p in pages] == [
        [], [("AGC", "Auto"), ("PRE/ATT", "Preamp"), ("RF Gain", "50 %"), ("Squelch", "Off"), ("Filter Mode", "Stock"), ("Filter Width", "---"),
             ("Filter Center", "---"), ("Filter Low", "---"), ("Filter High", "---")],
        [("Digital NR", "Off"), ("Noise Blanker", "Off"), ("NB Level", "5"), ("NB Width", "0"), ("Auto Notch", "Off"), ("Notch", "Off"),
         ("Notch Pitch", "1000 Hz"), ("Notch Width", "200 Hz"), ("Notch Follow", "On"), ("Peak Filter", "Off"), ("Peak Width", "80 Hz")],
        [("Speed", "15 WPM"), ("Key Type", "Straight"), ("Side Jack", "CAT"), ("Iambic Mode", "A"), ("Dah Ratio", "3.0"), ("Key Debounce", "5 ms"),
         ("Stuck Key", "10 s"), ("Break-In", "On"),
         ("BK Delay", "200 ms"), ("RX Delay", "53 ms"), ("CW Tone", "800 Hz"), ("CW Volume", "50 %"), ("Sidetone", "Soft"), ("CW Decoder", "Off"), ("CW Focus", "Off"), ("Decoder Style", "Thin"),
         ("CW Message", "1")],
        [("Mic Gain", "10"), ("Mic Input", "Mic"), ("Compressor", "Off"), ("Clean TX", "On"), ("VOX", "Off"), ("VOX Gain", "0"), ("Anti-VOX", "0"),
         ("VOX Delay", "0.0 s"), ("Voice Message", "1")],
        [("Power", "1 W"), ("SWR Limit", "3.0"), ("SWR Sweep", "Open"), ("Tuner", "Off"), ("Split", "Off"), ("TX Limit", "10 min"), ("Country", "USA"),
         ("License", "Off")],
        [("RIT", "0 Hz"), ("XIT", "0 Hz"), ("VFO A/B Split", "Off"), ("Fast Dial", "Off"), ("Dial Returns", "15 s"), ("Band Stack", "HAM")],
        [("Span", "48 kHz"), ("Averaging", "1"), ("VFO Scroll", "Center"), ("Recenter", "Off"), ("Palette", "Classic"), ("Contrast", "Stock"),
         ("Decoder", "Auto"),
         ("Daylight", "Off"), ("Backlight", "80 %"), ("Dim After", "Off")],
        [("KNOB", "Freq 100 kHz"), ("VOL", "Freq 100 kHz"), ("MW", "Filter Mode"), ("A/B", "Break-In"), ("PRE", "Span Wide"), ("CMP", "Peak Filter"),
         ("NB", "Notch"), ("Mic Up/Dn", "Frequency"), ("Mic F1", "PRE/ATT"), ("Mic F2", "SPLT")],
        [("Battery", "LiFePO4"), ("Low Batt Power", "Off"), ("Power On", "CRT"), ("Power Off", "CRT"), ("ON/OFF Beep", "Enable"), ("AUX IN Volume", "8"),
         ("AUX OUT Volume", "15"), ("RCLK Tune", "0 Hz"), ("Version", number(VERSION))]]


@pytest.mark.parametrize("tab", [tab for tab, names in TOPICS.items() if names])
def test_the_dial_goes_through_the_lines_of_a_topic(tab):
    """And no further, however far it is turned: the next topic is for PREV and NEXT. It changes nothing."""
    d, names = desk(), TOPICS[tab]
    before = stored(d)
    pages = [page(p) for p in d.system(go(names[0]), *[dial(1)] * (len(names) + 2), *[dial(-1)] * (len(names) + 2), dial(300), dial(-300), CLOSE)]
    last = len(names) - 1
    want = [min(i, last) for i in range(len(names) + 3)] + [max(last - i - 1, 0) for i in range(len(names) + 2)] + [last, 0]
    assert [p.lines[p.at][0] for p in pages] == [names[i] for i in want]
    assert {(p.tab, p.editing) for p in pages} == {(tab, False)} and stored(d) == before


NUMBERS = {"RF Gain": 2, "Squelch": 1, "NB Level": 1, "NB Width": 1, "Notch Width": 1, "Peak Width": 1, "Speed": 1, "Dah Ratio": 1, "Key Debounce": 1,
           "BK Delay": 1, "CW Tone": 1, "CW Volume": 1, "Mic Gain": 1, "VOX Gain": 2, "Anti-VOX": 2, "VOX Delay": 1, "Power": 1, "SWR Limit": 1,
           "Span": 1, "Averaging": 1, "AUX IN Volume": 1, "AUX OUT Volume": 1, "Notch Pitch": 2, "RIT": 3, "XIT": 3, "Backlight": 2, "RCLK Tune": 3,
           "Filter Width": 1, "Filter Center": 1, "Filter Low": 1, "Filter High": 1}                    # how many digits a press goes through


@pytest.mark.parametrize("name", NUMBERS)
def test_a_press_of_the_dial_goes_into_a_number_and_out_again(name):
    """In it the dial does what the other knobs do. Then it goes through the lines again. EXIT is a way out, too, and gets no further than that."""
    d, other = desk(), desk()
    for each in (d, other):
        each.system(go("Filter Mode"), knob(1), CLOSE)
    digits, by = NUMBERS[name], 1 if name not in ("AUX OUT Volume",) else -1
    before, inside, turned, *more, out, away = d.system(go(name), DIAL, dial(by), *[DIAL] * digits, dial(1 if name not in ENDS else -1), CLOSE)
    changed_, *_ = other.system(go(name), knob(by), CLOSE)[1:]
    a, b, c = page(before), page(inside), page(turned)
    assert (a.editing, b.editing, c.editing) == (False, True, True) and a._replace(editing=True) == b and c._replace(editing=False) == page(changed_)
    assert marked(turned) != marked(before) and stored(d) == stored(other)
    assert [page(p).editing for p in (*more, out)] == [True] * (digits - 1) + [False] and (out == changed_).all()
    assert marked(away)[0] != name
    before, inside, out, topics_ = d.system(go(name), DIAL, EXIT, EXIT, CLOSE)
    assert page(inside).editing and (out == before).all() and topics(topics_).at == a.tab


ENDS = [names[-1] for names in TOPICS.values() if names]


@pytest.mark.parametrize("which", ["volume", "filter"])
def test_the_small_knobs_change_what_is_marked(which):
    """At once, and whether the dial is in it or not. The dial then goes on from line to line."""
    d = desk()
    seen = d.system(go("Speed"), (which, 5), dial(1), (which, 1), dial(1), (which, 1), dial(-2), DIAL, (which, 2), dial(-1), (which, -1), DIAL,
                    dial(1), CLOSE)
    assert [marked(p) for p in seen] == [("Speed", "15 WPM"), ("Speed", "20 WPM"), ("Key Type", "Straight"), ("Key Type", "Paddle L"),
                                         ("Side Jack", "CAT"), ("Side Jack", "Paddle"), ("Speed", "20 WPM"), ("Speed", "20 WPM"), ("Speed", "22 WPM"),
                                         ("Speed", "21 WPM"), ("Speed", "20 WPM"), ("Speed", "20 WPM"), ("Key Type", "Paddle L")]
    assert [page(p).editing for p in seen] == [False] * 7 + [True] * 4 + [False] * 2
    seen = d.system(go("Speed"), [(which, 3), dial(1)], dial(-1), DIAL, [(which, 1), dial(1)], CLOSE)              # both in the same pass
    assert [marked(p) for p in seen] == [("Speed", "20 WPM"), ("Key Type", "Paddle L"), ("Speed", "23 WPM"), ("Speed", "23 WPM"), ("Speed", "25 WPM")]
    assert page(seen[1]).lines[0] == ("Speed", "23 WPM")


def test_what_ends_a_visit_to_a_setting():
    """PREV, NEXT and UNPIN on Favorites go somewhere else. PIN does not, and the menu opens again with a line, not in it."""
    d = desk()
    for act, still in ((NEXT, False), (PREV, False), (PIN, True)):
        inside, after = d.system(go("Speed"), DIAL, act, CLOSE)[1:]
        assert page(inside).editing and page(after).editing == still
        assert not page(d.system(dial(0), CLOSE)[0]).editing
    d.system(go("Power"), PIN, CLOSE)
    seen = [page(p) for p in d.system(go("Favorites"), DIAL, PIN, CLOSE)]
    assert [(p.lines[p.at][0], p.editing) for p in seen] == [("Speed", False), ("Speed", True), ("Power", False)]


def test_a_long_topic_keeps_the_neighbours_in_sight():
    for names in list(TOPICS.values())[1:]:
        if len(names) <= 5:
            assert page(desk().system(go(names[0]), CLOSE)[0]).bar is None
            continue
        for click in (1, -1):
            order = names[::click]
            for n, picture in enumerate(desk().system(go(order[0]), *[dial(click)] * (len(names) - 1), CLOSE)):
                p, first = page(picture), min(max(names.index(order[n]) - 2, 0), len(names) - 5)
                assert [l[0] for l in p.lines] == names[first:first + 5] and p.bar == (70 * first // len(names), 70 * (first + 5) // len(names))


def test_prev_and_next_go_to_the_next_topic():
    names = list(TOPICS)
    for key, by in ((NEXT, 1), (PREV, -1), (0x88, 1), (0x48, -1)):                              # stock has two codes for each
        pages = [page(p) for p in desk().system(go("Notch"), *[key] * 11, CLOSE)]
        assert [p.tab for p in pages] == [names[(2 + by * i) % 10] for i in range(12)]
        left = {"Favorites": None, "Noise": 2}                   # where each was left
        assert [p.at for p in pages] == [2] + [left.get(p.tab, 0) for p in pages[1:]]


def test_the_system_menu_opens_where_it_was_left():
    d = desk()
    for name in ("Notch", "Mic F1", "Filter Mode", "Version"):
        d.system(go(name), CLOSE)
        assert line(d)[1] == name == line(d)[1]
    d.system(EXIT, EXIT)
    assert topics(d.system(dial(0), CLOSE)[0]).at == "System"
    first, there = d.system(OPEN, PREV, CLOSE)
    assert marked(first)[0] == "Version" and marked(there)[0] == "Mic F1"
    for key, func in ((FILTER, False), (VOL, True), (MW, True), (AB, True), (NB, True)):       # other menus do not change it
        for last in (EXIT, OK):
            d.menu(key, dial(1), last, func=func)
            assert line(d) == ("Buttons", "Mic F1")
    end = int.from_bytes(d.h.read(0x08011864, 4), "little")
    assert end == 0x20008968 >= Head.PLACE + 2 + len(TOPICS)     # start-up clears it


WALK = sum(([dial(1)] * (len(names) - 1) + [NEXT] for names in list(TOPICS.values())[1:]), [])[:-1]             # through all of them


def test_a_line_looks_the_same_whichever_way_one_gets_there():
    d = desk()
    for n, picture in enumerate(d.system(go(LINES[0][1]), *WALK, CLOSE)):
        name = LINES[n][1]
        assert (desk().system(go(name), CLOSE)[0] == picture).all()
        there = -1 if name in ENDS else 1
        back = desk().system(go(name), dial(there), dial(-there), CLOSE)[2]
        assert (back == picture).all()


# ---- the help ----

TEXTS = (Path(__file__).parent.parent / "patches/menu-head/topics.h").read_text().replace('" name "', "A/B").replace('" name)', 'A/B")')


def test_every_line_of_the_help_fits():
    code = re.sub(r"(?s)/\*.*?\*/|_Static_assert\(.*?;", "", TEXTS)
    texts = [text.removeprefix("|") for text in re.findall(r'"((?:[^"\\]|\\.)*)"', code)]
    lines = [text.split("\\n") for text in texts if text]
    assert len(lines) > 150 and all(len(text) <= 3 and all(0 < len(line) <= 26 and line == line.strip() for line in text) for text in lines)


def words_of():
    """{name: [what it is good for, its button, what each choice does...]}, each with its lines."""
    code = re.sub(r"(?s)/\*.*?\*/", "", TEXTS)
    texts = ("".join(re.findall(r'"((?:[^"\\]|\\.)*)"', t)) for t in re.findall(r'TEXT\(((?:"(?:[^"\\]|\\.)*"\s*)+)\)', code))
    return {name: [part.split("\\n") for part in parts] for name, *parts in (text.split("|") for text in texts)}


CHOICES = {"Filter Mode": 3, "Digital NR": 4, "Notch Follow": 2, "Sidetone": 3, "Decoder Style": 2, "VFO A/B Split": 3,
           "Fast Dial": 4, "Band Stack": 2, "VFO Scroll": 4, "KNOB": 16,
           "VOL": 16, "MW": 13, "A/B": 13, "PRE": 13, "CMP": 13, "NB": 13, "Mic F1": 5, "Mic F2": 5, "Power On": 5, "Power Off": 3, "ON/OFF Beep": 3,
           "Battery": 4, "AGC": 4, "PRE/ATT": 3, "Key Type": 3, "Side Jack": 3, "Iambic Mode": 2, "Break-In": 2, "Mic Input": 2}
IN_SOURCE = words_of()
TELLS = "Filter Width", "Filter Center", "Filter Low", "Filter High", "CW Message"             # why not. test_settings.py has more


@pytest.mark.parametrize("name", [name for _, name in LINES])
def test_the_help_of(name):
    """First what it is for, then in green what this choice does, then in amber the button. And the same lines however one gets there."""
    d, count = desk(), CHOICES.get(name, 1)
    if count == 2:                                               # it stops at its ends
        d.system(go(name), knob(-1), CLOSE)
    pictures = d.system(go(name), *[knob(1)] * (count - 1), knob(1 - count), CLOSE)
    assert (pictures[0] == pictures[-1]).all()                   # nothing is left of what another choice has had to say
    pages = [page(p) for p in pictures[:-1]]
    part = lambda p, colour: [text for text, ink in p.help if ink == colour]
    assert all(part(p, LIGHT) == part(pages[0], LIGHT) != [] for p in pages)
    for p in pages:
        order = [[LIGHT, GREEN, AMBER].index(ink) for _, ink in p.help]
        assert order == sorted(order)
    if name in CHOICES:
        assert len({tuple(part(p, GREEN)) for p in pages}) == count and all(part(p, GREEN) for p in pages)
    else:
        assert bool(part(pages[0], GREEN)) == (name in TELLS)
    if name not in IN_SOURCE:                                      # MW to NB: made by a macro
        assert part(pages[0], LIGHT) == [f"Hold {name} for a second:"]
        return
    purpose, button, *each = [*IN_SOURCE[name], [], []][:max(2, len(IN_SOURCE[name]))]
    assert part(pages[0], LIGHT) == purpose
    for p in pages:
        amber = part(p, AMBER)
        assert amber in ([], button) or amber[0].startswith(("Button: hold ", "Knob: hold ", "Send it: hold "))
    if each:                                                     # they are in the order of the source, from any one on
        green = [part(p, GREEN) for p in pages]
        assert green in [each[n:] + each[:n] for n in range(count)]


def test_what_the_knobs_and_buttons_do_is_told_in_the_right_order():
    """The green line belongs to the choice beside it: a word of it, or of what it does."""
    d = desk()
    for name, words in (("KNOB", {"Freq 100 kHz": "100 kHz", "Freq 10 kHz": "10 kHz", "Freq 1 kHz": "1 kHz", "RIT": "receiver", "XIT": "your signal",
                                  "Filter Width": "wide", "Filter Center": "sits", "Filter Low": "lowest", "Filter High": "highest",
                                  "SQL Level": "silence", "PO Level": "power", "RF Gain": "sensitive", "FFT Span": "scope", "Key Speed": "speed",
                                  "CW Tone": "pitch of", "CW Volume": "loudness"}),
                        ("MW", {"Break-In": "only practice", "Filter Mode": "filter", "Noise Blanker": "ticking", "Sideband": "USB", "Key Type": "paddle",
                                "RIT/XIT": "both to 0", "Span Wide": "scope", "Notch": "four settings", "Notch On/Off": "cuts out",
                                "Peak Filter": "stands out", "CW Auto Tune": "tunes to", "Digital NR": "hiss", "Auto Notch": "whistles in SSB"}),
                        ("Mic F1", {"PRE/ATT": "preamp", "SPLT": "other VFO", "NB": "ticking", "COMP": "voice", "AGC": "volume"})):
        pages = [page(p) for p in d.system(go(name), *[knob(1)] * (len(words) - 1), CLOSE)]
        got = {p.lines[p.at][1]: next(text for text, ink in p.help if ink == GREEN) for p in pages}
        assert got.keys() == words.keys() and all(word in got[choice] for choice, word in words.items())


def test_what_break_in_does_is_told_in_the_words_of_other_radios():
    d = desk()
    on, off = (page(p).help for p in d.system(go("Break-In"), knob(-1), CLOSE)[:2])
    assert [text for text, _ in on] == ["Xiegu's QSK. When you key:", "you transmit", "Button: hold A/B"]
    assert [text for text, _ in off] == ["Xiegu's QSK. When you key:", "practice. Hold PTT to send", "Button: hold A/B"]
    first, usual = (page(p).help for p in d.system(go("BK Delay"), knob(-20), knob(1), CLOSE)[1:3])
    assert first[-1] == ("0 ms is the closest to QSK", GREEN) and usual[-1] == ("Button: KEY 5 times", AMBER) and len(first) == len(usual) == 3


def test_a_value_beyond_its_end_is_shown_as_the_last_one():
    """Whatever is in the memory: no number that cannot be chosen, and no name from behind the list."""
    d = desk()
    d.h.write(SETTINGS + 0x3C, b"\xff"), d.h.write(SETTINGS + 8, b"\xff"), d.h.write(SETTINGS + 0x2D, b"\xff")
    assert [marked(d.system(go(name), CLOSE)[0])[1] for name in ("Speed", "PRE/ATT", "Squelch")] == ["50 WPM", "Attenuator", "9"]


def test_the_battery_help_has_the_limits_that_count():
    source = (Path(__file__).parent.parent / "patches/voltage-head/hook.c").read_text()
    limits = {name: (int(a), int(b)) for name, a, b in re.findall(r'\{"([^"]+)", \{(\d+), (\d+), 0\}\}', source) if int(a)}
    pages = [page(p) for p in desk().system(go("Battery"), knob(1), knob(1), CLOSE)]
    assert len(limits) == 3
    for p in pages:
        amber, red = limits[p.lines[p.at][1]]
        assert p.help[-1][0] == f"amber {amber / 10:.1f} V, red {red / 10:.1f} V"


def test_the_help_knows_which_button_does_it_now():
    d = desk()
    told = lambda name: [text for text, ink in page(d.system(go(name), CLOSE)[0]).help if ink == AMBER]
    assert [told(name) for name in ("Notch", "Notch Pitch", "Notch Width", "Notch Follow")] == [["Button: hold NB"]] * 4
    assert [told(name) for name in ("Peak Filter", "Filter Mode", "Digital NR", "Auto Notch")] == [["Button: hold CMP"], ["Button: hold MW"], [], []]
    d.system(go("NB"), knob(-3), CLOSE)
    assert marked(d.system(dial(0), CLOSE)[0]) == ("NB", "Key Type") and told("Notch") == []
    d.system(go("A/B"), knob(-1), CLOSE)
    assert marked(d.system(dial(0), CLOSE)[0]) == ("A/B", "Auto Notch")
    assert told("Auto Notch") == ["Button: hold A/B"] and told("PRE") == ["Shortcut: FUNC, hold PRE"]


# ---- favorites ----

def favorites(d):
    p = page(d.system(go("Favorites"), CLOSE)[0])
    assert p.tab == "Favorites"
    return p


def pin(d, *names):
    return [d.system(go(name), PIN, CLOSE) for name in names]


def test_nothing_is_pinned_at_first():
    d = desk()
    empty, further, back, turned, pressed = d.system(dial(0), OPEN, NEXT, PREV, knob(5), PIN, CLOSE)[1:]
    assert (empty == back).all() and (empty == turned).all() and (empty == pressed).all() and page(further).tab == "Receive"
    p = page(empty)
    assert p.lines == [] and "PIN" in p.help[-1][0] and p.keys == "PREV - EXIT NEXT"
    for press in (DIAL, FILTER, VOL):
        assert (d.system(dial(0), press, CLOSE)[1] == empty).all()
    for turn in (dial(1), dial(-1), knob(1), ("volume", -1)):
        assert (d.system(turn, CLOSE)[0] == empty).all() and d.h.read(Head.PLACE, 3) == b"\0\1\0"


def test_pinning():
    """PIN puts a line on the page Favorites, behind the others, with a star where it came from. UNPIN takes it away. Both are kept."""
    d, names = desk(), ["Backlight", "Notch Pitch", "Filter Mode", "NB", "Digital NR", "Version"]
    for name, (before, after) in zip(names, pin(d, *names)):
        a, b = page(before), page(after)
        assert (a.keys, b.keys) == ("PREV PIN EXIT NEXT", "PREV UNPIN EXIT NEXT") and name in b.pinned and name not in a.pinned
        assert b._replace(keys="", pinned=[]) == a._replace(keys="", pinned=[])
    assert d.h.read(FAVORITES, 7)[6] == 0 and len(set(d.h.read(FAVORITES, 6))) == 6
    p = favorites(d)
    assert [l[0] for l in p.lines] == names[:5] and p.keys == "PREV UNPIN EXIT NEXT" and p.pinned == [] and p.at == 0
    assert p.lines == [("Backlight", "80 %"), ("Notch Pitch", "1000 Hz"), ("Filter Mode", "Stock"), ("NB", "Notch"), ("Digital NR", "Off")]
    walk = [marked(q)[0] for q in d.system(*[dial(1)] * 7, CLOSE)]
    assert walk == names[1:] + ["Version"] * 2
    pin(d, "NB")                                                 # that is, not any more
    assert favorites(d).lines[3][0] == "Digital NR"
    d.system(go("Favorites"), dial(-4), dial(1), PIN, CLOSE)     # on the page itself
    p = favorites(d)
    assert [l[0] for l in p.lines] == ["Backlight", "Filter Mode", "Digital NR", "Version"] and p.lines[p.at][0] == "Filter Mode"
    seen = d.system(PIN, PIN, PIN, PIN, CLOSE)
    assert [page(q).lines[page(q).at][0] for q in seen[:3]] == ["Digital NR", "Version", "Backlight"]
    assert page(seen[3]).lines == []


def test_a_favorite_is_the_same_setting():
    d = desk()
    pin(d, "Key Debounce", "Power Off", "RCLK Tune")
    seen = d.system(go("Favorites"), knob(2), dial(1), knob(1), dial(1), FILTER, knob(-1), CLOSE)
    assert [marked(p) for p in (seen[1], seen[3], seen[6])] == [("Key Debounce", "7 ms"), ("Power Off", "Band fade"), ("RCLK Tune", "-10 Hz")]
    assert page(seen[6]).digit == 1 and page(seen[1]).help == page(d.system(go("Key Debounce"), CLOSE)[0]).help
    assert marked(d.system(go("Key Debounce"), CLOSE)[0]) == ("Key Debounce", "7 ms")


def test_favorites_survive_a_power_cycle():
    d = desk()
    pin(d, "Decoder", "License")
    before = d.h.read(SAVED, 0x58)
    d.h.call(0x0800FF44)                                         # stock saves its settings when it is switched off
    d.h.write(SAVED, bytes(0x58)), power_on(d.h)
    assert d.h.read(SAVED, 0x58) == before and [l[0] for l in favorites(d).lines] == ["Decoder", "License"]


def test_the_newer_settings_survive_a_power_cycle():
    d = desk()
    d.system(go("Dim After"), knob(3), CLOSE), d.system(go("Low Batt Power"), knob(7), CLOSE), d.system(go("Daylight"), knob(1), CLOSE)
    d.system(go("CW Focus"), knob(1), CLOSE), d.system(go("Stuck Key"), knob(2), CLOSE), d.system(go("TX Limit"), knob(-9), CLOSE)
    d.system(go("Recenter"), knob(2), CLOSE), d.system(go("Contrast"), knob(1), CLOSE)
    kept, first = d.h.read(NEWER, 8), d.h.read(SAVED, 0x80)
    assert kept[:6] == bytes([1, 3, 7, 1, 0xB5, 0x21])
    d.h.call(0x0800FF44)
    d.h.write(NEWER, bytes(8)), d.h.write(SAVED, bytes(0x80)), power_on(d.h)
    assert d.h.read(NEWER, 8) == kept and d.h.read(SAVED, 0x80) == first
    assert d.h.read(0x0803E5B4, 0x24C) == b"\xff" * 0x24C        # and nothing beyond them is written


@pytest.mark.parametrize("left", (b"\xff" * 8, bytes(8)))
def test_after_an_older_firmware_they_are_as_usual(left):
    d = desk()
    d.h.write(0x0803E400 + 0x80, left), power_on(d.h)
    pages = [page(p) for name in ("Daylight", "Dim After", "Low Batt Power", "CW Focus", "Recenter", "Stuck Key", "TX Limit")
             for p in d.system(go(name), CLOSE)]
    assert [p.lines[p.at][1] for p in pages] == ["Off"] * 5 + ["10 s", "10 min"]


def test_all_of_them_can_be_pinned():
    d, names = desk(), [name for _, name in LINES][::-1][11:]     # all but the last eleven, because there is room for 78
    pin(d, *names)
    seen = [marked(p)[0] for p in d.system(go("Favorites"), *[dial(1)] * len(names), CLOSE)]
    assert seen == names + names[-1:]
    pinned = set(d.h.read(FAVORITES, 78))
    assert len(names) == len(pinned) == 78 and len(LINES) == 89 and pinned < {*range(1, 91)} - {FIRMWARE, WAS_JACK_TEST}
    pin(d, "Version")                                            # nothing happens, and nothing behind them changes
    assert len(set(d.h.read(FAVORITES, 78))) == 78 and FIRMWARE not in d.h.read(FAVORITES, 80)


@pytest.mark.parametrize("junk,want", [(b"\xff" * 78, []), (bytes(78), []),
                                       (b"\xee\x01\xff\x00\x02" + b"\xff" * 73, ["Filter Mode", "Digital NR"]), (b"\x7f" * 78, []),
                                       (bytes([len(LINES) + 2, len(LINES) + 1, WAS_JACK_TEST, 0]) + b"\xff" * 74, ["Country"])])
def test_damaged_favorites(junk, want):
    d = desk()
    d.h.write(FAVORITES, junk)
    _, inside = d.system(dial(0), OPEN, CLOSE)
    assert [l[0] for l in page(inside).lines] == want
    pin(d, "License")
    assert [l[0] for l in favorites(d).lines] == want + ["License"] and d.h.read(FAVORITES + len(want) + 1, 77 - len(want)) == bytes(77 - len(want))


# ---- changing something ----

def flash_after(name, *acts):
    """What changes after this has been done on a line: {address: byte}. It counts at once, and a power cycle must not undo it."""
    d = desk()
    before = stored(d)
    pictures = d.system(go(name), *acts, CLOSE)
    after = stored(d)
    d.h.call(0x0800FF44)                                         # stock saves its settings, and saved-head ours, when it is switched off
    power_on(d.h)
    assert d.h.read(STORED, 4 * WORDS) == after[0] and d.h.read(SAVED, 0x58) == after[2][:0x58]
    return changed(before, after), page(pictures[-1])


def test_nothing_is_written_if_nothing_changed():
    """The flash wears out. A change is written once, when the menu closes, whatever has been done in between: two words, and nothing is erased."""
    d, erased, words = desk(), [], []
    for at, what in ((0x0800542C, erased), (0x080054F8, words)):
        d.h.u.hook_add(UC_HOOK_CODE, lambda *_, what=what: what.append(1), begin=at, end=at)
    d.system(go("Backlight"), dial(5), NEXT, PIN, EXIT, EXIT)
    assert len(words) == 2 * 20                                  # the first favorite also clears the places of all others
    words.clear()
    d.system(dial(3), EXIT), d.system(dial(0), CLOSE)
    d.system(go("Backlight"), knob(1), knob(-1), CLOSE), d.system(go("VFO Scroll"), knob(1), knob(-1), CLOSE)
    d.menu(VOL, knob(3), EXIT), d.menu(VOL, OK)
    assert not words
    d.system(go("Backlight"), knob(1), knob(-2), dial(-1), knob(1), dial(9), knob(1), EXIT, EXIT)
    assert len(words) == 2 * 2 and stored(d)                     # these are three settings in two words
    d.menu(VOL, knob(3), OK)
    assert len(words) == 2 * 3 and stored(d)
    d.system(go("VFO Scroll"), knob(1), CLOSE)
    assert len(words) == 2 * 4
    d.system(go("Recenter"), knob(1), CLOSE), d.system(go("Recenter"), PIN, CLOSE)
    assert len(words) == 2 * 6 and not erased


@pytest.mark.parametrize("name,clicks,change,value", [
    ("Filter Mode", 1, {OURS: 1}, "Simple"),
    ("Key Debounce", 3, {OURS + 2: 8 ^ 5}, "8 ms"), ("Key Debounce", -5, {OURS + 2: 5}, "Off"),
    ("Battery", 1, {OURS + 1: 1}, "Li-ion 3S"), ("Battery", -1, {OURS + 1: 3}, "Off"),
    ("Band Stack", 1, {0x2000806C: 1}, "Full"),
    ("RCLK Tune", 7, {0x20008068: 7}, "7 Hz"), ("RCLK Tune", -7, {0x20008068: 249, 0x20008069: 255, 0x2000806A: 255, 0x2000806B: 255}, "-7 Hz"),
    ("Backlight", -3, {0x2000800C: 50}, "50 %"),
    ("Dim After", 2, {NEWER + 1: 2}, "30 s"), ("Dim After", -1, {NEWER + 1: 6}, "10 min"),
    ("Low Batt Power", 5, {NEWER + 2: 5}, "5 W"), ("Low Batt Power", 25, {NEWER + 2: 20}, "20 W"),
    ("CW Focus", 1, {NEWER + 3: 1}, "On"), ("CW Focus", -1, {NEWER + 3: 0}, "Off"),
    ("Decoder Style", 1, {NEWER + 3: 2}, "Big"), ("Decoder Style", -1, {NEWER + 3: 0}, "Thin"),
    ("Stuck Key", 1, {NEWER + 4: 0xF4}, "20 s"), ("Stuck Key", -2, {NEWER + 4: 0xF1}, "Off"), ("Stuck Key", 9, {NEWER + 4: 0xF6}, "60 s"),
    ("Contrast", 1, {NEWER + 4: 0xDF}, "Medium"), ("Contrast", 2, {NEWER + 4: 0xEF}, "High"),
    ("TX Limit", -1, {NEWER + 5: 0xF5}, "5 min"), ("TX Limit", -5, {NEWER + 5: 0xF1}, "Off"), ("TX Limit", 9, {NEWER + 5: 0xF9}, "30 min"),
    ("Recenter", 1, {NEWER + 5: 0x1F}, "3 s"), ("Recenter", 9, {NEWER + 5: 0x3F}, "10 s"),
    ("VFO Scroll", 1, {MORE + 1: 2}, "Straight"), ("VFO Scroll", 2, {MORE + 1: 4}, "Push"), ("VFO Scroll", -1, {MORE + 1: 6}, "Page"),
    ("Palette", 9, {0x20007FDB: 9}, "Pink"), ("Decoder", -1, {0x20007FDB: 7 << 4}, "Red"),
    ("AUX IN Volume", 2, {0x20008014: 10}, "10"), ("AUX OUT Volume", -4, {0x20008010: 11}, "11"), ("ON/OFF Beep", -1, {0x20008070: 0}, "Disable"),
    ("ON/OFF Beep", 3, {}, "Enable"), ("ON/OFF Beep", 1, {0x20008070: 0, OURS + 1: 0x80}, "dit dit"),
    ("Power On", 1, {OURS: 1 << 6}, "Refit"), ("Power On", 2, {OURS: 3 << 6}, "Noise"), ("Power On", -1, {OURS: 2 << 6}, "Stock"),
    ("Power On", 3, {OURS - 2: 8}, "Fade in"),
    ("Power Off", 1, {OURS: 1 << 4}, "Band fade"), ("Power Off", -1, {OURS: 2 << 4}, "Stock"),
    ("Sidetone", 1, {OURS + 1: 1 << 4}, "Warm"), ("Sidetone", -1, {OURS + 1: 2 << 4}, "Stock"),
    ("Digital NR", 1, {MORE: 0xA0}, "Low"), ("Digital NR", 2, {MORE: 0x20}, "Medium"), ("Digital NR", -1, {MORE: 0x60}, "High"),
    ("Auto Notch", 1, {MORE + 1: 1}, "On"),
    ("Mic Up/Dn", 1, {0x20007FE0: 1}, "Band"), ("Mic Up/Dn", 2, {0x20007FE0: 2}, "Volume"),
    ("Mic F1", 1, {0x20007FE4: 1}, "SPLT"), ("Mic F1", 2, {0x20007FE4: 2}, "NB"), ("Mic F1", -2, {0x20007FE4: 3}, "COMP"),
    ("Mic F2", 3, {0x20007FE8: 4}, "AGC"),
    ("Clean TX", -1, {OURS + 1: 0x40}, "Off"), ("Fast Dial", 2, {MORE: 2}, "Medium"), ("Fast Dial", -1, {MORE: 3}, "High"),
    ("License", 1, {MORE: 1 << 2}, "Technician"), ("License", 4, {MORE: 4 << 2}, "Extra"),
    ("KNOB", 1, {0x20007FEC: 6}, "Freq 10 kHz"), ("VOL", -1, {0x20007FD8: 13}, "CW Volume"),
    ("MW", 1, {0x20007FD9: 3}, "Noise Blanker"), ("A/B", 1, {0x20007FDA: 2}, "Filter Mode"), ("PRE", 1, {0x20007FD8: 8 << 4}, "Notch"),
    ("CMP", 1, {0x20007FD9: 11 << 4}, "CW Auto Tune"), ("NB", 1, {0x20007FDA: 9 << 4}, "Notch On/Off"),
    ("Peak Width", 1, {OURS: 3 << 2}, "150 Hz"), ("Peak Width", -1, {OURS: 1 << 2}, "40 Hz"), ("Peak Width", 9, {OURS: 3 << 2}, "150 Hz"),
    ("Notch Width", 4, {SAVED + 2: 0, SAVED + 3: 6 << 4}, "1000 Hz"), ("Notch Width", -5, {SAVED + 2: 0, SAVED + 3: 0}, "50 Hz"),
    ("Notch Pitch", 10, {SAVED + 2: 0x26, SAVED + 3: 0x22}, "1100 Hz")])
def test_every_line_changes_its_own_setting_and_nothing_else(name, clicks, change, value):
    got, p = flash_after(name, knob(clicks))
    assert got == change and p.lines[p.at] == (name, value)
    got, p = flash_after(name, *[knob(1 if clicks > 0 else -1)] * abs(clicks))
    assert got == change and p.lines[p.at] == (name, value)


WORDS_OF_STOCK = {"Mic Up/Dn": "Handle Up Down:", "Mic F1": "Handle F1:", "Mic F2": "Handle F2:", "Backlight": "LCD BL:",
                  "AUX IN Volume": "AUX IN Volum:",
                  "AUX OUT Volume": "AUX OUT Volum:", "RCLK Tune": "RCLK Tune:", "Band Stack": "Band Stack Mode:", "ON/OFF Beep": "ON/OFF Beep:"}


@pytest.mark.parametrize("name", WORDS_OF_STOCK)
def test_stocks_settings_have_stocks_ranges_and_words(name):
    h, at = Head("head"), 0x08020A68 + 0x34 * list(WORDS_OF_STOCK).index(name)                 # its own table
    where, (low, high) = h.word(at + 0x10), struct.unpack("<2i", h.read(at + 0x18, 8))
    assert h.text(h.word(at)) == WORDS_OF_STOCK[name]
    d, seen = desk(), set()
    if high - low > 20:
        acts = [knob(5000), knob(1), knob(-9000), knob(-1)]
    else:
        acts = [knob(1)] * (high - low + 3) + [knob(-1)] * (2 * (high - low) + 3)
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: seen.add(d.h.word(where)), begin=0x08012EA4, end=0x08012EA4)
    d.system(go(name), *acts, CLOSE)
    assert (min(seen), max(seen)) == (low, high) and (high - low > 20 or len(seen) == high - low + 1)


def test_numbers_and_switches_have_two_ends_and_names_go_round():
    for name, clicks, value in (("Key Debounce", 99, "15 ms"), ("Key Debounce", -99, "Off"), ("AUX IN Volume", 99, "15"), ("AUX IN Volume", -99, "0"),
                                ("Backlight", 99, "100 %"), ("Backlight", -99, "10 %"), ("Filter Mode", 5, "Edges"), ("Filter Mode", -2, "Simple"),
                                ("ON/OFF Beep", 5, "Disable"), ("Band Stack", -5, "HAM"), ("Battery", 5, "Li-ion 3S"), ("Palette", -11, "Pink"),
                                ("Mic Up/Dn", 3, "Frequency"), ("KNOB", 17, "Freq 10 kHz"), ("NB", -14, "Span Wide"), ("Peak Filter", 3, "On"),
                                ("Peak Width", -9, "40 Hz"),
                                ("Notch Width", 20, "1500 Hz"), ("Notch", -1, "Off"), ("Notch Follow", 1, "On")):
        assert marked(desk().system(go(name), knob(clicks), CLOSE)[1]) == (name, value)


def test_the_dial_goes_through_the_digits():
    """In with the first press, out with the last one, back at the digit that it began with."""
    d = desk()
    seen = d.system(go("RCLK Tune"), knob(-3), DIAL, dial(-2), DIAL, dial(-3), DIAL, dial(-1), knob(-1), DIAL, dial(-1), knob(1), CLOSE)
    assert [(*marked(p), page(p).digit, page(p).editing) for p in seen] == [
        ("RCLK Tune", "0 Hz", 0, False), ("RCLK Tune", "-3 Hz", 1, False), ("RCLK Tune", "-3 Hz", 1, True), ("RCLK Tune", "-5 Hz", 1, True),
        ("RCLK Tune", "-05 Hz", 1, True), ("RCLK Tune", "-35 Hz", 1, True), ("RCLK Tune", "-035 Hz", 1, True), ("RCLK Tune", "-135 Hz", 1, True),
        ("RCLK Tune", "-235 Hz", 1, True), ("RCLK Tune", "-235 Hz", 3, False), ("AUX OUT Volume", "15", None, False),
        ("AUX OUT Volume", "15", None, False)]
    seen = d.system(go("RIT"), DIAL, dial(3), FILTER, dial(2), VOL, dial(1), DIAL, CLOSE)         # every knob's press does it
    assert [(marked(p)[1], page(p).digit, page(p).editing) for p in seen] == [
        ("00 Hz", 0, False), ("00 Hz", 0, True), ("30 Hz", 0, True), ("030 Hz", 0, True), ("230 Hz", 0, True), ("230 Hz", 2, True),
        ("231 Hz", 2, True), ("231 Hz", 1, False)]
    *_, moved, inside, further, out = d.system(go("RIT"), VOL, DIAL, DIAL, EXIT, CLOSE)
    assert [(page(p).digit, page(p).editing) for p in (moved, inside, further, out)] == [(0, False), (1, True), (0, True), (1, False)]


@pytest.mark.parametrize("press", [FILTER, VOL])
def test_a_press_goes_on_to_the_next_digit(press):
    """The small knobs need not go in first."""
    d = desk()
    value = lambda p: (marked(p)[1], page(p).digit)
    seen = d.system(go("RCLK Tune"), knob(-3), press, knob(-2), press, knob(-5), press, knob(1), press, knob(3), press, knob(20),
                    dial(1), dial(-1), CLOSE)
    assert [value(p) for p in seen] == [
        ("0 Hz", 0), ("-3 Hz", 1), ("-03 Hz", 1), ("-23 Hz", 1), ("-023 Hz", 1), ("-523 Hz", 1), ("-523 Hz", 3), ("-522 Hz", 3), ("-522 Hz", 2),
        ("-492 Hz", 2), ("-492 Hz", 1), ("1000 Hz", 1), (number(VERSION), None), ("1000 Hz", 3)]
    assert d.h.word(0x20008068) == 1000
    seen = d.system(go("Backlight"), knob(-1), press, knob(4), press, knob(1), knob(9), knob(-9), press, knob(-6), CLOSE)
    assert [value(p) for p in seen] == [("80 %", 0), ("70 %", 0), ("70 %", 1), ("74 %", 1), ("74 %", 0), ("84 %", 0), ("100 %", 1), ("10 %", 0),
                                        ("10 %", 1), ("10 %", 1)]
    seen = d.system(go("Notch Pitch"), knob(-1), press, knob(-3), press, knob(-90), press, knob(2), CLOSE)         # by 10 Hz, or by 100 Hz
    assert [value(p) for p in seen] == [("1000 Hz", 2), ("990 Hz", 1), ("990 Hz", 0), ("690 Hz", 0), ("690 Hz", 1),
                                       ("300 Hz", 1), ("300 Hz", 0), ("500 Hz", 0)]


def test_a_number_that_is_shorter_than_its_digits():
    """In AM the notch goes down to 50 Hz."""
    d = desk()
    d.h.write(SETTINGS + 9, b"\6")
    seen = d.system(go("Notch Pitch"), knob(-99), VOL, knob(1), VOL, knob(1), knob(-1), CLOSE)
    values = [(marked(p)[1], page(p).digit) for p in seen[1:]]
    assert values == [("50 Hz", 0), ("050 Hz", 0), ("150 Hz", 0), ("150 Hz", 1), ("160 Hz", 1), ("150 Hz", 1)]


@pytest.mark.parametrize("press", [DIAL, FILTER, VOL])
def test_a_press_flips_a_switch_and_leaves_plain_numbers_alone(press):
    for name, values in (("Band Stack", ("Full", "HAM")), ("Clean TX", ("Off", "On")), ("Notch", ("On", "Off")), ("Peak Filter", ("On", "Off")),
                         ("Notch Follow", ("Off", "On")), ("Auto Notch", ("On", "Off")), ("Notch Width", ("200 Hz",) * 2),
                         ("Key Debounce", ("5 ms", "5 ms")), ("AUX IN Volume", ("8", "8")), ("AUX OUT Volume", ("15", "15"))):
        d = desk()
        flags = d.h.word(SETTINGS + 0x24)
        _, a, b = d.system(go(name), press, press, CLOSE)
        assert (marked(a), marked(b)) == ((name, values[0]), (name, values[1])) and d.h.word(SETTINGS + 0x24) == flags


def test_the_light_follows_at_once():
    d, lights = desk(), []
    d.h.u.hook_add(UC_HOOK_CODE, lambda uc, *_: lights.append(uc.reg_read(UC_ARM_REG_R0)), begin=0x08013130, end=0x08013130)
    d.system(go("Backlight"), knob(-1), knob(-2), EXIT, EXIT)
    assert lights == [70, 50] and d.h.word(0x2000800C) == 50 == saved(d.h).log[13]
    d.system(EXIT, OPEN, CLOSE) if d.h.read(Head.PLACE + 1, 1)[0] else d.system(OPEN, CLOSE)
    assert lights == [70, 50]                                    # what LOCK has dimmed stays so


@pytest.mark.parametrize("leave", [(EXIT, EXIT), (CLOSE,)])
@pytest.mark.parametrize("simple", [0, 1, 2])
def test_a_new_filter_mode_is_put_to_use_when_the_menu_closes(simple, leave):
    """Not before: on the way past Stock the filters would lose what was set."""
    d, calls = desk(), []
    at = d.h.syms["mode_chosen"] & ~1
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: calls.append(d.h.read(OURS, 1)[0]), begin=at, end=at)
    d.system(go("Filter Mode"), *[knob(1)] * (3 + simple), *leave)
    assert d.h.read(OURS, 1)[0] == simple and calls == ([simple] if simple else [])
    d.system(dial(0), CLOSE)
    d.system(go("Power Off"), knob(1), CLOSE)                    # which is in the same byte
    assert d.h.read(OURS, 1)[0] == simple | 1 << 4 and calls == ([simple] if simple else [])


@pytest.mark.parametrize("ways", [(CLOSE,), (0x200,), (EXIT, EXIT), (EXIT, CLOSE)])
def test_every_way_out_keeps_the_changes(ways):
    d = desk()
    d.system(go("Fast Dial"), knob(2), dial(2), knob(1), *ways)
    assert d.h.read(0x200071A9, 1) == b"\0" and stored(d)       # FUNC is not left on
    assert [marked(d.system(go(name), CLOSE)[0])[1] for name in ("Fast Dial", "Band Stack")] == ["Medium", "Full"]


def test_nothing_is_left_over_when_it_closes():
    d = desk()
    freq, settings = d.freq, d.h.read(SETTINGS, 0x60)
    for acts in ((go("Fast Dial"), knob(1), knob(-1), dial(2), CLOSE), (("volume", -1), VOL, EXIT, EXIT)):
        d.system(*acts)
        d.passes(5)
        assert d.freq == freq and d.h.read(SETTINGS, 0x60) == settings
        d.h.spectrum(np.full(160, 3))
        fresh = desk()
        fresh.passes(5), fresh.h.spectrum(np.full(160, 3))
        assert (d.h.lcd == fresh.h.lcd).all()


def test_clicks_from_before_it_opens_do_not_count():
    d = desk()
    at = d.h.syms["system_menu"] & ~1
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: [d.h.turn(k, 3) for k in Head.KNOBS], begin=at, end=at)
    assert topics(d.system(dial(0), CLOSE)[0]).at == "Favorites"
    d.system(go("Speed"), CLOSE)
    assert marked(d.system(dial(0), CLOSE)[0]) == ("Speed", "15 WPM")


def test_a_click_that_comes_with_a_key_counts_first():
    """Both are there at once if they happen while the screen is drawn. One more click each time, and then the key."""
    d = desk()
    seen = d.system(go("VOL"), (DIAL, "filter", 1), (DIAL, "dial", 2), (DIAL, "dial", 1), (EXIT, "volume", 5), (NEXT, "volume", 1), (PREV, "dial", 1),
                    (PIN, "dial", 1), (EXIT, "filter", 1), (OPEN, "dial", 1), (CLOSE, "filter", 1))
    assert [choices(p)[2:4] for p in (seen[1], seen[3])] == [("Freq 10 kHz",) * 2, ("Filter Mode",) * 2]
    assert page(seen[2]).lines[1] == ("VOL", "RIT") and marked(seen[4]) == ("MW", "Filter Mode")
    assert [marked(p) for p in seen[5:8]] == [("Battery", "LiFePO4"), ("MW", "Noise Blanker"), ("A/B", "Break-In")] and page(seen[7]).pinned == ["A/B"]
    assert topics(seen[8]).at == "Buttons" and page(seen[9]).tab == "System"
    assert d.h.read(STORED, 3) == b"\x08\x03\x02" and d.h.word(0x20007FEC) == 0
    assert d.h.read(NEWER + 2, 1)[0] == 1                        # Low Batt Power, where that topic was left


def test_the_samples():
    """The page shows what the colours look like on its line, and only there."""
    plain, scope, fire, decoder, white, back = desk().system(go("VFO Scroll"), dial(2), knob(3), dial(2), knob(2), dial(-4), CLOSE)
    assert (plain[82:] == back[82:]).all() and len(page(plain).help) == 3
    for p in (scope, fire, decoder, white):
        assert p[98:110].any() and not p[92:98].any() and not p[110:112].any() and not p[98:110, :16].any() and not p[98:110, 144:].any()
        assert len(page(p).help) == 1
    assert (scope != fire)[98:110].any()
    assert text(decoder, 16, 101, 8, SMALL)[0] == "CQ CQ DE" == text(white, 16, 101, 8, SMALL)[0]
    assert text(white, 16, 101, 8, SMALL)[1] == {0xFFFF} != text(decoder, 16, 101, 8, SMALL)[1]


# ---- the version ----

@pytest.mark.parametrize("main,shown", [(VERSION, number(VERSION)), (0, number(VERSION) + "/--")] + [
    (main, g90fw.number(VERSION) + shown) for main, shown in ((0x181, "/1.81"), (0x199, "/1.99"), (0x1199, "/1.199"), (0x505, "/5.5"))])
def test_the_version_line_knows_both_units_at_once(main, shown):
    """With two numbers there is no V: it would touch the name on the left."""
    d, asked = desk(), []
    assert len("Version" + shown) <= 18                          # 19 letters fill the line
    d.h.write(MAIN_NUMBER, struct.pack("<H", main))
    d.h.on_delay = asked.append
    assert marked(d.system(go("Version"), knob(3), CLOSE)[1]) == ("Version", shown) and not asked
    assert topics(d.system(EXIT, CLOSE)[0]).version == shown


@pytest.mark.parametrize("press", [DIAL, FILTER, VOL])
@pytest.mark.parametrize("back", [EXIT, CLOSE, OK, DIAL])
def test_a_press_opens_the_version_page(press, back):
    d = desk()
    d.h.write(0x200080E4, b"\1"), d.h.write(0x20008108, b"3fa9c1b\0")                          # already asked for
    here, version, again = d.system(go("Version"), press, back, CLOSE)
    assert (here == again).all() and marked(here)[0] == "Version"
    n = number(VERSION)[1:]
    assert about(version) == {"head": (n, "g90-refit", "local", 0x45DE), "main": (n, "g90-refit", "3fa9c1b", 0x45DE), "region": "CHN"}
    assert d.h.read(0x200080E4, 1) == b"\0"                      # so it asks again next time


# ---- the lists ----

@pytest.mark.parametrize("name", DEFINES)
def test_the_list_of_a_user_define(name):
    """FUNC, then hold: all choices are there, the one so far in green."""
    key, title, names = DEFINES[name]
    d, every = desk(), sum(names, [])
    before, pictures = stored(d), None
    start = {"MW": 1, "PRE": 6, "CMP": 9, "NB": 7}.get(name, 0)
    pictures = d.menu(key, *[knob(1)] * len(every), knob(-2), EXIT, func=name != "KNOB")
    lists = [choices(p) for p in pictures]
    assert [l.at for l in lists] == [every[(start + i + 1) % len(every)] for i in range(len(every))] + [every[start - 2]]
    for l in lists:
        left = 1 if l.at in sum(names[2:], []) else l.names[0] == names[1]                     # it goes back only when it has to
        assert l[:3] == (title, names[left:left + 2], every[start] if every[start] in sum(names[left:left + 2], []) else None)
        assert l.keys == "- OK EXIT -" and l.bar == (None if len(names) == 2 else (left * 160 // 3, (left + 2) * 160 // 3))
    assert stored(d) == before
    for last in (OK, DIAL, FILTER, VOL):
        d.menu(key, knob(1), last, func=name != "KNOB")
        start = (start + 1) % len(every)
        assert marked(d.system(go(name), CLOSE)[0]) == (name, every[start])
        assert choices(d.menu(key, knob(0), EXIT, func=name != "KNOB")[0])[2:4] == (every[start], every[start])


LISTS = {"Palette": 10, "Contrast": 3, "Decoder": 8, "Mic Up/Dn": 3, "License": 5} | {name: count for name, count in CHOICES.items() if count > 2}


@pytest.mark.parametrize("name", LISTS)
def test_a_press_lists_what_the_dial_goes_through(name):
    d, count = desk(), LISTS[name]
    values = [marked(p)[1] for p in d.system(go(name), *[knob(1)] * count, CLOSE)]
    d = desk()
    before = stored(d)
    seen = d.system(go(name), DIAL, *[knob(1)] * count, knob(1), EXIT, DIAL, knob(1), OK, DIAL, knob(1), FILTER, CLOSE)
    lists = [choices(p) for p in seen[1:count + 3]]
    assert [l.at for l in lists] == values + [values[1]] and all(l.was in (values[0], None) and l.keys == "- OK EXIT -" for l in lists)
    assert set(sum((sum(l.names, []) for l in lists), [])) == set(values) and lists[0].was == values[0]
    assert count > 14 or all(l.names == lists[0].names and l.was == values[0] for l in lists)
    assert lists[0].title == DEFINES.get(name, (0, name))[1]
    back, _, _, one, _, _, two = seen[count + 3:]
    assert (back == seen[0]).all()                               # EXIT: nothing has changed
    assert [marked(p) for p in (one, two)] == [(name, values[1]), (name, values[2 % count])]
    direct, _ = flash_after(name, knob(2))
    assert changed(before, stored(d)) == direct


@pytest.mark.parametrize("name", [name for name, count in LISTS.items() if count < 6])
def test_a_short_list_tells_what_the_marked_choice_does(name):
    """The same as the green lines on the page."""
    count = LISTS[name]
    d = desk()
    pages = [page(p) for p in d.system(go(name), *[knob(1)] * count, CLOSE)]
    green = [[text for text, ink in p.help if ink == GREEN] for p in pages]
    lists = d.system(go(name), DIAL, *[knob(1)] * count, EXIT, CLOSE)[1:count + 2]
    assert [choices(p).at for p in lists] == [p.lines[p.at][1] for p in pages]
    for picture, want in zip(lists, green):
        rows = [text(picture, 2, y, 26, SMALL)[0].strip() for y in ((84, 93, 102) if count < 5 else (102,))]
        assert [row for row in rows if row] == want and (count < 5 or not picture[95:102].any()) and not picture[110:112].any()


def test_a_choice_can_be_heard_before_it_is_taken():
    """The list sets each one that is marked, and EXIT takes it back."""
    d, seen = desk(), []
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: seen.append(d.h.read(MORE, 1)[0]), begin=0x08012EA4, end=0x08012EA4)
    d.system(go("Digital NR"), DIAL, knob(1), knob(1), EXIT, CLOSE)
    assert list(dict.fromkeys(seen)) == [0, 0xA0, 0x20] and seen[-1] == 0


@pytest.mark.parametrize("which", ["volume", "filter", "dial"])
def test_any_knob_moves_in_a_list(which):
    d = desk()
    volume = d.h.word(SETTINGS + 0x30)
    lists = [choices(p) for p in d.menu(VOL, *[(which, 1)] * 3, (which, 7), (which, -4), (which, -20), EXIT)]
    assert [l.at for l in lists] == ["Freq 10 kHz", "Freq 1 kHz", "RIT", "PO Level", "Filter Center", "Freq 1 kHz"]
    d.passes(5)
    assert d.h.word(SETTINGS + 0x30) == volume                   # none of the clicks is left over for the volume


def test_the_sample_in_a_list_follows_and_comes_back():
    page_, first, fire, again = desk().system(go("Palette"), DIAL, knob(3), EXIT, CLOSE)
    assert (page_[98:110] == first[90:102]).all() and (first != fire)[90:102].any() and (again == page_).all()
    assert not first[102:112].any() and not first[85:90].any()
    seen = desk().system(go("Decoder"), DIAL, knob(3), EXIT, CLOSE)
    assert [text(p, 16, 80, 8, SMALL)[0] for p in seen[1:3]] == ["CQ CQ DE"] * 2
    assert text(seen[1], 16, 80, 8, SMALL)[1] == {0x07E0} and text(seen[2], 16, 80, 8, SMALL)[1] == {0x07FF}


# ---- lists that are longer than the screen ----

def long_list(count, at=0):
    """A radio with so many choices for User define 2, named 0 to count - 1."""
    d, state = desk(), [at]
    h, setting = d.h, d.h.syms["knob_settings"] + 20
    _, _, now, choose, name, _ = struct.unpack("<2h4I", h.read(setting, 20))
    h.write(setting + 2, struct.pack("<h", count - 1))

    def write(_, n, room, *__):
        h.write(room, f"Choice {n}".encode() + b"\0")
        return room

    for f, does in ((now, lambda *_: state[0]), (choose, lambda _, n, *__: state.__setitem__(0, n)), (name, write)):
        h.stub(f & ~1, f & ~1, does)
    return d, state


@pytest.mark.parametrize("count", [15, 20, 21, 22, 30, 99])
def test_a_long_list_moves_on_by_one_column(count):
    """The marked choice is always there, its neighbours too, and a step moves the columns by one at most, except round the end."""
    d, state = long_list(count)
    columns, left = (count + 6) // 7, 0
    for click in (1, -1):
        seen = [choices(p) for p in d.menu(VOL, *[dial(click)] * min(count + 2, 40), EXIT)]
        assert state == [0]
        left = 0
        for i, l in enumerate(seen):
            at = click * (i + 1) % count
            left = min(max(left, at // 7 - 1), at // 7)
            assert l.at == f"Choice {at}" and l.names == [[f"Choice {n}" for n in range(7 * c, min(7 * c + 7, count))] for c in (left, left + 1)]
            assert l.bar == (160 * left // columns, 160 * (left + 2) // columns)
            assert l.was == ("Choice 0" if left == 0 else None)


@pytest.mark.parametrize("count,at", [(15, 14), (30, 0), (30, 20), (30, 29), (99, 50)])
def test_a_long_list_opens_with_the_choice_in_sight(count, at):
    d, state = long_list(count, at)
    first, far, _ = (choices(p) for p in d.menu(VOL, dial(0), dial(-at), dial(at), EXIT))
    assert first.at == first.was == f"Choice {at}" and first.at in sum(first.names, []) and far.at == "Choice 0" and state == [at]
    d.menu(VOL, dial(3), OK)
    assert state == [(at + 3) % count]


def test_only_a_long_list_has_a_scroll_bar():
    assert [choices(long_list(n)[0].menu(VOL, dial(0), EXIT)[0]).bar for n in (13, 14, 15)] == [None, None, (0, 106)]


# ---- a radio that never saved anything, and damaged settings ----

@pytest.mark.parametrize("junk", [b"\xff", b"\x00", b"\x7f", b"\xee"])
def test_nonsense_shows_as_something_that_can_be_chosen(junk):
    d = desk()
    d.h.write(FLASH, junk * 4 * WORDS), d.h.write(OURS, junk * 3)
    pages = [page(p) for p in d.system(go(LINES[0][1]), *WALK, CLOSE)]
    assert [(p.tab, p.lines[p.at][0]) for p in pages] == LINES and all(p.help for p in pages)
    for key in (VOL, MW, AB, PRE, CMP, NB):
        assert choices(d.menu(key, dial(0), EXIT)[0]).was in sum(FUNCTIONS + SWITCHES, [])
