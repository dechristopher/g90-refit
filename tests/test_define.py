"""What the filter knob ("User define") and the volume knob ("User define 2") can set."""
import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_SP, UC_HOOK_CODE, Head
from screen import choices
from test_keyer import HEAD
from test_volume import EXIT, HALF, SAVE, VOL, WHITE, WITHOUT, Knob, changes, choose
from test_xit import DIAL, FUNC_KEY, Desk

FILTER, OURS, STOCK_CHOICE, OUR_CHOICE = 0x102, 0x20005848, 0x20007FEC, 0x20007FD8
SPAN, F10K, F1K, RIT, XIT, WIDTH, CENTRE, TONE, VOLUME, LOW, HIGH = 4, *range(6, 16)
NEW, COUNT = range(6, 16), 16
ORDER = 0, 6, 7, 8, 9, 10, 11, 14, 15, 1, 2, 5, 4, 3, 12, 13                 # in the menus


def power_on(h):
    """Stock's own start-up routine, up to where it has read the settings from flash, checked them and used them."""
    h.returns(0, 0x0801315C, 0x08006F68, 0x080072D0, 0x08013130)               # hardware
    h.write(0x20007FD8, bytes(39 * 4))
    done = h.u.hook_add(UC_HOOK_CODE, lambda uc, *_: uc.emu_stop(), begin=0x0800A518, end=0x0800A518)
    h.u.reg_write(UC_ARM_REG_SP, h.stack)
    h.u.emu_start(0x0800A494 | 1, 0)
    h.u.hook_del(done)


def words(on_filter, on_volume):
    """What is saved for the two knobs: stock's word, and the first of ours. The volume knob has half a byte, in which 15 is a new radio.
    Its last two functions are both 14 there, and bit 4 of stock's word tells them apart."""
    return (on_filter | 16, 14) if on_volume == HIGH else (on_filter, on_volume)


class Two(Knob):
    """A radio with one function on each knob, in simple filter mode. The filter knob has not been pressed, so it sets its own."""

    def __init__(self, on_filter=0, on_volume=0, simple=1, **kw):
        super().__init__(**kw)
        self.h.write(OURS, bytes([simple])), self.h.call("mode_chosen", 0), self.h.call(0x0800BCC0)         # as its menu does
        self.save(on_filter, on_volume), self.h.write(0x200071A8, b"\0")
        self.passes()

    def save(self, on_filter, on_volume):
        for where, word in zip((STOCK_CHOICE, OUR_CHOICE), words(on_filter, on_volume)):
            self.h.write(where, word)

    @property
    def saved(self):
        return self.h.word(STOCK_CHOICE), self.h.word(OUR_CHOICE)

    def filter(self, steps):
        self.h.turn("filter", steps), self.passes(2)

    def wait(self, ms):
        for _ in range(ms):
            self.h.call(0x0800BFC4)
        self.passes(2)

    @property
    def settings(self):
        return self.h.read(SETTINGS, 0x60)

    @property
    def filters(self):
        return [self.h.read(self.h.word(0x20000014 + 4 * i), 28) for i in range(5)]

    @property
    def cw(self):                                                # tone, volume
        word = self.h.word(SETTINGS + 0x50)
        return word >> 4 & 0xFFF, word & 15

    @property
    def passband(self):                                          # width, centre of the filter that is in use, in CW
        low, high, *_ = np.frombuffer(self.h.read(self.h.word(0x20000014 + 4 * 2) + 12, 16), "<i4")
        return high - low, (high + low - (high - low) % 100) // 2                # an odd number of 50 Hz steps sits 25 Hz high


def knob(d, which, steps):
    if which == "filter":
        d.filter(steps)
    else:
        d.volume(steps)


def ready(which, n, **kw):
    d = Two(**{"on_" + which: n}, **kw)
    if which == "volume":
        d.hold(VOL)
    return d


BOTH = pytest.mark.parametrize("which", ["filter", "volume"])


@pytest.mark.parametrize("n", range(6))
def test_the_first_six_are_still_stocks(n):
    stock, ours = Desk(*WITHOUT), Two(n, simple=0)
    stock.h.write(STOCK_CHOICE, n), stock.h.write(0x200071A8, b"\0")
    before, seen = stock.h.read(SETTINGS, 0x60), []
    for steps in (3, -1, 1, 200, -300):
        stock.h.turn("filter", steps), stock.passes(2), ours.filter(steps)
        assert changes(ours, before) == changes(stock, before)
        assert ours.h.word(0x200071B0) == stock.h.word(0x200071B0)               # and so does what the dial sets now
        seen.append(changes(ours, before))
    assert seen[0] and seen[3] not in (seen[0], {})


