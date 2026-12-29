/* The receiver settles at once after transmitting and at power-on, main unit V1.81.
 *
 * Switching over jolts the receiver, for which stock mutes the audio for 53 ms, and for half a second at power-on. But what the
 * jolt does inside the firmware lasts longer than that, and it happens before the AGC, the S-meter and the picture:
 *
 * I/Q correction: stock compares the levels of I and Q in the last 220 ms or so, DC included. After a jolt a thousand times stronger
 * than the noise it takes them for hopelessly unequal, mixes up to ten times I into Q, and needs a second or more to forget it.
 * correct() makes the same estimate without DC, not while the audio is muted, and only lets a loud block count for so much.
 *
 * DC: the rest of the jolt fades slowly, and a step or a slope is heard in a wide filter. clean() takes it out of the audio.
 *
 * AGC: it turns the gain down for the jolt, and in the slow setting holds that for almost a second. It hears everything 10 ms before we
 * do, so the first 13 ms after transmitting are never heard, and clean() replaces them by silence. For a moment after that agc()
 * lets it recover fast, also from a strong station that has stopped meanwhile.
 *
 * S-meter: it is made from the samples with the jolt in them, so it keeps the last reading from before for a moment longer.
 *
 * Power-on: the settings, and with them the first tuning, may only come when the half second is over. Now it starts with them, and
 * then the sound fades in. */
#include "../qsk.h"

#define RAW ((const int *)0x20004198)                         /* 32 I/Q pairs from the converter */
struct balance { int count, samples; float stock[7], mix, scale; };                              /* Q += I * mix, then I *= scale */
#define BALANCE ((volatile struct balance *)0x2000014c)
#define RECEIVED ((float *)0x200057f8)                        /* the same as numbers up to 1, after the correction and the noise blanker */
#define MODE (*(volatile unsigned char *)0x200001ca)
#define CW 4                                                  /* and 5 */
#define FM 6                                                  /* and 7: AM. Their carrier is 100 Hz from the centre, and is needed */
#define HZ_300 0.96f                                          /* corner of no_dc() */
#define HZ_38 0.995f
#define MUTED (*(volatile int *)0x20003028)                   /* blocks until stock lets received audio through again */
#define FREQUENCY (*(volatile unsigned *)0x2000d96c)          /* VFO A in the frame from the head: 0 until there is one */
#define ON_AIR (*(volatile unsigned char *)0x20005ae8)
#define AFTER_TRANSMITTING STOCKS_MUTE                        /* what stock sets MUTED to; the first block sees one less ... */
#define AT_POWER_ON 750                                       /* ... and at power-on */
#define METER (*(volatile signed char *)0x2000d7f0)           /* dB for the S-meter, in the frame to the head */
#define NO_SIGNAL (-128)
#define METER_HOLD 60                                         /* blocks after the mute until it is made from good samples only */
#define LOOK_AHEAD 60                                         /* the AGC knows the audio 15 blocks in advance, so this is on the safe side, ... */
#define NEVER_HEARD 16                                        /* ... and with a shorter mute this is */
#define FADE_IN 256                                           /* samples, 5.3 ms */
#define RECOVERING 190                                        /* blocks after the mute with a fast AGC, 127 ms */

struct agc { float peak, gain, attack; unsigned decay; float target; int unused; unsigned hang, hang_length; };      /* gain in dB */
#define AGC ((volatile struct agc *)0x20002f64)
#define FAST 0x3c03126fu                                      /* decay 0.008 of the way per sample: 2.6 ms. Stock: 10 ms to 0.5 s */

#define FADE_FROM 0.005f                                      /* -46 dB */
#define FADE_STEP 1.00118f                                    /* 3 s to 1 */

struct channel { float x, y, z; };
struct state {
    unsigned magic;
    struct channel raw[2], audio[2];
    float cross, i, q;                                        /* mean of -Q * sign(I), |I|, |Q| */
    int recovering;
    float fade;
    int meter, hold;
};
#define S ((struct state *)0x2002c500)                        /* unused SRAM, after decoder-main's. Not cleared at start-up */
#define MAGIC 0x5e771e01

static float limited(float x, float low, float high) { return x < low ? low : x > high ? high : x; }
static float root(float x) { __asm__("vsqrt.f32 %0, %0" : "+t"(x)); return x; }

/* Two filters y = x - x' + a y'. Where all of a block goes through it, c is a copy on the stack: the compiler keeps that in registers, but would
 * write what is behind a pointer to memory for each sample. That takes twice as long, and the audio interrupt has no time to spare. */
static float no_dc(struct channel *c, float x, float a)
{
    float y = x - c->x + a * c->y;
    c->z = y - c->y + a * c->z;
    c->x = x;
    c->y = y;
    return c->z;
}

