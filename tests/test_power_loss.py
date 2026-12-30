"""The DC cable is pulled while the radio is on: every setting is still there. On the radio Recenter was not, up to V1.151.

The head notices that its supply fails, erases the page with stock's settings, and writes it again with what is left of the power. How far that gets
nobody has measured. It could also be that nothing happens at all. So the tests have both, and everything in between."""
import random
import struct

import pytest
from emu import SETTINGS, UC_HOOK_CODE, Head
from flash import CALLSIGN_PAGE, ERASED, SETTINGS_PAGE, WORDS_PAGE, Flash
from test_define import power_on
from test_keyer import HEAD
from test_menu import CLOSE, EXIT, FILTER, LINES, NEWER, PIN, SAVED, STORED, desk, dial, go, knob

TICKS, ON_AIR = 0x200055D4, 0x200071C7
IN_PAGE, LOG, SIZE, ENTRIES = SETTINGS_PAGE + 0x400, WORDS_PAGE + 0xA0, 192, 9
STOCKS_PART, FILTERS = 227, 192                                  # words of the page that stock writes before ours; and before the filters


def radio():
    d = desk()
    d.f = Flash(d.h)
    return d


def filters(h):
    return [struct.unpack("<i8x4i", h.read(h.word(0x20000014 + 4 * n), 28)) for n in range(5)]


def settings(h):
    """Everything that can be set in the menu: stock's words, stock's settings, ours, and the filters."""
    stocks = bytearray(h.read(SETTINGS, 0x48) + h.read(SETTINGS + 0x4C, 0x14))
    stocks[0x26] &= ~2                                           # the permission to transmit is no setting: it follows from the frequency
    return h.read(STORED, 156), bytes(stocks), h.read(SAVED, 0x80), h.read(NEWER, 8), filters(h)


def without_power(d, words):
    """The memory after a new start. words: how many the emergency save still writes, None = it does not even begin."""
    pages = d.f.pages
    if words is not None:
        before = d.h.read(0x20000000, 0xC000)
        d.f.power = 1 + words
        d.h.call(0x0800FF44)
        d.f.power = None
        cut, _ = d.f.pages, d.f.put(pages)
        d.h.write(0x20000000, before)
        pages = cut
    return started(pages)


def started(pages, patches=HEAD):
    h = Head(*patches)
    f = Flash(h)
    f.put(pages)
    for at, size in ((SETTINGS, 0x60), (SAVED, 0x80), (NEWER, 8), (STORED, 156)):
        h.write(at, bytes(size))
    for n in range(5):
        h.write(h.word(0x20000014 + 4 * n), bytes(28))
    f.forget()
    power_on(h)
    h.f = f
    return h


def entries(h):
    """[(number, words)] in the log, and None for one that is not whole."""
    out = []
    for i in range(ENTRIES):
        words = struct.unpack("<48I", h.read(LOG + SIZE * i, SIZE))
        total = 0x53415645
        for word in words[:47]:
            total = ((total << 5 | total >> 27) & 0xFFFFFFFF) ^ word
        out.append((words[46], words[:34]) if words[47] == total else None)
    while out and out[-1] is None:
        out.pop()
    return out


# ---- the menu ----

FIXED = "SWR Sweep", "Version", "CW Message", "Voice Message"     # nothing to set
NEVER_SAVED = "Notch", "Peak Filter"                             # by design: whether these are on, see findings.md


@pytest.mark.parametrize("name", [name for _, name in LINES if name not in FIXED + NEVER_SAVED])
def test_every_setting_of_the_menu_survives(name):
    d = radio()
    first = {"Low Batt Power": ("Battery", 1), "Filter Width": ("Filter Mode", 1), "Filter Center": ("Filter Mode", 1),
             "Filter Low": ("Filter Mode", 2), "Filter High": ("Filter Mode", 2)}
    if name in first:                                            # else there is nothing to set
        d.system(go(first[name][0]), knob(first[name][1]), CLOSE)
    before = settings(d.h)
    d.system(go(name), knob(1), CLOSE)
    if settings(d.h) == before:                                  # it was at its end
        d.system(go(name), knob(-1), CLOSE)
    after = settings(d.h)
    assert after != before
    for words in None, STOCKS_PART, FILTERS:
        h = without_power(d, words)
        assert settings(h) == after and not h.f.erased


