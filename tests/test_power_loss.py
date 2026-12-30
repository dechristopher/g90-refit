"""The DC cable is pulled while the radio is on: every setting is still there. On the radio Recenter was not, up to V1.151, and Key Type and Iambic Mode
were not in V1.153.

Stock notices that its supply fails, erases the page with the settings, and writes it again with what is left of the power. Refit only adds what has
changed in the last second. How long the power lasts nobody has measured, so the tests have every length, and no notice at all.

The class Saved of flash.py reads the flash without any code of the firmware."""
import random
import struct

import pytest
from emu import SETTINGS, UC_HOOK_CODE, UC_HOOK_MEM_READ, Head
from flash import CALLSIGN_PAGE, CHANGES, ERASED, FIRST, SETTINGS_PAGE, WORDS_PAGE, Flash, Saved, total
from test_define import power_on
from test_keyer import HEAD
from test_menu import AB, CLOSE, EXIT, FILTER, LINES, NEWER, PIN, SAVED, STORED, desk, dial, go, knob

TICKS, ON_AIR, FLAGS, NOTCH, PEAK, LOST = 0x200055D4, 0x200071C7, SETTINGS + 0x24, 0x20008900, 0x20008874, 0x2000892C
BANDS, IN_PAGE, REST = 0x200071DC, SETTINGS_PAGE + 0x400, SETTINGS_PAGE + 0x4C0
FAILS, SAVES = 0x08009076, 0x0800C078                            # the calls when the supply fails, and when POWER turns the radio off
NOTHING = {at: ERASED for at in range(CALLSIGN_PAGE, 0x08040000, 0x800)}


def radio():
    d = desk()
    d.f = Flash(d.h)
    return d


def filters(h):
    return [struct.unpack("<i8x4i", h.read(h.word(0x20000014 + 4 * n), 28)) for n in range(5)]


def settings(h):
    """Everything that can be set in the menu, with a button or a knob: stock's words, stock's settings, the bands, ours, the filters, the notches."""
    stocks = bytearray(h.read(SETTINGS, 0x48) + h.read(SETTINGS + 0x4C, 0x14))
    stocks[0x26] &= ~2                                           # the permission to transmit is no setting: it follows from the frequency
    switches = h.read(NOTCH + 24, 1), h.read(PEAK, 1), h.word(LOST + 24) >> 20 & 31
    return h.read(STORED, 156), bytes(stocks), h.read(BANDS, 672), h.read(SAVED, 0x80), h.read(NEWER, 8), filters(h), h.read(NOTCH, 24), h.read(LOST, 24), switches


def fails(d, words=None):
    """The supply fails, and so many words can still be written. None: as many as it likes."""
    d.f.power = words
    d.h.run_code(FAILS, FAILS + 4, d.h.stack)
    d.f.power = None


def off(d, power=None):
    """POWER is held."""
    d.f.power = power
    d.h.run_code(SAVES, SAVES + 4, d.h.stack)
    d.f.power = None


def started(pages, patches=HEAD):
    """A new start with this flash, and nothing in the memory."""
    h = Head(*patches)
    f = Flash(h)
    f.put(pages)
    for at, size in ((SETTINGS, 0x60), (BANDS, 672), (SAVED, 0x80), (NEWER, 8), (STORED, 156), (NOTCH, 28), (PEAK, 1), (LOST, 28)):
        h.write(at, bytes(size))
    for n in range(5):
        h.write(h.word(0x20000014 + 4 * n), bytes(28))
    h.write(0x200098BE, b"\x1e")                                 # what nobody clears can be anything
    f.forget()
    power_on(h)
    h.f = f
    return h


def wait(d, seconds, step=0.25):
    for _ in range(round(seconds / step)):
        d.h.write(TICKS, d.h.word(TICKS) + round(2000 * step)), d.passes(1)


# ---- the menu ----

FIXED = "SWR Sweep", "Version", "CW Message", "Voice Message"     # nothing to set


