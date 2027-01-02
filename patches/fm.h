/* FM repeaters on 10 m, shared by both units. Most of them listen 100 kHz below the frequency that they send on, and only open for a low tone (CTCSS)
 * that goes along with the voice. And they expect a deviation of 5 kHz, twice what stock has.
 *
 * The head decides what is done now (fm-head), and says so in a byte of its frame that stock's main unit never reads. But stock's head has the number of
 * the memory channel there. So it is ours only if a bit says so that no older head sets, in the byte for the power below 1 W. An older main unit would
 * not know that bit, and send 1 W instead of less: it never gets one. */
#pragma once
#include "milliwatt.h"
#define FM_BYTE 0x35
#define FM_IS_OURS 0x80                                       /* in MILLIWATT_BYTE */
#define TONE_BITS 63                                          /* 0 = none, else its place in tones[] + 1 */
#define WIDE_FM 0x40
#define SHIFTED 0x80                                          /* it transmits at the dial frequency + SHIFT */
enum { SHIFT = -100000 };

static const unsigned short tones[] = {                       /* in 0.1 Hz: the usual 50 */
    670, 693, 719, 744, 770, 797, 825, 854, 885, 915, 948, 974, 1000, 1035, 1072, 1109, 1148, 1188, 1230, 1273, 1318, 1365, 1413, 1462, 1514,
    1567, 1598, 1622, 1655, 1679, 1713, 1738, 1773, 1799, 1835, 1862, 1899, 1928, 1966, 1995, 2035, 2065, 2107, 2181, 2257, 2291, 2336, 2418, 2503, 2541};
enum { TONES = sizeof tones / sizeof *tones };
_Static_assert(TONES == 50 && TONES < TONE_BITS, "TONE_BITS");

#ifdef __ARM_ARCH_7M__                                        /* the head unit: fm-head's */
#define CALLED_FM (*(volatile unsigned char *)0x200098bb)     /* usual-head's: 1 while the main screen says FM and not NFM. Not cleared at start-up */
unsigned fm_code(void);                                       /* what it sends in that byte. 0 = FM as stock has it */
int shift_now(void);                                          /* from the dial to where it transmits, without XIT: 0 or SHIFT */
const char *fm_sign(char *room);                              /* the same for the scope, up to 15 letters. Empty = nothing to say */
#else
static inline unsigned fm_asked(const volatile unsigned char *frame) { return frame[MILLIWATT_BYTE] & FM_IS_OURS ? frame[FM_BYTE] : 0; }
#endif
