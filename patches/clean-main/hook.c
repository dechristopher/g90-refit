/* Cleaner transmitting, main unit V1.81.
 *
 * CW edges. Stock goes up and down in a straight line of 200 samples, 4.2 ms, and its corners are what the neighbours hear as clicks. Here
 * it is 288 samples, 6 ms, along a curve that starts and ends level. From 10 to 90 % it takes 3.0 ms, stock 3.3. The length of a dit at
 * half its height is the same. Stock's own code goes on counting, in 288 steps now; patch.toml has them.
 *
 * CW power: full from the first dit on (carrier.h). Less than 1 W: milliwatt.h.
 *
 * SSB, also from a computer: a leveller, a look-ahead limiter and a power control that keeps still in pauses (limiter.h). "Clean TX" in the
 * system menu turns these off, and then all is stock's. Stock's protection stays as it is: it takes the drive back within a block, also
 * for a bad match and a low supply. The envelope is never above FULL, and both gains together are 1 at most, as in stock, but for some ms
 * while the gain is found. */
#include "limiter.h"
#include "carrier.h"
#include "../clean.h"
#include "../sidetone.h"
#include "../zoom.h"

#define WORD(off) (*(volatile unsigned *)(0x2000d968 + (off)))                /* last good frame from the head */
#define MUTED (*(volatile int *)0x20003028)                   /* 80 when transmitting starts, and one less in every block, the first too */
#define FIRST 79
#define MODE (*(volatile unsigned char *)0x200001ca)          /* 0 LSB, 1 L-D, 2 USB, 3 U-D; the digital modes are odd */
#define SENT ((float *)0x200056f8)                            /* 32 I and Q that go to the transmitter */
struct control {                                              /* stock's power control. A bad match is in power, a low supply in supply */
    volatile unsigned char working, unused[7];
    volatile float power, unused2[2], wanted, unused3[3], gain, unused4[3], supply, unused5[4], scale, unused6, most;          /* W, dB, dB, ... */
};
#define CONTROL ((struct control *)0x20002010)
_Static_assert(__builtin_offsetof(struct control, gain) == 0x24 && __builtin_offsetof(struct control, supply) == 0x34 &&
               __builtin_offsetof(struct control, scale) == 0x48 && __builtin_offsetof(struct control, most) == 0x50, "as in stock");

#define S ((struct limiter *)0x2002c700)                      /* unused SRAM, after notch-main's. Not cleared at start-up */
#define MAGIC 0x434c4e31u
#define F ((struct finder *)0x2002dc80)                       /* after decoder-main's station finder */
_Static_assert(sizeof(struct finder) <= 0x380, "voice-main has the memory from 0x2002e000 on");
#define MOST 0.971348f                                        /* stock's gain at 0 dB */
#define LOUD 2.5f                                             /* 8 dB into the limiter: about as loud as stock */

#include "milliwatt.h"

static struct limiter *state(void)                            /* for every block that is transmitted */
{
    struct limiter *s = S;
    unsigned word = WORD(ZOOM_WORD) >> SOUND_AT;
    if (s->magic != MAGIC) {
        create(s);
        s->magic = MAGIC;
        begin(s);
    }
    if (MUTED == FIRST && word < NO_MESSAGE)                  /* never in the middle of a transmission */
        s->off = word >> (CLEAN_OFF_AT - SOUND_AT) & 1;
    return s;
}

void speech(void)                                             /* SSB: its I and Q are ready, and stock's power control comes next */
{
    struct limiter *s = state();
    struct control *c = CONTROL;
    c->working = 1;                                           /* the two instructions that were here */
    if (s->off)
        return;
    float wanted = c->wanted < c->most ? c->wanted : c->most, gain, room;
    if (MUTED == FIRST) {
        begin(s);
        gain = guess(s, c->gain, wanted);
        room = s->level > 1 ? s->level : 1;
    } else {
        gain = c->gain + learn(s, c->power * c->supply * c->scale, wanted);
        room = MOST / s->factor;
    }
    c->gain = gain < 0 ? gain : 0;
    limit(s, SENT, MODE & 1 ? 1 : LOUD, room);
    s->busy = 1;
}

static void carrier(int flat)                                 /* CW, once for each block, with the key down or up */
{
    struct finder *f = F;
    struct control *c = CONTROL;
    int first = MUTED == FIRST;
    if (f->magic != MAGIC) {
        for (unsigned *p = (unsigned *)f; p < (unsigned *)(f + 1); p++)
            *p = 0;
        f->magic = MAGIC;
        f->band = -1;
    }
    if (first)
        f->next = band_now();
    float power = c->power * c->supply * c->scale, wanted = c->wanted < c->most ? c->wanted : c->most;
    c->gain = find(f, c->gain, power, wanted, first, flat, f->next, tenths() < 10 ? CAREFUL : UP);
}

/* Replaces "vldr s14, [r5, #0x2c]", where stock is about to raise the gain because there is too little power: s14 is how much of the
 * difference it adds in one block. learn() does that for SSB. No other float register may change. */
__attribute__((naked)) void raise(void)
{
    __asm__("vldr s14, [r5, #0x2c]\n"
            "movw r0, #0xc704\n movt r0, #0x2002\n ldr r0, [r0]\n"                          /* S->busy */
            "cbz r0, 1f\n vsub.f32 s14, s14, s14\n"
            "1: bx lr");
}
_Static_assert(__builtin_offsetof(struct limiter, busy) == 4, "raise() has its address");

void scale(float factor)                                      /* stock's gain, in all modes: no longer in one step from block to block */
{
    struct limiter *s = state();
    int cw = (MODE & 6) == 4, flat = SENT[0] > FLAT && SENT[2 * BLOCK - 2] > FLAT;
    float now = (s->off && !cw) || MUTED == FIRST || s->factor < 0 ? factor : s->factor, step = (factor - now) * (1.0f / BLOCK);
    float less = weaker(), least = 9, top = 0;
    for (float *x = SENT; x < SENT + 2 * BLOCK; x += 2) {
        now += step;
        x[0] *= now * less;
        x[1] *= now * less;
        float size = x[0] * x[0] + x[1] * x[1];
        least = size < least ? size : least;
        top = size > top ? size : top;
    }
    note(low_state(), least, top);
    s->factor = factor;
    s->busy = 0;
    if (cw)
        carrier(flat);
}

/* Replaces the loop that multiplied by s14. After it stock loads every register anew that a function may change. */
__attribute__((naked)) void scaled(void)
{
    __asm__("vmov.f32 s0, s14\n bl scale\n movw r0, #0x9ccf\n movt r0, #0x0800\n bx r0");
}

/* Replaces "vmul.f32 s14, s15, =0.75" at both places that count: s15 is how far it is, 0 to 1, and s14 is what is sent. The curve is
 * 6p^5 - 15p^4 + 10p^3. No other register may change, nor the flags, which the next instruction looks at. */
__attribute__((naked)) void edge(void)
{
    __asm__("vpush {s0}\n"
            "vmov.f32 s14, #6.0\n vmul.f32 s14, s14, s15\n"
            "vmov.f32 s0, #15.0\n vsub.f32 s14, s14, s0\n vmul.f32 s14, s14, s15\n"
            "vmov.f32 s0, #10.0\n vadd.f32 s14, s14, s0\n vmul.f32 s14, s14, s15\n"
            "vmul.f32 s14, s14, s15\n vmul.f32 s14, s14, s15\n"
            "vmov.f32 s0, #0.75\n vmul.f32 s14, s14, s0\n"
            "vpop {s0}\n bx lr");
}
