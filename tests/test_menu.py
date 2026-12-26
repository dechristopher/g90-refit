"""The menus with real keys and knobs: the pages of the system menu, and the lists of all choices for the seven user defines."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_R0, UC_HOOK_CODE, Head
from screen import LARGE, NAMES, SMALL, choices, page, text
from test_about import VERSION, printed
from test_define import power_on
from test_volume import EXIT, SAVE, VOL
from test_xit import DIAL, FUNC_KEY, Desk
import g90fw

NEXT, PREV, FILTER, MW, AB, PRE, CMP, NB = 0x22, 0x14, 0x102, 0x44, 0x42, 0x14, 0x12, 0x11
STORED, FLASH, WORDS, OURS = 0x20007FD8, 0x0803E800, 39, SETTINGS + 0x5C
MORE = SETTINGS + 0x59
MAIN_NUMBER = 0x2000567E                                         # in every frame
LINES = [(tab, name) for tab, names in NAMES.items() for name in names]
FUNCTIONS = [["Freq 100 kHz", "Freq 10 kHz", "Freq 1 kHz", "RIT", "XIT", "Filter Width", "Filter Center"],
             ["Filter Low", "Filter High", "SQL Level", "PO Level", "RF Gain", "FFT Span", "Key Speed"], ["CW Tone", "CW Volume"]]
SWITCHES = [["QSK", "Filter Mode", "Noise Blanker", "Sideband", "Key Type", "RIT/XIT", "Span Wide"],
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
        d.h.write(0x20000000, ready[0]), d.h.write(FLASH, ready[1])
        d.h.lcd[:] = ready[2]
        return d
    d.h.write(FLASH, b"\xff" * 4 * WORDS)
    for zero in (STORED, 0x20007FDC, 0x20007FEC, 0x20008068):    # our choices, the region, the filter knob, the clock: here -1 would be valid
        d.h.write(zero - STORED + FLASH, bytes(4))
    power_on(d.h)
    d.h.call(0x0800FD6C), d.h.call(0x0800BCC0), d.passes(5)
    d.h.write(MAIN_NUMBER, struct.pack("<H", VERSION))
    ready += d.h.read(0x20000000, 0x30000), d.h.read(FLASH, 0x800), d.h.lcd.copy()
    return d


def stored(d):
    """What a menu can change: stock's words, and ours in the settings."""
    ram = d.h.read(STORED, 4 * WORDS)
    assert ram == d.h.read(FLASH, 4 * WORDS)
    return ram, d.h.read(SETTINGS, 0x60)


def changed(a, b):
    """{address of a byte: its new value}"""
    return {start + i: y for start, old, new in ((STORED, a[0], b[0]), (SETTINGS, a[1], b[1])) for i, (x, y) in enumerate(zip(old, new)) if x != y}


def go(name):
    """The filter knob's way to a line, from the first."""
    return knob(next(i for i, line in enumerate(LINES) if line[1] == name))


def line(d):
    """The line that the system menu opens with."""
    p = page(d.system(knob(0), EXIT)[0])
    return p.tab, p.lines[p.at][0]


# ---- the pages ----

def test_all_pages():
    """Every line with what stock starts with, and ours. The keys keep their places."""
    pages = [page(p) for p in desk().system(knob(0), NEXT, NEXT, NEXT, NEXT, NEXT, EXIT)]
    assert pages[0] == pages[5] and all(p.keys == "PREV SAVE EXIT NEXT" and p.at == 0 for p in pages)
    assert [p.tab for p in pages[:5]] == list(NAMES)
    assert [p.lines for p in pages[:5]] == [
        [("Filter Mode", "Stock"), ("Fast Dial", "Off"), ("Key Debounce", "5 ms"), ("Battery", "LiFePO4"), ("Band Stack", "HAM"), ("RCLK Tune", "0 Hz"),
         ("Version", number(VERSION))],
        [("Backlight", "80 %"), ("VFO Scroll", "Center"), ("Scope", "Classic"), ("Decoder", "Auto"), ("Power On", "CRT"), ("Power Off", "CRT")],
        [("AUX IN Volume", "8"), ("AUX OUT Volume", "15"), ("ON/OFF Beep", "Enable"), ("Sidetone", "Soft"), ("Digital NR", "Off"),
         ("Auto Notch", "Off")],
        [("Up Down", "FREQ CH+/-"), ("F1", "PRE/ATT"), ("F2", "SPLT"), ("Clean TX", "On"), ("License", "Off")],
        [("KNOB", "Freq 100 kHz"), ("VOL", "Freq 100 kHz"), ("MW", "Filter Mode"), ("A/B", "QSK"), ("PRE", "Span Wide"), ("CMP", "Peak Filter"),
         ("NB", "Notch")]]


