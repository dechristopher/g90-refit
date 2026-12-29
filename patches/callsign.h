/* The callsign of the start-up screen. Stock has its editor and keeps it alone in the page 0x0803d800 of the flash. The bootloader erases that
 * together with the old firmware, and so in stock it is gone after every update.
 *
 * So there is a copy at the end of the page with the CW messages. That page is written when a message or the callsign is edited, and never else.
 * V1.149 had the copy behind the settings, and that is not a good place: they are written each time the radio is switched off. And if the DC cable
 * is pulled while the head is running, they are written with what is left of the power, and what comes last may be missing. */
#pragma once
#define CALLSIGN ((volatile unsigned *)0x2000587c)            /* 0xaa if there is one, its length, letters. 0: deleted. All 1: the flash was erased */
#define CALLSIGN_COPY ((const volatile unsigned *)0x0803f7e0) /* the same words */
enum { CALLSIGN_WORDS = 7, IS_CALLED = 0xaa, MOST_LETTERS = 19 };

static inline int is_callsign(const volatile unsigned *c) { return c[0] == IS_CALLED && c[1] - 1 < MOST_LETTERS; }
void keep_callsign(void);                                     /* keyer-head: makes the copy like CALLSIGN */
