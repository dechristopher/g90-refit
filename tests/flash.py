"""The head's flash, as strict as the real one, and with a power supply that can fail."""
from emu import UC_HOOK_CODE

CALLSIGN_PAGE, SETTINGS_PAGE, WORDS_PAGE, MESSAGES_PAGE, MEMORIES_PAGE = range(0x0803D800, 0x08040000, 0x800)
ERASED = b"\xff" * 0x800


class Flash:
    """Watches what the firmware of this head writes: a word has to be erased before, and the flash opened, but not twice. power: so many pages can still be
    erased and words written, None = as many as one likes. Then nothing gets there any more."""

    def __init__(self, head):
        self.head, self.really, self.power, self.open = head, head.write, None, False
        self.erased, self.words = [], 0
        head.write = self.write
        head.u.hook_add(UC_HOOK_CODE, lambda *_: self.opens(True), begin=0x08005404, end=0x08005404)
        head.u.hook_add(UC_HOOK_CODE, lambda *_: self.opens(False), begin=0x0800541C, end=0x0800541C)

    def opens(self, now):
        assert self.open != now, "opened twice" if now else "closed twice"
        self.open = now

    def write(self, at, data):
        page, word = data == ERASED, isinstance(data, int) and CALLSIGN_PAGE <= at < 0x08040000
        if page or word:
            assert self.open, "it is closed"
            assert page or self.power is not None or self.head.word(at) == -1, f"{at:#x} is not erased"
            self.erased += [at] * page
            self.words += word
            if self.power == 0:
                return
            if self.power is not None:
                self.power -= 1
        self.really(at, data)

    def forget(self):
        self.erased, self.words = [], 0

    @property
    def pages(self):
        return {at: self.head.read(at, 0x800) for at in range(CALLSIGN_PAGE, 0x08040000, 0x800)}

    def put(self, pages):
        for at, data in pages.items():
            self.really(at, data)
