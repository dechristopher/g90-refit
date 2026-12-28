"""How soon the receiver is back after CW, and what the relay of the antenna needs: BK Delay with a real 0, RX Delay, and the wait before the first
element. Main loop, timer and audio interrupt of the main unit in step, then the head, then both."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_HOOK_MEM_WRITE
from test_carrier import Keyed
from test_carrier import radio as cw_radio
from test_cwvolume import KEY, popup
from test_keyer import FRAME, MAIN, PLAY, Radio as Link, main_unit, tick
from test_menu import CLOSE, MORE, desk, go, knob, marked
from test_settle import AUTO, CW, JOLTS, MUTED, USB, level, smooth
from test_volume import Knob

QUICK, GPIOD_SET, TIMER, CONFIG = 0x2000DC0C, 0x40020C18, 0x0800ADD8, 16
DELAYS = 53, 20, 25, 30, 35, 40, 45                              # ms, by what is saved and sent
CLOSES = 5 * 1.071                                               # ms that the relay may take; here the radio's timer has 1000 Hz, not 1071
saved = {}


def config(real_zero=False, delay=0):
    return CONFIG << 24 | (int(real_zero) | delay << 1) << 10


class Quick(Keyed):
    def block(self):
        super().block()
        raw = np.frombuffer(self.read(self.BUFFERS[0], 256), "<u4")
        speaker = (raw >> 16 | raw << 16).astype("<u4").view("<i4").reshape(-1, 2)[:, 1] / 2**31
        self.log.append((self.at / 48, self.transmitting, self.word(MUTED), 10 ** (self.amplifier(0x13) / 20) * speaker,
                         struct.unpack("<b", self.read(0x2000D7F0, 1))[0]))


def radio(names=MAIN, straight=False, wpm=20, hang=0, real_zero=False, delay=0, mode=CW, zoom=0):
    """Receiving, with these settings. hang: as stock keeps it, in tenths of a second."""
    if (names, mode) not in saved:
        r = saved[names, mode] = cw_radio(names, mode)
        r.__class__ = Quick
        if mode == CW:                                           # the power control has settled
            r.key(12, 12, 3)
            r.sent = None
            r.passes(30)
            r.saved = r.read(0x20000000, 0x30000), r.u.context_save(), bytes(r.settings)
    r = saved[names, mode]
    r.write(0x20000000, r.saved[0]), r.u.context_restore(r.saved[1])
    s = r.settings
    s[:] = r.saved[2]
    r.noise = np.random.default_rng(1)
    r.half, r.log, r.sent, r.volts, r.jolt, r.stations, r.paddle = 0, [], None, 0, None, [], 0
    s[0x33], s[0x3C], s[0x3D] = hang, wpm, s[0x3D] & ~3 | (not straight)
    if names == MAIN and (real_zero or delay):
        struct.pack_into("<I", s, 0x58, zoom | config(real_zero, delay))
        r.passes(2)
    struct.pack_into("<I", s, 0x58, zoom)
    r.passes(4)
    return r


def play(r, marks, ms, a_pass=10, left=1):
    """Closes the key, or this paddle, from and to these ms. Returns when the key, the relay and what is sent change, and what is heard."""
    start, now, rows, relay, stock = r.at / 48, 0, [], [], r.interrupt
    r.mic, r.position, r.sent, r.log = np.zeros(1 << 18), 0, [], []

    def interrupt(at, *rest):
        nonlocal now
        if at != TIMER:
            return stock(at, *rest)
        r.paddle = left if any(a <= now < b for a, b in marks) else 0
        stock(at, *rest)
        now += 1
        rows.append((r.word(0x20004B58) != 0, r.transmitting))

    hook = r.u.hook_add(UC_HOOK_MEM_WRITE, lambda uc, _, at, size, value, __: relay.append((now, value)), begin=GPIOD_SET, end=GPIOD_SET)
    r.interrupt = interrupt
    try:
        while now < ms:
            r.passes(1, a_pass)
    finally:
        del r.interrupt
        r.u.hook_del(hook)
    out = lambda: 0
    out.key, out.on_air = (edges(np.array(x), 1) for x in zip(*rows))
    out.relay = [(t, int(v == 1)) for t, v in relay if v in (1, 1 << 16)]
    out.envelope = np.concatenate([np.abs(z) for z, _, _ in r.sent])
    out.sent = edges(out.envelope > 0.4 * out.envelope.max(), 48) if out.envelope.any() else []
    out.muted = np.array([row[2] for row in r.log])
    out.times = np.array([row[0] for row in r.log]) - start
    return out


def edges(x, rate):
    """[(ms, 1 or 0)]"""
    x = np.concatenate([[0], x.astype(int), [0]])
    at = np.flatnonzero(np.diff(x))
    return [(i / rate, int(x[i + 1])) for i in at if i < len(x) - 2]


def lengths(changes):
    return np.diff([t for t, _ in changes])


def keyed(n=4, dit=60, first=20, gap=None):
    """n dits of a straight key"""
    return [(first + i * (dit + (gap or dit)), first + i * (dit + (gap or dit)) + dit) for i in range(n)]


# ---- the transmitter ----

@pytest.mark.parametrize("a_pass", (3, 10, 25, 40))              # ms for the main loop to go round
@pytest.mark.parametrize("straight,real_zero", ((True, False), (True, True), (False, True)))
def test_the_first_element_waits_for_the_relay_and_is_as_long_as_the_others(straight, real_zero, a_pass):
    """And everything that belongs to it comes as much later, so that no length changes."""
    r = radio(straight=straight, real_zero=real_zero)
    seen = play(r, keyed(3) if straight else [(20, 340)], 700, a_pass)
    closed, = [t for t, on in seen.relay if on][:1]
    assert seen.sent[0][0] - closed >= CLOSES
    assert len(seen.sent) == len(seen.key)
    assert np.allclose(lengths(seen.sent)[::2], lengths(seen.key)[::2], atol=0.8)
    if not straight:                                             # it stays on air between them
        assert np.allclose(lengths(seen.sent), lengths(seen.key), atol=0.8)


@pytest.mark.parametrize("a_pass", (3, 7, 10, 13))
def test_the_rhythm_is_kept_when_each_dit_is_a_transmission_of_its_own(a_pass):
    """The main loop switches over sooner or later, by a pass. That goes into the time before the first one, and not into the gaps."""
    seen = play(radio(straight=True, real_zero=True), keyed(9, 60, gap=61), 1300, a_pass)
    assert len([t for t, on in seen.on_air if on]) == 9 and len(seen.sent) == 18
    longer = lengths(seen.sent)[1::2] - 61
    assert longer.min() > -2 and longer.clip(0).sum() < a_pass + 2


@pytest.mark.parametrize("dit,gap", ((35, 45), (30, 38)))
def test_quick_dits_from_a_bug_do_not_come_twice(dit, gap):
    """The next transmission starts while the last dit is not 64 ms ago, which is how far back it looks."""
    seen = play(radio(straight=True, real_zero=True), keyed(6, dit, gap=gap), 700, 3)
    assert len([t for t, on in seen.on_air if on]) == 6 and len(seen.sent) == 12
    assert np.allclose(lengths(seen.sent)[::2], dit, atol=1)


def test_with_the_microphone_key_down_a_key_that_was_only_practising_is_not_late():
    """Break-in off, the key is held, and then PTT."""
    m = main_unit(mode=0, qsk=0, debounce=0)
    m.write(FRAME + 0x58, struct.pack("<I", 5 << 6))
    m.paddle, late = 1, []
    for ms in range(150):
        if ms == 100:
            m.write(0x2000BCB0, b"\1"), m.write(0x20005AE8, b"\1")  # and stock leaves bit 30 of the reply alone, as this is the microphone's key
        tick(m)
        late.append(m.word(QUICK) != 0)
    assert 105 <= late.index(True) <= 116


def test_the_key_waits_until_the_radio_has_switched_over_and_not_when_it_is_about_to():
    """The main loop says first that someone wants to transmit, some ms later that it has switched; and first that nobody does any more."""
    m = main_unit(mode=0, qsk=0, debounce=0)
    m.write(FRAME + 0x58, struct.pack("<I", 5 << 6))
    m.paddle, sent = 1, []
    for ms in range(200):
        m.write(0x2000BCB0, bytes([50 <= ms < 150])), m.write(0x20005AE8, bytes([80 <= ms < 170]))
        tick(m)
        sent.append(m.word(QUICK) != 0)
    assert 80 + CLOSES - 1 <= sent.index(True) <= 100 and all(sent[100:149]) and not any(sent[151:])


def test_one_that_was_very_late_is_forgotten():
    r = radio(straight=True, real_zero=True)
    play(r, keyed(1), 160, 45)
    seen = play(r, [*keyed(3), *keyed(3, first=900)], 1500, 5)
    waits = [a - b for (a, on), (b, _) in zip(seen.sent, seen.key) if on]
    assert min(waits[:3]) > 24 and max(waits[3:]) < 16


def test_stock_does_not_wait_and_makes_it_shorter():
    seen = play(radio(("main",), straight=True), keyed(3), 700, 25)
    closed = seen.relay[0][0]
    assert seen.sent[0][0] - closed < CLOSES and lengths(seen.sent)[0] < 55


@pytest.mark.parametrize("wpm", (12, 20, 28, 45))
@pytest.mark.parametrize("straight", (True, False))
def test_the_end_of_an_element_is_never_cut_off(straight, wpm):
    """With a real 0 the transmitter goes off as soon as it may. By then the last edge has gone out, as round as all others."""
    dit = round(1200 / wpm)
    r = radio(straight=straight, wpm=wpm, real_zero=True)
    seen = play(r, keyed(2, dit) if straight else [(20, 20 + dit // 2)], 420, 7)
    off = [t for t, on in seen.on_air if not on]
    down = [t for t, on in seen.sent if not on]
    x = seen.envelope
    assert np.abs(np.diff(x)).max() < 0.011 * x.max()            # no step anywhere: the edges take 4 ms or more
    assert len(off) and all(min(abs(o - d) for d in down) > 3 for o in off) and x[-1] == 0


@pytest.mark.parametrize("straight", (True, False))
@pytest.mark.parametrize("hang", (0, 1, 3))
def test_without_the_new_settings_the_receiver_is_back_when_stocks_is(straight, hang):
    marks = keyed(3) if straight else [(20, 60)]
    ours, stock = (play(radio(n, straight, hang=hang), marks, 900) for n in (MAIN, ("main",)))
    late = 5 if straight else 0                                  # the debounce time of our straight key
    for x, y in ((ours.on_air, stock.on_air), (ours.relay, stock.relay)):
        assert [on for _, on in x] == [on for _, on in y]
        assert np.allclose([t for t, _ in x], [t for t, _ in y], atol=late + 5)
    assert (ours.muted[ours.muted > 0].max(), stock.muted.max()) == (79, 79)


def heard_again(r, *a, **kw):
    """ms from the end of the last element at the key until there is sound."""
    seen = play(r, *a, **kw)
    return seen.times[np.flatnonzero(seen.muted)[-1]] - seen.key[-1][0]


@pytest.mark.parametrize("straight,wpm,most", ((False, 20, (184, 144, 112)), (False, 30, (164, 124, 92)), (True, 20, (125, 92, 60))))
def test_how_soon_one_hears_again(straight, wpm, most):
    """Stock's 0, the real 0, and that with the shortest delay. With 5 ms for a pass of the main loop."""
    dit = 1200 // wpm
    marks = keyed(1, dit) if straight else [(20, 40)]
    ms = [heard_again(radio(straight=straight, wpm=wpm, real_zero=z, delay=d), marks, 420, 5) for z, d in ((0, 0), (1, 0), (1, 1))]
    assert all(m - 14 < x <= m for x, m in zip(ms, most)), ms


