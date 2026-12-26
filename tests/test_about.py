"""What shows that this is not the stock firmware: the name on the start-up screen, and the Version line of the system menu."""
import re
import struct

import numpy as np
import pytest
from emu import ROOT, SETTINGS, UC_ARM_REG_R4, UC_ARM_REG_R6, UC_ARM_REG_SP, UC_HOOK_CODE, Head, Machine
from test_keyer import HEAD, MAIN
import g90fw

STOCK, GOLD, WHITE = 2, 0xF6BA41, 0xFFFFFF                                 # the nearest to #f6bc45 that the screen has
VERSION = int(re.search(r"#define VERSION (\w+)", (ROOT / "patches/version.h").read_text())[1], 0)


def started(names, callsign="", power_on=0):
    """The screen, 0xRRGGBB, when the stock start-up routine has drawn it."""
    h = Head(*names)
    h.call(0x08017280), h.call(0x0801720C)                       # the graphics library starts afresh, as after power-on
    h.returns(0, 0x0801315C, 0x08006F68, 0x080072D0, 0x080101A8, 0x08010D40, 0x08013130, 0x08013114, 0x0800DF84)        # hardware, settings
    h.write(SETTINGS + 0x5C, bytes([power_on << 6]))
    if callsign:
        h.write(0x2000587C, struct.pack("<2I", 0xAA, len(callsign)) + callsign.encode() + b"\0")
    h.u.hook_add(UC_HOOK_CODE, lambda uc, *_: uc.emu_stop(), begin=0x0800A5E0, end=0x0800A5E0)
    h.u.reg_write(UC_ARM_REG_SP, h.stack)
    h.u.emu_start(0x0800A494 | 1, 0)
    return h.rgb().astype(int) @ [0x10000, 0x100, 1]


@pytest.mark.parametrize("callsign", ["", "N0CALL", "W1AW/P"])
def test_the_name_is_golden_and_nothing_else(callsign):
    ours, stock = started(HEAD, callsign, STOCK), started(["head"], callsign)
    name, logo = slice(88, 106), slice(38, 88)
    assert set(np.unique(stock)) == {0, WHITE} and (stock[name] == WHITE).sum() > 100
    assert (ours[name] == np.where(stock[name], GOLD, 0)).all()
    assert all(abs((GOLD >> s & 255) - (0xF6BC45 >> s & 255)) <= 4 for s in (0, 8, 16))
    ours[name] = stock[name]
    assert (ours[38:] == stock[38:]).all() and (stock[logo] == WHITE).sum() > 500
    assert (stock[:38] == WHITE).sum() > 200 and not ours[:38].any()              # "WorkParam=96 Bytes" and "BandGroup=0 Bytes" are gone


class Link:
    """Both units, as far as the Version page needs them: the main unit's start-up, its frame, and its answers to the head."""

    def __init__(self, head, main):
        self.h, self.m = Head(*head), Machine(*main)
        m = self.m
        m.stub(0x08012504, 0x08012504, lambda *_: 0)
        m.u.reg_write(UC_ARM_REG_R4, 0x08017C58), m.u.reg_write(UC_ARM_REG_SP, m.stack)
        m.u.emu_start(0x0800B470 | 1, 0x0800B492)                # start-up: the text and the number for the serial port
        self.h.on_delay = self.exchange
        self.h.write(0x2000813C, b"\0" * 4)

    def exchange(self, _):
        self.m.write(0x2000D968, self.h.read(SETTINGS, 0x60))
        self.m.call(0x0800E65C), self.m.call(0x0800B3A4)
        self.h.write(0x20005678, self.m.read(0x2000D7F0, 0x10)), self.h.write(0x20000334, b"\1")

    def page(self):
        self.exchange(0)
        return self.h.system_menu("Version", 0x101, "look", 0x24, 0x24)[0]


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
    h.u.reg_write(UC_ARM_REG_SP, h.stack), h.u.emu_start(0x08010732 | 1, 0x08010742)
    assert g90fw.number(version) == shown == h.text(h.stack + 0x10)


def test_the_version_page_shows_both_units():
    number = g90fw.number(VERSION)
    new = {40: "BASE:V" + number, 48: "from V1.81, Aug 25 2025", 64: "APP :V" + number, 72: "from V1.81, Aug 22 2025"}
    link = Link(HEAD, MAIN)
    assert (link.page()[24:96] == printed(link.h, new)).all()
    link = Link(HEAD, ["main"])                                  # the main unit still has stock
    assert (link.page()[24:96] == printed(link.h, new | {40: "BASE:V1.81", 48: "Aug 25 2025,09:48:02"})).all()
    assert Link(HEAD, MAIN).m.word(0x2000BCA0) == VERSION


def test_a_frame_differs_from_stocks_in_the_version_only():
    frames = []
    for names in (MAIN, ["main"]):
        link = Link(HEAD, names)
        link.m.write(0x2000D690, struct.pack("<3f", 0.4, 1.7, 138))
        link.exchange(0)
        frames.append(struct.unpack("<4I", link.m.read(0x2000D7F0, 0x10)))
    (a0, a1, *a), (b0, b1, *b) = frames
    assert (a0, a) == (b0, b) and a1 & 0xFFFF == b1 & 0xFFFF and (a1 >> 16, b1 >> 16) == (VERSION, 0x181)