@pytest.mark.parametrize("name", [name for _, name in LINES if name not in FIXED])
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
    now = settings(started(d.f.pages))                           # nobody notices that the supply fails
    assert now[:2] + now[3:] == after[:2] + after[3:]
    wait(d, 1.75)                                                # what stock keeps for this band follows when the menu is closed
    assert settings(started(d.f.pages)) == after == settings(d.h)
    d.f.forget()
    for words in 0, 1, None:                                     # or it is noticed, and there is nothing left to do
        fails(d, words)
        assert not d.f.erased and not d.f.words and settings(started(d.f.pages)) == after
    off(d)
    assert settings(started(d.f.pages)) == after


@pytest.mark.parametrize("pause,saved", [(0.8, False), (1.2, True)])
def test_with_the_menu_still_open(pause, saved):
    """A second after the last click it is saved, too."""
    d, seen = radio(), []
    d.h.call("keep_ours")
    d.f.forget()
    later = lambda: d.h.write(TICKS, d.h.word(TICKS) + round(2000 * pause))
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

def rested():
    """A radio where everything is saved."""
    d = radio()
    wait(d, 35)
    d.f.forget()
    return d


def key_type(d):
    """As the KEY button of stock does it."""
    d.h.write(SETTINGS + 0x3D, bytes([d.h.read(SETTINGS + 0x3D, 1)[0] & 0xF0 | 5]))


BY_HAND = {                                                      # what is changed outside of the menu, and how
    "Key Type and Iambic Mode": key_type,
    "speed": lambda d: d.h.write(SETTINGS + 0x3C, b"\x19"),
    "a click of the filter knob": lambda d: (d.press(FILTER), d.h.turn("filter", 4), d.passes(2)),
    "volume": lambda d: (d.h.turn("volume", 3), d.passes(2)),
    "notch": lambda d: d.h.write(NOTCH, struct.pack("<4i4hB", 0, 14_026_000, 0, 0, 0, 900, 0, 0, 2)),
    "peak": lambda d: d.h.write(PEAK, b"\1"),
    "the other VFO": lambda d: d.press(AB),
    "side jack": lambda d: d.h.write(SAVED + 126, b"\2"),
    "backlight": lambda d: d.h.write(STORED + 0x34, struct.pack("<I", 33)),
    "notches of the other VFO": lambda d: d.h.write(LOST, struct.pack("<4i4hI", 1, 2, 3, 4, 5, 6, 7, 8, 21 << 20)),
}


@pytest.mark.parametrize("what", BY_HAND)
def test_what_a_button_changes_is_saved_within_a_second_or_so(what):
    d = rested()
    before = settings(d.h)
    BY_HAND[what](d)
    after, first = settings(d.h), d.f.pages
    assert after != before and not d.f.words
    fails(d)                                                     # at once: the last words
    assert not d.f.erased and 0 < d.f.words <= 24 and settings(started(d.f.pages)) == after
    d.f.put(first)
    wait(d, 1.75)
    assert not d.f.erased and settings(started(d.f.pages)) == after            # nobody notices
    d.f.forget()
    wait(d, 60)
    fails(d)
    assert not d.f.words and not d.f.erased


@pytest.mark.parametrize("words", [0, 0.5, 1, 1.5, 2])
def test_the_power_does_not_last_for_the_last_words(words):
    d = rested()
    before = settings(d.h)
    key_type(d)
    after = settings(d.h)
    fails(d, words)
    d.h.f = d.f
    again = started(d.f.pages)
    assert settings(again) == (after if words == 2 else before)
    again.write(SETTINGS + 0x3C, b"\x21"), again.call("keep_ours")           # and it goes on from there
    assert started(again.f.pages).read(SETTINGS + 0x3C, 1) == b"\x21"


