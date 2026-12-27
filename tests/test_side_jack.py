"""A key in the jack on the side of the head: both units with stock's own code for the link, byte by byte, each with its own clock."""
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_HOOK_MEM_WRITE, Head, Machine, g90fw
from test_keyer import FRAME, HEAD, KEYER, MAIN, Ear, Radio, main_unit, runs, tick
from test_voice import SECTORS, SEND, SPEECH, recorded, station  # noqa: F401 (recorded: a fixture)

CAT, PADDLE, STRAIGHT = range(3)
LEFT, RIGHT = 2, 1                                               # the contacts of the owner's paddle: 2 is PC11 and PD9
HALF_MS, MS, BYTE = 36009 / 72, 1e6 / 1071, 1e7 / 115200         # us: the timers of the two units; a byte on the line
SIDE, HAND = 0x20008880 + 126, 0x20008880 + 127                  # what is saved
LAG = 0x2000DC04                                                 # keyer-main: how many ms the side jack is late
GPIOC, USART, PINS = 0x40011000, 0x40004800, 0x0801315C
STREAM = 0x40026428                                              # main unit, DMA2: control, bytes to come, -, to where


def crc(data):
    """As both processors work it out."""
    c = 0xFFFFFFFF
    for word, in struct.iter_unpack("<I", data):
        c ^= word
        for _ in range(32):
            c = c << 1 & 0xFFFFFFFF ^ (0x04C11DB7 if c >> 31 else 0)
    return c


def original(m, first, size=0x400):
    """Without the stub that another test wants there."""
    m.write(first, m.image[first - g90fw.BASE:][:size])
    m.u.ctl_remove_cache(first, first + size)


