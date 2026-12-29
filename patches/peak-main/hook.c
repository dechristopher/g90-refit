/* Peak filter, main unit V1.81: in CW, what is not at the CW tone gets quieter, down to a sixth, so that a station can be heard on its own
 * and the others do not vanish. It is in the audio at 12 kHz, after the CW decoder has had its copy and ahead of the AGC and of stock's
 * audio filter.
 *
 * A single second-order band-pass, exactly 1 at the tone, and a sixth of the sound as it was beside it. One section has soft sides and so
 * does not ring as a steep filter of that width would. */
#include "../direct.h"
#include "../peak.h"

#define FRAME ((volatile unsigned char *)0x2000d968)          /* last good frame from the head */
#define WORD(off) (*(volatile unsigned *)(FRAME + (off)))
#define MODE (FRAME[(FRAME[0x36] & 1) * 16 + 9])              /* 4 CW, 5 CWR */
float sine(float) AT(0x08010ee1);
float cosine(float) AT(0x08010f69);
#define RATE 12000.0f
#define PI 3.14159265f
#define REST (1.0f / 6)                                       /* what is left of everything else, -15.6 dB */

struct state {
    unsigned ready, code;                                     /* made for this tone and width, 0 = off */
    float gain, a1, a2, x1, x2, y1, y2;
};
#define S ((struct state *)0x2002cc40)                        /* unused SRAM, after clean-main's. Not cleared at start-up */
#define READY 0x5045414bu

static void make(struct state *s, unsigned code)
{
    unsigned tone = code >> 4;
    float w = 2 * PI / RATE * (float)tone, half = sine(w) * ((float)peak_hz[(code & PEAK_BITS) - 1] / (2 * (float)tone));
    if (!s->code)                                             /* else it goes on from where it is */
        s->x1 = s->x2 = s->y1 = s->y2 = 0;
    s->gain = half / (1 + half);
    s->a1 = -2 * cosine(w) / (1 + half);
    s->a2 = (1 - half) / (1 + half);
    s->code = code;
}

/* By itself, because it needs registers that have to be saved: while the filter is off, which it is for most people, that would be all the work. */
__attribute__((noinline)) static float filtered(struct state *s, unsigned code, float audio)
{
    if (code != s->code)
        make(s, code);
    float out = s->gain * (audio - s->x2) - s->a1 * s->y1 - s->a2 * s->y2;
    s->x2 = s->x1;
    s->x1 = audio;
    s->y2 = s->y1;
    s->y1 = out;
    return out * (1 - REST) + audio * REST;
}

float peak_filter(float audio)                                /* receive interrupt, every 12 kHz sample */
{
    struct state *s = S;
    unsigned bits = FRAME[EXTRA_BYTE] & PEAK_BITS, tone = WORD(0x50) >> 4 & 0xfff;
    unsigned code = (MODE & ~1u) == 4 && bits && tone ? tone << 4 | bits : 0;
    if (s->ready != READY) {
        s->ready = READY;
        s->code = 0;
    }
    if (code)
        return filtered(s, code, audio);
    s->code = 0;
    return audio;
}
