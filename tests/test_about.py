"""What shows that this is not the stock firmware: the words on the start-up screen, and the Version line of the system menu."""
import base64
import hashlib
import json
import re
import shutil
import struct
import subprocess
import sys
from pathlib import Path

import numpy as np
import pytest
from emu import ROOT, SETTINGS, UC_ARM_REG_R4, Head, Machine
from screen import text
from test_keyer import HEAD, MAIN
import g90fw

STOCK, GOLD, GRAY, WHITE = 2, 0xF6BA41, 0x949194, 0xFFFFFF                 # the nearest to #f6bc45 and #909090 that the screen has
LARGE, SMALL = (0x080210AC, 8, 14), (0x08022E34, 6, 8)
STOCK_FILES = {"main": g90fw.STOCK / "G90_MainUnit_Fw_V1.81.xgf", "head": g90fw.STOCK / "G90_DispUnit_Fw_V1.81.xgf"}
VERSION = int(re.search(r"#define VERSION (\w+)", (ROOT / "patches/version.h").read_text())[1], 0)


def started(names, callsign="", power_on=0, then=None):
    """The screen, 0xRRGGBB, when the stock start-up routine has drawn it, or when it has gone on with another part of it."""
    h = Head(*names)
    h.call(0x08017280), h.call(0x0801720C)                       # the graphics library starts afresh, as after power-on
    h.returns(0, 0x0801315C, 0x08006F68, 0x080072D0, 0x080101A8, 0x08010D40, 0x08013130, 0x08013114, 0x0800DF84)        # hardware, settings
    h.write(SETTINGS + 0x5C, bytes([power_on << 6]))
    if callsign:
        h.write(0x2000587C, struct.pack("<2I", 0xAA, len(callsign)) + callsign.encode() + b"\0")
    h.run_code(0x0800A494, 0x0800A5E0, h.stack)
    if then:
        h.call(0x0801720C), h.run_code(*then, h.stack)
    return h.rgb().astype(int) @ [0x10000, 0x100, 1]


def logo():
    """What logo.h has to say, read without the firmware: 0 to 3 for each pixel."""
    code = [int(n) for n in re.search(r"logo\[\] = \{(.*?)\}", (ROOT / "patches/boot-head/logo.h").read_text(), re.S)[1].split(",")]
    rows, row = [], []
    for c in code:
        row = [*rows[-1][:83]] if not c else row + [c >> 6] * (c & 63)
        assert len(row) <= 110
        if len(row) == 110:
            rows, row = rows + [row], []
    assert not row
    return np.array(rows)


def test_the_shapes_of_the_logo():
    """It is made by docs/logo.py, which the tests cannot run. So here is what one can see: round ends that are alike, and straight strokes."""
    g, nine, zero, refit = (logo()[:, a:b] for a, b in ((0, 25), (29, 54), (58, 83), (89, 110)))
    assert logo().shape == (50, 110) and not logo()[:, [*range(25, 29), *range(54, 58), *range(83, 89)]].any()
    assert (zero == zero[::-1]).all() and (zero == zero[:, ::-1]).all()
    assert (g[:10, :18] == zero[:10, :18]).all() and (g[40:] == zero[40:]).all() and (nine[:10] == zero[:10]).all() and (nine[40:] == zero[40:]).all()
    assert (zero[14:36, :7] == 3).all() and (zero[16:34, 11:14] == 3).all() and not zero[14:36, 7:11].any()
    along = refit[::-1].T                                        # as one reads it: 50 wide, 21 high
    for x0, x1 in (0, 3), (13, 16), (24, 27), (35, 38), (44, 47):               # the upright strokes of R, E, F, I and T
        assert (along[:, x0:x1] == 3).all()
    assert (along[:3, 13:21] == 3).all() and (along[18:, 13:21] == 3).all() and (along[:3, 24:32] == 3).all() and (along[:3, 41:50] == 3).all()