class Rig:
    """back: the mode of the keyer for the jack on the back. Times are in ms. phase: how far the main unit's clock is behind."""

    def __init__(self, side=STRAIGHT, back=0, phase=0.3, head=HEAD, main=MAIN, version=0x1121, debounce=0, closed=0, saved=True, hand=None,
                 stock=False, **kw):
        self.h, self.m = h, m = Head(*head), main_unit(*main, mode=back, debounce=debounce, **kw)
        self.us, self.at_head, self.at_main = 0.0, 0.0, phase * MS
        self.wire, self.started, self.frames, self.rows, self.lose, self.stopped, self.size = None, [], [], [], lambda n, data: False, False, 0
        self.link = 0x0800F914 if stock else "link"

        h.write(PINS, h.image[PINS - g90fw.BASE:][:0x60]), h.u.ctl_remove_cache(PINS, PINS + 0x60)
        h.write(USART + 12, 0x202C)
        h.call(PINS, 0)                                          # as at power-on
        if saved:
            h.write(SIDE, bytes([side]))
        if hand is not None:
            h.write(HAND, bytes([hand]))
        h.write(SETTINGS + 0x3D, bytes([h.read(SETTINGS + 0x3D, 1)[0] & ~3 | back]))
        h.write(0x20005678, struct.pack("<II", 0, version << 16))
        h.write(0x20007601, b"\1"), h.write(0x20007602, b"\0")
        h.returns(0, 0x0800E674, 0x080137FC, 0x080052DC)
        h.stub(0x080052E8, 0x080052E8, lambda p, n, *_: crc(h.read(p, 4 * n)))
        h.u.hook_add(UC_HOOK_MEM_WRITE, self.head_sends, begin=0x40020044, end=0x40020044)
        h.u.hook_add(UC_HOOK_MEM_WRITE, lambda u, _, at, size, v, __: h.write(0x40020000, h.word(0x40020000) & ~v), begin=0x40020004, end=0x40020004)
        self.contacts(closed)

        original(m, 0x0800E65C)
        m.returns(0, 0x08007020, 0x08011C14)
        m.stub(0x08011C2C, 0x08011C2C, lambda p, n, *_: crc(m.read(p, 4 * n)))
        m.u.hook_add(UC_HOOK_MEM_WRITE, self.main_receives, begin=STREAM, end=STREAM)
        m.u.hook_add(UC_HOOK_MEM_WRITE, lambda u, _, at, size, v, __: m.write(0x40026400, m.word(0x40026400) & ~v), begin=0x40026408, end=0x40026408)
        m.switches = True
        self.run(150)

    @property
    def now(self):
        return self.us / 1000

    def contacts(self, closed):
        self.h.write(GPIOC + 8, 0xFFFF & ~(closed << 10))

    def head_sends(self, u, _, at, size, value, __):
        if value & 1:
            assert self.wire is None, "the line is busy"
            where, n = self.h.word(0x40020050), self.h.word(0x40020048)
            self.wire = [self.us, where, n, 0]
            self.started.append((self.now, n))

    def main_receives(self, u, _, at, size, value, __):
        if value & 1:
            self.size = self.m.word(STREAM + 4)

    def byte(self):
        """One has arrived."""
        start, where, n, k = self.wire
        m, data = self.m, self.h.read(where + k, 1)
        self.last = self.last + data if k else data
        left = m.word(STREAM + 4)
        lost = self.lose(len(self.started) - 1, self.last)
        if m.word(STREAM) & 1 and left and not lost:
            m.write(m.word(STREAM + 12) + self.size - left, data)
            m.write(STREAM + 4, left - 1)
            if left == 1:
                m.write(STREAM, m.word(STREAM) & ~1), m.write(0x40026400, m.word(0x40026400) | 0x800)
        self.wire[3] += 1
        if k + 2 == n:                                           # it has taken the last one from memory
            self.h.write(0x40020000, self.h.word(0x40020000) | 0x2000)
        if k + 1 == n:
            self.wire = None

    def run(self, ms, side=(), back=()):
        """side, back: [(from, to, contacts)] from now on. Returns when the key goes down and up, and when the radio transmits and stops."""
        start, first = self.us, len(self.rows)
        sample = lambda marks, otherwise: next((c for a, b, c in marks if a <= t < b), 0) if marks else otherwise
        while True:
            byte = self.wire[0] + (self.wire[3] + 1) * BYTE if self.wire else 1e18
            self.us = min(byte, self.at_head, self.at_main)
            t = (self.us - start) / 1000
            if t >= ms:
                break
            if self.us == byte:
                self.byte()
            elif self.us == self.at_head:
                self.at_head += HALF_MS
                if not self.stopped:
                    if side:
                        self.contacts(sample(side, 0))
                    self.h.call(self.link)
                    self.h.write(0x200055D4, self.h.word(0x200055D4) + 1)
            else:
                self.at_main += MS
                self.m.paddle = sample(back, 0)
                key, on = tick(self.m)
                if self.m.read(0x2000D751, 1) == b"\1":           # a good frame, which the main loop looks at now
                    self.m.write(0x2000D751, b"\0"), self.frames.append(self.now)
                self.rows.append((t, key, on))
        t, key, on = (np.array(x) for x in zip(*self.rows[first:]))
        return edges(t, key), edges(t, on)


def edges(t, x):
    x = np.concatenate([[0], x])
    return [(t[i], int(x[i + 1])) for i in np.flatnonzero(np.diff(x))]


def lengths(changes):
    return np.diff([t for t, _ in changes])


def dits(n, down, up, first=20.0, contact=LEFT):
    return [(first + i * (down + up), first + i * (down + up) + down, contact) for i in range(n)]


def ups(changes):
    return np.array([t for t, _ in changes][::2])


def is_port(r):
    """The pins as stock leaves them, and the serial port listens."""
    return r.h.word(GPIOC + 4) >> 8 & 0xFF == 0x8B and r.h.word(USART + 12) == 0x202C


def is_key(r):
    return r.h.word(GPIOC + 4) >> 8 & 0xFF == 0x88 and r.h.word(USART + 12) == 0x2008


# ---- one key ----

@pytest.mark.parametrize("phase", (0.0, 0.25, 0.5, 0.75))
@pytest.mark.parametrize("down,up", ((60, 60), (34, 41), (30, 23), (180, 60)))
def test_a_straight_key_keeps_its_lengths(phase, down, up):
    """Whatever the frames do meanwhile."""
    r = Rig(phase=phase)
    marks = dits(8, down, up, 20 + 7 * phase)
    key, on = r.run(marks[-1][1] + 60, side=marks)
    late = np.array([t for t, _ in key]) - np.ravel([m[:2] for m in marks])
    assert len(key) == 16 and np.allclose(lengths(key)[::2], down, atol=1.5) and np.allclose(lengths(key)[1::2], up, atol=1.5)
    assert late.min() > 4 and late.max() < 20                    # 5 of it are Key Debounce, 11 may be a frame at the first one
    assert on[0][0] == key[0][0]


