"""The menus with real keys and knobs: the system menu opens where it was left, and the volume knob works in the menu of User define 2."""
import numpy as np
import pytest
from emu import UC_ARM_REG_R0, UC_HOOK_CODE, Head
from test_keyer import HEAD
from test_volume import EXIT, SAVE, VOL
from test_xit import FUNC_KEY, Desk

NEXT, PREV, FILTER, MW, AB = 0x22, 0x14, 0x102, 0x44, 0x42
CHOICES, STOCK_CHOICE, FLASH, TITLE = 0x20007FD8, 0x20007FEC, 0x0803E800, 0x20008094
OLD = tuple(name for name in HEAD if name != "menu-head")
LINES = 13                                                       # stock's 10 and three of ours


class Menus(Desk):
    """Keys and knobs are set where the interrupts leave them, and the firmware reads them there. A menu does not return until it is
    closed, so what is done in it is a list: a key to press, or (knob, clicks). self.seen has the title and the screen after each."""

    def __init__(self, *patches, choices=0):
        super().__init__(*patches)
        self.todo, self.polls, self.seen = None, 0, []
        self.h.write(CHOICES, choices), self.h.call(0x0800FD6C)
        self.h.u.hook_add(UC_HOOK_CODE, self._poll, begin=0x08012EA4, end=0x08012EA4)
        self.h.u.hook_add(UC_HOOK_CODE, self._opened, begin=0x080108DC, end=0x080108DC)
        self.h.u.hook_add(UC_HOOK_CODE, self._closed, begin=0x08010D04, end=0x08010D04)
        self.h.u.ctl_flush_tb()

    def _opened(self, *_):
        assert self.todo is None, "a menu that nobody expected"
        self.todo, self.polls = [0, *(x for act in self.acts for x in ((act, 0, "look") if isinstance(act, int) else (act, "look")))], 0

    def _closed(self, *_):
        assert self.todo == ["look"], "it closed too early"      # the last key closes it
        self.todo = None

    def _poll(self, uc, *_):
        if self.todo is None or uc.reg_read(UC_ARM_REG_R0) != 2:  # the main dial comes first
            return
        self.polls += 1
        assert self.polls < 4000, "the menu stays open"
        if self.polls % 4 or not self.todo:
            return
        act = self.todo.pop(0)
        if act == "look":
            self.seen.append((self.h.text(TITLE), self.h.lcd.copy()))
        elif isinstance(act, int):
            self.h.write(Head.KEYS, act)
        else:
            self.h.turn(*act)

    def menu(self, key, *acts, func=True):
        self.acts, self.seen, self.polls = acts, [], 0
        if func:
            self.press(FUNC_KEY)
        self.hold(key)
        assert self.polls and self.todo is None, "it did not open"
        return self.seen

    def system(self, *acts):
        return self.menu(FUNC_KEY, *acts, func=False)

    @property
    def choices(self):
        ram, flash = self.h.read(CHOICES, 4), self.h.read(FLASH, 4)
        assert ram == flash
        return tuple(ram[:3])


def line(d):
    """The number of the line that the system menu opens with."""
    (title, _), = d.system(("filter", 0), EXIT)
    return int(title.split(".")[0])


def test_the_system_menu_opens_where_it_was_left():
    d = Menus()
    assert line(d) == 1 == line(d)
    d.system(NEXT, NEXT, NEXT, EXIT)
    assert line(d) == 4 == line(d)
    d.system(NEXT, SAVE)
    assert line(d) == 5
    d.system(*[PREV] * 6, EXIT)                                  # round the corner
    assert line(d) == LINES - 1
    d.system(NEXT, EXIT)
    assert line(d) == LINES
    d.system(NEXT, EXIT)
    assert line(d) == 1


def test_a_line_looks_and_works_as_if_one_had_gone_there():
    d = Menus()
    there = [seen for seen in d.system(*[NEXT] * LINES, EXIT)]
    there = there[-1:] + there[:-1]
    for n, (title, picture) in enumerate(there):
        assert int(title.split(".")[0]) == n + 1
        d = Menus()
        d.system(*[NEXT] * n, EXIT)
        (name, opened), = d.system(("filter", 0), EXIT)
        assert name == title and (opened == picture).all()
        far, near = Menus(), Menus()
        near.system(*[NEXT] * n, EXIT)
        far.system(*[NEXT] * n, ("dial", 1), SAVE), near.system(("dial", 1), SAVE)
        assert far.h.read(FLASH, 39 * 4) == near.h.read(FLASH, 39 * 4)
        assert far.h.read(0x200057EC, 0x60) == near.h.read(0x200057EC, 0x60)


