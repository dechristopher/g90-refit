"""CW with PTT held, as on other radios: with Break-In off, too, the key sends then. The whole main unit, up to the converter, beside stock."""
import struct

import numpy as np
import pytest
from test_keyer import MAIN
from test_stuck import config
from test_voice import PTT, station

STRAIGHT, RIGHT = 0, 2                                           # Key Type
HELD = {None: 0, "key": PTT, "socket": PTT}


def keying(names=MAIN, ptt="key", break_in=False, key=STRAIGHT, wpm=20):
    r = station(mode=4, names=names, freq=14_025_000)
    r.settings[0x3D] = r.settings[0x3D] & ~3 | key
    word, = struct.unpack_from("<I", r.settings, 0x24)
    struct.pack_into("<I", r.settings, 0x24, word & ~(1 << 16) | break_in << 16 | 1 << 17)
    r.passes(10)
    if ptt:
        r.switch(ptt)
    r.passes(40)
    r.sent = []
    return r


def elements(r, down=12, up=12, n=4):
    """The key down and up n times, or a paddle. In passes of the main loop."""
    for _ in range(n):
        r.paddle |= 1
        r.passes(down)
        r.paddle &= ~1
        r.passes(up)


def sent(r):
    """Lengths in ms of what went to the converter, on and off in turn, beginning with the first one that is on."""
    on = np.concatenate([[0], np.abs(np.concatenate([a for a, *_ in r.sent])) > 2e-3, [0]]).astype(int)
    return np.diff(np.flatnonzero(np.diff(on))) / 48


@pytest.mark.parametrize("key", (STRAIGHT, RIGHT))
@pytest.mark.parametrize("break_in", (False, True))
@pytest.mark.parametrize("ptt", ("key", "socket"))
def test_the_key_sends_while_ptt_is_held(ptt, break_in, key):
    """As stock does it: the same number of elements, each as long, and the transmitter stays on in between."""
    seen = []
    for names in (("main",), MAIN):
        r = keying(names, ptt, break_in, key)
        elements(r, *(60, 40, 1) if key else ())                 # held, as ours remembers a press and stock does not
        assert r.transmitting and all(on for *_, on in r.sent)
        seen.append(sent(r))
    stock, ours = seen
    assert len(ours) == len(stock) >= 3 and np.allclose(ours, stock, atol=4)


@pytest.mark.parametrize("key", (STRAIGHT, RIGHT))
def test_without_ptt_break_in_decides(key):
    for break_in, n in ((False, 0), (True, 5 if key else 7)):
        r = keying(ptt=None, break_in=break_in, key=key)
        elements(r)
        assert len(sent(r)) == n


@pytest.mark.parametrize("ptt", ("key", "socket"))
def test_letting_go_of_ptt_in_the_middle_of_a_word(ptt):
    """With Break-In on the rest goes out, too: six elements. With it off nothing does any more: two, and a part of the third."""
    for break_in, n in ((True, 11), (False, 5)):
        r = keying(ptt=ptt, break_in=break_in)
        elements(r, n=2)
        r.paddle |= 1
        r.passes(6)
        r.switch(ptt, False)
        r.passes(6)
        r.paddle &= ~1
        r.passes(12)
        elements(r, n=3)
        r.passes(150)
        assert len(sent(r)) == n and not r.transmitting


def test_tx_limit_ends_it():
    """One counts from PTT, so CW with it held is no way around the limit."""
    r = keying()
    struct.pack_into("<I", r.settings, 0x58, config(10, 1))
    r.passes(20)
    elements(r, n=1)
    r.write(0x2000DC30, struct.pack("<I", 1071 * 60 - 5))
    r.passes(20)
    r.sent = []
    elements(r)
    assert not r.transmitting and len(sent(r)) == 0