def test_favorites_and_recenter_together():
    """As the owner has seen it. With any number of words from the end of stock's part on."""
    d = radio()
    d.system(go("VFO Scroll"), knob(1), PIN, CLOSE), d.system(go("Recenter"), knob(2), PIN, CLOSE), d.system(go("CW Focus"), knob(1), CLOSE)
    after = settings(d.h)
    for words in [None, *range(FILTERS, STOCKS_PART + 48)]:
        assert settings(without_power(d, words)) == after


@pytest.mark.parametrize("pause,saved", [(2, False), (4, True)])
def test_with_the_menu_still_open(pause, saved):
    """Three seconds after the last click it is saved, too."""
    d, seen = radio(), []
    later = lambda: d.h.write(TICKS, d.h.word(TICKS) + 2000 * pause)
    look = lambda: seen.append((d.f.pages, settings(d.h), len(d.f.erased)))
    d.system(go("Recenter"), knob(1), later, look, dial(1), dial(-1), later, look, CLOSE)
    for pages, after, _ in seen:
        assert (settings(started(pages)) == after) == saved
    assert seen[0][2] == seen[1][2] == 0                         # there is room in the log


def test_not_while_it_transmits_with_the_menu_open():
    d, seen = radio(), []
    later = lambda: d.h.write(TICKS, d.h.word(TICKS) + 8000)
    d.system(go("Recenter"), knob(1), lambda: d.h.write(ON_AIR, b"\1"), later, lambda: seen.append(d.f.words), lambda: d.h.write(ON_AIR, b"\0"), later,
             lambda: seen.append(d.f.words), CLOSE)
    assert seen[0] == 0 < seen[1]


def test_a_look_at_the_menu_writes_nothing():
    d = radio()
    d.system(go("Recenter"), knob(1), CLOSE)
    d.f.forget()
    later = lambda: d.h.write(TICKS, d.h.word(TICKS) + 20000)
    d.system(dial(1), later, dial(3), later, CLOSE), d.system(go("Speed"), knob(1), knob(-1), later, EXIT, CLOSE)
    assert not d.f.erased and not d.f.words


# ---- buttons and knobs ----

def wait(d, seconds, step=0.25):
    for _ in range(round(seconds / step)):
        d.h.write(TICKS, d.h.word(TICKS) + round(2000 * step)), d.passes(1)


def test_what_a_knob_changes_is_saved_when_it_rests():
    d = radio()
    wait(d, 12)
    d.f.forget()
    wait(d, 60)
    assert not d.f.words                                         # nothing new
    first = d.h.read(SAVED, 8)
    for n in range(8):
        d.h.write(SAVED, struct.pack("<H", 100 + n)), wait(d, 1)                          # the pitch of the notch, a click a second
    assert not d.f.words
    wait(d, 3)
    assert not d.f.words
    wait(d, 7)
    assert 5 < d.f.words <= 48 and not d.f.erased and d.h.read(SAVED, 8) != first
    after = d.f.words
    wait(d, 60)
    assert d.f.words == after
    assert without_power(d, STOCKS_PART).read(SAVED, 8) == d.h.read(SAVED, 8) == without_power(d, None).read(SAVED, 8)


def test_the_filter_knob_alone_is_not_saved():
    """It is turned all the time, and that would wear out the flash. It goes along with the next change of something else."""
    d = radio()
    d.system(go("Filter Mode"), knob(1), CLOSE), wait(d, 12)
    d.f.forget()
    old = filters(d.h)
    d.press(FILTER), d.h.turn("filter", 4), wait(d, 60)
    assert filters(d.h) != old and not d.f.words
    d.h.write(SAVED, b"\x31\x02"), wait(d, 12)
    assert d.f.words and filters(without_power(d, FILTERS)) == filters(d.h) != old


def test_it_takes_no_time():
    """The whole log is only looked at every 5 s."""
    d, count = radio(), [0]
    wait(d, 20)
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: count.__setitem__(0, count[0] + 1), begin=d.h.syms["save_ours"] & ~0xFFF, end=0x0803C7FF)
    each = []
    for _ in range(80):
        count[0] = 0
        d.h.write(TICKS, d.h.word(TICKS) + 500), d.h.call("keep_in_time")
        each.append(count[0])
    assert sorted(each)[70] < 700 and sum(n > 700 for n in each) in (3, 4, 5)


