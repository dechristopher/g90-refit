"""A key or a PTT that is stuck: the main unit does not listen to it any more, and the head says so."""
import random
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_R3, UC_HOOK_CODE, Head
from test_cwview import Focus
from test_keyer import FRAME, HEAD, KEYER, MAIN, PLAY, RECORD, REPLY, Ear, Machine, Radio, decode, main_unit, runs, tick
from test_menu import desk
from test_side_jack import Told
from test_voice import MIC_KEY, PTT, SECTORS, SEND, SPEECH, Both, recorded, station, whistle  # noqa: F401 (recorded: a fixture)
from test_xit import Desk

GUARD, GOOD, OVER = 0x2000DC30, 0x2000DC40, 0x2000DC42
NEWER, TOLD, CAT, ON_AIR = 0x20008948, 0x20008854, 0x200071C8, 0x200071C7
POPUP_SHOWN, POPUP_TIME, DIAL_FUNCTION, TICKS = 0x200071C6, 0x200071BC, 0x200071B0, 0x200055D4
FINE, KEY, SOON, UP = range(4)                                   # what the main unit answers
SECOND = 1071                                                    # of its "ms"
STUCK, LIMITS = [0, 5, 10, 20, 30, 60], [0, 1, 2, 3, 5, 10, 15, 20, 30]
REST = 11                                                        # ms open


def config(stuck=5, limit=10):
    """The word that the head sends for the limits: s and min, 0 = off, None = nothing about it."""
    return 16 << 24 | (0 if stuck is None else 1 + STUCK.index(stuck)) << 14 | (0 if limit is None else 1 + LIMITS.index(limit)) << 17


def unit(stuck=5, limit=10, **kw):
    m = main_unit(**kw)
    m.write(FRAME + 0x58, config(stuck, limit)), tick(m)
    return m


def alarm(m):
    return m.word(REPLY) >> 28 & 3


def held(m, ms, paddle):
    m.paddle = paddle
    return [tick(m) for _ in range(ms)]


# ---- the key ----

@pytest.mark.parametrize("stuck", STUCK[1:])
@pytest.mark.parametrize("contact", (1, 2, 3))
def test_a_straight_key_that_stays_down(stuck, contact):
    """The transmitter goes off after so many seconds, for as long as it stays down. After that, all is as before."""
    m = unit(stuck, mode=0, hang=100)
    log = held(m, stuck * SECOND + 3000, contact)
    assert runs(log) == [(1, stuck * SECOND)]                    # to the ms
    assert runs([(on, 0) for _, on in log]) == [(1, stuck * SECOND + 100)] and not log[-1][1] and alarm(m) == KEY
    held(m, 1, 0)
    assert alarm(m) == FINE
    held(m, REST, 0)
    assert runs(held(m, 300, contact) + held(m, 300, 0)) == [(1, 300)] and alarm(m) == FINE


@pytest.mark.parametrize("mode,contact", ((1, 1), (1, 2), (2, 1), (1, 3)))
def test_a_paddle_that_stays_closed(mode, contact):
    m = unit(5, mode=mode, wpm=20, hang=100)
    log = held(m, 5 * SECOND + 3000, contact)
    marks = runs(log)
    first = marks[0][1]
    assert sum(ms for _, ms in marks) <= 5 * SECOND + 4 * 180 and {ms for down, ms in marks if down} == ({60, 180} if contact == 3 else {first})
    assert not any(down or on for down, on in log[-2000:]) and alarm(m) == KEY
    held(m, REST, 0)
    assert alarm(m) == FINE and runs(held(m, 30, contact) + held(m, 400, 0))[0] == (1, first)


def test_only_the_contact_that_is_stuck_is_out():
    """A mono plug in a jack for a paddle holds one side down."""
    m = unit(5, mode=1, wpm=20)
    held(m, 6 * SECOND, 2)
    assert runs(held(m, 30, 3) + held(m, 500, 2)) == [(1, 60)]
    assert alarm(m) == KEY


