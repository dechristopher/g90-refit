"""Runs the real V1.81 firmware routines, stock or patched, in a Cortex-M4 emulator. Proves logic, not behaviour on a radio."""
import ctypes
import fcntl
import functools
import hashlib
import os
import pickle
import struct
import subprocess
import tempfile
import threading
import time
import sys
import tomllib
import weakref
from pathlib import Path

import numpy as np
import unicorn
from unicorn import (UC_ARCH_ARM, UC_HOOK_CODE, UC_HOOK_MEM_READ, UC_HOOK_MEM_WRITE, UC_MODE_MCLASS, UC_MODE_THUMB, UC_PROT_ALL, UC_PROT_READ,
                     UC_PROT_WRITE, Uc, UcError)
from unicorn.arm_const import *

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT))
import g90fw

STOP = 0x080FF000
SETTINGS = 0x200057EC
DATA = {"main": (0x0802D4A8, 0x1674, 0x2002FF00), "head": (0x08024078, 0x5B8, 0x2000BF00)}      # .data copy, size, stack


def once(path, make, *contents):
    """The file that make(path) writes for these contents. All workers share it, so that each thing is only compiled once."""
    key = hashlib.sha256(b"".join(hashlib.sha256(c).digest() for c in contents)).hexdigest()[:32]
    folder = Path(tempfile.gettempdir()) / f"g90-tests-{os.getuid()}"
    folder.mkdir(mode=0o700, exist_ok=True)
    path = folder / f"{key}-{path}"
    if not path.exists():
        with open(folder / f"{key}.lock", "w") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            if not path.exists():
                new = path.with_suffix(".new")
                make(new), os.replace(new, path)
    return path


@functools.cache
def sources():
    """Everything that decides what comes out of the compiler."""
    files = [ROOT / "g90fw.py", *sorted(p for p in (ROOT / "patches").rglob("*") if p.is_file() and p.suffix in (".c", ".h", ".s", ".S", ".toml"))]
    return [subprocess.run(["clang", "--version"], capture_output=True, check=True).stdout,
            *(part for p in files for part in (str(p.relative_to(ROOT)).encode(), p.read_bytes()))]


class Clock(ctypes.Structure):
    CHANGED = ctypes.CFUNCTYPE(None, ctypes.c_int)
    _fields_ = [("us", ctypes.c_double), ("slower", ctypes.c_double), ("at", ctypes.c_int64), ("ticks", ctypes.c_uint32), ("changed", CHANGED)]


class Stop(ctypes.Structure):
    _fields_ = [("at", ctypes.c_uint32), ("skip", ctypes.c_int32)]


class Screen(ctypes.Structure):
    _fields_ = [("lcd", ctypes.c_uint16 * (128 * 160)), ("window", ctypes.c_int32 * 4), ("at", ctypes.c_int64), ("command", ctypes.c_int32),
                ("count", ctypes.c_int32), ("data", ctypes.c_int32), ("wrong", ctypes.c_int32), ("args", ctypes.c_uint8 * 4),
                ("pins", ctypes.c_uint8 * 0x1000), ("clock", ctypes.POINTER(Clock))]


def helper():
    """fast.c, with the emulator's own library."""
    source, home = Path(__file__).with_name("fast.c"), Path(unicorn.__file__).parent
    library, = home.glob("lib/libunicorn.*.dylib")
    make = lambda path: subprocess.run(["clang", "-O2", "-std=c11", "-Wall", "-Wextra", "-Werror", "-shared", f"-I{home / 'include'}",
                                        source, library, f"-Wl,-rpath,{library.parent}", "-o", path], check=True)
    c = ctypes.CDLL(once("fast.dylib", make, source.read_bytes(), str(library).encode()))
    for f in (c.call, c.interrupt):
        f.argtypes = [ctypes.c_void_p, ctypes.c_uint32, ctypes.c_void_p, ctypes.c_int, ctypes.c_uint32, ctypes.c_uint32, ctypes.c_void_p]
    c.run.argtypes = [ctypes.c_void_p, ctypes.c_uint32, ctypes.c_uint32]
    c.go.argtypes = [ctypes.c_void_p, ctypes.c_uint32, ctypes.c_void_p]
    for f in (c.memory_on, c.stop_on, c.screen_on, c.clock_on, c.paddle_on):
        f.argtypes = [ctypes.c_void_p, ctypes.c_void_p]
    c.clock_add.argtypes = [ctypes.c_void_p, ctypes.c_void_p, ctypes.c_double]
    return c