def centred(text, font):
    """These words on an empty screen, one pixel left of the middle if they cannot be in it, as stock does it."""
    h, (address, width, height) = Head("head"), font
    h.lcd[:] = 0
    h.call(0x080153C4, address), h.call(0x080153E0, WHITE)
    for i, c in enumerate(text):
        h.call(0x08016F54, ord(c), (159 - width * len(text)) // 2 + width * i, 0)
    return h.lcd[:height] != 0


@pytest.mark.parametrize("callsign", ["", "N0CALL", "W1AW/P", "N0CALL/QRP"])
def test_the_words_below_the_logo(callsign):
    """Neither Xiegu's logo nor XIEGU. G90 is golden, REFIT and the line in the zero are white. Then the callsign, if there is one, and the version."""
    ours, stock, bitmap = started(HEAD, callsign, STOCK), started(["head"], callsign), logo()
    top, detail = (19, 101) if callsign else (28, 93)
    want = np.zeros((128, 160), int)
    white = np.zeros(bitmap.shape, bool)
    white[:, 89:], white[16:34, 69:72] = True, True
    for level in 1, 2, 3:
        for where, colour in (white, WHITE), (~white, GOLD):
            bright = [(colour >> s & 255) * level / 3 for s in (16, 8, 0)]
            seen = ours[top:top + 50, 25:135][(bitmap == level) & where]
            assert len(set(seen)) == (level == 3 or where is not white or len(seen) > 0)
            for s, b in zip((16, 8, 0), bright):
                assert (abs((seen >> s & 255) - b) <= 9).all()   # as near as 5 bits come
            want[top:top + 50, 25:135][(bitmap == level) & where] = seen[0] if len(seen) else 0
    if callsign:
        want[81:95] = np.where(centred(callsign, LARGE), GOLD, 0)
    want[detail:detail + 8] = np.where(centred("v" + g90fw.number(VERSION), SMALL), GRAY, 0)
    assert (ours == want).all() and (want == GOLD).sum() > 1800 and (want == WHITE).sum() > 400 and (want == GRAY).sum() > 40
    assert all(abs((GOLD >> s & 255) - (0xF6BC45 >> s & 255)) <= 4 for s in (0, 8, 16))
    lit = np.flatnonzero(ours.any(1))
    assert abs(lit[0] - (127 - lit[-1])) <= 1                    # in the middle
    assert (stock[:38] == WHITE).sum() > 200 and not ours[:19].any()              # "WorkParam=96 Bytes" and "BandGroup=0 Bytes" are gone


def test_the_question_of_the_reset_looks_as_in_stock():
    """It is written with the font and the colour that the start-up screen leaves."""
    ours, stock = (started(names, "", STOCK, (0x0800A6A8, 0x0800A6C6)) for names in (HEAD, ["head"]))
    assert (ours == stock).all() and (stock == WHITE).sum() > 200


class Link:
    """Both units, as far as the Version page needs them: the main unit's start-up, its frame, and its answers to the head."""

    def __init__(self, head, main):
        self.h, self.m = Head(*head), Machine(*main)
        m = self.m
        m.stub(0x08012504, 0x08012504, lambda *_: 0)
        m.u.reg_write(UC_ARM_REG_R4, 0x08017C58)
        m.run_code(0x0800B470, 0x0800B492, m.stack)                # start-up: the text and the number for the serial port
        self.h.on_delay = self.exchange
        self.h.write(0x2000813C, b"\0" * 4)

    def exchange(self, _):
        self.m.write(0x2000D968, self.h.read(SETTINGS, 0x60))
        self.m.call(0x0800E65C), self.m.call(0x0800B3A4)
        self.h.write(0x20005678, self.m.read(0x2000D7F0, 0x10)), self.h.write(0x20000334, b"\1")

    def page(self):
        self.exchange(0)
        return self.h.system_menu("Version", 0x101, "look", 0x24, 0x21)[0]


AMBER, MENU_GRAY, DARK = 0x45DE, 0x9492, 0x528A                  # AMBER is GOLD, in the bits of the screen
DIGITS, RIGHT_X, HEAD_ROW, MAIN_ROW, BUILT_ROW = (0x080219DC, 8, 25), 52, 20, 59, 23


def about(picture):
    """{"head": (version, whose it is, what it was built from, the colour of that), "main": ...}, and "region". All else has to be as it always is."""
    assert text(picture, 3, 0, 7)[:2] == ("Version", {0xFFFF}) and not picture[14:16].any() and (picture[16] == picture[16, 0]).all()
    where = text(picture, 61, 6, 16, SMALL)[0] if picture[6:14, 157 - 60:157].any() else ""
    seen = {"region": where.split()[-1] if where else None}
    for unit, y in (("head", HEAD_ROW), ("main", MAIN_ROW)):
        assert text(picture, 3, y, 9, SMALL)[0] == unit.capitalize() + " unit"
        if not picture[y + 9:y + 34].any():
            seen[unit] = None
            continue
        number, inks, _ = text(picture, 3, y + 9, 6, DIGITS)
        whose = text(picture, RIGHT_X, y + 12, 9, SMALL)[0].strip()
        word, ink, _ = text(picture, RIGHT_X, y + BUILT_ROW, 17, SMALL)
        assert inks == {AMBER} and not picture[y + 9:y + 34, 43:RIGHT_X].any()
        seen[unit] = number.strip(), whose, word.strip(), next(iter(ink), None)
    assert text(picture, 3, 100, 16, SMALL)[0] == "from stock V1.81" and not picture[108:112].any()
    assert text(picture, 86, 112, 4)[0] == "EXIT" and not picture[112:, :86].any()
    assert not picture[17:112, :3].any() and not picture[17:112, 157:].any()
    return seen


def test_the_file_is_named_after_the_version():
    number = g90fw.number(VERSION)
    for names, unit in ((MAIN, "MainUnit"), (HEAD, "DispUnit")):
        dirs = [ROOT / "patches" / name for name in names]
        stock = g90fw.stock_for(dirs)[0]
        assert g90fw.file_name(stock, dirs) == f"G90_{unit}_v{number}.xgf"
        assert g90fw.file_name(stock, dirs[:-1]) == f"G90_{unit}_Fw_V1.81_{'+'.join(names[:-1])}.xgf"          # not all of it


def test_the_report_of_the_sizes(tmp_path, monkeypatch):
    """Versions in their order, not that of the names, and nothing that is not a version."""
    monkeypatch.setattr(g90fw, "ROOT", tmp_path)
    (tmp_path / "build").mkdir()
    for name, size in {"DispUnit_v1.100": 140_000, "DispUnit_v1.99": 139_984, "DispUnit_v10.0": 150_000, "MainUnit_v1.99": 200_000,
                       "DispUnit_Fw_V1.81_zoom-head": 1, "DispUnit_v2.0-test": 2}.items():
        (tmp_path / f"build/G90_{name}.xgf").write_bytes(bytes(size))
    head, main = g90fw.sizes().split("## ")[1:]
    assert [line.split(" | ")[:4] for line in head.splitlines()[5:] if line] == [
        ["| V1.99", "139,984", "+7,328", "+7,328"], ["| V1.100", "140,000", "+16", "+7,344"], ["| V10.0", "150,000", "+10,000", "+17,344"]]
    assert "231,424 bytes" in head and "| 81,424 (35 %) |" in head and "| V1.99 | 200,000 | +23,136 | +23,136 | 307,904 (61 %) |" in main


@pytest.mark.parametrize("unit,file,end", [("head", "DispUnit", 0x0803C800), ("main", "MainUnit", 0x08080000)])
def test_an_image_ends_before_what_the_radio_saves(unit, file, end):
    image = g90fw.decrypt((g90fw.STOCK / f"G90_{file}_Fw_V1.81.xgf").read_bytes())
    fits = image + bytes(end - 0x08004000 - len(image))
    assert g90fw.apply(fits, []) == fits
    with pytest.raises(SystemExit, match="reserved flash"):
        g90fw.apply(fits + bytes(16), [])


@pytest.mark.parametrize("version,shown", [(0x181, "1.81"), (0x182, "1.82"), (0x199, "1.99"), (0x1100, "1.100"), (0x1117, "1.117"), (0x1999, "1.999"),
                                           (0x200, "2.0"), (0x201, "2.1"), (0x210, "2.10"), (0x2100, "2.100"), (0, "--")])
def test_a_number_can_have_three_digits_after_the_point(version, shown):
    """For the names of the files, and what the head's Version page makes of the frame from the main unit."""
    if version:
        assert g90fw.number(version) == shown
    h = Head(*HEAD)
    h.write(0x2000567C, version << 16 | 0x1234), h.write(0x200080E4, b"\1"), h.write(0x20008108, b"8e0147c\0")             # already asked for
    page, = h.system_menu("Version", 0x101, "look", 0x24, 0x21)
    want = (shown, "g90-refit", "8e0147c", AMBER) if version > 0x181 else (shown, "stock", "", None) if version else None
    assert about(page)["main"] == want


def test_the_version_page_shows_both_units():
    number = g90fw.number(VERSION)
    link = Link(HEAD, MAIN)
    ours = number, "g90-refit", "local", AMBER
    assert about(link.page()) == {"head": ours, "main": ours, "region": "CHN"}
    link = Link(HEAD, ["main"])                                  # the main unit still has stock: there is nothing to ask for
    assert about(link.page()) == {"head": ours, "main": ("1.81", "stock", "", None), "region": "CHN"}
    assert Link(HEAD, MAIN).m.word(0x2000BCA0) == VERSION


class Slow(Link):
    """With the time that the link needs: the head's settings every 28 ms, the main unit's frame every 85. A picture every 10 ms."""

    def __init__(self, silent_after=1e9, built=b"8e0147c1d, from V1.81\0"):
        super().__init__(HEAD, MAIN)
        self.exchange(0)
        self.ms, self.pictures, self.asked, self.silent_after, self.leave_at = 0, [], set(), silent_after, 1e9
        self.m.write(0x2000BC80, built)
        self.h.on_delay = self.wait

    def wait(self, ms):
        for _ in range(ms):
            self.ms += 1
            self.h.write(0x200055D4, 2 * self.ms)
            word = self.h.word(SETTINGS + 0x48) & 0xFFFFFFFF
            self.asked |= {word}
            if self.ms % 28 == 0:
                self.m.write(0x2000D968, self.h.read(SETTINGS, 0x60)), self.m.call(0x0800B3A4)
            if self.ms % 85 == 0 and self.ms < self.silent_after:
                self.m.call(0x0800E65C), self.h.write(0x20005678, self.m.read(0x2000D7F0, 0x10))
            if self.ms % 10 == 0:
                self.pictures.append(self.h.lcd.copy())
            if self.ms == self.leave_at:
                self.h.write(self.h.KEYS, 0x24)
            assert self.ms < 20000, "it does not end"

    def open(self, *acts):
        return self.h.system_menu("Version", 0x101, "look", 0x24, *acts, 0x21)


def test_the_word_is_written_as_its_letters_come():
    """The versions are there from the beginning. A cursor is where the next letter will be, and dots where more are likely."""
    link = Slow()
    page = link.open()[0]
    assert about(page)["main"] == (g90fw.number(VERSION), "g90-refit", "8e0147c1d", AMBER) and link.ms < 2200 and link.h.word(SETTINGS + 0x48) == 0
    seen, blinks = [], set()
    for p in link.pictures[:-1]:
        row = p[MAIN_ROW + BUILT_ROW:MAIN_ROW + BUILT_ROW + 7, RIGHT_X:]
        cells = [row[:, 6 * i:6 * i + 5] for i in range(12)]
        n = next(i for i, cell in enumerate(cells) if not cell.any() or (cell == AMBER).all() or DARK in cell)
        assert text(p, RIGHT_X, MAIN_ROW + BUILT_ROW, n, SMALL)[0] == "8e0147c1d"[:n] if n else True
        assert text(p, 3, MAIN_ROW + 9, 5, DIGITS)[0].rstrip() == g90fw.number(VERSION)
        dots = [i for i in range(n + 1, 5) if set(np.unique(row[:, 6 * i:6 * i + 6]).tolist()) == {0, DARK}]
        assert dots == list(range(n + 1, 5)) and not row[:, 6 * max(n + 1, 5):].any()            # as many as "local" has
        blinks.add(bool((row[:, 6 * n:6 * n + 5] == AMBER).all())), seen.append(n)
    assert seen[0] == 0 and set(np.diff(seen).tolist()) == {0, 1} and max(seen) == 9 and blinks == {True, False}
    assert not page[MAIN_ROW + BUILT_ROW:MAIN_ROW + BUILT_ROW + 7, RIGHT_X + 54:].any()


def test_it_asks_for_no_more_than_that_and_only_once():
    link = Slow()
    first, again = link.open(0x101, "look", 0x24)
    assert about(first) == about(again)
    asked = sorted(word & 0xFFFF for word in link.asked if word >> 28 == 0xB)
    assert asked == list(range(10)) and link.ms < 2200
    assert link.h.read(0x200080E4, 1) == b"\0"                   # the menu is closed: it asks again next time


def test_a_main_unit_that_does_not_answer():
    """Or stops to in the middle of the word: a part of it could be taken for all."""
    for after in 1, 700, 2050:
        link = Slow(silent_after=after, built=b"local 3fa9c1, from V1.81\0")
        assert about(link.open()[0])["main"][2:] == ("no answer", MENU_GRAY) and link.ms < after + 1300
        assert link.h.word(SETTINGS + 0x48) == 0 and link.h.read(0x200080E4, 1) == b"\0"


@pytest.mark.parametrize("region,shown", ((0, "CHN"), (3, "EU"), (4, "NA"), (5, "OTHER"), (6, None), (0xFFFFFFFF, None)))
def test_the_region_if_there_is_one(region, shown):
    h = Head(*HEAD)
    h.write(0x200080E4, b"\1"), h.write(0x0803E804, region)       # the menu loads it from there
    page, = h.system_menu("Version", 0x101, "look", 0x24, 0x21)
    assert about(page)["region"] == shown


def test_a_key_ends_the_waiting():
    link = Slow()
    link.leave_at = 400
    link.h.system_menu("Version", 0x101, 0x24, 0x21)
    assert link.ms < 700


@pytest.mark.parametrize("source", ["8e0147c", "8e0147c1d2e3", "local 3fa9c1"])
def test_where_a_file_is_from(source):
    """In both units, and it fits on a line of the Version page."""
    for unit in ("main", "head"):
        dirs = g90fw.all_patches(unit)
        image = g90fw.apply(g90fw.stock_for(dirs)[1], dirs, source)
        assert g90fw.source_of(image) == source and len(f"{source}, from V1.81") <= 26
    assert g90fw.source_of(g90fw.stock_for(dirs)[1]) is None


@pytest.fixture(scope="module")
def repository(tmp_path_factory):
    """A repository with one commit of what is here now."""
    root = tmp_path_factory.mktemp("repository")
    shutil.copytree(ROOT / "patches", root / "patches", ignore=shutil.ignore_patterns("__pycache__")), shutil.copy(ROOT / "g90fw.py", root)
    (root / "firmware").symlink_to((ROOT / "firmware").resolve()), (root / ".g90key").symlink_to((ROOT / ".g90key").resolve())
    run(root, "init", "-q"), run(root, "add", "patches", "g90fw.py"), run(root, "commit", "-qm", "First release, version 9.99")
    return root


def run(root, *args):
    who = ["-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false"]
    return subprocess.run(["git", "-C", str(root), *who, *args], check=True, capture_output=True, text=True).stdout.strip()


def test_a_release_has_the_hash_of_its_commit(repository, monkeypatch, capsys):
    monkeypatch.setattr(g90fw, "ROOT", repository), monkeypatch.setattr(g90fw, "STOCK", repository / "firmware/stock")
    header, commit = repository / "patches/version.h", run(repository, "rev-parse", "HEAD")
    header.write_text(header.read_text() + "\n")
    with pytest.raises(SystemExit, match="not in one yet:\n.*version.h"):
        g90fw.release()
    run(repository, "checkout", "patches/version.h")
    (repository / "notes.txt").write_text("not a part of the firmware")
    g90fw.release()
    folder, = (repository / "build").iterdir()
    assert folder.name == f"release-v{g90fw.number(VERSION)}-{commit[:7]}"
    files = {str(f.relative_to(folder)): f for f in folder.rglob("*") if f.is_file()}
    names = [f"xgf/G90_{unit}_v{g90fw.number(VERSION)}.xgf" for unit in ("DispUnit", "MainUnit")]
    refit = f"G90_Refit_v{g90fw.number(VERSION)}.json"
    assert sorted(files) == [refit, "RELEASE.txt", "SHA256SUMS", *names] and commit in files["RELEASE.txt"].read_text()
    for name in (*names, refit):
        assert f"{hashlib.sha256(files[name].read_bytes()).hexdigest()}  {name}\n" in files["SHA256SUMS"].read_text()
    made = json.loads(files[refit].read_text())
    assert made["source"] == commit[:7] and made["version"] == g90fw.number(VERSION)
    for name, unit in zip(names, ("head", "main")):              # what is published makes the same files out of the stock ones
        data = files[name].read_bytes()
        assert g90fw.source_of(g90fw.decrypt(data)) == commit[:7]
        assert g90fw.put_together(made, STOCK_FILES[unit].read_bytes()) == (unit, Path(name).name, data)
    with pytest.raises(SystemExit, match="already exists"):
        g90fw.release()
    # it can be built again, also after the next commit
    header.write_text(header.read_text().replace(f"#define VERSION {VERSION:#x}", "#define VERSION 0x999"))
    run(repository, "commit", "-qam", "Next version")
    assert g90fw.check(files[names[0]])
    other = bytearray(g90fw.decrypt(files[names[0]].read_bytes()))
    other[-20] ^= 1
    (repository / "changed.xgf").write_bytes(g90fw.encrypt(bytes(other)))
    assert not g90fw.check(repository / "changed.xgf") and "NOT what comes out" in capsys.readouterr().out
    dirs = g90fw.all_patches("head")
    (repository / "local.xgf").write_bytes(g90fw.encrypt(g90fw.apply(g90fw.stock_for(dirs)[1], dirs, "local 123abc")))
    assert not g90fw.check(repository / "local.xgf") and "no release" in capsys.readouterr().out


def test_a_release_has_nothing_of_the_stock_firmware(repository, tmp_path, monkeypatch):
    """Only blocks of 16 bytes that are not in the stock file at that place. And it needs exactly that file."""
    new = {}
    for unit, old in STOCK_FILES.items():
        dirs = g90fw.all_patches(unit)
        new[unit] = f"{unit}.xgf", g90fw.encrypt(g90fw.apply(g90fw.stock_for(dirs)[1], dirs, "local 123abc"))
    release = json.loads(g90fw.pack(new, "2.0", "local 123abc"))
    for unit, path in STOCK_FILES.items():
        old, about = path.read_bytes(), release["units"][unit]
        blocks, inside = {old[i:i + 16] for i in range(0, len(old), 16)}, 0
        for at, data in about["changes"]:
            data = base64.b64decode(data)
            assert at % 16 == len(data) % 16 == 0 and data
            for i in range(0, len(data), 16):
                assert data[i:i + 16] != old[at + i:at + i + 16]
                inside += at + i < len(old)
                assert data[i:i + 16] not in blocks or at + i >= len(old)
        assert 0 < inside < 0.02 * len(old) / 16                 # so little of it changes
        assert g90fw.put_together(release, old) == (unit, f"{unit}.xgf", new[unit][1])
        with pytest.raises(SystemExit, match="not stock V1.81"):
            g90fw.put_together(release, old[:-1] + bytes([old[-1] ^ 1]))
        about["changes"][3][0] += 16
        with pytest.raises(SystemExit, match="damaged"):
            g90fw.put_together(release, old)


def test_the_command_that_needs_no_key(tmp_path):
    """From another folder, and without the key, as somebody has it who has only downloaded the tool."""
    dirs = {unit: g90fw.all_patches(unit) for unit in STOCK_FILES}
    new = {unit: (f"new-{unit}.xgf", g90fw.encrypt(g90fw.apply(g90fw.stock_for(d)[1], d))) for unit, d in dirs.items()}
    (tmp_path / "refit.json").write_text(g90fw.pack(new, "2.0", "local"))
    shutil.copy(ROOT / "g90fw.py", tmp_path)
    stock = [str(path.resolve()) for path in STOCK_FILES.values()]
    done = subprocess.run([sys.executable, "g90fw.py", "apply", "refit.json", *stock], cwd=tmp_path, capture_output=True, text=True, env={"PATH": "/usr/bin"})
    assert done.returncode == 0, done.stderr
    for unit, (name, data) in new.items():
        assert (tmp_path / name).read_bytes() == data and f"for the {unit} unit" in done.stdout


def test_a_release_needs_two_builds_that_are_the_same(repository, monkeypatch):
    monkeypatch.setattr(g90fw, "ROOT", repository)
    builds = iter(range(9))
    monkeypatch.setattr(g90fw, "build_commit", lambda commit, unit: (unit, bytes([next(builds)])))
    before = sorted((repository / "build").glob("*"))
    with pytest.raises(SystemExit, match="are different"):
        g90fw.release()
    assert sorted((repository / "build").glob("*")) == before


def test_the_list_has_all_patches():
    for unit, names in ("head", HEAD), ("main", MAIN):
        there = {p.parent.name for p in (ROOT / "patches").glob("*/patch.toml") if f'unit = "{unit}"' in p.read_text()}
        assert set(names) == there and len(names) == len(there)


def test_a_frame_differs_from_stocks_in_the_version_and_the_swr_only():
    frames = []
    for names in (MAIN, ["main"]):
        link = Link(HEAD, names)
        link.m.write(0x2000D690, struct.pack("<3f", 0.4, 1.7, 138)), link.m.write(0x2000EFF0, struct.pack("<f", 1.7))   # test_meter.py
        link.exchange(0)
        frames.append(struct.unpack("<4I", link.m.read(0x2000D7F0, 0x10)))
    (a0, a1, *a), (b0, b1, *b) = frames
    assert (a0, a) == (b0, b) and a1 & 0xFFFF == b1 & 0xFFFF and (a1 >> 16, b1 >> 16) == (VERSION, 0x181)