def test_the_knobs_go_through_all_lines():
    for which in ("filter", "volume"):
        for click in (1, -1):
            pages = [page(p) for p in desk().system(*[(which, click)] * len(LINES), EXIT)]
            assert [(p.tab, p.lines[p.at][0]) for p in pages] == [LINES[click * (i + 1) % len(LINES)] for i in range(len(LINES))]
    far = [page(p) for p in desk().system(knob(9), ("volume", -2), knob(20), knob(-60), EXIT)]
    assert [(p.tab, p.lines[p.at][0]) for p in far] == [LINES[i % len(LINES)] for i in (9, 7, 27, -33)]


def test_prev_and_next_turn_the_page():
    tabs = list(NAMES)
    for key, by in ((NEXT, 1), (PREV, -1), (0x88, 1), (0x48, -1)):                              # stock has two codes for each
        pages = [page(p) for p in desk().system(knob(2), *[key] * 6, EXIT)]
        assert [(p.tab, p.at) for p in pages] == [("Radio", 2)] + [(tabs[by * (i + 1) % 5], 0) for i in range(6)]


def test_the_system_menu_opens_where_it_was_left():
    d = desk()
    assert line(d) == LINES[0] == line(d)
    d.system(knob(4), EXIT)
    assert line(d) == LINES[4] == line(d)
    d.system(knob(3), SAVE)
    assert line(d) == LINES[7]
    d.system(NEXT, NEXT, NEXT, ("volume", 4), EXIT)
    assert line(d) == ("User", "PRE")
    for key, func in ((FILTER, False), (VOL, True), (MW, True), (AB, True), (NB, True)):       # other menus do not change it
        for last in (EXIT, SAVE):
            d.menu(key, knob(1), last, func=func)
            assert line(d) == ("User", "PRE")
    first, end = 0x20008854 - 0x200057EC, d.h.read(0x08011864, 4)
    assert first > 0 and int.from_bytes(end, "little") > 0x20008864 and d.h.word(0x20008864) == LINES.index(("User", "PRE"))            # start-up clears it


def test_a_line_looks_the_same_whichever_way_one_gets_there():
    d = desk()
    for n, picture in enumerate(d.system(*[knob(1)] * len(LINES), EXIT)):
        fresh = desk()
        fresh.system(("volume", n + 1), EXIT)
        assert (fresh.system(knob(0), EXIT)[0] == picture).all()


# ---- changing something ----

def flash_after(name, *acts):
    """What SAVE changes after this has been done on a line: {address: byte}. EXIT has to undo it, and a power cycle must not."""
    d = desk()
    before = stored(d)
    pictures = d.system(go(name), *acts, EXIT)
    assert stored(d) == before
    d.system(*acts, SAVE)
    after = stored(d)
    d.h.write(SETTINGS, after[1]), power_on(d.h)
    assert d.h.read(STORED, 4 * WORDS) == after[0]
    return changed(before, after), page(pictures[-1])