@pytest.mark.parametrize("gap,lets_go", ((1, False), (REST - 1, False), (REST, True), (40, True)))
def test_a_bounce_is_no_release(gap, lets_go):
    m = unit(5, mode=0)
    held(m, 3 * SECOND, 1), held(m, gap, 0), held(m, 3 * SECOND, 1)
    assert (alarm(m) == FINE) == lets_go
    held(m, 3 * SECOND, 1), held(m, gap, 0), held(m, 20, 1)
    assert (alarm(m) == FINE) == lets_go and (tick(m)[0] == 1) == lets_go


def test_off_is_stock():
    a, b = main_unit("main", mode=0), unit(0, 0, mode=0, debounce=0)
    b.switches = True
    b.write(FRAME + 0x58, 5 << 6), tick(b)                       # no debounce either
    for paddle, ms in ((1, 70 * SECOND), (0, 900), (1, 100)):
        assert runs(held(a, ms, paddle)) == runs(held(b, ms, paddle)) and alarm(b) == FINE


def test_sending_is_never_taken_for_it():
    """An hour of everything that is keyed, against the shortest limit, would do no more than this: only a contact without a break counts."""
    rng = random.Random(4)
    m = unit(5, mode=0)
    for _ in range(300):                                         # a bug and a straight key, 5 to 60 WPM
        dit = int(1200 / rng.choice((5, 12, 20, 30, 45, 60)))
        held(m, dit * rng.choice((1, 1, 3)), rng.choice((1, 2))), held(m, dit * rng.choice((1, 1, 3)), 0)
        assert alarm(m) == FINE and m.read(GOOD, 1) == b"\x0f"
    m = unit(5, mode=1, wpm=20)
    for _ in range(20):                                          # 4 s of dits or dahs at a time
        held(m, 4 * SECOND, rng.choice((1, 2, 3))), held(m, 60, 0)
        assert alarm(m) == FINE


def test_practising_and_the_editor_have_it_too():
    m = unit(5, mode=0, qsk=0)
    log = held(m, 7 * SECOND, 1)
    assert runs(log) == [(1, 5 * SECOND)] and not any(on for _, on in log) and alarm(m) == KEY
    e = Ear(wpm=20, mode=0)
    e.m.write(FRAME + 0x58, config(10)), tick(e.m), e.m.write(FRAME + 0x58, RECORD)
    e.run(12 * SECOND, 1)
    assert not any(down or on for down, on in e.log[-SECOND:]) and alarm(e.m) == KEY


@pytest.mark.parametrize("mode", (0, 1, 2))
@pytest.mark.parametrize("contact", (1, 2, 3))
def test_down_at_power_on(mode, contact):
    """Before the head has said anything, and after that. It counts from the first time that it is up."""
    m = main_unit(mode=mode)
    m.write(GUARD, bytes(0x20))
    log = held(m, 500, contact)
    m.write(FRAME + 0x58, config(10))
    log += held(m, 500, contact)
    assert not any(down or on for down, on in log) and alarm(m) == KEY
    held(m, REST, 0)
    assert alarm(m) == FINE and any(down for down, _ in held(m, 50, contact))


def test_down_at_power_on_with_the_setting_off():
    m = main_unit(mode=0)
    m.write(GUARD, bytes(0x20))
    assert not any(down for down, _ in held(m, 500, 1))
    m.write(FRAME + 0x58, config(0))
    assert all(down for down, _ in held(m, 500, 1)[6:]) and alarm(m) == FINE


def test_an_older_head_gets_nothing_that_it_cannot_switch_off():
    m = main_unit(mode=0)
    assert runs(held(m, 100 * SECOND, 1)) == [(1, 100 * SECOND - 5)] and alarm(m) == FINE
    m.call("allowed", 0x12), m.write(0x20005AE8, b"\1"), m.write(GUARD, struct.pack("<I", 100 * 60 * SECOND))
    held(m, 10, 0)
    assert alarm(m) == FINE and m.call("allowed", 0x12) == 0x12


