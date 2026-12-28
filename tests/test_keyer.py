"""CW messages: the two patched units are run together, and the Morse that the main unit keys is decoded with a separate table."""
import random
import struct

import numpy as np
import pytest
from emu import SETTINGS, UC_ARM_REG_R10, Head, Machine, build
from screen import page

HEAD = ("zoom-head", "filter-head", "keyer-head", "voice-head", "tone-head", "sidetone-head", "cwvolume-head", "clean-head", "colour-head", "xit-head", "decoder-head", "define-head",
        "saved-head", "notch-head", "peak-head", "autotune-head", "noise-head", "volume-head", "button-head", "voltage-head", "boot-head", "knob-head", "daylight-head", "dim-head", "power-head",
        "dial-head", "license-head", "cwview-head", "scroll-head", "vfo-head", "stuck-head", "qsk-head", "jack-head", "tuner-head", "menu-head", "version-head")
MAIN = "zoom-main", "keyer-main", "stuck-main", "xit-main", "volume-main", "decoder-main", "notch-main", "peak-main", "noise-main", "settle-main", "tone-main", "clean-main", \
    "sidetone-main", "cwvolume-main", "voice-main", "power-main", "meter-main", "tuner-main", "version-main"
ITU = dict(zip("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/?.,+=(>", """.- -... -.-. -.. . ..-. --. .... .. .--- -.- .-.. -- -. --- .--.
    --.- .-. ... - ..- ...- .-- -..- -.-- --.. ----- .---- ..--- ...-- ....- ..... -.... --... ---.. ----. -..-. ..--.. .-.-.-
    --..-- .-.-. -...- -.--. ...-.-""".split()))
