#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["cryptography"]
# ///
"""G90 Refit, an open-source patch set for the Xiegu G90. This tool builds it, and makes and applies its releases.

  uv run g90fw.py apply   REFIT.json STOCK.xgf...             makes the files to flash out of a release and Xiegu's own V1.81. Needs no key

  uv run g90fw.py info    FILE.xgf...                         the unit, and for one of ours the version and the commit
  uv run g90fw.py decrypt IN.xgf OUT.bin
  uv run g90fw.py encrypt IN.bin OUT.xgf
  uv run g90fw.py build   main | head | patches/NAME...       to try it: build/G90_MainUnit_v1.83.xgf. The Version page then says "local"
                          [-o OUT.xgf] [--id 3FA9C1]          and six random digits, or these
  uv run g90fw.py release                                     both units from the last commit, with its hash in them (docs/releasing.md)
  uv run g90fw.py pack    MAIN.xgf HEAD.xgf OUT.json          what they have that stock V1.81 has not, as a release has it
  uv run g90fw.py check   FILE.xgf...                         builds the commit that a release says it is from, and compares
  uv run g90fw.py sizes                                       of the versions in build/, and the room that is left (docs/sizes.md)

All but apply need the AES key, from $G90_KEY or ./.g90key (64 hex digits). This tool never talks to the radio.
"""
# How it works, for whoever has to change it
# ------------------------------------------
# The G90 has two processors, and each has a firmware of its own: the head unit (screen, knobs, keys; Cortex-M3) and the main unit (the radio
# itself; Cortex-M4). Xiegu publishes both as .xgf files. Such a file is nothing but the program as it lies in the flash from BASE on, encrypted.
#
# We have no source of Xiegu's program, so we do not compile a new one. We put our own code behind the end of theirs, and change a few of their
# instructions so that they jump there. Every folder in patches/ is one such patch:
#
#     patch.toml   what it is for, and its sites: addresses in Xiegu's program, the bytes that have to be there now, and what replaces them
#     hook.c       the code that is added
#
# patches/order.toml says in which order they are applied. A patch can call the functions of those before it, and may change them by a site
# whose address is the name of a function.
#
# The way from the sources to a file, and where to find it below:
#
#     stock_for()    finds Xiegu's file and decrypts it                          "Files"
#     compile_hook() clang makes an object file of one hook.c                    "From C to bytes"
#     Linker         gives its parts their addresses, and leaves out what is     "Linking"
#                    there already
#     combine()      does that for one patch after the other, and changes the    "Patching"
#                    sites
#     encrypt()      and back into a file
#
# There is no linker script and no libc. The linker here is small because it has only one job: put read-only code and constants at the end of an
# image. Patches have no variables of the usual kind, as there is no start-up code that would set them. Their RAM is at fixed addresses, written
# in the sources, and docs/memory.md has the maps of what is free. docs/architecture.md explains all of this at more length.
#
# A new patch, step by step:
#
#     1. Find the place in Xiegu's program with a disassembler. docs/findings.md says what is known about it.
#     2. Make the folder patches/NAME-head or patches/NAME-main with the two files, and put its name into patches/order.toml. Memory that it needs is
#        entered in docs/memory.toml.
#     3. Call Xiegu's functions as in patches/direct.h, and draw with patches/draw.h. A setting for the menu: patches/menu.h and
#        patches/menu-head/topics.h.
#     4. Write a test, tests/test_NAME.py. tests/emu.py runs what combine() returns in an emulator, next to Xiegu's program.
#     5. Raise patches/version.h, and build both units. The output says how large they have become, and what room is left.
#
# If something goes wrong: every check here ends in die() with a sentence that says what to look at.
import argparse, base64, bisect, collections, hashlib, io, json, os, re, secrets, struct, subprocess, sys, tarfile, tempfile, tomllib
from dataclasses import dataclass, field
from pathlib import Path
from cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes

ROOT = Path(__file__).resolve().parent
STOCK = ROOT / "firmware" / "stock"     # Xiegu's files. They are not in the repository

# ---- the two units ----

BASE = 0x08004000                       # both: the first 16 KB of the flash are the bootloader, which nobody here ever touches
UNITS = {0x2000C000: "head", 0x20030000: "main"}          # an image begins with the initial stack pointer, the end of the RAM: that tells them apart
LIMIT = {"head": 0x0803C800, "main": 0x08080000}          # images have to end before this. Then come settings and messages (docs/findings.md)
FILES = {"head": "G90_DispUnit", "main": "G90_MainUnit"}  # how Xiegu's file names begin, and ours

CC = {"head": ["--target=thumbv7m-none-eabi", "-mcpu=cortex-m3", "-mfloat-abi=soft"],
      "main": ["--target=thumbv7em-none-eabihf", "-mcpu=cortex-m4", "-mfpu=fpv4-sp-d16", "-mfloat-abi=hard"]}