def test_our_ram_is_cleared_and_long_enough():
    m = Machine(*MAIN)
    assert m.word(0x0800F244) == m.word(0x0800D32C) == GUARD + 0x20 and Head(*HEAD).word(0x08011864) > TOLD + 4 <= PLAY + 4


# ---- both jacks ----

@pytest.mark.parametrize("kind", (0, 1))
def test_the_other_jack_goes_on(kind):
    m = unit(5, mode=1, wpm=20)
    m.write(KEYER + 0xC, struct.pack("<i", kind))
    told = Told(m, kind)

    def run(ms, back, side):
        out = []
        for _ in range(ms):
            m.paddle = back
            told(side), out.append(tick(m))
        return out
    run(300, 0, 0)
    run(6 * SECOND, 1, 0)                                        # the back one is stuck
    assert alarm(m) == KEY
    marks = runs(run(300, 1, 1) + run(500, 1, 0))
    assert marks and (marks == [(1, 300)] if kind == 0 else marks[0] == (1, 60))
    run(50, 0, 0)
    assert alarm(m) == FINE
    run(6 * SECOND, 0, 1)                                        # and now the one on the side
    assert alarm(m) == KEY and not run(1, 0, 1)[0][0]
    marks = runs(run(300, 1, 1) + run(500, 0, 1))
    assert marks == [(1, 300)] if kind == 0 else marks[0] == (1, 60)
    run(200, 0, 0)
    assert alarm(m) == FINE and any(down for down, _ in run(60, 0, 1))


@pytest.mark.parametrize("kind", (0, 1))
def test_the_side_jack_at_power_on(kind):
    """It looks open until the head has told about it. That is no reason to believe it."""
    m = unit(10, mode=kind)
    m.write(GUARD, bytes(0x20))
    held(m, 300, 0)
    told, log = Told(m, kind), []
    for _ in range(500):
        told(1), log.append(tick(m))
    assert not any(down or on for down, on in log) and alarm(m) == KEY
    for closed, ms in ((0, 60), (1, 60)):
        for _ in range(ms):
            told(closed), log.append(tick(m))
    assert any(down for down, _ in log[-60:]) and alarm(m) == FINE


def test_a_lost_link_is_no_release():
    """Then the side jack looks open."""
    m = unit(5, mode=0)
    told = Told(m, 0)
    for closed, ms in ((0, 200), (1, 6 * SECOND), (None, 180), (1, 300)):
        for _ in range(ms):
            if closed is not None:
                told(closed)
            down, _ = tick(m)
            assert closed != 1 or ms < 6000 and not down or ms > 6000
    assert alarm(m) == KEY


def test_a_frame_on_its_way_does_not_change():
    m = unit(5, mode=0)
    m.write(0x2000D74C, b"\1\0\0\0")
    held(m, 6 * SECOND, 1)
    assert alarm(m) == FINE
    m.write(0x2000D74C, bytes(4)), held(m, 1, 1)
    assert alarm(m) == KEY


def test_a_message_plays_while_the_key_is_stuck():
    r = Pair({1: ("CQ DE N0CALL", 0)}, wpm=25)
    r.run(2500)                                                  # its link sends less often than the real one
    assert r.main.word(0x2000DC14) >> 4 == 6 << 3 | 3           # from the head's own code: 10 min and 10 s
    r.main.paddle = 1
    r.run(11 * SECOND)
    assert alarm(r.main) == KEY and r.log[-1] == (0, 0)
    start = len(r.log)
    r.hold(1), r.run(9000)
    assert decode(r.log[start:], 25) == ["CQ DE N0CALL"]
    r.main.paddle = 0
    r.run(100)
    r.hold(1), r.run(2000)
    r.main.paddle = 1                                            # and a real touch still stops one
    r.run(30)
    r.main.paddle = 0
    r.run(2000)
    assert r.log[-1] == (0, 0) and not r.playing


# ---- the time limit, in the main unit's own main loop ----

