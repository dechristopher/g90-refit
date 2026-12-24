/* "dit dit" when switching off, main unit V1.81: two letters E, with the pitch of the CW tone and the speed of the keyer, as CW operators
 * end their last contact. It is as loud as the sidetone. The head asks for it if that is chosen as "ON/OFF Beep", and then neither of
 * stock's own tunes is played. */
#include "../extra.h"

#define FRAME ((volatile unsigned char *)0x2000d968)          /* last good frame from the head */
#define CW_TONE (*(volatile unsigned *)(FRAME + 0x50) >> 4 & 0xfff)           /* Hz */
#define DIT (*(volatile float *)0x2000bd30)                   /* ms, of the keyer */
#define save ((void (*)(void))0x0800ea85)
#define delay_ms ((void (*)(int))0x0800dfad)

struct note { int tenths_of_hz, ms; };                        /* 0 Hz is silence; a negative one ends the tune */
struct tune { const struct note *notes; int repeat, unknown; };
#define play ((void (*)(const struct tune *))0x0800f125)      /* the 1 ms timer then reads the notes one by one */
#define NOTES ((struct note *)0x2002c590)                     /* unused SRAM, after tone-main's */

enum { LETTER_SPACE = 3, UNITS = 1 + LETTER_SPACE + 1, SLOWEST = 300, ENOUGH = 900 };        /* dits; ms */

void switch_off(void)                                         /* replaces the call that saves the calibration. Then stock waits for 1 s */
{
    if (FRAME[EXTRA_BYTE] & DIT_DIT) {
        float exact = DIT;
        int dit = exact > 1 && exact < SLOWEST ? (int)(exact + 0.5f) : SLOWEST, hz = (int)CW_TONE * 10;
        const struct tune tune = {NOTES, 0, 100};
        NOTES[0] = (struct note){hz, dit - 1};                /* the timer takes 1 ms more */
        NOTES[1] = (struct note){0, LETTER_SPACE * dit - 1};
        NOTES[2] = NOTES[0];
        NOTES[3] = (struct note){-1, 0};
        play(&tune);
        if (UNITS * dit > ENOUGH)                             /* slower than 6.7 WPM */
            delay_ms(UNITS * dit - ENOUGH);
    }
    save();
}