# In the head room is short, and small code is as fast there. In the main unit there is room, and the audio interrupt has no time to spare.
OPTIMIZE = {"head": ["-Oz", "-ffunction-sections", "-fdata-sections"], "main": ["-O2"]}
FOLDS = {"head"}                        # units in which the linker leaves out what is there already. It needs every function in a section of its own
BLOCK = 16                              # bytes that are encrypted together
ALIGN = {"head": 4, "main": 16}         # where a patch may begin. 16 is a line of the main unit's flash cache
CFLAGS = ["-std=c11", "-fno-strict-aliasing", "-fno-unroll-loops", "-fno-vectorize", "-ffreestanding", "-fno-unwind-tables",
          "-fno-jump-tables", "-Wall", "-Wextra", "-Werror"]
LIBRARY = {"head": {"__aeabi_memcpy": 0x0801BC25}, "main": {}}                # what the compiler may call by itself: Xiegu's memmove does it


def die(msg):
    raise SystemExit(f"error: {msg}")


# ---- Files ----
# An .xgf file is the image, encrypted with AES-256 in ECB mode: every 16 bytes for themselves, without a header and without a checksum. One key
# is good for both units. As equal blocks are encrypted equally, a changed byte only changes its own 16 bytes of the file. "Releases" uses that.

def cipher():
    text = os.environ.get("G90_KEY") or ((ROOT / ".g90key").read_text() if (ROOT / ".g90key").exists() else "")
    try:
        key = bytes.fromhex(text.strip())
    except ValueError:
        key = b""
    if len(key) != 32:
        die("no AES key: put 64 hex digits in .g90key or $G90_KEY")
    return Cipher(algorithms.AES(key), modes.ECB())


def decrypt(xgf):
    if not xgf or len(xgf) % 16:
        die(f"{len(xgf)} bytes is not a whole number of AES blocks")
    return cipher().decryptor().update(xgf)


def encrypt(image):
    return cipher().encryptor().update(image + bytes(-len(image) % 16))


def unit_of(image):
    """"head" or "main". Also the check that something is an image at all, for example that the key was the right one."""
    sp, reset = struct.unpack_from("<II", image)
    if sp not in UNITS or not (reset & 1 and BASE < reset < BASE + len(image)):
        die("not a G90 V1.77b+ application image (bad vector table: wrong key or wrong file)")
    return UNITS[sp]


def stock_for(patch_dirs):
    """(path, image) of the file of Xiegu's that these patches are made for. They name it by its SHA-256."""
    specs = [spec_of(d) for d in patch_dirs]
    if len({s["base"] for s in specs}) != 1:
        die("these patches are for different units or versions; build each unit separately")
    for f in sorted(STOCK.glob("*.xgf")):
        xgf = f.read_bytes()
        if hashlib.sha256(xgf).hexdigest() == specs[0]["base"]:
            image = decrypt(xgf)
            if encrypt(image) != xgf or unit_of(image) != specs[0]["unit"]:
                die(f"{f.name}: round trip or unit check failed")
            return f, image
    die(f"no stock image with sha256 {specs[0]['base']} in {STOCK}")


def write_new(path, data):
    """Never over a file that is there: it may be the only copy of what is on somebody's radio."""
    try:
        with open(path, "xb") as f:
            f.write(data)
    except FileExistsError:
        die(f"{path} already exists")
    print(f"{path}\n  {len(data)} bytes, sha256 {hashlib.sha256(data).hexdigest()}")


# ---- From C to bytes ----

@dataclass
class Piece:
    """A part of an object file that can be anywhere: a function with its constants, a table, or a single string."""
    data: bytearray
    align: int
    code: bool = False
    text: bool = False                                        # a string that ends with a 0
    names: list = field(default_factory=list)                 # the global symbols at its beginning
    needs: list = field(default_factory=list)                 # places in it that need an address: (offset, type, what). what: see Target
    address: int = None                                       # where it is, once that is known


@dataclass(frozen=True)
class Target:
    """What a piece needs the address of: a place in another piece of the same object file. If it is somewhere else, it is an address already."""
    piece: int
    offset: int


def compile_hook(path, unit, source):
    """The object file, as bytes. source: what BUILT_FROM is in the code, for the Version page."""
    with tempfile.TemporaryDirectory() as tmp:
        obj = Path(tmp) / "hook.o"
        flags = [*CC[unit], *([*OPTIMIZE[unit], *CFLAGS] if path.suffix == ".c" else []), f'-DBUILT_FROM="{source}"']
        if subprocess.run(["clang", *flags, "-c", str(path), "-o", str(obj)]).returncode:
            die(f"{path} does not compile")
        return obj.read_bytes()


# The few numbers of the ELF format and of its ARM supplement that occur here
SHT_PROGBITS, SHT_SYMTAB, SHT_RELA, SHT_REL, SHT_ARM_EXIDX = 1, 2, 4, 9, 0x70000001
SHF_WRITE, SHF_ALLOC, SHF_EXECINSTR, SHF_STRINGS = 1, 2, 4, 0x20
STB_LOCAL = 0
ABS32, THM_CALL, THM_JUMP24, THM_MOVW, THM_MOVT = 2, 10, 30, 47, 48           # R_ARM_...: address in a table, bl, b, the halves of movw, movt

