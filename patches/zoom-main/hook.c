/* Fine frequency zoom, main unit V1.81.
 *
 * Stock: 1024 I/Q samples at 48 kHz -> FFT -> 160 pixels of 300 Hz. The S-meter and squelch use that FFT, so it stays as it is.
 * Zoom: the I/Q interrupt also feeds each block through 0-3 halve-the-rate filters into a ring of 1024 samples, and the
 * display routine takes a second FFT of that ring. A bin is then 46.9, 23.4, 11.7 or 5.9 Hz wide. Transmitted samples have a
 * ring of their own, so neither picture has to fill up again when the radio switches over.
 * While receiving with zoom code 0 and RIT 0, the stock code makes the picture.
 *
 * Just after transmitting, the first received samples are useless: the radio is still switching over, for which stock mutes the audio
 * for 53 ms, and stock's DC filter, which has been running on the microphone, empties itself into them, right where the receiver is
 * tuned. They are left out, and the last picture from before stays until there are enough good ones for a new one.
 *
 * The tuner's relays jolt the receiver as well, and that looks like a carrier in the same place. Stock sends them a new word when the tuner
 * goes in or out, and with it in, when the dial gets to another 100 kHz that has a tuning of its own. relays() mutes the receiver then
 * as if it had been transmitting, and the picture waits a little longer, until nothing is left of it even at the narrowest span.
 *
 * Received samples have been through a filter that removes DC, y = x - x' + 0.995 y', and with it 38 Hz to either side: a hole
 * in the picture where the receiver is tuned, one pitch from the dial in CW. pixel() divides that out again. */
#include "../zoom.h"

#define FRAME ((volatile unsigned char *)0x2000d968)          /* last good frame from the head */
#define WORD(off) (*(volatile unsigned *)(FRAME + (off)))
#define RX_BLOCK ((const float *)0x200058fc)                  /* 32 I/Q pairs, new in every interrupt */
#define TX_BLOCK ((const float *)0x200056f8)                  /* the same while transmitting */
#define TX_SCALE 0.001f                                       /* stock: applied to them before the FFT */
#define FFT_BUF ((float *)0x20007c5c)                         /* free between the stock FFT and the end of the routine */
#define WINDOW ((const float *)0x20009c5c)                    /* each of the 1024 values is stored twice */
#define STOCK_AVG ((float *)0x20003030)                       /* averaged magnitudes, kept from one picture to the next */
#define STOCK_BINS ((float *)0x20005c5c)                      /* the same in display order: bin b is STOCK_AVG[512 - b] */
#define MUTED (*(volatile int *)0x20003028)                   /* blocks until stock lets received audio through again */
#define SETTLING (40 * 32)                                    /* samples after that until the last of a jolt has left the DC filter */
#define SETTLING_RELAYS (300 * 32)                            /* 200 ms: the same after the tuner's relays */
#define AFTER_TRANSMITTING 80                                 /* what stock sets MUTED to */
#define TRANSMITTING (*(volatile unsigned char *)0x20005ae8)
#define TUNER 0xc0ffff                                        /* its relays: coils, capacitors, their side, in or out. The rest: band filter */
#define DC_FILTER ((volatile float *)0x20005c4c)              /* x', y' of I, then of Q */
#define cfft ((void (*)(const void *, float *, int, int))0x0800fd91)
#define cfft_1024 ((const void *)0x08029504)
#define cmplx_mag ((void (*)(const float *, float *, unsigned))0x08010d11)

/* Half-band low-pass filters: Kaiser window, every other tap 0, 4 * pairs - 1 taps. The view uses at most 0.4 of the final
 * rate, so only the last stage needs a sharp filter (flat to 0.2 of its input rate, -88 dB from 0.3). The stages before it
 * have to be flat to 0.1 and clean from 0.4. */
#define SHARP 15
#define SOFT 5
#define HISTORY (4 * SHARP - 2)
static const float sharp[SHARP] = {
    0.31674747f, -0.10149227f, 0.056238457f, -0.03560247f, 0.023510844f, -0.015606071f, 0.010199978f, -0.0064686832f,
    0.0039289417f, -0.0022533125f, 0.001198219f, -0.00057488611f, 0.00023718002f, -7.5507995e-05f, 1.2117795e-05f};
static const float soft[SOFT] = {
    0.30296215f, -0.067273618f, 0.016725266f, -0.0024655712f, 5.1770887e-05f};

struct tap {
    unsigned pos;
    int rate, avg_rate;                    /* decimation of the ring, and of avg[]: 1, 2, 4 or 8; avg_rate 0: not worth keeping */
    int fresh;                             /* good samples since the last gap, at the ring's rate; below 0: not good yet */
    float line[3][HISTORY + 32][2];
    float ring[1024][2];
    float avg[1024];
};
struct zoom {
    unsigned magic;
    int transmit;                          /* which tap was fed last */
    int drawn;                             /* which one this picture is made from */
    int shown;                             /* its decimation, 0 = stock */
    float first, step;                     /* display-order bin at the left edge, and bins per pixel */
    struct tap tap[2];                     /* receive, transmit */
    float mag[1024];
    unsigned relays;                       /* what they were told last */
    int jolted;                            /* muted because of them */
};
#define Z ((struct zoom *)0x20018000)      /* unused SRAM: .bss ends at 0x2000db2c, the stack starts at 0x20030000 */
#define MAGIC 0x5a4f4f50                   /* change it with the layout: RAM can survive flashing */
_Static_assert(sizeof(struct zoom) < 0x9000, "keep clear of the stack");

