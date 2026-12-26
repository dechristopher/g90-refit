"""Fast Dial: spun quickly, the dial goes further with each click. Off, it is stock's."""
import random
import struct

import pytest
from emu import SETTINGS, Head
from test_keyer import HEAD, PRE
from test_xit import DIAL, Desk

OFF, LOW, MEDIUM, HIGH = range(4)
MORE, STEP, FLAGS, SPIN, TICKS = SETTINGS + 0x59, SETTINGS + 0x34, SETTINGS + 0x24, 0x20008878, 0x200055D4


class Dial(Desk):
    def __init__(self, strength, step=0, patches=HEAD, hz=14_100_000):
        super().__init__(*patches)
        self.h.write(MORE, bytes([strength])) if patches is HEAD else None
        self.h.write(STEP, bytes([step])), self.h.write(SETTINGS + 0x36, b"\0"), self.h.write(SETTINGS + 4, struct.pack("<I", hz))
        self.h.write(FLAGS, self.h.word(FLAGS) & ~0x42)
        self.ms = 5000

    @property
    def hz(self):
        return self.h.word(SETTINGS + 4)

    def spin(self, rate, ms, every=10):
        """So many clicks a second for this long, with a main loop that looks after every so many ms. Returns the change in Hz."""
        before, done = self.hz, 0
        for i in range(1, ms // every + 1):
            self.ms += every
            n = int(rate * every * i / 1000) - done
            done += n
            self.h.write(TICKS, self.ms)
            if n:
                self.h.turn("dial", n)
            self.h.call(0x0800D2B8)
        return self.hz - before

    def rest(self, ms=400):
        self.ms += ms


@pytest.mark.parametrize("strength,at_30,at_60,at_150", [(OFF, 1, 1, 1), (LOW, 1.75, 3.25, 4), (MEDIUM, 2.5, 5.5, 8), (HIGH, 4, 10, 16)])
def test_the_faster_the_further(strength, at_30, at_60, at_150):
    for every in (5, 20, 45):                                    # 45: while the screen is drawn
        d = Dial(strength)
        for rate, times in ((30, at_30), (60, at_60), (150, at_150)):
            d.rest(), d.spin(rate, 540, every)
            assert d.spin(rate, 990, every) / (10 * rate * 0.99) == pytest.approx(times, rel=0.09 if times < 16 else 0.03), (rate, every)


@pytest.mark.parametrize("strength", [LOW, MEDIUM, HIGH])
def test_slow_turning_is_exact(strength):
    """Up to 12 clicks a second, and a few clicks in a quick go."""
    d, rng = Dial(strength), random.Random(strength)
    for rate in (1, 4, 8, 12):
        at = d.hz
        assert d.spin(rate, 3000) == 30 * rate and d.spin(-rate, 3000) == -30 * rate and d.hz == at
    for _ in range(40):
        n = rng.choice((-2, -1, 1, 2))
        d.rest(rng.randrange(200, 900))
        before = d.hz
        d.h.write(TICKS, d.ms), d.h.turn("dial", n), d.passes(1)
        assert d.hz - before == 10 * n


def test_turning_back_starts_slowly_again():
    d = Dial(HIGH)
    d.spin(100, 600)
    at = d.hz
    d.h.turn("dial", -1), d.passes(1)
    assert d.hz == at - 10
    d.rest(10), d.h.write(TICKS, d.ms), d.h.turn("dial", -1), d.passes(1)
    assert d.hz == at - 20
    assert d.spin(-100, 600) < -5000


def test_it_goes_as_far_one_way_as_the_other():
    d = Dial(MEDIUM)
    up = d.spin(70, 1000)
    d.rest()
    assert up > 2500 and d.spin(-70, 1000) == -up


@pytest.mark.parametrize("step,size,most", [(0, 10, 16), (1, 100, 16), (2, 1000, 10), (3, 10_000, 1), (4, 100_000, 1), (5, 1_000_000, 1)])
def test_whole_steps_and_never_more_than_10_khz_a_click(step, size, most):
    d = Dial(HIGH, step, hz=14_123_450)
    for way in (1, -1):
        d.rest()
        moved = [d.spin(way * 100, 10) for _ in range(12 if step == 5 else 40)]
        assert all(m % size == 0 and 0 < way * m <= most * size for m in moved) and way * moved[-1] == most * size
    assert d.hz % size == 14_123_450 % size


def test_off_is_stock_and_so_is_everything_else_the_dial_does():
    rng = random.Random(3)
    turns = [(rng.choice((1, 1, 2, 5, -1, -3)), rng.choice((5, 10, 45, 300))) for _ in range(80)]
    seen = []
    for d in (Dial(OFF), Dial(OFF, patches=("head",))):
        log = []
        for n, ms in turns:
            d.rest(ms), d.h.write(TICKS, d.ms), d.h.turn("dial", n), d.h.call(0x0800D2B8)
            log.append(d.hz)
        seen.append(log)
    assert seen[0] == seen[1] and len(set(seen[0])) > 30
    d = Dial(HIGH)                                               # RIT
    d.hold(DIAL)
    at = d.hz
    for _ in range(10):
        d.rest(10), d.h.write(TICKS, d.ms), d.h.turn("dial", 1), d.passes(1)
    assert struct.unpack("<h", d.h.read(SETTINGS + 0x54, 2))[0] == 10 and d.hz == at


def test_a_memory_is_not_skipped():
    d = Dial(HIGH)
    d.h.write(FLAGS, d.h.word(FLAGS) | 0x40)
    assert all(d.h.call("faster", n) == n for n in (1, 1, 1, 3, 3, 3, 5, -5, 9, 9))


def test_every_number_of_clicks_and_every_pause():
    """The arithmetic itself, for clicks and pauses that no hand makes."""
    d, rng = Dial(HIGH), random.Random(1)
    t = 0xFFFFF000                                               # the ms counter runs over
    for _ in range(600):
        n = rng.choice((-400, -30, -2, -1, 1, 2, 30, 400))
        t = (t + rng.choice((0, 1, 9, 60, 127, 128, 129, 5000))) & 0xFFFFFFFF
        d.h.write(TICKS, struct.pack("<I", t))
        got = d.h.call("faster", n)
        assert 1 <= got / n <= 16.01, (n, got)
        assert d.h.call("faster", 0) == 0


def test_the_zoom_and_the_settings_beside_it_leave_each_other_alone():
    """They share a word. What is sent of it is only the zoom, and in its other bits what keyer-head has always sent there."""
    d = Desk()
    sent = []
    d.h.write(0x20007601, b"\1"), d.h.write(0x20007602, b"\0")
    d.h.returns(0, 0x0800E674, 0x080137FC, 0x08005324, 0x08005308)
    d.h.stub(0x080137D8, 0x080137D8, lambda p, n, *_: sent.append(d.h.read(p, n)))
    for more in (0, 0x1F):                                       # High, and a license that does not exist: every bit
        d.h.write(SETTINGS + 0x58, bytes([0, more]))
        span = lambda clicks: d.h.call(d.h.syms["span_knob"], clicks)
        for code, act in ((47, lambda: span(7)), (0, lambda: span(-40)), (52, lambda: span(12)), (0, lambda: d.hold(PRE)), (52, lambda: d.hold(PRE))):
            act()
            assert d.h.read(SETTINGS + 0x58, 4) == bytes([code, more, 0, 0])
            d.h.write(0x200075FC, 0), d.h.call(0x0800F914)
        if not more:
            before = sent[:]
            sent.clear()
    assert [f[0x58:0x5C] for f in sent] == [f[0x58:0x5C] for f in before] and len(sent) == 5 and sent[0][0x58] & 63 == 47
