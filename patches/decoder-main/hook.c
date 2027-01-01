/* A CW decoder that works on the air, main unit V1.81. decoder.h does the work, on any signal within 100 Hz of the CW tone.
 *
 * Stock's needs the signal within about 20 Hz of the tone, takes a dit to be 80 ms, and compares with the tops of the marks, so
 * 12 or 30 WPM, or noise, are too much for it. Its part of the receive interrupt is skipped. The new one gets the same audio: 12 kHz,
 * before AGC, volume and audio filter. It only collects samples there, and the main loop does the rest, a little in every pass.
 *
 * The same signal tells CW Auto Tune where the nearest station is, up to 500 Hz from the tone (finder.h, station.h).
 *
 * The text goes into the ring that stock's own decoder writes, and on from there as in stock. While we transmit nothing is
 * received, so the decoder is given silence then: that brings out the last letters, before the first ones of our own keying.
 * With break-in off we hear ourselves: the receiver goes on, and a trace of the sidetone gets into it, just where the decoder listens. So it
 * does the same whenever there is a sidetone, and nothing of that gets in. */
#include "../direct.h"

static inline float root(float v)
{
    __asm__("vsqrt.f32 %0, %1" : "=t"(v) : "t"(v));
    return v;
}
float sine(float) AT(0x08010ee1);
float cosine(float) AT(0x08010f69);
static char meaning(unsigned code);
#include "../prosign.h"
#include "../sidetone.h"
#include "../station.h"
#include "../zoom.h"
#include "decoder.h"
#include "finder.h"

#define FRAME ((volatile unsigned char *)0x2000d968)          /* last good frame from the head */
#define WORD(off) (*(volatile unsigned *)(FRAME + (off)))
#define VFO (FRAME + (FRAME[0x36] & 1) * 16)
#define TRANSMITTING (*(volatile unsigned char *)0x20005ae8)  /* the receive interrupt looks here too, to see which half to run */
#define STOCK ((volatile unsigned char *)0x2000bd48)          /* the stock decoder's RAM */
#define RING (STOCK + 0x1740)
#define RING_OUT STOCK[0x17c5]
#define RING_IN STOCK[0x17c6]
#define STOCK_LETTERS ((const char *)0x08017edc)              /* by code, as in morse[]; 0 = unknown */
#define STOCK_CODES 0x76

enum {
    PER_PASS = 4,                                             /* samples. A pass takes far less than 2 ms, except when it draws */
    SILENCE = 640,                                            /* samples until the last letter is out, and the next is a new transmission */
    BACK = 3600,                                              /* 12 kHz samples: it stays shut at least that long */
    OUR_WORDS = 8, SLOWEST = 240,                             /* dits: gaps between our own words are shorter; ms: the longest dit */
};
struct state {
    unsigned tone, edges;                                     /* set up for these */
    unsigned silence;                                         /* samples still to come */
    volatile unsigned idle;                                   /* received since we keyed, at 12 kHz */
    struct front front;
    struct decoder decoder;
};
#define S ((struct state *)0x20021000)                        /* unused SRAM, after zoom-main's. Not cleared at start-up */
_Static_assert(sizeof(struct state) <= 0xb500, "settle-main has the memory after it");

struct search {
    unsigned frequency, offset, mode;                         /* it is for these */
    volatile unsigned answer;                                 /* as in station.h, 0 = not yet */
    struct finder finder;
};
#define SEARCH ((struct search *)0x2002cc80)                  /* unused SRAM, after peak-main's. Not cleared at start-up */
_Static_assert(sizeof(struct search) <= 0x1000, "voice-main has the memory from 0x2002e000 on, and the stack the 7 KB after that");

static char meaning(unsigned code)
{
    char sign = prosign(code);
    if (sign)
        return sign;
    for (unsigned c = 1; c < 64; c++)
        if (morse[c] == code)
            return (char)(' ' + c);
    return code < STOCK_CODES ? STOCK_LETTERS[code] : 0;
}

static void wide(complex z)
{
    if (RECEIVER == OPEN)                                     /* else it is the silence that turn() makes. The station is where it was */
        collect(&SEARCH->finder, z);
}

void heard(float audio)
{
    if (RECEIVER == OPEN)
        received(&S->front, SIDETONE > 0 ? 0 : audio);        /* turn() may see that a little later */
    else
        S->idle++;
}

__attribute__((naked)) float notched(float audio) { __asm__("nop\n bx lr"); }                 /* notch-main puts a branch to its own here */

__attribute__((naked, weak)) float no_whistles(float audio) { __asm__("nop\n bx lr"); }     /* noise-main here: no carriers in SSB */

