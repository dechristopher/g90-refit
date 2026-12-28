"""User define 3 to 7: what holding the MW, A/B, PRE, CMP and NB buttons does."""
import numpy as np
import pytest
from emu import ROOT, SETTINGS, UC_HOOK_CODE, Head, build, g90fw
from screen import choices
from test_define import FILTER, OUR_CHOICE, STOCK_CHOICE, Two, power_on
from test_keyer import HEAD
from test_volume import BACK, HALF, OK, VOL, choose
from test_xit import DIAL, FUNC_KEY, Desk as Plain

BUTTONS = MW, AB, PRE, CMP, NB_KEY = 0x44, 0x42, 0x14, 0x12, 0x11            # user define 3, 4, ...
KEYS, TWO = pytest.mark.parametrize("key", BUTTONS), pytest.mark.parametrize("key", [AB, CMP])
BREAK_IN, FILTER_MODE, NB, SIDEBAND, KEY_TYPE, OFFSETS, SPAN, NOTCH, NOTCH_SWITCH, PEAK, AUTO_TUNE = range(1, 12)
ALL = *range(1, 8), *range(9, 12)                                         # that show something for 3 s; test_notch.py has the other one
FLAGS, TYPE, MODE, SIMPLE = SETTINGS + 0x24, SETTINGS + 0x3D, SETTINGS + 9, SETTINGS + 0x5C
ZOOM, LAST_ZOOM = SETTINGS + 0x58, SETTINGS + 0x5F
MODES = "LSB L-D USB U-D CW CWR NFM AM".split()


class Desk(Two):
    """A radio with something on each button; counts what the buttons do in stock."""

    def __init__(self, on_mw=0, on_ab=0, on_pre=0, on_cmp=0, on_nb=0, **kw):
        super().__init__(3, 3, **kw)
        self.h.write(OUR_CHOICE, bytes([3 | on_pre << 4, on_mw | on_cmp << 4, on_ab | on_nb << 4]))
        self.stock, self.popups = [], []
        for name, at in (("MW", 0x0800CEF4), ("FUNC MW", 0x0800CC98)):     # they wait for keys
            self.h.stub(at, at, lambda *_, name=name: self.stock.append(name) or 0)
        for name, at in (("A/B", 0x0800A9F8), ("FUNC A/B", 0x0800AA34), ("PRE", 0x0800A804), ("CMP", 0x0800A89C), ("FUNC CMP", 0x0800B0D0),
                         ("NB", 0x0800B73C), ("FUNC NB", 0x0800B090)):
            self.h.u.hook_add(UC_HOOK_CODE, lambda *_, name=name: self.stock.append(name), begin=at, end=at)

    @property
    def screen(self):
        self.h.spectrum(np.full(160, 3))
        return self.h.lcd.copy()

    def popup(self, title, text):
        """What the popup's place looks like with this in it."""
        now = self.h.read(0x20000000, 0xC000), self.h.lcd.copy()
        self.h.write(0x2000B000, title.encode() + b"\0"), self.h.write(0x2000B010, text.encode() + b"\0")
        self.h.call(0x08009A54, 0x20000224, 0x2000B000, 0x2000B010)
        want = self.filter_icon
        self.h.write(0x20000000, now[0])
        self.h.lcd[:] = now[1]
        return want


def on(key, n, **kw):
    return Desk(*[n if k == key else 0 for k in BUTTONS], **kw)


def on_buttons(h):
    """What is saved for the five of them, and for user define 2."""
    a, b, c = h.read(OUR_CHOICE, 3)
    return [b & 15, c & 15, a >> 4, b >> 4, c >> 4], a & 15


def changed(d, before):
    return {i: d.settings[i] for i in range(0x60) if d.settings[i] != before[i]}


