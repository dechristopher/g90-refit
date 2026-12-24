"""Runs the real V1.81 firmware routines, stock or patched, in a Cortex-M4 emulator. Proves logic, not behaviour on a radio."""
import functools
import struct
import threading
import time
import sys
import tomllib
from pathlib import Path

import numpy as np
from unicorn import UC_ARCH_ARM, UC_HOOK_CODE, UC_HOOK_MEM_WRITE, UC_MODE_MCLASS, UC_MODE_THUMB, Uc
from unicorn.arm_const import *

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT))
import g90fw

STOP = 0x080FF000
SETTINGS = 0x200057EC
DATA = {"main": (0x0802D4A8, 0x1674, 0x2002FF00), "head": (0x08024078, 0x5B8, 0x2000BF00)}      # .data copy, size, stack


@functools.cache
def build(*names):
    """(patched image, {symbol: address}) for patches applied together, or the stock image for just a unit name."""
    if names[0] in DATA:
        return next(g90fw.stock_for([p.parent])[1] for p in (ROOT / "patches").glob("*/patch.toml")
                    if tomllib.loads(p.read_text())["unit"] == names[0]), {}
    dirs = [ROOT / "patches" / n for n in names]
    return g90fw.combine(g90fw.stock_for(dirs)[1], dirs)


RUNNING = {}


def watchdog():
    """Stop code that hangs. Unicorn's own timeout starts a thread for every call, which doubles the time of short ones."""
    while time.sleep(1) is None:
        for u, since in list(RUNNING.items()):
            if time.monotonic() - since > 60:
                u.emu_stop()


threading.Thread(target=watchdog, daemon=True).start()


class Machine:
    def __init__(self, *names):
        self.image, self.syms = build(*names)
        unit = g90fw.unit_of(self.image)
        load, size, self.stack = DATA[unit]
        self.u = u = Uc(UC_ARCH_ARM, UC_MODE_THUMB | UC_MODE_MCLASS)
        u.ctl_set_cpu_model(UC_CPU_ARM_CORTEX_M4)
        for base, length in ((0, 0x10000), (0x08000000, 0x100000), (0x20000000, 0x30000), (0x40000000, 0x100000),
                             (0xE0000000, 0x100000)):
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

    def returns(self, value, *functions):
        """Make functions do nothing but return a small constant; much faster than stub()."""
        for f in functions:
            self.write(f, struct.pack("<HH", 0x2000 | value, 0x4770))                # movs r0, #value; bx lr
            self.u.ctl_remove_cache(f, f + 4)

    def call(self, where, *args):
        u = self.u
        for reg, v in zip((UC_ARM_REG_R0, UC_ARM_REG_R1, UC_ARM_REG_R2, UC_ARM_REG_R3), args):
            u.reg_write(reg, v & 0xFFFFFFFF)
        u.reg_write(UC_ARM_REG_SP, self.stack)
        u.reg_write(UC_ARM_REG_LR, STOP | 1)
        RUNNING[u] = time.monotonic()
        u.emu_start(self.syms.get(where, where) | 1, STOP)
        del RUNNING[u]
        assert u.reg_read(UC_ARM_REG_PC) == STOP, f"stopped at {u.reg_read(UC_ARM_REG_PC):#x}"
        assert u.reg_read(UC_ARM_REG_SP) == self.stack
        r0 = u.reg_read(UC_ARM_REG_R0)
        return r0 - (1 << 32) if r0 >> 31 else r0