def test_the_last_words_take_less_than_a_ms():
    """At 72 MHz, with a full list, without waiting for the flash."""
    d, count = rested(), [0]
    while Saved(d.f.pages).used < CHANGES - 12:
        d.h.write(SAVED, struct.pack("<H", Saved(d.f.pages).used + 100)), d.h.call("keep_ours")
    assert not d.f.erased
    d.h.write(SAVED, b"\x31\x02"), key_type(d)
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: count.__setitem__(0, count[0] + 1))
    d.f.forget()
    fails(d)
    assert d.f.words == 4 and count[0] < 40_000


@pytest.mark.parametrize("low", [0, 10, None])
def test_it_waits_for_the_end(low):
    """Stock restarts the head after that. Not before the supply is back, but it does not wait forever."""
    d, looks = rested(), []
    key_type(d)

    def look(u, kind, at, size, value, _):
        looks.append(d.f.words)
        if low is not None and len(looks) > low:
            d.h.write(0x40007004, bytes(4))

    d.h.write(0x40007004, struct.pack("<I", 4 if low != 0 else 0))
    if low is None:
        fails(d)
        return
    d.h.u.hook_add(UC_HOOK_MEM_READ, look, begin=0x40007004, end=0x40007007)
    fails(d)
    assert set(looks) == {2} and low <= len(looks) <= low + 2    # it is saved first


def test_not_in_the_middle_of_writing():
    """The supply can fail while the main loop has the flash open. Then the interrupt leaves it alone."""
    d = rested()
    d.h.run_code(0x08005404, 0x0800540E, d.h.stack)
    key_type(d)
    d.f.opens(True) if not d.f.open else None
    fails(d)
    assert d.f.open and not d.f.words and not d.f.erased


def test_a_knob_is_saved_when_it_rests():
    d = rested()
    for n in range(8):
        d.h.write(SAVED, struct.pack("<H", 100 + n)), wait(d, 0.5)             # the pitch of the notch, two clicks a second
    assert not d.f.words
    wait(d, 1)
    assert d.f.words == 2 and not d.f.erased
    assert started(d.f.pages).read(SAVED, 8) == d.h.read(SAVED, 8)


def test_the_dial_is_saved_when_it_rests_for_half_a_minute():
    d = rested()
    hz = lambda h: h.word(SETTINGS + 4)
    first = hz(d.h)
    for _ in range(5):
        d.h.turn("dial", 7), wait(d, 25)
    assert hz(d.h) != first and not d.f.words
    wait(d, 7)
    assert 0 < d.f.words <= 4 and hz(started(d.f.pages)) == hz(d.h)
    d.f.forget(), d.h.turn("dial", 9), wait(d, 1)
    key_type(d), wait(d, 1.75)                                   # it goes along with a setting
    assert d.f.words == 6 and hz(started(d.f.pages)) == hz(d.h)
    d.h.turn("dial", 9), d.passes(2)
    fails(d)
    assert hz(started(d.f.pages)) == hz(d.h)


def test_a_setting_does_not_wait_for_the_dial():
    d = rested()
    key_type(d)
    for _ in range(8):
        d.h.turn("dial", 3), wait(d, 0.25)
    assert d.f.words and started(d.f.pages).read(SETTINGS + 0x3D, 1) == d.h.read(SETTINGS + 0x3D, 1)


def test_it_takes_no_time():
    """Everything is only looked at eight times a second, and the flash once a second."""
    d, count = rested(), [0]
    d.h.u.hook_add(UC_HOOK_CODE, lambda *_: count.__setitem__(0, count[0] + 1))
    each = []
    for _ in range(320):
        count[0] = 0
        d.h.write(TICKS, d.h.word(TICKS) + 50), d.h.call("keep_in_time")
        each.append(count[0])
    each.sort()
    assert each[250] < 40 and each[300] < 30_000 and each[-1] < 90_000


