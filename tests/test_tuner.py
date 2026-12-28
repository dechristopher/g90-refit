"""The antenna tuner: the main unit's own search with a simulated antenna, what stock does with the result, and TUNE on the head."""
import re
import struct

import numpy as np
import pytest
from antenna import Bench, Tuner, antenna, swr
from emu import ROOT, SETTINGS, UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R4, UC_ARM_REG_R8, UC_ARM_REG_R10, UC_ARM_REG_SP, UC_HOOK_CODE, Machine
from test_about import VERSION
from test_cwview import AMBER, GREEN, RED, Focus, card, whole
from test_keyer import MAIN
from test_menu import desk

FRAME, RELAYS, REPLY, RESULT = 0x2000D968, 0x20001ED0, 0x2000D7F0, 0x2000D680
SEARCH = 0x2000F000                                              # struct search: 64 readings, 64 lines, two times 256 parts, and then:
COUNT, ANTENNA = SEARCH + 64 * (12 + 32) + 512, SEARCH + 64 * (12 + 32) + 512 + 12
SETTING, IN = 0x80FFFF, 1 << 22
POWER_UP = 0x40010808, b"\4"                                     # the POWER key is not down, which would end TUNE
WAY = SETTINGS + 0x24                                            # the head's flags: 0x20 tuner in, 0x80 PTT, 0x2000 tune
RADIOS = {}