def test_practice_and_a_dead_band_send_nothing():
    for flag in (1 << 16, 1 << 17):                              # QSK; whether the band allows it
        r = radio(real_zero=True, delay=1)
        struct.pack_into("<I", r.settings, 0x24, struct.unpack_from("<I", r.settings, 0x24)[0] & ~flag)
        seen = play(r, [(20, 200)], 400)
        assert not seen.on_air and not seen.envelope.any() and bool(seen.key) == (flag == 1 << 16)


def test_what_was_not_sent_does_not_come_with_the_next_word():
    """The dial leaves the band while the key is down."""
    r = radio(straight=True, real_zero=True)
    play(r, [(20, 60)], 45)
    flags, = struct.unpack_from("<I", r.settings, 0x24)
    struct.pack_into("<I", r.settings, 0x24, flags & ~(3 << 16))
    assert not play(r, [(0, 100)], 300).sent[2:]
    struct.pack_into("<I", r.settings, 0x24, flags)
    seen = play(r, [(100, 160)], 300)
    assert len(seen.sent) == 2 and abs(lengths(seen.sent)[0] - 60) < 0.8


def test_a_transmitter_that_never_starts_is_not_waited_for():
    """The main loop does not switch over, whatever the reason: the keyer gives up what it has in 0.1 s."""
    m = main_unit(mode=0, hang=0, debounce=0)
    m.write(FRAME + 0x58, struct.pack("<I", 5 << 6 | config(True)))
    log = []
    for ms in range(300):
        m.paddle = int(20 <= ms < 60)
        log.append((tick(m), m.word(QUICK)))
    assert [key for (key, _), _ in log] == [int(20 <= ms < 60) for ms in range(300)]
    assert not any(late for _, late in log) and 60 < max(ms for ms, ((_, on), _) in enumerate(log) if on) < 160


