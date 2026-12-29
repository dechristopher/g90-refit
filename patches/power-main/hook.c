/* Switching off, main unit V1.81.
 *
 * "dit dit": two letters E, with the pitch of the CW tone and the speed of the keyer, as CW operators end their last contact. It is as loud
 * as the sidetone. The head asks for it if that is chosen as "ON/OFF Beep", and then neither of stock's own tunes is played.
 *
 * The moment of the cut: stock silences the receiver as soon as it hears of it, waits for a second, answers, and cuts the supply of
 * the radio, which one hears. The answer is with the head up to 0.1 s later. If the head asks for TOGETHER, the receiver goes on until the cut
 * (unless there is a tune to hear), the cut comes as soon as the tune is over, and at the moment when the whole answer is on its way. So the
 * head's picture and the sound go at once. The processor itself is not switched off. */
#include "../direct.h"
#include "../extra.h"

#define FRAME ((volatile unsigned char *)0x2000d968)          /* last good frame from the head */
#define CW_TONE (*(volatile unsigned *)(FRAME + 0x50) >> 4 & 0xfff)           /* Hz */
#define TUNE_WANTED (*(volatile unsigned *)(FRAME + 0x28) & 0x8000000)        /* "ON/OFF Beep" is Enable */
#define DIT (*(volatile float *)0x2000bd30)                   /* ms, of the keyer */
#define ANSWER (*(volatile unsigned *)0x2000d7f4)             /* second word of the frame that goes to the head again and again */
#define SWITCHED_OFF 4u
#define SENDING (*(volatile int *)0x2000d74c)                 /* that frame: 0 = goes next, 1 = on its way, 32 ms, 2 = a pause of 50 */
#define PLAYING (*(volatile int *)0x2000d9d4)                 /* a tune */
void amplifier(int, int) AT(0x0800561d);                      /* 2: speaker and phones; dB, below -6 is off */
void save(void) AT(0x0800ea85);
void delay_ms(int) AT(0x0800dfad);

struct note { int tenths_of_hz, ms; };                        /* 0 Hz is silence; a negative one ends the tune */
struct tune { const struct note *notes; int repeat, unknown; };
void play(const struct tune *) AT(0x0800f125);                /* the 1 ms timer then reads the notes one by one */
#define NOTES ((struct note *)0x2002c590)                     /* unused SRAM, after tone-main's */

enum { LETTER_SPACE = 3, UNITS = 1 + LETTER_SPACE + 1, SLOWEST = 300, ENOUGH = 900 };        /* dits; ms */
enum { LONGEST = UNITS * SLOWEST + 100, FRAMES = 300 };       /* ms: a tune, and more than two frames */

static int together(void) { return FRAME[EXTRA_BYTE] & TOGETHER; }
static int something_to_play(void) { return TUNE_WANTED || FRAME[EXTRA_BYTE] & DIT_DIT; }

void silence(int output, int db)                              /* replaces the call for it, before the tune */
{
    if (!together() || something_to_play())
        amplifier(output, db);
}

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

void wait_for_the_cut(int ms)                                 /* replaces that wait. Then stock sets the bit, too, and cuts the supply */
{
    if (!together()) {
        delay_ms(ms);
        return;
    }
    for (int i = 0; i < LONGEST && PLAYING; i++)
        delay_ms(1);
    __asm__ volatile("cpsid i");
    int without = SENDING == 1, left = FRAMES;                /* this one does not say so yet. The next takes 32 ms: the last dit has faded */
    ANSWER |= SWITCHED_OFF;
    __asm__ volatile("cpsie i");
    for (; without && SENDING == 1 && left; left--)
        delay_ms(1);
    for (; SENDING != 1 && left; left--)
        delay_ms(1);
    for (; SENDING == 1 && left; left--)
        delay_ms(1);
    amplifier(2, -7);
}