@KEYS
def test_each_one_changes_its_own_setting_and_says_so(key):
    steps = {BREAK_IN: [("Break-In", "OFF", {0x26: 2}), ("Break-In", "ON", {})], NB: [("NB", "ON", {0x24: 0x10}), ("NB", "OFF", {})],
             FILTER_MODE: [("FILTER", "Edges", {0x5C: 2}), ("FILTER", "Stock", {0x5C: 0}), ("FILTER", "Simple", {})],
             SIDEBAND: [("MODE", "CWR", {9: 5}), ("MODE", "CW", {})],
             KEY_TYPE: [("KEY", "AUTO-L", {0x3D: 1}), ("KEY", "AUTO-R", {0x3D: 2}), ("KEY", "MAN", {})]}
    for n, states in steps.items():
        d = on(key, n)
        d.h.write(TYPE, bytes([d.h.read(TYPE, 1)[0] & ~3]))
        d.passes(2)
        before = d.settings
        for title, text, want in states * 2:
            d.hold(key)
            assert {i: v & 3 if i == 0x3D else v for i, v in changed(d, before).items()} == want
            assert (d.filter_icon == d.popup(title, text)).all()
        assert d.stock == []                                               # letting go did not write a memory or swap the VFOs


def test_the_same_as_stock_does_it():
    """Break-in, the key type and the noise blanker against stock's own functions for them, picture included."""
    for n, page in ((BREAK_IN, 3), (KEY_TYPE, 1), (NB, None)):
        for turns in range(1, 5):
            ours, stock = Desk(n), Desk()
            for d in (ours, stock):
                d.h.write(TYPE, b"\x64")                                   # MODE-B and a dash ratio, in the same byte as the key type
            for _ in range(turns):
                ours.hold(MW)
                stock.h.call(0x0800AA88, 1) if page is None else (stock.h.write(0x20006D1D, bytes([page])), stock.h.call(0x0800BA6C, 1))
                stock.passes(2)
            assert ours.settings == stock.settings
            for d in (ours, stock):
                d.wait(30100)
            assert (ours.screen == stock.screen).all()


def test_the_windows_of_the_key_button_have_the_new_names():
    """KEY four and five times. Everything else is stock's own."""
    d = Desk(BREAK_IN)
    for page, turn, title, text in ((3, 1, "Break-In", "OFF"), (3, 1, "Break-In", "ON"), (4, 1, "BK Delay", "300 ms"), (4, -1, "BK Delay", "200 ms")):
        d.h.write(0x20006D1D, bytes([page])), d.h.call(0x0800BA6C, turn), d.passes(2)
        assert (d.filter_icon == d.popup(title, text)).all()


@pytest.mark.parametrize("mode", range(8))
def test_sideband(mode):
    d = Desk(SIDEBAND, mode=mode)
    other = mode if mode > 5 else mode ^ (1 if mode > 3 else 2)
    by_button = Two(3, 3, mode=mode)
    for want in (other, mode):
        d.hold(MW)
        assert d.h.read(MODE, 1)[0] == want and d.h.read(MODE + 16, 1)[0] == mode           # the other VFO keeps its own
        assert (d.filter_icon == d.popup("MODE", MODES[want])).all()
        while by_button.h.read(MODE, 1)[0] != want:
            by_button.press(0x28)                                          # the MODE button
        d.wait(3100)
        assert d.settings == by_button.settings and d.filters == by_button.filters
        assert (d.filter_icon == by_button.filter_icon).all() and (d.h.lcd[:55] == by_button.h.lcd[:55]).all()       # above the S-meter


def test_sideband_on_the_second_vfo():
    d = Desk(SIDEBAND)
    d.press(AB)
    d.hold(MW)
    assert (d.h.read(MODE, 1)[0], d.h.read(MODE + 16, 1)[0]) == (4, 5) and d.stock == ["A/B"]


def set_offsets(d, rit, xit):
    """On the dial, as the operator does it."""
    if rit != d.rit:
        d.hold(DIAL), d.turn(rit - d.rit), d.press(DIAL)
    if xit != d.xit:
        d.press(FUNC_KEY), d.hold(DIAL), d.turn(xit - d.xit), d.press(DIAL)
    assert (d.rit, d.xit) == (rit, xit) and d.h.word(0x200071B0) == 0


@KEYS
@pytest.mark.parametrize("rit,xit", [(250, 0), (0, -300), (-50, 0), (250, -300), (120, 120), (-500, 500), (1, 0), (0, -1)])
def test_rit_and_xit_off_and_back(key, rit, xit):
    d = on(key, OFFSETS)
    set_offsets(d, rit, xit)
    d.wait(100)
    before, screen = d.settings, d.screen[70:85]
    plain = on(key, OFFSETS).screen[70:85]
    for _ in range(2):
        d.hold(key)
        assert (d.rit, d.xit) == (0, 0) and set(changed(d, before)) <= {0x54, 0x55, 0x56, 0x57}
        assert (d.filter_icon == d.popup("RIT/XIT", "OFF")).all() and (d.screen[70:85] == plain).all()          # no label, one line
        d.hold(key)
        assert d.settings == before
        assert (d.filter_icon == d.popup("RIT/XIT", "ON")).all() and (d.screen[70:85] == screen).all()


