/* The SWR as a number, above stock's bar for it: "SWR 1.7" while the radio transmits and for 2 s after that, else only "SWR". meter-main has
 * worked it out (it knows the sensors), and CW Focus has a number of its own. */
#include "../milliwatt.h"

#define SWR (*(const volatile unsigned char *)0x2000567a)     /* from the main unit: (SWR - 1) * 14.66, 44 is 4.0 or more */
#define ON_AIR (*(const volatile unsigned char *)0x200071c7)
#define TICKS (*(const volatile unsigned *)0x200055d4)        /* of half a ms */
struct number { unsigned char tenths; unsigned short since; };                /* 0 = only the word is there; when it was last sent, TICKS / 64 */
#define NUMBER ((struct number *)0x200098b6)                  /* unused, after tuner-head's */
_Static_assert(sizeof(struct number) == 4 && 0x200098b6 + 4 <= 0x200098c0, "power-head's memory follows");

#define print ((void (*)(const char *, int, int))0x08016d95)
#define set_font ((void (*)(const void *))0x080153c5)
#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */
#define set_background ((void (*)(unsigned))0x080153dd)
#define fill ((void (*)(int, int, int, int))0x080161ed)       /* x0, y0, x1, y1 */
#define format ((int (*)(char *, const char *, ...))0x0801baed)
#define TINY ((const void *)0x08023788)                       /* 4 pixels a letter */
#define WHITE 0xffffffu
enum { STAYS = 4000 / 64, TOP = 53, MIDDLE = 134, LEFT = 114, RIGHT = 158 };

void swr_word(const char *text, int x, int y)                 /* stock paints all of the screen */
{
    NUMBER->tenths = 0;
    NUMBER->since = (unsigned short)(TICKS / 64 - STAYS);
    print(text, x, y);
}

unsigned swr_number(void)                                     /* once for each frame. Returns the colour that stock sets next */
{
    struct number *n = NUMBER;
    unsigned now = TICKS / 64, tenths = 10 + (SWR * 100u + 73) / 147;
    char room[12];
    if (less_than_1_w())
        tenths = 0;                                           /* there is too little to measure */
    else if (ON_AIR)
        n->since = (unsigned short)now;
    else
        tenths = (unsigned short)(now - n->since) < STAYS ? n->tenths : 0;    /* the last one, or the word alone */
    if (tenths == n->tenths)
        return WHITE;
    n->tenths = (unsigned char)tenths;
    if (tenths >= 40)
        format(room, "SWR >4");
    else
        format(room, tenths ? "SWR %d.%d" : "SWR", tenths / 10, tenths % 10);
    set_background(0);
    set_colour(0);
    fill(LEFT, TOP, RIGHT, TOP + 5);                          /* the box begins below that */
    set_colour(WHITE);
    set_font(TINY);
    print(room, tenths >= 40 ? MIDDLE - 12 : tenths ? MIDDLE - 14 : MIDDLE - 6, TOP);
    return WHITE;
}