class Head(Machine):
    """The head unit with its LCD, buttons and knobs. The firmware's own graphics library draws; self.lcd is what it sent."""
    booted = {}                                                  # RAM and picture after start-up, which takes a second
    KEYS, KNOBS = 0x200081F0, {"volume": 0x200003B4, "filter": 0x20000390, "dial": 0x2000036C}

    def __init__(self, *names, mode=4, pitch=700, freq=14_025_000):
        super().__init__(*names)
        self.lcd, self.window, self.at = np.zeros((128, 160), "<u2"), [0, 159, 0, 127], 0
        self.command, self.args, self.is_data, self.on_delay = 0, b"", False, lambda ms: None
        self.u.hook_add(UC_HOOK_MEM_WRITE, self._pin, begin=0x40010810, end=0x40010817)
        for start, send in ((0x0801345C, lambda p, n: self._bytes(self.read(p, n))), (0x080134AC, lambda p, n: self._pixels(self.read(p, 2) * n)),
                            (0x080134F8, lambda p, n: self._pixels(self.read(p, 2 * n)))):
            self.stub(start + 4, start + 4, lambda p, n, *_, send=send: self._send(send, p, n & 0xFFFF))
        self.stub(0x0800A464, 0x0800A464, lambda ms, *_: self.on_delay(ms))
        self.stub(0x08005404, 0x08005404, lambda *_: 0)          # flash: unlock, lock, erase page, write word
        self.stub(0x0800541C, 0x0800541C, lambda *_: 0)
        self.stub(0x0800542C, 0x0800542C, lambda a, *_: self.write(a, b"\xff" * 2048))
        self.stub(0x080054F8, 0x080054F8, lambda a, v, *_: self.write(a, v))
        booted = Head.booted.get((names, mode, pitch, freq))
        if booted:
            self.write(0x20000000, booted[0])
            self.lcd[:] = booted[1]
            return
        self.call(0x08017280), self.call(0x0801720C)             # start the graphics library, clear the screen
        self.call(0x080101A8)                                    # settings: flash is empty, so the stock defaults
        for vfo in (0x04, 0x14):
            self.write(SETTINGS + vfo, struct.pack("<IBB", freq, 0, mode))
        self.write(SETTINGS + 0x24, 0x30000)                     # QSK on, inside a band
        self.write(SETTINGS + 0x50, self.word(SETTINGS + 0x50) & ~0xFFF0 | pitch << 4)
        self.call(0x0800BCC0)                                    # draw the main screen
        Head.booted[names, mode, pitch, freq] = self.read(0x20000000, 0x30000), self.lcd.copy()

    def _pin(self, uc, kind, addr, size, value, _):
        if value & 8:
            self.is_data = addr == 0x40010810
            uc.mem_write(0x4001080C, b"\x08" if self.is_data else b"\0")          # as the pin is

    def _send(self, send, p, n):
        """Stock's functions for the screen, after their first two instructions, where power-head may branch off: r4 is on the stack."""
        self.u.reg_write(UC_ARM_REG_SP, self.u.reg_read(UC_ARM_REG_SP) + 4)
        send(p, n)

    def _bytes(self, data):
        if not self.is_data:
            self.command, self.args = data[0], b""
            if self.command == 0x2C:
                self.at = 0
        else:
            self.args += data
            if self.command in (0x2A, 0x2B) and len(self.args) == 4:
                i = 2 * (self.command - 0x2A)
                self.window[i:i + 2] = struct.unpack(">HH", self.args)

    def _pixels(self, data):
        x0, x1, y0, y1 = self.window
        width, values = x1 - x0 + 1, np.frombuffer(data, "<u2")
        i = (self.at + np.arange(len(values))) % (width * (y1 - y0 + 1))
        x, y = x0 + i % width, y0 + i // width
        seen = (x < 160) & (y < 128)
        self.lcd[y[seen], x[seen]] = values[seen]
        self.at += len(values)

    def rgb(self):
        return np.stack([(self.lcd & 31) * 255 // 31, (self.lcd >> 5 & 63) * 255 // 63, (self.lcd >> 11) * 255 // 31], -1)

    def turn(self, knob, steps):
        self.write(self.KNOBS[knob], self.word(self.KNOBS[knob]) + steps)

    def spectrum(self, levels, transmit=False):
        """One frame from the main unit, then the stock screen update."""
        self.write(0x200056A8, np.asarray(levels, "<u2").tobytes())
        self.write(0x20005678, struct.pack("<III", 0x3000A0C8, 0x01810010, 0x40000000 if transmit else 0))
        self.write(0x20000334, b"\1"), self.write(0x200071C7, bytes([transmit]))
        self.call(0x0800C170)

    LINES = ("Filter Mode", "Fast Dial", "Key Debounce", "Battery", "Band Stack", "RCLK Tune", "Version", "Backlight", "Scope", "Decoder", "Power On", "Power Off",
             "AUX IN Volume", "AUX OUT Volume", "ON/OFF Beep", "Sidetone", "Digital NR", "Auto Notch", "Up Down", "F1", "F2", "Clean TX", "License", "KNOB", "VOL", "MW", "A/B", "PRE", "CMP",
             "NB")

    def system_menu(self, line, *script):
        """Opens the system menu at this line and does this in it: a key, ("turn", clicks) of the dial, or "look". Returns the pictures."""
        self.write(0x20008864, Head.LINES.index(line))               # test_menu.py goes there with the knobs
        self.write(Head.KEYS, 0x21)                                  # FUNC has opened it and is let go now
        todo, polls, pictures = [0, None], [], []
        for act in script:
            todo += [act, 0, None] if isinstance(act, int) else [act, None]

        def knob(which, *_):
            if which != 2:
                return 0
            polls.append(1)
            assert len(polls) < 100 + 20 * len(script), "the menu stays open"
            if len(polls) % 3 or not todo:
                return 0
            act = todo.pop(0)
            if act == "look":
                pictures.append(self.lcd.copy())
            elif isinstance(act, int):
                self.write(Head.KEYS, act)
            elif act:
                return act[1] & 0xFFFFFFFF
            return 0

        self.stub(0x08012EA4, 0x08012EA4, knob), self.u.ctl_flush_tb()
        self.call(0x08010F18)
        assert todo == [None]
        return pictures