Section = collections.namedtuple("Section", "name kind flags address at size link info align entry_size")          # at: where in the file
Symbol = collections.namedtuple("Symbol", "name section value is_global")       # section: its number, None if it is not from here

STOCK_NAME = "stock_"                   # stock_0x0800a465 is what is at this address in Xiegu's part: patches/direct.h


def sections_of(elf):
    table, (count, names) = struct.unpack_from("<I", elf, 32)[0], struct.unpack_from("<HH", elf, 48)
    raw = [Section(*struct.unpack_from("<10I", elf, table + 40 * i)) for i in range(count)]
    return [s._replace(name=text_at(elf, raw[names].at + s.name)) for s in raw]


def symbols_of(elf, sections, ours):
    """ours: the numbers of the sections that get into the radio."""
    table = next(s for s in sections if s.kind == SHT_SYMTAB)
    out = []
    for at in range(table.at, table.at + table.size, 16):
        name, value, _, info, _, section = struct.unpack_from("<IIIBBH", elf, at)
        name = text_at(elf, sections[table.link].at + name)
        out.append(Symbol(name, section if section in ours else None, value, info >> 4 != STB_LOCAL))                        # global or weak
    return out


def text_at(elf, at):
    return elf[at:elf.index(b"\0", at)].decode()


def take_apart(path, elf, known, folds):
    """An object file as [Piece]. known: {symbol: address} of all that is there already.
    folds: whether the linker will look for pieces that are there already. Then each string is one, for the others may be new."""
    sections = sections_of(elf)

    # 1. the pieces: a section, or a string of one that only has strings
    pieces, where = [], {}                                    # where: {number of a section: [(offset in it, number of the piece)]}
    for i, s in enumerate(sections):
        if not s.flags & SHF_ALLOC or not s.size or s.kind == SHT_ARM_EXIDX:
            continue
        if s.flags & SHF_WRITE or s.kind != SHT_PROGBITS:
            die(f"{path}: writable data in {s.name}; use an explicit RAM address instead")
        texts, parts = folds and bool(s.flags & SHF_STRINGS), [(0, elf[s.at:s.at + s.size])]
        if texts:
            parts = [(m.start(), m[0]) for m in re.finditer(rb"[^\0]*\0", parts[0][1])]
        where[i] = [(start, len(pieces) + n) for n, (start, _) in enumerate(parts)]
        pieces += [Piece(bytearray(data), max(s.align, 1), bool(s.flags & SHF_EXECINSTR), texts) for _, data in parts]

    def target(section, offset):
        start, piece = where[section][bisect.bisect_right(where[section], (offset, len(pieces))) - 1]
        return Target(piece, offset - start)

    # 2. the names that later patches may use or change. A function has an odd value: Thumb code
    symbols = symbols_of(elf, sections, where)
    for symbol in symbols:
        if symbol.is_global and symbol.section is not None:
            spot = target(symbol.section, symbol.value & ~1)
            pieces[spot.piece].names.append((symbol.name, spot.offset | symbol.value & 1))

    def meant(symbol, value):
        """What an entry with this symbol needs the address of: a Target, an address, or PAIR_TABLE."""
        if symbol.section is not None:
            spot = target(symbol.section, value & ~1)
            return Target(spot.piece, spot.offset | 1) if value & 1 and pieces[spot.piece].code else target(symbol.section, value)
        if symbol.name == PAIR_TABLE:                         # it does not exist yet: the linker makes it
            return PAIR_TABLE
        if symbol.name.startswith(STOCK_NAME):
            return int(symbol.name.removeprefix(STOCK_NAME), 16) + value
        if symbol.name not in known:
            die(f"{path}: undefined symbol {symbol.name}; is it in a patch that has to come before this one?")
        return known[symbol.name] + value

    # 3. the places in the pieces that need an address
    for s in sections:
        if s.kind == SHT_RELA:
            die(f"{path}: unexpected RELA relocations")
        if s.kind != SHT_REL or s.info not in where:          # info: the section that these are for
            continue
        for entry in range(s.at, s.at + s.size, 8):
            place, info = struct.unpack_from("<II", elf, entry)
            symbol, kind, spot = symbols[info >> 8], info & 255, target(s.info, place)
            data, value = pieces[spot.piece].data, symbol.value
            if kind == ABS32:                                 # it may point behind the symbol: so far is written where the address will be
                value += struct.unpack_from("<I", data, spot.offset)[0]
                data[spot.offset:spot.offset + 4] = bytes(4)
            pieces[spot.piece].needs.append((spot.offset, kind, meant(symbol, value)))
    return pieces