ITU["-"] = "-....-"                                              # only the stock decoder knows this one
SIGNS = {"\1": "SK", "\2": "BK", "\3": "KA", "\4": "SN", "\5": "UR", "\6": "SOS"}           # one byte in the decoder's line, letters on the screen
CODES = ITU | dict(zip([*SIGNS, "&"], "...-.- -...-.- -.-.- ...-. ..-.-. ...---... .-...".split()))
GRID = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/?.,=+(> "
PRE, CMP, KEY, AGC, VM, DIAL, FILTER = 0x14, 0x12, 0x11, 0x24, 0x22, 0x101, 0x102
SLOT = {1: 0x18, 2: 0x28, 3: 0x48, 4: 0x88}                    # MODE -, MODE +, BAND -, BAND +
FLASH, PLAY, REPLY, KEYER, FRAME = 0x0803F000, 0x20008858, 0x2000D7F8, 0x2000BCF8, 0x2000D968
OURS, DEBOUNCE = SETTINGS + 0x5C, SETTINGS + 0x5E               # our bytes in the settings; the debounce time, XOR 5


def store(messages, voice=(0, 0, 0, 0)):
    """What the editor saves: {slot: (text, pause in half seconds)}, and the pauses of the voice messages."""
    body = b"CWM1"
    for n in range(1, 5):
        text, pause = messages.get(n, ("", 0))
        body += struct.pack("<BB77sB", len(text), pause, text.encode(), voice[n - 1])
    total = 0
    for w in struct.unpack("<81I", body):
        total = ((total << 5 | total >> 27) & 0xFFFFFFFF) ^ w
    return body + struct.pack("<I", total)


def main_unit(*patches, wpm=25, mode=1, iambic=1, hang=500, qsk=1, debounce=5):
    m = Machine(*(patches or MAIN))
    m.write(KEYER, struct.pack("<2I12i2f", 0x0800AD6D, 0x0800AD1D, wpm, mode, iambic, 0, 0, 1, qsk, 1, 0, 0, hang, 0, 1200 / wpm, 3))
    f = bytearray(0x60)
    f[9] = 4
    struct.pack_into("<I", f, 0x24, 0x30000)
    struct.pack_into("<I", f, 0x58, (debounce ^ 5) << 6)         # 0 is the default, 5 ms
    m.write(FRAME, bytes(f))
    m.write(0x2000DC40, b"\x0f")                                 # it has been on for a while: all contacts have been open (test_stuck.py)
    m.paddle, m.switches = 0, False
    m.contacts()
    m.returns(1, 0x0801356C)                                     # the timer has fired
    m.returns(0, 0x080135C0, 0x0800E65C, 0x0800E31C, 0x0800F14C, 0x0800F0DC)     # its flag, the link, other timers, beeps, sidetone
    return m


def tick(m):
    """One millisecond of the main unit's timer interrupt; returns (key down, transmitting)."""
    m.call(0x0800ADD8)
    on = m.word(0x2000BCA4) >> 4 & 1
    if m.switches:                                               # its main loop does, at once
        m.write(0x2000BCB0, bytes([on])), m.write(0x20005AE8, bytes([on]))
        m.write(REPLY + 3, bytes([m.read(REPLY + 3, 1)[0] & ~0x40 | on << 6]))
    return int(m.word(0x20004B58) != 0), on


class Radio:
    """Both units, with the link between them. Times are in ms."""

    def __init__(self, messages, mode=4, loss=0, **kw):
        self.head, self.main = Head(*HEAD, mode=mode), main_unit(**kw)
        self.head.write(FLASH, store(messages))
        self.now, self.log, self.wire, self.loss, self.random = 0, [], [], loss, random.Random(5)
        h = self.head
        h.write(0x20007601, b"\1"), h.write(0x20007602, b"\0")
        h.returns(0, 0x0800E674, 0x080137FC, 0x08005324)
        h.stub(0x080137D8, 0x080137D8, lambda p, n, *_: self.wire.append((self.now + 9, h.read(p, n))))        # start sending
        h.stub(0x08005308, 0x08005308, lambda flag, *_: flag == 0x2000)                                        # "sent"
        h.call(0x0800D2B8)                                       # one idle pass, or the first key counts as held

    def run(self, ms):
        for _ in range(ms):
            self.now += 1
            self.head.call(0x0800F914), self.head.call(0x0800BFC4)       # its millisecond interrupt
            while self.wire and self.wire[0][0] <= self.now:
                frame = self.wire.pop(0)[1]
                if self.random.random() >= self.loss:
                    self.main.write(FRAME, frame)
            if self.now % 10 == 0:
                self.head.call(0x0800D2B8)                       # one pass of its main loop
            if self.now % 90 == 0 and self.random.random() >= self.loss:
                transmitting = self.main.word(0x2000BCA4) >> 4 & 1
                self.head.write(0x20005680, self.main.word(REPLY) | transmitting << 30)
            self.log.append(tick(self.main))

    def hold(self, slot, ms=1100):
        self.head.write(Head.KEYS, SLOT[slot])
        self.run(ms)
        self.head.write(Head.KEYS, 0)

    def press(self, key):
        self.head.write(Head.KEYS, key)
        self.run(60)
        self.head.write(Head.KEYS, 0)
        self.run(60)

    @property
    def playing(self):
        return self.head.read(PLAY, 1)[0]


def runs(log):
    """[(key down, how many ms)], without the silence at both ends."""
    out = []
    for down, _ in log:
        if out and out[-1][0] == down:
            out[-1][1] += 1
        else:
            out.append([down, 1])
    while out and not out[0][0]:
        out.pop(0)
    while out and not out[-1][0]:
        out.pop()
    return [tuple(r) for r in out]


def decode(log, wpm):
    """Every element and gap has to be 1, 3 or 7 dits to the millisecond; a longer gap ends the message."""
    dit, letters, code, words = int(1200 / wpm), {v: k for k, v in ITU.items()}, "", [""]
    for down, ms in runs(log):
        if down:
            assert ms in (dit, int(1200 / wpm * 3)), (ms, dit)
            code += "." if ms == dit else "-"
        elif ms > dit:
            words[-1] += letters[code]
            code = ""
            assert ms in (3 * dit, 7 * dit) or ms > 9 * dit, (ms, dit)
            words[-1] += " " if ms == 7 * dit else ""
            if ms > 9 * dit:
                words.append("")
    words[-1] += letters[code] if code else ""
    return words


# ---- the main unit alone ----

def pair(**kw):
    a, b = main_unit("main", **kw), main_unit(**kw)
    b.switches = True
    return a, b


def test_straight_key_is_exactly_stock_without_debounce():
    for hang, qsk in ((500, 1), (0, 1), (0, 0)):
        a, b = pair(mode=0, hang=hang, qsk=qsk, debounce=0)
        rng = random.Random(7)
        for _ in range(100):
            a.paddle = b.paddle = rng.choice((0, 0, 1, 2, 3))
            for _ in range(rng.choice((1, 2, 5, 15, 40))):
                assert tick(a) == tick(b)
        assert a.read(KEYER, 0x4C) == b.read(KEYER, 0x4C)


def steady(contact, ms):
    """The contact without its breaks of up to ms, and as much later."""
    times = [t for t, closed in enumerate(contact) if closed]
    out = [0] * len(contact)
    for a, b in zip(times, times[1:] + times[-1:]):
        for t in range(a, b if b - a <= ms + 1 else a + 1) or [a]:
            out[t] = 1
    return [0] * ms + out[:len(out) - ms]


@pytest.mark.parametrize("ms,hang,qsk", [(1, 0, 1), (2, 500, 1), (5, 500, 1), (5, 0, 0), (10, 100, 1), (15, 0, 1)])
def test_a_straight_key_is_stock_with_a_steadier_contact(ms, hang, qsk):
    rng, contact = random.Random(ms), []
    while len(contact) < 6000:
        if rng.random() < 0.5:                                   # keying, or a contact that is about to give up
            contact += [rng.choice((1, 2, 3))] * rng.randrange(1, 60) + [0] * rng.randrange(1, 60)
        else:
            contact += [int(rng.random() < 0.3) for _ in range(rng.randrange(60))]
    contact += [0] * 100
    a, b = pair(mode=0, hang=hang, qsk=qsk, debounce=ms)
    for real, wanted in zip(contact, steady(contact, ms)):
        a.paddle, b.paddle = wanted, real
        assert tick(a) == tick(b)


def test_dits_from_a_bug_with_a_bad_contact():
    """30 WPM. The contact chatters when it closes and when it opens, and breaks twice for up to 4 ms in between."""
    rng, contact = random.Random(3), [0] * 50
    for _ in range(50):
        dit = [1] * 40
        for at in (1, 3, 4, 35, 37, 38):
            dit[at] = 0
        for at in (rng.randrange(8, 15), rng.randrange(22, 30)):
            for i in range(rng.randrange(1, 5)):
                dit[at + i] = 0
        contact += dit + [0] * 40
    seen = []
    for debounce in (0, 5):
        m, log = main_unit(mode=0, debounce=debounce), []
        for m.paddle in contact:
            log.append(tick(m))
        seen.append(runs(log))
    assert len(seen[0]) > 400
    assert seen[1] == ([(1, 40), (0, 40)] * 50)[:-1]


def test_the_text_of_a_message_is_not_a_debounce_time():
    """The head goes on sending it for a moment after the key has stopped the message."""
    m = main_unit(mode=0)
    tick(m)
    m.write(FRAME + 0x58, struct.pack("<I", 1 << 29 | (ord("J") - 32) << 6))
    for m.paddle, ms in ((0, 200), (1, 20), (0, 200)):
        log = [tick(m)[0] for _ in range(ms)]
    assert not any(log[-100:])
    m.paddle = 1
    assert [tick(m)[0] for _ in range(20)] == [0] * 5 + [1] * 15


def test_nothing_of_a_straight_key_is_left_for_later():
    for lost in ((0x2000D752, b"\1", b"\0"), (FRAME + 0x26, b"\0", b"\3"), (KEYER + 0xC, b"\1", b"\0")):      # link, band, type of key
        m, (at, off, on) = main_unit(mode=0, debounce=15), lost
        m.paddle = 1
        log = [tick(m)[0] for _ in range(30)]
        m.paddle = 0
        log += [tick(m)[0]]
        assert log == [0] * 15 + [1] * 16
        m.write(at, off)
        for _ in range(3):
            tick(m)
        m.write(at, on)
        assert not any(tick(m)[0] for _ in range(100))


@pytest.mark.parametrize("mode,iambic,hang,qsk", [(1, 1, 0, 1), (2, 0, 100, 1), (1, 0, 0, 0), (2, 1, 500, 1)])
def test_held_and_squeezed_paddles_are_exactly_stock(mode, iambic, hang, qsk):
    """Presses that stock sees too: a paddle is held until its element begins, for any time after that, or squeezed."""
    a, b = pair(mode=mode, iambic=iambic, hang=hang, qsk=qsk, debounce=0)
    rng, squeezed = random.Random(mode + 2 * iambic), 0

    def run(ms, paddle):
        a.paddle = b.paddle = paddle
        for _ in range(ms):
            assert tick(a) == tick(b)
        return a.word(KEYER + 0x14), a.word(KEYER + 0x40)        # of this element is left, which one

    def until(kind, paddle):
        while run(1, paddle)[1] != kind or not run(1, paddle)[0]:
            pass

    for _ in range(40):
        first = rng.choice((1, 2))
        other, kind = 3 - first, first if mode == 1 else 3 - first
        until(kind, first)
        if rng.random() < 0.6:                                   # squeeze, and let go of both, or of one before the other
            until(3 - kind, 3)
            for _ in range(rng.randrange(4)):
                run(rng.randrange(150), 3)
            run(rng.randrange(1, 100), rng.choice((first, other, 3)))
            squeezed += 1
        else:
            run(rng.randrange(400), first)
        run(400, 0)
    assert squeezed > 10 and a.read(KEYER, 0x4C) == b.read(KEYER, 0x4C)


def tapped(m, text, wpm, tap, early, mode=1, noise=None):
    """An operator who taps every element with one short press, inside a letter `early` ms before the end of the gap in front of it."""
    dit, log, at, presses = int(1200 / wpm), [], 5, []
    for c in text:
        for i, e in enumerate(ITU[c]):
            presses.append((at - early * (i > 0), 1 if (e == ".") == (mode == 1) else 2))
            at += dit * (2 if e == "." else 4)
        at += 2 * dit + 5                                        # a letter waits for its first press
    for ms in range(at + 5 * dit):
        m.paddle = 0
        for start, bit in presses:
            if start <= ms < start + tap:
                m.paddle |= bit
            if noise and (0 <= ms - start < 4 or 0 <= ms - start - tap < 6):              # contacts bounce
                m.paddle = m.paddle & ~bit | bit * noise.choice((0, 1))
        log.append(tick(m))
    return log


@pytest.mark.parametrize("mode,iambic", [(1, 1), (2, 1), (1, 0)])
@pytest.mark.parametrize("wpm,tap,early", [(20, 18, 50), (20, 18, 20), (20, 30, 55), (13, 18, 80), (30, 18, 30), (25, 20, 45)])
def test_every_quick_tap_is_sent(wpm, tap, early, mode, iambic):
    text = "CQTESTDEN0CALL599HI"
    stock, ours = pair(wpm=wpm, mode=mode, iambic=iambic, hang=0)
    for noise in None, random.Random(wpm):                       # contacts that bounce send nothing twice
        assert decode_loosely(tapped(ours, text, wpm, tap, early, mode, noise), wpm) == [text]
    sent = sum(d for d, _ in runs(tapped(stock, text, wpm, tap, early, mode)))
    assert sent < 0.9 * sum(len(ITU[c]) for c in text)           # what this is for


def test_bounce_and_bad_contacts_do_not_add_elements():
    for iambic in (0, 1):
        a, b = pair(wpm=20, iambic=iambic, hang=0, debounce=0)
        rng = random.Random(3)
        for _ in range(60):                                      # one held paddle with short breaks, then let go
            bit = rng.choice((1, 2))
            for ms in range(rng.randrange(20, 500)):
                if ms % 25 < 9 and ms > 25 and rng.random() < 0.8:
                    a.paddle = b.paddle = 0
                else:
                    a.paddle = b.paddle = bit
                assert tick(a) == tick(b)
            back = rng.randrange(12, 60)
            for ms in range(400):                                # the lever springs back and touches the other side
                a.paddle = b.paddle = 3 - bit if back <= ms < back + 4 else 0
                assert tick(a) == tick(b)


REBOUNDS = {"none": lambda rng: (), "the contact": lambda rng: [(rng.uniform(3, 9), rng.uniform(2, 5), 0) for _ in range(3)],
            "the arm": lambda rng: [(rng.uniform(10, 25), rng.uniform(5, 12), 0)],
            "to the other side": lambda rng: [(rng.uniform(12, 40), rng.uniform(5, 12), 1)], "when pressed": None}


def elements(m, wpm, how, taps=60):
    """So many come out when each tap of 30 to 60 ms rebounds this way: (ms open, ms closed again, on the other paddle). It should be one a tap."""
    rng, dit, at, events = random.Random(3), 1200 / wpm, 20, []
    for _ in range(taps):
        bit, tap = rng.choice((1, 2)), rng.uniform(30, 60)
        if how == "when pressed":                                # it comes back at once, and only then stays
            short, off = rng.uniform(3, 10), rng.uniform(10, 18)
            events += [(at, at + short, bit), (at + short + off, at + short + off + tap, bit)]
        else:
            end = at + tap
            events.append((at, end, bit))
            for off, on, other in REBOUNDS[how](rng):
                events.append((end + off, end + off + on, 3 - bit if other else bit))
                end += off + on
        at += dit * (2 if bit == 1 else 4) + rng.uniform(40, 200)
    log = []
    for ms in range(int(at) + 500):
        m.paddle = 0
        for start, end, bit in events:
            m.paddle |= bit if start <= ms < end else 0
        log.append(tick(m))
    return sum(d for d, _ in runs(log))


@pytest.mark.parametrize("how", REBOUNDS)
@pytest.mark.parametrize("wpm", (15, 22))
def test_a_paddle_that_rebounds_sends_nothing_twice(wpm, how):
    """V1.86 to V1.129 took a second touch of 5 ms for a press to remember, and sent up to 1.8 elements a tap, where stock sent one."""
    if how != "to the other side":
        for ms in (5, 10):
            assert elements(main_unit(wpm=wpm, hang=0, debounce=ms), wpm, how) in (60, 61), (how, ms)
        assert elements(main_unit("main", wpm=wpm, hang=0), wpm, how) == 60
    else:                                                        # MODE-B looks there all the time, in stock too: a longer time helps
        stock, usual, longer = (elements(main_unit(*p, wpm=wpm, hang=0, debounce=ms), wpm, how) for p, ms in ((("main",), 5), ((), 5), ((), 12)))
        assert longer < stock - 10 and longer < 74 and usual < stock + 12


def test_a_press_waits_for_one_element_only_and_not_outside_the_bands():
    m = main_unit(wpm=20)
    def run(ms, paddle):
        m.paddle = paddle
        return [tick(m) for _ in range(ms)]
    run(30, 0)
    log = run(3, 1) + run(21, 0) + run(16, 1) + run(21, 0) + run(16, 1) + run(500, 0)
    assert [ms for d, ms in runs(log) if d] == [60, 60]          # two more taps during a dit: one more dit
    for word, value in ((FRAME + 0x24, 0x10000), (0x2000D752, 1)):
        good = m.word(word)
        log = run(3, 1) + run(21, 0) + run(16, 1)
        m.write(word, value)
        log += run(100, 0)
        m.write(word, good)
        log += run(300, 0)
        assert [ms for d, ms in runs(log) if d] == [60]


@pytest.mark.parametrize("late", (0, 5, 15))
def test_the_debounce_time_of_a_paddle(late):
    """At once after a rest. A second press counts from this length on, and after this much rest. And a break of up to that time is none."""
    m = main_unit(wpm=12, hang=0, debounce=late)                 # a dit has 100 ms

    def sent(*presses):
        m.paddle, log = 0, []
        for _ in range(300):
            tick(m)
        for paddle, ms in (*presses, (0, 900)):
            m.paddle = paddle
            log += [tick(m) for _ in range(ms)]
        return [ms for down, ms in runs(log) if down], next(i for i, (down, _) in enumerate(log) if down), [ms for down, ms in runs(log) if not down]
    assert sent((1, 1))[0] == [100] and sent((1, 1))[1] <= 1
    for length, rest, number in ((10 + late, 15 + late, 2), (9 + late, 15 + late, 1), (10 + late, 14 + late, 1), (40, 60, 2)):
        assert len(sent((1, 20), (0, rest), (1, length))[0]) == number, (length, rest)
    if late:                                                     # a bad contact that is held, open just when the next dit is due
        assert sent((1, 198), (0, late), (1, 100))[2] == [100]
        assert sent((1, 198 - late), (0, late + 4), (1, late - 1))[0] == [100]                          # let go, and it touches again when all is quiet
    assert len(sent((1, 198 - late), (0, late + 4), (1, late + 1))[0]) == 2


def test_start_up_clears_the_ram_and_keeps_the_heap_away():
    for m, addr, size, clear_end, heap in ((Head(*HEAD), PLAY, 0x110, 0x08011864, 0x08009518),            # all that is ours in the head
                                           (Machine(*MAIN), 0x2000DB30, 0x120, 0x0800F244, 0x0800D32C)):
        assert m.word(clear_end) == m.word(heap) == addr + size
        assert m.word(clear_end) % 8 == 0


# ---- both units ----

@pytest.mark.parametrize("wpm,slot,text", [(20, 1, "CQ TEST DE N0CALL/P"), (45, 2, "5NN TU"), (38, 3, "73 = GL? + (>"), (50, 4, "E"),
                                           (60, 1, "THE QUICK BROWN FOX JUMPS OVER THE LAZY DOG 0123456789 0123456789 ,./?=+(>")])
def test_hold_a_key_and_the_message_is_sent(wpm, slot, text):
    r = Radio({slot: (text, 0), slot % 4 + 1: ("WRONG", 0)}, wpm=wpm)
    r.run(300)                                                   # the stock loop settles a few status bits first
    before = r.head.read(SETTINGS, 0x54)
    r.hold(slot)
    while r.playing and r.now < 60000:
        r.run(100)
    assert decode(r.log, wpm) == [text]
    first = next(i for i, (down, _) in enumerate(r.log) if down)
    assert first < 1500 and all(tx for _, tx in r.log[first - int(1200 / wpm):first])        # transmitting before the first element
    r.run(700)
    assert r.log[-1] == (0, 0) and not r.playing
    assert r.head.read(SETTINGS, 0x54) == before                 # the key did not also change mode or band


def test_lost_frames_only_make_it_wait():
    r = Radio({1: ("CQ CQ DE N0CALL N0CALL K", 0)}, wpm=30, loss=0.4)
    r.hold(1)
    r.run(12000)
    code = "".join(words.replace(" ", "") for words in decode_loosely(r.log, 30))
    assert code == "CQCQDEN0CALLN0CALLK" and not r.playing


def decode_loosely(log, wpm):                                   # the same, but any gap from 3 dits up may be longer
    dit, letters, code, out = int(1200 / wpm), {v: k for k, v in ITU.items()}, "", ""
    for down, ms in runs(log):
        if down:
            code += "." if ms == dit else "-"
        elif ms > dit:
            assert ms >= 3 * dit
            out, code = out + letters[code], ""
    return [out + letters[code]]


def test_repeat_with_a_pause():
    r = Radio({1: ("CQ K", 5)}, wpm=40)
    r.hold(1)
    r.run(8000)
    while any(d for d, _ in r.log[-1000:]):
        r.run(100)
    assert r.playing == 1 and r.now < 13000
    sent = decode(r.log, 40)
    assert len(sent) >= 3 and set(sent[:-1]) == {"CQ K"}
    gaps = [ms for down, ms in runs(r.log) if not down and ms > 1000]
    assert all(abs(g - 2500) <= 4 * 30 for g in gaps)            # 2.5 s
    pause = r.log[next(i for i, _ in enumerate(r.log) if i > 3000 and not any(d for d, _ in r.log[i:i + 1200])) + 900]
    assert pause == (0, 0)                                       # receiving in between


@pytest.mark.parametrize("bits", [1, 2])
def test_the_paddle_stops_it_at_once(bits):
    r = Radio({2: ("CQ CQ CQ", 4)}, wpm=20)
    r.hold(2)
    while not (r.log[-1][0] and r.log[-20][0]):                  # in the middle of an element
        r.run(1)
    start = len(r.log)
    r.main.paddle = bits
    r.run(400)
    r.main.paddle = 0
    r.run(400)
    after = r.log[start:]
    assert not after[4][0]                                       # key up within 4 ms, then a dit of silence, then the paddle
    lengths = [(d, ms) for d, ms in runs(after[4:])]
    assert all(ms in (60, 180) for _, ms in lengths[1:-1]) and lengths[0] == (1, 60 if bits == 1 else 180)
    r.run(5000)                                                  # past the repeat pause
    assert not r.playing and not any(d for d, _ in r.log[-4500:])


def test_a_tap_in_the_pause_stops_the_repeats():
    r = Radio({1: ("E", 6)}, wpm=30)
    r.hold(1)
    r.run(1200)
    assert r.playing == 1
    r.main.paddle = 1
    r.run(10)
    r.main.paddle = 0
    r.run(5000)
    assert not r.playing and sum(d for d, _ in runs(r.log)) == 2        # the E, and the dit from the tap


@pytest.mark.parametrize("key", [SLOT[1], SLOT[3], VM, KEY])
def test_any_button_stops_it_and_does_nothing_else(key):
    r = Radio({1: ("CQ CQ CQ CQ", 4)}, wpm=20)
    r.hold(1)
    r.run(700)
    before = r.head.read(SETTINGS, 0x54)
    r.press(key)
    assert not r.playing and r.head.read(SETTINGS, 0x54) == before
    r.run(3500)
    assert not any(d for d, _ in r.log[-3300:])
    r.press(SLOT[2])                                             # and the next press works as usual: one mode up
    assert r.head.read(SETTINGS + 9, 1)[0] == 5


def test_stopping_and_starting_another():
    r = Radio({1: ("CQ CQ CQ CQ", 4), 4: ("TU 73", 0)}, wpm=40)
    r.hold(1)
    r.run(400)
    r.press(KEY)
    mark = len(r.log)
    r.hold(4)
    r.run(3000)
    assert decode(r.log[mark:], 40) == ["TU 73"]


def test_the_play_number_wraps_round():
    r = Radio({4: ("K", 0)}, wpm=60)
    for _ in range(9):
        mark = len(r.log)
        r.hold(4)
        r.run(500)
        assert decode(r.log[mark:], 60) == ["K"] and not r.playing


def test_no_transmission_when_it_is_not_allowed():
    r = Radio({1: ("CQ", 2)}, mode=2)                            # SSB
    r.hold(1)
    r.run(500)
    assert not r.playing and not any(map(any, r.log))
    r = Radio({})                                                # nothing stored
    r.hold(1)
    r.run(500)
    assert not r.playing and not any(map(any, r.log))
    r = Radio({1: ("CQ CQ CQ CQ", 2)})
    r.hold(1)
    r.run(500)
    assert r.playing and any(d for d, _ in r.log)
    r.head.write(SETTINGS + 0x24, 0x10000)                       # out of the band
    r.run(300)
    assert not r.playing
    r.run(3000)
    assert not any(d for d, _ in r.log[-2900:])


def test_lost_link_or_mode_change_stops_it():
    for addr, value in ((0x2000D752, b"\1"), (FRAME + 9, b"\2")):
        m = main_unit(wpm=20)
        for word in (1 << 29 | 31 << 24 | 4 << 6, 1 << 29 | 0x34 << 6 | 0x34 << 12 | 0x34 << 18):       # "TTT"
            m.write(FRAME + 0x58, word)
            tick(m)
        assert any(tick(m)[0] for _ in range(300)) and m.word(REPLY) == 9
        m.write(addr, value)
        assert not any(tick(m)[0] for _ in range(3000)[3:]) and m.word(REPLY) == 1


def test_qsk_off_gives_sidetone_only():
    m = main_unit(wpm=20, qsk=0)
    m.write(FRAME + 0x58, 1 << 29 | 0x34 << 6 | 0x34 << 12 | 0x34 << 18)
    seen = [tick(m) for _ in range(1000)]
    assert any(d for d, _ in seen) and not any(tx for _, tx in seen)


@pytest.mark.parametrize("junk", [0xFFFFFFFF, 0x2000001E, 31])
def test_idle_frames_only_carry_the_zoom_and_the_debounce_time(junk):
    r = Radio({1: ("CQ", 0)})
    r.head.write(SETTINGS + 0x58, junk)
    for byte in (0, 5, 0xF9):
        r.head.write(DEBOUNCE, bytes([byte]))
        r.run(200)
        assert r.main.word(FRAME + 0x58) == junk & 63 | (byte & 15) << 6 and not any(map(any, r.log))


def straight(r):
    """Close the key for 40 ms, with a break of 1 ms, and return how late the tone was."""
    start = len(r.log)
    for contact, ms in ((1, 20), (0, 1), (1, 19), (0, 80)):
        r.main.paddle = contact
        r.run(ms)
    down = [i for i, (d, _) in enumerate(r.log[start:]) if d]
    assert len(down) == (40 if down[0] else 39) and down[-1] - down[0] == 39
    return down[0]


@pytest.mark.parametrize("ms", [0, 1, 5, 6, 15])
def test_the_debounce_time_is_set_in_the_head(ms):
    r = Radio({1: ("E", 0), 2: ("CQ TEST", 60)}, wpm=40)
    r.main.write(KEYER + 0xC, struct.pack("<I", 0))
    assert straight(r) == 5                                      # before the first frame
    r.head.write(DEBOUNCE, bytes([ms ^ 5]))
    r.run(100)
    assert straight(r) == ms
    r.hold(1), r.run(500)                                        # a message uses the same bits
    assert straight(r) == ms
    r.hold(2)
    assert r.playing == 2
    r.main.paddle = 1
    r.run(10)                                                    # the key stops it, and is dead for a dit
    r.main.paddle = 0
    r.run(400)
    assert not r.playing and straight(r) == ms
    r.head.write(PLAY + 4, b"\1"), r.run(600)                    # the editor
    assert straight(r) == ms and not any(tx for _, tx in r.log[-600:])


def test_the_debounce_time_is_chosen_in_the_system_menu():
    h = Head(*HEAD)
    h.write(OURS, bytes([1, 2, 0, 0]))
    seen = h.system_menu("Key Debounce", "look", ("turn", 3), "look", *[("turn", 1)] * 20, "look", *[("turn", -1)] * 20, "look", ("turn", 3), "look", 0x21)
    assert h.read(OURS, 4) == bytes([1, 2, 3 ^ 5, 0])
    pages = [page(p) for p in seen]
    assert [p.lines[p.at] for p in pages] == [("Key Debounce", value) for value in ("5 ms", "8 ms", "15 ms", "Off", "3 ms")]


def test_damaged_storage_counts_as_empty():
    for i in (0, 4, 5, 40, 327):
        r = Radio({1: ("CQ", 0)})
        data = bytearray(store({1: ("CQ", 0)}))
        data[i] ^= 0x10
        r.head.write(FLASH, bytes(data))
        r.hold(1)
        assert not r.playing


def test_key_table():
    h = Head(*HEAD)
    ours, entry = h.syms["events"], struct.Struct("<IiI")
    stock = [entry.unpack(h.read(0x08020204 + 12 * i, 12)) for i in range(41)]
    mine = [entry.unpack(h.read(ours + 12 * i, 12)) for i in range(55)]
    pressed, held = h.syms["button_pressed"], h.syms["button_held"]
    buttons = {0x44: 1, 0x42: 2, 0x14: 3, 0x12: 4, 0x11: 5}      # MW, A/B, PRE, CMP, NB
    assert mine[0] == (0x14, 3, pressed) and stock[0][0] == 0x14 and h.word(0x0800DAF4) == pressed                   # a special one
    assert set(mine[:5]) == {(key, n, pressed) for key, n in buttons.items()}
    assert set(mine[13:18]) == {(0x40000000 | key, n, held) for key, n in buttons.items()}
    assert mine[18:53] == [e for e in stock[:40] if e[0] not in buttons] and mine[54] == stock[40] == (0, 0, 0)
    assert mine[53] == (0x40000104, 0, 0x0800A8C1)               # the volume knob held: its stock key handler, but with 0
    keys = [k for k, _, _ in mine[:54]]
    assert {k for k in keys if keys.count(k) > 1} == {0x40000012, 0x40000011}                 # for these stock's handlers do nothing
    assert h.read(0x0800AE70, 4) == h.read(0x0800A9B4, 4) == bytes.fromhex("00207047")
    assert all(h.word(a) == ours for a in (0x0800D714, 0x0800DA44, 0x0800DAF0))


# ---- keying a text into the editor ----

RECORD = 30 << 24                                                # what the head sends while the editor is open


class Ear:
    """The main unit with the editor open. Collects what it reports the way the head does, and whether it ever transmits."""

    def __init__(self, record=RECORD, **kw):
        self.m, self.text, self.log, self.replies = main_unit(**kw), "", [], []
        self.m.write(FRAME + 0x58, record)
        self.count = 0

    def run(self, ms, paddle=0):
        self.m.paddle = paddle
        for _ in range(ms):
            self.log.append(tick(self.m))
            word = self.m.word(REPLY)
            new = (word >> 22) - self.count & 31
            assert new <= 2 and not word & 15
            self.text += "".join(chr(32 + (word >> 4 + 6 * i & 63)) for i in reversed(range(new)))
            self.count = word >> 22 & 31
            self.replies.append(word)

    def paddles(self, text, wpm, slack=lambda: 0):
        """An operator who holds each paddle until its element starts, and spaces letters and words by ear."""
        dit = int(1200 / wpm)
        for word in text.split():
            for c in word:
                for e in CODES[c]:
                    while not self.log or not self.log[-1][0]:
                        self.run(1, 1 if e == "." else 2)
                    while self.log[-1][0]:
                        self.run(1)
                self.run(3 * dit + slack())
            self.run(4 * dit + slack())

    def straight(self, text, wpm, slack=lambda: 0):
        dit = 1200 / wpm
        for word in text.split():
            for c in word:
                for e in CODES[c]:
                    self.run(int(dit * (1 if e == "." else 3) * (1 + slack())), 1)
                    self.run(int(dit * (1 + slack())))
                self.run(int(2 * dit))
            self.run(int(4 * dit))


ALL = "THE QUICK BROWN FOX JUMPS OVER THE LAZY DOG 0123456789 ,./?=+(>"


@pytest.mark.parametrize("wpm,mode,iambic", [(12, 1, 1), (25, 2, 1), (35, 1, 0), (60, 1, 1)])
def test_paddle_keying_is_heard(wpm, mode, iambic):
    e, rng = Ear(wpm=wpm, mode=mode, iambic=iambic), random.Random(wpm)
    text = ALL if wpm >= 35 else "CQ TEST DE N0CALL/P 73 = ?"
    if mode == 2:                                                # paddles swapped
        run = e.run
        e.run = lambda ms, paddle=0: run(ms, (0, 2, 1)[paddle])
    e.paddles(text, wpm, lambda: rng.randrange(-300, 600) // wpm)
    assert e.text.strip() == text and not any(tx for _, tx in e.log)


@pytest.mark.parametrize("wpm,setting", [(20, 20), (15, 20), (28, 20), (13, 25), (35, 20)])
def test_straight_key_is_heard(wpm, setting):
    e, rng = Ear(wpm=setting, mode=0), random.Random(1)
    e.straight("CQ CQ DE N0CALL PSE K", wpm, lambda: rng.uniform(-0.15, 0.15))
    assert e.text.strip().endswith("CQ DE N0CALL PSE K") and not any(tx for _, tx in e.log)


def test_nonsense_is_ignored():
    e = Ear(wpm=30)
    e.paddles("K", 30)
    for bits, ms in ((1, 2000), (0, 400), (2, 3000), (0, 400), (3, 1500), (0, 400)):      # both paddles held, long rows
        e.run(ms, bits)
    e.paddles("K", 30)
    assert e.text.strip() == "K K"
    e = Ear(wpm=30, mode=0)
    for _ in range(20):                                          # contact bounce
        e.run(2, 1), e.run(5)
    assert e.text == ""


def test_recording_works_off_the_bands_and_in_ssb_and_never_transmits():
    for patch in ((0x24, 0), (0x24, 0x30000)):
        for mode in (2, 4, 6):
            e = Ear(wpm=30)
            e.m.write(FRAME + patch[0], patch[1]), e.m.write(FRAME + 9, bytes([mode]))
            e.paddles("TU", 30)
            assert e.text.strip() == "TU" and not any(tx for _, tx in e.log) and any(d for d, _ in e.log)


def test_the_paddle_transmits_again_after_the_editor():
    e = Ear(wpm=30)
    e.paddles("K", 30)
    e.m.write(FRAME + 0x58, 0)
    e.run(20, 2), e.run(400)
    assert e.text.strip() == "K" and any(tx for _, tx in e.log[-420:])
    e.m.write(FRAME + 0x58, RECORD)                              # the hang time of that must not leave it transmitting
    e.run(20, 2)
    del e.log[:]
    e.run(300)
    assert not any(tx for _, tx in e.log)
    e.m.write(0x2000D752, b"\1")                                 # link lost
    before = e.count
    e.run(600, 2)
    assert e.count == before


def test_head_asks_for_recording_only_while_the_editor_is_open():
    r = Radio({1: ("CQ", 0)}, wpm=40)
    r.head.write(SETTINGS + 0x58, 47)
    r.run(100)
    assert r.main.word(FRAME + 0x58) == 47
    r.head.write(PLAY + 4, b"\1")
    r.run(100)
    assert r.main.word(FRAME + 0x58) == RECORD | 47
    r.head.write(PLAY + 4, b"\0")
    r.hold(1)
    r.run(1500)
    assert decode(r.log, 40) == ["CQ"]                           # and messages play as before


def test_keyed_text_goes_into_the_editor():
    """The reply words of a real session are replayed to the head at 90 ms intervals, with some lost."""
    def session(wpm, text, before=(), after=(), loss=0.0, n=1):
        e, rng = Ear(wpm=wpm), random.Random(9)
        e.paddles(text, wpm)
        e.run(200)
        frames = [w for w in e.replies[::90] if rng.random() >= loss] + [e.replies[-1]] * 2

        def script():
            yield from before
            assert h.read(PLAY + 4, 1) == b"\1"
            for w in frames:
                h.write(0x20005680, w | 1 << 30)
                yield "dial", 0
            yield from after
        edit(h, n, script())
        assert h.read(PLAY + 4, 1) == b"\0"

    h = blind(Head(*HEAD))
    h.write(0x20005680, 0)
    session(25, "CQ TEST DE N0CALL", after=[SAVE])
    assert saved(h)[1] == ("CQ TEST DE N0CALL", 0)
    h.write(0x20005680, 0)
    session(25, "K", before=[("filter", 0)], after=[(KEY, 3), *typed("X"), (AGC, 3), SAVE])
    assert saved(h)[1] == ("CQ TEST DE N0CALL X", 1)             # at the end, with a space; then the other controls
    h.write(0x20005680, 0)
    session(25, "DX", before=[("filter", -99), ("filter", 3)], after=[SAVE])
    assert saved(h)[1] == ("CQ DXTEST DE N0CALL X", 1)           # in the middle: no second space
    h.write(0x20005680, 0)
    session(60, "EE EE TT IE " * 10, after=[SAVE], n=2)          # as fast as it gets, and more than fits
    assert saved(h)[2] == (("EE EE TT IE " * 10)[:75], 0)
    h.write(0x20005680, 0)
    session(25, "PARIS PARIS", after=[SAVE], n=3, loss=0.4)
    assert saved(h)[3] == ("PARIS PARIS", 0)


def test_old_characters_do_not_appear_when_the_editor_opens():
    h = blind(Head(*HEAD))
    h.write(0x20005680, 1 << 30 | 9 << 22 | 0x2A5A5 << 4)
    edit(h, 1, [("dial", 0), *typed("K"), SAVE])
    assert saved(h)[1] == ("K", 0)


# ---- the editor ----

def edit(h, slot, actions):
    """actions: ("dial" | "filter", steps) or (key, how long in ms)."""
    script, wait = iter(actions), [0]

    def delay(ms):
        if wait[0] > 0:
            wait[0] -= 1
            if wait[0] == 0:
                h.write(Head.KEYS, 0)
            return
        what, amount = next(script)
        if isinstance(what, str):
            h.turn(what, amount)
        else:
            h.write(Head.KEYS, what)
            wait[0] = amount

    h.write(0x200071A9, b"\1")                                   # FUNC is on
    h.on_delay = delay
    h.call(0x0800D2B8)
    h.write(Head.KEYS, SLOT[slot]), h.call(0x0800D2B8)            # press and release, through the stock main loop
    h.write(Head.KEYS, 0), h.call(0x0800D2B8)
    h.on_delay = lambda ms: None
    assert next(script, None) is None and h.word(Head.KEYS) == 0


def blind(h):
    """Skip the text drawing, for long sessions; test_editor_screen looks at the picture."""
    h.returns(0, 0x08016F54, 0x08016D94, 0x08016AC4, 0x080161EC)
    return h


def typed(text):
    at = 0
    for c in text:
        to = GRID.index(c)
        yield "dial", (to - at + 22) % 45 - 22
        yield DIAL, 3
        at = to


def saved(h, voice=(0, 0, 0, 0)):
    data = h.read(FLASH, 328)
    out = {n: (data[4 + 80 * (n - 1) + 2:][:data[4 + 80 * (n - 1)]].decode(), data[5 + 80 * (n - 1)]) for n in range(1, 5)}
    assert data == store(out, voice)
    return out


SAVE, QUIT = (PRE, 3), (VM, 30)


def test_editor():
    h = Head(*HEAD)
    before = h.read(SETTINGS, 0x54)
    edit(h, 2, [*typed("CQ N0CALL"), QUIT])                       # not saved
    assert h.read(FLASH, 4) == b"\0\0\0\0"
    edit(h, 2, [*typed("CQ N0CALL"), *[(AGC, 3)] * 5, (CMP, 3), SAVE])
    assert saved(h) == {1: ("", 0), 2: ("CQ N0CALL", 4), 3: ("", 0), 4: ("", 0)}
    edit(h, 4, [*typed("TU/?"), SAVE])
    edit(h, 2, [("filter", -7), (FILTER, 3), *typed("DE"), (FILTER, 3), ("filter", 99), (KEY, 3), SAVE])      # insert, go to the end, delete
    assert saved(h) == {1: ("", 0), 2: ("CQ DE  N0CAL"[:12], 4), 3: ("", 0), 4: ("TU/?", 0)}
    edit(h, 2, [(KEY, 2500), (CMP, 1500), SAVE])                  # held: clears the text and the repeat
    assert saved(h)[2] == ("", 0) and saved(h)[4] == ("TU/?", 0)
    assert h.read(SETTINGS, 0x54) == before
    assert h.read(0x200071A9, 1) == b"\0"                        # FUNC is off again


def test_editor_screen():
    """The text, the caret and the chosen cell are where they belong, and the main screen comes back unharmed."""
    h, amber, seen = Head(*HEAD), 0x05FF, []
    h.spectrum([5] * 160)
    h.call(0x0801720C), h.call(0x0800BCC0), h.call(0x0800D2B8), h.call(0x0800D2B8)
    main_screen = h.lcd.copy()
    look = lambda: seen.append(h.lcd.copy()) or ("dial", 0)
    actions = lambda: (yield from [*typed("CQ DE"), look(), ("filter", -2), ("dial", 9), (AGC, 3)])

    def script():
        for a in actions():
            yield a
        yield "dial", 0
        seen.append(h.lcd.copy())
        yield QUIT

    edit(h, 1, script())
    lcd = seen[-1]
    assert lcd[24, 5 + 3 * 6] == amber and np.count_nonzero(lcd[24] == amber) == 6           # caret under the D
    cells = {(i % 13, i // 13) for i in range(45) if lcd[52 + i // 13 * 11, 2 + i % 13 * 12] == amber}
    assert cells == {(0, 1)}                                      # E + 9 = N
    assert lcd[15:23, 5:35].any() and not lcd[15:23, 35:155].any() and lcd[99:107, 35:155].any()
    assert np.array_equal(h.lcd, main_screen)


def test_editor_limits():
    h = blind(Head(*HEAD))
    full = (GRID * 2)[:75]
    edit(h, 1, [("filter", -3), (KEY, 3), *typed(full + "XX"), (FILTER, 3), *[(AGC, 3)] * 70, SAVE])
    assert saved(h)[1] == (full, 60)
    edit(h, 1, [("filter", -200), (KEY, 3), ("filter", 1), (KEY, 3), ("filter", 200), ("dial", -46 * 3), (DIAL, 3), SAVE])
    assert saved(h)[1] == (full[1:] + GRID[-3 % 45], 60)


def test_editor_against_a_model():
    rng, h, text, cell = random.Random(3), blind(Head(*HEAD)), "", 0
    caret, actions = 0, []
    for _ in range(400):
        what = rng.choice(["dial", "dial", "filter", DIAL, DIAL, DIAL, DIAL, FILTER, KEY])
        n = rng.randrange(-9, 10) if isinstance(what, str) else 3
        if n == 0:
            continue
        actions.append((what, n))
        if what == "dial":
            cell = (cell + n) % 45
        elif what == "filter":
            caret = max(0, min(len(text), caret + n))
        elif what == KEY and caret:
            text, caret = text[:caret - 1] + text[caret:], caret - 1
        elif what in (DIAL, FILTER) and len(text) < 75:
            text, caret = text[:caret] + (GRID[cell] if what == DIAL else " ") + text[caret:], caret + 1
    edit(h, 3, [*actions, SAVE])
    assert saved(h)[3] == (text, 0) and len(text) > 40


def test_every_character_in_the_grid_can_be_sent():
    assert set(ITU) - {"-"} | {" "} == set(GRID) and len(GRID) == 45
    r = Radio({}, wpm=60)
    edit(r.head, 1, [*typed(GRID[:-1]), SAVE])
    r.hold(1)
    while r.playing and r.now < 20000:
        r.run(100)
    assert decode(r.log, 60) == [GRID[:-1]]


def test_stack_stays_clear_of_our_ram():
    """Fill the free RAM with a pattern, use the editor and the main screen, and see how far down the stack went."""
    h = Head(*HEAD)
    h.stack = 0x2000BFF8
    free_from = 0x20008968
    h.write(free_from, b"\xa5" * (0x2000BF00 - free_from))
    edit(h, 1, [*typed("CQ"), SAVE])
    h.spectrum([5] * 160)
    free, scope = h.read(free_from, 0x2000BF00 - free_from), range(0x200098A0, 0x200098AC)
    assert h.read(scope[0], len(scope)) != b"\xa5" * len(scope)  # where the scope is, for VFO Scroll
    deepest = next(at for at, b in enumerate(free, free_from) if b != 0xA5 and at not in scope)
    assert deepest > 0x2000A900, hex(deepest)


# ---- sent keying in the line of the CW decoder ----

DECODER, LINE = 0x2000BD48, 0x2000D804


class Line(Ear):
    """The main unit in normal use. The text is read from the 27 characters that it sends to the head."""

    def __init__(self, **kw):
        super().__init__(record=0, **kw)
        self.receive("")

    def receive(self, text):                                     # as if the stock decoder had written it
        at = self.m.read(DECODER + 0x17C6, 1)[0]
        for c in text:
            self.m.write(DECODER + 0x1740 + at, c.encode())
            at = (at + 1) & 0x7F
        self.m.write(DECODER + 0x17C6, bytes([at]))

    def run(self, ms, paddle=0):
        self.m.paddle = paddle
        for _ in range(ms):
            self.log.append(tick(self.m))
            if len(self.log) % 20 == 0:                          # a turn of the main loop that asks for a character
                self.m.u.reg_write(UC_ARM_REG_R10, 0x2000D7F0), self.m.run_code(0x0800C422, 0x0800C450, self.m.stack - 0x100)

    @property
    def line(self):
        text = self.m.read(LINE, 28)
        assert text[27] == 0 and 0 not in text[:27]                 # always full, so that stock's code for a short line never runs
        return text[:27].decode().lstrip()


@pytest.mark.parametrize("wpm,mode", [(15, 1), (30, 1), (60, 1), (22, 0)])
def test_sent_keying_is_in_the_decoder_line(wpm, mode):
    e = Line(wpm=wpm, mode=mode)
    (e.paddles if mode else e.straight)("CQ DE N0CALL/P = 73 - K", wpm)
    e.run(300)
    assert e.line.strip() == "CQ DE N0CALL/P = 73 - K" and any(tx for _, tx in e.log)
    (e.paddles if mode else e.straight)("TU 5NN", wpm)
    e.run(300)
    assert e.line == "CQ DE N0CALL/P = 73 - K TU 5NN"[-27:]      # the oldest text scrolls out


@pytest.mark.parametrize("wpm,mode", [(20, 1), (35, 1), (22, 0)])
def test_prosigns_are_one_character_in_the_decoder_line(wpm, mode):
    e, text = Line(wpm=wpm, mode=mode), "TU \5 \2\3 \4 & \6 SK \1"
    (e.paddles if mode else e.straight)(text, wpm)
    e.run(300)
    assert e.line.strip() == text


def test_what_is_no_character_is_left_out_of_the_decoder_line():
    e = Line(wpm=30, mode=0)
    CODES["*"] = ""
    for code in ("........", "..........", "...---....", "...---..--", "...---...-------", "-...-.-."):       # errors, and more than a prosign
        CODES["*"] = code
        e.straight("E * E", 30)
    e.run(300)
    assert e.line.split() == ["E"] * 12


def test_the_editor_only_takes_the_prosign_that_it_can_send():
    e = Ear(wpm=30)
    e.paddles("K \2 \5 \6 & \1 + K", 30)
    assert e.text.split() == ["K", ">", "+", "K"]


def test_received_text_is_kept_apart_from_our_own_keying():
    e = Line(wpm=30)
    e.receive("N0CALL "), e.run(300)
    assert e.line == "N0CALL "
    e.paddles("R R", 30, lambda: e.receive("ET") or 0)           # what the receiver makes of the gaps in our keying
    assert e.line == "N0CALL  R R"
    e.receive(" K"), e.run(100)
    assert e.line == "N0CALL  R R K"


def test_a_stock_decoder_is_unchanged_while_nothing_is_sent():
    e = Line()
    for text in ("CQ CQ DE ", "N0CALL N0CALL", " PSE K", " " * 30, "ABC"):
        e.receive(text), e.run(800)
    assert e.line == "ABC"
    e.receive("DE N0CALL PSE QRS QRS 5NN 73"), e.run(1500)
    assert e.line == "ABCDE N0CALL PSE QRS QRS 5NN 73"[-27:]


def test_messages_are_in_the_decoder_line_and_the_editor_is_not():
    e = Line(wpm=40)
    word = lambda number, part, a, b, c: number << 29 | part << 24 | sum((ord(x) - 32 & 63) << 6 + 6 * i for i, x in enumerate((a, b, c)))
    frames = [word(1, 0, "C", "Q", " "), word(1, 1, "K", "\x5f", "\x5f"), 1 << 29 | 31 << 24]
    for i in range(60):
        e.m.write(FRAME + 0x58, frames[i % 3]), e.run(40)
    assert e.line.strip() == "CQ K"
    e.m.write(FRAME + 0x58, RECORD), e.run(40)
    e.paddles("TEST", 40)
    e.m.write(FRAME + 0x58, 0), e.run(400)
    assert e.line.strip() == "CQ K"
    e.paddles("73", 40), e.run(300)
    assert e.line.strip() == "CQ K 73"
    for i in range(60):                                          # SK in a message is >
        e.m.write(FRAME + 0x58, [word(2, 0, ">", "\x5f", "\x5f"), 2 << 29 | 31 << 24][i % 2]), e.run(20)
    assert e.line.strip() == "CQ K 73 \1"


def test_tuning_up_with_a_straight_key_does_not_upset_the_speed():
    e = Line(wpm=20, mode=0)
    e.straight("TEST", 20), e.run(5000, 1), e.run(1000), e.straight("DE N0CALL", 20), e.run(500)
    assert e.line.split() == ["TEST", "T", "DE", "N0CALL"]


# ---- storage ----

def test_messages_live_in_a_page_that_stock_never_touches():
    """Every stock routine that saves something, and the factory reset, with a message stored."""
    h = Head(*HEAD)
    touched, write = set(), h.write
    h.write = lambda a, data: (touched.add(a & ~0x7FF) if 0x08000000 <= a < 0x08040000 else None, write(a, data))[1]
    edit(h, 1, [*typed("CQ"), SAVE])
    assert touched == {FLASH}
    before = h.read(FLASH, 2048)
    touched.clear()
    for routine in (0x0800FD6C, 0x0800FDA4, 0x0800FED4, 0x0800FF44, 0x08010208):
        h.call(routine)
    assert touched == {0x0803D800, 0x0803E000, 0x0803E800, 0x0803F800} and h.read(FLASH, 2048) == before
    assert saved(h)[1] == ("CQ", 0)