FAST = helper()


@functools.cache
def build(*names):
    """(patched image, {symbol: address}) for patches applied together, or the stock image for just a unit name."""
    if names[0] in DATA:
        return next(g90fw.stock_for([p.parent])[1] for p in (ROOT / "patches").glob("*/patch.toml")
                    if tomllib.loads(p.read_text())["unit"] == names[0]), {}
    dirs = [ROOT / "patches" / n for n in names]
    stock = g90fw.stock_for(dirs)[1]
    made = once("image", lambda path: path.write_bytes(pickle.dumps(g90fw.combine(stock, dirs))), stock, *sources(), *(n.encode() for n in names))
    return pickle.loads(made.read_bytes())


RUNNING = {}


MOST_MEMORY, LONGEST = 1500, 60                                  # MB: most files of tests need less than 300; and s for one call
LIBPROC = ctypes.CDLL("/usr/lib/libproc.dylib")


def memory():
    """The MB that this process has, with what macOS has compressed."""
    usage = (ctypes.c_uint64 * 64)()                             # rusage_info_v2: a UUID, then ri_phys_footprint is the eighth number
    LIBPROC.proc_pid_rusage(os.getpid(), 2, ctypes.byref(usage))
    return usage[9] >> 20


def watchdog():
    """Stop code that hangs, and fail. A test may keep a picture of every ms, and wait for something that never comes: it would fill the memory until
    the whole computer stands still. Unicorn's own timeout starts a thread for every call, which doubles the time of short ones."""
    while time.sleep(0.5) is None:
        much = memory() > MOST_MEMORY
        for u, since in list(RUNNING.items()):
            if much or time.monotonic() - since > LONGEST:
                u.stuck = MemoryError(f"more than {MOST_MEMORY} MB") if much else TimeoutError(f"it runs for more than {LONGEST} s")
                u.emu_stop()


threading.Thread(target=watchdog, daemon=True).start()


def hooks_count_at_once(u):
    """Unicorn only looks for hooks when it translates code, so that code has to be translated again after one is added or taken away."""
    add, remove, places = u.hook_add, u.hook_del, {}

    def again(kind, begin, end):
        if kind == UC_HOOK_CODE and begin <= end < begin + 0x1000:
            u.ctl_remove_cache(begin, end + 2)
        else:
            u.ctl_flush_tb()

    def hook_add(kind, callback, user_data=None, begin=1, end=0):
        def watch(uc, *args):
            uc.reg_write(UC_ARM_REG_EPSR, 1 << 24)               # see rights() in fast.c
            return callback(uc, *args)

        handle = add(kind, watch if kind & (UC_HOOK_MEM_READ | UC_HOOK_MEM_WRITE) else callback, user_data, begin, end)
        places[handle] = kind, begin, end
        again(kind, begin, end)
        return handle

    def hook_del(handle):
        remove(handle), again(*places.pop(handle))

    u.hook_add, u.hook_del = hook_add, hook_del