@BOTH
@pytest.mark.parametrize("n,hz", [(0, 100_000), (F10K, 10_000), (F1K, 1000)])
def test_frequency_steps(which, n, hz):
    d = ready(which, n, freq=14_025_370)
    knob(d, which, 3), knob(d, which, -5)
    assert d.freq == 14_025_370 - 2 * hz
    knob(d, which, -400), knob(d, which, 1)
    assert d.freq == max(14_025_370 - 402 * hz, 500_000) + hz
    d.h.write(SETTINGS + 0x24, d.h.word(SETTINGS + 0x24) | 0x40)                 # a memory is selected
    before = d.h.read(SETTINGS, 0x60)
    knob(d, which, 2)
    assert d.h.read(SETTINGS, 0x60) == before


def test_the_transmitter_follows_a_frequency_step_out_of_the_band():
    d = ready("filter", F10K, freq=14_345_000)
    assert d.may_transmit
    d.filter(1)
    assert not d.may_transmit
    d.filter(-1)
    assert d.may_transmit


@BOTH
@pytest.mark.parametrize("n", [RIT, XIT])
def test_offsets_go_by_tens(which, n):
    d = ready(which, n)
    seen = lambda: (d.rit, d.xit) if n == RIT else (d.xit, d.rit)
    dial = lambda hz: (d.press(DIAL) if d.h.word(0x200071B0) else None, n == XIT and d.press(FUNC_KEY), d.hold(DIAL), d.turn(hz), d.press(DIAL))
    start = d.freq
    knob(d, which, 3)
    assert seen() == (30, 0)
    knob(d, which, -7)
    assert seen() == (-40, 0)
    for steps, want in ((200, 500), (1, 500), (-200, -500), (50, 0)):
        knob(d, which, steps)
        assert seen() == (want, 0)
    for hz, steps, want in ((43, 1, 50), (43, -1, 40), (43, -5, 0), (-43, 1, -40), (-43, -1, -50), (-43, 5, 0), (7, -1, 0), (-7, 1, 0)):
        dial(hz - seen()[0])
        assert seen() == (hz, 0)
        if which == "volume":
            d.hold(VOL)
            assert seen() == (hz, 0)
        knob(d, which, steps)
        assert seen() == (want, 0)
    assert d.freq == start


def test_xit_from_a_knob_counts_for_the_edge_of_the_band():
    d = ready("volume", XIT, freq=14_349_900)
    assert d.may_transmit
    d.volume(20)
    assert not d.may_transmit
    d.volume(-20)
    assert d.may_transmit


@BOTH
def test_cw_tone_and_volume(which):
    d = ready(which, TONE)
    others = d.h.word(SETTINGS + 0x50) >> 16
    tone, volume = d.cw
    knob(d, which, 2), knob(d, which, -5)
    assert d.cw == (tone - 30, volume)
    knob(d, which, -200)
    assert d.cw == (300, volume)
    knob(d, which, 200)
    assert d.cw == (1100, volume)
    d = ready(which, VOLUME)
    knob(d, which, -30)
    assert d.cw == (tone, 0)
    knob(d, which, 4)
    assert d.cw == (tone, 4)
    knob(d, which, 30)
    assert d.cw == (tone, 15) and d.h.word(SETTINGS + 0x50) >> 16 == others


@BOTH
def test_filter_width_and_centre_are_those_of_simple_mode(which):
    """The same steps as with the filter knob pressed, once or twice, for the same function."""
    for n in (WIDTH, CENTRE):
        d, pressed = ready(which, n), Two()
        pressed.press(FILTER)
        if n == CENTRE:
            pressed.press(FILTER)
        assert d.passband == pressed.passband
        for steps in (1, 3, -2, *[5] * 12, *[-5] * 30, 4):
            knob(d, which, steps), pressed.filter(steps)
            assert d.passband == pressed.passband
        assert d.passband != Two().passband