__attribute__((naked)) float peak(float audio) { __asm__("nop\n bx lr"); }                  /* and peak-main here: only for the ear */

/* Replaces the start of the stock decoder at 0x080098e6: r0 = the sample, and what follows needs r1 = 4 * r2. It then goes on with the
 * sample from sp + 0x30 + r1, on its way to the speaker. */
__attribute__((naked)) void audio_hook(void)
{
    __asm__("push {r2, lr}\n vmov s0, r0\n bl notched\n bl no_whistles\n sub sp, #8\n vstr s0, [sp]\n bl heard\n vldr s0, [sp]\n bl peak\n add sp, #8\n"
            "pop {r2, lr}\n lsls r1, r2, #2\n add r1, sp, r1\n vstr s0, [r1, #0x30]\n lsls r1, r2, #2\n bx lr");
}

static void search(unsigned tone, unsigned edges)             /* main loop */
{
    struct search *s = SEARCH;
    unsigned frequency = *(volatile unsigned *)(VFO + 4), offset = WORD(RIT_WORD) & 0xffff, mode = VFO[9] | tone << 8;
    if (frequency != s->frequency || offset != s->offset || mode != s->mode) {
        s->frequency = frequency;
        s->offset = offset;
        s->mode = mode;
        s->answer = 0;
        begin(&s->finder);
    }
    find(&s->finder, &S->decoder, (float)((edges & 255) + 1) * 50 - (float)tone, (float)((edges >> 8) + 1) * 50 - (float)tone);
    if (s->finder.heard >= SOON)
        s->answer = ANSWER | (s->finder.found ? (unsigned)(s->finder.hz + 1024) << STATION : 0);
}

unsigned station_answer(void) { return RECEIVER ? SEARCH->answer : 0; }              /* keyer-main asks, every ms while the head does */

static int among_our_words(void) { int dit = OWN_DIT; return OWN_REST < OUR_WORDS * (dit < SLOWEST ? dit : SLOWEST); }

void turn(void)                                               /* every pass of the main loop */
{
    struct state *s = S;
    struct front *f = &s->front;
    struct decoder *d = &s->decoder;
    unsigned tone = WORD(0x50) >> 4 & 0xfff, edges = (unsigned)VFO[0xc] << 8 | VFO[0xd];      /* high and low, 50 Hz each, from 50 */
    if (!tone)                                                /* nothing from the head yet */
        return;
    if (!RECEIVER) {
        prepare(d);
        s->tone = 0;
        SEARCH->mode = 0;                                     /* so that it begins */
        SEARCH->answer = 0;                                   /* the timer may ask before it has */
    }
    if (tone != s->tone || d->noise != d->noise) {            /* the second is true for a NaN only */
        RECEIVER = SHUT;
        restart(d, f, (float)tone);
        s->tone = tone;
        s->edges = ~0u;
        s->silence = 0;
        s->idle = 0;
        RECEIVER = OPEN;
    }
    if (edges != s->edges) {
        s->edges = edges;
        allow(d, (float)((edges & 255) + 1) * 50 - (float)tone, (float)((edges >> 8) + 1) * 50 - (float)tone);
    }
    if (TRANSMITTING || SIDETONE > 0) {
        s->idle = 0;
        if (RECEIVER == OPEN) {
            RECEIVER = ENDING;
            s->silence = SILENCE;
            d->text.any = 1;                                  /* a space between our text and the answer */
        }
    } else if (RECEIVER == SHUT && s->idle >= BACK && !among_our_words()) {
        resume(&SEARCH->finder);
        RECEIVER = OPEN;
    }
    search(tone, edges);
    for (int i = 0; i < PER_PASS; i++) {
        if (decode(d, f, RECEIVER != OPEN))
            continue;
        if (RECEIVER != ENDING)
            break;
        if (!s->silence) {
            RECEIVER = SHUT;
            break;
        }
        s->silence--;
        for (int k = 0; k < 24; k++)
            received(f, 0);
    }
    while (d->text.out != d->text.in && ((RING_IN + 1) & 127) != RING_OUT) {
        RING[RING_IN] = (unsigned char)d->text.c[d->text.out % TEXT];
        RING_IN = (RING_IN + 1) & 127;
        d->text.out++;
    }
}

/* Replaces "ldrb.w r3,[fp]" at 0x0800b87e. */
__attribute__((naked)) void turn_hook(void)
{
    __asm__("push {r4, lr}\n bl turn\n ldrb.w r3, [r11]\n pop {r4, pc}");
}