@pytest.mark.parametrize("name,clicks,change,value", [
    ("Filter Mode", 1, {OURS: 1}, "Simple"),
    ("Key Debounce", 3, {OURS + 2: 8 ^ 5}, "8 ms"), ("Key Debounce", -5, {OURS + 2: 5}, "Off"),
    ("Battery", 1, {OURS + 1: 1}, "Li-ion 3S"), ("Battery", -1, {OURS + 1: 3}, "Off"),
    ("Band Stack", 1, {0x2000806C: 1}, "Full"),
    ("RCLK Tune", 7, {0x20008068: 7}, "7 Hz"), ("RCLK Tune", -7, {0x20008068: 249, 0x20008069: 255, 0x2000806A: 255, 0x2000806B: 255}, "-7 Hz"),
    ("Backlight", -3, {0x2000800C: 50}, "50 %"),
    ("VFO Scroll", 1, {MORE + 1: 2}, "Straight"), ("VFO Scroll", 2, {MORE + 1: 4}, "Push"), ("VFO Scroll", -1, {MORE + 1: 6}, "Page"),
    ("Scope", 9, {0x20007FDB: 9}, "Pink"), ("Decoder", -1, {0x20007FDB: 7 << 4}, "Red"),
    ("AUX IN Volume", 2, {0x20008014: 10}, "10"), ("AUX OUT Volume", -4, {0x20008010: 11}, "11"), ("ON/OFF Beep", -1, {0x20008070: 0}, "Disable"),
    ("ON/OFF Beep", 3, {}, "Enable"), ("ON/OFF Beep", 1, {0x20008070: 0, OURS + 1: 0x80}, "dit dit"),
    ("Power On", 1, {OURS: 1 << 6}, "Dish"), ("Power On", 2, {OURS: 3 << 6}, "Noise"), ("Power On", -1, {OURS: 2 << 6}, "Stock"),
    ("Power Off", 1, {OURS: 1 << 4}, "Band fade"), ("Power Off", -1, {OURS: 2 << 4}, "Stock"),
    ("Sidetone", 1, {OURS + 1: 1 << 4}, "Warm"), ("Sidetone", -1, {OURS + 1: 2 << 4}, "Stock"),
    ("Digital NR", 1, {MORE: 0xA0}, "Low"), ("Digital NR", 2, {MORE: 0x20}, "Medium"), ("Digital NR", -1, {MORE: 0x60}, "High"),
    ("Auto Notch", 1, {MORE + 1: 1}, "On"),
    ("Up Down", 1, {0x20007FE0: 1}, "BAND+/-"), ("Up Down", 2, {0x20007FE0: 2}, "VOLUM+/-"),
    ("F1", 1, {0x20007FE4: 1}, "SPLT"), ("F1", 2, {0x20007FE4: 2}, "NB"), ("F1", -2, {0x20007FE4: 3}, "COMP"), ("F2", 3, {0x20007FE8: 4}, "AGC"),
    ("Clean TX", -1, {OURS + 1: 0x40}, "Off"), ("Fast Dial", 2, {MORE: 2}, "Medium"), ("Fast Dial", -1, {MORE: 3}, "High"),
    ("License", 1, {MORE: 1 << 2}, "Technician"), ("License", 4, {MORE: 4 << 2}, "Extra"),
    ("KNOB", 1, {0x20007FEC: 6}, "Freq 10 kHz"), ("VOL", -1, {0x20007FD8: 13}, "CW Volume"),
    ("MW", 1, {0x20007FD9: 3}, "Noise Blanker"), ("A/B", 1, {0x20007FDA: 2}, "Filter Mode"), ("PRE", 1, {0x20007FD8: 8 << 4}, "Notch"),
    ("CMP", 1, {0x20007FD9: 11 << 4}, "CW Auto Tune"), ("NB", 1, {0x20007FDA: 9 << 4}, "Notch On/Off")])
def test_every_line_changes_its_own_setting_and_nothing_else(name, clicks, change, value):
    got, p = flash_after(name, dial(clicks))
    assert got == change and p.lines[p.at] == (name, value)
    got, p = flash_after(name, *[dial(1 if clicks > 0 else -1)] * abs(clicks))
    assert got == change and p.lines[p.at] == (name, value)


WORDS_OF_STOCK = {"Up Down": "Handle Up Down:", "F1": "Handle F1:", "F2": "Handle F2:", "Backlight": "LCD BL:", "AUX IN Volume": "AUX IN Volum:",
                  "AUX OUT Volume": "AUX OUT Volum:", "RCLK Tune": "RCLK Tune:", "Band Stack": "Band Stack Mode:", "ON/OFF Beep": "ON/OFF Beep:"}


