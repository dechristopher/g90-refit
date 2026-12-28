"""The antenna tuner: the main unit's own search with a simulated antenna, its log on the COMM jack, TUNE on the head, and the page Tuner Test."""
import os
import re
import signal
import struct
import subprocess
import sys
import threading
import time

import numpy as np
import pytest
from antenna import Bench, Tuner, antenna, swr
from emu import ROOT, SETTINGS, UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R4, UC_ARM_REG_R8, UC_ARM_REG_R10, UC_ARM_REG_SP, UC_HOOK_CODE, Machine
from screen import AMBER, GREEN, LIGHT, SMALL, WHITE, keys, page, text
from test_cwview import Focus, card
from test_keyer import MAIN
from test_menu import CLOSE, desk, dial, go, marked, stored

sys.path.insert(0, str(ROOT / "tools"))
import tunerlog

FRAME, RELAYS, REPLY, RESULT, CONVERTER = 0x2000D968, 0x20001ED0, 0x2000D7F0, 0x2000D680, 0x200016A0
COUNTED = 0x2000FFF0
LOG, TEXT, LOG_SIZE, LOG_END = 0x20010000, 0x20010000 + 53, 0x20014800 - 0x20010000 - 56, 0x20014800
STREAM, CLEAR, DATA = 0x400264B8, 0x4002640C, 0x40011004
ASK, IS_TEST, SETTING, IN = 4 << 28, 16, 0x80FFFF, 1 << 22
MATCHED, NO_MATCH, NO_POWER = 1, 2, 3
THROUGH, FROM_MEMORY, CALCULATED, BY_STOCK = range(4)
EXIT, SEND, OPEN, TUNE = 0x24, 0x12, 0x101, 0x41
POWER_UP = 0x40010808, b"\4"                                   # the POWER key is not down, which would end TUNE
WAY = SETTINGS + 0x24                                            # the head's flags: 0x20 tuner in, 0x80 PTT, 0x2000 tune
RADIOS = {}


class Radio(Bench):
    """A main unit that is asked to tune, with what it has saved for each 100 kHz."""

    def __init__(self, *patches):
        super().__init__(Machine(*(patches or MAIN)))
        m, self.saved, self.written = self.m, {}, []
        m.stub(0x0800EAC4, 0x0800EAC4, lambda to, count, n, *_: m.write(to, self.saved.get(n, b"\xff\xff\xff")))               # the EEPROM
        m.stub(0x0800EAD4, 0x0800EAD4, lambda data, count, n, *_: self.written.append(n) or self.saved.update({n: m.read(data, 3)}))

    def tune(self, hz, impedance, before=0x2345, test=False, supply=True, **kw):
        """What the main loop gets. The rest is in .report, .word and .true, the SWR that there really is then."""
        parts = {k: kw.pop(k) for k in ("coils", "capacitors", "leak", "tolerance") if k in kw}
        self.m.write(FRAME, bytes(96)), self.m.write(FRAME + 4, struct.pack("<I", int(hz)))
        self.m.write(FRAME + 0x48, (ASK | IS_TEST) if test else 0)
        self.m.write(RELAYS, 0x2A0000 | IN | before)
        self.m.write(COUNTED, self.m.read(RELAYS, 4))            # as if they had been told
        self.connect(Tuner(int(hz), impedance, seed=kw.get("seed", 1), **parts), supply=supply, **kw)
        self.returned = self.m.call("tune")
        self.word = self.m.word(RELAYS)
        assert self.word >> 16 & 0x7F == 0x6A                    # the band filter is not touched, and the tuner is in
        self.true = swr(self.tuner.reflection(self.word))
        return self.returned

    def number(self, which):
        return self.m.word(LOG + 16 + 4 * which) & 0xFFFFFFFF

    @property
    def report(self):
        at = lambda word: (word & 255, word >> 8 & 255, word >> 16 & 1)
        state, before, ours, place, moves, stock, stock_place, stock_moves, ohms = map(self.number, range(9))
        return dict(number=state & 255, outcome=state >> 8 & 7, how=state >> 11 & 7, test=state >> 14 & 1, logged=state >> 15,
                    before=(before & 0x3FFF) / 100, relays=(before >> 14) / 2,
                    swr=(ours & 0x3FFF) / 100, time=(ours >> 14 & 1023) / 100, about=ours >> 24,
                    at=at(place), readings=place >> 17, moves=moves,
                    stock=(stock & 0x3FFF) / 100, stock_time=(stock >> 14 & 1023) / 100, stock_at=at(stock_place), stock_moves=stock_moves,
                    antenna=complex(ohms & 1023, (ohms >> 10 & 2047) - 1024) if ohms >> 21 else None)

    @property
    def log(self):
        return self.m.read(TEXT, self.m.word(LOG + 4))


def radio(*patches, fresh=False):
    """The same one for all tests, or a new one."""
    if fresh:
        return Radio(*patches)
    r = RADIOS.get(patches) or RADIOS.setdefault(patches, Radio(*patches))
    r.saved.clear(), r.written.clear(), r.m.write(LOG, bytes(64))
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
        assert r.report["outcome"] == MATCHED and r.report["moves"] == r.moves
        times.append(r.ms)
    assert np.median(off) < most / 2 and np.quantile(off, 0.9) < most, (kind, np.round(off, 2))
    assert np.median(times) < (300 if kind == "late power" else 170) and max(times) < 400, (kind, times)


