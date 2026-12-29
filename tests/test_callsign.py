"""The callsign of the start-up screen. Stock keeps it in a page of the flash that is erased together with the old firmware, so saved-head has a copy."""
import struct

import pytest
from emu import Head
from test_define import power_on
from test_keyer import HEAD

RAM, PAGE, SETTINGS_PAGE, COPY = 0x2000587C, 0x0803D800, 0x0803E000, 0x0803E488
BLANK = b"\xff" * 28


def as_saved(callsign):
    """As stock's editor leaves it."""
    return struct.pack("<2I", 0xAA, len(callsign)) + callsign.encode().ljust(20, b"\0") if callsign else bytes(28)


class Radio:
    """Its flash goes on, and its memory does not. Counts how often a page is erased."""

    def __init__(self, patches=HEAD, flash=None):
        self.h, self.erased = Head(*patches), []
        self.h.write(PAGE, BLANK if flash is None else flash[0]), self.h.write(SETTINGS_PAGE, b"\xff" * 0x800 if flash is None else flash[1])
        write = self.h.write
        self.h.write = lambda at, data: (self.erased.append(at) if data == b"\xff" * 2048 else None, write(at, data))[1]             # as emu.py erases
        self.h.write(RAM, bytes(28))
        power_on(self.h)

    @property
    def flash(self):
        return self.h.read(PAGE, 28), self.h.read(SETTINGS_PAGE, 0x800)

    def edit(self, callsign):
        """SAVE in the callsign editor: what it does once the letters are in the memory."""
        self.h.write(RAM, as_saved(callsign))
        self.h.run_code(0x0800F87A, 0x0800F87E, self.h.stack)
        return self

    def off(self):
        self.h.call(0x0800FF44)
        return self

    def again(self, patches=HEAD, flashed=False):
        """Switched on again; before that, if it is flashed, the bootloader has erased all below 0x0803e000."""
        page, settings = self.flash
        return Radio(patches, (BLANK if flashed else page, settings))

    @property
    def callsign(self):
        """What the start-up screen shows. Stock's editor reads the page, so that has to be the same."""
        there, length = struct.unpack("<2I", self.h.read(RAM, 8))
        assert self.h.read(PAGE, 28) == self.h.read(RAM, 28)
        return self.h.read(RAM + 8, length).decode() if there == 0xAA else None


@pytest.mark.parametrize("callsign", ["KF1BER", "K", "NR7Y/QRP", "KI7QCF/P PORTABLE 19"[:19]])
def test_it_is_still_there_after_flashing(callsign):
    r = Radio().edit(callsign).off().again(flashed=True)
    assert r.callsign == callsign and r.erased == [PAGE]         # it is written back once
    for _ in range(2):
        r = r.off().again()
        assert r.callsign == callsign and not r.erased           # and not with every start
    assert r.off().again(flashed=True).callsign == callsign      # the next time as well


def test_in_stock_it_is_gone():
    r = Radio(["head"]).edit("KF1BER").off()
    assert r.again(["head"]).callsign == "KF1BER" and r.again(["head"], flashed=True).callsign is None


def test_it_does_not_have_to_be_switched_off_properly():
    """SAVE in the editor is enough, and a new one replaces the old one everywhere."""
    r = Radio().edit("NR7Y").off().again().edit("K4SWL")
    assert r.again(flashed=True).callsign == "K4SWL"


def test_a_deleted_one_does_not_come_back():
    r = Radio().edit("KF1BER").off().again().edit("")
    assert r.again().callsign is None and r.again(flashed=True).callsign is None


def test_nor_one_that_a_factory_reset_has_erased():
    r = Radio().edit("KF1BER").off().again()
    assert r.callsign == "KF1BER"
    r.h.call(0x08010208)
    assert r.callsign is None and r.again().callsign is None and r.again(flashed=True).callsign is None


def test_one_from_before_this_firmware_is_copied():
    old = [n for n in HEAD if n != "saved-head"]
    r = Radio(["head"]).edit("KF1BER").off()
    assert r.flash[1][COPY - SETTINGS_PAGE:][:28] == BLANK
    r = r.again()                                                # as if it had come with it
    assert r.callsign == "KF1BER" and not r.erased and r.off().again(flashed=True).callsign == "KF1BER"
    assert "saved-head" in HEAD and len(old) == len(HEAD) - 1


def test_the_one_in_stocks_page_counts():
    """If an older firmware has changed it since, the copy is out of date."""
    r = Radio().edit("NR7Y").off()
    page, settings = r.flash
    r = Radio(flash=(as_saved("K4SWL"), settings))
    assert r.callsign == "K4SWL" and not r.erased and r.off().again(flashed=True).callsign == "K4SWL"


@pytest.mark.parametrize("junk", [BLANK, bytes(28), as_saved("KF1BER")[:4] + struct.pack("<I", 0) + b"KF1BER".ljust(20, b"\0"),
                                  as_saved("KF1BER")[:4] + struct.pack("<I", 20) + b"X" * 20, as_saved("KF1BER")[:4] + BLANK[:24], b"\x5A" * 28,
                                  b"\xAB" + as_saved("KF1BER")[1:], bytes(4) + as_saved("KF1BER")[4:]])
def test_what_is_no_callsign_is_not_taken_for_one(junk):
    settings = Radio().off().flash[1]
    at = COPY - SETTINGS_PAGE
    r = Radio(flash=(BLANK, settings[:at] + junk + settings[at + 28:]))
    assert r.callsign is None and not r.erased


def test_nothing_else_changes():
    """The settings are the same with a callsign and without one, and the rest of the page stays empty."""
    with_one, without = Radio().edit("KF1BER").off().flash[1], Radio().off().flash[1]
    at = COPY - SETTINGS_PAGE
    assert with_one[:at] == without[:at] and without[at:at + 28] == BLANK and with_one[at:at + 28] == as_saved("KF1BER") and with_one[at + 28:] == b"\xff" * (0x800 - at - 28)
