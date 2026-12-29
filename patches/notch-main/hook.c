/* Notch filter, main unit V1.81. It is in the audio at 12 kHz, ahead of the AGC, so a carrier in the notch no longer turns the
 * receiver down, and ahead of the CW decoder. The S-meter and the spectrum are made elsewhere and still show the carrier.
 *
 * Up to 300 Hz it is for a carrier: three second-order sections, each with a zero on the unit circle. The zeros are 0.15 widths apart, so
 * that the notch is deep over some width and a carrier need not be hit exactly; the poles are further apart, which makes the sides steep.
 *
 * From 500 Hz on it is for a station. That kind would be deep over a third of the width only, so this is an elliptic band stop of four
 * sections: 40 dB over 0.62 of the width, and no more than 0.5 dB beside it. */
#include "../direct.h"
#include "../notch.h"
#include "../zoom.h"

#define WORD(off) (*(volatile unsigned *)(0x2000d968 + (off)))                /* last good frame from the head */
float cosine(float) AT(0x08010f69);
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
    int sections;
    struct section section[4];
};
#define S ((struct state *)0x2002c600)                        /* unused SRAM, after tone-main's. Not cleared at start-up */
#define READY 0x4e4f5432u
_Static_assert(sizeof(struct state) <= 0x100, "clean-main has the memory after it");

static float root(float x) { __asm__("vsqrt.f32 %0, %0" : "+t"(x)); return x; }

/* The wide filter is a low-pass filter of which the frequency S is replaced by beta (1 - z^-2) / (1 - 2 alpha z^-1 + z^-2). That is infinite
 * at the middle of the band and has the size 1 at both of its edges. So each pole or zero S = u + iv of the low-pass filter becomes two
 * pairs of the wide filter: z, one on either side of the middle, and its mirror image. */
struct band { float alpha, beta; };
struct pair { float sum, product; };                          /* of z and its mirror image */

static struct pair at(struct band b, float u, float v, float side)
{
    float m = b.alpha * b.alpha - 1, re = (u * u - v * v) * m + b.beta * b.beta, im = 2 * u * v * m, size = root(re * re + im * im);
    float x = b.alpha * u + side * root((size + re) / 2), y = b.alpha * v + side * (size > re ? root((size - re) / 2) : 0);
    float down = (u - b.beta) * (u - b.beta) + v * v;         /* z = (x + iy) / (u - beta + iv) */
    return (struct pair){2 * (x * (u - b.beta) + y * v) / down, (x * x + y * y) / down};
}

static void wide(struct section *t, float pitch, float width)
{
    static const struct { float u, v, zero; } low_pass[] = {  /* elliptic, 0.5 dB and 44 dB; 3 dB at S = 1 */
        {-0.133545046f, 0.949703589f, 1.77651904f}, {-0.416658004f, 0.443756063f, 4.01955353f}};
    float low = pitch - width / 2, high = pitch + width / 2;  /* neither 0 Hz nor 6 kHz can be inside: S is 0 there */
    low = low < 30 ? 30 : low;
    high = high > 5900 ? 5900 : high;
    float half = cosine(PI / RATE * (high - low));
    struct band b = {cosine(PI / RATE * (high + low)) / half, root(1 - half * half) / half};
    for (int k = 0; k < 4; k++, t++) {
        float side = k & 1 ? 1 : -1;
        struct pair pole = at(b, low_pass[k / 2].u, low_pass[k / 2].v, side);
        t->b1 = -at(b, 0, low_pass[k / 2].zero, side).sum;    /* the product is 1 */
        t->a1 = -pole.sum;
        t->a2 = pole.product;
    }
}

static void narrow(struct section *t, float pitch, float width)
{
    for (int k = 0; k < 3; k++, t++) {
        float side = (float)(k - 1), radius = 1 - PI / RATE * width * (k == 1 ? 1.0f : 0.5f);
        t->b1 = -2 * cosine(2 * PI / RATE * (pitch + side * 0.15f * width));
        t->a1 = -2 * radius * cosine(2 * PI / RATE * (pitch + side * 0.43f * width));
        t->a2 = radius * radius;
    }
}

static void make(struct state *s, unsigned code)
{
    float pitch = (float)(2 * (code & NOTCH_PITCH)), width = notch_hz[code >> NOTCH_WIDTH], gain = 1;
    int running = s->gain ? s->sections : 0;
    s->code = code;
    s->gain = 0;
    if (!(code & NOTCH_PITCH))
        return;
    s->sections = code >> NOTCH_WIDTH < NOTCH_WIDE ? 3 : 4;
    (s->sections == 3 ? narrow : wide)(s->section, pitch, width);
    for (int k = 0; k < s->sections; k++) {
        struct section *t = &s->section[k];
        /* no change far away from the notch: at 6 kHz, or at 0 for a high one */
        gain *= pitch < 1500 ? (1 - t->a1 + t->a2) / (2 - t->b1) : (1 + t->a1 + t->a2) / (2 + t->b1);
        if (k >= running)                                     /* else it goes on from where it is */
            t->x1 = t->x2 = t->y1 = t->y2 = 0;
    }
    s->gain = gain;
}

/* By themselves, because they need registers that have to be saved: while the notch is off, that would be most of the work. */
__attribute__((noinline)) static float filtered(struct state *s, float audio)
{
    for (int k = 0; k < s->sections; k++) {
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
__attribute__((noinline)) static float changed(struct state *s, unsigned code, float audio)
{
    make(s, code);
    return s->gain ? filtered(s, audio) : audio;
}

float notch(float audio)                                      /* receive interrupt, every 12 kHz sample */
{
    struct state *s = S;
    unsigned word = WORD(ZOOM_WORD), code = notch_from_word(word);
    if (s->ready != READY) {
        s->ready = READY;
        s->code = s->wait = 0;
        s->gain = 0;
    }
    if (code == s->code || word >> NOTCH_AWAY)                /* while a message plays, these bits are its text */
        s->wait = 0;
    else if (++s->wait > LATE)
        return changed(s, code, audio);
    return s->gain ? filtered(s, audio) : audio;
}
