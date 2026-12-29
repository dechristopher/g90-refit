"""The callsign of the start-up screen. Stock keeps it in a page of the flash that is erased together with the old firmware, so there is a copy."""
import random
import struct

import pytest
from emu import UC_HOOK_CODE, Head
from test_define import power_on
from test_keyer import HEAD

RAM, PAGE, SETTINGS_PAGE, MESSAGES_PAGE = 0x2000587C, 0x0803D800, 0x0803E000, 0x0803F000
KEPT, COPY_OF_V1_149 = 0x7E0, 0x488                              # in the page of the messages, and in that of the settings
OURS, NEWER = 0x20008880, 0x20008948
BLANK, ERASED = b"\xff" * 28, b"\xff" * 0x800


def as_saved(callsign):
    """As stock's editor leaves it."""
    return struct.pack("<2I", 0xAA, len(callsign)) + callsign.encode().ljust(20, b"\0") if callsign else bytes(28)


class Radio:
    """Its flash goes on, and its memory does not. It is as strict as the real flash: a word has to be erased before it is written, and to be opened
    before that, once."""

    def __init__(self, patches=HEAD, flash=(BLANK, ERASED, ERASED)):
        h = self.h = Head(*patches)
        for at, data in zip((PAGE, SETTINGS_PAGE, MESSAGES_PAGE), flash):
            h.write(at, data)
        self.erased, self.words, self.power, self.open = [], 0, None, False
        self.really = h.write
        h.write = self.write
        h.u.hook_add(UC_HOOK_CODE, lambda *_: self.opens(True), begin=0x08005404, end=0x08005404)
        h.u.hook_add(UC_HOOK_CODE, lambda *_: self.opens(False), begin=0x0800541C, end=0x0800541C)
        h.write(RAM, bytes(28))
        power_on(h)

    def opens(self, now):
        assert self.open != now
        self.open = now

    def write(self, at, data):
        """power: so many words can still be written, None = as many as one likes."""
        if data == ERASED:
            assert self.open
            self.erased.append(at)
        elif isinstance(data, int) and PAGE <= at < 0x08040000:
            assert self.open and (self.power == 0 or self.h.word(at) == -1)
            self.words += 1
            if self.power is not None:
                if not self.power:
                    return
                self.power -= 1
        self.really(at, data)

    @property
    def flash(self):
        return self.h.read(PAGE, 28), self.h.read(SETTINGS_PAGE, 0x800), self.h.read(MESSAGES_PAGE, 0x800)

    @property
    def kept(self):
        return self.flash[2][KEPT:][:28]

    def edit(self, callsign):
        """SAVE in the callsign editor: what it does once the letters are in the memory. If they have been deleted, it leaves the old ones there."""
        old = self.h.read(RAM + 8, 20)
        self.h.write(RAM, as_saved(callsign) if callsign else bytes(8) + old)
        self.h.run_code(0x0800F87A, 0x0800F87E, self.h.stack)
        return self

    def off(self):
        self.h.call(0x0800FF44)
        return self

    def again(self, patches=HEAD, flashed=False):
        """Switched on again; before that, if it is flashed, the bootloader has erased all below 0x0803e000."""
        page, *others = self.flash
        return Radio(patches, (BLANK if flashed is True else flashed or page, *others))

    @property
    def callsign(self):
        """What the start-up screen shows. Stock's editor reads the page, so that has to be the same."""
        there, length = struct.unpack("<2I", self.h.read(RAM, 8))
        assert self.h.read(PAGE, 28) == self.h.read(RAM, 28) and not self.open
        return self.h.read(RAM + 8, length).decode() if there == 0xAA else None


def message(r, n, text):
    """Saves a CW message, as its editor does."""
    size = 80
    page = bytearray(r.flash[2][:8 + 4 * size]) if r.flash[2][:4] == b"CWM1" else bytearray(struct.pack("<I", 0x314D5743) + bytes(4 + 4 * size))
    page[4 + (n - 1) * size:4 + n * size] = bytes([len(text), 0]) + text.encode().ljust(77, b"\0") + b"\0"
    total = 0
    for word, in struct.iter_unpack("<I", page[:-4]):
        total = ((total << 5 | total >> 27) & 0xFFFFFFFF) ^ word
    r.really(MESSAGES_PAGE, bytes(page[:-4]) + struct.pack("<I", total))
    assert text_of(r, n) == text