def test_only_the_latest_offsets_come_back():
    d = Desk(OFFSETS)
    d.hold(MW)
    assert (d.rit, d.xit) == (0, 0) and (d.filter_icon == d.popup("RIT/XIT", "OFF")).all()       # nothing to bring back
    set_offsets(d, 100, -200)
    d.hold(MW), set_offsets(d, -30, 0), d.hold(MW)
    assert (d.rit, d.xit) == (0, 0)
    d.hold(MW)
    assert (d.rit, d.xit) == (-30, 0)


def test_what_stock_leaves_beside_a_rit_of_0_is_not_an_offset():
    d = Desk(OFFSETS)
    d.h.write(SETTINGS + 0x54, 0xFFFF0000)
    for _ in range(3):
        d.hold(MW)
        assert (d.rit, d.xit) == (0, 0) and (d.filter_icon == d.popup("RIT/XIT", "OFF")).all()


def test_the_dial_tunes_after_a_reset_while_it_was_setting_rit():
    d = Desk(OFFSETS)
    d.hold(DIAL), d.turn(70), d.hold(MW)
    start = d.freq
    d.turn(3)
    assert (d.rit, d.xit) == (0, 0) and d.freq != start


def test_the_edge_of_the_band_counts_with_and_without_xit():
    d = Desk(OFFSETS, freq=14_349_900)
    set_offsets(d, 0, 200)
    assert not d.may_transmit
    for want in (True, False, True):
        d.hold(MW)
        assert d.may_transmit == want


@TWO
def test_span_wide_and_back(key):
    d = on(key, SPAN)
    d.h.write(ZOOM, 51)                                                    # 4 kHz
    d.passes(2)
    before = d.settings
    for _ in range(2):
        d.hold(key)
        assert changed(d, before) == {0x58: 0, 0x5F: 51} and (d.filter_icon == d.popup("SPAN", "48 kHz")).all()
        d.hold(key)
        assert changed(d, before) == {0x5F: 51} and (d.filter_icon == d.popup("SPAN", "4 kHz")).all()
    d.h.write(ZOOM, 55), d.hold(key), d.hold(key)
    assert d.h.word(ZOOM) == 55


@pytest.mark.parametrize("last", [0, 1, 25, 39, 40, 56, 255])                # 1 to 39: what a version before V1.107 left there
def test_span_goes_to_5_khz_if_it_has_never_been_narrow(last):
    d = Desk(SPAN)
    d.h.write(LAST_ZOOM, bytes([last]))
    d.hold(MW)
    assert d.h.word(ZOOM) == 50 and (d.filter_icon == d.popup("SPAN", "5 kHz")).all()
    d.hold(MW)
    assert d.h.word(ZOOM) == 0 and d.h.read(LAST_ZOOM, 1) == b"\x32"


def test_what_is_left_after_switching_off_while_both_are_off():
    """The span remembers, the offsets do not. Stock's own code saves, clears the memory at reset, and reads the settings."""
    d = Desk(OFFSETS, SPAN)
    d.h.write(ZOOM, 53)
    set_offsets(d, 100, 100)
    d.hold(MW), d.hold(AB)
    ours = d.h.read(SETTINGS + 0x54, 12)
    d.h.call(0x0800FD6C), d.h.call(0x0800FF44)
    d.h.write(SETTINGS, bytes(0x60))
    d.h.run_code(0x08011818, 0x08011842, d.h.stack)
    power_on(d.h)
    assert d.h.read(SETTINGS + 0x54, 12) == ours and d.h.word(0x20008860) == 0
    zoom = d.h.read(LAST_ZOOM, 1)[0]
    assert zoom == 53 and d.h.word(ZOOM) == 0


def test_our_byte_for_the_span_does_not_show_in_the_menus():
    pictures = []
    for last in (0, 55):
        d = Two(3, 3)
        d.h.write(LAST_ZOOM, bytes([last]))
        pictures.append(d.h.system_menu("Filter Mode", "look", ("turn", -1), "look", 0x21))
        assert d.h.read(LAST_ZOOM, 1)[0] == last and d.h.read(SIMPLE, 1)[0] == 0
    assert all((a == b).all() for a, b in zip(*pictures)) and (pictures[0][0] != pictures[0][1]).any()