def test_not_on_the_air():
    """The processor stands still while the flash is written."""
    d = rested()
    d.h.write(SAVED, b"\x12\x34")
    for _ in range(80):
        d.h.write(TICKS, d.h.word(TICKS) + 500), d.h.write(ON_AIR, b"\1"), d.h.call("keep_in_time")
    assert not d.f.words
    for _ in range(8):
        d.h.write(TICKS, d.h.word(TICKS) + 500), d.h.write(ON_AIR, b"\0"), d.h.call("keep_in_time")
    assert d.f.words and Saved(d.f.pages).log[231] & 0xFFFF == 0x3412


def test_the_clock_and_the_memory_may_begin_anywhere():
    """What is in the memory at power-on is anything, and the clock goes round."""
    for ticks in 0, 0xFFFFF000, 0x001FFFE0:
        for junk in bytes(8), b"\xff" * 8, b"\x12\x34\x56\x78" * 2:
            d = radio()
            d.h.call("keep_ours")
            before = Saved(d.f.pages).used
            d.h.write(0x20009898, junk), d.h.write(0x200098BC, junk[:2]), d.h.write(SAVED, b"\x77\x01")
            for n in range(20):
                d.h.write(TICKS, ticks + 500 * n & 0xFFFFFFFF), d.h.call("keep_in_time")
            assert Saved(d.f.pages).used == before + 1 and Saved(d.f.pages).log[231] & 0xFFFF == 0x177


def test_something_that_changes_by_itself_does_not_wear_it_out():
    """Nothing in the radio should. But if something did, every 1.5 s, the flash would last for weeks. So then it waits for longer, until power-off."""
    d = rested()
    d.h.write(SAVED, b"\0\0")
    for n in range(4000):
        if n % 6 == 0:
            d.h.write(SAVED, struct.pack("<H", n))
        d.h.write(TICKS, d.h.word(TICKS) + 500), d.h.call("keep_in_time")
    assert d.f.erased == [SETTINGS_PAGE, WORDS_PAGE] and Saved(d.f.pages).used < 20                  # once a minute
    wait(d, 3)
    assert started(d.f.pages).read(SAVED, 2) == d.h.read(SAVED, 2)
    d.h.write(SAVED, b"\7\7"), wait(d, 1.75)
    assert started(d.f.pages).read(SAVED, 2) != b"\7\7"
    h = started(d.f.pages)                                       # after a new start it is as fast as before
    h.write(TICKS, 0), h.call("keep_in_time"), h.write(SAVED, b"\7\7")
    for n in range(8):
        h.write(TICKS, h.word(TICKS) + 500), h.call("keep_in_time")
    assert started(h.f.pages).read(SAVED, 2) == b"\7\7"


def test_what_is_busy_is_not_saved():
    """That TUNE is running, that the radio is to be turned off, and what the head asks the main unit."""
    d = rested()
    d.h.write(FLAGS, d.h.word(FLAGS) | 0xA000), d.h.write(SETTINGS + 0x48, b"\x05\0\0\xb0")
    wait(d, 40), fails(d)
    assert not d.f.words
    key_type(d), d.h.call("keep_ours")
    h = started(d.f.pages)
    assert not h.word(FLAGS) & 0xA000 and h.word(SETTINGS + 0x48) == 0


# ---- the log ----

class Log:
    """A radio without anybody at the controls. set() changes some of everything."""

    def __init__(self, pages=None, patches=HEAD):
        self.h = started(pages or NOTHING, patches)
        self.f = self.h.f

    def set(self, n, few=False):
        r = random.Random(n)
        self.h.write(SAVED, r.randbytes(2) if few else r.randbytes(128))
        self.h.write(SAVED + 125, b"\0")                         # nothing is separate for the VFOs, or they would be exchanged at the start
        self.h.write(SETTINGS + 0x3C, r.randbytes(1))
        if not few:
            self.h.write(BANDS, r.randbytes(672)), self.h.write(NEWER, r.randbytes(8)), self.h.write(STORED + 24, r.randbytes(16))
            self.h.write(NOTCH, r.randbytes(24)), self.h.write(PEAK, bytes([n & 1])), self.h.write(LOST, r.randbytes(24))
        return self.now

    @property
    def now(self):
        return settings(self.h)

    def keep(self):
        self.h.call("keep_ours")

    def off(self):
        off(self)

    def again(self):
        return Log(self.f.pages)


