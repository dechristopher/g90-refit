"""What g90fw.py makes of patches: small ones, made up for this, next to stock's real image."""
import random
import re
import struct
from collections import Counter

import pytest
from emu import ROOT, build
import g90fw

BASE = g90fw.BASE
DELAY_MS, WORDS = 0x0800A464, 0x08020204                         # a function of stock's, and a table with the keys


def stock(unit="head"):
    return build(unit)[0]


@pytest.fixture
def patch(tmp_path):
    """Makes a patch out of C code and sites. Returns its folder."""
    base = {unit: g90fw.spec_of(g90fw.all_patches(unit)[0])["base"] for unit in ("head", "main")}

    def make(code, *sites, unit="head", name=None):
        folder = tmp_path / (name or f"patch-{len(list(tmp_path.iterdir()))}")
        folder.mkdir()
        (folder / "hook.c").write_text(f'#include "{ROOT}/patches/direct.h"\n#define TEXT(text) "\\x01" text\n{code}\n')
        lines = [f'name = "{folder.name}"', f'unit = "{unit}"', f'base = "{base[unit]}"', 'src = "hook.c"']
        for site in sites:
            lines += ["[[site]]", *(f'{key} = {value if isinstance(value, int) else chr(34) + value + chr(34)}' for key, value in site.items())]
        (folder / "patch.toml").write_text("\n".join(lines))
        return folder

    return make


def at(image, address, size):
    return image[(address & ~1) - BASE:(address & ~1) - BASE + size]


def site(address, new=None, size=4, **what):
    return {"addr": address, "old": at(stock(), address, size).hex(), **({"new": new} if new else what)}


def string(image, address):
    data = image[address - BASE:]
    return data[:data.index(b"\0")]


def calls(image, address, size):
    """Where the bl and b.w in this code go."""
    out = []
    for i in range(0, size - 2, 2):
        hi, lo = struct.unpack_from("<HH", image, (address & ~1) - BASE + i)
        if hi >> 11 == 0x1E and lo >> 14 in (2, 3) and lo & 0x1000:
            s, j1, j2 = hi >> 10 & 1, lo >> 13 & 1, lo >> 11 & 1
            off = (hi & 0x3FF) << 12 | (lo & 0x7FF) << 1 | (1 ^ j2 ^ s) << 22 | (1 ^ j1 ^ s) << 23
            out.append((address & ~1) + i + 4 + off - (s << 24))
    return out


# ---- what is there already ----

HELPER = "__attribute__((noinline)) static int helper(int n) { return n * 37 %% %d; }\nint %s(int n) { return helper(n) + %d; }"


def test_the_same_function_in_two_patches_is_there_once(patch):
    one, two, other = (patch(HELPER % (rest, name, plus)) for rest, name, plus in ((101, "one", 5), (101, "two", 6), (103, "other", 7)))
    image, known = g90fw.combine(stock(), [one, two, other])
    helpers = [calls(image, known[name], 16)[0] for name in ("one", "two", "other")]
    assert helpers[0] == helpers[1] != helpers[2]                # the third one is not the same
    assert at(image, helpers[0], 4) == at(image, helpers[2], 4)  # though it begins like it


def test_equal_bytes_that_call_something_else_are_another_function(patch):
    code = "__attribute__((noinline)) static void first(void) { delay(%d); delay(3); }\nvoid %s(void) { first(); first(); }"
    delay = "void delay(int) AT(0x0800a465);\n", "void delay(int) AT(0x0800a469);\n"
    image, known = g90fw.combine(stock(), [patch(delay[i] + code % (5, name)) for i, name in ((0, "a"), (1, "b"), (0, "c"))])
    first = {name: calls(image, known[name], 12)[0] for name in "abc"}
    assert first["a"] == first["c"] != first["b"]
    assert calls(image, first["a"], 20)[:2] == [0x0800A464] * 2 and calls(image, first["b"], 20)[:2] == [0x0800A468] * 2


def test_a_function_that_a_later_patch_changes_is_never_shared(patch):
    """Else a patch would change it for others, too."""
    code = '__attribute__((naked)) int %s(void) { __asm__("movs r0, #7\\n nop\\n nop\\n bx lr"); }'
    image, known = g90fw.combine(stock(), [
        patch(code % "changed"), patch(code % "as_it_was"), patch(code % "another"),
        patch("int instead(void) { return 8; }", {"addr": "changed", "old": "072000bf", "b": "instead"})])
    assert known["changed"] != known["as_it_was"] == known["another"]
    assert calls(image, known["changed"], 4) == [known["instead"] & ~1] and at(image, known["as_it_was"], 2).hex() == "0720"


