/* TUNE, head unit V1.81. Stock waits for a whole second before it looks whether the main unit has finished. tuner-main often needs less than a
 * fifth of that. And stock never says how it went, and that there is no match it does not know, as its own search always has one. Here a window
 * says it for 2.5 s: matched, and the SWR, which the main unit has worked out, since its sensors see nothing of a good match. */
#include "../define.h"

#define STATE (*(const volatile unsigned *)0x2000567c & 3)    /* second word of the main unit's frame: 1 done, 2 it tunes, 3 it did not work */
enum { DONE = 1, TUNES = 2, FAILED = 3 };
#define MAIN_VERSION (*(const volatile unsigned *)0x2000567c >> 16)           /* in the same word */
#define SWR (*(const volatile unsigned char *)0x2000567a)     /* (SWR - 1) * 14.66, 44 is 4.0 or more. From V1.137 on that of the match, for 3 s */
#define STARTED (*(volatile unsigned char *)0x200098b4)       /* unused, after jack-head's. Only counts while stock's TUNE runs */
#define POPUP_TIME (*(volatile int *)0x200071bc)              /* ticks of half a ms */
#define delay_ms ((void (*)(int))0x0800a465)
#define paint_screen ((void (*)(void))0x0800c171)
#define format ((int (*)(char *, const char *, ...))0x0801baed)
enum { GREEN = 0x00ff00, AMBER = 0x00bfff, RED = 0x4040ff };
int tuner_card(const char *value, const char *below, unsigned colour);        /* cwview-head: 0 = it is the usual screen */

void wait_until_it_tunes(int most)                            /* ms */
{
    STARTED = 0;
    for (int ms = 0; ms < most && !STARTED; ms++) {
        delay_ms(1);
        STARTED = STATE == TUNES;
    }
}

static __attribute__((used)) void tell(void)
{
    unsigned state = STATE, version = MAIN_VERSION, tenths = 10 + (SWR * 100u + 73) / 147;
    int knows = version >= 0x1137 || (version >= 0x200 && version < 0x1000), failed = state == FAILED;
    const char *result = !failed ? "MATCHED" : knows && tenths == 10 ? "NO POWER" : "NO MATCH";
    char swr[16] = "";
    if (!STARTED || (state != DONE && !failed))               /* not started: then it is about an earlier time */
        return;
    if (knows && !(failed && tenths == 10))
        format(swr, tenths < 40 ? failed ? "best SWR %d.%d" : "SWR %d.%d" : "best SWR >4", tenths / 10, tenths % 10);
    if (failed ? tuner_card(result, swr, RED) : tuner_card(*swr ? swr : result, *swr ? result : "", tenths <= 20 ? GREEN : AMBER))
        return;
    paint_screen();                                           /* stock has just asked for all of it again, and that would go over the window */
    if (failed)
        brief_popup("TUNER", result);
    else
        brief_popup(result, *swr ? swr : "OK");
    POPUP_TIME = 5000;
}
__attribute__((naked)) void tuned(void)                       /* the end of stock's TUNE */
{
    __asm__("bl tell\n movs r0, #1\n pop.w {r4, r5, r6, r8, r9, r10, r11, pc}");
}
