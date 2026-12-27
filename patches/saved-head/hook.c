/* Settings of ours beyond stock's, head unit V1.81. Stock saves its settings when the radio is switched off and after a factory reset: it
 * erases one page of the flash and fills the first 908 of its 2048 bytes. Ours go further up into the same page, so they are as safe
 * as stock's and wear out nothing more. */
#include "../saved.h"

#define PLACE ((const volatile unsigned *)0x0803e400)
#define flash_word ((int (*)(const volatile void *, unsigned))0x080054f9)
#define flash_lock ((void (*)(void))0x0800541d)
#define next_table ((void (*)(void **, int *))0x0800df85)     /* what stock reads next, and how many words */

enum { FIRST = sizeof(struct saved) / 4, WORDS = FIRST + sizeof(struct newer) / 4 };
_Static_assert(sizeof(struct saved) % 4 == 0 && sizeof(struct newer) % 4 == 0 && 4 * WORDS <= 0x400, "whole words, up to the end of the page");

static volatile unsigned *ours(int i) { return i < FIRST ? (volatile unsigned *)SAVED + i : (volatile unsigned *)NEWER + i - FIRST; }

void save_ours(void)                                          /* stock's are written, and the flash is still open */
{
    for (int i = 0; i < WORDS; i++)
        flash_word(PLACE + i, *ours(i));
    flash_lock();
}

void load_ours(void **table, int *words)                      /* stock's first 96 bytes have been read, and checked */
{
    for (int i = 0; i < WORDS; i++)
        *ours(i) = PLACE[i];
    next_table(table, words);
}