# ---- the mute ----

@pytest.mark.parametrize("delay", range(8))
def test_rx_delay_is_for_what_comes_after_cw(delay):
    seen = play(radio(real_zero=True, delay=delay), [(20, 40)], 300)
    blocks = 79 if delay in (0, 7) else DELAYS[delay] * 3 // 2 - 1
    first = np.flatnonzero(np.diff(np.concatenate([[0], seen.muted])) > 0)
    assert list(seen.muted[first]) == [79, blocks]               # going to transmit it is always stock's


@pytest.mark.parametrize("mode", (USB, 6, 7))
def test_the_other_modes_keep_stocks_53_ms(mode):
    r = radio(mode=mode, delay=1, real_zero=True)
    flags, = struct.unpack_from("<I", r.settings, 0x24)
    r.log = []
    struct.pack_into("<I", r.settings, 0x24, flags | 0x80)
    r.passes(12)
    struct.pack_into("<I", r.settings, 0x24, flags)
    r.passes(12)
    muted = np.array([row[2] for row in r.log])
    assert list(muted[np.flatnonzero(np.diff(np.concatenate([[0], muted])) > 0)]) == [79, 79]


def after(delay, jolt, stations=(), agc=AUTO, zoom=0):
    """The level in dB above that of before, from the end of the mute, and all the readings of the meter from the end of transmitting."""
    r = radio(straight=True, delay=delay, real_zero=True, zoom=zoom)
    r.settings[0x0A] = agc
    r.stations = list(stations)
    r.passes(20)
    before, meter = level(r.log[-150:]), r.log[-1][4]
    r.paddle = 1
    r.passes(3)
    r.jolt, r.paddle = jolt, 0
    r.passes(40)
    off = max(n for n, row in enumerate(r.log) if row[1]) + 1
    on = off + [row[2] for row in r.log[off:]].index(0)
    t = np.array([row[0] - r.log[on][0] for row in r.log])
    picture = r.read(0x20018000, 0x9000), r.read(0x2000014C, 0x28), r.read(0x2002C504, 8 * 12)
    return t[on:], np.array([level([row]) - before for row in r.log[on:]]), [row[4] - meter for row in r.log[off:off + 400]], picture, on - off