@pytest.mark.parametrize("phase", (0.0, 0.3, 0.6, 0.9))
def test_the_delay_does_not_grow_within_a_word(phase):
    """If no frame has been in the way. It is a little more than what the way takes, so that the two clocks do not matter."""
    r = Rig(phase=phase)
    r.run(400)
    marks, seen = dits(6, 34, 41, 20 + 7 * phase), []
    for i in range(24):
        r.run(20, side=[(a - 20 * i, b - 20 * i, c) for a, b, c in marks])
        seen += r.m.read(LAG, 1)
    assert set(seen) == {2}


def test_it_is_hardly_later_than_on_the_back():
    """Mostly. Now and then a frame is in the way of the first element after a pause."""
    late = []
    for i in range(12):
        r = Rig(phase=i / 12)
        marks = dits(3, 60, 60, 20 + 2.6 * i)
        side = ups(r.run(500, side=marks)[0])
        r.run(400 + 3.7 * i)
        late.append((side - ups(r.run(500, back=marks)[0])).tolist())
    late = np.array(late)
    assert 2 < np.median(late) < 3.5 and late.max() < 14 and np.ptp(late, axis=1).max() < 2.1


@pytest.mark.parametrize("back", (1, 2))
@pytest.mark.parametrize("contact", (LEFT, RIGHT, LEFT | RIGHT))
def test_a_paddle_does_the_same_as_on_the_back(back, contact):
    """The same paddle closes contact 2 here and PD9 there (radio), and Key Type counts for both."""
    r = Rig(PADDLE, back=back)
    side, _ = r.run(700, side=[(20, 420, contact)])
    r.run(300)
    there, _ = r.run(700, back=[(20, 420, contact)])
    assert len(side) == len(there) >= 4 and np.allclose(lengths(side), lengths(there), atol=1.1)
    dah = lengths(side)[0] > 100
    assert dah == {(1, RIGHT): False, (1, LEFT): True, (2, RIGHT): True, (2, LEFT): False}.get((back, contact), dah)


@pytest.mark.parametrize("phase", (0.1, 0.6))
def test_quick_presses_of_a_paddle_all_count(phase):
    """15 ms each, before the element that is being sent is over."""
    r = Rig(PADDLE, back=1, phase=phase, wpm=20)
    key, _ = r.run(1500, side=[(20 + 120 * i - 45 * (i > 0), 35 + 120 * i - 45 * (i > 0), RIGHT) for i in range(1, 9)])
    assert len(key) == 16 and np.allclose(lengths(key)[::2], 56, atol=0.1)


def test_a_contact_that_bounces():
    """For 4 ms when it closes and when it opens. Key Debounce is 5 ms."""
    marks = [(a + x, a + x + 0.5, LEFT) for a, *_ in dits(5, 60, 60) for x in (0, 1, 2, 3, 60, 61.5, 63)]
    marks += [(a + 4, b, LEFT) for a, b, _ in dits(5, 60, 60)]
    r = Rig()
    key, _ = r.run(800, side=marks)
    assert len(key) == 10 and lengths(key)[::2].min() > 57 and lengths(key)[::2].max() < 67


def test_the_frames_go_on_while_somebody_keys():
    """All of them are good, and volume and dial are never more than 0.25 s late."""
    r = Rig(PADDLE, back=1, wpm=25)
    r.run(60 - r.now % 1)
    r.frames.clear(), r.started.clear()
    bad = r.m.read(0x2000D750, 1)
    r.run(3000, side=[(20, 1200, RIGHT)] + dits(20, 30, 45, 1300) + [(2850, 2990, LEFT)])
    whole = [t for t, n in r.started if n == 0x60]
    assert 0 <= len(whole) - len(r.frames) <= 1 and np.diff(r.frames).max() < 250 and r.m.read(0x2000D750, 1) == bad
    assert np.diff(whole).min() > 28
    assert r.m.read(FRAME, 0x48) == r.h.read(0x20007604, 0x48)