@pytest.mark.parametrize("hz", Tuner.ANTENNAS)
def test_the_antennas_of_the_log(hz):
    """Those of the day when the radio was measured. V1.127 needed 0.4 to 0.6 s for three of them, and ended at 1.1 to 1.5."""
    r = radio()
    assert r.tune(hz, antenna(Tuner.ANTENNAS[hz])) == 1
    assert r.ms < 170 and r.report["readings"] <= 8 and r.true < swr(r.tuner.best()) + 0.06
    assert abs(r.report["swr"] - r.true) < 0.1 and r.report["about"]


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
        by_stock += r.report["stock_time"] > 0
    assert by_stock <= 3


def test_nothing_to_do():
    """A good antenna on a low band. Higher up, what is in the tuner without any part of it spoils that, and has to be made up for."""
    r = radio()
    assert r.tune(3.6e6, 52 + 1j) == 1
    assert (r.report["how"], r.report["at"], r.word & SETTING) == (THROUGH, (0, 0, 0), 0) and r.m.read(RESULT + 4, 3) == bytes(3)
    assert r.report["readings"] == 5 and 130 <= r.ms < 200       # the head has to see that it tunes
    assert r.tune(21.1e6, 52 + 1j) == 1
    assert r.report["how"] == CALCULATED and swr(r.tuner.reflection(IN)) > 1.4 and r.true < 1.1