def test_not_on_the_air():
    """The processor stands still while the flash is written."""
    d = radio()
    wait(d, 12)
    d.f.forget()
    d.h.write(SAVED, b"\x12\x34"), d.h.write(ON_AIR, b"\1")
    for _ in range(80):
        d.h.write(TICKS, d.h.word(TICKS) + 500), d.h.write(ON_AIR, b"\1"), d.h.call("keep_in_time")
    assert not d.f.words
    for _ in range(80):
        d.h.write(TICKS, d.h.word(TICKS) + 500), d.h.write(ON_AIR, b"\0"), d.h.call("keep_in_time")
    assert d.f.words and entries(d.h)[-1][1][0] & 0xFFFF == 0x3412


def test_the_clock_and_the_memory_may_begin_anywhere():
    """What is in the memory at power-on is anything, and the clock goes round."""
    for ticks in 0, 0xFFFFF000, 0x001FFFE0:
        for junk in bytes(4), b"\xff" * 4, b"\x12\x34\x56\x78":
            d = radio()
            before = len(entries(d.h))
            d.h.write(0x200098BC, junk), d.h.write(SAVED, b"\x77\x01")
            for n in range(60):
                d.h.write(TICKS, ticks + 500 * n & 0xFFFFFFFF), d.h.call("keep_in_time")
            assert len(entries(d.h)) == before + 1 and entries(d.h)[-1][1][0] & 0xFFFF == 0x177


# ---- the log ----

class Log:
    """Only our settings, without anybody at the controls."""

    def __init__(self, pages=None):
        self.h = started(pages or {at: ERASED for at in range(CALLSIGN_PAGE, 0x08040000, 0x800)})
        self.f = self.h.f

    def set(self, n):
        self.h.write(SAVED, random.Random(n).randbytes(128)), self.h.write(NEWER, struct.pack("<2I", n, ~n & 0xFFFFFFFF))
        self.h.write(SAVED + 125, b"\0")                         # nothing is separate for the VFOs, or they would be exchanged at the start
        return self.now

    @property
    def now(self):
        return self.h.read(SAVED, 0x80) + self.h.read(NEWER, 8)

    def keep(self):
        self.h.call("keep_ours")

    def off(self):
        self.h.call(0x0800FF44)

    def again(self):
        return Log(self.f.pages)


def test_the_newest_one_counts():
    log = Log()
    log.f.put({WORDS_PAGE: bytes(range(156)) + b"\xff" * (0x800 - 156)})
    for n in range(40):
        want = log.set(n)
        log.keep()
        assert log.again().now == want and log.h.read(WORDS_PAGE, 156) == bytes(range(156))
    assert log.f.erased == [WORDS_PAGE] * 4                      # 40 changes: 9 for each time, and what stock has there is the same
    assert [e[0] for e in entries(log.h)] == list(range(37, 41))


def test_the_page_and_the_log_take_turns():
    """Switched off with POWER the page is newer, and after that a change is in the log."""
    log = Log()
    for n in range(12):
        want = log.set(n)
        log.off() if n % 3 == 1 else log.keep()
        assert log.again().now == want
        if n % 4 == 0:
            log = log.again()


def test_switching_off_when_the_log_is_behind():
    """What has been changed in the last seconds is only in the page. Then the power fails the next time, and the log has to have it, too."""
    log = Log()
    log.set(1), log.keep()
    want = log.set(2)
    log.off()
    log = log.again()
    assert log.now == want
    log.keep()
    log.f.power = 1 + STOCKS_PART
    log.off()
    assert log.again().now == want


@pytest.mark.parametrize("entry", [1, 5, 9, 10])
def test_the_power_fails_while_it_is_saved(entry):
    """Then it is as before, or it is new. The 10th needs the page to be erased."""
    ready, states = Log(), []
    ready.f.put({WORDS_PAGE: bytes(range(156)) + b"\xff" * (0x800 - 156)})
    for n in range(entry - 1):
        states.append(ready.set(n)), ready.keep()
    ready.set(98), ready.off()                                   # in the page
    states += [ready.now, ready.set(99)]
    pages, results = ready.f.pages, []
    for power in range(0, 90):
        log = Log(pages)
        log.set(99)
        log.f.power = power
        log.keep()
        after = log.again()
        assert after.now in states[-2:]
        results.append(after.now == states[-1])
        log = Log(log.f.pages)                                   # and it goes on from there
        want = log.set(1000 + power)
        log.keep()
        assert log.again().now == want
    assert results == sorted(results) and not results[0] and results[-1]