def test_a_change_is_8_bytes():
    log = Log()
    log.set(1), log.keep()
    first = Saved(log.f.pages)
    assert first.used == 0 and first.number > first.page and log.f.erased == [SETTINGS_PAGE, WORDS_PAGE]
    for n in range(2, 40):
        log.f.forget()
        want = log.set(n, few=True)
        log.keep()
        saved = Saved(log.f.pages)
        assert log.f.words == 4 and saved.used == 2 * (n - 1) and not log.f.erased and log.again().now == want
        assert saved.part(231, 32) == log.h.read(SAVED, 128) and saved.part(39, 18) == log.h.read(SETTINGS, 0x48)
        assert saved.part(0, 39) == log.h.read(STORED, 156) and saved.part(63, 168) == log.h.read(BANDS, 672)


def test_the_flash_does_not_wear_out():
    """1000 changes of a setting: each page is erased 9 times."""
    log = Log()
    log.keep()
    log.f.forget()
    for n in range(1000):
        log.h.write(SAVED, struct.pack("<H", n)), log.keep()
    assert log.f.erased.count(SETTINGS_PAGE) == log.f.erased.count(WORDS_PAGE) == len(log.f.erased) // 2 == 9
    assert log.again().now == log.now


def test_the_page_and_the_log_take_turns():
    """Turned off with POWER the page is newer, and after that a change is in the log."""
    log = Log()
    for n in range(12):
        want = log.set(n, few=n % 5)
        log.off() if n % 3 == 1 else log.keep()
        saved = Saved(log.f.pages)
        assert log.again().now == want and saved.number != saved.page
        if n % 4 == 0:
            log = log.again()


def test_turning_it_off_leaves_room():
    """So the pages are not erased in the middle of a contact, if it can be avoided."""
    log = Log()
    log.keep()
    for used, erased in (54, [SETTINGS_PAGE]), (55, [SETTINGS_PAGE, WORDS_PAGE]):
        while Saved(log.f.pages).used < used:
            log.h.write(SAVED, struct.pack("<H", log.h.word(SAVED) + 1 & 0xFFFF)), log.keep()
        log.f.forget(), log.off()
        assert log.f.erased == erased


# ---- the power fails at any moment ----

def ready_for(what):
    """The moment before something is saved: (radio, what may be there afterwards)."""
    log = Log()
    log.set(1), log.keep()
    if what == "the list is full":
        while Saved(log.f.pages).used < CHANGES - 9:
            log.h.write(SAVED, struct.pack("<H", log.h.word(SAVED) + 1 & 0xFFFF)), log.keep()
    if what == "after a start":
        log.off()
        log = log.again()
    if what == "after stock's firmware":
        log.off()
        stock = started(log.f.pages, ("head",))
        stock.call(0x0800FF44)
        log = Log(stock.f.pages)
    old = log.now
    return log, old, log.set(2, few=what not in ("the list is full", "off"))


CASES = {"one change": "keep", "the list is full": "keep", "off": "off", "after a start": "keep", "after stock's firmware": "keep"}


