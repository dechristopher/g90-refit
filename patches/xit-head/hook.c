/* XIT, head unit V1.81. Holding the dial opens RIT, as in stock; after FUNC it opens XIT, which works the same way.
 * While receiving, an inverted X and the offset are shown where stock shows an inverted R and the offset for RIT.
 * XIT is saved and sent to the main unit in the high half of the RIT word (zoom.h). */
#include "../colours.h"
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

#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR; the painter draws no background here */
#define fill ((void (*)(int, int, int, int))0x080161ed)       /* x0, y0, x1, y1 */
#define go_to ((void (*)(int, int))0x080161c1)
#define print_char ((void (*)(int, int, int))0x08016f55)
#define print_signed ((void (*)(int, int))0x0801536d)         /* value, characters */
#define BOXED_R 0xae                                          /* stock's sign for RIT in this font: a 3 x 5 R cut out of a 5 x 7 box */

enum { RIT = 3, XIT = 13 };

int offset_knob(int delta, int which)                         /* define-head uses it too */
{
    int rit = (short)OFFSETS, xit = xit_of(OFFSETS), *value = which == XIT ? &xit : &rit;
    DIAL_FUNCTION = which;
    DIAL_MS = 30000;
    clamp(value, delta, -500, 500);
    OFFSETS = (unsigned)(2 * xit) << 16 | ((unsigned)rit & 0xffff);
    if (which == XIT)
        BAND_CHECKED = 0;                                     /* look again, transmitting may now be out of the band */
    popup(POPUP_CTX, which == XIT ? "XIT" : "RIT", "%d Hz", *value);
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

__attribute__((weak)) int notch_dial(int delta) { return (void)delta, 0; }                    /* notch-head puts a branch here */

/* The stock table of what the dial can do, plus two. */
const struct { unsigned stock[13]; int (*own[2])(int); } dial_functions = {
    {0x0800affd, 0x0800b519, 0x0800ba6d, 0x0800ab45, 0x0800b34d, 0x0800b419, 0x0800b2a5, 0x0800b091, 0x0800b0d1, 0x0800b615,
     0x0800b73d, 0x0800b8a9, 0x0800b209}, {xit_knob, notch_dial}};

void boxed_x(int x, int y)                                    /* XIT's own sign, because the font has none; usual-head uses it too */
{
    fill(x, y, x + 4, y + 6);
    set_colour(0);
    for (int side = 1; side <= 3; side += 2) {
        fill(x + side, y + 1, x + side, y + 2);
        fill(x + side, y + 4, x + side, y + 5);
    }
    fill(x + 2, y + 3, x + 2, y + 3);
    set_colour(trace_colour());
}

/* One line, ending where stock's ends: R+250, X-300, RX+250 if both are the same, or R+250 X-300. */
void offset_label(void)
{
    int rit = (short)OFFSETS, xit = xit_of(OFFSETS), same = rit == xit;
    if (xit)
        boxed_x(128, 9);
    if (rit)
        print_char(BOXED_R, !xit ? 128 : same ? 122 : 94, 9);
    if (rit && !same)
        print_signed(rit, 4);
    if (xit) {
        go_to(134, 9);
        print_signed(xit, 4);
    }
}

/* Replaces "ldrsh r3,[r4,#0x30]" at 0x08009790, the RIT offset. r3 = 0 makes stock skip its own label. */
__attribute__((naked)) void before_label(void)
{
    __asm__("push {r4, lr}\n bl offset_label\n movs r3, #0\n pop {r4, pc}");
}