SAYS = 'const char *%s(void) { return "%s"; }'


def text_of(image, address):
    """What a function like that returns: an address right behind its two instructions."""
    literal = (address & ~1) + 4
    return struct.unpack("<I", at(image, literal, 4))[0]


def test_a_string_that_stock_has_is_not_added(patch):
    image, known = g90fw.combine(stock(), [patch(SAYS % ("have", "Attenuator")), patch(SAYS % ("lack", "Nobody has this")),
                                           patch(SAYS % ("too", "has this"))])
    where = {name: text_of(image, known[name]) for name in known if name in ("have", "lack", "too")}
    assert {name: string(image, a) for name, a in where.items()} == {"have": b"Attenuator", "lack": b"Nobody has this", "too": b"has this"}
    end = BASE + len(stock())
    assert (where["have"] < end) == (b"Attenuator\0" in stock()) and where["lack"] >= end
    assert where["too"] == where["lack"] + 7                     # the end of another one will do


def test_what_a_patch_changes_is_not_counted_on(patch):
    """The string is there, but only until the second patch comes."""
    word = b"Attenuator\0"
    if word not in stock():
        word = re.search(rb"[A-Za-z]{8,12}\0", stock())[0]
    where = [m.start() for m in re.finditer(re.escape(word), stock())]
    says = patch(SAYS % ("says", word[:-1].decode()))
    changes = [site(BASE + n, "58" * 4) for n in where]
    image, known = g90fw.combine(stock(), [says, patch("int unused(void) { return 1; }", *changes)])
    assert string(image, text_of(image, known["says"])) == word[:-1]
    assert all(at(image, BASE + n, 4) == b"XXXX" for n in where)


def test_a_table_with_addresses_is_shared_only_if_they_are_the_same(patch):
    code = 'static const char *const names[] = {"Nobody 1", "Nobody %d"};\nconst char *const *%s(void) { return names; }'
    image, known = g90fw.combine(stock(), [patch(code % (n, name)) for n, name in ((2, "a"), (2, "b"), (3, "c"))])
    a, b, c = (text_of(image, known[name]) for name in "abc")
    assert a == b != c and [string(image, x) for x in struct.unpack("<2I", at(image, c, 8))] == [b"Nobody 1", b"Nobody 3"]


def test_the_last_check_notices_what_has_changed(patch):
    linker = g90fw.Linker(stock(), [], "local")
    known = linker.add(patch(SAYS % ("says", "Attenuator")) / "hook.c")
    linker.check()
    where = text_of(bytes(linker.out), known["says"]) - BASE
    linker.counted_on.append((where + BASE, b"Attenuator\0"))
    linker.out[where] ^= 1
    with pytest.raises(SystemExit, match="counts on"):
        linker.check()


def test_in_the_main_unit_nothing_is_shared_or_moved(patch):
    """There it is about time, not room: each patch is as the compiler has made it, one after the other."""
    folders = [patch(HELPER % (101, name, 5), unit="main") for name in ("one", "two")]
    image, known = g90fw.combine(stock("main"), folders)
    helpers = [calls(image, known[name], 16)[0] for name in ("one", "two")]
    one, two = (sorted((helper, known[name] & ~1)) for helper, name in zip(helpers, ("one", "two")))
    assert one[1] < two[0] and two[0] % 16 == 0 and at(image, one[0], one[1] - one[0]) == at(image, two[0], two[1] - two[0])


# ---- calls ----

def test_stocks_functions_are_called_directly(patch):
    image, known = g90fw.combine(stock(), [patch(
        "void delay_ms(int) AT(0x0800a465);\nvoid (*const table[])(int) = {delay_ms};\nvoid waits(void) { delay_ms(3); delay_ms(4); }")])
    assert calls(image, known["waits"], 20)[:2] == [DELAY_MS] * 2 and struct.pack("<I", DELAY_MS | 1) not in at(image, known["waits"], 20)
    assert struct.unpack("<I", at(image, known["table"], 4)) == (DELAY_MS | 1,)


@pytest.mark.parametrize("code,why", [
    ("int far(void);\nint near(void) { return far(); }", "undefined symbol far"),
    ("int before(void) { return 2; }", "has a function before"),
    ("static int n;\nint counts(void) { return n++; }", "writable data"),
])
def test_what_cannot_work_is_refused(patch, code, why):
    first = patch("int before(void) { return 1; }")
    with pytest.raises(SystemExit, match=why):
        g90fw.combine(stock(), [first, patch(code)])


