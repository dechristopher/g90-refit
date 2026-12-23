/* The short tone that you hear when you change the CW volume has the pitch of the CW tone, main unit V1.81. Stock always plays 523 Hz.
 * It comes from the same oscillator as the sidetone and is just as loud. Stock's other tunes stay as they are. */
#define SETTINGS ((volatile unsigned char *)0x2000d968)       /* last good frame from the head */
#define CW_TONE (*(volatile unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff)       /* Hz */

struct note { int tenths_of_hz, ms; };                        /* a negative one ends the tune */
struct tune { const struct note *notes; int repeat, unknown; };
#define play ((void (*)(const struct tune *))0x0800f125)      /* the 1 ms timer then reads the notes one by one */
#define NOTES ((struct note *)0x2002c580)                     /* unused SRAM, after settle-main's */

void test_tone(const struct tune *stock)
{
    struct tune tune = *stock;
    NOTES[0].tenths_of_hz = (int)CW_TONE * 10;
    NOTES[0].ms = stock->notes->ms;
    NOTES[1].tenths_of_hz = -1;
    tune.notes = NOTES;
    play(&tune);
}
