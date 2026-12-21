"""Runs the real V1.81 routines, stock and patched, in a Cortex-M4 emulator. Proves logic, not behaviour on a radio.

uv run --with pytest --with unicorn --with numpy --with cryptography pytest -q tests
"""
import struct
import sys
from pathlib import Path

import numpy as np
import pytest
from unicorn import UC_ARCH_ARM, UC_HOOK_CODE, UC_MODE_MCLASS, UC_MODE_THUMB, Uc
from unicorn.arm_const import *

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT))
import g90fw

STOP, STACK = 0x080FF000, 0x2000BF00
MAIN, HEAD = ROOT / "patches/span-main", ROOT / "patches/span-head"


@pytest.fixture(scope="module")
def images():
    return {d.name: (g90fw.stock_for([d])[1], g90fw.apply(g90fw.stock_for([d])[1], [d])) for d in (MAIN, HEAD)}


def machine(image):
    u = Uc(UC_ARCH_ARM, UC_MODE_THUMB | UC_MODE_MCLASS)
    u.ctl_set_cpu_model(UC_CPU_ARM_CORTEX_M4)
    u.mem_map(0x08000000, 0x100000)
    u.mem_map(0x20000000, 0x30000)
    u.mem_write(g90fw.BASE, image)
    u.reg_write(UC_ARM_REG_FPEXC, 0x40000000)
    return u


def call(u, addr, stack=STACK, **regs):
    u.reg_write(UC_ARM_REG_SP, stack)
    u.reg_write(UC_ARM_REG_LR, STOP | 1)
    for k, v in regs.items():
        u.reg_write(globals()[f"UC_ARM_REG_{k.upper()}"], v)
    u.emu_start(addr | 1, STOP, timeout=20_000_000, count=20_000_000)
    assert u.reg_read(UC_ARM_REG_PC) == STOP


def spectrum(image, hz, scale):
    """Body: set the scale through the firmware's own setter, then run the FFT-to-160-pixels routine on a tone."""
    u = machine(image)
    data, end, load = 0x20000000, 0x20001674, 0x0802D4A8                  # from the reset handler
    u.mem_write(data, bytes(image[load - g90fw.BASE:load - g90fw.BASE + end - data]))
    call(u, 0x08007FE4, stack=0x2002FF00, s0=struct.unpack("<I", struct.pack("<f", scale))[0])
    n = np.arange(1024)
    iq = np.empty(2048, "<f4")
    iq[0::2] = 0.1 * np.cos(2 * np.pi * hz * n / 48000)
    iq[1::2] = -0.1 * np.sin(2 * np.pi * hz * n / 48000)                  # sign chosen so +hz lands right of centre
    u.mem_write(0x20007C5C, iq.tobytes())
    u.mem_write(0x20009C5C, np.repeat(0.5 - 0.5 * np.cos(2 * np.pi * n / 1024), 2).astype("<f4").tobytes())
    u.mem_write(0x2000BC5C, b"\1")
    u.mem_write(0x200001CA, b"\2")
    call(u, 0x08008034, stack=0x2002FF00)
    return np.frombuffer(bytes(u.mem_read(0x20005B0C, 320)), "<u2")


def test_stock_ignores_scale(images):
    stock = images["span-main"][0]
    assert all((spectrum(stock, 3000, s) == spectrum(stock, 3000, 1)).all() for s in (2, 5, 10))


@pytest.mark.parametrize("hz", [-18000, -3000, 0, 700, 3000, 18000])
def test_scale_1_is_identical_to_stock(images, hz):
    stock, patched = images["span-main"]
    assert (spectrum(patched, hz, 1) == spectrum(stock, hz, 1)).all()


@pytest.mark.parametrize("scale,hz", [(1, 9000), (1, -9000), (2, 6000), (2, -6000), (3, 3000), (3, -3000), (4, 1500), (4, -1500)])
def test_zoom_places_tone(images, scale, hz):
    zoom = 2 ** (scale - 1)
    pixel = 80 + hz * zoom / 300
    # stock sums FFT bins k..k+5 (6 x 46.9 Hz), so the peak sits up to 6 bins left of the true pixel
    assert pixel - 6 * 46.875 * zoom / 300 - 1 <= spectrum(images["span-main"][1], hz, scale).argmax() <= pixel + 1


def popup(image, start, delta, vfo=0):
    """Head: run the SCALE popup handler; returns (new value, label, frame words that changed elsewhere)."""
    u, frame = machine(image), 0x200057EC
    before = bytearray(b"\xA5" * 0x60)
    before[0x36] = vfo
    before[0x13 + 16 * vfo] = 0xA0 | start
    u.mem_write(frame, bytes(before))
    seen = {}

    def draw(uc, addr, size, _):                                          # stub the LCD call, keep its title argument
        if addr == 0x08009A54:
            seen["title"] = bytes(uc.mem_read(uc.reg_read(UC_ARM_REG_R1), 8)).split(b"\0")[0].decode()
            uc.reg_write(UC_ARM_REG_PC, uc.reg_read(UC_ARM_REG_LR))

    u.hook_add(UC_HOOK_CODE, draw)
    call(u, 0x0800AD94, r0=delta & 0xFFFFFFFF)
    after = bytes(u.mem_read(frame, 0x60))
    value = after[0x13 + 16 * vfo]
    assert value >> 4 == 0xA
    others = [i for i in range(0x60) if after[i] != before[i] and i != 0x13 + 16 * vfo]
    return value & 15, seen["title"], others


@pytest.mark.parametrize("vfo", [0, 1])
def test_head_popup(images, vfo):
    stock, patched = images["span-head"]
    assert popup(stock, 1, +1, vfo) == (1, "SCALE", [])                   # stock is pinned
    steps = [(1, 1, 2), (2, 1, 3), (3, 1, 4), (4, 1, 4), (4, -1, 3), (2, -1, 1), (1, -1, 1), (1, 9, 4)]
    assert [popup(patched, s, d, vfo) for s, d, _ in steps] == [(want, "SPAN", []) for *_, want in steps]


def test_refuses_wrong_base(images):
    with pytest.raises(SystemExit):
        g90fw.apply(images["span-head"][0], [MAIN])