@pytest.mark.parametrize("name", WORDS_OF_STOCK)
def test_stocks_settings_have_stocks_ranges_and_words(name):
    h, at = Head("head"), 0x08020A68 + 0x34 * list(WORDS_OF_STOCK).index(name)                 # its own table
    where, (low, high) = h.word(at + 0x10), struct.unpack("<2i", h.read(at + 0x18, 8))
    assert h.text(h.word(at)) == WORDS_OF_STOCK[name]
    d, seen = desk(), set()
    if high - low > 20:
        acts = [dial(5000), dial(1), dial(-9000), dial(-1)]
    else:
        acts = [dial(1)] * (high - low + 3) + [dial(-1)] * (2 * (high - low) + 3)
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: seen.add(d.h.word(where)), begin=0x08012EA4, end=0x08012EA4)
    d.system(go(name), *acts, EXIT)
    assert (min(seen), max(seen)) == (low, high) and (high - low > 20 or len(seen) == high - low + 1)


def test_numbers_and_switches_have_two_ends_and_names_go_round():
    for name, clicks, value in (("Key Debounce", 99, "15 ms"), ("Key Debounce", -99, "Off"), ("AUX IN Volume", 99, "15"), ("AUX IN Volume", -99, "0"),
                                ("Backlight", 99, "100 %"), ("Backlight", -99, "10 %"), ("Filter Mode", 5, "Edges"), ("Filter Mode", -2, "Simple"),
                                ("ON/OFF Beep", 5, "Disable"), ("Band Stack", -5, "HAM"), ("Battery", 5, "Li-ion 3S"), ("Scope", -11, "Pink"),
                                ("Up Down", 3, "FREQ CH+/-"), ("KNOB", 17, "Freq 10 kHz"), ("NB", -14, "Span Wide")):
        p = page(desk().system(go(name), dial(clicks), EXIT)[1])
        assert p.lines[p.at] == (name, value)


@pytest.mark.parametrize("press", [DIAL, FILTER, VOL])
def test_a_press_goes_on_to_the_next_digit(press):
    d = desk()
    seen = [page(p) for p in d.system(go("RCLK Tune"), dial(-3), press, dial(-2), press, dial(-5), press, dial(1), press, dial(3), press, dial(20), knob(1),
                                      knob(-1), SAVE)]
    assert [(p.lines[5][1], p.digit) for p in seen] == [
        ("0 Hz", 0), ("-3 Hz", 1), ("-03 Hz", 1), ("-23 Hz", 1), ("-023 Hz", 1), ("-523 Hz", 1), ("-523 Hz", 3), ("-522 Hz", 3), ("-522 Hz", 2),
        ("-492 Hz", 2), ("-492 Hz", 1), ("1000 Hz", 1), ("1000 Hz", None), ("1000 Hz", 3)]
    assert d.h.word(0x20008068) == 1000
    seen = [page(p) for p in d.system(PREV, NEXT, NEXT, dial(-1), press, dial(4), press, dial(1), dial(9), dial(-9), press, dial(-6), EXIT)]
    assert [(p.lines[0][1], p.digit) for p in seen[2:]] == [
        ("80 %", 0), ("70 %", 0), ("70 %", 1), ("74 %", 1), ("74 %", 0), ("84 %", 0), ("100 %", 1), ("10 %", 0), ("10 %", 1), ("10 %", 1)]


@pytest.mark.parametrize("press", [DIAL, FILTER, VOL])
def test_a_press_flips_a_switch_and_leaves_plain_numbers_alone(press):
    for name, values in (("Band Stack", ("Full", "HAM")), ("Clean TX", ("Off", "On")),
                         ("Key Debounce", ("5 ms", "5 ms")), ("AUX IN Volume", ("8", "8")), ("AUX OUT Volume", ("15", "15"))):
        d = desk()
        flags = d.h.word(SETTINGS + 0x24)
        _, a, b = (page(p) for p in d.system(go(name), press, press, EXIT))
        assert (a.lines[a.at], b.lines[b.at]) == ((name, values[0]), (name, values[1])) and d.h.word(SETTINGS + 0x24) == flags