def test_other_menus_do_not_change_the_line():
    d = Menus()
    d.system(NEXT, NEXT, EXIT)
    for key, func in ((FILTER, False), (VOL, True), (MW, True), (AB, True)):
        for last in (EXIT, SAVE):
            d.menu(key, ("filter", 1), last, func=func)
            assert line(d) == 3


def test_it_starts_with_the_first_line_after_power_on():
    d = Menus()
    d.system(NEXT, NEXT, SAVE)
    assert d.h.word(0x20008864) == 2
    first, end = 0x20008854 - 0x200057EC, d.h.read(0x08011864, 4)
    assert first > 0 and int.from_bytes(end, "little") > 0x20008864           # start-up clears it, with the rest


@pytest.mark.parametrize("choices", [0, 3, 5, 13, 0x0102, 0x01030D, 0x070605, 0xFFFFFFFF])
def test_save_in_the_system_menu_keeps_the_other_choices(choices):
    want = tuple(choices.to_bytes(4, "little")[:3])
    for last in (EXIT, SAVE):
        d = Menus(choices=choices)
        assert line(d) == 1 and d.choices == want
        d.system(NEXT, last)
        assert d.choices == want
    if choices in (3, 0x0102):                                   # what was wrong before
        old = Menus(*OLD, choices=choices)
        if choices == 3:
            assert line(old) == 4
        old.system(NEXT, SAVE)
        assert old.choices == ((3, 0, 0) if choices == 3 else (0, 0, 0))


@pytest.mark.parametrize("knob", ["volume", "filter", "dial"])
def test_each_knob_goes_through_the_menu_of_user_define_2(knob):
    d, one_by_one = Menus(choices=0x0403), Menus(choices=0x0403)
    volume = d.h.word(0x2000581C)
    seen = d.menu(VOL, *[(knob, 1)] * 14, *[(knob, -1)] * 14, SAVE)
    names = [picture[48:80].tobytes() for _, picture in seen]
    assert len(set(names)) == 14 and names[13] == names[27] and names[14:27] == names[12::-1]
    assert d.choices == (3, 4, 0) and d.h.word(STOCK_CHOICE) in (0, -1)
    d.menu(VOL, (knob, 1), SAVE), one_by_one.menu(VOL, ("filter", 1), SAVE)
    assert d.choices == one_by_one.choices != (3, 4, 0)
    d.passes(5)
    assert d.h.word(0x2000581C) == volume                        # none of the clicks is left over for the volume


def test_turning_both_knobs():
    d = Menus()
    a, b, c = d.menu(VOL, ("volume", 1), ("filter", 1), ("volume", -1), EXIT)
    assert (a[1] == c[1]).all() and not (a[1] == b[1]).all()
    assert d.choices == (0, 0, 0)


def test_a_press_of_the_volume_knob_saves():
    d, filter_key = Menus(choices=3), Menus(choices=3)
    flags = d.h.word(0x200057EC + 0x24)
    d.menu(VOL, ("volume", 2), VOL), filter_key.menu(VOL, ("volume", 2), FILTER)
    assert d.choices == filter_key.choices != (3, 0, 0)
    d.passes(5)
    assert d.h.word(0x200057EC + 0x24) == flags                  # it does not switch to the phones as well
    assert d.h.read(0x2000885D, 1) == b"\0"
    d.h.spectrum(np.full(160, 3)), filter_key.h.spectrum(np.full(160, 3))
    assert (d.h.lcd == filter_key.h.lcd).all()


def test_the_volume_knob_does_nothing_new_in_the_other_menus():
    """Nothing in the menu, that is: as in stock the clicks count for the volume when it is closed."""
    for key, func in ((FILTER, False), (MW, True), (AB, True), (FUNC_KEY, False)):
        ours, old = Menus(choices=0x040503), Menus(*OLD, choices=3 if key == FUNC_KEY else 0x040503)
        start = [("filter", 0)] if key != FUNC_KEY else [NEXT, PREV]
        seen = ours.menu(key, *start, ("volume", 3), VOL, EXIT, func=func)
        assert (seen[-1][1] == seen[-3][1]).all()
        assert ours.choices == (3, 5, 4)
        if key != FUNC_KEY:                                      # the old one opens with another line
            before = old.menu(key, *start, ("volume", 3), VOL, EXIT, func=func)
            assert all((a[1] == b[1]).all() for a, b in zip(seen, before))
            assert ours.h.read(0x200057EC, 0x60) == old.h.read(0x200057EC, 0x60)