struct view { int span; float centre; };   /* centre: the left edge of pixel 80, in Hz from the receiver's */

static struct view view(int transmit)      /* zoom.h explains where the dial is */
{
    int zoom = zoom_of(WORD(ZOOM_WORD) & ZOOM_BITS), dial = dial_offset(FRAME[(FRAME[0x36] & 1) * 16 + 9], WORD(0x50) >> 4 & 0xfff);
    int seen = transmit ? -xit_of(WORD(RIT_WORD)) : dial - (short)WORD(RIT_WORD);            /* the dial, from the receiver's centre */
    struct view v = {span_hz[zoom], 0};
    v.centre = (float)seen - (zoom ? (float)v.span / 320 : (float)dial);
    return v;
}

static int rate_for(struct view v)         /* the filters are flat, and alias free, to 0.4 of the output rate */
{
    float edge = (v.centre < 0 ? -v.centre : v.centre) + (float)v.span / 2;
    return edge > 9600 ? 1 : edge > 4800 ? 2 : edge > 2400 ? 4 : 8;
}

static void halve(float (*line)[2], const float (*in)[2], float (*out)[2], int n, const float *h, int pairs)
{
    int history = 4 * pairs - 2;
    for (int i = 0; i < n; i++) {
        line[history + i][0] = in[i][0];
        line[history + i][1] = in[i][1];
    }
    for (int i = 0; i < n; i += 2) {
        const float *before = line[i + 2 * pairs - 2], *after = line[i + 2 * pairs];
        float re = 0.5f * before[2], im = 0.5f * before[3];
        for (int k = 0; k < pairs; k++, before -= 4, after += 4) {
            re += h[k] * (before[0] + after[0]);
            im += h[k] * (before[1] + after[1]);
        }
        out[i / 2][0] = re;
        out[i / 2][1] = im;
    }
    for (int i = 0; i < history; i++) {
        line[i][0] = line[n + i][0];
        line[i][1] = line[n + i][1];
    }
}

static void feed(int transmit)             /* I/Q interrupt, every 667 us */
{
    struct zoom *z = Z;
    if (z->magic != MAGIC) {
        for (unsigned *p = (unsigned *)z; p < (unsigned *)(z + 1); p++)
            *p = 0;
        z->magic = MAGIC;
    }
    struct tap *t = &z->tap[transmit];
    int rate = rate_for(view(transmit)), n = 32;
    z->transmit = transmit;
    if (t->rate != rate) {
        for (float *p = &t->line[0][0][0]; p < &t->avg[0]; p++)
            *p = 0;
        t->pos = 0;
        t->fresh = 0;
        t->rate = rate;
    }
    if (!transmit && MUTED) {
        if (MUTED > 40)                    /* of 80. Emptying it is a small jolt too, which needs the rest to die away */
            DC_FILTER[1] = DC_FILTER[3] = 0;
        t->fresh = -(z->jolted ? SETTLING_RELAYS : SETTLING) / rate;
        return;
    }
    z->jolted = 0;
    if (t->fresh < 4096)
        t->fresh += 32 / rate;
    if (rate == 1 && !transmit)            /* the stock FFT will do */
        return;
    float block[16][2];
    const float (*in)[2] = (const float (*)[2])(transmit ? TX_BLOCK : RX_BLOCK), (*from)[2] = rate == 1 ? in : (const float (*)[2])block;
    for (int s = 0; rate > 1; s++, rate /= 2, n /= 2, in = (const float (*)[2])block)
        halve(t->line[s], in, block, n, rate == 2 ? sharp : soft, rate == 2 ? SHARP : SOFT);
    for (int i = 0; i < n; i++, t->pos = (t->pos + 1) & 1023) {
        t->ring[t->pos][0] = from[i][0];
        t->ring[t->pos][1] = from[i][1];
    }
}
void feed_received(void) { feed(0); }
void feed_transmitted(void) { feed(1); }

unsigned long long relays(unsigned word)   /* main loop, before a word goes to them; returns r1 = its first byte */
{
    struct zoom *z = Z;
    if ((z->relays ^ word) & TUNER && !TRANSMITTING) {
        z->jolted = 1;
        if (MUTED < AFTER_TRANSMITTING)
            MUTED = AFTER_TRANSMITTING;
    }
    z->relays = word;
    return (unsigned long long)(word >> 16 & 0xff) << 32;
}

