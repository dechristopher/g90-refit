#pragma once
/* A voice message in the flash of the main unit: voice-main writes it, and comm-main sends it to a computer. Each has a sector of 128 KB in the upper
 * half of the flash, far behind the firmware. */
#include "voice.h"

#define MAGIC 0x564f4943u
enum { RATE = 8000, MOST = VOICE_SECONDS * RATE };            /* samples a second, and in all. Two of them are a byte: IMA ADPCM */

struct sector { unsigned magic; int samples, loudest; unsigned sum, end; unsigned char sound[]; };
#define SECTOR(n) ((struct sector *)(0x08080000 + 0x20000 * (n)))              /* numbers 8 to 11 of the chip's 12 */
#define SECTOR_WORDS 0x8000
_Static_assert(sizeof(struct sector) + MOST / 2 <= 4 * SECTOR_WORDS, "one message, one sector");

static inline int stored(int n)                               /* samples; 0 = there is none */
{
    const struct sector *s = SECTOR(n);
    return s->magic == MAGIC && s->end == MAGIC && s->samples > 0 && s->samples <= MOST ? s->samples : 0;
}
static inline int words_of(int samples) { return (samples / 2 + 3) / 4; }
static inline unsigned sum_of(const unsigned *from, int words)                 /* what sum has */
{
    unsigned sum = 0;
    for (int i = 0; i < words; i++)
        sum = (sum << 5 | sum >> 27) ^ from[i];
    return sum;
}