@pytest.mark.parametrize("sites,why", [
    ([{"addr": DELAY_MS, "old": "00000000", "b": "f"}], "holds"),
    ([site(WORDS, "01020304"), site(WORDS + 2, "0304")], None),
    ([site(WORDS, "010203040506")], "holds"),
])
def test_a_site_has_to_fit(patch, sites, why):
    """The bytes that are expected, as many new ones, and no other patch at the same place."""
    folder = patch("int f(void) { return 1; }", *sites[:1])
    if why:
        with pytest.raises(SystemExit, match=why):
            g90fw.combine(stock(), [folder])
    else:
        with pytest.raises(SystemExit, match="both change"):
            g90fw.combine(stock(), [folder, patch("int g(void) { return 1; }", *sites[1:])])


# ---- packed texts ----

def unpacked(line, pairs):
    if line < 0x80:
        return bytes([line])
    a, b = pairs[2 * (line - 0x80):2 * (line - 0x80) + 2]
    return unpacked(a, pairs) + unpacked(b, pairs)


def depth(letter, pairs):
    return 0 if letter < 0x80 else 1 + max(depth(c, pairs) for c in pairs[2 * (letter - 0x80):2 * (letter - 0x80) + 2])


def texts_of_the_menu():
    source = (ROOT / "patches/menu-head/topics.h").read_text()
    found = re.findall(r'TEXT\(((?:"(?:[^"\\]|\\.)*"\s*)+)\)', source)
    return ["".join(re.findall(r'"((?:[^"\\]|\\.)*)"', t)).replace("\\n", "\n").encode() for t in found]


def random_texts(seed):
    rng = random.Random(seed)
    letters = ["ab", "abc |\n", "aaaaaab", "the quick brown fox|"][seed % 4]
    return ["".join(rng.choices(letters, k=rng.randrange(60))).encode() for _ in range(rng.randrange(1, 80))]


@pytest.mark.parametrize("texts", [texts_of_the_menu(), *map(random_texts, range(12)), [b""], [b"a" * 5000]])
def test_a_packed_text_can_be_read_again(texts):
    pieces = [g90fw.Piece(bytearray([g90fw.PACKED]) + text + b"\0", 1, text=True) for text in texts]
    pairs = g90fw.pack_texts(pieces)
    assert all(p.data[-1] == 0 and 0 not in p.data[:-1] for p in pieces) and len(pairs) <= 2 * g90fw.PAIRS and 0 not in pairs
    assert [b"".join(unpacked(c, pairs) for c in p.data[:-1]) for p in pieces] == texts
    assert [p.data.count(b"|") for p in pieces] == [t.count(b"|") for t in texts]          # so parts can be counted without unpacking
    assert all(depth(0x80 + n, pairs) <= g90fw.DEEPEST - 1 for n in range(len(pairs) // 2))
    size = sum(len(p.data) for p in pieces) + len(pairs)
    assert size <= sum(len(t) + 1 for t in texts)


def test_packing_is_worth_it_and_the_menu_has_room_to_unpack():
    texts = texts_of_the_menu()
    pieces = [g90fw.Piece(bytearray([1]) + text + b"\0", 1, text=True) for text in texts]
    pairs = g90fw.pack_texts(pieces)
    assert len(texts) > 80 and sum(len(p.data) for p in pieces) + len(pairs) < 0.65 * sum(map(len, texts))
    source = (ROOT / "patches/menu-head/hook.c").read_text()
    assert int(re.search(r"DEEPEST = (\d+)", source)[1]) == g90fw.DEEPEST


def test_only_ascii_can_be_packed():
    with pytest.raises(SystemExit, match="ASCII"):
        g90fw.pack_texts([g90fw.Piece(bytearray(b"\x01caf\xc3\xa9\0"), 1, text=True)])


# ---- all of it ----

@pytest.mark.parametrize("unit", ["head", "main"])
def test_the_real_thing(unit):
    """Built twice it is the same, no name is there twice, and less than 700 bytes of Xiegu's part are others: README.md says so."""
    dirs = g90fw.all_patches(unit)
    one, two = (g90fw.combine(stock(unit), dirs, "local 000001") for _ in range(2))
    assert one == two and len(one[0]) % 16 == 0
    assert g90fw.source_of(one[0]) == "local 000001"
    assert sum(a != b for a, b in zip(stock(unit), one[0])) < {"head": 420, "main": 270}[unit]
    assert Counter(p.name for p in dirs).most_common(1)[0][1] == 1