def text_of(r, n):
    r.h.write(0x20009000, bytes(80)), r.h.call("message_text", n, 0x20009000, 80)
    return r.h.text(0x20009000)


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


def test_the_power_may_fail_at_any_moment():
    """The DC cable is pulled while the head runs. Then the settings are written with what is left, and any number of words can be too many. V1.149
    had the callsign at the end of them: it was gone after the next flash, and nothing else, so nobody could see why."""
    r = Radio().edit("KF1BER").off().again()
    message(r, 2, "CQ POTA KF1BER")
    r.h.write(OURS, bytes(range(1, 0x81))), r.h.write(NEWER, bytes([1, 2, 3, 1, 4, 5, 6, 7]))
    before, start = r.flash, r.words
    r.off()
    whole = r.words - start
    assert 250 < whole < 270
    for words in [0, 1, 24, 100, 226, 227, 228, *range(whole - 9, whole + 1)]:
        cut = Radio(flash=before)
        cut.h.write(OURS, bytes(range(1, 0x81)))
        cut.erased, cut.power = [], words
        cut.off()
        assert cut.erased == [SETTINGS_PAGE] and cut.flash[2] == before[2]
        after = cut.again(flashed=True)
        assert after.callsign == "KF1BER" and text_of(after, 2) == "CQ POTA KF1BER"


def test_switching_off_only_writes_the_settings():
    """The flash wears out, and what is not written cannot get lost."""
    r = Radio().edit("KF1BER").off().again()
    for _ in range(3):
        r.erased = []
        r.off()
        assert r.erased == [SETTINGS_PAGE]
        r = r.again()
        assert not r.erased and r.words == 0


def test_the_messages_stay():
    """They are in the same page. It is only erased for another callsign, and then they are written again."""
    r = Radio()
    message(r, 1, "CQ CQ DE KF1BER"), message(r, 4, "TU 73")
    r.erased = []
    r.edit("KF1BER")
    assert r.erased == [PAGE] and (text_of(r, 1), text_of(r, 4)) == ("CQ CQ DE KF1BER", "TU 73")          # its place was still free
    r.erased = []
    r.edit("KF1BER")
    assert r.erased == [PAGE]                                    # nothing new
    r.edit("NR7Y").edit("").edit("K4SWL")
    assert (text_of(r, 1), text_of(r, 2), text_of(r, 4)) == ("CQ CQ DE KF1BER", "", "TU 73")
    r = r.off().again(flashed=True)
    assert r.callsign == "K4SWL" and (text_of(r, 1), text_of(r, 4)) == ("CQ CQ DE KF1BER", "TU 73")


def test_a_new_message_leaves_the_callsign():
    """The pause of a voice message goes the same way as SAVE in the editor of a CW message."""
    r = Radio().edit("KF1BER")
    message(r, 3, "QRZ? KF1BER")
    r.erased = []
    assert r.h.call("keep_voice_pause", 2, 7) == 1
    assert r.erased == [MESSAGES_PAGE] and r.h.call("voice_pause", 2) == 7 and text_of(r, 3) == "QRZ? KF1BER"
    assert r.again(flashed=True).callsign == "KF1BER"


def test_it_does_not_have_to_be_switched_off_properly():
    """SAVE in the editor is enough, and a new one replaces the old one everywhere."""
    r = Radio().edit("NR7Y").off().again().edit("K4SWL")
    assert r.again(flashed=True).callsign == "K4SWL"


@pytest.mark.parametrize("old,new", [("K4SWL", "KF1BE"), ("KF1BER", "KF1BEQ"), ("KI7QCF PORTABLE 7 A", "KI7QCF PORTABLE 7 B")])
def test_one_that_is_as_long_as_the_last_one(old, new):
    r = Radio().edit(old).edit(new)
    assert r.kept == as_saved(new) and r.again(flashed=True).callsign == new


def test_a_deleted_one_does_not_come_back():
    r = Radio().edit("KF1BER").off().again().edit("")
    assert r.kept == BLANK and r.again().callsign is None and r.again(flashed=True).callsign is None
    r = r.off().again()
    assert r.callsign is None and not r.erased