# ---- Packed texts ----
# The help of the menu is long, and English. In the source it is a string like any other, only with PACKED in front of it, which is a byte 1. In all
# such strings of a hook the linker takes the two letters that stand side by side most often and writes one byte from 0x80 on for them, then the
# next two, which can be such bytes themselves, and so on. The table with the pairs comes behind the texts, and the code finds it as text_pairs.
# How they are read again: patches/menu-head/hook.c, part_of().

PACKED = 1                              # how such a string begins. The byte itself does not go into the radio
PAIR_TABLE = "text_pairs"
PAIRS, DEEPEST = 128, 8                 # how many there can be, and how often one can be inside another: part_of() has room for no more
APART = ord("|")                        # stands between the parts of a text. It is never in a pair, so the parts can be counted without unpacking


def pack_texts(texts):
    """Packs these pieces, and returns the table: two bytes for each pair, the one for 0x80 first."""
    lines, pairs, depth = [list(p.data[1:-1]) for p in texts], [], dict.fromkeys(range(0x80), 0)
    if any(c >= 0x80 for line in lines for c in line):
        die("a packed text can only have ASCII letters")
    while len(pairs) < PAIRS:
        seen = collections.Counter(pair for line in lines for pair in zip(line, line[1:])
                                   if APART not in pair and max(map(depth.get, pair)) < DEEPEST - 1)
        best = max(seen, key=lambda pair: (seen[pair], pair), default=None)
        if not best or seen[best] < 4:                        # each one saves a byte, and the table needs two more
            break
        code = 0x80 + len(pairs)
        depth[code] = 1 + max(depth[c] for c in best)
        pairs.append(best)
        for line in lines:
            i = 0
            while i < len(line) - 1:
                if (line[i], line[i + 1]) == best:
                    line[i:i + 2] = [code]
                i += 1
    for piece, line in zip(texts, lines):
        piece.data = bytearray(line) + b"\0"
    return bytearray(c for pair in pairs for c in pair)


# ---- Linking ----

def branch(src, dst, link):
    """The four bytes of bl (link) or b.w from src to dst."""
    off = (dst & ~1) - (src + 4)
    if not -(1 << 24) <= off < 1 << 24:
        die(f"branch from {src:#x} to {dst:#x} is out of range")
    s, i1, i2 = off >> 24 & 1, off >> 23 & 1, off >> 22 & 1
    return struct.pack("<HH", 0xF000 | s << 10 | off >> 12 & 0x3FF,
                       (0xD000 if link else 0x9000) | (~(i1 ^ s) & 1) << 13 | (~(i2 ^ s) & 1) << 11 | off >> 1 & 0x7FF)


