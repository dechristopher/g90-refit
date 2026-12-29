/* Volume, main unit V1.81: makes the cut that volume.h describes. Stock multiplies the received audio by a number that it always
 * sets to 1; that is where the cut goes. The sidetone has a converter channel and an amplifier of its own, so it is not affected.
 *
 * AUX OUT, which only works in the data modes, shares the converter channel with the speaker. There the cut is left out, or the
 * level would depend on the volume. */
#include "../direct.h"
#include "../volume.h"

#define SETTINGS ((const unsigned char *)0x2000d968)          /* last good frame from the head; r8 in the main loop */
#define VOLUME (*(const unsigned *)(SETTINGS + VOLUME_WORD))
#define MODE (SETTINGS[(SETTINGS[0x36] & 1) * 16 + 9])        /* 1 and 3: LSB and USB data */
#define AUDIO (*(volatile float *)0x200001cc)
void amplifier(int, int) AT(0x0800561d);                      /* 2: speaker and phones; dB, below -6 is off */
#define HALF_DB_DOWN 0.94406088f

static int data_mode(void) { return (MODE & ~2) == 1; }

unsigned wanted(void) { return data_mode() ? (VOLUME & 255) | 256 : VOLUME & VOLUME_BITS; }       /* changes when set_volume is due */

/* Replaces "ldrb r3,[r8,#0x30]" where the main loop goes on to compare r3 with, or store it as, the last volume it has set. */
__attribute__((naked)) void read_volume(void) { __asm__("push {r4, lr}\n bl wanted\n mov r3, r0\n pop {r4, pc}"); }

void set_volume(int output)                                   /* stock looks up the gain too, but not from the volume alone now */
{
    int stock = VOLUME & 255;
    float audio = 1;
    for (int cut = data_mode() ? 0 : volume_cut(VOLUME); cut > 0; cut--)
        audio *= HALF_DB_DOWN;
    if (audio < AUDIO)                                        /* on the way from one to the other, be too quiet, not too loud */
        AUDIO = audio;
    amplifier(output, amplifier_db(stock > 28 ? 28 : stock));
    AUDIO = audio;
}
