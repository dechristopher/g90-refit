"""The settings in the system menu that buttons and knobs have, too: the menu, the button and the help that names it have to agree."""
import re
import struct

import numpy as np
import pytest
from emu import SETTINGS, Head
from screen import AMBER, GREEN, SMALL, cell, page, text
from test_head import FILTER_KNOB, SSB, head, windows
from test_keyer import FLASH as STORE, PLAY, store, typed
from test_menu import AB, CLOSE, CMP, LINES, MW, NB, PRE, VOL, desk, dial, go, knob, marked
from test_xit import DIAL, FUNC_KEY

KEYS = {"FUNC": FUNC_KEY, "KEY": 0x82, "POW": 0x84, "LOCK": 0x81, "AGC": 0x24, "CMP": CMP, "PRE": PRE, "NB": NB, "TUNE": 0x41, "VOL": VOL,
        "DIAL": DIAL, "MW": MW, "A/B": AB}
VFO_B, MODE, FUNC_ON, POPUP_MS = SETTINGS + 0x36, 9, 0x200071A9, 0x200071BC
LSB, LD, USB, UD, CW, CWR, NFM, AM = range(8)
NAMES = [name for _, name in LINES]


def told(d, name, colour=AMBER):
    return " ".join(words for words, ink in page(d.system(go(name), CLOSE)[0]).help if ink == colour)


def presses(help_line):
    """"Button: FUNC, KEY 2 times" as [(key, held)]"""
    acts = []
    for part in help_line.removeprefix("Button: ").split(", "):
        held, name, times = re.fullmatch(r"(hold )?(\S+)(?: (\d) times)?", part).groups()
        acts += [(KEYS[name], bool(held))] * int(times or 1)
    return acts


def settings(d):
    return d.h.read(SETTINGS, 0x60)


def close_popup(d):
    d.h.write(POPUP_MS, bytes(4)), d.passes(20)


def by_button(d, name, *turns):
    """As the help says, and then these turns of the dial. Returns the settings after each."""
    seen = []
    for key, held in presses(told(d, name) or told(desk(), name)):        # at 0 ms BK Delay has something else to say there
        (d.hold if held else d.press)(key)
    seen.append(settings(d))
    for n in turns:
        d.turn(n)
        seen.append(settings(d))
    if d.h.read(FUNC_ON, 1)[0]:
        d.press(FUNC_KEY)
    close_popup(d)
    return seen


BY_BUTTON = ["AGC", "PRE/ATT", "RF Gain", "Noise Blanker", "NB Level", "NB Width", "Speed", "Key Type", "Iambic Mode", "Dah Ratio", "Break-In", "BK Delay",
             "CW Tone", "CW Volume", "CW Decoder", "Mic Gain", "Mic Input", "Compressor", "VOX", "VOX Gain", "Anti-VOX", "VOX Delay", "Power",
             "SWR Limit", "Tuner", "Split", "RIT", "XIT", "Span", "Averaging"]
AT_ONCE = {"AGC": 4, "PRE/ATT": 3, "Tuner": 2, "Compressor": 2, "Split": 2, "CW Decoder": 2, "Break-In": 2}         # a press is a step, without the dial
SWITCHES = "Noise Blanker", "Mic Input", "VOX", "Iambic Mode"                  # a click is the other choice there. In the menu they have two ends
ENDS = {"RF Gain": ("1 %", "100 %"), "NB Level": ("0", "10"), "NB Width": ("0", "10"), "Speed": ("5 WPM", "50 WPM"), "Dah Ratio": ("2.0", "3.5"),
        "BK Delay": ("0 ms", "1000 ms"), "CW Tone": ("300 Hz", "1100 Hz"), "CW Volume": ("Off", "100 %"), "Mic Gain": ("0", "20"),
        "VOX Gain": ("0", "100"), "Anti-VOX": ("0", "100"), "VOX Delay": ("0.0 s", "2.0 s"), "Power": ("0.1 W", "20 W"), "SWR Limit": ("1.8", "3.6"),
        "RIT": ("-500 Hz", "500 Hz"), "XIT": ("-500 Hz", "500 Hz"), "Span": ("48 kHz", "1.6 kHz"), "Averaging": ("1", "10")}
IN_ORDER = [name for name in NAMES if name in BY_BUTTON]