@BOTH
@pytest.mark.parametrize("mode,cls", [(2, 0), (3, 1), (4, 2)])
def test_low_and_high_are_those_of_edges_mode(which, mode, cls):
    """The same steps as with the filter knob pressed, once or twice, in that mode. As functions they work in Simple, too, like width and
    centre in Edges."""
    for n in (LOW, HIGH):
        both = [ready(which, n, mode=mode, simple=simple) for simple in (1, 2)]
        pressed = Two(mode=mode, simple=2)
        pressed.press(FILTER)
        if n == HIGH:
            pressed.press(FILTER)
        for steps in (1, 3, -2, *[5] * 12, *[-5] * 30, 4):
            pressed.filter(steps)
            for d in both:
                knob(d, which, steps)
                assert d.filters[cls][12:] == pressed.filters[cls][12:]
        for simple, d in zip((1, 2), both):
            assert (d.filter_icon == pressed.filter_icon).all()          # and the same label
            assert d.h.read(OURS, 1)[0] == simple and d.filters[cls][:12] == Two(mode=mode).filters[cls][:12]      # nothing else has changed
    for n in (WIDTH, CENTRE):
        a, b = (ready(which, n, mode=mode, simple=simple) for simple in (1, 2))
        for steps in (1, 3, -2, 5):
            knob(a, which, steps), knob(b, which, steps)
        assert a.filters == b.filters and (a.filter_icon == b.filter_icon).all()


@pytest.mark.parametrize("on_filter", [0, F1K, SPAN, LOW, HIGH])
@pytest.mark.parametrize("on_volume", [LOW, HIGH])
def test_the_filter_knob_does_not_mind_what_the_volume_knob_has(on_filter, on_volume):
    d, alone = Two(on_filter, on_volume), Two(on_filter, 3)
    before = d.settings, d.filters
    for steps in (2, -1):
        d.filter(steps), alone.filter(steps)
    assert (d.settings, d.filters) == (alone.settings, alone.filters) != before
    d.hold(VOL), d.volume(-1)
    assert d.filters != alone.filters


def test_width_on_one_knob_and_centre_on_the_other():
    d = Two(CENTRE, WIDTH)
    width, centre = d.passband
    d.hold(VOL)
    lit = d.bar
    for _ in range(3):
        d.filter(1), d.volume(1)
    w, c = d.passband
    assert w > width and c == centre + 150
    d.wait(20000), d.filter(-3), d.wait(5000)                    # the filter knob does not cut the volume knob's 30 s short
    assert d.bar == lit and lit[1] == HALF
    d.volume(-1)
    assert d.passband[0] < w and d.passband[1] == centre
    d.press(VOL)
    assert d.bar == (lit[0], WHITE)


def test_the_filter_knob_itself_still_does_both():
    d = Two(RIT)
    _, centre = d.passband
    d.press(FILTER), d.press(FILTER), d.filter(2)
    assert d.passband[1] == centre + 100 and d.rit == 0


def test_the_volume_knob_does_not_change_what_the_filter_knob_is_setting():
    d = Two(0, LOW, simple=2)
    d.press(FILTER), d.press(FILTER)                             # the filter knob sets the high end
    d.hold(VOL)
    width, centre = d.passband
    for n in range(1, 4):
        d.volume(-1)
        assert d.passband[0] == width + 50
        d.filter(1)
        assert d.passband[0] == width + 100
        width = d.passband[0]
    d = Two(0, WIDTH)
    d.press(FILTER), d.press(FILTER)                             # the filter knob sets the centre
    d.hold(VOL)
    width, centre = d.passband
    for n in range(1, 4):
        d.volume(1), d.filter(1)
        assert d.passband[0] > width and d.passband[1] == centre + 50 * n
        width = d.passband[0]


@BOTH
@pytest.mark.parametrize("mode", [6, 7])
def test_am_and_fm_have_a_width_but_no_centre(which, mode):
    for n in (CENTRE, LOW):
        d = ready(which, n, mode=mode)
        before = d.h.read(0x20000000, 0x40), d.filters
        knob(d, which, 3), knob(d, which, -1)
        assert (d.h.read(0x20000000, 0x40), d.filters) == before
    narrow = []
    for n in (WIDTH, HIGH):                                      # the high end is half of the width
        d = ready(which, n, mode=mode)
        start = d.filters
        knob(d, which, -3)
        assert d.filters != start
        narrow.append((d.filters, d.filter_icon.tobytes()))
    assert narrow[0] == narrow[1]


