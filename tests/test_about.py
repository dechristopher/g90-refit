"""What shows that this is not the stock firmware: the words on the start-up screen, and the Version line of the system menu."""
import hashlib
import re
import shutil
import struct
import subprocess

import numpy as np
import pytest
from emu import ROOT, SETTINGS, UC_ARM_REG_R4, UC_ARM_REG_R6, Head, Machine
from test_keyer import HEAD, MAIN
import g90fw

STOCK, GOLD, GRAY, WHITE = 2, 0xF6BA41, 0x949194, 0xFFFFFF                 # the nearest to #f6bc45 and #909090 that the screen has
LARGE, SMALL = (0x080210AC, 8, 14), (0x08022E34, 6, 8)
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
    """What this firmware is and its version, and never XIEGU. A callsign stays what one sees first."""
    ours, stock = started(HEAD, callsign, STOCK), started(["head"], callsign)
    number = "v" + g90fw.number(VERSION)
    want = np.zeros((128, 160), int)
    want[24:70] = stock[38:84]                                   # the logo, higher than stock has it
    want[75:89] = np.where(centred(callsign or "G90 Refit", LARGE), GOLD, 0)
    want[95:103] = np.where(centred(f"G90 Refit {number}" if callsign else number, SMALL), GRAY, 0)
    assert (ours == want).all() and (want[:72] == WHITE).sum() > 500 and (want == GOLD).sum() > 150 and (want == GRAY).sum() > 40
    assert all(abs((GOLD >> s & 255) - (0xF6BC45 >> s & 255)) <= 4 for s in (0, 8, 16))
    assert (stock[:38] == WHITE).sum() > 200 and not ours[:24].any()              # "WorkParam=96 Bytes" and "BandGroup=0 Bytes" are gone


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


def printed(h, lines):
    """The rows below the title as the firmware's own font shows these lines, {row: text}."""
    fresh = Head(*HEAD)
    fresh.lcd[:] = 0
    fresh.call(0x080153C4, 0x08022E34), fresh.call(0x080153E0, 0xFFFFFF)
    for row, text in lines.items():
        for i, c in enumerate(text):
            fresh.call(0x08016F54, ord(c), 6 * i, row)
    return fresh.lcd[24:96]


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
                                           (0x200, "2.0"), (0x201, "2.1"), (0x210, "2.10"), (0x2100, "2.100")])
def test_a_number_can_have_three_digits_after_the_point(version, shown):
    """For the names of the files, and what the head's Version page makes of the frame from the main unit."""
    h = Head(*HEAD)
    h.write(0x2000567C, version << 16 | 0x1234), h.u.reg_write(UC_ARM_REG_R6, 0x20005678)
    h.run_code(0x08010732, 0x08010742, h.stack)
    assert g90fw.number(version) == shown == h.text(h.stack + 0x10)


def test_the_version_page_shows_both_units():
    number = g90fw.number(VERSION)
    new = {40: "BASE:V" + number, 48: "local, from V1.81", 64: "APP :V" + number, 72: "local, from V1.81"}
    link = Link(HEAD, MAIN)
    assert (link.page()[24:96] == printed(link.h, new)).all()
    link = Link(HEAD, ["main"])                                  # the main unit still has stock
    assert (link.page()[24:96] == printed(link.h, new | {40: "BASE:V1.81", 48: "Aug 25 2025,09:48:02"})).all()
    assert Link(HEAD, MAIN).m.word(0x2000BCA0) == VERSION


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
    files = {f.name: f for f in folder.iterdir()}
    names = [f"G90_{unit}_v{g90fw.number(VERSION)}.xgf" for unit in ("DispUnit", "MainUnit")]
    assert sorted(files) == [*names, "RELEASE.txt", "SHA256SUMS"] and commit in files["RELEASE.txt"].read_text()
    for name in names:
        data = files[name].read_bytes()
        assert g90fw.source_of(g90fw.decrypt(data)) == commit[:7] and f"{hashlib.sha256(data).hexdigest()}  {name}\n" in files["SHA256SUMS"].read_text()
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