def start(name):
    """The way to a line, by single hertz: with RIT and XIT the menu starts with the tens."""
    return [go(name)] + [VOL, VOL] * (name in ("RIT", "XIT"))


def same(a, b):
    """Two radios with the same settings and the same main screen, with a frame from the main unit in it."""
    for d in (a, b):
        d.system(dial(0), CLOSE), d.passes(5), d.h.spectrum(np.arange(160) % 50)
    return settings(a) == settings(b) and filters(a) == filters(b) and bool((a.h.lcd == b.h.lcd).all())


def filters(d):
    return [d.h.read(d.h.word(0x20000014 + 4 * i), 28) for i in range(5)]


def test_the_help_names_a_button_for_each_of_them():
    d = desk()
    held = "Filter Mode", "Notch", "Notch Pitch", "Notch Width", "Notch Follow", "Peak Filter", "Peak Width", "SWR Sweep"          # see test_menu.py
    assert [name for name in NAMES if told(d, name).startswith("Button: ") and name not in held] == IN_ORDER
    assert presses(told(d, "CW Tone")) == [(FUNC_KEY, False), (0x82, False), (0x82, False)] and presses(told(d, "RIT")) == [(DIAL, True)]


@pytest.mark.parametrize("name", IN_ORDER)
def test_the_menu_does_what_the_button_does(name):
    a, b = desk(), desk()
    values, before, round_ = [], settings(a), AT_ONCE.get(name, name in SWITCHES and 2)
    for n in range(round_ or 0):
        by_button(a, name, *[1] * (name in SWITCHES))
        _, value = marked(a.system(go(name), CLOSE)[0])
        for click in [1] * round_ if round_ > 2 else [1, -1]:
            if marked(b.system(go(name), knob(click), CLOSE)[1])[1] == value:
                break
        assert same(a, b)
        values.append(value)
    if round_:
        assert len(set(values)) == round_ and settings(a) == before
        return
    for turns in ((1,), (1, -1), (2, -1), (1, 1, -1)):
        seen = by_button(a, name, *turns)
        shown = b.system(*start(name), *map(knob, turns), CLOSE)
        assert same(a, b) and marked(a.system(*start(name), CLOSE)[-1]) == marked(shown[-1])
        values += seen
    assert len(set(values)) > 1


@pytest.mark.parametrize("name", ENDS)
def test_both_ends_are_those_of_the_button(name):
    a, b = desk(), desk()
    for clicks, end in ((-9999, 0), (9999, 1)):
        *_, wanted = by_button(a, name, clicks)
        last = b.system(*start(name), knob(clicks), CLOSE)[-1]
        assert marked(last) == (name, ENDS[name][end]) and settings(b) == wanted


# ---- on a knob ----

ON_A_KNOB = ["RIT", "XIT", "Filter Width", "Filter Center", "Filter Low", "Filter High", "Squelch", "Power", "RF Gain", "Span", "Speed", "CW Tone",
             "CW Volume"]                                        # from the fourth on in the lists of User define 1 and 2


@pytest.mark.parametrize("name", ON_A_KNOB)
def test_the_menu_does_what_the_knob_does(name):
    """With this on the volume knob, which the help knows. The filters of CW are narrow enough to go by 50 Hz with the knob, too."""
    a, b = desk(), desk()
    for d in (a, b):
        d.h.write(SETTINGS + MODE, bytes([CW]))
        d.system(go("Filter Mode"), knob(1), CLOSE), d.system(go("VOL"), knob(3 + ON_A_KNOB.index(name)), CLOSE)
        assert told(d, name) == "Knob: hold VOL, turn it"
    before, moved = (settings(a), filters(a)), 0
    for clicks in (3, -1, 2, -5, 1):
        a.hold(VOL), a.h.turn("volume", clicks), a.passes(2), a.press(VOL), close_popup(a)
        b.system(go(name), knob(clicks), CLOSE)
        assert same(a, b)
        moved += (settings(a), filters(a)) != before
    assert moved > 2


def test_the_filter_knob_comes_first():
    d = desk()
    for name in ("KNOB", "VOL"):
        d.system(go(name), knob(6 + 3), CLOSE)
    assert told(d, "Squelch") == "Knob: hold KNOB, turn it"
    d.system(go("KNOB"), knob(1), CLOSE)
    assert told(d, "Squelch") == "Knob: hold VOL, turn it" and told(d, "Power") == "Knob: hold KNOB, turn it"


