/* The short tone that you hear when you change the CW volume has the pitch of the CW tone, and changing the CW tone sounds it too, main
 * unit V1.81. Stock always plays 523 Hz, and nothing for a new CW tone. It comes from the same oscillator as the sidetone and is just as
 * loud. Stock's other tunes stay as they are.
 *
 * While the knob turns on, one tone goes on and follows it: starting again for every step would click. While you are sending there is
 * the sidetone to hear, and the end of the test tone would switch that off, so there is none then. */
#include "../direct.h"

#define SETTINGS ((volatile unsigned char *)0x2000d968)       /* last good frame from the head */
#define CW_TONE (*(volatile unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff)       /* Hz */
#define TRANSMITTING (*(volatile unsigned char *)0x20005ae8)
#define SIDETONE (*(volatile unsigned char *)0x2000bc7d)      /* also while a message is keyed into the editor */

struct note { int tenths_of_hz, ms; };                        /* a negative one ends the tune */
struct tune { const struct note *notes; int repeat, unknown; };
void play(const struct tune *) AT(0x0800f125);                /* the 1 ms timer then reads the notes one by one */
struct player { const struct note *notes; int next, ms_left, playing; };
#define PLAYER ((volatile struct player *)0x2000d9c8)
#define OSCILLATOR (*(volatile float *)0x20003020)            /* radians per sample */
#define RADIANS_PER_HZ 1.3089969e-4f                          /* at 48 kHz */
#define NOTES ((struct note *)0x2002c580)                     /* unused SRAM, after settle-main's */
enum { LENGTH = 100 };                                        /* ms, as in stock */

struct seen { char other[0x18]; short rit; int tone; char others[0x37 - 0x20]; unsigned char first; };       /* what the main loop has set */
_Static_assert(__builtin_offsetof(struct seen, tone) == 0x1c && __builtin_offsetof(struct seen, first) == 0x37, "stock's");

static void test_tone(int hz)
{
    if (TRANSMITTING || SIDETONE)
        return;
    PLAYER->ms_left = LENGTH;                                 /* before looking, so that it cannot end in between */
    if (PLAYER->playing && PLAYER->notes == NOTES && PLAYER->next == 1) {
        OSCILLATOR = (float)hz * RADIANS_PER_HZ;
        return;
    }
    NOTES[0].tenths_of_hz = hz * 10;
    NOTES[0].ms = LENGTH;
    NOTES[1].tenths_of_hz = -1;
    struct tune tune = {NOTES, 0, 100};
    play(&tune);
}

void new_volume(void) { test_tone((int)CW_TONE); }

void new_tuning(struct seen *seen, int rit, int tone)         /* the frequency, the mode, RIT or the CW tone has changed */
{
    int old = seen->tone;
    seen->rit = (short)rit;
    seen->tone = tone;
    if (tone != old && !seen->first)                          /* first: until the first settings after power-on are done */
        test_tone(tone);
}

/* Replaces "strh r1,[r4,#0x18]; str r2,[r4,#0x1c]". Stock goes on with what it has in r0 to r3. */
__attribute__((naked)) void store_tuning(void)
{
    __asm__("push {r0-r3, r12, lr}\n mov r0, r4\n bl new_tuning\n pop {r0-r3, r12, pc}");
}