class Radio(Bench):
    """A main unit that is asked to tune, with what it has saved for each 100 kHz."""

    def __init__(self, *patches):
        super().__init__(Machine(*(patches or MAIN)))
        m, self.saved, self.written, self.stocks = self.m, {}, [], 0
        m.stub(0x0800EAC4, 0x0800EAC4, lambda to, count, n, *_: m.write(to, self.saved.get(n, b"\xff\xff\xff")))               # the EEPROM
        m.stub(0x0800EAD4, 0x0800EAD4, lambda data, count, n, *_: self.written.append(n) or self.saved.update({n: m.read(data, 3)}))
        m.u.hook_add(UC_HOOK_CODE, lambda *_: setattr(self, "stocks", self.stocks + 1), begin=0x0800DEB0, end=0x0800DEB0)

    def tune(self, hz, impedance, before=0x2345, supply=True, **kw):
        """What the main loop gets. Then .word is what the relays have, .true the SWR that there really is, .stocks how often stock's search ran."""
        parts = {k: kw.pop(k) for k in ("coils", "capacitors", "leak", "tolerance") if k in kw}
        self.m.write(FRAME, bytes(96)), self.m.write(FRAME + 4, struct.pack("<I", int(hz)))
        self.m.write(RELAYS, 0x2A0000 | IN | before)
        self.connect(Tuner(int(hz), impedance, seed=kw.get("seed", 1), **parts), supply=supply, **kw)
        self.stocks = 0
        returned = self.m.call("tune")
        self.word = self.m.word(RELAYS)
        assert self.word >> 16 & 0x7F == 0x6A                    # the band filter is not touched, and the tuner is in
        assert self.m.read(RESULT + 4, 3) == bytes(self.at)      # stock saves that
        self.true = swr(self.tuner.reflection(self.word))
        return returned

    @property
    def at(self):
        return self.word & 255, self.word >> 8 & 255, self.word >> 23 & 1

    @property
    def readings(self):
        return self.m.word(COUNT)

    def save(self, hz, coils, capacitors, side):
        self.saved[(int(hz) - 500_000) // 100_000] = bytes([coils, capacitors, 0xA0 | side])


def radio(*patches, fresh=False):
    """The same one for all tests, or a new one."""
    if fresh:
        return Radio(*patches)
    r = RADIOS.get(patches) or RADIOS.setdefault(patches, Radio(*patches))
    r.saved.clear(), r.written.clear()
    return r


def some_antennas(count, seed, low=0.1, high=0.8):
    random = np.random.default_rng(seed)
    bands = [3.6e6, 5.35e6, 7.1e6, 10.1e6, 14.1e6, 18.1e6, 21.1e6, 24.9e6, 28.3e6]
    return [(bands[random.integers(9)], antenna(random.uniform(low, high), random.uniform(0, 360))) for _ in range(count)]


# ---- the search ----

RADIO_KINDS = {"as measured": ({}, 0.03), "parts a bit off": (dict(tolerance=0.08), 0.08), "larger coils": (dict(coils=1.2, capacitors=0.85), 0.14),
               "larger capacitors": (dict(coils=0.85, capacitors=1.15), 0.14),
               "better sensors": (dict(leak=0), 0.2), "worse sensors": (dict(leak=1.5), 0.2),
               "slow relays": (dict(slowest=11), 0.03), "noise": (dict(noise=3), 0.06), "late power": (dict(late=150), 0.03)}


@pytest.mark.parametrize("kind", RADIO_KINDS)
def test_it_finds_nearly_the_best_there_is(kind):
    """Not only what the sensors take for a match, which is all below 1.5 or so. In a sixth of a second."""
    r, times, off, (what, most) = radio(), [], [], RADIO_KINDS[kind]
    for i, (hz, z) in enumerate(some_antennas(16, 7)):
        assert r.tune(hz, z, seed=i, **what) == 1
        off.append(r.tuner.reflection(r.word) - r.tuner.best())
        times.append(r.ms)
    assert np.median(off) < most / 2 and np.quantile(off, 0.9) < most, (kind, np.round(off, 2))
    assert np.median(times) < (300 if kind == "late power" else 170) and max(times) < 400, (kind, times)


@pytest.mark.parametrize("hz", Tuner.ANTENNAS)
def test_the_antennas_of_the_log(hz):
    """Those of the day when the radio was measured. V1.127 needed 0.4 to 0.6 s for three of them, and ended at 1.1 to 1.5."""
    r = radio()
    assert r.tune(hz, antenna(Tuner.ANTENNAS[hz])) == 1
    assert r.ms < 170 and r.readings <= 8 and r.true < swr(r.tuner.best()) + 0.06 and not r.stocks
    found = complex(*struct.unpack("<2f", r.m.read(ANTENNA, 8)))
    assert abs(found - Tuner.ANTENNAS[hz]) < 0.03


def test_it_is_faster_and_better_than_stock():
    r, ours, stock = radio(), [], []
    for i, (hz, z) in enumerate(some_antennas(6, 12, 0.3, 0.7)):
        r.tune(hz, z, seed=i), ours.append((r.ms, r.true, r.moves))
        r.connect(r.tuner, seed=i)
        r.wait(100)                                              # it has the power already
        assert r.m.call(0x0800DEB0) == 1
        stock.append((r.ms, swr(r.tuner.reflection(r.m.word(RELAYS))), r.moves))
    assert all(a[0] < b[0] / 5 and a[1] < b[1] + 0.03 for a, b in zip(ours, stock))
    assert sum(a[2] for a in ours) < sum(b[2] for b in stock) / 5 and np.median([a[1] for a in ours]) < np.median([b[1] for b in stock]) - 0.05


def test_parts_that_are_quite_different():
    """1.6 and 0.7 times what we think: then it calculates with others. 2.5 and 0.4 times: then small steps help, and stock's search hardly has to."""
    r, off, by_stock = radio(), [], 0
    for i, (hz, z) in enumerate(some_antennas(20, 21)):
        r.tune(hz, z, seed=i, coils=1.6, capacitors=0.7)
        off.append(r.tuner.reflection(r.word) - r.tuner.best())
    assert np.median(off) < 0.05, np.round(off, 2)
    for i, (hz, z) in enumerate(some_antennas(20, 21)):
        assert r.tune(hz, z, seed=i, coils=2.5, capacitors=0.4) == 1
        by_stock += r.stocks
    assert by_stock <= 3


def test_nothing_to_do():
    """A good antenna on a low band. Higher up, what is in the tuner without any part of it spoils that, and has to be made up for."""
    r = radio()
    assert r.tune(3.6e6, 52 + 1j) == 1 and r.at == (0, 0, 0)
    assert r.readings == 5 and 130 <= r.ms < 200                 # the head has to see that it tunes
    assert r.tune(21.1e6, 52 + 1j) == 1
    assert r.at != (0, 0, 0) and swr(r.tuner.reflection(IN)) > 1.4 and r.true < 1.1


def test_what_is_saved_comes_first():
    """And stays, if no other one is clearly better: then no relay moves for nothing."""
    r, hz = radio(), 7.1e6
    r.tune(hz, 40 - 55j)
    coils, capacitors, side = r.at
    r.save(hz, coils, capacitors, side)
    assert r.tune(hz, 40 - 55j) == 1 and r.at == (coils, capacitors, side)
    assert r.readings == 6 and r.true < 1.1 and r.words[1][1] & SETTING == r.word & SETTING
    r.save(hz, coils + 1, capacitors, side)
    assert r.tune(hz, 40 - 55j) == 1 and r.at == (coils + 1, capacitors, side) and r.true < 1.15
    assert r.tune(hz, 47 - 90j) == 1                             # the wire hangs lower: the sensors would still take it for a match
    assert r.at != (coils + 1, capacitors, side) and r.true < 1.1
    r.saved[(7_100_000 - 500_000) // 100_000] = bytes([255, 255, 0x5F])                    # that is not a tuning
    assert r.tune(hz, 40 - 55j) == 1 and r.at == (coils, capacitors, side) and r.readings == len(r.words)


@pytest.mark.parametrize("before", (0, 0x2345, 0x80FF01))
def test_no_antenna(before):
    """Stock saves whatever it has then. Now everything stays as it was."""
    r = radio()
    assert r.tune(14.1e6, 1e6 + 0j, before) == 3 and r.word & SETTING == before and r.ms < 250 and not r.stocks
    r.connect(r.tuner)
    assert r.m.call(0x0800DEB0) == 1 and r.ms > 5000


def test_no_power():
    r = radio()
    assert r.tune(14.1e6, 75 + 0j, supply=False) == 3
    assert r.word & SETTING == 0x2345 and r.ms < 800 and len(r.words) == 2 and r.readings == 0


def test_the_power_goes_away_meanwhile():
    """POWER is let go, for example, or the supply sags. Three readings without any, and it gives up."""
    r = radio()
    r.tune(21.1e6, 30 + 90j)
    end = r.ms
    here = r.m.u.hook_add(UC_HOOK_CODE, lambda *_: setattr(r, "supply", len(r.words) < 6), begin=0x080073F6, end=0x080073F6)
    got = r.tune(21.1e6, 30 + 90j)
    r.m.u.hook_del(here)
    assert got == 3 and r.word & SETTING == 0x2345 and r.ms < end + 150 and not r.stocks


def test_stocks_search_has_a_go_if_ours_is_not_good_enough():
    """Above 1.6, and only if the calculation does not work out: here most of the parts are quite different. And only once: the next time what is
    saved is the better one of both already."""
    r, tried = radio(), 0
    for i, (hz, z) in enumerate(some_antennas(24, 33, 0.6, 0.85)):
        returned = r.tune(hz, z, seed=i, coils=3, capacitors=0.35)
        assert returned in (1, 3) and r.stocks in (0, 1) and (r.ms > 1000) == r.stocks
        if r.stocks and returned == 1 and r.true < 2.3:
            tried += 1
            r.save(hz, *r.at)
            assert r.tune(hz, z, seed=i, coils=3, capacitors=0.35) == 1 and not r.stocks
            r.saved.clear()
    assert tried


def told(r):
    """What the meter has from the tuner, until something else is sent."""
    shown, _, _, kept = struct.unpack("<2f2I", r.m.read(0x2000EFF0, 16))
    assert kept == 3000 | 1 << 16
    return shown - 0.034


def test_it_tells_the_swr_of_its_match():
    """The real one, within 0.1, though the sensors see nothing of it."""
    r, off = radio(), []
    for hz, z in some_antennas(12, 21):
        assert r.tune(hz, z) == 1
        off.append(told(r) - r.true)
    assert max(map(abs, off)) < 0.1, off


def test_it_tells_what_the_best_would_be_without_a_match():
    r = radio()
    assert r.tune(3_600_000, 1.5 - 900j) == 3 and told(r) > 3
    assert r.tune(7_100_000, 80 + 20j, supply=False) == 3 and told(r) == pytest.approx(1)              # 1.0 and no match: there was no power


def test_no_way_to_match_it():
    """What the calculation says that no setting can do, stock's search cannot do either."""
    r = radio()
    for hz, z in (3.6e6, 1e6 + 0j), (1.84e6, 5 - 400j), (14.1e6, 1e6 + 0j), (28.3e6, 1e6 + 0j):
        assert r.tune(hz, z) == 3 and r.ms < 250 and not r.stocks


def test_the_better_one_of_both_counts():
    """Parts that are all more than twice as large, and three antennas for which that is too much for ours."""
    r = radio(fresh=True)
    at, antennas = [0], some_antennas(60, 1, 0.5, 0.9)
    coils, capacitors = np.meshgrid(np.arange(256), np.arange(256), indexing="ij")

    def instead(*_):                                             # stock's search, with this result
        r.m.write(RELAYS, struct.pack("<I", r.m.word(RELAYS) & ~SETTING | at[0])), r._sent(), r.wait(2000)
        return 1
    r.m.stub(0x0800DEB0, 0x0800DEB0, instead)
    for i in 3, 5, 21:
        hz, z = antennas[i]
        at[0] = 0
        ours = r.tune(hz, z, seed=i, coils=2.2, capacitors=2.2), r.true
        assert r.stocks and (ours[0] == 3 or r.word & SETTING != 0)
        at[0] = min((float(m.min()), int(np.argmin(m)) >> 8 | (int(np.argmin(m)) & 255) << 8 | side << 23)
                    for side in (0, 1) for m in [r.tuner.reflections(coils, capacitors, side)])[1]
        assert r.tune(hz, z, seed=i, coils=2.2, capacitors=2.2) == 1 and r.word & SETTING == at[0] and r.true < min(1.35, ours[1])


def test_the_simulated_radio_has_the_parts_that_the_search_calculates_with():
    source = (ROOT / "patches/tuner-main/search.h").read_text().split("static const float COILS_UH")[1].split("#define FAIR")[0]
    sensors = (ROOT / "patches/sensors.h").read_text()
    source += sensors.split("#define BLIND")[0] + sensors.split("#define GAIN")[1].split("#define ZERO")[0]
    numbers = [float(n) for line in source.split("\n") for n in re.findall(r"-?\d+\.\d+(?=f)", line.split("/*")[0])]
    pf = Tuner.STRAY_CAPACITOR, Tuner.AT_RADIO, Tuner.AT_ANTENNA, Tuner.ACROSS, *Tuner.CAPACITORS
    want = [*Tuner.COILS * 1e6, Tuner.STRAY_COIL * 1e6, *(1e12 * c for c in pf), 0.015, Tuner.LEAK.real, Tuner.LEAK.imag, Tuner.SOURCE.real,
            Tuner.SOURCE.imag, Tuner.GAIN, Tuner.KNEE, Tuner.SOFT]
    assert np.allclose(sorted(numbers), sorted(want))


# ---- what stock does around it ----

def around(r, hz, z, **kw):
    """TUNE in the main loop, from the call of the search until the power is as before. Returns the state in the frame to the head."""
    m = r.m
    m.write(FRAME, bytes(96)), m.write(FRAME + 4, struct.pack("<I", int(hz))), m.write(REPLY, bytes(16)), m.write(REPLY + 4, 2)
    m.write(RELAYS, 0x2A0000 | IN)
    r.connect(Tuner(int(hz), z), **kw)
    for register, value in ((UC_ARM_REG_R4, 0x2000BC50), (UC_ARM_REG_R8, FRAME), (UC_ARM_REG_R10, REPLY)):
        m.u.reg_write(register, value)
    m.run_code(0x0800C0F0, 0x0800C106, stack=0x2002FE00)
    assert m.u.reg_read(UC_ARM_REG_SP) == 0x2002FE00
    return m.word(REPLY + 4) & 3


def test_only_a_match_is_saved():
    r = radio()
    assert around(r, 14.15e6, 75 + 20j) == 1 and r.written == [136]
    word = r.m.word(RELAYS)
    assert r.saved[136] == bytes([word & 255, word >> 8 & 255, 0xA0 | word >> 23 & 1])
    assert around(r, 14.15e6, 75 + 20j) == 1 and r.written == [136]                        # the same again: the EEPROM is left alone
    assert around(r, 14.15e6, 1e6 + 0j) == 3 and r.written == [136]
    assert around(r, 14.15e6, 75 + 20j, supply=False) == 3 and r.written == [136]


def test_what_is_saved_is_used_by_stock_later():
    r = radio()
    around(r, 14.15e6, 75 + 20j)
    good = r.m.word(RELAYS) & SETTING
    r.m.write(RELAYS, 0x2A0000), r.m.write(0x20000898, 0), r.m.write(FRAME + 0x24, 0x20)                    # the tuner goes in on this band
    r.m.call(0x0800E214)
    assert r.m.word(RELAYS) == 0x2A0000 | IN | good


@pytest.mark.parametrize("word", (0, 0x123456, 0xEDCBA9, 0xFFFFFF))
def test_the_relays_get_the_same_bytes(word):
    sent = []
    for patches in ((), MAIN):
        m = Machine(*patches or ("main",))
        out = []
        m.stub(0x080130FC, 0x080130FC, lambda port, byte, *_, out=out: out.append((port, byte)))
        m.write(0x40015408, 2), m.write(RELAYS, word), m.call(0x080073D4, word)
        sent.append(out)
    assert sent[0] == sent[1] == [(0x40015400, word >> shift & 255) for shift in (16, 8, 0)]


def test_stocks_heap_stays_below():
    """Its printing uses it, with numbers after a point most of all."""
    r = radio(fresh=True)
    r.m.write(0x2002E800, b"%f %d\r\n\0"), r.m.stub(0x0800AC24, 0x0800AC24, lambda file, at, count, *_: count)
    for value in (0.0, -40.0, 1e300, 1e-300, 12345.678):
        r.m.call(0x0801418C, 0x2002E800, 0, *struct.unpack("<II", struct.pack("<d", value)))
    assert 0x2000DC50 < r.m.word(0x2000D67C) <= 0x2000EFF0


# ---- the head ----

def press_tune(d, states, most=20_000):
    """Holds TUNE, with the main unit's state at these ms after the request. Returns how long it asked for it, in ms."""
    h, log = d.h, []
    now = [0]

    def delay(ms):
        for _ in range(ms):
            now[0] += 1
            asked = h.word(WAY) & 0x2000
            if asked and not log:
                log.append(now[0])
            assert now[0] < most, "it does not end"
            state = [s for at, s in states if log and now[0] - log[0] >= at]
            if state:
                h.write(0x2000567C, struct.pack("<I", h.word(0x2000567C) & ~3 | state[-1])), h.write(0x20000334, b"\1")
    h.on_delay = delay
    h.write(*POWER_UP), h.call(0x0800CB50, 0)
    assert not h.word(WAY) & 0x2000
    return now[0] - log[0]


@pytest.mark.parametrize("took,least,most", ((130, 200, 330), (300, 370, 500), (1500, 1500, 1750)))
def test_tune_ends_when_the_main_unit_has_finished(took, least, most):
    d = desk()
    before = d.h.word(WAY)
    assert least <= press_tune(d, ((0, 1), (80, 2), (80 + took, 1))) <= most + 80
    assert d.h.word(WAY) == before & ~0x2080 | 0x20 and d.h.read(0x200071C7, 1) == b"\0"


def test_stock_waits_a_second_at_least():
    from emu import Head
    from test_xit import Desk
    d = Desk("head")
    assert press_tune(d, ((0, 1), (80, 2), (300, 1))) >= 1000


def test_an_old_main_unit_and_no_answer():
    assert 1000 <= press_tune(desk(), ((0, 1),)) < 1100          # outside the bands, for example. As in stock
    assert 1800 <= press_tune(desk(), ((0, 1), (80, 2), (1800, 1))) < 2000


def window(d):
    return d.h.lcd[22:50, 107:159].copy()


def byte(swr):
    return min(44, int((swr - 1) * 14.66 + 0.5))


OLD, NOW = 0x1136, VERSION
RESULTS = [                                                      # state, version, byte: small window; card: large text, below it, colour
    *((1, NOW, byte(ratio), ("MATCHED", f"SWR {ratio}"), (f"SWR {ratio}", "MATCHED", colour))
      for ratio, colour in ((1.2, GREEN), (1.0, GREEN), (2.0, GREEN), (2.7, AMBER))),
    (3, NOW, byte(3.6), ("TUNER", "NO MATCH"), ("NO MATCH", "best SWR 3.6", RED)), (3, NOW, 44, ("TUNER", "NO MATCH"), ("NO MATCH", "best SWR >4", RED)),
    (3, NOW, 0, ("TUNER", "NO POWER"), ("NO POWER", None, RED)),
    (1, OLD, byte(1.7), ("MATCHED", "OK"), ("MATCHED", None, GREEN)), (3, OLD, 0, ("TUNER", "NO MATCH"), ("NO MATCH", None, RED))]


@pytest.mark.parametrize("state,version,swr,small,card_", RESULTS)
def test_the_usual_screen_says_how_it_went(state, version, swr, small, card_):
    d, shown = desk(), []
    d.h.write(0x2000567E, struct.pack("<H", version))
    d.h.u.hook_add(UC_HOOK_CODE, lambda uc, *_: shown.append((d.h.text(uc.reg_read(UC_ARM_REG_R0)), d.h.text(uc.reg_read(UC_ARM_REG_R1)))),
                   begin=d.h.syms["brief_popup"] & ~1, end=d.h.syms["brief_popup"] & ~1)
    d.h.write(0x2000567A, bytes([swr]))
    press_tune(d, ((0, 1), (80, 2), (900, state)))
    assert shown == [small] and d.h.read(0x200071C6, 1) == b"\1" and d.h.word(0x200071BC) == 5000
    now = window(d)
    d.passes(3)
    d.h.spectrum(np.full(160, 3))
    assert (window(d) == now).all()                              # still there after the screen has been painted


@pytest.mark.parametrize("states", (((0, 3),), ((0, 1),), ((0, 0),)))
def test_what_was_before_is_not_told_again(states):
    """The main unit has not begun: then its last result is from another time."""
    d, shown = desk(), []
    for name in "brief_popup", "tuner_card":
        d.h.u.hook_add(UC_HOOK_CODE, lambda *_: shown.append(1), begin=d.h.syms[name] & ~1, end=d.h.syms[name] & ~1)
    press_tune(d, states)
    assert not shown


@pytest.mark.parametrize("state,version,swr,small,card_", RESULTS)
def test_the_card_in_cw_focus(state, version, swr, small, card_):
    """While it tunes and for 2.5 s after that."""
    d, now, seen = Focus(), [], []
    d.version = version
    d.h.write(0x2000567E, struct.pack("<H", version))

    def delay(ms):
        now.append(ms)
        if len(now) == 5:
            seen.append(card(d))
        tunes = d.h.word(WAY) & 0x2000 and len(now) < 9
        d.h.write(0x2000567C, struct.pack("<I", d.h.word(0x2000567C) & ~3 | (2 if tunes else state))), d.h.write(0x20000334, b"\1")
        d.h.write(0x2000567A, bytes([swr]))
        assert len(now) < 1000, "it does not end"
    d.h.on_delay = delay
    d.h.write(*POWER_UP)
    d.h.call(0x0800CB50, 0), d.frame()
    assert seen == [("ANTENNA TUNER", "TUNING", None, AMBER)] and card(d) == ("ANTENNA TUNER", *card_)
    d.rest(2200), d.frame()
    assert card(d) == ("ANTENNA TUNER", *card_)
    whole(d)
    d.rest(300), d.frame()
    assert card(d) is None
    whole(d)


def test_stocks_tune_does_not_ask():
    d = desk()
    d.h.write(SETTINGS + 4, struct.pack("<I", 4_800_000)), d.passes(2)
    assert not d.may_transmit and press_tune(d, ((0, 1), (80, 2), (300, 1))) > 300