def test_squelch():
    d = desk()
    shown = [marked(p)[1] for p in d.system(go("Squelch"), *[knob(1)] * 10, knob(-99), CLOSE)]
    assert shown == ["Off", *"123456789", "9", "Off"]
    d.system(go("Squelch"), knob(4), CLOSE)
    assert settings(d)[0x2D] == 4


# ---- what depends on the VFO, the mode and the band ----

@pytest.mark.parametrize("vfo", [0, 1])
def test_each_vfo_has_its_own_agc_and_preamp(vfo):
    d = desk()
    d.h.write(VFO_B, bytes([d.h.read(VFO_B, 1)[0] & ~1 | vfo]))
    d.h.write(SETTINGS + 0x10 * vfo + 8, b"\2"), d.h.write(SETTINGS + 0x10 * vfo + 10, b"\1")
    before = settings(d)
    seen = d.system(go("AGC"), knob(1), dial(1), knob(1), CLOSE)
    assert [marked(p) for p in seen] == [("AGC", "Slow"), ("AGC", "Fast"), ("PRE/ATT", "Attenuator"), ("PRE/ATT", "Off")]
    after = settings(d)
    assert {i: b for i, (a, b) in enumerate(zip(before, after)) if a != b} == {16 * vfo + 8: 0, 16 * vfo + 10: 2}


def test_agc_and_preamp_have_the_names_that_the_main_screen_has():
    """There it says AGC-A, AGC-S, AGC-F or AGC--, and has a P or an A in a box."""
    d, agc, boxes = desk(), {}, {}
    for _ in range(4):
        name = marked(d.system(go("AGC"), knob(1), CLOSE)[1])[1]
        d.passes(5)
        agc[name] = "".join(cell(d.h.lcd, 83 + 6 * i, 2, SMALL)[0] for i in range(5))
    assert agc == {"Auto": "AGC-A", "Slow": "AGC-S", "Fast": "AGC-F", "Off": agc["Off"]} and agc["Off"][:4] != "AGC-" or agc["Off"] not in agc
    for _ in range(3):
        name = marked(d.system(go("PRE/ATT"), knob(1), CLOSE)[1])[1]
        d.passes(5)
        boxes[name] = d.h.lcd[:11, :12].copy()
    assert not boxes["Off"].any() and (boxes["Preamp"] != boxes["Attenuator"]).any()


def test_xit_from_the_menu_counts_for_the_edge_of_the_band():
    d = desk()
    d.h.write(SETTINGS + 4, struct.pack("<I", 14_349_900)), d.passes(5)
    assert d.may_transmit
    d.system(go("XIT"), knob(9), CLOSE), d.passes(5)
    assert d.xit == 90 and d.may_transmit
    d.system(go("XIT"), knob(2), CLOSE), d.passes(5)
    assert d.xit == 110 and not d.may_transmit
    d.system(go("XIT"), knob(-20), CLOSE), d.passes(5)
    assert (d.xit, d.rit) == (-90, 0) and d.may_transmit


def test_rit_and_xit_leave_each_other_alone():
    d = desk()
    seen = d.system(go("RIT"), knob(-3), VOL, knob(-4), VOL, knob(1), dial(1), knob(2), dial(-1), CLOSE)
    assert [marked(p)[1] for p in seen] == ["00 Hz", "-30 Hz", "-030 Hz", "-430 Hz", "-430 Hz", "-429 Hz", "00 Hz", "20 Hz", "-429 Hz"]
    assert (d.rit, d.xit) == (-429, 20)
    d.h.write(SETTINGS + 0x54, struct.pack("<i", -30))           # stock leaves ones where we keep XIT
    assert marked(d.system(go("XIT"), CLOSE)[0])[1] == "00 Hz"
    d.system(go("RIT"), knob(4), CLOSE)
    assert d.h.word(SETTINGS + 0x54) == 10


@pytest.mark.parametrize("name", NAMES)
def test_nothing_on_the_page_is_out_of_date(name):
    """Whatever a click changes, also on the lines around, looks as if the menu had been opened just now."""
    d = desk()
    d.h.write(SETTINGS + MODE, bytes([CW])), d.system(go("Filter Mode"), knob(1), CLOSE)
    for click in (1, 1, -1):
        *_, picture = d.system(go(name), knob(click), CLOSE)
        assert (picture == d.system(dial(0), CLOSE)[0]).all()