@pytest.mark.parametrize("part", range(4))
@pytest.mark.parametrize("what", CASES)
def test_the_power_fails_while_it_is_saved(what, part):
    """Then every single setting is as before, or it is new, and it goes on from there."""
    ready, old, new = ready_for(what)
    pages, memory = ready.f.pages, ready.h.read(0x20000000, 0xC000)
    ready.f.forget()
    getattr(ready, CASES[what])()
    steps = len(ready.f.erased) + ready.f.words
    assert ready.again().now == new
    for n in range(part, 2 * steps + 1, 4 if steps < 40 else 28):
        log = Log(pages)
        log.h.write(0x20000000, memory)
        log.f.power = n / 2
        getattr(log, CASES[what])()
        log.f.power = None
        after = Log(log.f.pages)
        if what in ("one change", "after a start", "after stock's firmware"):
            assert after.now[1][0x3C] in (old[1][0x3C], new[1][0x3C]) and after.now[3][:2] in (old[3][:2], new[3][:2])
            assert after.now[2] == old[2] and after.now[4:] == old[4:]
        elif after.now not in (old, new):                        # only if it looks exactly as if stock had written the page. Then ours are from the log
            page = log.f.pages[SETTINGS_PAGE]
            assert page[0x388:0x38A] != b"\xff\xff" and page[0x400:] == ERASED[:0x400]
            assert (after.now[1:3], after.now[5]) == (new[1:3], new[5]) and after.now[0] == old[0] and after.now[3:5] + after.now[6:] == old[3:5] + old[6:]
        saved = Saved(log.f.pages)
        if saved.page and saved.page > (saved.number or 0) and what == "the list is full":
            assert after.now == new                              # as soon as the new page is whole, it counts
        want = after.set(1000 + n, few=n % 3)
        after.keep()
        assert after.again().now == want


def test_the_cable_is_pulled_right_after_power():
    """What is new is in the log before stock's page is erased: so already after its few words nothing can get lost."""
    log = Log()
    log.set(1), log.keep(), log.set(2, few=True), log.keep()
    pages, want = log.f.pages, log.set(3, few=True)
    memory = log.h.read(0x20000000, 0xC000)
    for words in (4, 5, 6, 100, 250, 330, 340):
        log = Log(pages)
        log.h.write(0x20000000, memory), off(log, words)
        assert log.again().now == want


def test_nothing_else_is_taken_for_settings():
    rng = random.Random(4)
    usual = Log().now
    for fill in b"\xff", b"\0", b"\x5a", None:
        page = ERASED[:156] + (fill * (0x800 - 156) if fill else rng.randbytes(0x800 - 156))
        log = Log({**NOTHING, WORDS_PAGE: page})
        assert log.now == usual and not log.f.words
        want = log.set(3)
        log.keep()
        assert log.again().now == want


def test_a_damaged_change_does_not_count():
    log = Log()
    want = log.set(5)
    log.keep()
    for n, junk in enumerate((b"\x03\0\xff\xff\x12\x34\x56\x78", b"\xff" * 4 + b"\x12\x34\xff\xff", b"\x24\x01\x11\x11" + bytes(4), bytes(8), b"\xf0\xff" * 4)):
        log.f.really(FIRST + 16 * n, junk)
        assert log.again().now == want
        log.h.write(SETTINGS + 0x3C, bytes([20 + n])), log.keep()
        want = log.now
        assert Saved(log.f.pages).used == 2 * n + 2 and log.again().now == want


def test_a_place_that_is_worn_out():
    log = Log()
    log.set(1), log.keep()
    log.f.worn |= {FIRST, FIRST + 4, FIRST + 12}
    want = log.set(6, few=True)
    log.keep()
    assert Saved(log.f.pages).used == 4 and log.again().now == want            # two of them for nothing


def full_list():
    log = Log()
    log.set(1), log.keep()
    while Saved(log.f.pages).used < CHANGES - 9:
        log.h.write(SAVED, struct.pack("<H", log.h.word(SAVED) + 1 & 0xFFFF)), log.keep()
    log.f.forget()
    return log


def test_there_is_always_room_for_the_last_words():
    """The list is never filled up to its end. For seven words, and the number."""
    log = full_list()
    while not log.f.erased:
        used = Saved(log.f.pages).used
        log.h.write(SAVED, struct.pack("<H", log.h.word(SAVED) + 1 & 0xFFFF)), log.keep()
    assert used == CHANGES - 9
    log = full_list()
    log.h.write(SAVED, b"\5\6"), log.h.write(NOTCH, bytes(range(1, 25)))
    want = log.now
    fails(log)
    assert log.f.words == 14 and not log.f.erased and log.again().now == want