@BOTH
@pytest.mark.parametrize("n", [WIDTH, CENTRE, LOW, HIGH])
def test_stock_filters_are_left_alone(which, n):
    d = ready(which, n, simple=0)
    before = d.h.read(SETTINGS, 0x60), [d.h.read(d.h.word(0x20000014 + 4 * i), 28) for i in range(5)]
    knob(d, which, 3)
    assert (d.h.read(SETTINGS, 0x60), [d.h.read(d.h.word(0x20000014 + 4 * i), 28) for i in range(5)]) == before


@BOTH
@pytest.mark.parametrize("n", [SPAN, *NEW])
def test_the_dial_goes_on_tuning(which, n):
    d = ready(which, n)
    knob(d, which, 2)
    others = d.h.read(SETTINGS + 0x10, 0x50)
    start = d.freq
    d.turn(1)
    assert d.freq != start and d.h.read(SETTINGS + 0x10, 0x50) == others and d.h.word(0x200071B0) == 0


@pytest.mark.parametrize("n,open_it,step", [(RIT, lambda d: d.hold(DIAL), 1), (XIT, lambda d: (d.press(FUNC_KEY), d.hold(DIAL)), 1),
                                            (TONE, lambda d: (d.h.call(0x0800B614, 0), d.h.call(0x0800B614, 0)), 10)])
def test_what_the_dial_sets_already_it_goes_on_setting(n, open_it, step):
    d = Two(n)
    value = lambda: {RIT: d.rit, XIT: d.xit, TONE: d.cw[0]}[n]
    open_it(d)
    start, freq = value(), d.freq
    d.filter(2), d.turn(3)
    assert value() == start + 20 + 3 * step and d.freq == freq
    d.wait(29000)
    d.turn(1)
    assert value() == start + 20 + 4 * step and d.freq == freq
    d.wait(30100), d.turn(1)
    assert value() == start + 20 + 4 * step and d.freq != freq


def test_something_else_on_the_dial_is_over():
    d = Two(RIT)
    d.h.call(0x0800B518, 0)                                      # power
    d.filter(1)
    before, freq = d.h.read(SETTINGS + 0x10, 0x50), d.freq
    d.turn(2)
    assert d.h.read(SETTINGS + 0x10, 0x50) == before and d.freq != freq


@pytest.mark.parametrize("n", [SPAN, RIT, XIT, WIDTH, CENTRE, LOW, HIGH, TONE, VOLUME])
def test_the_popup_of_the_filter_knob_is_gone_after_three_seconds(n):
    d = Two(n)
    d.filter(1), d.wait(1000), d.filter(1), d.filter(-1)
    shown = d.filter_icon
    d.wait(2900)
    assert (d.filter_icon == shown).all()
    d.wait(200)
    icon = d.filter_icon
    d.h.call(0x0800BCC0)                                         # draw the main screen again
    assert (icon == d.filter_icon).all() and not (icon == shown).all()


@pytest.mark.parametrize("n", [SPAN, RIT, XIT, WIDTH, CENTRE, LOW, HIGH, TONE, VOLUME])
def test_tuning_does_not_keep_the_popup_of_the_filter_knob(n):
    d = Two(n)
    icon = d.filter_icon
    d.filter(1), d.wait(1000)
    shown = d.filter_icon
    start = d.freq
    d.turn(3), d.wait(1000), d.turn(3)
    assert (d.filter_icon == shown).all() and not (shown == icon).all() and d.freq != start
    d.wait(1100)
    now = d.filter_icon
    d.h.call(0x0800BCC0)
    assert (now == d.filter_icon).all() and not (now == shown).all()


def test_tuning_still_keeps_the_volume_knob_on_its_function():
    d = Two(0, RIT)
    d.hold(VOL)
    for _ in range(4):
        d.wait(20_000), d.turn(1)
    assert d.bar[1] == HALF
    d.wait(30_100)
    assert d.bar[1] == WHITE


def test_frequency_steps_have_no_popup_on_the_filter_knob():
    for n in (0, F10K, F1K):
        d = Two(n)
        icon = d.filter_icon
        d.filter(1)
        assert (d.filter_icon == icon).all()


@pytest.mark.parametrize("n", [SPAN, *NEW])
def test_the_volume_knob_shows_it_for_thirty(n):
    d = Two(0, n)
    lit, icon = d.bar[0], d.filter_icon
    before = d.h.read(SETTINGS, 0x60)
    d.hold(VOL)
    assert d.h.read(SETTINGS, 0x60) == before and d.bar == (lit, HALF) and not (d.filter_icon == icon).all()
    d.wait(29000)
    assert d.bar == (lit, HALF)
    d.wait(1100)
    assert d.bar == (lit, WHITE) and (d.filter_icon == icon).all()


