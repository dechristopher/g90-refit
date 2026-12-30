"""The head's flash, as strict as the real one, and with a power supply that can fail."""
import random
import struct

from emu import UC_HOOK_CODE

CALLSIGN_PAGE, SETTINGS_PAGE, WORDS_PAGE, MESSAGES_PAGE, MEMORIES_PAGE = range(0x0803D800, 0x08040000, 0x800)
ERASED = b"\xff" * 0x800
CONTROL, LOCKED = 0x40022010, 0x80
WORDS, CHANGES, FIRST = 292, 109, WORDS_PAGE + 4 * 294             # of saved-head: all settings, and then the changes


class Flash:
    """Watches what the firmware of this head writes: a word has to be erased before, and the flash opened, but not twice. power: so many pages can still be
    erased and words written, None = as many as one likes. Then nothing gets there any more. With half a one the last word is only half written, or
    the page only half erased. worn: places where a word does not get to be what it should."""

    def __init__(self, head):
        self.head, self.really, self.power, self.open = head, head.write, None, False
        self.erased, self.words, self.worn = [], 0, set()
        head.write = self.write
        self.really(CONTROL, LOCKED)
        head.u.hook_add(UC_HOOK_CODE, lambda *_: self.opens(True), begin=0x08005404, end=0x08005404)
        head.u.hook_add(UC_HOOK_CODE, lambda *_: self.opens(False), begin=0x0800541C, end=0x0800541C)

    def opens(self, now):
        assert self.open != now, "opened twice" if now else "closed twice"
        self.open = now
        self.really(CONTROL, 0 if now else LOCKED)

    def write(self, at, data):
        page, word = data == ERASED, isinstance(data, int) and CALLSIGN_PAGE <= at < 0x08040000
        if page or word:
            assert self.open, "it is closed"
            assert page or self.power is not None or self.head.word(at) == -1, f"{at:#x} is not erased"
            self.erased += [at] * page
            self.words += word
            if self.power == 0:
                return
            if self.power is not None and self.power < 1:
                old, self.power = self.head.read(at, 0x800 if page else 4), 0
                data = bytes(b | random.randrange(256) for b in old) if page else struct.pack("<H", data & 0xFFFF) + old[2:]
            elif self.power is not None:
                self.power -= 1
            if at in self.worn:
                data ^= 0x00100000
        self.really(at, data)

    def forget(self):
        self.erased, self.words = [], 0

    @property
    def pages(self):
        return {at: self.head.read(at, 0x800) for at in range(CALLSIGN_PAGE, 0x08040000, 0x800)}

    def put(self, pages):
        for at, data in pages.items():
            self.really(at, data)


def total(words):
    out = 0x53415645
    for word in words:
        out = ((out << 5 | out >> 27) & 0xFFFFFFFF) ^ word
    return out


class Saved:
    """What is in the two pages. log: all the words with their changes, or None. page: the number of the entry in stock's page, or None."""

    def __init__(self, pages):
        words = struct.unpack("<512I", pages[WORDS_PAGE])
        self.log = list(words[:WORDS]) if words[WORDS + 1] == total(words[:WORDS + 1]) else None
        self.number, self.used, self.count = words[WORDS] if self.log else None, 0, 0
        for n in range(CHANGES):
            key, word = words[294 + 2 * n:296 + 2 * n]
            if key & word != 0xFFFFFFFF:
                self.used = n + 1
            both = total([key & 0xFFFF, word])
            if self.log and key >> 16 == (both ^ both >> 16) & 0xFFFF and key & 0xFFFF <= WORDS:
                self.count += 1
                if key & 0xFFFF == WORDS:
                    self.number = word
                else:
                    self.log[key & 0xFFFF] = word
        entry = struct.unpack_from("<48I", pages[SETTINGS_PAGE], 0x400)
        self.page = entry[46] if entry[47] == total(entry[:47]) else None

    def part(self, first, count):
        return struct.pack(f"<{count}I", *self.log[first:first + count])


def saved(h):
    """The same for a head that is running."""
    return Saved({at: h.read(at, 0x800) for at in (SETTINGS_PAGE, WORDS_PAGE)})
