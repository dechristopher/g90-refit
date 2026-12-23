/* Notch filter, main unit V1.81. It is in the audio at 12 kHz, ahead of the AGC, so a carrier in the notch no longer turns the
 * receiver down, and ahead of the CW decoder. The S-meter and the spectrum are made elsewhere and still show the carrier.
 *
 * Three second-order sections, each with a zero on the unit circle. The zeros are 0.15 widths apart, so that the notch is deep over
 * some width and a carrier need not be hit exactly; the poles are further apart, which makes the sides steep. */
#include "../notch.h"
#include "../zoom.h"

#define WORD(off) (*(volatile unsigned *)(0x2000d968 + (off)))                /* last good frame from the head */
#define cosine ((float (*)(float))0x08010f69)
#define RATE 12000.0f
#define PI 3.14159265f

/* When the dial moves, the frame with the new frequency has the new pitch, too. But a carrier needs 5 ms through the filters of the
 * receiver to get here (emulated), and the receiver a moment to retune. If the notch did not wait for it, a carrier 40 dB stronger than
 * a station would come through for some ms at every step, and the AGC would turn the station down. */
enum { LATE = 66 };                                           /* samples */

struct section { float b1, a1, a2, x1, x2, y1, y2; };
struct state {
    unsigned ready, code, wait;                               /* made for this setting; samples since there is another one */
    float gain;                                               /* 0 = off */
    struct section section[3];
};
#define S ((struct state *)0x2002c600)                        /* unused SRAM, after tone-main's. Not cleared at start-up */
#define READY 0x4e4f5443u

static void make(struct state *s, unsigned code)
{
    float pitch = (float)(2 * (code & NOTCH_PITCH)), width = notch_hz[code >> NOTCH_WIDTH], gain = 1;
    int was_off = !s->gain;
    s->code = code;
    s->gain = 0;
    if (!(code & NOTCH_PITCH))
        return;
    for (int k = 0; k < 3; k++) {
        struct section *t = &s->section[k];
        float side = (float)(k - 1), radius = 1 - PI / RATE * width * (k == 1 ? 1.0f : 0.5f);
        t->b1 = -2 * cosine(2 * PI / RATE * (pitch + side * 0.15f * width));
        t->a1 = -2 * radius * cosine(2 * PI / RATE * (pitch + side * 0.43f * width));
        t->a2 = radius * radius;
        /* no change far away from the notch: at 6 kHz, or at 0 for a high one */
        gain *= pitch < 1500 ? (1 - t->a1 + t->a2) / (2 - t->b1) : (1 + t->a1 + t->a2) / (2 + t->b1);
        if (was_off)                                          /* else it goes on from where it is */
            t->x1 = t->x2 = t->y1 = t->y2 = 0;
    }
    s->gain = gain;
}

float notch(float audio)                                      /* receive interrupt, every 12 kHz sample */
{
    struct state *s = S;
    unsigned word = WORD(ZOOM_WORD), code = word >> NOTCH_AT & NOTCH_BITS;
    if (s->ready != READY) {
        s->ready = READY;
        s->code = s->wait = 0;
        s->gain = 0;
    }
    if (code == s->code || word >> 29)                        /* while a message plays, these bits are its text */
        s->wait = 0;
    else if (++s->wait > LATE)
        make(s, code);
    if (!s->gain)
        return audio;
    for (int k = 0; k < 3; k++) {
        struct section *t = &s->section[k];
        float out = audio + t->b1 * t->x1 + t->x2 - t->a1 * t->y1 - t->a2 * t->y2;
        t->x2 = t->x1;
        t->x1 = audio;
        t->y2 = t->y1;
        t->y1 = out;
        audio = out;
    }
    return audio * s->gain;
}