def test_the_light_follows_at_once():
    d, lights = desk(), []
    d.h.u.hook_add(UC_HOOK_CODE, lambda uc, *_: lights.append(uc.reg_read(UC_ARM_REG_R0)), begin=0x08013130, end=0x08013130)
    d.system(go("Backlight"), dial(-1), dial(-2), EXIT)
    assert lights == [70, 50, 80] and d.h.word(0x2000800C) == 80
    lights.clear()
    d.system(dial(-1), SAVE)
    assert lights == [70, 70] and d.h.word(0x2000800C) == 70 == d.h.word(0x2000800C - STORED + FLASH)


@pytest.mark.parametrize("last,simple,clicks", [(SAVE, 1, 1), (SAVE, 2, 2), (EXIT, 0, 1), (EXIT, 0, 2)])
def test_a_new_filter_mode_is_put_to_use_when_it_is_saved(last, simple, clicks):
    d, calls = desk(), []
    at = d.h.syms["mode_chosen"] & ~1
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: calls.append(d.h.read(OURS, 1)[0]), begin=at, end=at)
    d.system(dial(clicks), last)
    assert d.h.read(OURS, 1)[0] == simple and calls == ([simple] if simple else [])
    d.system(last)
    assert calls == ([simple] if simple else [])                 # and only then
    d.system(go("Power Off"), dial(1), SAVE)                     # which is in the same byte
    assert d.h.read(OURS, 1)[0] == simple | 1 << 4 and calls == ([simple] if simple else [])


@pytest.mark.parametrize("key", [EXIT, FUNC_KEY])
def test_func_closes_it_like_exit(key):
    d = desk()
    before = stored(d)
    d.system(dial(1), key)
    assert stored(d) == before and d.h.read(0x200071A9, 1) == b"\0"                            # FUNC is not left on


def test_nothing_is_left_over_when_it_closes():
    d = desk()
    freq, settings = d.freq, d.h.read(SETTINGS, 0x60)
    for acts in ((("volume", 3), dial(1), dial(-1), knob(2), EXIT), (("volume", -1), VOL, EXIT)):
        d.system(*acts)
        d.passes(5)
        assert d.freq == freq and d.h.read(SETTINGS, 0x60) == settings
        d.h.spectrum(np.full(160, 3))
        fresh = desk()
        fresh.passes(5), fresh.h.spectrum(np.full(160, 3))
        assert (d.h.lcd == fresh.h.lcd).all()


def test_clicks_from_before_it_opens_do_not_count():
    d = desk()
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: [d.h.turn(k, 3) for k in Head.KNOBS], begin=d.h.syms["system_menu"] & ~1, end=d.h.syms["system_menu"] & ~1)
    p = page(d.system(knob(0), EXIT)[0])
    assert p.at == 0 and p.lines[0] == ("Filter Mode", "Stock")


def test_a_click_that_comes_with_a_key_counts_first():
    """Both are there at once if they happen while the screen is drawn. One more click each time, and then the key."""
    d = desk()
    seen = d.system(go("VOL"), (DIAL, "dial", 1), (DIAL, "dial", 2), (DIAL, "filter", 1), (EXIT, "volume", 5), (NEXT, "dial", 1), (PREV, "filter", 1),
                    (SAVE, "dial", 1))
    assert [choices(p)[2:4] for p in (seen[1], seen[3])] == [("Freq 10 kHz",) * 2, ("Filter Mode",) * 2]
    assert page(seen[2]).lines[1] == ("VOL", "RIT") and page(seen[4]).lines[2] == ("MW", "Filter Mode")                  # EXIT
    assert [(page(p).tab, page(p).at) for p in seen[5:]] == [("Radio", 0), ("User", 0)]
    assert d.h.read(STORED, 3) == b"\x08\x03\x00" and d.h.word(0x20007FEC) == 6


def test_the_samples():
    """The page shows what the colours look like on its line, and only there."""
    plain, scope, fire, decoder, white, back = desk().system(go("Backlight"), knob(2), dial(3), knob(1), dial(2), knob(-3), EXIT)
    assert not plain[96:112].any() and (plain == back)[96:112].all()
    for p in (scope, fire, decoder, white):
        assert p[98:110].any() and not p[96:98].any() and not p[110:112].any() and not p[98:110, :16].any() and not p[98:110, 144:].any()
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
    p = page(d.system(go("Version"), dial(3), EXIT)[1])
    assert p.lines[p.at] == ("Version", shown) and not asked