# ---- the filters ----

def with_mode(mode, filter_mode=1):
    d = desk()
    d.h.write(SETTINGS + MODE, bytes([mode]))
    if filter_mode:
        d.system(go("Filter Mode"), knob(filter_mode), CLOSE)
    return d


def edges(d):
    """The ends of the passband that is in use, from the carrier. Both windows of stock have to be the same."""
    d.passes(2)
    low1, high1, low2, high2 = struct.unpack("<4i", d.h.read(d.h.call(0x08008C05, d.h.read(SETTINGS + MODE, 1)[0]) + 12, 16))
    assert (low1, high1) == (low2, high2)
    return low1, high1


def filter_lines(picture):
    return {name.removeprefix("Filter "): value for name, value in page(picture).lines if name.startswith("Filter ")}


@pytest.mark.parametrize("mode,tone", [(USB, 0), (LSB, 0), (UD, 0), (CW, 800), (CWR, 800)])
@pytest.mark.parametrize("filter_mode", [1, 2])
def test_the_four_lines_of_a_filter(mode, tone, filter_mode):
    """They always belong together, and show what is heard, so in CW with the tone added."""
    d = with_mode(mode, filter_mode)
    low, high = edges(d)
    for name, clicks in (("Width", -3), ("Center", 2), ("Low", 1), ("High", -2), ("Width", 4), ("Center", -1), ("Low", -1), ("High", 3)):
        old_low, old_high = low, high
        picture = d.system(go("Filter " + name), knob(clicks), dial(10), CLOSE)[1]
        low, high = edges(d)
        lines = filter_lines(d.system(go("Filter Low"), CLOSE)[0])
        assert lines == {"Mode": ("Simple", "Edges")[filter_mode - 1], "Width": str(high - low), "Low": str(low + tone), "High": str(high + tone),
                         "Center": str((low + high - (high - low) % 100) // 2 + tone)}
        shown = filter_lines(picture)
        assert shown.items() <= lines.items() and name in shown
        by = {"Width": high - low - old_high + old_low, "Low": low - old_low, "High": high - old_high, "Center": low - old_low}[name]
        assert by == 50 * clicks and (name != "Low" or high == old_high) and (name != "High" or low == old_low)
        assert name != "Center" or high - old_high == by


@pytest.mark.parametrize("mode,lowest,highest", [(USB, 50, 4600), (LSB, 50, 4600), (UD, 50, 4600), (CW, 100, 1500), (CWR, 100, 1500)])
def test_the_ends_of_the_filter_lines(mode, lowest, highest):
    ends = lambda name, *clicks: [marked(p)[1] for p in with_mode(mode).system(go("Filter " + name), *map(knob, clicks), CLOSE)[1:]]
    assert ends("Width", -999, 999) == ["50", str(highest - lowest)]
    assert ends("Low", -999) == [str(lowest)] and ends("High", 999) == [str(highest)]
    d = with_mode(mode)
    d.system(go("Filter Low"), knob(999), CLOSE)
    low, high = edges(d)
    assert high - low == 50
    d.system(go("Filter High"), knob(-999), CLOSE)
    assert edges(d) == (low, high)                               # the ends never meet
    d.system(go("Filter Center"), knob(999), CLOSE)
    assert marked(d.system(go("Filter High"), CLOSE)[0])[1] == str(highest) and np.diff(edges(d)) == [50]
    d.system(go("Filter Center"), knob(-999), CLOSE)
    assert marked(d.system(go("Filter Low"), CLOSE)[0])[1] == str(lowest) and np.diff(edges(d)) == [50]


def test_a_wide_filter_gives_the_center_back():
    d = with_mode(USB)
    before = edges(d)
    d.system(go("Filter Width"), knob(30), CLOSE)
    assert edges(d) == (50, 4250)                                # it has pushed the center
    d.system(go("Filter Width"), knob(-30), CLOSE)
    assert edges(d) == before == (300, 3000)
    d.system(go("Filter Width"), knob(30), dial(2), knob(1), knob(-1), dial(-2), knob(-30), CLOSE)
    assert edges(d) == (800, 3500)                               # not after one of the ends has been set, even if it is back again


@pytest.mark.parametrize("mode,width", [(AM, 6000), (NFM, 9000)])
def test_am_and_fm_only_have_a_width(mode, width):
    d = with_mode(mode)
    assert filter_lines(d.system(go("Filter Low"), CLOSE)[0]) == {"Mode": "Simple", "Width": str(width), "Center": "---", "Low": "---", "High": "---"}
    values = [marked(p)[1] for p in d.system(go("Filter Width"), knob(1), knob(-1), knob(-2), knob(1), knob(-999), knob(1), CLOSE)]
    assert values == [str(w) for w in (width, width, width - 100, width - 200, width - 100, 100, 200)]           # the same on both sides
    assert edges(d) == (-100, 100)
    for name in ("Filter Center", "Filter Low", "Filter High"):
        d.system(go(name), knob(5), knob(-7), CLOSE)
        assert edges(d) == (-100, 100) and told(d, name, GREEN) == "AM, FM: only Filter Width"
    assert told(d, "Filter Width", GREEN) == ""


@pytest.mark.parametrize("n,says", enumerate(("overlap of two filters", "width. Press it: center", "low end. Press: high end")))
def test_the_help_is_right_about_the_filter_knob(n, says):
    d = with_mode(USB, n)
    assert told(d, "Filter Mode", GREEN) == says
    h = head("filter-head", simple=n, mode=USB)
    h.stub(0x08009B30, 0x08009B30, lambda *_: 0)
    h.call(FILTER_KNOB, 0)                                       # the first press only wakes it up
    seen = [windows(h, SSB)[3:]]
    for clicks in (-1, 0, -1):
        h.call(FILTER_KNOB, clicks)
        seen.append(windows(h, SSB)[3:])
    (low, high, *other), first, pressed, second = seen
    assert pressed == first and (low, high) == tuple(other)
    if n == 0:
        assert first == (low - 50, high - 50, low, high) and second == (low - 50, high - 50) * 2       # one of the two, and then the other
    else:
        moved = lambda a, b: {"width": b[1] - b[0] - a[1] + a[0], "center": (b[1] + b[0] - a[1] - a[0]) // 2,
                              "low end": b[0] - a[0], "high end": b[1] - a[1]}
        turn, press = moved(seen[0], first), moved(first, second)
        by_turn, by_press = ("width", "center") if n == 1 else ("low end", "high end")
        assert turn[by_turn] < 0 and press[by_press] < 0 and (press["width"] == 0 if n == 1 else turn["high end"] == press["low end"] == 0)


def test_stocks_filter_windows_are_left_alone():
    d = desk()
    before = filters(d)
    for name in ("Filter Width", "Filter Center", "Filter Low", "Filter High"):
        seen = d.system(go(name), knob(5), knob(-7), CLOSE)
        assert [marked(p)[1] for p in seen] == ["---"] * 3 and told(d, name, GREEN) == "Not with Filter Mode Stock"
        assert not page(d.system(go(name), DIAL, CLOSE)[1]).editing                             # there is nothing to go into
    assert filters(d) == before


def test_the_width_can_be_set_right_after_the_filter_mode():
    """It is put to use when its line is left. The lines below tell before that what it will be, and nothing is lost on the way past Stock."""
    ready = []
    for _ in range(2):
        d = desk()
        f = d.h.word(0x20000014)
        d.h.write(f + 12, struct.pack("<4i", 300, 3000, 700, 3400))                             # stock's two windows overlap from 700 to 3000 Hz
        ready.append(d)
    at_once, twice = ready
    f = at_once.h.word(0x20000014)
    windows = at_once.h.read(f, 28)
    seen = at_once.system(go("Filter Mode"), knob(1), knob(1), knob(1), knob(1), knob(0), dial(1), knob(-3), CLOSE)
    assert [filter_lines(p)["Width"] for p in seen] == ["---", "2300", "2300", "---", "2300", "2300", "2300", "2150"]
    twice.system(go("Filter Mode"), knob(1), CLOSE)
    assert twice.h.read(f + 12, 16) == struct.pack("<4i", 700, 3000, 700, 3000)
    twice.system(go("Filter Width"), knob(-3), CLOSE)
    assert same(at_once, twice)
    past, seen = desk(), []
    past.h.write(f, windows)
    past.system(go("Filter Mode"), *[knob(1)] * 3, dial(1), CLOSE)
    assert past.h.read(f, 28) == windows                         # Stock again


def test_the_cw_tone_takes_the_filter_along_as_its_button_does():
    a, b = with_mode(CW), with_mode(CW)
    for d in (a, b):
        d.system(go("Filter Low"), knob(-99), CLOSE)
    by_button(a, "CW Tone", -40), b.system(go("CW Tone"), knob(-40), CLOSE)
    assert same(a, b) and edges(b)[0] >= -400 + 50 and marked(b.system(go("Filter Low"), CLOSE)[0])[1] == str(edges(b)[0] + 400)


# ---- messages ----

EDITOR = {True: ("CW MESSAGE", "Only in CW and CWR"), False: ("VOICE MESSAGE", "Only in LSB, USB, AM, FM")}


def lets_go(d):
    """The pages for messages wait until all keys are up before they close. Somebody lets go then."""
    waits = [0, 0]

    def delay(_):
        waits[:] = d.polls, waits[1] + 1 if d.polls == waits[0] else 0
        if waits[1] > 20:
            d.h.write(Head.KEYS, 0)
    d.h.on_delay = delay
    return d


@pytest.mark.parametrize("mode", range(8))
def test_messages(mode):
    """A knob chooses one, a press opens its page, and QUIT comes back to the menu. Not in a mode that cannot send it. The dial needs a press more:
    the first one goes in."""
    d = lets_go(with_mode(mode, 0))
    for cw, able in ((True, mode in (CW, CWR)), (False, mode in (LSB, USB, AM, NFM))):
        name = "CW Message" if cw else "Voice Message"
        title, why = EDITOR[cw]
        for turn, press in ((knob(2), 0x102), (("volume", 2), VOL), (knob(2), DIAL), (dial(2), DIAL)):
            go_in = [DIAL] if press == DIAL else []
            choose = [*go_in, turn] if turn == dial(2) else [turn, *go_in]
            first, *on_the_way, inside, back, fourth = d.system(go(name), *choose, press, 0x22, knob(5), CLOSE) if able else \
                (*d.system(go(name), *choose, press, knob(0), CLOSE), None)
            third = d.system(knob(-9), knob(2), CLOSE)[1]
            assert [page(p).editing for p in on_the_way] == ([False] if not go_in else [True] * 2 if turn == dial(2) else [False, True])
            assert [marked(p)[1] for p in (first, third, back)] == ["1", "3", "3"] and (back == third).all()
            if able:
                assert text(inside, 5, 2, len(title) + 2, SMALL)[0] == title + " 3" and marked(fourth)[1] == "4"
            else:
                assert (inside == third).all() and told(d, name, GREEN) == why
            assert d.h.read(FUNC_ON, 1) == b"\0"
            d.system(go(name), knob(-9), CLOSE)


def test_the_menu_shows_how_a_message_begins():
    d = lets_go(with_mode(CW, 0))
    d.h.write(STORE, store({1: ("CQ CQ DE N0CALL N0CALL PSE K", 4), 3: ("TU 73", 0)}))
    green = [" ".join(words for words, ink in page(p).help if ink == GREEN) for p in d.system(go("CW Message"), *[knob(1)] * 3, CLOSE)]
    assert green == ["CQ CQ DE N0CALL N0CALL PSE", "(empty)", "TU 73", "(empty)"]
    *_, after = d.system(go("CW Message"), knob(-9), knob(1), VOL, *[act if act[0] == "dial" else act[0] for act in typed("K")], PRE, CLOSE)
    assert " ".join(words for words, ink in page(after).help if ink == GREEN) == "K"             # it was saved, and the menu knows


@pytest.mark.parametrize("n", range(1, 5))
def test_the_help_knows_how_a_message_is_sent(n):
    """Hold MODE or BAND, left or right."""
    d = with_mode(CW, 0)
    d.h.write(STORE, store({i: ("EEE", 0) for i in range(1, 5)}))
    d.system(go("CW Message"), knob(-9), knob(n - 1), CLOSE), d.system(go("Voice Message"), knob(-9), knob(n - 1), CLOSE)
    names = {"MODE left": 0x18, "MODE right": 0x28, "BAND left": 0x48, "BAND right": 0x88}
    said = told(d, "CW Message")
    assert said == told(d, "Voice Message") and said.startswith("Send it: hold ")
    d.hold(names[said.removeprefix("Send it: hold ")])
    assert d.h.read(PLAY, 1)[0] == n