class Machine:
    def __init__(self, *names):
        self.image, self.syms = build(*names)
        unit = g90fw.unit_of(self.image)
        load, size, self.stack = DATA[unit]
        self.u = u = Uc(UC_ARCH_ARM, UC_MODE_THUMB | UC_MODE_MCLASS)
        u.ctl_set_cpu_model(UC_CPU_ARM_CORTEX_M4)
        hooks_count_at_once(u)
        u.stuck = None                                           # or why the watchdog has stopped it
        for base, length in ((0, 0x10000), (0x08000000, 0x100000), (0x20000000, 0x30000), (0x40000000, 0x100000),
                             (0xE0000000, 0x100000)):
            u.mem_map(base, length, UC_PROT_ALL if base <= 0x08000000 else UC_PROT_READ | UC_PROT_WRITE)
        u.mem_write(g90fw.BASE, self.image)
        u.mem_write(0x20000000, self.image[load - g90fw.BASE:load - g90fw.BASE + size])
        u.reg_write(UC_ARM_REG_FPEXC, 0x40000000)
        self.closed, self.ended, self.end = ctypes.c_int32(), (ctypes.c_uint32 * 4)(), Stop(STOP)
        self.add(FAST.memory_on, self.closed), self.add(FAST.stop_on, self.end)

    def add(self, part, data):
        """A part of fast.c that watches the firmware: screen_on, clock_on, paddle_on."""
        status = part(self.u._uch, ctypes.byref(data))
        if status:
            raise UcError(status)
        self.u.ctl_flush_tb()                                    # as in hooks_count_at_once()

    @property
    def paddle(self):
        """The main unit's contacts that are closed: 1 left, 2 right, and the pins from 8 on in general."""
        return self.closed.value

    @paddle.setter
    def paddle(self, contacts):
        self.closed.value = contacts

    def contacts(self):
        """The firmware reads its pins from self.paddle."""
        self.add(FAST.paddle_on, self.closed)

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

    def emulate(self, how, *args):
        """Run the firmware with a function of fast.c, and pass on what goes wrong in it, as Uc.emu_start does it."""
        u, inside = self.u, self.u in RUNNING                    # inside: called by a hook of something that runs already, and is watched
        if u.stuck:
            raise u.stuck
        u._hook_exception = None
        if not inside:
            RUNNING[u] = time.monotonic()
        try:
            status = how(u._uch, *args)
        finally:
            if not inside:
                del RUNNING[u]
        if u.stuck:
            raise u.stuck
        if status:
            raise UcError(status)
        if u._hook_exception is not None:
            raise u._hook_exception

    def run_code(self, start, end, stack=None):
        """Any piece of the firmware, from start until it comes to end."""
        if stack:
            self.u.reg_write(UC_ARM_REG_SP, stack)
        self.emulate(FAST.run, start, end)

    def go(self, start, stop):
        """Run it from here until it comes to this Stop, for the second time if it starts there, or until something else stops it."""
        self.emulate(FAST.go, start, ctypes.byref(stop))
        return self.u.reg_read(UC_ARM_REG_PC)

    def call(self, where, *args, how=FAST.call, stack=None):
        stack = stack or self.stack
        registers = (ctypes.c_uint32 * 4)(*(v & 0xFFFFFFFF for v in args[:4]))
        self.emulate(how, self.syms.get(where, where), registers, min(len(args), 4), stack, STOP, self.ended)
        pc, sp, r0, ended = self.ended
        assert ended, f"stopped at {pc:#x}"
        assert sp == stack
        return r0 - (1 << 32) if r0 >> 31 else r0

    def interrupt(self, where, *args, stack=None):
        """call() in the middle of something else."""
        return self.call(where, *args, how=FAST.interrupt, stack=stack)