def test_the_page_counts_as_soon_as_it_is_whole():
    """The power fails after its last word, before the log is erased."""
    log = full_list()
    old, want = log.now, log.set(2)
    memory, pages = log.h.read(0x20000000, 0xC000), log.f.pages
    log.keep()
    words = 227 + sum(word != 0xFFFFFFFF for word, in struct.iter_unpack("<I", log.f.pages[SETTINGS_PAGE][0x400:]))
    for power, state in (words, old), (words + 1, want), (words + 2, want):
        log = Log(pages)
        log.h.write(0x20000000, memory)
        log.f.power = power
        log.keep()
        assert log.again().now == state


def test_the_log_stays_if_the_page_is_worn_out():
    """Else both of them would be gone."""
    log = full_list()
    old = log.now
    log.f.worn.add(IN_PAGE)
    log.set(2), log.keep()
    assert log.f.erased == [SETTINGS_PAGE] and log.again().now == old


def test_an_error_of_the_flash_is_forgotten():
    """Stock's functions refuse to write while one is noted."""
    d = rested()
    d.h.write(0x4002200C, bytes(4)), key_type(d), d.h.call("keep_ours")
    assert d.h.word(0x4002200C) == 0x14


# ---- other firmware ----

def entry(ours, number, filters=b"\xff" * 24):
    """As V1.152 and V1.153 save ours."""
    words = struct.unpack("<47I", ours + filters + b"\xff" * 24 + struct.pack("<I", number))
    return struct.pack("<48I", *words, total(words))


def ours(log):
    return log.now[3] + log.now[4]


def test_what_v1_151_has_saved_is_there():
    """Its settings are in the page, without a number."""
    log = Log()
    log.set(5)
    page = ERASED[:0x400] + ours(log) + ERASED[:0x400 - 136]
    assert ours(Log({**NOTHING, SETTINGS_PAGE: page})) == ours(log)


@pytest.mark.parametrize("page,in_log,want", [(3, (1, 2), "page"), (3, (3, 4), "log"), (None, (1,), "log"), (2, (), "page")])
def test_what_v1_153_has_saved_is_there(page, in_log, want):
    """It has them in stock's page, and in a log of nine entries. And then our log takes its place, with the page still whole."""
    log = Log()
    words = {}
    for n, name in enumerate(("log", "page")):
        log.set(20 + n)
        words[name] = ours(log)
    log.h.call(0x0800FF44)
    stocks = log.f.pages[SETTINGS_PAGE][:0x38C]
    pages = {**NOTHING, SETTINGS_PAGE: (stocks + ERASED[:0x74] + (entry(words["page"], page) if page else b"")).ljust(0x800, b"\xff"),
             WORDS_PAGE: (log.h.read(STORED, 156) + ERASED[:4] + b"".join(entry(words["log"] if n == in_log[-1] else bytes(136), n) for n in in_log)).ljust(0x800, b"\xff")}
    new = Log(pages)
    assert ours(new) == words[want] and new.h.read(SETTINGS, 0x48) == log.h.read(SETTINGS, 0x48)
    new.f.forget()
    now = new.now
    new.keep()
    saved = Saved(new.f.pages)
    assert new.f.erased == ([WORDS_PAGE] if page else [SETTINGS_PAGE, WORDS_PAGE]) and saved.number > max(page or 0, *in_log, 0)
    assert new.again().now == now