@pytest.mark.parametrize("simple", [0, 1, 2])
def test_the_filter_mode_is_the_one_of_the_menu(simple):
    d, menu = Desk(0, FILTER_MODE, simple=simple), Two(3, 3, simple=simple)
    for turn in range(6):
        for each in (d, menu):
            each.press(FILTER), each.filter(3 + turn)
        d.hold(AB)
        simple = (simple + 1) % 3
        menu.h.write(SIMPLE, bytes([simple])), menu.h.call("mode_chosen", 0), menu.h.write(0x200071A8, b"\0"), menu.h.call(0x0800BCC0)
        menu.passes(2), d.wait(3100)                                       # as after any popup, the filter knob is not selected any more
        assert d.settings == menu.settings and d.filters == menu.filters and (d.filter_icon == menu.filter_icon).all()


@pytest.mark.parametrize("stored", [0, 14, 15])
def test_what_the_buttons_start_with(stored):
    """0 is what older versions left there, 15 what a radio has that never saved any."""
    d = Desk(*[stored] * 5)
    before = d.settings
    d.hold(MW)
    assert changed(d, before) == {0x5C: 2}                                 # filter mode
    d.hold(AB)
    assert changed(d, before) == {0x26: 2, 0x5C: 2}                        # break-in
    d.hold(PRE)
    assert changed(d, before) == {0x26: 2, 0x5C: 2, 0x58: 50}              # span wide and back
    d.hold(CMP)
    assert (d.filter_icon == d.popup("PEAK", "80 Hz")).all()
    d.hold(NB_KEY)
    assert d.h.word(0x200071B0) == 14 and (d.filter_icon == d.popup("NOTCH", "OFF")).all()


@KEYS
def test_a_short_press_is_still_stocks(key):
    name = dict(zip(BUTTONS, ("MW", "A/B", "PRE", "CMP", "NB")))[key]
    for n in (*ALL, NOTCH):
        d = on(key, n)
        d.press(key), d.press(FUNC_KEY), d.press(key)
        assert d.stock == [name] + ["FUNC " + name] * (key != PRE)         # stock has nothing for FUNC and PRE


@pytest.mark.parametrize("part", range(4))
def test_every_key_does_once_what_it_does_in_stock(part):
    """All events of stock's table: which functions are called, how often and with which argument."""
    image = Head("head").image
    table = [np.frombuffer(image, "<u4", 3, 0x08020204 - g90fw.BASE + 12 * i).tolist() for i in range(40)]
    for keys, _, _ in table[part::4]:
        seen = []
        for names in ((), HEAD):
            d, calls = Plain(*(names or ("head",))), []
            for at in {handler & ~1 for *_, handler in table}:
                d.h.stub(at, at, lambda r0, *_, at=at: calls.append((at, r0)))
            d.h.write(0x200071A9, bytes([keys >> 31]))
            (d.hold if keys >> 30 & 1 else d.press)(keys & 0xFFF)
            seen.append(sorted(calls))
        assert seen[0] == seen[1] and len(seen[0]) == 1


@TWO
@pytest.mark.parametrize("n", ALL)
def test_the_popup_is_gone_after_three_seconds_and_the_dial_tunes(key, n):
    d = on(key, n)
    d.hold(key)
    shown, before = d.filter_icon, d.settings
    start = d.freq
    d.turn(1)
    assert d.freq != start and d.settings[0x10:] == before[0x10:]
    d.wait(2800)
    assert (d.filter_icon == shown).all()
    d.wait(300)
    icon = d.filter_icon
    d.h.call(0x0800BCC0)                                                   # draw the main screen again
    assert (icon == d.filter_icon).all() and not (icon == shown).all()


@pytest.mark.parametrize("n", ALL)
def test_the_volume_knob_goes_on_with_its_function(n):
    d = Desk(n)
    d.hold(VOL)
    lit = d.bar
    d.hold(MW), d.wait(10_000)
    assert d.bar == lit and lit[1] == HALF
    speed = d.settings[0x3C]
    d.volume(2)
    assert d.settings[0x3C] == speed + 2