def test_nothing_else_is_taken_for_an_entry():
    rng = random.Random(4)
    for fill in b"\xff", b"\0", b"\x5a", None:
        page = ERASED[:156] + (fill * (0x800 - 156) if fill else rng.randbytes(0x800 - 156))
        log = Log({at: page if at == WORDS_PAGE else ERASED for at in range(CALLSIGN_PAGE, 0x08040000, 0x800)})
        assert log.now == b"\xff" * 136 and not log.f.words
        want = log.set(3)
        log.keep()
        assert log.again().now == want


# ---- other firmware ----

def test_what_v1_151_has_saved_is_there():
    """Its settings are in the page, without a number."""
    log = Log()
    want = log.set(5)
    page = b"\xff" * 0x400 + want + b"\xff" * (0x400 - 136)
    assert Log({**log.f.pages, SETTINGS_PAGE: page}).now == want


def test_back_from_stock_they_are_as_before():
    """Stock saves its page without ours. Up to V1.151 they were gone then."""
    log = Log()
    want = log.set(6)
    log.keep(), log.off()
    stock = started(log.f.pages, ("head",))
    stock.call(0x0800FF44)
    assert stock.read(IN_PAGE, 136) == b"\xff" * 136 and Log(stock.f.pages).now == want
    stock.call(0x0800FD6C)                                       # a menu of stock's saves, and that erases the log. Then they are gone
    assert Log(stock.f.pages).now == b"\xff" * 136


def test_after_a_factory_reset():
    """Ours stay, as before, but the VFOs are equal then. It erases the log, so the page has them until something is saved."""
    log = Log()
    before = log.set(7)
    log.keep()
    log.h.returns(0, 0x0800E4E0, 0x080108AC, 0x0800A464)
    log.h.call(0x08010208)
    want = log.now
    assert want[:88] == before[:88] and want[128:134] == before[128:134]
    assert entries(log.h) == [] and log.again().now == want
    log = log.again()
    log.keep()
    log.f.power = 1 + STOCKS_PART
    log.off()
    assert log.again().now == want


def test_the_menus_of_stock_take_the_log_along():
    """Saving their words erases the page, and the newest entry is there again before the flash is closed."""
    log = Log()
    log.set(8), log.keep(), log.set(9), log.keep()
    want = log.set(10)
    log.h.call(0x0800FD6C)
    assert [e[1] for e in entries(log.h)] == [struct.unpack("<34I", want)] and log.again().now == want


# ---- the filters ----

def test_the_filters_of_stock_come_back_only_if_they_are_missing():
    """What the knob has done since the last entry is newer, if the emergency save got that far."""
    d = radio()
    d.system(go("Filter Mode"), knob(1), CLOSE), d.system(go("Filter Width"), knob(-3), CLOSE)
    old = filters(d.h)
    d.press(FILTER), d.h.turn("filter", 4), d.passes(2)
    new = filters(d.h)
    assert new != old
    assert filters(without_power(d, STOCKS_PART)) == new and filters(without_power(d, FILTERS)) == old


@pytest.mark.parametrize("mode", range(3))
def test_filters_from_the_log_fit_the_mode(mode):
    """The mode is in the first words of the page, and so it can be newer than they are."""
    d = radio()
    d.system(go("Filter Mode"), knob(1), CLOSE), d.system(go("Filter Width"), knob(-3), CLOSE)
    usual = filters(started({at: ERASED for at in range(CALLSIGN_PAGE, 0x08040000, 0x800)}))
    d.h.write(SETTINGS + 0x5C, bytes([d.h.read(SETTINGS + 0x5C, 1)[0] & ~3 | mode]))
    h = without_power(d, FILTERS)
    assert h.read(SETTINGS + 0x5C, 1)[0] & 3 == mode
    for second, low1, high1, low2, high2 in filters(h):
        assert max(low1, low2) < min(high1, high2) and (not mode or (low1, high1) == (low2, high2))
    if not mode:                                                 # stock's windows always have the same width
        assert [(f[2] - f[1], f[4] - f[3]) for f in filters(h)] == [(f[2] - f[1], f[4] - f[3]) for f in usual]


def test_what_the_filter_knob_sets_comes_back_too():
    """The width or the centre, in Stock BPF1 or BPF2."""
    d = radio()
    d.system(go("Filter Mode"), knob(1), CLOSE)
    d.h.write(d.h.word(0x20000014 + 8), struct.pack("<I", 1)), d.h.call("keep_ours")
    assert [f[0] for f in filters(without_power(d, FILTERS))] == [f[0] for f in filters(d.h)] == [0, 0, 1, 0, 0]