def test_v1_153_finds_them():
    """For the way back, after POWER: an entry like its own, with a number that is higher than all others."""
    log = Log()
    log.set(9), log.keep(), log.off()
    page = log.f.pages[SETTINGS_PAGE]
    words = struct.unpack_from("<48I", page, 0x400)
    assert words[47] == total(words[:47]) and words[40:46] == (0xFFFFFFFF,) * 6 and words[46] > Saved(log.f.pages).number
    assert page[0x400:0x488] == ours(log)
    second = struct.pack("<I", 0xFFFFFFE0 | sum((f[0] & 1) << n for n, f in enumerate(filters(log.h))))
    assert page[0x488:0x4A0] == struct.pack("<20b", *(e // 50 for f in filters(log.h) for e in f[1:])) + second
    for i in range(9):
        old = struct.unpack_from("<48I", log.f.pages[WORDS_PAGE], 0xA0 + 192 * i)
        assert old[47] != total(old[:47])


def test_stock_finds_its_own_and_ours_are_still_there_after_it():
    log = Log()
    log.set(6), log.keep(), log.set(7, few=True), log.h.write(STORED, struct.pack("<I", 2)), log.off()
    stock = started(log.f.pages, ("head",))
    a, b = settings(stock), log.now
    assert a[0] == b[0] and a[1][:0x3C] == b[1][:0x3C] and a[2] == b[2] and not stock.f.words
    stock.write(SETTINGS + 0x3C, b"\x2a"), stock.call(0x0800FF44)
    assert stock.read(IN_PAGE, 0x400) == ERASED[:0x400]
    back = Log(stock.f.pages)
    assert back.h.read(SETTINGS + 0x3C, 1) == b"\x2a" and ours(back) == ours(log)
    back.keep()                                                  # and from now on the page is like ours again
    assert Saved(back.f.pages).page and back.again().now == back.now
    stock.call(0x0800FD6C)                                       # a menu of stock's saves, and that erases the log. Then ours are gone
    assert ours(Log(stock.f.pages)) == b"\xff" * 136


def test_after_a_factory_reset():
    """Ours stay, as before, but the VFOs are equal then. It erases the log, so the page has them until something is saved."""
    log = Log()
    log.set(7), log.keep(), log.h.write(STORED + 24, b"KF1BER"), log.keep()
    before = log.now
    log.h.returns(0, 0x0800E4E0, 0x080108AC, 0x0800A464)
    log.h.call(0x08010208)
    want = log.now
    assert want[3][:88] == before[3][:88] and want[4][:6] == before[4][:6] and want[0] == before[0]            # the words of the menus, too
    saved = Saved(log.f.pages)
    assert saved.log is None and saved.page and log.again().now == want
    log = log.again()
    log.f.forget(), log.keep()
    assert log.f.erased == [WORDS_PAGE] and log.again().now == want


# ---- the filters ----

@pytest.mark.parametrize("mode", range(3))
def test_filters_from_the_log_fit_the_mode(mode):
    d = radio()
    d.system(go("Filter Mode"), knob(1), CLOSE), d.system(go("Filter Width"), knob(-3), CLOSE)
    usual = filters(started(NOTHING))
    d.h.write(SETTINGS + 0x5C, bytes([d.h.read(SETTINGS + 0x5C, 1)[0] & ~3 | mode]))
    fails(d)
    h = started(d.f.pages)
    assert h.read(SETTINGS + 0x5C, 1)[0] & 3 == mode
    for second, low1, high1, low2, high2 in filters(h):
        assert max(low1, low2) < min(high1, high2) and (not mode or (low1, high1) == (low2, high2))
    if not mode:                                                 # stock's windows always have the same width
        assert [(f[2] - f[1], f[4] - f[3]) for f in filters(h)] == [(f[2] - f[1], f[4] - f[3]) for f in usual]


def test_what_the_filter_knob_sets_comes_back_too():
    """The width or the center, in Stock BPF1 or BPF2."""
    d = radio()
    d.system(go("Filter Mode"), knob(1), CLOSE)
    d.h.write(d.h.word(0x20000014 + 8), struct.pack("<I", 1)), d.h.call("keep_ours")
    assert [f[0] for f in filters(started(d.f.pages))] == [f[0] for f in filters(d.h)] == [0, 0, 1, 0, 0]
