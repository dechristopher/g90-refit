/* XIT, head unit V1.81. Holding the dial opens RIT, as in stock; after FUNC it opens XIT, which works the same way.
 * XIT is saved and sent to the main unit in the high half of the RIT word (zoom.h). */
#include "../zoom.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define OFFSETS (*(unsigned *)(SETTINGS + RIT_WORD))
#define FUNC (*(volatile unsigned char *)0x200071a9)          /* FUNC has been pressed */
#define DIAL_FUNCTION (*(int *)0x200071b0)                    /* what the dial does: 0 = tuning, 3 = RIT, 13 is new */
#define DIAL_MS (*(int *)0x200071bc)                          /* until it goes back to tuning */
#define BAND_CHECKED (*(unsigned *)0x200071cc)                /* the dial frequency that was last looked up in the band table */

#define popup ((void (*)(void *, const char *, const char *, ...))0x08009a55)
#define POPUP_CTX ((void *)0x20000224)
#define clamp ((int (*)(int *, int, int, int))0x080117a1)     /* value, change, lowest, highest */
#define func_key ((int (*)(int))0x0800b111)                   /* 1 = toggle FUNC */
#define in_a_band ((int (*)(int))0x0800dd95)

enum { RIT = 3, XIT = 13 };

static int offset_knob(int delta, int which)
{
    int rit = (short)OFFSETS, xit = xit_of(OFFSETS), *value = which == XIT ? &xit : &rit;
    DIAL_FUNCTION = which;
    DIAL_MS = 30000;
    clamp(value, delta, -500, 500);
    OFFSETS = (unsigned)(2 * xit) << 16 | ((unsigned)rit & 0xffff);
    if (which == XIT)
        BAND_CHECKED = 0;                                     /* look again, transmitting may now be out of the band */
    popup(POPUP_CTX, which == XIT ? "XIT" : "RIT", "%d", *value);
    return 0;
}

int xit_knob(int delta) { return offset_knob(delta, XIT); }

int rit_knob(int delta)                                       /* 0: the dial has been held for a second */
{
    if (delta || !FUNC)
        return offset_knob(delta, RIT);
    func_key(1);
    return offset_knob(0, XIT);
}

int may_transmit(int dial) { return in_a_band(dial + xit_of(OFFSETS)); }

/* The stock table of what the dial can do, plus one. */
const struct { unsigned stock[13]; int (*own)(int); } dial_functions = {
    {0x0800affd, 0x0800b519, 0x0800ba6d, 0x0800ab45, 0x0800b34d, 0x0800b419, 0x0800b2a5, 0x0800b091, 0x0800b0d1, 0x0800b615,
     0x0800b73d, 0x0800b8a9, 0x0800b209}, xit_knob};
