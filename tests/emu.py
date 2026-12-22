"""Runs the real V1.81 firmware routines, stock or patched, in a Cortex-M4 emulator. Proves logic, not behaviour on a radio."""
import functools
import struct
import sys
import tomllib
from pathlib import Path

import numpy as np
from unicorn import UC_ARCH_ARM, UC_HOOK_CODE, UC_MODE_MCLASS, UC_MODE_THUMB, Uc
from unicorn.arm_const import *

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT))
import g90fw

STOP = 0x080FF000
DATA = {"main": (0x0802D4A8, 0x1674, 0x2002FF00), "head": (0x08024078, 0x5B8, 0x2000BF00)}      # .data copy, size, stack


@functools.cache
def build(*names):
    """(patched image, {symbol: address}) for patches applied together, or the stock image for just a unit name."""
    if names[0] in DATA:
        return next(g90fw.stock_for([p.parent])[1] for p in (ROOT / "patches").glob("*/patch.toml")
                    if tomllib.loads(p.read_text())["unit"] == names[0]), {}
    dirs, syms = [ROOT / "patches" / n for n in names], {}
    image = g90fw.stock_for(dirs)[1]
    for i, d in enumerate(dirs):
        spec = tomllib.loads((d / "patch.toml").read_text())
        syms |= g90fw.link(d / spec["src"], spec["unit"], g90fw.BASE + len(g90fw.apply(image, dirs[:i])))[1]
    return g90fw.apply(image, dirs), syms


class Machine:
    def __init__(self, *names):
        self.image, self.syms = build(*names)
        unit = g90fw.unit_of(self.image)
        load, size, self.stack = DATA[unit]
        self.u = u = Uc(UC_ARCH_ARM, UC_MODE_THUMB | UC_MODE_MCLASS)
        u.ctl_set_cpu_model(UC_CPU_ARM_CORTEX_M4)
        for base, length in ((0, 0x10000), (0x08000000, 0x100000), (0x20000000, 0x30000), (0x40000000, 0x100000)):
            u.mem_map(base, length)
        u.mem_write(g90fw.BASE, self.image)
        u.mem_write(0x20000000, self.image[load - g90fw.BASE:load - g90fw.BASE + size])
        u.reg_write(UC_ARM_REG_FPEXC, 0x40000000)

    def write(self, addr, data):
        self.u.mem_write(addr, data if isinstance(data, bytes) else struct.pack("<I", data & 0xFFFFFFFF))

    def read(self, addr, size):
        return bytes(self.u.mem_read(addr, size))

    def word(self, addr):
        return struct.unpack("<i", self.read(addr, 4))[0]

    def text(self, addr):
        return self.read(addr, 40).split(b"\0")[0].decode()

    def stub(self, first, last, action):
        """Instead of running code in first..last, call action(r0, r1, r2, r3) and return."""
        def hook(uc, addr, size, _):
            result = action(*(uc.reg_read(r) for r in (UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_R3)))
            uc.reg_write(UC_ARM_REG_R0, result or 0)
            uc.reg_write(UC_ARM_REG_PC, uc.reg_read(UC_ARM_REG_LR))
        self.u.hook_add(UC_HOOK_CODE, hook, begin=first, end=last)

    def call(self, where, *args):
        u = self.u
        for reg, v in zip((UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_R3), args):
            u.reg_write(reg, v & 0xFFFFFFFF)
        u.reg_write(UC_ARM_REG_SP, self.stack)
        u.reg_write(UC_ARM_REG_LR, STOP | 1)
        u.emu_start(self.syms.get(where, where) | 1, STOP, timeout=30_000_000)
        assert u.reg_read(UC_ARM_REG_PC) == STOP, f"stopped at {u.reg_read(UC_ARM_REG_PC):#x}"
        assert u.reg_read(UC_ARM_REG_SP) == self.stack
        r0 = u.reg_read(UC_ARM_REG_R0)
        return r0 - (1 << 32) if r0 >> 31 else r0
