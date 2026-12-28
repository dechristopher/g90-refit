/* TUNE, head unit V1.81. Stock waits for a whole second before it looks whether the main unit has finished. tuner-main often needs less than a
 * fifth of that. And stock never says that there is no match, as its own search always has one. */
#include "../define.h"
#include "../tuner.h"

#define STATE (*(const volatile unsigned *)0x2000567c & 3)    /* second word of the main unit's frame: 1 done, 2 it tunes, 3 it did not work */
enum { TUNES = 2, FAILED = 3 };
#define STARTED (*(volatile unsigned char *)0x200098b4)       /* unused, after jack-head's. Only counts while stock's TUNE runs */
#define delay_ms ((void (*)(int))0x0800a465)
#define paint_screen ((void (*)(void))0x0800c171)

void wait_until_it_tunes(int most)                            /* ms */
{
    STARTED = 0;
    for (int ms = 0; ms < most && !STARTED; ms++) {
        delay_ms(1);
        STARTED = STATE == TUNES;
    }
}

void paint_meanwhile(void)                                    /* not over the test page */
{
    if (!TUNER_PAGE_OPEN)
        paint_screen();
}

static __attribute__((used)) void tell(void)
{
    if (!STARTED || STATE != FAILED || TUNER_PAGE_OPEN)       /* not started: then it is about an earlier time. Nothing is sent outside the bands */
        return;
    paint_screen();                                           /* stock has just asked for all of it again, and that would go over the window */
    brief_popup("Tuner", "No match");
}
__attribute__((naked)) void tuned(void)                       /* the end of stock's TUNE */
{
    __asm__("bl tell\n movs r0, #1\n pop.w {r4, r5, r6, r8, r9, r10, r11, pc}");
}
