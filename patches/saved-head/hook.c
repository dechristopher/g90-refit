/* Settings of ours beyond stock's, head unit V1.81. Stock saves its settings when the radio is switched off and after a factory reset: it
 * erases one page of the flash and fills the first 908 of its 2048 bytes. Ours go further up into the same page, so they are as safe
 * as stock's and wear out nothing more.
 *
 * And the callsign, which comes back here after the head has been flashed (callsign.h). */
#include "../callsign.h"
#include "../direct.h"
#include "../saved.h"

#define PLACE ((const volatile unsigned *)0x0803e400)
int flash_word(const volatile void *, unsigned) AT(0x080054f9);
void flash_lock(void) AT(0x0800541d);
void next_table(void **, int *) AT(0x0800df85);               /* what stock reads next, and how many words */
void save_callsign(void) AT(0x0800fed5);                      /* erases its page and writes it */

enum { FIRST = sizeof(struct saved) / 4, WORDS = FIRST + sizeof(struct newer) / 4 };
_Static_assert(sizeof(struct saved) % 4 == 0 && sizeof(struct newer) % 4 == 0 && 4 * WORDS <= 0x400, "whole words, up to the end of the page");
#define COPY_OF_V1_149 (PLACE + 34)                           /* and of V1.150 */

static volatile unsigned *ours(int i) { return i < FIRST ? (volatile unsigned *)SAVED + i : (volatile unsigned *)NEWER + i - FIRST; }

void save_ours(void)                                          /* stock's are written, and the flash is still open */
{
    for (int i = 0; i < WORDS; i++)
        flash_word(PLACE + i, *ours(i));
    flash_lock();
    if (CALLSIGN[0] == ~0u && is_callsign(CALLSIGN_COPY))              /* only a factory reset can have erased the one and not the other */
        keep_callsign();
}

void load_ours(void **table, int *words)                      /* stock's first 96 bytes have been read, and checked */
{
    for (int i = 0; i < WORDS; i++)
        *ours(i) = PLACE[i];
    next_table(table, words);
}

static int is_kept(void)
{
    if (!is_callsign(CALLSIGN))
        return !is_callsign(CALLSIGN_COPY);
    for (int i = 0; i < CALLSIGN_WORDS; i++)
        if (CALLSIGN_COPY[i] != CALLSIGN[i])
            return 0;
    return 1;
}

/* At power-on. If there is a callsign in stock's page, that one counts: an older firmware may have changed it. */
static __attribute__((used)) void bring_back(void)
{
    if (!is_callsign(CALLSIGN) && CALLSIGN[0]) {              /* it is not there, and nobody has deleted it */
        const volatile unsigned *from = is_callsign(CALLSIGN_COPY) ? CALLSIGN_COPY : COPY_OF_V1_149;
        if (!is_callsign(from))
            return;
        for (int i = 0; i < CALLSIGN_WORDS; i++)
            CALLSIGN[i] = from[i];
        save_callsign();                                      /* stock's editor reads it from there */
    }
    if (!is_kept())
        keep_callsign();
}

/* The end of loading everything at power-on: the last two words of the callsign, and back. */
__attribute__((naked)) void callsign_is_read(void) { __asm__("strd r1, r2, [r3, #20]\n bl bring_back\n pop {r4, pc}"); }

void callsign_is_edited(void)                                 /* replaces the call that saves it */
{
    save_callsign();
    if (!is_kept())
        keep_callsign();
}