def test_when_nobody_keys_there_are_as_many_frames_as_ever():
    r, port = Rig(), Rig(CAT)
    for x in (r, port):
        x.started.clear()
        x.run(2000)
    assert sum(n == 0x60 for _, n in r.started) == sum(n == 0x60 for _, n in port.started) == len(port.started) >= 67
    assert 14 <= sum(n == 8 for _, n in r.started) <= 16


# ---- what can go wrong ----

@pytest.mark.parametrize("which", range(1, 5))
def test_a_message_gets_lost(which):
    """The one about a change, or the one after it: it says it again after 20 ms."""
    r = Rig()
    seen = []
    r.started.clear()
    r.lose = lambda n, data: n >= 0 and r.started[n][1] == 8 and r.started[n][0] > 170 and (seen.append(n), len(set(seen)) == which)[1]
    key, _ = r.run(500, side=[(20, 220, LEFT)])
    assert len(key) == 2 and abs(lengths(key)[0] - 200) < 30


def test_a_frame_gets_lost():
    r = Rig()
    r.lose = lambda n, data: n >= 0 and r.started[n][1] == 0x60 and 200 < r.started[n][0] < 260 and len(data) == 40
    key, _ = r.run(900, side=dits(6, 60, 60))
    assert len(key) == 12 and np.allclose(lengths(key), 60, atol=2.1)


def test_the_key_goes_up_if_the_head_stops():
    """The cable is pulled, or the head starts anew, with the key down."""
    r = Rig()
    r.run(100, side=[(20, 100, LEFT)])
    r.stopped, r.wire = True, None
    key, on = r.run(400)
    assert [v for _, v in key] == [1, 0] and key[1][0] < 150


@pytest.mark.parametrize("version,sends", ((0x181, 0), (0x1120, 0), (0x199, 0), (0x1121, 1), (0x1200, 1), (0x200, 1), (0x210, 1)))
def test_an_older_main_unit_gets_no_messages(version, sends):
    r = Rig(version=version)
    r.run(200, side=[(20, 200, LEFT)])
    assert any(n == 8 for _, n in r.started) == sends


def test_an_older_head_sends_none():
    r = Rig(PADDLE, back=1)
    r.h.write(SIDE, bytes([CAT]))
    r.run(200)
    r.started.clear()
    key, _ = r.run(300, side=[(20, 200, LEFT)])
    assert not key and {n for _, n in r.started} == {0x60}


@pytest.mark.parametrize("kind,back", ((STRAIGHT, 0), (PADDLE, 1), (PADDLE, 0), (STRAIGHT, 1)))
def test_outside_the_bands_it_is_dead_as_the_other_one(kind, back):
    r = Rig(kind, back=back)
    for flags in (0x10000, 0):
        r.h.write(SETTINGS + 0x24, flags)
        r.run(100)
        assert r.run(400, side=[(20, 100, LEFT), (150, 250, RIGHT)]) == ([], [])
    r.h.write(SETTINGS + 0x24, 0x30000)
    r.run(100)
    key, on = r.run(400, side=[(20, 100, LEFT)])
    assert len(key) >= 2 and on


def test_without_the_link_it_is_dead():
    """The messages may still come, but no frame."""
    r = Rig(PADDLE, back=1)
    r.lose = lambda n, data: n >= 0 and r.started[n][1] == 0x60
    r.run(900)
    assert r.m.read(0x2000D752, 1) == b"\1" and r.run(300, side=[(20, 100, LEFT)]) == ([], [])


# ---- the pins ----

@pytest.mark.parametrize("saved", (True, False))
def test_as_a_port_nothing_changes(saved):
    """Not the pins, not the port, and the frames go out as with stock's own function."""
    r = Rig(CAT, saved=saved)
    assert is_port(r)
    r.run(200, side=[(20, 100, LEFT | RIGHT)])                   # a computer that sends
    assert is_port(r) and {n for _, n in r.started} == {0x60}
    old = Rig(CAT, stock=True)
    old.run(200)
    assert old.started == r.started