def test_nor_one_that_an_older_firmware_has_deleted():
    r = Radio().edit("KF1BER").off()
    r = r.again([n for n in HEAD if n != "saved-head"]).edit("").again()
    assert r.callsign is None and r.kept == BLANK and r.again(flashed=True).callsign is None


def test_nor_one_that_a_factory_reset_has_erased():
    r = Radio().edit("KF1BER").off().again()
    message(r, 1, "CQ")
    assert r.callsign == "KF1BER"
    r.h.call(0x08010208)
    assert r.callsign is None and r.kept == BLANK and text_of(r, 1) == "CQ"
    assert r.again().callsign is None and r.again(flashed=True).callsign is None


def test_one_from_before_this_firmware_is_copied():
    r = Radio(["head"]).edit("KF1BER").off()
    assert r.flash[2] == ERASED
    r = r.again()                                                # as if it had come with it
    assert r.callsign == "KF1BER" and not r.erased and r.kept == as_saved("KF1BER")
    assert r.again(flashed=True).callsign == "KF1BER"            # it does not even have to be switched off before


def test_the_copy_of_v1_149_is_used_once():
    settings = bytearray(Radio().off().flash[1])
    settings[COPY_OF_V1_149:COPY_OF_V1_149 + 28] = as_saved("KF1BER")
    r = Radio(flash=(BLANK, bytes(settings), ERASED))
    assert r.callsign == "KF1BER" and r.kept == as_saved("KF1BER")
    r.off()
    assert r.flash[1][COPY_OF_V1_149:][:28] == BLANK and r.edit("NR7Y").again(flashed=True).callsign == "NR7Y"


def test_the_one_in_stocks_page_counts():
    """If an older firmware has changed it since, the copy is out of date."""
    r = Radio().edit("NR7Y").off()
    r = r.again(flashed=as_saved("K4SWL"))
    assert r.callsign == "K4SWL" and r.erased == [MESSAGES_PAGE] and r.again(flashed=True).callsign == "K4SWL"


@pytest.mark.parametrize("left", [BLANK, b"\x5A" * 28, b"\x1a" * 28, random.Random(1).randbytes(28), as_saved("KF1BER")[:4] + BLANK[:24]],
                         ids=["erased", "one byte", "filled up", "anything", "half of it"])
def test_whatever_the_bootloader_leaves_there(left):
    """That the page is all ones after flashing is a guess: nobody can read it on the radio."""
    assert Radio().edit("KF1BER").off().again(flashed=left).callsign == "KF1BER"


@pytest.mark.parametrize("junk", [BLANK, bytes(28), as_saved("KF1BER")[:4] + struct.pack("<I", 0) + b"KF1BER".ljust(20, b"\0"),
                                  as_saved("KF1BER")[:4] + struct.pack("<I", 20) + b"X" * 20, as_saved("KF1BER")[:4] + BLANK[:24], b"\x5A" * 28,
                                  b"\xAB" + as_saved("KF1BER")[1:], bytes(4) + as_saved("KF1BER")[4:]],
                         ids=["erased", "deleted", "no letters", "too long", "cut off", "one byte", "nearly", "without the sign"])
@pytest.mark.parametrize("page,at", [(1, COPY_OF_V1_149), (2, KEPT)], ids=["V1.149", "now"])
def test_what_is_no_callsign_is_not_taken_for_one(junk, page, at):
    flash = [BLANK, Radio().off().flash[1], ERASED]
    flash[page] = flash[page][:at] + junk + flash[page][at + 28:]
    r = Radio(flash=flash)
    assert r.h.read(RAM, 28) == BLANK and not r.erased and r.words == 0
    assert r.edit("KF1BER").again(flashed=True).callsign == "KF1BER"       # and it is no obstacle


def test_nothing_else_changes():
    """The settings are the same with a callsign and without one."""
    with_one, without = Radio().edit("KF1BER").off(), Radio().off()
    assert with_one.flash[1] == without.flash[1] and without.flash[2] == ERASED
    assert with_one.flash[2] == ERASED[:KEPT] + as_saved("KF1BER") + b"\xff" * 4