class Linker:
    """Puts one hook after the other behind an image, and knows what is there.

    In a unit of FOLDS nothing is there twice. Before a string or a table gets a place of its own, we look whether the same bytes are anywhere in the
    image, which can be in Xiegu's part: they have an "Off", too. And a function that is the same as one of an earlier hook, down to the addresses
    that it uses, is that one. Many hooks have the same few helpers, so this happens a lot."""

    def __init__(self, image, specs, source):
        self.out, self.unit, self.source = bytearray(image), unit_of(image), source
        self.known = dict(LIBRARY[self.unit])                 # {symbol: address}. Odd for a function: that tells a Cortex-M that it is Thumb
        self.there = {}                                       # {signature of a function, or of a table with addresses: where it is}
        self.counted_on = []                                  # [(address, bytes)] that were found, for check()
        sites = [site for spec in specs for site in spec.get("site", [])]
        size = lambda site: len(bytes.fromhex(site["old"]))
        self.changed = [(s["addr"] - BASE, size(s)) for s in sites if not isinstance(s["addr"], str)]                 # [(offset, how many bytes)]
        self.changed_names = {s["addr"]: size(s) for s in sites if isinstance(s["addr"], str)}    # in functions of ours. add() knows where they are

    def add(self, path):
        """Compiles a hook and puts what is new in it at the end. Returns {symbol: address} of this hook."""
        folds = self.unit in FOLDS
        pieces = take_apart(path, compile_hook(path, self.unit, self.source), self.known, folds)
        texts = [p for p in pieces if p.text and p.data[0] == PACKED]
        if texts:
            table = Target(len(pieces), 0)
            pieces.append(Piece(pack_texts(texts), 1))
            for p in pieces:
                p.needs = [(at, kind, table if what == PAIR_TABLE else what) for at, kind, what in p.needs]
        twins = self.fold(pieces) if folds else {}
        new = [n for n, p in enumerate(pieces) if p.address is None and n not in twins]
        self.place([pieces[n] for n in new], folds)
        for twin, first in twins.items():
            pieces[twin].address = pieces[first].address
        for n in new:
            self.fill_in(path, pieces, pieces[n])
            signature = self.signature(pieces, pieces[n], {})
            if folds and signature:
                self.there.setdefault(signature, pieces[n].address)
        names = {name: p.address + offset for p in pieces for name, offset in p.names}
        for name in names.keys() & self.known.keys():         # those behind this one would get the wrong one without a word
            die(f"{path}: another patch has a function {name}, too")
        self.known |= names
        self.changed += [(names[name] - 1 - BASE, size) for name, size in self.changed_names.items() if name in names]
        return names

    # -- leaving out what is there --

    def find(self, data, align):
        """Where these bytes are in the image, but not where a patch changes something. None if they are nowhere."""
        at = self.out.find(data)
        while at >= 0:
            if (BASE + at) % align == 0 and not any(start < at + len(data) and at < start + size for start, size in self.changed):
                return BASE + at
            at = self.out.find(data, at + 1)
        return None

    def signature(self, pieces, p, twins):
        """All that makes a piece what it is: its bytes, and what it needs. A piece without an address stands for itself by its number. None if a
        patch will change it, for then it is only the same as another one until that happens."""
        if any(name in self.changed_names for name, _ in p.names):
            return None
        needs = []
        for at, kind, what in p.needs:
            if isinstance(what, Target):
                n = twins.get(what.piece, what.piece)
                what = pieces[n].address + what.offset if pieces[n].address is not None else (n, what.offset)
            needs.append((at, kind, what))
        return p.code, p.align, bytes(p.data), tuple(needs)

    def fold(self, pieces):
        """Gives those pieces their address that are in the image already. Returns {number of a piece: that of an earlier one that is the same}."""
        for p in pieces:
            if not p.code and not p.needs:
                p.address = self.find(p.data, p.align)
                if p.address is not None:
                    self.counted_on.append((p.address, bytes(p.data)))
        twins, before = {}, None
        while before != (before := (len(twins), sum(p.address is None for p in pieces))):          # what is found can make the next ones the same
            first = {}
            for n, p in enumerate(pieces):
                signature = self.signature(pieces, p, twins) if p.address is None and n not in twins else None
                if not signature:
                    continue
                if signature in self.there:
                    p.address = self.there[signature]
                elif first.setdefault(signature, n) != n:
                    twins[n] = first[signature]
        return twins

    def check(self):
        """At the very end: is everything still there that was found instead of added?"""
        for address, data in self.counted_on:
            if self.out[address - BASE:address - BASE + len(data)] != data:
                die(f"a patch has changed {address:#x}, where another one counts on {data[:40]!r}")

    # -- adding the rest --

    def place(self, left, in_any_order):
        """Puts them at the end of the image. In any order: as they fit, so that hardly a byte is lost to their alignment."""
        self.out += b"\xff" * (-len(self.out) % ALIGN[self.unit])
        if in_any_order:
            left.sort(key=lambda p: -p.align)
        while left:
            end = BASE + len(self.out)
            fits = (n for n, p in enumerate(left) if end % p.align == 0)
            n = next(fits, None) if in_any_order else next((n for n in fits if n == 0), None)
            if n is None:
                self.out += b"\xff"
            else:
                left[n].address = end
                self.out += left.pop(n).data

    def fill_in(self, path, pieces, p):
        """Writes the addresses that this piece needs into the image."""
        for at, kind, what in p.needs:
            target = pieces[what.piece].address + what.offset if isinstance(what, Target) else what
            place = p.address + at
            at = place - BASE
            if kind == ABS32:
                struct.pack_into("<I", self.out, at, target & 0xFFFFFFFF)
            elif kind in (THM_CALL, THM_JUMP24):
                if self.out[at:at + 4] != branch(0, 0, kind == THM_CALL):          # the compiler leaves the usual -4 there
                    die(f"{path}: unexpected branch addend at {place:#x}")
                self.out[at:at + 4] = branch(place, target, kind == THM_CALL)
            elif kind in (THM_MOVW, THM_MOVT):
                hi, lo = struct.unpack_from("<HH", self.out, at)
                if hi & 0x40F or lo & 0x70FF:
                    die(f"{path}: unexpected movw/movt addend at {place:#x}")
                v = target >> (16 if kind == THM_MOVT else 0) & 0xFFFF
                struct.pack_into("<HH", self.out, at, hi | v >> 12 | (v >> 11 & 1) << 10, lo | (v >> 8 & 7) << 12 | v & 255)
            else:
                die(f"{path}: relocation type {kind} is not supported")


# ---- Patching ----

def spec_of(patch_dir):
    return tomllib.loads((Path(patch_dir) / "patch.toml").read_text())


def all_patches(unit):
    """The folders of a unit, in the order in which they are applied: a patch can use the functions of those before it."""
    return [ROOT / "patches" / name for name in tomllib.loads((ROOT / "patches/order.toml").read_text())[unit]]