def test_rit_on_the_dial_is_over_but_stays_on():
    d = Desk(BREAK_IN)
    d.hold(DIAL), d.turn(40), d.hold(MW)
    start = d.freq
    d.turn(5)
    assert d.rit == 40 and d.freq != start


@KEYS
def test_nothing_happens_while_the_keys_are_locked(key):
    for n in (NOTCH, NOTCH_SWITCH, BREAK_IN, FILTER_MODE, SPAN, PEAK, AUTO_TUNE):
        d = on(key, n)
        d.h.write(FLAGS, d.h.word(FLAGS) | 1)
        d.passes(3)
        before = d.settings
        d.hold(key)
        assert d.settings == before and d.stock == [] and d.h.read(0x20008868, 0x40) == bytes(0x18) + b"\xff" * 0x28


@KEYS
def test_choosing(key):
    """FUNC, then hold. One click at a time, both ways; the other choices stay, and it is all there after power-on."""
    names = ["Break-In", "Filter Mode", "Noise Blanker", "Sideband", "Key Type", "RIT/XIT", "Span Wide", "Notch", "Notch On/Off",
             "Peak Filter", "CW Auto Tune", "Digital NR", "Auto Notch"]
    everything, which = range(1, 14), BUTTONS.index(key)
    for n in everything:
        for click in (1, -1):
            others = [(n + k) % 13 + 1 for k in range(5)]
            others[which] = n
            d = Desk(*others)
            before = d.settings
            choose(d, click, OK, key)
            others[which] = (n - 1 + click) % 13 + 1
            assert on_buttons(d.h) == (others, 3) and d.h.word(STOCK_CHOICE) == 3
            assert d.settings == before and d.stock == [] and d.h.read(0x200071A9, 1) == b"\0"
            power_on(d.h)
            assert on_buttons(d.h) == (others, 3) and d.h.word(STOCK_CHOICE) == 3
        d = on(key, n)
        d.h.call(0x0800FD6C)
        seen = choices(choose(d, 1, BACK, key))
        assert seen.title == f"User define {which + 3}: " + ["MW", "A/B", "PRE", "CMP", "NB"][which]
        assert sum(seen.names, []) == names and (seen.was, seen.at) == (names[n - 1], names[n % 13])


@KEYS
def test_what_is_chosen_is_what_the_button_does(key):
    d = on(key, 0)
    choose(d, NB - {MW: FILTER_MODE, AB: BREAK_IN, PRE: SPAN, CMP: PEAK, NB_KEY: NOTCH}[key], OK, key)
    d.passes(3)
    before = d.settings
    d.hold(key)
    assert changed(d, before) == {0x24: 0x10}                              # to the noise blanker


@KEYS
def test_exit_keeps_the_old_choice(key):
    d = on(key, KEY_TYPE)
    d.h.call(0x0800FD6C)
    choose(d, 2, BACK, key)
    assert on_buttons(d.h)[0][BUTTONS.index(key)] == KEY_TYPE


def test_the_menu_of_the_volume_knob_leaves_the_buttons_alone():
    d = Desk(NB, SPAN, BREAK_IN, NOTCH, NOTCH_SWITCH)
    choose(d, 2, OK)
    power_on(d.h)
    assert on_buttons(d.h) == ([NB, SPAN, BREAK_IN, NOTCH, NOTCH_SWITCH], 13) and d.h.read(OUR_CHOICE + 3, 1) == b"\0"


def test_without_the_button_patch_a_held_button_does_nothing():
    d = Plain(*(name for name in HEAD if name not in ("button-head", "cwview-head", "tuner-head", "scroll-head", "vfo-head", "menu-head")))
    before, picture = d.h.read(SETTINGS, 0x60), d.h.lcd.copy()
    for key in BUTTONS:
        d.hold(key)
    assert d.h.read(SETTINGS, 0x60) == before and (d.h.lcd[22:52, 106:] == picture[22:52, 106:]).all()


def test_the_build_tool_checks_a_function_that_it_replaces():
    dirs = [ROOT / "patches" / name for name in HEAD[:HEAD.index("button-head") + 1]]
    g90fw.apply(build("head")[0], dirs)
    with pytest.raises(SystemExit):
        g90fw.apply(build("head")[0], [*dirs, dirs[-1]])                   # it holds a branch by now