@pytest.mark.parametrize("delay", (1, 3, 5))
@pytest.mark.parametrize("jolt", JOLTS)
def test_it_is_quiet_after_a_short_delay_too(delay, jolt):
    t, x, _, _, blocks = after(delay, JOLTS[jolt])
    assert blocks == DELAYS[delay] * 3 // 2 - 1
    assert smooth(t, x, 0, 200).max() < 6
    assert max(x[(t >= 0) & (t < 40)]) < 11                      # nor a click: single blocks of noise are louder than others


@pytest.mark.parametrize("jolt", ("none", "both"))
@pytest.mark.parametrize("hz", (400, 700))
def test_a_station_is_there_at_once(jolt, hz):
    t, x, _, _, _ = after(1, JOLTS[jolt], [(3e-4, hz)])
    assert np.abs(smooth(t, x, 10, 200)).max() < 5


@pytest.mark.parametrize("jolt", ("none", "both", "slow"))
def test_the_meter_the_picture_and_the_balance_do_not_know_about_it(jolt):
    """They leave out the first 53 ms as before, whatever is heard."""
    usual, short = (after(delay, JOLTS[jolt], [(3e-5, 700)], zoom=8) for delay in (0, 1))
    assert np.count_nonzero(np.frombuffer(usual[3][0], "<u4")) > 1000            # it is in use
    assert usual[2] == short[2] and usual[3] == short[3]