class Head(Machine):
    """The head unit with its LCD, buttons and knobs. The firmware's own graphics library draws; self.lcd is what it sent."""
    booted = {}                                                  # RAM, saved settings and picture after start-up, which takes a second
    KEYS, KNOBS = 0x200081F0, {"volume": 0x200003B4, "filter": 0x20000390, "dial": 0x2000036C}

    def __init__(self, *names, mode=4, pitch=700, freq=14_025_000):
        super().__init__(*names)
        self.screen, self.on_delay, self.clocks = Screen(window=(0, 159, 0, 127)), lambda ms: None, []
        self.lcd = np.frombuffer(self.screen, "<u2", 128 * 160).reshape(128, 160)
        self.add(FAST.screen_on, self.screen)
        self.stub(0x0800A464, 0x0800A464, lambda ms, *_: self.on_delay(ms))
        self.stub(0x08005404, 0x08005404, lambda *_: 0)          # flash: unlock, lock, erase page, write word
        self.stub(0x0800541C, 0x0800541C, lambda *_: 0)
        self.stub(0x0800542C, 0x0800542C, lambda a, *_: self.write(a, b"\xff" * 2048))
        self.stub(0x080054F8, 0x080054F8, lambda a, v, *_: self.write(a, v))
        booted = Head.booted.get((names, mode, pitch, freq))
        if booted:
            self.write(0x20000000, booted[0])
            self.write(0x0803E000, booted[1])
            self.lcd[:] = booted[2]
            return
        self.call(0x08017280), self.call(0x0801720C)             # start the graphics library, clear the screen
        self.write(0x0803E38C, b"\xff" * 0x474)                  # stock erases the page of its settings and does not fill it
        self.call(0x080101A8)                                    # settings: flash is empty, so the stock defaults
        for vfo in (0x04, 0x14):
            self.write(SETTINGS + vfo, struct.pack("<IBB", freq, 0, mode))
        self.write(SETTINGS + 0x24, 0x30000)                     # break-in on, inside a band
        self.write(SETTINGS + 0x50, self.word(SETTINGS + 0x50) & ~0xFFF0 | pitch << 4)
        self.call(0x0800BCC0)                                    # draw the main screen
        Head.booted[names, mode, pitch, freq] = self.read(0x20000000, 0x30000), self.read(0x0803E000, 0x800), self.lcd.copy()

    def call(self, *args, **kw):
        result = super().call(*args, **kw)
        assert not self.screen.wrong, "the screen would not take that"
        return result

    def clock(self, changed, ticks, slower=1):
        """Time that passes with the code and the pixels: calls changed(ms) for every new ms, which it writes to ticks before."""
        me, n = weakref.ref(self), len(self.clocks)              # weak: Python never frees what a callback from C refers to in a circle

        def new_ms(ms):
            h = me()
            try:
                h.clocks[n][1](ms)
            except BaseException as e:                           # as Unicorn's own binding does it
                h.u._hook_exception = h.u._hook_exception or e
                h.u.emu_stop()

        c = Clock(0, slower, -1, ticks, Clock.CHANGED(new_ms))
        self.clocks.append((c, changed))
        self.screen.clock = ctypes.pointer(c)
        self.add(FAST.clock_on, c)
        return c

    def rgb(self):
        return np.stack([(self.lcd & 31) * 255 // 31, (self.lcd >> 5 & 63) * 255 // 63, (self.lcd >> 11) * 255 // 31], -1)

    def turn(self, knob, steps):
        self.write(self.KNOBS[knob], self.word(self.KNOBS[knob]) + steps)

    def spectrum(self, levels, transmit=False, place=0):
        """One frame from the main unit, then the stock screen update."""
        self.write(0x200056A8, np.asarray(levels, "<u2").tobytes()), self.write(0x20005688, place)
        self.write(0x20005678, struct.pack("<III", 0x3000A0C8, 0x01810010, 0x40000000 if transmit else 0))
        self.write(0x20000334, b"\1"), self.write(0x200071C7, bytes([transmit]))
        self.call(0x0800C170)

    TOPICS = {"Favorites": [],
              "Receive": ["AGC", "PRE/ATT", "RF Gain", "Squelch", "Filter Mode", "Filter Width", "Filter Center", "Filter Low", "Filter High"],
              "Noise": ["Digital NR", "Noise Blanker", "NB Level", "NB Width", "Auto Notch", "Notch", "Notch Pitch", "Notch Width", "Notch Follow",
                        "Peak Filter", "Peak Width"],
              "CW": ["Speed", "Key Type", "Side Jack", "Iambic Mode", "Dah Ratio", "Key Debounce", "Stuck Key", "Break-In", "BK Delay", "RX Delay", "CW Tone", "CW Volume",
                     "Sidetone", "CW Decoder", "CW Focus", "Decoder Style", "CW Message"],
              "Voice": ["Mic Gain", "Mic Input", "Compressor", "Clean TX", "VOX", "VOX Gain", "Anti-VOX", "VOX Delay", "Voice Message"],
              "Transmit": ["Power", "SWR Limit", "SWR Sweep", "Tuner", "Split", "TX Limit", "Country", "License"],
              "Tuning": ["RIT", "XIT", "VFO A/B Split", "Fast Dial", "Dial Returns", "Band Stack"],
              "Display": ["Span", "Averaging", "VFO Scroll", "Recenter", "Palette", "Contrast", "Decoder", "Daylight", "Backlight", "Dim After"],
              "Buttons": ["KNOB", "VOL", "MW", "A/B", "PRE", "CMP", "NB", "Mic Up/Dn", "Mic F1", "Mic F2"],
              "System": ["Battery", "Low Batt Power", "Power On", "Power Off", "ON/OFF Beep", "AUX IN Volume", "AUX OUT Volume", "RCLK Tune", "Version"]}
    PLACE = 0x2000891C                                           # where the menu is: topic, inside, the line of each topic

    def system_menu(self, line, *script):
        """Opens the system menu at this line and does this in it: a key, ("turn", clicks) of the filter knob, or "look". Returns the pictures."""
        topic, = (n for n, names in enumerate(Head.TOPICS.values()) if line in names)
        at = list(Head.TOPICS.values())[topic].index(line)
        self.write(self.PLACE, bytes([topic, 1])), self.write(self.PLACE + 2 + topic, bytes([at]))   # test_menu.py goes there with the knobs
        self.write(Head.KEYS, 0x21)                                  # FUNC has opened it and is let go now
        todo, polls, pictures = [0, None], [], []
        for act in script:
            todo += [act, 0, None] if isinstance(act, int) else [act, None]

        def knob(which, *_):
            if which != 1:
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

        self.stub(0x08012EA4, 0x08012EA4, knob)
        self.call(0x08010F18)
        assert todo == [None]
        return pictures