static void spectrum(struct tap *t, float scale)
{
    float *buf = FFT_BUF, *mag = Z->mag;
    unsigned at = t->pos, ave = (WORD(0x30) >> 20 & 15) - 1;  /* the AVE setting, applied the way stock does */
    float a = t->avg_rate == t->rate ? (float)(10 - (int)(ave > 9 ? 9 : ave)) * 0.1f : 1;
    for (int i = 0; i < 1024; i++, at = (at + 1) & 1023) {
        buf[2 * i] = t->ring[at][0] * WINDOW[2 * i] * scale;
        buf[2 * i + 1] = t->ring[at][1] * WINDOW[2 * i] * scale;
    }
    cfft(cfft_1024, buf, 0, 1);
    cmplx_mag(buf, mag, 1024);
    for (int i = 0; i < 1024; i++)
        t->avg[i] = a == 1 ? mag[i] : t->avg[i] + a * (mag[i] - t->avg[i]);
}

static void picture(struct zoom *z)        /* once per spectrum, after the stock FFT has been used */
{
    z->shown = 0;
    if (z->magic != MAGIC)
        return;
    int transmit = z->drawn = z->transmit;
    struct view v = view(transmit);
    struct tap *t = &z->tap[transmit];
    int rate = t->rate, stock = v.span == span_hz[0] && v.centre == 0;
    int full = transmit || t->fresh >= 1024 + 64;             /* a whole buffer, and what is left in the half-band filters */
    if (full || t->avg_rate != rate) {
        if (rate > 1 || (transmit && !stock))
            spectrum(t, transmit ? TX_SCALE : 1);
        else
            for (int i = 0; i < 1024; i++)
                t->avg[i] = STOCK_AVG[i];
        t->avg_rate = full ? rate : 0;
    } else if (rate == 1) {                                   /* undo what stock has just done */
        for (int i = 0; i < 1024; i++) {
            STOCK_AVG[i] = t->avg[i];
            if (i != 512)                                     /* stock never fills display bin 0 */
                STOCK_BINS[(512 - i) & 1023] = t->avg[i];
        }
    }
    if (stock)
        return;
    float bin = 46.875f / (float)rate, pixel = (float)v.span / 160;
    z->step = pixel / bin;
    z->first = 512.5f + (v.centre - 80 * pixel) / bin;        /* bin k covers k .. k+1 on this scale */
    z->shown = rate;
}

/* How much the DC filter took from the noise in a bin, k bins from DC, as a factor. The window (Hann) gives a bin a quarter of the
 * power of each neighbour, which is also why there is something left to restore at DC itself. */
static float restore(int rate, int k)
{
    float power = 0;
    if (k < -64 || k > 64)                                    /* less than 0.05 dB from here on */
        return 1;
    for (int j = -1; j <= 1; j++) {
        float w = (float)(k + j) * (6.2831853f / 1024) / (float)rate;
        power += (j ? 0.25f : 1) * w * w / (w * w + 0.005f * 0.005f);
    }
    float gain = 1.5f / power;
    __asm__("vsqrt.f32 %0, %0" : "+t"(gain));
    return gain;
}

float pixel(int i)                         /* level of pixel i on the stock scale, or -1 for "use the stock code" */
{
    struct zoom *z = Z;
    if (i == 0)
        picture(z);
    if (z->magic != MAGIC || !z->shown)
        return -1;
    float from = z->first + (float)i * z->step, to = from + z->step, sum = 0;
    for (int k = (int)from; (float)k < to; k++) {
        int bin = k < 0 ? 0 : k > 1023 ? 1023 : k;            /* RIT can move a wide view past the end of the FFT */
        float lo = (float)k > from ? (float)k : from, hi = (float)(k + 1) < to ? (float)(k + 1) : to;
        sum += (hi - lo) * z->tap[z->drawn].avg[(512 - bin) & 1023] * (z->drawn ? 1 : restore(z->shown, bin - 512));
    }
    return sum * 6 / z->step;              /* stock adds 6 bins per pixel */
}

/* Replaces "ldrb r6,[r5]; cmp r6,#0" at 0x0800941e. The code there rejoins after a call, so nothing caller-saved is live. */
__attribute__((naked)) void feed_hook(void)
{
    __asm__("push {r4, lr}\n bl feed_received\n ldrb r6, [r5]\n cmp r6, #0\n pop {r4, pc}");
}

/* Replaces "ldrb r7,[r6]; cmp r7,#0" at 0x080091da, the same place in the transmit half. */
__attribute__((naked)) void transmit_hook(void)
{
    __asm__("push {r4, lr}\n bl feed_transmitted\n ldrb r7, [r6]\n cmp r7, #0\n pop {r4, pc}");
}

/* Replaces "vmov s15,r8; vcvt.f32.s32 s0,s15" at 0x080082a4, where r8 is the pixel. A zoomed pixel skips the bin sum. */
__attribute__((naked)) void pixel_hook(void)
{
    __asm__("push {r4, lr}\n mov r0, r8\n bl pixel\n pop {r4, lr}\n"
            "vcmp.f32 s0, #0\n vmrs apsr_nzcv, fpscr\n bmi 1f\n"
            "vmov.f32 s15, s0\n ldr pc, =0x0800826d\n"
            "1: vmov s15, r8\n vcvt.f32.s32 s0, s15\n bx lr\n .ltorg");
}
