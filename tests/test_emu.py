"""What tests/emu.py does when a test goes wrong."""
import gc
import weakref

import emu
import pytest
from emu import Head

LOOP = 0x08001000                                                # where the bootloader is in a radio. Here that is empty


@pytest.fixture
def endless():
    """A head that never comes back, and lets the test do something every ms."""
    h = Head("head")
    h.write(LOOP, bytes.fromhex("FEE7"))                         # b .
    h.u.ctl_remove_cache(LOOP, LOOP + 4)
    return h


def test_a_test_cannot_fill_the_memory(endless, monkeypatch):
    """It fails, and says why, long before the computer has none left."""
    pictures = []
    monkeypatch.setattr(emu, "MOST_MEMORY", emu.memory() + 100)
    endless.clock(lambda ms: pictures.append(endless.lcd.copy()), 0x2000B000)
    with pytest.raises(MemoryError):
        endless.call(LOOP)
    assert 100 < len(pictures) * endless.lcd.nbytes >> 20 < 700


@pytest.mark.parametrize("nested", [False, True])
def test_a_test_cannot_run_forever(endless, monkeypatch, nested):
    """Also when it is an interrupt that keeps it busy, over and over."""
    monkeypatch.setattr(emu, "LONGEST", 1)
    endless.write(LOOP + 8, bytes.fromhex("7047"))               # bx lr
    endless.clock(lambda ms: nested and endless.interrupt(LOOP + 8), 0x2000B000)
    with pytest.raises(TimeoutError):
        endless.call(LOOP)


def test_a_head_that_nobody_needs_is_gone():
    """It takes some MB. When each of them stayed, 11 workers needed more memory than a computer with 16 GB has."""
    heads = []
    for _ in range(3):
        h = Head("head")
        h.clock(lambda ms, h=h: h.lcd.any(), 0x2000B000)         # as most tests do it: the callback knows the head
        h.spectrum([5] * 160)
        heads.append(weakref.ref(h))
    del h
    gc.collect()
    assert not any(ref() for ref in heads)