def test_what_is_saved_comes_first():
    """And stays, if no other one is clearly better: then no relay moves for nothing."""
    r = radio()
    r.tune(7.1e6, 40 - 55j)
    coils, capacitors, side = r.report["at"]
    r.saved[(7_100_000 - 500_000) // 100_000] = bytes([coils, capacitors, 0xA0 | side])
    assert r.tune(7.1e6, 40 - 55j) == 1
    assert r.report["how"] == FROM_MEMORY and r.report["readings"] == 6 and r.true < 1.1 and r.words[1][1] & SETTING == r.word & SETTING
    r.saved[(7_100_000 - 500_000) // 100_000] = bytes([coils + 1, capacitors, 0xA0 | side])
    assert r.tune(7.1e6, 40 - 55j) == 1 and r.report["how"] == FROM_MEMORY and r.report["at"] == (coils + 1, capacitors, side) and r.true < 1.15
    assert r.tune(7.1e6, 47 - 90j) == 1                          # the wire hangs lower: the sensors would still take it for a match
    assert r.report["how"] == CALCULATED and r.true < 1.1
    r.saved[(7_100_000 - 500_000) // 100_000] = bytes([255, 255, 0x5F])                    # that is not a tuning
    assert r.tune(7.1e6, 40 - 55j) == 1 and r.report["how"] == CALCULATED and r.report["readings"] == len(r.words)


@pytest.mark.parametrize("before", (0, 0x2345, 0x80FF01))
def test_no_antenna(before):
    """Stock saves whatever it has then. Now everything stays as it was."""
    r = radio()
    assert r.tune(14.1e6, 1e6 + 0j, before) == 3
    assert r.report["outcome"] == NO_MATCH and r.word & SETTING == before and r.ms < 1500 and not r.report["stock_time"]
    r.connect(r.tuner)
    assert r.m.call(0x0800DEB0) == 1 and r.ms > 5000


def test_no_power():
    r = radio()
    assert r.tune(14.1e6, 75 + 0j, supply=False) == 3
    assert r.report["outcome"] == NO_POWER and r.word & SETTING == 0x2345 and r.ms < 800 and len(r.words) == 2


def test_the_power_goes_away_meanwhile():
    """POWER is let go, for example, or the supply sags. Three readings without any, and it gives up."""
    r = radio()
    r.tune(21.1e6, 30 + 90j)
    end = r.ms
    here = r.m.u.hook_add(UC_HOOK_CODE, lambda *_: setattr(r, "supply", len(r.words) < 6), begin=0x080073F6, end=0x080073F6)
    got = r.tune(21.1e6, 30 + 90j)
    r.m.u.hook_del(here)
    assert got == 3 and r.report["outcome"] == NO_POWER and r.word & SETTING == 0x2345 and r.ms < end + 150


def test_stocks_search_has_a_go_if_ours_is_not_good_enough():
    """Above 1.6, and only if the calculation does not work out: here most of the parts are quite different. And only once: the next time what is
    saved is the better one of both already."""
    r, tried = radio(), 0
    for i, (hz, z) in enumerate(some_antennas(24, 33, 0.6, 0.85)):
        assert r.tune(hz, z, seed=i, coils=3, capacitors=0.35) in (1, 3)
        got = r.report
        if not got["stock_time"]:
            continue
        tried += 1
        assert got["stock_time"] > 1 and r.ms > 1000 and got["swr"] > 1.6 and (got["how"] == BY_STOCK) == (got["stock"] < got["swr"] - 0.05)
        word = r.word
        if got["outcome"] == MATCHED and min(got["swr"], got["stock"]) < 2.5:
            r.saved[(int(hz) - 500_000) // 100_000] = bytes([word & 255, word >> 8 & 255, 0xA0 | word >> 23 & 1])
            assert r.tune(hz, z, seed=i, coils=3, capacitors=0.35) == 1 and not r.report["stock_time"] and r.ms < 1000
            r.saved.clear()
    assert tried


def test_no_way_to_match_it():
    """What the calculation says that no setting can do, stock's search cannot do either."""
    r = radio()
    for hz, z in (3.6e6, 1e6 + 0j), (1.84e6, 5 - 400j), (14.1e6, 1e6 + 0j), (28.3e6, 1e6 + 0j):
        assert r.tune(hz, z) == 3 and r.ms < 250 and not r.report["stock_time"] and r.report["outcome"] == NO_MATCH


def test_the_report_has_the_antenna_itself():
    """And not what it looks like through the empty tuner, which is much worse on the higher bands: this is for trimming an antenna."""
    r = radio()
    for hz, z in (28.3e6, 50 + 0j), (28.06e6, 65 + 20j), (24.893e6, 43 - 29j), (3.534e6, 2 - 23j):
        r.tune(hz, z)
        own = swr(abs((z - 50) / (z + 50)))
        assert abs(r.report["antenna"] - z) < 2.5 and abs(r.report["before"] / own - 1) < (0.05 if own < 10 else 0.25)
    assert swr(Tuner(28.3e6, 50 + 0j).reflection(IN)) > 1.6


def test_the_better_one_of_both_counts():
    r, hz, z = radio(fresh=True), 28.3e6, 8 + 200j
    good, place = Tuner(28_300_000, z), [0]

    def instead(*_):                                             # stock's search, with this result
        r.wait(2000), r.m.write(RELAYS, struct.pack("<I", r.m.word(RELAYS) & ~SETTING | place[0])), r._sent()
        return 1
    best = min((float(good.reflections(c, k, s)), c | k << 8 | s << 23) for c in range(20, 60) for k in range(8) for s in (0, 1))[1]
    r.m.stub(0x0800DEB0, 0x0800DEB0, instead)
    for place[0] in 0, best:
        r.tune(hz, z, test=True)
        got = r.report
        assert got["stock_at"] == (place[0] & 255, place[0] >> 8 & 255, place[0] >> 23)
        assert (got["how"] == BY_STOCK) == (got["stock"] < got["swr"] - 0.02)
        assert r.true < 2.3 and (place[0] or got["how"] == CALCULATED)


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
    r.m.write(STREAM, 0), r.m.call("every_frame")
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


# ---- the test ----

def test_a_test_measures_both_ways_and_the_parts():
    r, powers = radio(), []
    here = r.m.u.hook_add(UC_HOOK_CODE, lambda *_: powers.append((r.ms, len(r.words))), begin=0x0800AA84, end=0x0800AA84)
    r.tune(7.1e6, 40 - 55j, test=True)
    r.m.u.hook_del(here)
    got = r.report
    assert got["test"] == 1 and got["how"] in (CALCULATED, BY_STOCK) and got["stock_time"] > 1 and got["stock_moves"] > 50 and r.true < 1.2
    assert len(powers) == 2 and r.watts == 5                     # 2 W, and 5 W again before stock's search
    assert abs(got["antenna"] - (40 - 55j)) < 6
    tune, = tunerlog.read(r.log)[0]
    assert tune.test and sum(x.why == "c" for x in tune.readings) == 24 and sum(x.why == "l" for x in tune.readings) == 4
    alone = Radio()
    alone.connect(Tuner(7_100_000, 40 - 55j)), alone.m.write(RELAYS, 0x2A0000 | IN), alone.m.call(0x0800DEB0)
    assert abs(alone.ms / 1000 - got["stock_time"]) < 3
    assert abs(swr(alone.tuner.reflection(alone.m.word(RELAYS))) - got["stock"]) < 0.25


def test_a_test_without_an_antenna():
    r = radio()
    assert r.tune(7.1e6, 1e6 + 0j, test=True) == 3 and r.report["outcome"] == NO_MATCH and r.word & SETTING == 0x2345
    assert r.report["stock_time"] > 1 and r.report["before"] == 99.99 and r.ms < 12000


def test_the_page_has_to_be_open_for_a_test():
    r = radio()
    for word in (IS_TEST, ASK, 3 << 28 | IS_TEST, 0xC0000010):
        r.tune(7.1e6, 60 + 0j)
        r.m.write(FRAME + 0x48, word), r.connect(r.tuner), r.m.call("tune")
        assert not r.report["test"] and not r.report["stock_time"], hex(word)


# ---- the log ----

def lines(data):
    """All are whole, and right."""
    out = data.decode("ascii").split("\r\n")
    assert out[-1] == ""
    for one in out[:-1]:
        body, total = one[1:].split("*")
        check = 0
        for c in body:
            check ^= ord(c)
        assert one[0] == "$" and total == f"{check:02X}"
    return [one[1:].split("*")[0].split(",") for one in out[:-1]]


def test_the_log_has_everything():
    r = radio()
    r.tune(14.1e6, 75 + 20j)
    got = lines(r.log)
    assert got[0] == ["T", "1", f"{int(g90fw_version(), 16):04X}", "14100000", "0", "002345"] and got[1][0] == "P" and got[-1][0] == "E"
    (tune,), bad = tunerlog.read(r.log)
    assert not bad and (tune.hz, tune.before, tune.test) == (14_100_000, 0x2345, False) and len(tune.readings) == r.report["readings"] + 1
    assert [x.why for x in tune.readings][:6] == list("bppppa") and tune.readings[-1].why == "v"
    assert tune.end["word"] == r.word & SETTING and tune.end["swr"] == round(100 * r.report["swr"]) and tune.end["outcome"] == MATCHED
    assert tune.end["moves"] == r.report["moves"] and abs(tune.end["time"] / 10 - 1000 * r.report["time"]) <= 5.1
    asked = [w & SETTING for _, w in r.words]
    seen = [x.word for x in tune.readings]
    assert [w for i, w in enumerate(seen) if not i or w != seen[i - 1]] == asked           # each setting that the relays got, in this order
    for x in tune.readings:
        assert len(x.trace) >= 6 and (x.trace[-1][0] - x.forward) ** 2 < 400
        assert x.reflection > r.tuner.seen(x.word | IN)[0] - 0.01 if x.blind else abs(x.reflection - r.tuner.seen(x.word | IN)[0]) < 0.02
    assert abs(complex(*tune.antenna[:2]) - (75 + 20j)) < 10


def g90fw_version():
    return (ROOT / "patches/version.h").read_text().split("#define VERSION 0x")[1].split()[0]


def test_the_oldest_tunes_make_room():
    r, numbers = radio(), []
    for i, (hz, z) in enumerate(some_antennas(22, 5, 0.3)):
        r.tune(hz, z, seed=i)
        assert 0 < len(r.log) <= LOG_SIZE and r.m.read(LOG_END, 4) == bytes(4)
        got = tunerlog.read(r.log)
        assert got[1] == 0 and got[0][-1].number == i + 1 and got[0][-1].end and r.report["logged"] == len(got[0])
        numbers.append(got[0][0].number)
    lines(r.log)
    assert numbers[0] == 1 and numbers[-1] > 3 and len(tunerlog.read(r.log)[0]) >= 7


def test_a_tune_that_is_too_long_alone():
    r = radio()
    r.tune(14.1e6, 75 + 20j)
    r.m.write(LOG + 4, struct.pack("<2I", LOG_SIZE - 40, 0)), r.m.write(TEXT, b"$T" + b"x" * (LOG_SIZE - 42))   # as if this was one
    r.m.write(FRAME + 0x48, 0), r.connect(r.tuner)
    assert r.m.call("tune") == 1 and len(tunerlog.read(r.log)[0]) == 1 and r.m.read(LOG_END, 4) == bytes(4)


@pytest.mark.parametrize("garbage", (b"\xff", b"\x5a", b"\x01"))
def test_memory_after_power_on(garbage):
    """It is not cleared. Stock prints before we have looked at it."""
    r = radio(fresh=True)
    r.m.write(0x2000F000, garbage * 0x5800)
    out = []
    r.m.stub(0x0800AC24, 0x0800AC24, lambda file, at, count, *_: out.append(count) or count)
    assert r.m.call("write_out", 1, 0x20001000, 7) == 7 and out == [7]
    r.m.write(FRAME + 0x48, ASK), r.m.call("every_frame")
    assert r.m.word(REPLY + 12) >> 27 & 31 == 1 and r.report["number"] == 0 and r.report["outcome"] == 0 and r.log == b""
    assert r.tune(14.1e6, 75 + 20j) == 1 and r.report["number"] == 1


def test_stocks_heap_stays_below():
    """Its printing uses it, with numbers after a point most of all."""
    r = radio(fresh=True)
    r.m.write(0x2002E800, b"%f %d\r\n\0"), r.m.stub(0x0800AC24, 0x0800AC24, lambda file, at, count, *_: count)
    for value in (0.0, -40.0, 1e300, 1e-300, 12345.678):
        r.m.call(0x0801418C, 0x2002E800, 0, *struct.unpack("<II", struct.pack("<d", value)))
    assert 0x2000DC50 < r.m.word(0x2000D67C) <= 0x2000F000


# ---- the jack ----

def sent(r):
    """What the port gets, if there is something: the converter to it runs by itself, from this address, so many bytes."""
    control, count, port, start = struct.unpack("<4I", r.m.read(STREAM, 16))
    if not control & 1:
        return b""
    assert control == 0x08000441 and port == DATA and r.m.word(0x40011014) & 0x80 and r.m.word(CLEAR) == 0x0F400000
    r.m.write(STREAM, 0)
    return r.m.read(start, count)


def test_it_goes_out_after_the_tune_and_stock_waits_with_its_page():
    r, out = radio(fresh=True), []
    r.m.stub(0x0800AC24, 0x0800AC24, lambda file, at, count, *_: out.append(r.m.read(at, count)) or count)
    write = lambda: r.m.write(0x20001000, b"G90 V1.81") or r.m.call("write_out", 1, 0x20001000, 9)
    r.m.write(STREAM, 0), r.m.call("every_frame")
    assert sent(r) == b"" and write() == 9 and out == [b"G90 V1.81"]
    r.tune(14.1e6, 75 + 20j)
    assert r.m.word(STREAM) == 0 and write() == 9 and len(out) == 1                        # nothing while it tunes; and then stock's page waits
    r.m.call("every_frame"), write()
    assert len(out) == 1 and sent(r) == r.log and write() == 9 and len(out) == 2
    r.m.call("every_frame")
    assert sent(r) == b""
    first = len(r.log)
    r.tune(7.1e6, 75 + 20j), r.m.call("every_frame")
    assert sent(r) == r.log[first:]


def test_a_tune_while_the_last_one_is_still_going_out():
    r = radio()
    r.tune(14.1e6, 75 + 20j), r.m.call("every_frame")
    assert r.m.word(STREAM) & 1
    first = len(r.log)
    r.tune(7.1e6, 75 + 20j)
    assert r.m.word(STREAM) == 0
    r.m.call("every_frame")
    assert sent(r) == r.log[first:]


def test_the_whole_log_again():
    r = radio()
    for hz in (14.1e6, 7.1e6):
        r.tune(hz, 75 + 20j), r.m.write(STREAM, 0), r.m.call("every_frame"), sent(r)
    ask = lambda n: (r.m.write(FRAME + 0x48, ASK | n << 5), r.m.call("every_frame"), sent(r))[-1]
    assert ask(0) == b"" and ask(1) == r.log and ask(1) == b"" and ask(2) == r.log and ask(7) == r.log and ask(1) == r.log
    r.m.write(FRAME + 0x48, 0), r.m.call("every_frame")
    assert sent(r) == b"" and ask(0) == b"" and ask(1) == r.log


def test_the_report_for_the_head():
    r = radio()
    r.tune(14.1e6, 75 + 20j)
    r.m.write(STREAM, 0)
    for which in range(16):
        r.m.write(REPLY + 12, 0), r.m.write(FRAME + 0x48, ASK | which), r.m.call("every_frame")
        assert r.m.word(REPLY + 12) & 0xFFFFFFFF == (((which + 1) << 27 | r.number(which)) if which < 9 else 0) and r.number(which % 9) < 1 << 27
    r.m.write(REPLY + 12, 65), r.m.write(FRAME + 0x48, ASK), r.m.write(0x2000D74C, 1), r.m.call("every_frame")
    assert r.m.word(REPLY + 12) == 65                            # that frame is on its way
    r.m.write(0x2000D74C, 0)
    for other in (0, 0x30000004, 0xB0000004, 0x20000000):
        r.m.write(FRAME + 0x48, other), r.m.call("every_frame")
        assert r.m.word(REPLY + 12) == 65


def test_stock_does_nothing_with_our_question():
    """Its function for the letters of the Version page, with the main unit as it is and with ours."""
    for patches in (("main",), MAIN):
        m = Machine(*patches)
        for word in (ASK, ASK | IS_TEST | 7 << 5 | 8):
            m.write(REPLY, bytes(16)), m.write(0x2000BC7C, 0), m.write(FRAME + 0x48, word), m.call(0x0800B3A4)
            assert m.read(REPLY, 16) == bytes(16) and m.read(0x2000BC7C, 1) == b"\0"


# ---- the tool on the computer ----

def test_the_tool_works_out_the_parts(capsys):
    """From three tests on different bands, with parts that are up to a third from what it begins with."""
    r, data = radio(), b"\x1b[HG90 V1.81 Running,   0 day(s), 00:01:12\r\nWarning: This is not CI-V port.\r\n"
    for i, (hz, z) in enumerate(((7.1e6, 90 - 40j), (14.1e6, 30 + 25j), (21.1e6, 120 + 60j))):
        r.m.write(LOG + 4, bytes(8)), r.tune(hz, z, seed=3, coils=1.2, capacitors=0.85, tolerance=0.1, test=True)
        data += r.log
    tunes, bad = tunerlog.read(data)
    model = tunerlog.Model(tunes).solve()
    off = np.abs(np.concatenate(model.error(model.x)))
    assert not bad and len(model.tunes) == 3 and np.median(off) < 0.006
    assert np.allclose(np.exp(model.x[:7]) * 1e-6 / r.tuner.coils[:7], 1, atol=0.12)
    assert np.allclose(np.exp(model.x[9:16]) * 1e-12 / r.tuner.capacitors[1:], 1, atol=0.12)
    tunerlog.show_parts(tunes)
    assert "21.1000 MHz  ours 1." in capsys.readouterr().out


def test_the_tool_and_the_firmware_mean_the_same_parts():
    source = (ROOT / "patches/tuner-main/search.h").read_text().split("static const float COILS_UH")[1].split("#define FAIR")[0]
    source += (ROOT / "patches/sensors.h").read_text().split("#define BLIND")[0] + "#define GAIN" + (
        ROOT / "patches/sensors.h").read_text().split("#define GAIN")[1].split("#define ZERO")[0]
    numbers = [float(n) for line in source.split("\n") for n in re.findall(r"-?\d+\.\d+(?=f)", line.split("/*")[0])]
    want = *tunerlog.COILS, *tunerlog.CAPACITORS, *tunerlog.OTHERS, *tunerlog.LEAKS
    assert sorted(numbers) == sorted(want)


def test_the_tool_reads_what_comes_twice_or_damaged(capsys):
    r = radio()
    r.tune(14.1e6, 75 + 20j), r.tune(7.1e6, 40 - 55j)
    broken = bytearray(r.log)
    broken[len(broken) // 3] ^= 4
    assert [t.hz for t in tunerlog.read(r.log + r.log)[0]] == [14_100_000, 7_100_000]
    tunes, bad = tunerlog.read(bytes(broken) + r.log)
    whole = [len(t.readings) for t in tunerlog.read(r.log)[0]]
    assert bad == 1 and [len(t.readings) for t in tunes] == whole
    assert [len(t.readings) for t in tunerlog.read(r.log + bytes(broken))[0]] == whole != [len(t.readings) for t in tunerlog.read(bytes(broken))[0]]
    tunerlog.show(*tunerlog.read(bytes(broken)))
    out = capsys.readouterr().out
    assert "14.1000 MHz" in out and "2 tunes, 1 damaged line." in out


def test_the_tool_records_and_never_sends(tmp_path):
    """With a port that a program holds the other end of: stock's page every second, and a tune in between that is cut into pieces."""
    r = radio()
    r.tune(14.1e6, 75 + 20j)
    page_of_stock = b"\x1b[HG90 V1.81 Running,   0 day(s), 00:01:12\r\nWarning: This is not CI-V port.\r\n"
    ours, theirs = os.openpty()
    os.set_blocking(ours, False)
    tool = subprocess.Popen([sys.executable, str(ROOT / "tools/tunerlog.py"), "record", os.ttyname(theirs)], cwd=tmp_path, stdout=subprocess.PIPE,
                            text=True, preexec_fn=lambda: signal.signal(signal.SIGINT, signal.SIG_DFL))                # ignored in the background
    watchdog = threading.Timer(20, tool.kill)
    watchdog.start()
    try:
        assert "Listening" in tool.stdout.readline()
        everything = page_of_stock + r.log + page_of_stock
        for at in range(0, len(everything), 100):
            os.write(ours, everything[at:at + 100]), time.sleep(0.002)
        assert "The radio is there" in tool.stdout.readline() and "14.1000 MHz" in tool.stdout.readline()
        time.sleep(0.1)
        tool.send_signal(signal.SIGINT)
        assert "1 tune\n" in tool.communicate(timeout=20)[0] and tool.returncode == 0
        with pytest.raises(BlockingIOError):                     # nothing has come from it
            os.read(ours, 1)
    finally:
        watchdog.cancel(), tool.kill(), os.close(ours), os.close(theirs)
    written, = (tmp_path / "logs").iterdir()
    assert written.read_bytes() == everything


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


@pytest.mark.parametrize("states,said", ((((0, 1), (80, 2), (900, 3)), True), (((0, 3), (80, 2), (900, 1)), False), (((0, 3),), False)))
def test_it_says_when_there_is_no_match(states, said):
    d, shown = desk(), []
    d.h.u.hook_add(UC_HOOK_CODE, lambda uc, *_: shown.append((d.h.text(uc.reg_read(UC_ARM_REG_R0)), d.h.text(uc.reg_read(UC_ARM_REG_R1)))),
                   begin=d.h.syms["brief_popup"] & ~1, end=d.h.syms["brief_popup"] & ~1)
    press_tune(d, states)
    assert shown == [("Tuner", "No match")] * said and d.h.read(0x200071C6, 1)[0] == said
    now = window(d)
    d.passes(3)
    d.h.spectrum(np.full(160, 3))
    assert (window(d) == now).all()                              # still there after the screen has been painted


def test_cw_focus_shows_it_too():
    d, now = Focus(), []

    def delay(ms):
        now.append(ms)
        d.tuning = 2 if d.h.word(WAY) & 0x2000 and len(now) < 9 else 3
        d.h.write(0x2000567C, struct.pack("<I", d.h.word(0x2000567C) & ~3 | d.tuning)), d.h.write(0x20000334, b"\1")
        assert len(now) < 1000, "it does not end"
    d.h.on_delay = delay
    d.h.write(*POWER_UP)
    d.h.call(0x0800CB50, 0), d.frame()
    assert card(d)[:2] == ("Tuner", "No match")


# ---- the page, with both units ----

class Both:
    """The page Tuner Test and a main unit: words go to and fro with every look at the knobs, which is a pass of the page."""

    def __init__(self, version=0x1127, answers=True):
        self.r, self.d, self.now, self.asked, self.load = radio(fresh=True), desk(), 10_000, [], (14.1e6, 75 + 20j, {})
        self.holds, self.sends, self.tuned = 1300, True, False       # ms that TUNE is held; False: it does not begin, as outside the bands
        self.stays, self.meanwhile = 0, []                           # passes that TUNE stays down; the screen while it tunes
        h, self.answers = self.d.h, answers
        h.write(0x2000567E, struct.pack("<H", version))
        self.r.m.write(STREAM, 0), self.r.m.call("every_frame")
        h.u.hook_add(UC_HOOK_CODE, lambda uc, *_: self.exchange() if uc.reg_read(UC_ARM_REG_R0) == 2 else None, begin=0x08012EA4, end=0x08012EA4)
        h.on_delay = self.delay
        h.write(*POWER_UP)
        self.before = stored(self.d)

    def exchange(self):
        h, m = self.d.h, self.r.m
        self.now += self.holds * 2 // 3 if h.word(h.KEYS) == TUNE else 20                  # three passes see it down
        h.write(0x200055D4, struct.pack("<I", self.now))
        word = h.word(SETTINGS + 0x48) & 0xFFFFFFFF
        self.asked.append(word)
        if self.answers:
            m.write(FRAME + 0x48, word), m.call("every_frame")
            h.write(0x20005678 + 12, m.read(REPLY + 12, 4))

    def delay(self, ms):
        """Stock's TUNE waits, and the main unit does what it is asked for."""
        h = self.d.h
        self.now += 2 * ms
        self.exchange()
        state = h.word(0x2000567C) & 3
        if not h.word(WAY) & 0x2000:
            self.tuned = not self.sends
        elif state != 2 and not self.tuned:
            state = 2
        elif state == 2:
            self.meanwhile.append(h.lcd.copy())
            self.tuned, state = True, self.r.tune(self.load[0], self.load[1], test=bool(self.asked[-1] & IS_TEST), **self.load[2])
        h.write(0x2000567C, struct.pack("<I", h.word(0x2000567C) & ~3 | state)), h.write(0x20000334, b"\1")

    def pause(self, ms=100):
        return lambda: setattr(self, "now", self.now + 2 * ms)

    def page(self, *acts):
        self.d.polls = 0
        wait = [self.pause()] * 12                               # nine words, one with each look
        return self.d.system(go("Tuner Test"), OPEN, *wait, *acts, EXIT, CLOSE)[2:-1]


def shown(value, about=True):
    return f"{'~' * bool(about)}{value:.2f}"


def table(picture):
    cell = lambda row, x: text(picture, x, 27 + 9 * row, 8, SMALL)[0].strip()
    return [cell(row, 50) for row in range(4)], [cell(row, 106) for row in range(4)]


def labels(picture):
    return [text(picture, 2, 27 + 9 * row, 8, SMALL)[0].strip() for row in range(4)]


def said(picture):
    return [text(picture, 2, y, 26, SMALL)[0].rstrip() for y in (64, 73, 84, 93, 102)]


def test_the_line_in_the_menu():
    d = desk()
    p = page(d.system(go("Tuner Test"), CLOSE)[0])
    assert marked(d.system(go("Tuner Test"), CLOSE)[0]) == ("Tuner Test", "Open")
    assert " ".join(t for t, _ in p.help) == "Shows how well it tuned. Hold TUNE there to compare it with Xiegu's own way."


def test_the_page_before_any_tune():
    b = Both()
    seen = b.page()[-1]
    assert text(seen, 3, 0, 10)[0] == "Tuner Test" and keys(seen) == "- SEND EXIT -"
    assert text(seen, 50, 18, 3, SMALL)[:2] == ("New", {GREEN}) and text(seen, 106, 18, 7, SMALL)[0] == "Xiegu's"
    assert labels(seen) == ["SWR", "Time", "Relays", "L/C"]
    assert table(seen) == (["-"] * 4, ["-"] * 4)
    assert said(seen) == ["", "", "Not tuned yet.", "Hold TUNE for a test. It", "transmits 5 W up to 10 s."]
    assert stored(b.d)[0] == b.before[0] and b.d.h.word(SETTINGS + 0x48) == 0


def test_the_page_after_a_usual_tune():
    b = Both()
    b.r.tune(7.1e6, 40 - 55j)
    got, seen = b.r.report, b.page()[-1]
    ours, stock = table(seen)
    coils, capacitors, side = got["at"]
    assert ours == [shown(got["swr"], got["about"]), f"{got['time']:.2f} s", str(got["moves"]), f"{coils}/{capacitors}{'ta'[side]}"]
    assert stock == ["-"] * 4
    z = got["antenna"]
    assert said(seen)[:3] == [f"Antenna: {z.real:.0f}{z.imag:+.0f}j ohms", f"Its SWR {got['before']:.2f}, relays {int(got['relays'] + 0.5)} ms",
                              "Matched, and saved."]
    assert said(seen)[3:] == ["SEND: log to the COMM jack", "Hold TUNE to test it."]
    assert all(not w & IS_TEST for w in b.asked)


def test_a_test_from_the_page():
    b = Both()
    b.load = 7.1e6, 40 - 55j, {}
    seen = b.page(TUNE, *[b.pause()] * 14)
    got = b.r.report
    assert got["test"] == 1 and got["number"] == 1 and got["stock_time"] > 0
    ours, stock = table(seen[-1])
    assert ours[:2] == [shown(got["swr"]), f"{got['time']:.2f} s"]
    assert stock[:3] == [shown(got["stock"]), f"{got['stock_time']:.2f} s", str(got["stock_moves"])]
    assert said(seen[-1])[2] == "Matched, and saved." and keys(seen[-1]) == "- SEND EXIT -"
    assert b.d.h.word(SETTINGS + 0x48) == 0 and b.d.h.word(WAY) & 0x20A0 == 0x20
    assert said(b.meanwhile[0])[2:] == ["Testing. It transmits 5 W,", "up to 10 s.", ""]
    for picture in b.meanwhile[0], seen[-1]:                     # stock has painted nothing over it
        assert text(picture, 3, 0, 10)[0] == "Tuner Test" and labels(picture) == ["SWR", "Time", "Relays", "L/C"]


def test_a_short_press_or_a_key_that_is_still_down_does_not_test():
    b = Both()
    b.holds = 900
    b.page(TUNE, b.pause(), TUNE)
    assert b.r.report["number"] == 0
    b.holds = 5000
    b.page(TUNE, *[b.pause()] * 12, TUNE, *[b.pause()] * 12)
    assert b.r.report["number"] == 2

    def stay_down(uc, *_):                                       # after the hook that would let go of it
        if b.stays and uc.reg_read(UC_ARM_REG_R0) == 2:
            b.stays -= 1
            b.d.h.write(b.d.h.KEYS, TUNE if b.stays else 0)
    b.d.h.u.hook_add(UC_HOOK_CODE, stay_down, begin=0x08012EA4, end=0x08012EA4)
    b.page(lambda: setattr(b, "stays", 60), *[b.pause()] * 30)
    assert b.r.report["number"] == 3 and not b.stays


@pytest.mark.parametrize("load,before,what", (((14.1e6, 1e6 + 0j, {}), "Its SWR > 90, relays 11 ms", "No match. Nothing saved."),
                                              ((14.1e6, 75 + 0j, dict(supply=False)), "", "No power came out.")))
def test_what_else_can_come_out(load, before, what):
    b = Both()
    b.load = load
    seen = b.page(TUNE, *[b.pause()] * 14)[-1]
    assert said(seen)[:3] == ["", before, what]                  # no guess at an antenna that is not there
    assert table(seen)[0][0] == ("-" if not before else str(int(b.r.report["swr"])))


def test_nothing_is_sent_outside_the_bands():
    """Stock's TUNE would, on any frequency. The page does not."""
    b = Both()
    for khz, may in ((14_350, True), (14_360, False), (4_800, False), (7_100, True)):
        b.d.h.write(SETTINGS + 4, struct.pack("<I", khz * 1000)), b.d.passes(2)
        assert b.d.may_transmit == may
        number, seen = b.r.report["number"], b.page(TUNE, *[b.pause()] * 14)[-1]
        assert b.r.report["number"] == number + may and (said(seen)[2:] == ["Not in a ham band.", "Nothing was sent.", ""]) == (not may)


def test_stocks_tune_does_not_ask():
    d = desk()
    d.h.write(SETTINGS + 4, struct.pack("<I", 4_800_000)), d.passes(2)
    assert not d.may_transmit and press_tune(d, ((0, 1), (80, 2), (300, 1))) > 300


def test_send():
    b = Both()
    b.r.tune(14.1e6, 75 + 20j), b.r.m.call("every_frame"), sent(b.r)
    got = []
    b.page(lambda: got.append(sent(b.r)), SEND, b.pause(), lambda: got.append(sent(b.r)), SEND, b.pause(), lambda: got.append(sent(b.r)))
    assert got == [b"", b.r.log, b.r.log]


@pytest.mark.parametrize("version,can", ((0x181, False), (0x1126, False), (0x1127, True), (0x1200, True), (0x200, True)))
def test_an_older_main_unit(version, can):
    b = Both(version, answers=can)
    seen = b.page(TUNE, b.pause())[-1]
    assert keys(seen) == ("- SEND EXIT -" if can else "- - EXIT -") and b.r.report["number"] == can
    if not can:
        assert text(seen, 2, 84, 26, SMALL)[:2] == ("The main unit needs V1.127", {AMBER}) and said(seen)[3:] == ["for this, too.", ""]


def test_the_largest_numbers_fit():
    b = Both()
    words = (255 | 1 << 8, 2999 | 63 << 14, 9998 | 1023 << 14, 0x1FFFF | 255 << 17, 9999, 999 | 1023 << 14, 0x1FFFF, 9999, 1023 | 1 << 10 | 1 << 21)
    b.r.m.write(LOG + 16, struct.pack("<9I", *words))
    seen = b.page()[-1]
    assert table(seen) == (["99", "10.23 s", "9999", "255/255a"], ["9.99", "10.23 s", "9999", "255/255a"])
    assert said(seen)[:2] == ["Antenna: 1023-1023j ohms", "Its SWR 29, relays 32 ms"] and not seen[:, 158:].any(axis=1)[16:110].any()