@pytest.mark.parametrize("press", [DIAL, FILTER, VOL])
@pytest.mark.parametrize("back", [EXIT, FUNC_KEY, SAVE, DIAL])
def test_a_press_opens_the_version_page(press, back):
    d = desk()
    d.h.write(0x200080E4, b"\1"), d.h.write(0x20008108, b"from the main unit\0")               # already asked for
    here, version, again = d.system(go("Version"), press, back, EXIT)
    assert (here == again).all() and page(here).at == 6
    n = number(VERSION)
    assert text(version, 0, 0, 8)[0] == "Version:" and text(version, 86, 112, 4)[0] == "BACK" and not version[112:, :86].any()
    assert (version[24:96] == printed(d.h, {40: "BASE:" + n, 48: "from the main unit", 64: "APP :" + n, 72: "from V1.81, Aug 22 2025"})).all()
    assert text(version, 0, 100, 3, SMALL)[0] == "CHN"
    assert d.h.read(0x200080E4, 1) == b"\0"                      # so it asks again next time


# ---- the lists ----

@pytest.mark.parametrize("name", DEFINES)
def test_the_list_of_a_user_define(name):
    """FUNC, then hold: all choices are there, the one so far in green."""
    key, title, names = DEFINES[name]
    d, every = desk(), sum(names, [])
    before, pictures = stored(d), None
    start = {"MW": 1, "PRE": 6, "CMP": 9, "NB": 7}.get(name, 0)
    pictures = d.menu(key, *[dial(1)] * len(every), dial(-2), EXIT, func=name != "KNOB")
    lists = [choices(p) for p in pictures]
    assert [l.at for l in lists] == [every[(start + i + 1) % len(every)] for i in range(len(every))] + [every[start - 2]]
    for l in lists:
        left = 1 if l.at in sum(names[2:], []) else l.names[0] == names[1]                     # it goes back only when it has to
        assert l[:3] == (title, names[left:left + 2], every[start] if every[start] in sum(names[left:left + 2], []) else None)
        assert l.keys == "- SAVE EXIT -" and l.bar == (None if len(names) == 2 else (left * 160 // 3, (left + 2) * 160 // 3))
    assert stored(d) == before
    for last in (SAVE, DIAL, FILTER, VOL):
        d.menu(key, dial(1), last, func=name != "KNOB")
        start = (start + 1) % len(every)
        p = page(d.system(go(name), EXIT)[0])
        d.system(NEXT, EXIT)
        assert p.lines[p.at] == (name, every[start])
        assert choices(d.menu(key, dial(0), EXIT, func=name != "KNOB")[0])[2:4] == (every[start], every[start])


@pytest.mark.parametrize("name", [n for tab, n in LINES if tab in ("Mic", "User") and n != "Clean TX" or n in ("Filter Mode", "Battery", "Scope", "Decoder", "Power On",
                                                                                                                       "Power Off", "ON/OFF Beep", "Fast Dial", "Digital NR")])
def test_a_press_lists_what_the_dial_goes_through(name):
    d = desk()
    count = {"Battery": 4, "Scope": 10, "Decoder": 8, "Up Down": 3, "F1": 5, "F2": 5, "KNOB": 16, "VOL": 16, "Filter Mode": 3, "Power On": 4,
             "Power Off": 3, "ON/OFF Beep": 3, "Fast Dial": 4, "License": 5, "Digital NR": 4}.get(name, 13)
    pages = [page(p) for p in d.system(go(name), *[dial(1)] * count, EXIT)]
    values = [p.lines[p.at][1] for p in pages]
    d.system(go(LINES[-1][1]), knob(1), EXIT)
    d = desk()
    before = stored(d)
    seen = d.system(go(name), DIAL, *[dial(1)] * count, dial(1), EXIT, DIAL, dial(1), SAVE, DIAL, dial(1), FILTER, SAVE)
    lists = [choices(p) for p in seen[1:count + 3]]
    assert [l.at for l in lists] == values + [values[1]] and all(l.was in (values[0], None) and l.keys == "- OK BACK -" for l in lists)
    assert set(sum((sum(l.names, []) for l in lists), [])) == set(values) and lists[0].was == values[0]
    assert count > 14 or all(l.names == lists[0].names and l.was == values[0] for l in lists)
    assert lists[0].title == DEFINES.get(name, (0, name))[1]
    back, _, _, one, _, _, two = seen[count + 3:]
    assert (back == seen[0]).all()                               # BACK: nothing has changed
    assert [page(p).lines[page(p).at] for p in (one, two)] == [(name, values[1]), (name, values[2 % count])]
    direct, _ = flash_after(name, dial(2))
    assert changed(before, stored(d)) == direct


@pytest.mark.parametrize("which", ["volume", "filter", "dial"])
def test_any_knob_moves_in_a_list(which):
    d = desk()
    volume = d.h.word(SETTINGS + 0x30)
    lists = [choices(p) for p in d.menu(VOL, *[(which, 1)] * 3, (which, 7), (which, -4), (which, -20), EXIT)]
    assert [l.at for l in lists] == ["Freq 10 kHz", "Freq 1 kHz", "RIT", "PO Level", "Filter Center", "Freq 1 kHz"]
    d.passes(5)
    assert d.h.word(SETTINGS + 0x30) == volume                   # none of the clicks is left over for the volume


def test_the_sample_in_a_list_follows_and_comes_back():
    seen = desk().system(go("Scope"), DIAL, dial(3), EXIT, EXIT)
    page_, first, fire, again = seen
    assert (page_[98:110] == first[90:102]).all() and (first != fire)[90:102].any() and (again == page_).all()
    assert not first[102:112].any() and not first[85:90].any()
    seen = desk().system(go("Decoder"), DIAL, dial(3), EXIT, EXIT)
    assert [text(p, 16, 80, 8, SMALL)[0] for p in seen[1:3]] == ["CQ CQ DE"] * 2
    assert text(seen[1], 16, 80, 8, SMALL)[1] == {0x07E0} and text(seen[2], 16, 80, 8, SMALL)[1] == {0x07FF}


# ---- lists that are longer than the screen ----

def long_list(count, at=0):
    """A radio with so many choices for User define 2, named 0 to count - 1."""
    d, state = desk(), [at]
    h, setting = d.h, d.h.syms["knob_settings"] + 24
    _, _, now, choose, name, _ = struct.unpack("<6I", h.read(setting, 24))
    h.write(setting + 4, struct.pack("<I", count - 1))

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
        seen = [choices(p) for p in d.menu(VOL, *[knob(click)] * min(count + 2, 40), EXIT)]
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
    first, far, _ = (choices(p) for p in d.menu(VOL, knob(0), knob(-at), knob(at), EXIT))
    assert first.at == first.was == f"Choice {at}" and first.at in sum(first.names, []) and far.at == "Choice 0" and state == [at]
    d.menu(VOL, knob(3), SAVE)
    assert state == [(at + 3) % count]


def test_only_a_long_list_has_a_scroll_bar():
    assert [choices(long_list(n)[0].menu(VOL, knob(0), EXIT)[0]).bar for n in (13, 14, 15)] == [None, None, (0, 106)]


# ---- a radio that never saved anything, and damaged settings ----

@pytest.mark.parametrize("junk", [b"\xff", b"\x00", b"\x7f", b"\xee"])
def test_nonsense_shows_as_something_that_can_be_chosen(junk):
    d = desk()
    d.h.write(FLASH, junk * 4 * WORDS), d.h.write(OURS, junk * 3)
    pages = [page(p) for p in d.system(knob(0), NEXT, NEXT, NEXT, NEXT, EXIT)]
    assert [p.tab for p in pages] == list(NAMES)
    for key in (VOL, MW, AB, PRE, CMP, NB):
        assert choices(d.menu(key, knob(0), EXIT)[0]).was in sum(FUNCTIONS + SWITCHES, [])
