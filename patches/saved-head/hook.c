/* Settings of ours beyond stock's, head unit V1.81. Stock saves its settings when the radio is switched off and after a factory reset: it
 * erases one page of the flash and fills the first 908 of its 2048 bytes. Ours go further up into the same page, so they are as safe
 * as stock's and wear out nothing more.
 *
 * And a copy of the callsign, behind them. Stock keeps it alone in the page 0x0803d800, and the bootloader erases that with the old firmware:
 * everything below 0x0803e000. So after flashing it is written back from here. */
#include "../direct.h"
#include "../saved.h"

#define PLACE ((const volatile unsigned *)0x0803e400)
int flash_word(const volatile void *, unsigned) AT(0x080054f9);
void flash_lock(void) AT(0x0800541d);
void next_table(void **, int *) AT(0x0800df85);               /* what stock reads next, and how many words */

enum { FIRST = sizeof(struct saved) / 4, WORDS = FIRST + sizeof(struct newer) / 4 };
_Static_assert(sizeof(struct saved) % 4 == 0 && sizeof(struct newer) % 4 == 0 && 4 * WORDS <= 0x400, "whole words, up to the end of the page");

#define CALLSIGN ((volatile unsigned *)0x2000587c)            /* 0xaa if there is one, how long it is, and its letters. 0: deleted. All 1: flash that was erased */
#define COPY (PLACE + WORDS)
enum { CALLSIGN_WORDS = 7, ONE = 0xaa, MOST_LETTERS = 19 };
void save_callsign(void) AT(0x0800fed5);                      /* erases its page and writes it */
void save_settings(void) AT(0x0800ff45);                      /* and at the end of that comes save_ours() */
_Static_assert(4 * (WORDS + CALLSIGN_WORDS) <= 0x400, "up to the end of the page");

static volatile unsigned *ours(int i) { return i < FIRST ? (volatile unsigned *)SAVED + i : (volatile unsigned *)NEWER + i - FIRST; }

void save_ours(void)                                          /* stock's are written, and the flash is still open */
{
    for (int i = 0; i < WORDS; i++)
        flash_word(PLACE + i, *ours(i));
    for (int i = 0; i < CALLSIGN_WORDS; i++)
        flash_word(COPY + i, CALLSIGN[i]);
    flash_lock();
}

void load_ours(void **table, int *words)                      /* stock's first 96 bytes have been read, and checked */
{
    for (int i = 0; i < WORDS; i++)
        *ours(i) = PLACE[i];
    next_table(table, words);
}

static __attribute__((used)) void bring_back(void)
{
    if (CALLSIGN[0] != ~0u || COPY[0] != ONE || COPY[1] - 1 >= MOST_LETTERS)
        return;
    for (int i = 0; i < CALLSIGN_WORDS; i++)
        CALLSIGN[i] = COPY[i];
    save_callsign();                                          /* stock's editor reads it from there */
}

/* The end of loading everything at power-on: the last two words of the callsign, and back. */
__attribute__((naked)) void callsign_is_read(void) { __asm__("strd r1, r2, [r3, #20]\n bl bring_back\n pop {r4, pc}"); }

void callsign_is_edited(void)                                 /* replaces the call that saves it, so the copy does not wait until the radio is switched off */
{
    save_callsign();
    save_settings();
}