def set_air(r, seconds):
    """So long has it been on the air already."""
    r.write(GUARD, struct.pack("<I", int(seconds * SECOND)))


def talking(what, limit=1):
    r = station()
    r.settings[0x58:0x5C] = struct.pack("<I", config(10, limit))
    if what == "vox":
        word, = struct.unpack_from("<I", r.settings, 0x24)
        struct.pack_into("<2I", r.settings, 0x24, word | 1 << 19, 60 | 5 << 14)
        r.speech, r.spoken = np.tile(whistle(500, 48000) * 0.3, 40), 0
    else:
        r.switch(what)
    r.passes(30)
    assert r.transmitting and 20 < r.word(GUARD) < 400
    return r


@pytest.mark.parametrize("what", ("key", "socket", "vox"))
def test_the_transmitter_goes_off_when_the_time_is_up(what):
    r = talking(what)
    set_air(r, 49.5)
    r.passes(20)
    assert alarm(r) == FINE
    r.passes(60)
    assert alarm(r) == SOON and r.transmitting
    set_air(r, 59.5)
    r.passes(20)
    assert alarm(r) == SOON and r.transmitting
    r.passes(60)
    assert alarm(r) == UP and not r.transmitting
    r.passes(100)
    assert alarm(r) == UP and not r.transmitting and r.requests & 0x6E == 0
    if what == "vox":
        r.speech = None
        r.passes(100)
        r.speech, r.spoken = np.tile(whistle(500, 48000) * 0.3, 40), 0
    else:
        r.switch(what, False), r.passes(5)
        assert alarm(r) == FINE and not r.transmitting
        r.switch(what)
    r.passes(30)
    assert alarm(r) == FINE and r.transmitting and r.word(GUARD) < 400


def test_every_limit_to_the_ms():
    """The count alone, because the longest is half an hour."""
    m = main_unit()
    for minutes in LIMITS:
        m.write(FRAME + 0x58, config(10, minutes)), m.write(0x20005AE8, b"\0"), m.call("allowed", 0), tick(m)
        assert m.call("allowed", 0x02) == 0x02
        m.write(0x20005AE8, b"\1")
        first = {}
        ends = (minutes or 40) * 60 * SECOND
        m.write(GUARD, struct.pack("<I", ends - 11 * SECOND))
        for ms in range(1, 12 * SECOND):
            m.call("stuck_contacts", 0, 3)
            first.setdefault(alarm(m), ms)
        assert first == ({FINE: 1, SOON: SECOND, UP: 11 * SECOND} if minutes else {FINE: 1})
        assert m.call("allowed", 0x7E) == (0x10 if minutes else 0x7E)


def test_a_minute_takes_a_minute():
    m = main_unit()
    m.write(FRAME + 0x58, config(10, 1)), tick(m)
    m.call("allowed", 0x02), m.write(0x20005AE8, b"\1")
    for _ in range(60 * SECOND - 1):
        m.call("stuck_contacts", 0, 3)
    assert alarm(m) == SOON
    m.call("stuck_contacts", 0, 3)
    assert alarm(m) == UP


def test_every_over_starts_from_zero():
    r = talking("key")
    set_air(r, 55)
    r.switch("key", False), r.passes(10)
    assert not r.transmitting and r.word(GUARD) == 0
    r.switch("key"), r.passes(30)
    assert r.transmitting and r.word(GUARD) < 400


def test_only_time_on_the_air_counts():
    r = talking("key")
    r.switch("band"), r.passes(20)
    assert not r.transmitting and r.word(GUARD) == 0
    r.switch("band", False), r.passes(30)
    assert r.transmitting and r.word(GUARD) < 400


def test_cw_does_not_count():
    """A long over with a slow QSK keeps the transmitter on between the words, and no contact is closed for long."""
    r = station(mode=4, freq=14_025_000)
    r.settings[0x58:0x5C] = struct.pack("<I", config(10, 1))
    r.settings[0x33] = 10
    for _ in range(12):
        r.paddle = 1
        r.passes(10)
        r.paddle = 0
        r.passes(10)
        assert r.word(GUARD) == 0
    assert r.transmitting


