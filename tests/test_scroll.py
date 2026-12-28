"""VFO Scroll: both units, with a band full of stations that have frequencies of their own."""
import struct

import numpy as np
import pytest
from unicorn.arm_const import UC_ARM_REG_D0

from emu import SETTINGS, UC_ARM_REG_R3, UC_HOOK_CODE, UC_HOOK_MEM_READ, UC_HOOK_MEM_WRITE, Head, Machine, build
from test_keyer import HEAD, MAIN
from test_peak import Plain
from test_settle import Radio
from test_zoom_main import AM, CW, CWR, FLAG, FRAME, PIXELS, SPANS, SSB, TAP, Z, block, dial, frame, levels, setup

LSB, SENT, LINK, PLACE, PLACE_IN = 0, 0x20007604, 0x2000D820, 0x2000D800, 0x20005688
CENTER, STRAIGHT, PUSH, PAGE = range(4)
MORE, HISTORY, NEWEST, SHOWN, SCOPE = SETTINGS + 0x59, 0x20005A5C, 0x200001F8, 0x20006F08, 0x200098A0
BLOCKS = 64                                                      # of 32 samples, from one picture to the next: 43 ms
HOME = 14_025_000


class Air:
    """What the receiver hears at 48 kHz, through stock's DC filter. The stations go on while it is tuned. raw: without that filter, which has
    an echo of every strong station nearby when the receiver moves."""

    def __init__(self, stations=(), noise=1e-5, seed=5, raw=False):
        self.raw = raw
        self.stations, self.noise, self.random = list(stations), noise, np.random.default_rng(seed)
        self.at, self.turned, self.x, self.y = 0, 0.0, 0, 0

    def block(self, receiver):
        n = np.arange(32)
        z = self.noise * (self.random.normal(size=32) + 1j * self.random.normal(size=32))
        for hz, level in self.stations:
            if abs(hz - receiver) < 24000:
                z = z + level * np.exp(-2j * np.pi * (hz * (self.at + n) / 48000 % 1)) * np.exp(2j * np.pi * (self.turned + receiver * n / 48000))
        self.at, self.turned = self.at + 32, (self.turned + receiver * 32 / 48000) % 1
        for i in range(0 if self.raw else 32):
            self.x, self.y = z[i], z[i] - self.x + 0.995 * self.y
            z[i] = self.y
        return np.stack([z.real, z.imag], 1).astype("<f4").tobytes()