void correct(void)                                            /* receiving, every block of 667 us */
{
    struct state *s = S;
    if (s->magic != MAGIC) {
        for (unsigned *p = (unsigned *)s; p < (unsigned *)(s + 1); p++)
            *p = 0;
        s->magic = MAGIC;
        s->fade = 1;
    }
    if (!FREQUENCY)
        MUTED = AT_POWER_ON;
    if (QUICK->jolted)
        QUICK->jolted--;
    int muted = settling(MUTED);
    if (muted > AFTER_TRANSMITTING) {
        s->fade = FADE_FROM;
        s->meter = NO_SIGNAL;
    }
    if (muted)
        s->hold = METER_HOLD;
    if (s->hold > 0) {
        s->hold--;
        METER = s->meter;
    } else {
        s->meter = METER;
    }

    float cross = 0, i = 0, q = 0;
    struct channel raw_i = s->raw[0], raw_q = s->raw[1];
    for (int n = 0; n < 64; n += 2) {
        float a = no_dc(&raw_i, (float)RAW[n] * 0x1p-31f, HZ_300), b = no_dc(&raw_q, (float)RAW[n + 1] * 0x1p-31f, HZ_300);
        cross += a > 0 ? -b : b;
        i += a > 0 ? a : -a;
        q += b > 0 ? b : -b;
    }
    s->raw[0] = raw_i, s->raw[1] = raw_q;
    if (!muted) {
        float most = 8 * 32 * (s->i + s->q) + 1e-5f, weight = 0.003f / 32;
        if (i + q > most)
            weight *= most / (i + q);
        s->cross = 0.997f * s->cross + weight * cross;
        s->i = 0.997f * s->i + weight * i;
        s->q = 0.997f * s->q + weight * q;
    }
    float power = s->q * s->q - s->cross * s->cross, mix = 0, scale = 1;
    if (s->i > 1e-12f && power > 0) {
        mix = limited(s->cross / s->i, -0.25f, 0.25f);
        scale = limited(root(power) / s->i, 0.8f, 1.25f);
    }
    BALANCE->mix = mix;
    BALANCE->scale = scale;
    BALANCE->count = 0;                                       /* stock's own estimate is due after this many samples: never. It would */
    BALANCE->samples = 1 << 30;                               /* already be used for the last sample of the block */
}
__attribute__((naked)) void corrected(void) { __asm__("vcvt.f32.s32 s16, s16, #31\n b correct"); }

void clean(void)                                              /* what the demodulator gets, but not the picture */
{
    struct state *s = S;
    int muted = settling(MUTED), unheard = muted >= LOOK_AHEAD && muted < AFTER_TRANSMITTING && MUTED >= NEVER_HEARD;
    if (MODE >= FM)
        return;
    if (QUICK->jolted > MUTED) {                              /* RX Delay is shorter than stock's: soon it is heard, and the jolt is not over */
        int at = (NEVER_HEARD - 1 - MUTED) * 32;
        for (int n = 0; n < 64; n++) {
            float x = no_dc(&s->audio[n & 1], RECEIVED[n], HZ_38 - (HZ_38 - HZ_300) / STOCKS_MUTE * (float)QUICK->jolted);
            RECEIVED[n] = at + n / 2 < 0 ? 0 : at + n / 2 < FADE_IN ? x * (float)(at + n / 2) / FADE_IN : x;
        }
        return;
    }
    if (unheard) {
        for (int n = 0; n < 2; n++)
            s->audio[n] = (struct channel){RECEIVED[62 + n], 0, 0};
        for (int n = 0; n < 64; n++)
            RECEIVED[n] = 0;
        return;
    }
    struct channel i = s->audio[0], q = s->audio[1];
    for (int n = 0; n < 64; n += 2) {
        RECEIVED[n] = no_dc(&i, RECEIVED[n], HZ_38);
        RECEIVED[n + 1] = no_dc(&q, RECEIVED[n + 1], HZ_38);
    }
    s->audio[0] = i, s->audio[1] = q;
}
__attribute__((naked)) void clean_hook(void)                  /* r3 = the address of a flag that is to be tested */
{
    __asm__("push {r3, lr}\n bl clean\n pop {r3, lr}\n ldrb r3, [r3]\n cmp r3, #0\n bx lr");
}

unsigned long long agc(void)                                  /* before every block that the AGC works on */
{
    struct state *s = S;
    if (settling(MUTED))
        s->recovering = RECOVERING;
    if (s->recovering <= 0)
        return (unsigned long long)AGC->decay << 32 | AGC->hang_length;
    s->recovering--;
    AGC->hang = 0;
    return (unsigned long long)FAST << 32;
}
__attribute__((naked)) void agc_hook(void)                    /* returns s29 = decay, r8 = time to hang after an attack, r6 = the rest of it */
{
    __asm__("push {r4, lr}\n bl agc\n vmov.f32 s29, r1\n mov r8, r0\n ldr.w r6, [r11, #0xf18]\n pop {r4, pc}");
}

/* Replaces "movs r3,#80; movs r1,#0x26", where stock has just seen that it switches over: r3 = blocks until sound is let through. Only what
 * comes after transmitting CW can be shorter. Transmitting starts with 80 as before, which clean-main counts on. */
int mute(void)
{
    int choice = QUICK->config >> RX_DELAY_AT & RX_DELAYS;
    QUICK->jolted = ON_AIR ? 0 : STOCKS_MUTE;
    return ON_AIR || (MODE & ~1) != CW || choice % RX_DELAYS == 0 ? STOCKS_MUTE : rx_delay_ms[choice] * 3 / 2;
}
__attribute__((naked)) void mute_hook(void) { __asm__("push {r0, r2, r4, lr}\n bl mute\n mov r3, r0\n movs r1, #0x26\n pop {r0, r2, r4, pc}"); }

float rise(float now)                                         /* every block until the volume is 1 again */
{
    struct state *s = S;
    float next = now + 0.1f;
    if (s->fade < 1) {
        s->fade *= FADE_STEP;
        if (next > s->fade)
            next = s->fade;
    }
    return next;
}
__attribute__((naked)) void rise_hook(void)                   /* s15 = volume; r0 and r3 are in use */
{
    __asm__("push {r0, r3, r4, lr}\n vmov.f32 s0, s15\n bl rise\n vmov.f32 s15, s0\n pop {r0, r3, r4, pc}");
}
