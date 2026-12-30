"""docs/memory.toml against the sources: who has which part of the memory. The maps in docs/ are made from it."""
import re
import struct
import subprocess
import sys
import tomllib
from collections import defaultdict

import pytest
from emu import ROOT, build
from test_keyer import HEAD, MAIN
import g90fw

sys.path.insert(0, str(ROOT / "docs"))
import maps

PATCHES, UNITS = ROOT / "patches", ("head", "main")
ALL = [(unit, name) for unit in UNITS for name in maps.memory()[unit]]
CODE = [(unit, folder) for unit in UNITS for folder in g90fw.all_patches(unit) if (folder / "hook.c").exists()]
IN_RAM = re.compile(r"\b0x(?:200[0-3][0-9a-fA-F]{4}|1000[0-9a-fA-F]{4})\b")
STRUCTURE = re.compile(r"\(\(?(?:const )?(?:volatile )?struct (\w+) \*(?:const )?\)(0x[12]0[0-3][0-9a-fA-F]{5})")


def regions(unit, memory="ram"):
    found = maps.regions(unit, memory)
    return found + maps.regions("main", "ccm") if (unit, memory) == ("main", "ram") else found


def region_of(unit, address):
    """In a header for both units an address can be the main unit's. The head has no memory there."""
    return next(r for u in (unit, "main") for r in regions(u) if r.start <= address < r.end)


def sources(folder):
    """{path: text without comments} of a patch, with every header that it includes."""
    todo, found = [folder / "hook.c"], {}
    while todo:
        path = todo.pop()
        if path not in found:
            text = path.read_text()
            found[path] = re.sub(r"/\*.*?\*/|//[^\n]*", "", text, flags=re.S)
            todo += [(path.parent / name).resolve() for name in re.findall(r'#include "([^"]+)"', text)]
    return found


@pytest.mark.parametrize("unit,memory", ALL)
def test_the_regions_follow_each_other(unit, memory):
    """And end where the chip does. The names of the owners are those of patches of this unit."""
    found, patches = maps.regions(unit, memory), {p.name for p in g90fw.all_patches(unit)}
    ends = {("head", "flash"): 0x08040000, ("head", "ram"): 0x2000C000, ("main", "flash"): 0x08100000, ("main", "ram"): 0x20030000, ("main", "ccm"): 0x10010000}
    assert all(r.start < r.end for r in found) and all(a.end == b.start for a, b in zip(found, found[1:])) and found[-1].end == ends[unit, memory]
    for r in found:
        assert set(r.owners) <= patches or (len(r.owners) == 1 and r.owners[0] in ("Xiegu", "Refit", "bootloader", "stack", "free")), r
        assert r.what or r.owners == ["free"], r


@pytest.mark.parametrize("unit", UNITS)
def test_the_image_is_where_the_map_has_it(unit):
    found = maps.regions(unit, "flash")
    stock, ours, room = (next(r for r in found if r.owners == [owner]) for owner in ("Xiegu", "Refit", "free"))
    assert (stock.start, stock.end) == (g90fw.BASE, g90fw.BASE + len(build(unit)[0]))
    assert 0 <= ours.end - g90fw.BASE - len(build(*{"head": HEAD, "main": MAIN}[unit])[0]) <= 16 and room.end == g90fw.LIMIT[unit]        # that one says less on the Version page
    assert struct.unpack_from("<I", build(unit)[0])[0] == regions(unit)[-1 if unit == "head" else -2].end                   # where the stack begins


@pytest.mark.parametrize("unit,folder", CODE, ids=lambda x: getattr(x, "name", x))
def test_no_address_is_in_memory_that_nobody_has(unit, folder):
    """A new patch has to say in the table what it takes."""
    ends = {r.start for r in regions(unit)} | {regions(unit)[-1].end, 0x20030000, 0x2000C000}
    for path, text in sources(folder).items():
        for found in IN_RAM.findall(text):
            address = int(found, 16)
            if address not in ends:                              # those are in a _Static_assert: up to here
                assert region_of(unit, address).owners != ["free"], (path.name, found)


@pytest.mark.parametrize("unit,folder", CODE, ids=lambda x: getattr(x, "name", x))
def test_every_structure_fits_into_its_region(unit, folder):
    """And what a patch does not share in a header is in a region of its own, or in Xiegu's."""
    found = sorted({(name, int(at, 16), path.parent == folder) for path, text in sources(folder).items() for name, at in STRUCTURE.findall(text)})
    code = f'#include "{folder}/hook.c"\n'
    for name, address, own in found:
        r = region_of(unit, address)
        assert r.owners == ["Xiegu"] or (folder.name in r.owners if own else r.owners != ["free"]), (name, hex(address), r.owners)
        code += f'_Static_assert({address} + sizeof(struct {name}) <= {r.end}, "struct {name} at {address:#x} ends behind its region");\n'
    run = subprocess.run(["clang", *g90fw.CC[unit], *g90fw.CFLAGS, '-DBUILT_FROM="x"', "-fsyntax-only", "-x", "c", "-"], input=code, text=True, capture_output=True)
    assert not run.returncode, run.stderr


def test_the_tables_are_up_to_date():
    """docs/memory.md and docs/patches.md are made by docs/maps.py. Only the sizes may be those of an earlier version."""
    numbers = re.compile(r"[\d,]*\d[\d,]*(?= bytes| \|)|0x08[0-9a-f]{6}|V[\d.]+")
    for name, text in maps.documents().items():
        assert numbers.sub("#", (ROOT / "docs" / name).read_text()) == numbers.sub("#", text), f"run docs/maps.py: {name}"