# ---- messages ----

@pytest.mark.parametrize("real_zero", (False, True))
def test_a_message_stays_on_air_between_its_dits(real_zero):
    """Stock's straight key, which plays it, would go off in every gap below 24 words a minute."""
    m = main_unit(wpm=15, hang=0)
    m.switches = True
    if real_zero:
        m.write(FRAME + 0x58, struct.pack("<I", config(True)))
        tick(m)
    text = [40, 51, 63]                                          # H S and the end
    log = []
    for ms in range(2600):
        m.write(FRAME + 0x58, struct.pack("<I", 1 << 29 | (31 << 24 if ms % 100 > 50 else sum(c << 6 * i for i, c in enumerate(text)) << 6)))
        log.append(tick(m))
    on = [b for _, b in log]
    assert sum(b > a for a, b in zip(on, on[1:])) <= 2 and sum(b > a for a, b in zip([k for k, _ in log], [k for k, _ in log][1:])) == 7


# ---- the frame ----

def test_the_settings_of_that_word_stay_while_these_are_in_it():
    """Notch, sidetone, Clean TX and the debounce time, in the main unit."""
    m = main_unit()
    word = 5 << 6 | 0x1234 << 10 | 2 << 24 | 1 << 26
    m.write(FRAME + 0x58, struct.pack("<I", word))
    for _ in range(3):
        tick(m)
    before = m.read(0x2000DB30, 0xDC)
    m.write(FRAME + 0x58, struct.pack("<I", 5 << 6 | config(True, 3)))
    tick(m)
    assert m.word(QUICK + 8) == 1 | 3 << 1
    m.write(FRAME + 0x58, struct.pack("<I", word))
    tick(m)
    assert m.word(QUICK + 8) == 1 | 3 << 1 and len(before) == 0xDC


def frames(link, ms=1200):
    link.wire.clear()
    seen = []
    keep = link.main.write

    def write(at, data):
        if at == FRAME:
            seen.append(struct.unpack_from("<I", data, 0x58)[0])
        keep(at, data)
    link.main.write = write
    try:
        for _ in range(ms):
            link.head.write(0x200055D4, struct.pack("<I", link.now))              # its clock, another interrupt
            link.run(1)
    finally:
        del link.main.write
    return seen