def test_cw_in_between_does_not_free_the_socket():
    """After CW stock does not look at the socket for nine passes of its main loop."""
    r = talking("socket")
    set_air(r, 60), r.passes(20)
    assert alarm(r) == UP and not r.transmitting
    r.settings[9] = 4
    r.passes(20)
    seen, on = set(), []
    for n in range(150):
        r.paddle = PTT | (n < 10)
        r.passes(1)
        seen.add(alarm(r)), on.append(r.transmitting)
    assert seen == {UP} and any(on[:20]) and not any(on[-50:]) and r.requests & 4 == 0


def test_a_voice_message_is_not_cut(recorded):  # noqa: F811
    r = station()
    r.write(SECTORS, recorded)
    r.settings[0x58:0x5C] = struct.pack("<I", config(10, 1))
    r.passes(5)
    r.say(SEND), r.passes(20)
    assert r.transmitting and 0 < r.word(GUARD) < 400
    r.until(lambda: not r.answer[3])
    r.passes(20)
    assert r.word(GUARD) == 0 and alarm(r) == FINE


class Clock:
    """The head's half ms, which the settings wait for."""
    def run(self, ms):
        for _ in range(ms):
            self.head.write(TICKS, 2 * self.now)
            super().run(1)


class Units(Clock, Both):
    pass


class Pair(Clock, Radio):
    pass


# ---- the head ----

def told_by(d):
    d.told = []
    d.h.u.hook_add(UC_HOOK_CODE, lambda uc, *_: d.told.append((d.h.text(uc.reg_read(UC_ARM_REG_R1)),
                   d.h.text(uc.reg_read(UC_ARM_REG_R2)).replace("%d", str(uc.reg_read(UC_ARM_REG_R3))))), begin=0x08009A54, end=0x08009A54)
    d.now = d.h.word(TICKS)
    return d


def goes_on(d, seconds, state=FINE, step=0.05):
    """The time passes, with this in the main unit's frames."""
    d.h.write(0x20005680, d.h.word(0x20005680) & ~(3 << 28) | state << 28)
    d.least = 1 << 30                                            # of the time that a window had left
    for _ in range(round(seconds / step)):
        d.now += int(2000 * step)
        d.h.write(TICKS, d.now)
        d.h.write(POPUP_TIME, max(d.h.word(POPUP_TIME) - int(2000 * step), 0))
        d.h.call(0x0800D2B8)
        d.least = min(d.least, d.h.word(POPUP_TIME))


@pytest.fixture
def d():
    d = told_by(desk())
    goes_on(d, 0.5)
    d.told.clear()
    return d


def ptt(d, down):
    d.h.write(Head.KEYS, MIC_KEY * down)


def sends(d):
    """PTT in the word that goes to the main unit, and what the head itself thinks."""
    on = bool(d.h.read(SETTINGS + 0x24, 1)[0] & 0x80)
    assert d.h.read(ON_AIR, 1)[0] == on
    return on


def window(d):
    d.h.call(0x0800D2B8)
    return bool(d.h.read(POPUP_SHOWN, 1)[0] and d.h.word(POPUP_TIME))


def test_the_window_of_a_stuck_key(d):
    before = d.h.lcd.copy()
    goes_on(d, 1, KEY)
    assert d.told == [("KEY", "STUCK")] and window(d) and d.h.word(DIAL_FUNCTION) == 0
    y, x = np.nonzero(d.h.lcd != before)
    assert x.min() >= 106 and y.min() >= 23 and y.max() <= 50    # where stock has all of its windows
    goes_on(d, 5, KEY)
    assert not window(d) and (d.h.lcd == before).all()
    goes_on(d, 23, KEY)
    assert len(d.told) == 1
    goes_on(d, 3, KEY)
    assert len(d.told) == 2                                      # again after half a minute
    goes_on(d, 40)
    assert len(d.told) == 2 and not window(d)
    goes_on(d, 1, KEY)
    assert len(d.told) == 3