@pytest.mark.parametrize("other", [3, 14, 15])
@pytest.mark.parametrize("key", [FILTER, VOL])
def test_both_menus_offer_all_and_keep_the_choice(key, other):
    """Whatever the other knob has, which has to stay."""
    names = [h.text(h.word(h.syms["functions"] + 12 * n)) for h in [Head(*HEAD)] for n in range(COUNT)]
    both = lambda n: (n, other) if key == FILTER else (other, n)
    for n in range(COUNT):
        at = ORDER.index(n)
        d = Two(*both(3))
        d.h.call(0x0800FD6C)
        seen = choices(choose(d, at - ORDER.index(3), SAVE, key))
        shown = ORDER[:14] if at < 14 else ORDER[7:]             # two of the three columns
        assert (seen.was, seen.at) == (names[3], names[n]) and sum(seen.names, []) == [names[i] for i in shown]
        assert d.saved == words(*both(n))
        power_on(d.h)
        assert d.saved == words(*both(n))
        d = Two(*both(n))
        d.h.call(0x0800FD6C)
        seen = choices(choose(d, 1, EXIT, key))
        assert (seen.was, seen.at) == (names[n] if at < 15 else None, names[ORDER[(at + 1) % COUNT]]) and d.saved == words(*both(n))
        assert choices(choose(d, 0, EXIT, key)).was == names[n]


@pytest.mark.parametrize("choice", [32, 0xEE, 0x7FFFFFF0, -1])
def test_nonsense_is_not_run(choice):
    d = Two(choice, -1)
    before = d.h.read(SETTINGS, 0x60)
    d.filter(2)
    assert d.h.read(SETTINGS, 0x60) == before
    start = d.freq
    d.hold(VOL), d.volume(1)
    assert d.freq == start + 100_000                             # the volume knob falls back to the first one


@pytest.mark.parametrize("n", NEW)
def test_stock_firmware_ignores_a_choice_it_does_not_know(n):
    d = Desk("head")
    d.h.write(STOCK_CHOICE, n), d.h.write(0x200071A8, b"\0")
    before = d.h.read(SETTINGS, 0x60)
    d.h.turn("filter", 3), d.passes(2)
    assert d.h.read(SETTINGS, 0x60) == before


def test_a_radio_that_never_saved_it_starts_with_100_khz():
    """All ones, or 0 from an older version: neither is Filter High, for which there was no number left in half a byte."""
    for word in (0xFFFFFFFF, 0xFFFFFFF0, 15):
        for knob_word in (0, 16, 31):
            d = Two()
            d.h.write(OUR_CHOICE, word), d.h.write(STOCK_CHOICE, knob_word), d.hold(VOL)
            start = d.freq
            d.volume(1)
            assert d.freq == start + 100_000


@pytest.mark.parametrize("key", [FILTER, VOL])
def test_the_menus_have_the_frequency_steps_together(key):
    """One click at a time, all the way round, both ways. The saved numbers are the old ones."""
    for i, n in enumerate(ORDER):
        for click in (1, -1):
            d = Two(*((n, 5) if key == FILTER else (5, n)))
            choose(d, click, SAVE, key)
            now = ORDER[(i + click) % COUNT]
            assert d.saved == words(*((now, 5) if key == FILTER else (5, now)))


def test_frequency_steps_are_named_in_khz():
    h = Head(*HEAD)
    table = h.syms["functions"]
    names = {n: h.text(h.word(table + 12 * n)) for n in ORDER}
    steps = {n: h.text(h.word(table + 12 * n + 8)) for n in ORDER if h.word(table + 12 * n + 8)}
    assert steps == {0: "100 kHz", F10K: "10 kHz", F1K: "1 kHz"}
    assert all(names[n] == "Freq " + step for n, step in steps.items())


@pytest.mark.parametrize("saved,want", [(0, 0), (5, 5), (13, 13), (15, 15), (31, 31), (32, 0), (99, 0), (-1, 0)])
def test_start_up_keeps_what_the_filter_knob_can_do(saved, want):
    d = Two(saved, 7)
    d.h.call(0x0800FD6C), power_on(d.h)
    assert d.h.word(STOCK_CHOICE) == want and d.h.word(OUR_CHOICE) == 7