def near(hz, code):
    """The place nearest to a frequency."""
    return (8 * hz + SPANS[code] // 40) // (SPANS[code] // 20)


def at(hz, place, code):
    """The column of a frequency."""
    step = SPANS[code] // 20
    return (2 * (8 * hz - place * step) + 161 * step) // (2 * step)


class Ear:
    """The main unit alone."""

    def __init__(self, code, mode=CW, stations=(), noise=1e-5, ave=1, pitch=700):
        self.m, self.code, self.mode, self.pitch, self.ave, self.air = setup(code, mode, pitch, ave), code, mode, pitch, ave, Air(stations, noise)

    def tune(self, hz, place=None, rit=0, xit=0, transmit=None):
        """place: of the scope, or "center". transmit: the frequency, if it does that."""
        self.place = near(hz, self.code) if place is None else place
        frame(self.m, self.code, self.mode, self.pitch, self.ave, rit, xit)
        self.m.write(FRAME + 2, bytes([0 if place == "center" else 128 + self.place - near(hz, self.code)])), self.m.write(FRAME + 4, hz)
        self.transmit, self.receiver = transmit is not None, hz + rit - dial(self.mode, self.pitch) if transmit is None else transmit
        self.m.call("tuned", *struct.unpack("<2I", struct.pack("<d", float(self.receiver))))

    def hear(self, blocks):
        for _ in range(blocks):
            if self.transmit:
                self.m.write(0x200056F8, block([lambda n: np.full(32, 10 + 0j)], 0, 32)), self.m.call("feed_transmitted")
            else:
                self.m.write(0x200058FC, self.air.block(self.receiver)), self.m.call("feed_received")

    def full(self):
        """Long enough for a whole new picture."""
        self.hear(40 * {48000: 1, 16000: 2, 8000: 4}.get(max(n for n in (48000, 16000, 8000, 4000) if n <= SPANS[self.code] or n == 4000), 8))

    def look(self):
        """dB, whether the head gets them or not."""
        return levels(self.m)

    def sent(self):
        """Which columns the head gets, and the word that goes with them."""
        self.look(), self.m.write(PIXELS, struct.pack("<H", 9) * 160), self.m.call("send_levels", PIXELS, LINK, 160)
        got = np.frombuffer(self.m.read(LINK, 320), "<u2")
        assert set(got) <= {0, 9}
        return got == 9, self.m.word(PLACE) & 0xFFFFFFFF


class Both:
    """The two units. Every step is one picture: the head's settings go to the main unit, and that sends what it has heard since."""

    def __init__(self, way, code=48, hz=14_025_000, mode=CW, stations=(), noise=1e-5, ave=3, pitch=700):
        self.head, self.main, self.air = Head(*HEAD, mode=mode, freq=hz), setup(0, mode, pitch, patch=MAIN), Air(stations, noise)
        self.mode, self.pitch = mode, pitch
        h = self.head
        h.write(MORE, struct.pack("<H", way << 9)), h.write(SETTINGS + 0x58, bytes([code]))
        h.write(SETTINGS + 0x50, pitch << 4), h.write(SETTINGS + 0x30, ave << 20)
        self.code, self.step, self.transmit, self.places = code, SPANS[code] // 20, False, []
        self.run(12)

    @property
    def hz(self):
        return self.head.word(SETTINGS + 4)

    @hz.setter
    def hz(self, hz):
        self.head.write(SETTINGS + 4, hz)

    def offsets(self, rit=0, xit=0):
        self.head.write(SETTINGS + 0x54, (2 * xit & 0xFFFF) << 16 | rit & 0xFFFF)
        self.rit, self.xit = rit, xit

    rit = xit = 0

    def frame(self):
        """What the head sends, and what the main unit then does with the synthesizer."""
        h, m = self.head, self.main
        h.write(SENT, h.read(SETTINGS, 0x60)), h.call("before_crc")
        m.write(FRAME, h.read(SENT, 0x60))
        sent = h.word(SETTINGS + 0x14) if h.word(SETTINGS + 0x24) & 2 else self.hz                    # split: with the other VFO
        self.receiver = sent + self.xit if self.transmit else self.hz + self.rit - dial(self.mode, self.pitch)
        m.call("tuned", *struct.unpack("<2I", struct.pack("<d", float(self.receiver))))

    def hear(self, blocks):
        for _ in range(blocks):
            if self.transmit:
                self.main.write(0x200056F8, block([lambda n: np.full(32, 10 + 0j)], 0, 32)), self.main.call("feed_transmitted")
            else:
                self.main.write(0x200058FC, self.air.block(self.receiver)), self.main.call("feed_received")

    def picture(self):
        m = self.main
        m.write(FLAG, b"\1"), m.call(0x08008034)
        m.call("send_levels", PIXELS, LINK, 160)
        self.levels, self.place = np.frombuffer(m.read(LINK, 320), "<u2").astype(int), m.word(PLACE) & 0xFFFFFFFF
        self.head.spectrum(self.levels, self.transmit, self.place)
        return self.levels

    def run(self, pictures, clicks=0, each=BLOCKS):
        """clicks: the dial turns by so many Hz with every settings frame, of which there are more than pictures here."""
        for _ in range(pictures):
            for _ in range(BLOCKS // each):
                self.hz += clicks
                self.frame()
                self.main.write(0x20005AE8, bytes([self.transmit]))
                self.hear(each)
            self.picture()
        return self.head.rgb()


# ---- the main unit ----

@pytest.mark.parametrize("code", SPANS)
@pytest.mark.parametrize("mode,pitch", [(SSB, 700), (CW, 700), (CWR, 600), (AM, 700)])
def test_every_station_has_its_own_column(code, mode, pitch):
    """It depends on the frequency of the station and on where the scope is, and on nothing else."""
    step, home = SPANS[code] // 20, near(HOME, code)
    places = [home + px for px in (-55, -20, 9, 40)]
    e = Ear(code, mode, [(k * step / 8, 1e-3) for k in places], pitch=pitch)
    for hz, place, rit in ((HOME, home, 0), (HOME + 1230, home, -300), (HOME - 10, home + 15, 500), (HOME - 670, home - 30, 0)):
        if abs(near(hz, code) - place) < 128:
            e.tune(hz, place, rit), e.full(), e.look()
            p = e.look()
            columns = [80 + k - place for k in places]
            assert all(p[x] == p[max(x - 3, 0):x + 4].max() for x in columns), (hz, place, rit)
            assert max(p[x] for x in range(160) if min(abs(x - c) for c in columns) > 4) < min(p[x] for x in columns) - 25
            assert e.sent()[1] == 1 << 31 | list(SPANS).index(code) << 16 | place & 0xFFFF


def turning(code, stands, ave=3, pictures=16):
    """Pictures of two stations: 10 while nothing moves, and then while the dial goes by 60 columns in 0.7 s. In dB, moved to where they were."""
    step, home = SPANS[code] // 20, near(HOME, code)
    e = Ear(code, SSB, [((home + px) * step / 8, 1e-3) for px in (-15, 74)], ave=ave)
    e.air.raw = True
    place = "center" if stands is None else home
    e.tune(HOME, place), e.hear(512)
    still = [(e.hear(BLOCKS), e.look())[1] for _ in range(16)][6:]
    rows, hz = [], float(HOME)
    for _ in range(pictures):
        for _ in range(8):
            hz += 60 * step / 8 / pictures / 8
            e.tune(round(hz / 10) * 10, home if stands else None if stands is False else "center"), e.hear(8)
        moved = (0 if stands else near(round(hz / 10) * 10, code) - home)
        p = e.look()
        rows.append([p[x - moved] if 0 <= x - moved < 160 else np.nan for x in range(160)])
    return np.array(still), np.array(rows)


STATIONS = np.array([min(abs(x - c) for c in (65, 154)) < 4 for x in range(160)])


@pytest.mark.parametrize("stands", [True, False])
@pytest.mark.parametrize("code", [0, 42, 45, 48, 52, 55])
def test_the_picture_stays_sharp_while_the_dial_turns(code, stands):
    still, rows = turning(code, stands)
    usual = still.mean(0)
    for x in (65, 154):
        got = rows[:, x][~np.isnan(rows[:, x])]
        assert len(got) == 16 and abs(got - usual[x]).max() < 1
    away = (rows - usual)[:, ~STATIONS]
    assert np.nanmax(away) < 14 and abs(np.nanmedian(away)) < 2


@pytest.mark.parametrize("code", [45, 48, 55])
def test_in_center_it_does_not(code):
    """Which shows that the test above would notice."""
    still, rows = turning(code, None)
    assert np.nanmin(still.mean(0)[154] - rows[-1][154]) > 5


@pytest.mark.parametrize("code", [0, 45, 48, 55])
def test_no_hole_where_the_receiver_is(code):
    """Nor a hill. The receiver has just moved there, so that the filters for DC had other frequencies before."""
    e, rows = Ear(code, noise=1e-4), []
    e.tune(HOME - 90), e.hear(200), e.tune(HOME, near(HOME, code) + 7), e.full()
    for _ in range(40):
        e.hear(BLOCKS), rows.append(e.look())
    level = 10 * np.log10(np.mean(10 ** (np.array(rows) / 10), 0))
    x = at(HOME - 700, e.place, code) if code < 55 else 80 - 7 - 70
    assert abs(level[max(x - 2, 0):x + 3] - np.median(level)).max() < 3


@pytest.mark.parametrize("code,first,last", [(0, 0, 135), (41, 0, 154), (42, 0, 159)])
def test_what_is_not_received_is_empty(code, first, last):
    """The passband is 50 columns to the left. The receiver has 24 kHz, and a bit, to both sides."""
    e, step = Ear(code), SPANS[code] / 160
    for side in (-1, 1):
        e.tune(HOME, near(HOME, code) - 50 * side), e.full()
        got = e.sent()[0]
        want = np.array([abs(near(HOME, code) * step - 50 * side * step + (x - 80) * step - (HOME - 700)) <= 25200 for x in range(160)])
        assert (got == want).all() and (code == 42 or not want.all())


@pytest.mark.parametrize("narrow,wide", [(51, 50), (51, 48), (55, 47), (48, 45), (50, 44), (47, 41), (51, 0)])
def test_new_space_fills_after_zooming_out(narrow, wide):
    """Whenever that happens. How often the receiver's samples are counted depends on the span, and up to V1.123 the count could get out of step
    with a new span. What the dial reached from then on stayed empty for good."""
    by, new = SPANS[wide] // 40, Ear(wide, noise=1e-3)           # a radio that starts there
    new.tune(HOME + 40 * by, near(HOME + 40 * by, wide) - 40), new.full()
    want, _ = new.sent()
    assert want.all() if wide > 41 else want.sum() > 100         # the rest of a wide scope is out of the receiver's reach
    for blocks in range(1, 17):
        e = Ear(narrow, noise=1e-3)
        e.tune(HOME), e.hear(blocks)
        e.code = wide
        e.tune(HOME), e.full()
        for n in range(1, 41):                                   # Push: in the end this is a whole scope further
            e.tune(HOME + n * by, near(HOME + n * by, wide) - 40), e.hear(8)
        e.full()
        there, _ = e.sent()
        assert (there == want).all(), (blocks, np.flatnonzero(there != want))


@pytest.mark.parametrize("code,soonest,latest", [(42, 0, 45), (45, 43, 90), (48, 85, 130), (55, 0, 260)])
def test_after_a_jump_only_what_has_been_heard(code, soonest, latest):
    """There is a strong station where the scope gets to. Until the ring has all of it, that part is empty. It is never seen anywhere else. ms"""
    step, home = SPANS[code] // 20, near(HOME, code)
    e = Ear(code, stations=[((home + 110) * step / 8, 3e-3)], noise=1e-5)
    dial_there = round((home + 40) * step / 8)
    e.tune(dial_there, home), e.hear(600)
    usual = np.array([(e.hear(BLOCKS), e.look())[1] for _ in range(8)])
    e.tune(dial_there, home + 60)
    seen, level = [], []
    for n in range(8):
        e.hear(BLOCKS // 2)
        got, word = e.sent()
        p = e.look()
        assert word & 0xFFFF == home + 60 & 0xFFFF and got[:95].all()
        shown = got & (abs(np.arange(160) - 130) > 12)
        assert p[shown].max() < usual.max() + 12, n
        if got[130]:
            level.append(p[130])                                 # not before all of it is there
        if got.all():
            seen.append((n + 1) * BLOCKS / 2 * 2 / 3)
            assert p.argmax() == 130
    assert soonest <= seen[0] <= latest and max(level) - min(level) < 0.5


@pytest.mark.parametrize("code,ave,most", [(45, 1, 24), (48, 1, 17), (48, 8, 15)])
def test_a_jump_to_a_very_strong_station(code, ave, most):
    """85 dB above the noise. It must not come in at once, or the whole scope lights up."""
    step, home = SPANS[code] // 20, near(HOME, code)
    e = Ear(code, stations=[((home + 110) * step / 8, 3e-2)], noise=1e-5, ave=ave)
    e.air.raw = True
    e.tune(HOME + 5 * step, home), e.hear(600)
    usual, rise = max((e.hear(BLOCKS), e.look().max())[1] for _ in range(4)), []
    e.tune(HOME + 5 * step, home + 60)
    for _ in range(9):
        e.hear(24)
        rise.append(e.look()[e.sent()[0] & (abs(np.arange(160) - 130) > 12)].max() - usual)
    assert max(rise) < most and max(rise[6:]) < 5


@pytest.mark.parametrize("code,ave", [(45, 3), (45, 8), (48, 8)])
def test_no_ghost_at_the_other_edge(code, ave):
    """1024 bins are more than the scope is wide, but after a jump some of them are for other frequencies than before."""
    step, home, wide = SPANS[code] // 20, near(HOME, code), 48000 * 160 // SPANS[code] // {45: 2, 48: 4}[code]
    e = Ear(code, stations=[((home - 75) * step / 8, 1e-3)], ave=ave)
    e.air.raw = True
    e.tune(HOME, home), e.hear(600)
    for _ in range(12):
        e.hear(BLOCKS), e.look()
    e.tune(HOME + 9 * step, home + 92)
    ghost, level = 80 - 75 - 92 + wide, []
    assert 100 < ghost < 157
    for _ in range(12):
        e.hear(BLOCKS)
        if e.sent()[0][ghost]:
            level.append(e.look()[ghost - 2:ghost + 3].max())
    assert len(level) > 5 and max(level) < np.median(level) + 15


@pytest.mark.parametrize("code,clean", [(0, 125), (45, 92), (48, 92), (55, 80)])
def test_nothing_is_added_to_a_strong_station(code, clean):
    """The turning has to be exact: anything that is wrong the same way in every block has lines of its own."""
    e = Ear(code, stations=[(near(HOME, code) * SPANS[code] / 160 + 20 * SPANS[code] / 160, 0.1)], noise=0)
    e.air.raw = True
    e.tune(HOME, near(HOME, code) + 3), e.full(), e.look()
    p = e.look()
    assert p.argmax() == 97 and np.delete(p, range(90, 105)).max() < p.max() - clean


@pytest.mark.parametrize("code", [0, 42, 45, 50, 55])
@pytest.mark.parametrize("mode", [SSB, CW, AM])
def test_what_is_sent_has_its_column_too(code, mode):
    e, home = Ear(code, mode), near(HOME, code)
    for hz, place, xit in ((HOME, home, 0), (HOME + 20 * SPANS[code] // 160, home, 200), (HOME, home + 30, -100)):
        e.tune(hz, place), e.hear(60)
        e.tune(hz, place, xit=xit, transmit=hz + xit), e.hear(40)
        x, p = at(hz + xit, place, code), e.look()
        far = abs(np.arange(160) - x) > 40
        assert abs(p.argmax() - x) <= 1 and p[far].max() < p.max() - 40                   # a carrier that has just started, and not one from before
        assert e.sent()[1] & 0xFFFF == place & 0xFFFF
        e.full()
        assert e.look().argmax() == x


def test_a_carrier_off_the_scope_is_shown_as_in_center():
    pictures = []
    for place in (None, "center"):
        e = Ear(50)
        e.tune(HOME, place), e.hear(300), e.tune(HOME, place, transmit=HOME + 9000), e.hear(300)
        pictures.append(e.look())
        assert e.sent()[1] == 0
    assert (pictures[0] == pictures[1]).all() and pictures[0].argmax() == 80


def test_the_receivers_ring_waits_while_the_radio_transmits():
    """After it, the picture from before is there again at once, also if the dial has been turned meanwhile."""
    step, home = SPANS[48] // 20, near(HOME, 48)
    e = Ear(48, stations=[((home + 20) * step / 8, 1e-3)])
    e.tune(HOME), e.hear(400), e.look()
    e.tune(HOME, transmit=HOME), e.hear(100), e.look()
    e.tune(HOME + 500), e.m.write(0x20003028, 80), e.hear(1), e.m.write(0x20003028, 0), e.hear(3)
    assert e.look().argmax() == at((home + 20) * step / 8, near(HOME + 500, 48), 48) == 90


def test_center_sends_what_stock_sends():
    m = setup(0)
    m.write(PIXELS, np.arange(160, dtype="<u2").tobytes())
    m.call("send_levels", PIXELS, LINK, 160)                     # before the first picture
    assert m.read(LINK, 320) == m.read(PIXELS, 320) and m.word(PLACE) == 0
    e = Ear(48)
    e.tune(HOME), e.full(), e.tune(HOME, "center"), e.full()
    got, word = e.sent()
    assert got.all() and word == 0


SITES = 0x0800BA5E, 0x0800BFB8, 0x0800C14C, 0x0800C2F0, 0x0800C76A
TUNED = Z + 24 + 2 * TAP + 4096 + 8


@pytest.mark.parametrize("site", SITES)
def test_the_main_unit_knows_where_the_radio_is_tuned(site):
    """The frequency gets to the synthesizer as before, and only then the scope knows it."""
    m, seen = Machine(*MAIN), []
    table, driver = 0x2000BC68, 0x080057A8
    m.write(table, struct.pack("<2I", 0, driver | 1))
    m.u.hook_add(UC_HOOK_CODE, lambda uc, *_: seen.append((uc.reg_read(UC_ARM_REG_D0), m.word(TUNED))), begin=driver, end=driver)
    for hz in (0.0, 500_000.0, 14_025_000.0, 14_024_300.0, 29_999_999.0, 53_999_999.0, 7_000_000.125):
        before = m.word(TUNED)
        bits = struct.unpack("<Q", struct.pack("<d", hz))[0]
        m.u.reg_write(UC_ARM_REG_D0, bits), m.u.reg_write(UC_ARM_REG_R3, table)
        m.run_code(site, site + 4, m.stack - 0x100)
        assert seen.pop() == (bits, before) and not seen and m.word(TUNED) == int(8 * hz)


def test_there_are_no_other_places_where_it_is_tuned():
    stock, ours = build("main")[0], build(*MAIN)[0]
    calls = [i for i in range(0, len(stock) - 4, 2) if stock[i:i + 4] == bytes.fromhex("5b689847")]
    assert [0x08004000 + i for i in calls if b"\x68\xbc\x00\x20" in stock[i - 0x10:i + 0x400]] == list(SITES)
    assert all(ours[i:i + 4] != stock[i:i + 4] for i in (site - 0x08004000 for site in SITES))


@pytest.mark.parametrize("code", [0, 45, 48, 55])
def test_the_interrupt_has_time_for_it(code):
    """There are 120,000 cycles from one to the next, and stock needs less than a third of them."""
    e, count = Ear(code), [0]
    e.tune(HOME), e.full()
    e.tune(HOME, near(HOME, code) + 60)                          # the filters follow
    e.m.u.hook_add(UC_HOOK_CODE, lambda *_: count.__setitem__(0, count[0] + 1))
    e.hear(1)
    assert 1000 < count[0] < 10000


# ---- the link ----

@pytest.mark.parametrize("mode", range(8))
def test_stocks_main_unit_has_no_use_for_byte_or_word(mode):
    r, read, written = Radio(stock=True, mode=mode), set(), []
    r.u.hook_add(UC_HOOK_MEM_READ, lambda uc, kind, at, size, *_: read.update(range(at, at + size)), begin=r.FRAME, end=r.FRAME + 0x5F)
    r.u.hook_add(UC_HOOK_MEM_WRITE, lambda *a: written.append(a[2]), begin=PLACE, end=PLACE + 3)
    r.ready(), r.passes(2), r.key(0xFF, mode in (CW, CWR)), r.passes(2), r.key(0, mode in (CW, CWR)), r.passes(2)
    assert r.FRAME + 9 in read and not read & set(range(r.FRAME, r.FRAME + 4)) and set(written) <= {PLACE} and r.word(PLACE) == 0


def test_nor_has_stocks_head():
    d, read = Plain("head"), []
    d.h.u.hook_add(UC_HOOK_MEM_READ, lambda *a: read.append(a[2]), begin=PLACE_IN, end=PLACE_IN + 3)
    d.h.u.hook_add(UC_HOOK_MEM_READ | UC_HOOK_MEM_WRITE, lambda *a: read.append(a[2]), begin=SCOPE, end=SCOPE + 11)       # what we keep there
    for key in (0x42, 0x14, 0x12, 0x11, 0x24, 0x22, 0x21, 0x41, 0x84, 0x82, 0x81, 0x18, 0x28, 0x48, 0x88, 0x101, 0x102, 0x104):
        d.press(key), d.turn(2)
        d.h.turn("filter", 1), d.h.turn("volume", 1), d.passes(2), d.h.spectrum([5] * 160)
        assert d.h.read(SETTINGS, 4) == bytes.fromhex("55aa0000") and not read


# ---- the head: where the scope is ----

APART = [20, 20, 25, 32, 16, 20, 25, 16, 20, 25, 16, 20, 25, 32, 16, 20]                    # columns between two lines of the grid
GRID, TX_LINE, RX_LINE = 0x4208, 0x05FF, 0xFE4C
LEVELS = np.arange(160) % 7 + 5


class Scope:
    """The head alone. look() is a picture from the main unit, made for where the scope was with the last one, or for a place given."""

    def __init__(self, way, code=48, mode=CW, hz=HOME, patches=HEAD, pitch=700):
        self.h, self.code, self.pitch = Head(*patches, mode=mode, freq=hz), code, pitch
        self.h.write(MORE, struct.pack("<H", way << 9)), self.h.write(SETTINGS + 0x58, bytes([code])), self.h.write(SETTINGS + 0x50, pitch << 4)
        self.h.write(SETTINGS + 0x14, hz), self.h.write(SETTINGS + 0x18, self.h.read(SETTINGS + 8, 4))
        self.rit = self.xit = 0

    def set(self, hz=None, rit=None, xit=None, mode=None, code=None, split=None):
        h, words = self.h, {4: hz}
        self.rit, self.xit, self.code = (old if new is None else new for old, new in ((self.rit, rit), (self.xit, xit), (self.code, code)))
        words[0x54] = (2 * self.xit & 0xFFFF) << 16 | self.rit & 0xFFFF
        for off, word in words.items():
            if word is not None:
                h.write(SETTINGS + off, word)
        if mode is not None:
            h.write(SETTINGS + 9, bytes([mode]))
        if split is not None:
            h.write(SETTINGS + 0x24, h.word(SETTINGS + 0x24) & ~2 | (2 if split else 0)), h.write(SETTINGS + 0x14, split or HOME)
        h.write(SETTINGS + 0x58, bytes([self.code]))

    @property
    def place(self):
        return self.h.word(SCOPE + 4)

    @property
    def hz(self):
        return self.h.word(SETTINGS + 4)

    @property
    def step(self):
        return SPANS[self.code] // 20

    def word(self, place):
        return 1 << 31 | list(SPANS).index(self.code) << 16 | place & 0xFFFF

    def look(self, levels=LEVELS, place=None, transmit=False, word=None):
        self.h.spectrum(levels, transmit, self.word(self.place if place is None else place) if word is None else word)
        return self.place

    def edges(self):
        """Of the passband, in Hz from the dial with RIT 0."""
        h, mode = self.h, self.h.read(SETTINGS + 9, 1)[0]
        h.call(0x08008C6C, mode, self.pitch)
        low, high = h.word(0x20005670), h.word(0x20005674)
        low = -high if mode > 5 else low
        return [edge - dial(mode, self.pitch) for edge in ((-high, -low) if mode in (0, 1, 5) else (low, high))]

    def shown(self):
        """From the lowest to the highest frequency that has to be in view, as columns with their fraction."""
        (a, b), xit = self.edges(), 0 if self.h.word(SETTINGS + 0x24) & 2 else self.xit
        ends = min(a, 0) + min(self.rit, xit, 0), max(b, 0) + max(self.rit, xit, 0)
        return [80.5 + (8 * (self.hz + end) - self.place * self.step) / self.step for end in ends]

    def passband(self):
        """The first and the last column that is drawn in its colour."""
        row = self.h.lcd[76 + 20]
        teal = [x for x in range(160) if row[x] not in (0, GRID, TX_LINE, RX_LINE)]
        return teal[0], teal[-1]

    def grid(self):
        self.h.lcd[:] = 0
        self.look([0] * 160)
        rows = self.h.lcd[76 + 20]
        return tuple([x for x in range(160) if rows[x] in colours] for colours in ((GRID, 0x7384), (TX_LINE,), (RX_LINE,)))


def walk(s, steps, seed=1, far=True):
    """Turns the dial and everything else that moves the passband."""
    rng = np.random.default_rng(seed)
    for n in range(steps):
        kind = rng.integers(12)
        if kind < 8:
            s.set(hz=s.hz + int(rng.choice([-1, 1])) * int(rng.choice([10, 50, 300, 1000, 2500])))
        elif kind == 8:
            s.set(rit=int(rng.integers(-500, 501)))
        elif kind == 9:
            s.set(xit=int(rng.integers(-500, 501)))
        elif kind == 10 and far:
            s.set(hz=int(rng.choice([7_030_000, 14_025_000, 28_400_000, 1_810_000, 14_100_000])))
        elif kind == 11 and far:
            s.set(mode=int(rng.integers(8)))
        yield n


def test_a_radio_that_never_set_it_has_center():
    s = Scope(CENTER)
    s.look()
    assert s.h.read(MORE, 2) == b"\0\0" and s.h.call("place_code") == 0


@pytest.mark.parametrize("code", [0, 45, 48, 55])
@pytest.mark.parametrize("mode", [SSB, CW, CWR, AM])
def test_center_draws_what_there_was_without_it(code, mode):
    units = [Scope(CENTER, code, mode, patches=tuple(n for n in HEAD if n not in out)) for out in ((), ("scroll-head", "menu-head", "version-head"))]
    walks = [walk(s, 40, far=mode == CW) for s in units]
    rng = np.random.default_rng(2)
    for n in walks[0]:
        next(walks[1])
        levels = rng.integers(0, 37, 160)
        for s in units:
            s.look(levels, word=0)
        if n % 4 == 0:
            assert (units[0].h.lcd == units[1].h.lcd).all()
        assert all(units[0].h.read(where, size) == units[1].h.read(where, size) for where, size in ((HISTORY, 4800), (SHOWN, 320), (0x20007048, 320)))


@pytest.mark.parametrize("code", [0, 42, 47, 55])
def test_straight_has_the_dial_in_the_middle(code):
    s = Scope(STRAIGHT, code)
    for _ in walk(s, 60):
        assert s.look() == near(s.hz, code) and s.h.call("place_code") == 128


@pytest.mark.parametrize("code,mode", [(0, CW), (41, SSB), (42, CW), (42, SSB), (43, SSB)])
@pytest.mark.parametrize("way", [PUSH, PAGE])
def test_nothing_on_the_scope_is_out_of_reach(way, code, mode):
    """Tuning far down, and up again: from 32 kHz on the last columns on the other side stayed empty, 18 at 32 kHz, until V1.129. Both units."""
    b = Both(way, code, mode=mode, hz=14_200_000 if mode == SSB else 14_050_000)
    for by in (-30, 30):
        for _ in range(26):
            b.hz += by * 50
            b.hear(6), b.frame(), b.picture()
        b.hear(60), b.frame(), b.picture(), b.frame(), b.hear(60), b.picture()
        b.main.write(PIXELS, struct.pack("<H", 9) * 160), b.main.call("send_levels", PIXELS, LINK, 160)
        got = np.frombuffer(b.main.read(LINK, 320), "<u2")
        assert (got == 9).all() and b.place >> 31, (by, np.flatnonzero(got != 9))
    # and with Push the passband goes to the side as far as it may
    away = abs((b.head.word(SCOPE + 4) * (SPANS[code] / 160) - (b.hz - dial(mode, b.pitch))) / (SPANS[code] / 160))
    assert way == PAGE or away > {0: 1.5, 41: 17, 42: 40}.get(code, 40)


@pytest.mark.parametrize("code", [0, 41, 42, 45, 48, 50, 52])
@pytest.mark.parametrize("way", [PUSH, PAGE])
@pytest.mark.parametrize("mode", [CW, SSB])
def test_the_passband_is_always_in_view(way, code, mode):
    """In Push and Page the scope only moves if it has to: when the passband comes within 16 columns of an edge, or the receiver does not hear
    what would be on the other one."""
    s, stood, step = Scope(way, code, mode), 0, SPANS[code] / 160
    hears = 25200 / step - 80                                    # so many columns it may be away from the receiver
    s.look()
    for _ in walk(s, 150):
        a, b = s.shown()
        before, after = s.place, s.look()
        width, (c, d) = b - a, s.shown()
        receiver = (s.hz + s.rit - dial(s.h.read(SETTINGS + 9, 1)[0], s.pitch)) / step
        away = after - receiver
        assert abs(away) <= max(hears, 0) + 0.1 or way == PAGE and code in (0, 41)
        if width > 128.5 or (way == PAGE and code in (0, 41)):
            assert after == near(s.hz, code)
        elif width < 126.5:
            assert c > 15 and d < 145, (a, b, c, d)
            if max(abs(away), abs(before - receiver)) > hears - 2.6:
                stood += after == before
                assert way == PUSH or after == before or abs((c + d) / 2 - 80.5) <= 1.5                          # it jumps earlier, too
            elif a > 17 and b < 143:
                assert after == before
                stood += 1
            elif after == before:
                assert a > 15 and b < 145                         # rounded: just as well
            elif way == PAGE or b < 0 or a > 160:
                assert abs((c + d) / 2 - 80.5) <= 1.5             # the passband is in the middle again
            elif a < 15:
                assert before - after == pytest.approx(16 - a, abs=1.6)
            elif b > 145:
                assert after - before == pytest.approx(b - 144, abs=1.6)
            assert s.look() == after                              # and there it stays
    assert stood > 10 or (way == PAGE and code in (0, 41)) or (mode == SSB and code >= 50)


@pytest.mark.parametrize("way", [PUSH, PAGE])
def test_no_room_for_the_passband(way):
    s = Scope(way, 55, SSB)
    for _ in walk(s, 40, far=False):
        assert s.look() == near(s.hz, 55) and s.h.call("place_code") == 128


def waterfall(s, seed=1):
    """Fills it, and returns a function for what became of it after the next picture: (its rows without the new one, the same ones before)."""
    rows = np.random.default_rng(seed).integers(1, 65536, (15, 160)).astype("<u2")
    s.h.write(HISTORY, rows.tobytes())

    def after():
        now, new = np.frombuffer(s.h.read(HISTORY, 15 * 320), "<u2").reshape(15, 160), (s.h.read(NEWEST, 1)[0] + 1) % 15
        return tuple(np.delete(part, new, 0) for part in (now, rows))
    return after


@pytest.mark.parametrize("way", [STRAIGHT, PUSH, PAGE])
def test_a_new_span_or_way_starts_in_the_middle(way):
    s = Scope(PUSH, 48)
    s.look(), s.set(hz=HOME + 2500), s.look()
    s.h.write(MORE, struct.pack("<H", way << 9))
    s.set(code=48 if way != PUSH else 47)
    after, was = waterfall(s), s.place
    by = s.look() - was
    assert abs(s.place - near(s.hz, s.code)) <= 1
    now, before = after()
    if way == PUSH:
        assert (now == before).all()                             # they are of another scale
    else:
        assert 0 < by < 160 and (now[:, :160 - by] == before[:, by:]).all() and len(np.unique(now[:, 160 - by:])) == 1


@pytest.mark.parametrize("ways", [(CENTER, STRAIGHT), (CENTER, PUSH), (STRAIGHT, PUSH), (PUSH, PAGE), (PAGE, STRAIGHT), (PUSH, CENTER)])
def test_the_other_vfo_with_another_way(ways):
    """With Full each VFO has its own. What A has heard is not in the waterfall of B, unless B has Center, which is stock."""
    s = Scope(ways[0], 48)
    s.look(), s.set(hz=HOME + 1500), s.look()
    after = waterfall(s)
    s.set(hz=7_030_000), s.h.write(MORE, struct.pack("<H", ways[1] << 9))
    s.look()
    now, before = after()
    assert abs(s.place - near(s.hz, 48)) <= 1
    assert (now == before).all() if ways[1] == CENTER else len(np.unique(now)) == 1


@pytest.mark.parametrize("way", [STRAIGHT, PUSH, PAGE])
def test_what_is_on_the_screen_goes_along(way):
    """The waterfall and the levels: by whole columns, and what comes in is empty."""
    s, rng, moves = Scope(way, 48), np.random.default_rng(3), set()
    s.look()
    empty = s.h.call("waterfall_colour", 0)
    empty = empty >> 8 & 0xF800 | empty >> 5 & 0x7E0 | empty >> 3 & 0x1F
    for _ in walk(s, 120):
        old = rng.integers(0, 65536, (15, 160)).astype("<u2")
        shown = rng.integers(1, 37, 160).astype("<u2")
        s.h.write(HISTORY, old.tobytes()), s.h.write(SHOWN, shown.tobytes())
        newest, before = s.h.read(NEWEST, 1)[0], s.place
        seen = []
        look = lambda *_: seen.append(np.frombuffer(s.h.read(SHOWN, 320), "<u2").copy())
        hook = s.h.u.hook_add(UC_HOOK_CODE, look, begin=0x0800A398, end=0x0800A398)
        by = s.look() - before
        s.h.u.hook_del(hook)
        want = np.full((15, 160), empty)
        for x in range(160):
            if 0 <= x + by < 160:
                want[:, x] = old[:, x + by]
        got = np.frombuffer(s.h.read(HISTORY, 15 * 320), "<u2").reshape(15, 160)
        rows = [n for n in range(15) if n != newest]
        assert (got[rows] == want[rows]).all(), by
        assert (seen[0] == [shown[x + by] if 0 <= x + by < 160 else 0 for x in range(160)]).all()
        moves.add(int(np.sign(by)) * min(abs(by), 200))
    assert {200, -200} <= moves and len(moves) > 8


def test_a_picture_that_was_made_for_another_place():
    """The dial has turned since. What it shows is drawn where it belongs. Without a place, or for another span, it is drawn as it is."""
    s, new = Scope(PUSH, 48), 0x20007048
    s.look()
    for by in (0, 1, -3, 40, 159, -159, 160, 5000, -5000):
        s.look(place=s.place - by)
        got = np.frombuffer(s.h.read(new, 320), "<u2")
        assert (got == [LEVELS[x + by] if 0 <= x + by < 160 else 0 for x in range(160)]).all(), by
    for word in (0, s.word(s.place + 9) ^ 1 << 16, 0x12345678):
        s.look(word=word)
        assert (np.frombuffer(s.h.read(new, 320), "<u2") == LEVELS).all()


@pytest.mark.parametrize("code", SPANS)
def test_the_grid_stands_with_the_scope(code):
    """In Push and Page the lines are at round frequencies: whole multiples of what is between two of them. In Straight one is at the dial."""
    apart, step = APART[list(SPANS).index(code)], SPANS[code] // 20
    for way in (STRAIGHT, PUSH, PAGE):
        s = Scope(way, code)
        for hz in (HOME, HOME + 7 * step, HOME + 25 * step):
            s.set(hz=hz)
            lines = s.grid()[0]
            assert len(lines) >= 159 // apart - 1                # one may be behind the dial's
            standing = way == PUSH or (way == PAGE and code not in (0, 41))
            for x in lines:
                assert ((s.place + x - 80) % apart if standing else (x - 80) % apart) == 0


@pytest.mark.parametrize("mode", [LSB, SSB, CW, CWR, AM])
@pytest.mark.parametrize("way,code", [(STRAIGHT, 0), (STRAIGHT, 48), (PUSH, 0), (PUSH, 45), (PUSH, 48), (PAGE, 48), (PAGE, 43)])
def test_all_lines_are_at_their_frequencies(way, code, mode):
    s = Scope(way, code, mode)
    s.look()
    for hz, rit, xit in ((HOME, 0, 0), (HOME + 1500, 0, 0), (HOME + 1500, 300, 0), (HOME + 1700, 0, -400), (HOME + 1200, -500, 500)):
        s.set(hz=hz, rit=rit, xit=xit)
        _, sent, heard = s.grid()
        assert sent == [at(hz + xit, s.place, code)] and heard == ([at(hz + rit, s.place, code)] if at(rit + hz, s.place, code) != sent[0] else [])
        a, b = s.passband()
        c, d = (min(max(80.5 + (8 * (hz + rit + edge) - s.place * s.step) / s.step, 0), 159) for edge in s.edges())
        assert a == pytest.approx(c, abs=1.6) and b == pytest.approx(d, abs=1.6)


def test_split_to_a_frequency_on_the_scope():
    """The scope stands still while the radio transmits there."""
    s = Scope(PUSH, 48)
    s.set(split=HOME + 2000), s.look()
    place = s.look()
    assert s.grid()[1] == [at(HOME + 2000, place, 48)]
    s.look(transmit=True)
    assert s.place == place and s.h.call("column", 0) == at(HOME + 2000, place, 48) == s.h.call("column", 0)
    s.look()
    assert s.place == place


def test_xit_is_the_other_vfos_in_split():
    """So it does not move the scope."""
    s = Scope(PUSH, 48)
    s.look(), s.set(hz=HOME + 2500), s.look()
    place = s.place
    s.set(split=HOME + 9000, xit=500)
    assert s.look() == place
    s.set(split=0)
    assert s.look() > place


def test_split_to_one_that_is_not():
    """Transmitting is shown as in Center then, and nothing in the waterfall moves."""
    pictures = []
    for way in (CENTER, STRAIGHT, PUSH, PAGE):
        s = Scope(way, 50)
        s.set(split=HOME + 9000), s.look(), s.look()
        rows, place = s.h.read(HISTORY, 15 * 320), s.place
        s.h.write(SHOWN, bytes(320))
        s.look(transmit=True, word=0)
        now, row = s.h.read(HISTORY, 15 * 320), (s.h.read(NEWEST, 1)[0] + 1) % 15
        assert all(now[320 * n:320 * n + 320] == rows[320 * n:320 * n + 320] for n in range(15) if n != row) and s.place == place
        pictures.append(s.h.lcd[76:112].copy())
        s.look()
        assert s.place == place
    assert all((p == pictures[0]).all() for p in pictures)


# ---- the head: Recenter ----

RECENTER = 0x20008948 + 5                                        # the upper half of it
FRAMES = {1: 33, 2: 55, 3: 110}                                  # pictures of 85 ms: about 3, 5 and 10 s


def rested(way=PUSH, choice=1, code=48, mode=CW, by=2500):
    """The passband is away from the middle, and the dial has just been let go."""
    s = Scope(way, code, mode)
    s.h.write(RECENTER, bytes([choice << 4 | 3]))
    s.look(), s.set(hz=s.hz + by), s.look()
    return s


def off_middle(s):
    return sum(s.shown()) / 2 - 80.5


@pytest.mark.parametrize("way", [PUSH, PAGE])
@pytest.mark.parametrize("choice", FRAMES)
@pytest.mark.parametrize("by", [2500, -2400])
def test_it_glides_back(way, choice, by):
    """After that time, a column or two with every picture, and it ends in the middle. The waterfall goes along."""
    s = rested(way, choice, by=by)
    start, stood = off_middle(s), s.place
    assert 30 < abs(start) < 64
    for _ in range(FRAMES[choice]):
        assert s.look() == stood
    seen, before = [stood], np.random.default_rng(1).integers(1, 65536, (15, 160)).astype("<u2")
    s.h.write(HISTORY, before.tobytes())
    for n in range(60):
        seen.append(s.look())
        if n == 9:
            now, way_to = np.frombuffer(s.h.read(HISTORY, 15 * 320), "<u2").reshape(15, 160), seen[-1] - stood
            old = [(s.h.read(NEWEST, 1)[0] + i) % 15 for i in range(11, 15)]                 # these are from before
            assert (now[old, 30:130] == before[old, 30 + way_to:130 + way_to]).all() and abs(way_to) in range(16, 20)
    steps = np.diff(seen) * np.sign(start)
    assert set(steps.tolist()) == {0, 1, 2} and abs(off_middle(s)) <= 1 and (steps[-8:] == 0).all()
    first = np.flatnonzero(steps)
    assert (np.diff(first) == 1).all() and (np.diff(steps[first]) <= 0).all()                # without a stop, and slower at the end
    assert s.look() == seen[-1]


def test_off_is_what_there_was():
    for raw in (0, 0xF0, 0xFF, 0x40, 0x83):                      # never saved, and what does not exist
        s = rested()
        s.h.write(RECENTER, bytes([raw]))
        stood = s.place
        assert {s.look() for _ in range(300)} == {stood}


@pytest.mark.parametrize("way", [CENTER, STRAIGHT])
def test_the_other_two_have_the_dial_in_the_middle_anyway(way):
    s = rested(way)
    stood = s.place
    assert stood == near(s.hz, 48) and {s.look() for _ in range(80)} == {stood}


@pytest.mark.parametrize("what", ["dial", "a step of 10 Hz", "RIT", "XIT", "sending"])
def test_whoever_turns_or_sends_is_left_alone(what):
    """It stops at once, and waits again. While the radio sends it never moves."""
    s = rested()
    for _ in range(FRAMES[1] + 8):
        s.look()
    before = s.place
    if what == "sending":
        assert {s.look(transmit=True) for _ in range(100)} == {before}
    else:
        s.set(**{"dial": dict(hz=s.hz + 300), "a step of 10 Hz": dict(hz=s.hz - 10), "RIT": dict(rit=20), "XIT": dict(xit=-20)}[what])
        assert s.look() == before
    for _ in range(FRAMES[1]):
        assert s.look() == before
    assert (s.look(), s.look())[1] != before


def test_a_few_columns_are_not_worth_it():
    for hz, moves in ((300, False), (360, False), (460, True)):  # a column is 50 Hz
        s = rested(by=hz)
        stood = s.place
        for _ in range(FRAMES[1] + 30):
            s.look()
        assert (s.place != stood) == moves and (abs(off_middle(s)) <= 1) == (moves or abs(off_middle(s)) <= 1)


def test_nor_does_it_go_where_the_receiver_hears_nothing():
    """At 40 kHz the scope may only be 20 columns away from the receiver. With CW the dial is not where that is."""
    s = rested(code=41, mode=SSB, by=9000)
    for _ in range(FRAMES[1] + 60):
        receiver, here = (s.hz + s.rit) / (SPANS[41] / 160), s.look()
        assert abs(here - receiver) <= 25200 / (SPANS[41] / 160) - 80 + 0.6


def test_the_line_for_it_and_its_neighbour_in_the_byte():
    """TX Limit has the other half."""
    from test_menu import CLOSE, desk, go, knob, marked
    from test_define import power_on
    d = desk()
    said = [marked(p) for p in d.system(go("Recenter"), knob(-1), knob(1), knob(1), knob(5), knob(-1), CLOSE)]
    assert said == [("Recenter", v) for v in ("Off", "Off", "3 s", "5 s", "10 s", "5 s")]
    limit = marked(d.system(go("TX Limit"), CLOSE)[0])
    d.system(go("TX Limit"), knob(1), CLOSE)
    d.h.call(0x0800FF44), power_on(d.h)
    assert marked(d.system(go("Recenter"), CLOSE)[0])[1] == "5 s" and marked(d.system(go("TX Limit"), CLOSE)[0]) != limit
    d.system(go("Recenter"), knob(-3), CLOSE)
    assert marked(d.system(go("TX Limit"), CLOSE)[0]) != limit and marked(d.system(go("Recenter"), CLOSE)[0])[1] == "Off"


# ---- the head: what it tells the main unit ----

@pytest.mark.parametrize("way", [CENTER, STRAIGHT, PUSH, PAGE])
def test_the_main_unit_gets_the_place(way):
    s = Scope(way, 48)
    s.look()
    a, b = s.shown()
    for n in walk(s, 80):
        if n % 3:
            s.look()                                             # else the dial has moved since the last picture
            a, b = s.shown()
        s.h.write(SENT, s.h.read(SETTINGS, 0x60)), s.h.call("before_crc")
        sent = s.h.read(SENT, 0x60)
        assert sent[:2] == b"\x55\xaa" and sent[3:0x37] == s.h.read(SETTINGS + 3, 0x34) and s.h.read(SETTINGS + 2, 2) == b"\0\0"
        if way == CENTER:
            assert sent[2] == 0
        elif way == STRAIGHT or b - a > 128.5:                   # there is no room for the passband
            assert sent[2] == 128
        elif b - a > 126.5:
            assert sent[2]
        elif n % 3:
            assert near(s.hz, 48) + sent[2] - 128 == s.place
        else:
            assert near(s.hz, 48) + sent[2] - 128 == max(min(s.place, near(s.hz, 48) + 127), near(s.hz, 48) - 127)


def test_before_the_first_picture_and_after_a_change():
    """Whatever is in the RAM that nothing clears."""
    for junk in (b"\0" * 16, b"\xff" * 16, bytes(range(16))):
        s = Scope(PUSH, 48)
        s.h.write(SCOPE, junk)
        assert s.h.call("place_code") == 128
        s.look()
        assert s.h.word(SCOPE) == 0x53434F50 and abs(s.place - near(HOME, 48)) <= 1
    s.set(hz=HOME + 1500), s.look()
    assert s.h.call("place_code") < 128
    s.h.write(SCOPE, b"\0")                                      # all of it is right but the word that says so
    assert s.h.call("place_code") == 128 and (s.look(), s.h.call("place_code"))[1] in (127, 128)
    s.set(hz=HOME + 3000), s.look()
    assert s.h.call("place_code") < 128
    s.set(code=47)
    assert s.h.call("place_code") == 128
    s.set(code=48)
    s.h.write(MORE, struct.pack("<H", PAGE << 9))
    assert s.h.call("place_code") == 128


# ---- both units ----

@pytest.mark.parametrize("way", [STRAIGHT, PUSH, PAGE])
@pytest.mark.parametrize("code,mode", [(0, CW), (42, SSB), (45, CW), (48, CW), (48, SSB), (52, CW), (55, CW)])
def test_trails_stay_upright(way, code, mode):
    """The dial goes up and down again. Every station is on one column all the time, in the whole waterfall."""
    step, home = SPANS[code] // 20, near(HOME, code)
    b = Both(way, code, mode=mode, stations=[((home + px) * step / 8, 1e-3) for px in (-30, 25)])
    b.air.raw = True
    for clicks in (step * 3 // 8, -step * 4 // 8):
        for _ in range(3):
            b.run(5, round(clicks))
            for station in (home - 30, home + 25):
                x = 80 + station - b.head.word(SCOPE + 4)
                if 3 < x < 156:
                    assert abs(trail(b, x) - x).max() <= 0.5             # two columns can be equally bright


def test_trails_stay_upright_while_it_glides():
    """The main unit's pictures are for where the scope was a moment ago."""
    step, home = SPANS[48] // 20, near(HOME, 48)
    b = Both(PUSH, 48, stations=[((home + px) * step / 8, 1e-3) for px in (10, 60)])
    b.air.raw = True
    b.head.write(RECENTER, b"\x13")
    b.run(4, 550)
    place = b.head.word(SCOPE + 4)
    b.run(FRAMES[1] + 12, 0)
    assert b.head.word(SCOPE + 4) - place in range(18, 26)
    for station in (home + 10, home + 60):
        x = 80 + station - b.head.word(SCOPE + 4)
        assert abs(trail(b, x) - x).max() <= 0.5


def test_in_center_they_do_not():
    b = Both(CENTER, 48, stations=[(near(HOME, 48) * 50, 1e-3)])
    b.run(12, 150)
    x = np.sort(trail(b, 80 - 18, 30))
    assert len(x) >= 11 and x[-1] == 80 and x[0] < 52 and np.median(np.diff(x)) == pytest.approx(3, abs=0.4)


def trail(b, near_column, wide=6):
    """Where the strongest level is, in every row of the waterfall that has something, near a column."""
    rows = np.frombuffer(b.head.read(HISTORY, 15 * 320), "<u2").reshape(15, 160).astype(int)
    heat = {b.head.call("waterfall_colour", n): n for n in range(600, -1, -1)}
    level = {c >> 8 & 0xF800 | c >> 5 & 0x7E0 | c >> 3 & 0x1F: n for c, n in heat.items()}
    a = max(near_column - wide, 0)
    part = np.array([[level.get(c, -1) for c in row[a:near_column + wide + 1]] for row in rows])
    assert part.min() >= 0                                       # all colours are known
    return np.array([a + np.flatnonzero(row == row.max()).mean() for row in part if row.max() > 120])