def test_it_waits_until_other_windows_are_gone(d):
    d.press(0x84)                                                # POW
    titles = [title for title, _ in d.told]
    goes_on(d, 0.5, KEY)
    assert titles == ["POWER"] and len(d.told) == 1 and d.h.word(DIAL_FUNCTION) == 1
    d.h.write(POPUP_TIME, 0)
    goes_on(d, 0.5, KEY)
    assert d.told[-1] == ("KEY", "STUCK")


def test_it_counts_down_and_stops(d):
    ptt(d, 1), goes_on(d, 2)
    assert sends(d) and d.told == []
    d.h.write(NEWER + 5, b"\2")                                  # 1 min
    goes_on(d, 9.9, SOON)
    assert d.told == [("TX LIMIT", f"{s} s") for s in range(10, 0, -1)] and sends(d) and window(d)
    goes_on(d, 2, SOON)
    assert d.told[-1] == ("TX LIMIT", "1 s") and len(d.told) == 10             # the two clocks do not agree
    d.told.clear()
    goes_on(d, 0.2, UP)
    assert d.told == [("TX LIMIT", "STOPPED")] and not sends(d)
    for state in UP, FINE:                                       # the main unit forgets it as soon as the head has let go
        goes_on(d, 10, state)
        assert window(d) and not sends(d) and set(d.told) == {("TX LIMIT", "STOPPED")}
        assert d.least > 500                                     # opened again before stock closes it, so it does not flicker
    ptt(d, 0), goes_on(d, 0.2)
    assert not window(d) and not sends(d)
    d.told.clear()
    ptt(d, 1), goes_on(d, 5)
    assert sends(d) and d.told == []


def test_the_countdown_does_not_wait_for_another_window(d):
    ptt(d, 1), goes_on(d, 1)
    d.press(0x84 | MIC_KEY), d.h.write(DIAL_FUNCTION, b"\1"), d.h.write(POPUP_SHOWN, b"\1"), d.h.write(POPUP_TIME, 8000)
    d.told.clear()
    goes_on(d, 0.2, SOON)
    assert d.told == [("TX LIMIT", "10 s")] and d.h.word(DIAL_FUNCTION) == 0


def test_letting_go_in_time_closes_it(d):
    ptt(d, 1), goes_on(d, 1), goes_on(d, 5, SOON)
    before = len(d.told)
    ptt(d, 0), goes_on(d, 0.2)
    assert before == 5 and len(d.told) == before and not window(d) and not sends(d)


def test_cat_has_to_ask_again(d):
    d.h.write(CAT, b"\1"), goes_on(d, 1)
    assert sends(d)
    goes_on(d, 0.2, UP)
    assert not sends(d) and d.h.read(CAT, 1) == b"\0"
    goes_on(d, 1)
    assert not sends(d) and not window(d)
    d.h.write(CAT, b"\1"), goes_on(d, 1)
    assert sends(d)


def test_the_socket_or_vox_was_it(d):
    """Then PTT does not help either, until all of them are off."""
    goes_on(d, 5, UP)
    ptt(d, 1), goes_on(d, 1, UP)
    assert not sends(d) and window(d)
    goes_on(d, 1, FINE)
    assert not sends(d)
    ptt(d, 0), goes_on(d, 0.2), ptt(d, 1), goes_on(d, 0.2)
    assert sends(d)


@pytest.mark.parametrize("saved,sends_it", ((0, False), (255, False), (3, False), (1, True)))
def test_ptt_down_at_power_on(saved, sends_it):
    d = told_by(desk())
    d.h.write(TOLD, bytes(4)), d.h.write(NEWER + 4, bytes([saved]))
    ptt(d, 1), goes_on(d, 20)
    assert sends(d) == sends_it and d.told == [("PTT", "STUCK")] * (not sends_it)
    ptt(d, 0), goes_on(d, 0.2), ptt(d, 1), goes_on(d, 0.2)
    assert sends(d)