def test_from_the_head_to_the_main_unit():
    usual = 6 << 7 | 3 << 4                                      # stuck.h: 10 min and 10 s
    link = Link({1: ("CQ CQ CQ", 0)})
    seen = frames(link)
    ours = [w for w in seen if w >> 24 == CONFIG]
    assert 2 <= len(ours) <= 5 and len(seen) > 18 and all(w == config() | usual << 10 for w in ours) and link.main.word(QUICK + 8) == usual
    link.head.write(MORE, struct.pack("<H", 1 << 12 | 5 << 13))
    frames(link, 700)
    assert link.main.word(QUICK + 8) == 1 | 5 << 1 | usual
    link.head.write(PLAY + 4, b"\1")                             # the editor
    assert {w >> 24 for w in frames(link)[1:]} == {30}
    link.head.write(PLAY + 4, b"\0")
    link.hold(1)                                                 # and a message
    assert link.playing == 1 and all(w >> 29 for w in frames(link)[1:]) and link.main.word(QUICK + 8) == 1 | 5 << 1 | usual


# ---- the head ----

NAMES = ["0 ms", "50 ms", *(f"{n}00 ms" for n in range(1, 11))]


def values(d, name, *clicks):
    """What the menu shows after each turn of the filter knob."""
    return [marked(p) for p in d.system(go(name), *[knob(n) for n in clicks], CLOSE)[-len(clicks):]]


def test_the_menu():
    d = desk()
    raw = lambda: (d.h.read(SETTINGS + 0x33, 1)[0], d.h.read(MORE, 2))
    assert raw() == (2, b"\0\0")
    assert values(d, "BK Delay", -20, *[1] * 12) == [("BK Delay", name) for name in [*NAMES, NAMES[-1]]] and raw() == (10, b"\0\0")
    assert values(d, "BK Delay", -10) == [("BK Delay", "50 ms")] and raw() == (0, b"\0\0")
    assert values(d, "BK Delay", -1) == [("BK Delay", "0 ms")] and raw() == (0, b"\0\x10")
    assert values(d, "BK Delay", 1) == [("BK Delay", "50 ms")] and raw() == (0, b"\0\0")
    names = [("RX Delay", f"{ms} ms") for ms in (20, 25, 30, 35, 40, 45, 53)]
    assert values(d, "RX Delay", 1, -20, *[1] * 7) == [names[-1], *names, names[-1]] and raw() == (0, b"\0\0")     # 53: as never saved
    assert values(d, "RX Delay", -2) == [names[4]] and raw() == (0, b"\0\xa0")


def test_stocks_window_has_the_same_choices():
    """KEY five times, then the dial. Until something is turned nothing is changed."""
    d = Knob()
    for hang, more, n in ((0, 0, 1), (0, 0x10, 0), (2, 0, 3), (10, 0xE0, 11)):
        d.h.write(SETTINGS + 0x33, bytes([hang])), d.h.write(MORE + 1, bytes([more]))
        for _ in range(5):
            d.press(KEY)
        assert popup(d.h) == NAMES[n] and (d.h.read(SETTINGS + 0x33, 1)[0], d.h.read(MORE + 1, 1)[0]) == (hang, more)
        for clicks in (-1, -1, -20, 1, 1, 1, 20, -3):
            n = min(max(n + clicks, 0), 11)
            d.turn(clicks)
            assert popup(d.h) == NAMES[n], (hang, clicks)
            assert (d.h.read(SETTINGS + 0x33, 1)[0], d.h.read(MORE + 1, 1)[0]) == (max(n - 1, 0), more & 0xE0 | (n == 0) << 4)
        d.h.write(0x200071BC, bytes(4)), d.passes(20)