@pytest.mark.parametrize("contact", (LEFT, RIGHT))
def test_it_becomes_a_key_and_a_port_again(contact):
    r = Rig(CAT)
    r.h.write(SIDE, bytes([STRAIGHT]))
    r.run(2)
    assert is_key(r)
    r.h.write(GPIOC + 4, r.h.word(GPIOC + 4) & ~0xFF00 | 0x8B00)    # the main loop was setting another pin when that happened
    r.run(2)
    assert is_key(r)
    r.run(100)
    r.contacts(contact)                                          # a plug with two contacts
    r.run(20)
    r.h.write(SIDE, bytes([CAT]))
    r.run(300)
    assert is_key(r)
    r.contacts(0)
    r.run(40)
    assert is_key(r)
    r.run(20)
    assert is_port(r)


@pytest.mark.parametrize("closed", (LEFT, RIGHT, LEFT | RIGHT))
@pytest.mark.parametrize("kind", (PADDLE, STRAIGHT))
def test_what_is_closed_from_the_start_does_not_count(kind, closed):
    r = Rig(kind, back=kind == PADDLE, closed=closed)
    assert r.run(300, side=[(0, 200, closed)]) == ([], [])
    key, _ = r.run(300, side=[(20, 80, LEFT)])
    assert key


def test_a_straight_key_with_a_mono_plug():
    """The ring is always connected to ground then."""
    r = Rig(closed=RIGHT)
    key, _ = r.run(400, side=[(20, 80, LEFT | RIGHT), (80, 140, RIGHT), (140, 200, LEFT | RIGHT), (200, 400, RIGHT)])
    assert np.allclose(lengths(key), 60, atol=2.1) and len(key) == 4
    r = Rig()                                                    # plugged in later
    key, _ = r.run(400, side=[(20, 80, RIGHT), (80, 140, LEFT | RIGHT), (140, 400, RIGHT)])
    assert len(key) == 2 and 80 < key[0][0] < 100


def test_while_the_page_is_open_nothing_is_sent():
    r = Rig(CAT)
    r.h.write(0x20008873, b"\1")
    r.run(2)
    assert is_key(r)
    assert r.run(300, side=[(20, 200, LEFT)]) == ([], [])
    r.h.write(SIDE, bytes([STRAIGHT]))
    assert r.run(300, side=[(20, 200, LEFT)]) == ([], []) and {n for _, n in r.started} == {0x60}


# ---- what else listens to a key ----

class Told:
    """What the head says, for tests with the main unit alone. Before each of its ms."""

    def __init__(self, m, kind):
        self.m, self.kind, self.past, self.ms, self.last = m, kind, [0, 0], 0, 0

    def __call__(self, contacts):
        self.past = [(p << 1 | contacts >> i & 1) & 0x3FFF for i, p in enumerate(self.past)]
        self.ms = 0 if contacts != self.last else self.ms + 1
        self.last = contacts
        if self.ms % 20 == 0:
            word = self.past[0] | self.past[1] << 14 | (1 + self.kind) << 28
            self.m.write(0x2000D744, b"\1\0\0\0"), self.m.write(STREAM + 4, 0x60 - 8)
            self.m.write(0x2000D6D0, struct.pack("<2I", word, ~word & 0xFFFFFFFF))


@pytest.mark.parametrize("kind,first", ((0, 1), (1, 60), (1, 180), (2, 180)))
def test_it_stops_a_cw_message(kind, first):
    """In the middle of an element, as the key on the back does. Then it sends."""
    r = Radio({2: ("CQ CQ CQ", 4)}, wpm=20, mode=4)
    r.main.write(KEYER + 0xC, struct.pack("<i", kind or 1))
    r.hold(2)
    while not (r.log[-1][0] and r.log[-20][0]):
        r.run(1)
    start, told, bit = len(r.log), Told(r.main, kind), 1 if first == 60 or (kind, first) == (2, 180) else 2
    for ms in range(800):
        told(bit if ms < 500 else 0)
        r.run(1)
    after = r.log[start:]
    assert not after[12][0]                                      # up within 12 ms
    r.run(5000)                                                  # past the repeat pause
    assert not r.playing and not any(d for d, _ in r.log[-4500:])
    if kind:
        assert runs(after[12:])[0][1] == first and len(runs(after[12:])) > 2


