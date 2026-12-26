/* Settings of ours beyond stock's, head unit V1.81. Stock saves its settings when the radio is switched off and after a factory reset: it
 * erases one page of the flash and fills the first 908 of its 2048 bytes. Ours go further up into the same page, so they are as safe
 * as stock's and wear out nothing more. */
#include "../saved.h"

#define PLACE ((const volatile unsigned *)0x0803e400)
#define flash_word ((int (*)(const volatile void *, unsigned))0x080054f9)
#define flash_lock ((void (*)(void))0x0800541d)
#define next_table ((void (*)(void **, int *))0x0800df85)     /* what stock reads next, and how many words */

enum { WORDS = sizeof(struct saved) / 4 };
_Static_assert(sizeof(struct saved) % 4 == 0 && sizeof(struct saved) <= 0x400, "whole words, up to the end of the page");

void save_ours(void)                                          /* stock's are written, and the flash is still open */
{
    for (int i = 0; i < WORDS; i++)
        flash_word(PLACE + i, ((volatile unsigned *)SAVED)[i]);
    flash_lock();
}

void load_ours(void **table, int *words)                      /* stock's first 96 bytes have been read, and checked */
{
    for (int i = 0; i < WORDS; i++)
        ((volatile unsigned *)SAVED)[i] = PLACE[i];
    next_table(table, words);
}