def combine(image, patch_dirs, source="local"):
    """Applies patches to an image of Xiegu's. Returns the new image, and {symbol: address} of the code that was added.
    source: for the Version page, a commit, or "local" and some digits.

    A site in patch.toml has the bytes that it expects to find ("old"), so a patch for another version of the firmware cannot do any harm. What
    replaces them is one of these, filled up with instructions that do nothing:

        new = "..."     these bytes
        bl = "name"     a call of this function
        b = "name"      a jump to it
        word = "name"   its address, in a table

    If two patches want to change the same byte, that is a mistake, and refused."""
    dirs = [Path(d) for d in patch_dirs]
    specs = [spec_of(d) for d in dirs]
    linker, taken = Linker(image, specs, source), {}
    for folder, spec in zip(dirs, specs):
        names = linker.add(folder / spec["src"]) if "src" in spec else {}
        for site in spec.get("site", []):
            address, old, now = site["addr"], bytes.fromhex(site["old"]), image
            if isinstance(address, str):                      # a function of a patch before this one
                address, now = linker.known[address] & ~1, linker.out
            if "new" in site:
                new = bytes.fromhex(site["new"])
            elif "word" in site:
                new = struct.pack("<I", names[site["word"]])
            else:
                new = branch(address, names[site.get("bl") or site["b"]], "bl" in site)
            new += bytes.fromhex("00bf") * ((len(old) - len(new)) // 2)
            at = address - BASE
            if len(new) != len(old) or now[at:at + len(old)] != old:
                die(f"{spec['name']}: {address:#x} holds {now[at:at + len(old)].hex()}, expected {old.hex()}")
            for byte in range(at, at + len(old)):
                if taken.setdefault(byte, spec["name"]) != spec["name"]:
                    die(f"{spec['name']} and {taken[byte]} both change {BASE + byte:#x}")
            linker.out[at:at + len(new)] = new
    linker.check()
    out = bytes(linker.out) + bytes(-len(linker.out) % BLOCK)
    if BASE + len(out) > LIMIT[unit_of(out)]:
        die("patched image runs into reserved flash")
    return out, linker.known


def apply(image, patch_dirs, source="local"):
    return combine(image, patch_dirs, source)[0]


# ---- Names, versions and sizes ----

def number(version):
    """0x199 is 1.99, and 0x1100 is 1.100."""
    digits = 12 if version > 0xFFF else 8
    return f"{version >> digits:X}.{version & (1 << digits) - 1:X}"


def version_here():
    return number(int(re.search(r"#define VERSION (\w+)", (ROOT / "patches/version.h").read_text())[1], 0))


def file_name(stock, patch_dirs):
    """With all patches of a unit it is named after the version that it shows. Anything less is named after the stock file and its patches."""
    names = [Path(d).resolve().name for d in patch_dirs]
    unit = {p.parent.name: tomllib.loads(p.read_text())["unit"] for p in (ROOT / "patches").glob("*/patch.toml")}
    if set(names) != {name for name in unit if unit[name] == unit.get(names[0])}:
        return f"{stock.stem}_{'+'.join(names)}.xgf"
    return f"{stock.stem.split('_Fw_')[0]}_v{version_here()}.xgf"


def versions(unit):
    """[(version, size)] of a unit in build/, oldest first."""
    found = ((re.fullmatch(r"(\d+)\.(\d+)", f.stem.rpartition("_v")[2]), f) for f in (ROOT / "build").glob(FILES[unit] + "_v*.xgf"))
    return sorted(((int(m[1]), int(m[2])), f.stat().st_size) for m, f in found if m)


def room(unit, size):
    left, of = LIMIT[unit] - BASE - size, LIMIT[unit] - BASE
    return f"{left:,} ({100 * left / of:.0f} %)"


def sizes():
    """All releases as Markdown."""
    text = ["# Firmware sizes", "", "In bytes, made by `uv run g90fw.py sizes`. An image is filled up to a multiple of 16. Free is what is left of the",
            "flash that an image may use, from `0x08004000` on. After that come the settings and the CW messages in the head, and the",
            "voice messages in the main unit. Since V1.144 the head's patches are compiled for size (`-Oz`) instead of for speed (`-O2`)."]
    for unit, name in (("head", "Head unit"), ("main", "Main unit")):
        stock = before = next(STOCK.glob(FILES[unit] + "_Fw_V1.81.xgf")).stat().st_size
        text += ["", f"## {name}: {LIMIT[unit] - BASE:,} bytes, up to `{LIMIT[unit]:#010x}`", "",
                 "| Version | Size | Change | More than stock | Free |", "|---|---:|---:|---:|---:|",
                 f"| Stock V1.81 | {stock:,} | | | {room(unit, stock)} |"]
        for (major, minor), size in versions(unit):
            text.append(f"| V{major}.{minor} | {size:,} | {size - before:+,} | {size - stock:+,} | {room(unit, size)} |")
            before = size
    return "\n".join(text)


# ---- Releases ----
# A release has nothing of Xiegu's firmware in it. Each block of 16 bytes is encrypted for itself, so one that we have not changed is the same in
# Xiegu's file and in ours. A release is a JSON file with the others, and whoever has stock V1.81 can put the two together, without the key. The
# page that flashes does the same (web/js/refit.js), so a change of the format has to be made there, too. How one is made: docs/releasing.md
#
# So that everybody can find out what is in their radio, a release has the hash of its commit in it, and check() builds that commit again. That only
# works if the same sources always make the same bytes: do not let the date, a path or the order of a dictionary into an image.

def changes(old, new):
    """[[where, bytes in base64]]: the runs of blocks in which new is another file than old, and what comes after its end."""
    runs = []
    for at in range(0, len(new), BLOCK):
        if new[at:at + BLOCK] != old[at:at + BLOCK]:
            if runs and runs[-1][0] + len(runs[-1][1]) == at:
                runs[-1][1] += new[at:at + BLOCK]
            else:
                runs.append([at, bytearray(new[at:at + BLOCK])])
    return [[at, base64.b64encode(data).decode()] for at, data in runs]


def about_file(name, data):
    return {"name": name, "size": len(data), "sha256": hashlib.sha256(data).hexdigest()}


def pack(files, version, source):
    """A release as text. files: {unit: (name, xgf)}."""
    units = {}
    for unit, (name, new) in files.items():
        stock = stock_for(all_patches(unit))[0]
        old = stock.read_bytes()
        units[unit] = {"stock": about_file(stock.name, old), "refit": about_file(name, new), "changes": changes(old, new)}
    return json.dumps({"format": 1, "name": "G90 Refit", "version": version, "stock": "1.81", "source": source, "units": units}, indent=1) + "\n"


def put_together(release, old):
    """(unit, name, the file to flash) out of a release and one of the stock files that it is for."""
    for unit, about in release["units"].items():
        if hashlib.sha256(old).hexdigest() == about["stock"]["sha256"]:
            new = bytearray(old).ljust(about["refit"]["size"], b"\0")
            for at, data in about["changes"]:
                data = base64.b64decode(data)
                new[at:at + len(data)] = data
            if hashlib.sha256(new).hexdigest() != about["refit"]["sha256"]:
                die("the result is not what it should be; is the release damaged?")
            return unit, about["refit"]["name"], bytes(new)
    die("this is not stock V1.81. The release needs " + " or ".join(about["stock"]["name"] for about in release["units"].values()))


def git(*args, **kw):
    run = subprocess.run(["git", "-C", str(ROOT), *args], capture_output=True, **kw)
    if run.returncode:
        die(f"git {' '.join(args)}: {run.stderr.decode(errors='replace').strip()}")
    return run.stdout


def build_commit(commit, unit):
    """(name, file) of a unit, from the files of this commit and with its own copy of this tool, whatever the folder here looks like."""
    with tempfile.TemporaryDirectory() as tmp:
        tree, out = Path(tmp) / "tree", Path(tmp) / "out"
        with tarfile.open(fileobj=io.BytesIO(git("archive", commit, "patches", "g90fw.py"))) as files:
            files.extractall(tree, filter="data")
        (tree / "firmware").symlink_to(ROOT / "firmware")
        key = os.environ.get("G90_KEY") or (ROOT / ".g90key").read_text()
        run = subprocess.run([sys.executable, "g90fw.py", "build", unit, "--commit", commit, "--into", str(out)], cwd=tree,
                             env=os.environ | {"G90_KEY": key}, capture_output=True, text=True)
        if run.returncode:
            die(f"commit {commit} does not build:\n{run.stderr or run.stdout}")
        made, = out.iterdir()
        return made.name, made.read_bytes()


# The Version page shows it, and menu-head and version-main have it: a commit, or "local" and six digits
SOURCE = re.compile(rb"([0-9a-f]{7,12}|local [0-9a-f]{6}|local), from V1\.81\0")


def source_of(image):
    """What the Version page of this image says: a commit, "local" and some digits, or None for stock and for ours up to V1.131."""
    found = SOURCE.search(image)
    return found[1].decode() if found else None


def release():
    changed = git("status", "--porcelain", "--", "patches", "g90fw.py").decode().strip()
    if changed:
        die(f"a release is built from a commit, and these are not in one yet:\n{changed}")
    commit = git("rev-parse", "--short=7", "HEAD").decode().strip()
    folder = ROOT / "build" / f"release-v{version_here()}-{commit}"
    if folder.exists():
        die(f"{folder} already exists")
    made = [build_commit(commit, unit) for unit in ("main", "head")]
    if made != [build_commit(commit, unit) for unit in ("main", "head")]:
        die("two builds of the same commit are different")
    stock = [stock_for(all_patches(unit))[0] for unit in ("main", "head")]
    clang = subprocess.run(["clang", "--version"], capture_output=True, text=True).stdout.splitlines()[0]
    refit = f"G90_Refit_v{version_here()}.json"
    text = pack(dict(zip(("main", "head"), made)), version_here(), commit).encode()
    sums = "".join(f"{hashlib.sha256(data).hexdigest()}  {name}\n" for name, data in [(refit, text), *((f"xgf/{name}", data) for name, data in made)])
    about = [f"G90 Refit {version_here()}, commit {git('rev-parse', 'HEAD').decode().strip()}", f"Compiler: {clang}", "Stock files:",
             *(f"  {f.name}, sha256 {hashlib.sha256(f.read_bytes()).hexdigest()}" for f in stock),
             "Check it with: uv run g90fw.py check FILE.xgf", ""]
    (folder / "xgf").mkdir(parents=True)
    write_new(folder / refit, text)
    for name, data in made:                                   # these are for our own radio: most of what is in them is Xiegu's
        write_new(folder / "xgf" / name, data)
    (folder / "SHA256SUMS").write_text(sums), (folder / "RELEASE.txt").write_text("\n".join(about))
    print(f"commit {commit}: {git('log', '-1', '--format=%s', commit).decode().strip()}")


def check(path):
    """True if building the commit again gives the same file."""
    xgf = path.read_bytes()
    image = decrypt(xgf)
    source = source_of(image)
    if not source or source.startswith("local"):
        print(f"{path.name}: no release. Its source is {source or 'not known'}")
        return False
    same = build_commit(source, unit_of(image))[1] == xgf
    hint = "" if same else " (or by another compiler? See RELEASE.txt)"
    print(f"{path.name}: {'the same as' if same else 'NOT what comes out of'} commit {source}{hint}")
    return same


# ---- The command line ----

def info(a):
    for path in a.files:
        xgf = path.read_bytes()
        image = decrypt(xgf)
        print(f"{path.name}\n  {unit_of(image)} unit, {len(xgf)} bytes, ends at {BASE + len(image):#x}, source {source_of(image) or 'not in it'}, "
              f"round trip {'ok' if encrypt(image) == xgf else 'FAILED'}\n  sha256 {hashlib.sha256(xgf).hexdigest()}")


def convert(a):
    """decrypt and encrypt. unit_of() refuses what is no image, so a wrong key does not leave a file of nonsense."""
    data = a.src.read_bytes()
    image = decrypt(data) if a.command == "decrypt" else data
    unit_of(image)
    write_new(a.dst, image if a.command == "decrypt" else encrypt(image))


def build(a):
    dirs = all_patches(str(a.patches[0])) if [str(p) for p in a.patches] in (["main"], ["head"]) else a.patches
    source = a.commit or f"local {a.id or secrets.token_hex(3)}"
    stock, image = stock_for(dirs)
    unit, out = unit_of(image), apply(image, dirs, source)
    path = a.out or (a.into or ROOT / "build") / file_name(stock, dirs)
    path.parent.mkdir(exist_ok=True)
    changed = sum(x != y for x, y in zip(image, out))
    print(f"base {stock.name}: {changed} bytes changed in place, {len(out) - len(image)} appended")
    print("patches " + " ".join(p.resolve().name for p in dirs))
    print(f"source {source}")
    before = [size for _, size in versions(unit)]             # without this one, which does not exist yet
    write_new(path, encrypt(out))
    print(f"  {len(out) - before[-1]:+,} bytes from the last version, " if before else "  ", end="")
    print(f"{len(out) - len(image):+,} from stock, {room(unit, len(out))} free")


def pack_files(a):
    files = {unit: (path.name, path.read_bytes()) for unit, path in (("main", a.main), ("head", a.head))}
    for unit, (name, data) in files.items():
        if unit_of(decrypt(data)) != unit:
            die(f"{name} is not for the {unit} unit")
    sources = {source_of(decrypt(data)) for _, data in files.values()}
    write_new(a.out, pack(files, version_here(), "/".join(sorted(map(str, sources)))).encode())


def apply_release(a):
    about = json.loads(a.release.read_text())
    for unit, name, data in [put_together(about, path.read_bytes()) for path in a.stock]:          # all of them, before the first is written
        write_new(a.into / name, data)
        print(f"  for the {unit} unit")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)

    def command(name, run, *files, **last):
        """One that takes these files. last: options of argparse for the last of them."""
        p = commands.add_parser(name)
        p.set_defaults(run=run)
        for file in files:
            p.add_argument(file, type=Path, **(last if file == files[-1] else {}))
        return p

    command("info", info, "files", nargs="+")
    command("decrypt", convert, "src", "dst")
    command("encrypt", convert, "src", "dst")
    command("sizes", lambda a: print(sizes()))
    command("release", lambda a: release())
    command("check", lambda a: sys.exit(not all([check(f) for f in a.files])), "files", nargs="+")
    command("pack", pack_files, "main", "head", "out")
    p = command("apply", apply_release, "release", "stock", nargs="+")
    p.add_argument("--into", type=Path, default=Path("."), help="the folder for the new files")
    p = command("build", build, "patches", nargs="+")
    p.add_argument("-o", "--out", type=Path)
    p.add_argument("--id", type=lambda s: s if re.fullmatch("[0-9a-f]{6}", s) else p.error("--id has six hex digits"))
    p.add_argument("--commit", help=argparse.SUPPRESS)        # only build_commit() uses these two: it knows that the commit is true
    p.add_argument("--into", type=Path, help=argparse.SUPPRESS)
    a = parser.parse_args()
    a.run(a)


if __name__ == "__main__":
    main()