def test_the_back_stops_a_cw_message_while_the_side_is_in_use():
    """A straight key at the side has sent last, and a paddle is at the back."""
    r = Radio({2: ("CQ CQ CQ", 4)}, wpm=20, mode=4)
    told = Told(r.main, 0)
    for ms in range(400):
        told(2 if 100 < ms < 200 else 0), r.run(1)
    assert any(d for d, _ in r.log)
    r.hold(2)
    while not (r.log[-1][0] and r.log[-20][0]):
        r.run(1)
    start, r.main.paddle = len(r.log), 1
    r.run(100)
    r.main.paddle = 0
    r.run(6000)
    assert not r.log[start + 4][0] and not r.playing and not any(d for d, _ in r.log[-4500:])


@pytest.mark.parametrize("contact", (1, 2))
def test_it_stops_a_voice_message(recorded, contact):  # noqa: F811
    r = station()
    r.write(SECTORS, recorded)
    r.say(SEND, pause=2), r.passes(30)
    assert r.transmitting and r.answer[3]
    told = Told(r, 1)
    for _ in range(40):                                          # it has not been closed since power-on
        told(0), r.call(0x0800ADD8)
    assert r.answer[3]
    for _ in range(30):
        told(contact), r.call(0x0800ADD8)
    r.passes(3)
    assert not r.answer[3] and not r.requests & 0x40
    for _ in range(200):
        told(0), r.call(0x0800ADD8)
    r.passes(120)
    assert not r.transmitting and not r.requests & 0x40


@pytest.mark.parametrize("kind", (0, 1))
def test_the_editor_hears_it(kind):
    e = Ear(wpm=20, mode=1)
    told, run = Told(e.m, kind), e.run

    def side(ms, paddle=0):
        for _ in range(ms):
            told(paddle), run(1)
    e.run = side
    (e.paddles if kind else e.straight)("CQ DE N0CALL", 20)
    assert e.text.strip().endswith("DE N0CALL") and not any(tx for _, tx in e.log)


# ---- two keys ----

def test_two_paddles_are_like_one():
    """A dah here and a dit there, squeezed: they alternate."""
    r = Rig(PADDLE, back=1, wpm=20)
    key, _ = r.run(1000, side=[(20, 700, LEFT)], back=[(20, 700, RIGHT)])
    longer = lengths(key)[::2] > 100
    assert len(longer) >= 4 and (longer[1:] != longer[:-1]).all()


def test_two_straight_keys_are_like_one():
    r = Rig()
    key, _ = r.run(600, side=[(20, 80, LEFT)], back=[(140, 200, 1), (260, 320, 2)])
    assert len(key) == 6 and np.allclose(lengths(key), 60, atol=3)


@pytest.mark.parametrize("side,back,hand", ((STRAIGHT, 1, None), (STRAIGHT, 2, None), (PADDLE, 0, 1), (PADDLE, 0, None)))
def test_a_paddle_and_a_straight_key(side, back, hand):
    """In turn, each as what it is."""
    r = Rig(side, back=back, wpm=20, hand=hand)
    straight, paddle = ("side", "back") if side == STRAIGHT else ("back", "side")
    for _ in range(2):
        key, _ = r.run(400, **{straight: [(20, 110, LEFT)]})
        assert len(key) == 2 and abs(lengths(key)[0] - 90) < 3
        key, _ = r.run(700, **{paddle: [(20, 60, LEFT)]})
        assert len(key) == 2 and abs(lengths(key)[0] - (180 if (back or hand or 2) == 1 else 60)) < 14          # one tap, a whole element
    assert struct.unpack("<i", r.m.read(KEYER + 0xC, 4))[0] == back


def test_the_other_one_waits_until_the_first_rests():
    r = Rig(STRAIGHT, back=1, wpm=20)
    key, _ = r.run(700, side=[(60, 400, LEFT)], back=[(20, 30, LEFT)])
    assert len(key) == 4 and abs(lengths(key)[0] - 180 / 1.071) < 3 and key[2][0] > key[1][0]


def test_the_last_paddle_is_remembered_for_the_side_jack():
    """Key Type says which way round, and while it says straight key, what it was before."""
    r = Rig(PADDLE, back=1)
    r.h.write(SETTINGS + 0x3D, bytes([0]))
    r.run(50)
    assert r.h.read(HAND, 1) == b"\1"
    r.h.write(SETTINGS + 0x3D, bytes([2]))
    r.run(50)
    assert r.h.read(HAND, 1) == b"\2"