@pytest.mark.parametrize("on_air", (0, 1 << 30))
def test_stock_has_no_use_for_the_two_bits(on_air):
    """Its head does the same with and without them, and its main unit never sets them."""
    seen = []
    for bits in range(4):
        d = Desk("head")
        for key in 0, 0x28, 0, MIC_KEY, 0, 0x84, 0, 0x101, 0:
            d.h.write(0x20005680, on_air | bits << 28), d.h.write(Head.KEYS, key), d.passes(12)
        d.h.write(0x20005680, b"\0" * 4)
        seen.append((d.h.read(0x20000000, 0xB000), d.h.lcd.tobytes()))
    assert seen[1:] == seen[:1] * 3
    r = station(names=("main",))
    for what in "key", "socket", "left", "band":
        r.switch(what), r.passes(20)
        assert r.word(REPLY) & 0x3FFFFFFF == 0
        r.switch(what, False), r.passes(20)
        assert r.word(REPLY) & 0x3FFFFFFF == 0


def test_other_keys_go_on_while_ptt_is_ignored(d):
    ptt(d, 1), goes_on(d, 1), goes_on(d, 1, UP), goes_on(d, 5)
    mode = d.h.read(SETTINGS + 9, 1)
    d.h.write(Head.KEYS, MIC_KEY | 0x28), d.passes(3), d.h.write(Head.KEYS, MIC_KEY), d.passes(3)
    assert d.h.read(SETTINGS + 9, 1) != mode and not sends(d)


def test_in_cw_focus():
    """It has all windows as cards of its own."""
    f = told_by(Focus())
    goes_on(f, 0.5)
    before = f.h.lcd.copy()
    goes_on(f, 1, KEY)
    assert f.told == [("KEY", "STUCK")] and (f.h.lcd != before).any()


@pytest.mark.parametrize("stuck", range(6))
@pytest.mark.parametrize("limit", range(9))
def test_what_the_head_sends(stuck, limit):
    h = Head(*HEAD)
    h.write(NEWER + 4, bytes([stuck + 1, limit + 1])), h.write(TICKS, 7 * 64)
    assert h.call("quick_word") == config(STUCK[stuck], LIMITS[limit])
    h.write(TICKS, 0)
    assert h.call("quick_word") == 0


# ---- all of both units ----

def test_ptt_from_the_microphone_to_the_antenna():
    b = Units()
    head, main = b.head, b.main
    head.write(NEWER + 5, b"\2"), head.write(SETTINGS + 0x2C, b"\x14")
    b.run(800)
    head.write(Head.KEYS, MIC_KEY)
    b.run(500)
    assert main.transmitting and 300 < main.word(GUARD) < 600
    set_air(main, 59)
    b.run(300)
    assert main.transmitting and alarm(main) == SOON
    b.run(1000)
    assert not main.transmitting and not head.read(SETTINGS + 0x24, 1)[0] & 0x80 and alarm(main) == FINE
    b.run(1500)                                                  # the key is still down
    assert not main.transmitting and main.word(GUARD) == 0
    head.write(Head.KEYS, 0)
    b.run(200)
    head.write(Head.KEYS, MIC_KEY)
    b.run(300)
    assert main.transmitting
    head.write(Head.KEYS, 0)
    b.run(200)
    assert not main.transmitting


def test_the_same_in_the_middle_of_taking_over_from_a_message():
    b = Units()
    head, main = b.head, b.main
    main.record(SPEECH[:33600], 1)
    head.write(NEWER + 5, b"\2")
    b.run(800)
    b.press(0x28, 1150), b.run(300)
    assert main.transmitting
    head.write(Head.KEYS, MIC_KEY)
    b.run(500)
    assert main.transmitting and main.requests & 0x40
    set_air(main, 59.9)
    b.run(1000)
    assert not main.transmitting and alarm(main) == FINE
    b.run(1000)
    assert not main.transmitting
    head.write(Head.KEYS, 0)
    b.run(200)
    b.press(MIC_KEY, 300)
    assert not main.transmitting
