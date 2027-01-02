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
 * The end of the jolt can take longer. It is slow, so it looks like a carrier where the receiver is tuned, one pitch from the dial in CW. For a second
 * those few bins keep what they had before the transmission, and the rest of the picture is live. hidden() says which ones.
 *
 * The tuner's relays jolt the receiver as well, and that looks like a carrier in the same place. Stock sends them a new word when the tuner
 * goes in or out, and with it in, when the dial gets to another 100 kHz that has a tuning of its own. relays() mutes the receiver then
 * as if it had been transmitting, and the picture waits a little longer, until nothing is left of it even at the narrowest span.
 *
 * Received samples have been through a filter that removes DC, y = x - x' + 0.995 y', and with it 38 Hz to either side: a hole
 * in the picture where the receiver is tuned, one pitch from the dial in CW. pixel() divides that out again.
 *
 * With "VFO Scroll" (zoom.h) the scope stays at its place while the receiver moves. So what the receiver hears is turned, before the filters
 * by its distance from the scope's middle, and after them by the frequency of that middle. Together that is the frequency the receiver is tuned
 * to: in the ring a station has its own frequency, whatever the receiver and the scope have done since. The ring and the average never have
 * to start again when the dial turns, and stations stay sharp meanwhile. A ring at 12 kHz cannot tell a frequency from those that are 12 kHz
 * from it, but only one of them is ever on the scope.
 *
 * What the filters let through goes along with the scope. A station that has just come in is in the ring for a moment only, which looks like
 * a wide one, so that part of the scope stays empty until all of the ring has heard it. */
#include "../direct.h"
#include "../zoom.h"
#include "../qsk.h"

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
#define HIDE_HZ 40.0f                                         /* to both sides of there, and 3 bins */
#define DOUBTFUL 1500                                         /* blocks, 1 s after that: what is where the receiver is tuned may be the jolt */
#define AFTER_TRANSMITTING STOCKS_MUTE                        /* what stock sets MUTED to */
#define TRANSMITTING (*(volatile unsigned char *)0x20005ae8)
#define TUNER 0xc0ffff                                        /* its relays: coils, capacitors, their side, in or out. The rest: band filter */
#define DC_FILTER ((volatile float *)0x20005c4c)              /* x', y' of I, then of Q */
void cfft(const void *, float *, int, int) AT(0x0800fd91);
#define cfft_1024 ((const void *)0x08029504)
#define PLACE (*(volatile unsigned *)(0x2000d7f0 + PLACE_WORD))               /* in the frame to the head */
void cmplx_mag(const float *, float *, unsigned) AT(0x08010d11);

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

#define PART 64
#define PARTS 32                           /* a ring has 16 */

struct tap {
    unsigned pos;
    int rate, avg_rate;                    /* decimation of the ring, and of avg[]: 1, 2, 4 or 8; avg_rate 0: not worth keeping */
    int fresh;                             /* good samples since the last gap, at the ring's rate; below 0: not good yet */
    float line[3][HISTORY + 32][2];
    float ring[1024][2];
    float avg[1024];
    int placed;                            /* made for a scope at a place. The rest is only for that. Frequencies are in 1/8 Hz: */
    int middle, tuned;                     /* of the scope that the filters are for, and of the receiver */
    unsigned turn_middle, turn_tuned;      /* how far they have turned; 2^32 is once around */
    int filled, still;                     /* samples in the ring, and those since the receiver moved */
    unsigned count;                        /* samples there have been */
    struct band { int from, to; } heard[PARTS], good;         /* what every PART of them had all the time, and what avg[] is good for */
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
    int doubtful;                          /* blocks until the jolt of switching over is gone for good */
    int tuned;                             /* the receiver or the transmitter, in 1/8 Hz */
    int placed;                            /* this picture is for a scope at a place, */
    unsigned base;                         /* and bin 0 of first is this one, counted from 0 Hz */
    struct sent { unsigned place; int left, right; } making, made;            /* PLACE of a picture, and the pixels that it has something for */
};
#define Z ((struct zoom *)0x20018000)      /* unused SRAM: .bss ends at 0x2000db2c, the stack starts at 0x20030000 */
#define MAGIC 0x5a4f4f52                   /* change it with the layout: RAM can survive flashing */
_Static_assert(sizeof(struct zoom) < 0x9000, "keep clear of the stack");

static struct zoom *ours(void)
{
    struct zoom *z = Z;
    if (z->magic != MAGIC) {
        for (unsigned *p = (unsigned *)z; p < (unsigned *)(z + 1); p++)
            *p = 0;
        z->magic = MAGIC;
    }
    return z;
}

void tuned(unsigned low, unsigned high)    /* a double, in Hz */
{
    int exponent = (int)(high >> 20 & 0x7ff) - 1023;
    ours()->tuned = exponent < 0 || exponent > 27 ? 0 : (int)(((high & 0xfffff) << 11 | 1u << 31 | low >> 21) >> (28 - exponent));
}

/* Replaces "ldr r3,[r3,#4]; blx r3" where stock tunes the radio, to receive and to transmit. It has the new frequency when that returns. */
__attribute__((naked)) void tune_hook(void)
{
    __asm__("push {r4, r5, r6, lr}\n vmov r4, r5, d0\n ldr r3, [r3, #4]\n blx r3\n mov r0, r4\n mov r1, r5\n bl tuned\n pop {r4, r5, r6, pc}");
}

struct view { int span; float centre; int middle, place; };                   /* centre: the left edge of pixel 80, in Hz from the receiver's */

static struct view view(int transmit)      /* zoom.h explains where the dial is */
{
    const volatile unsigned char *vfo = FRAME + (FRAME[0x36] & 1) * 16;
    int zoom = zoom_of(WORD(ZOOM_WORD) & ZOOM_BITS), step = step_of(zoom), code = FRAME[SCROLL_BYTE], receiver = Z->tuned;
    struct view v = {span_hz[zoom], 0, 0, 0};
    if (code && receiver) {
        int place = place_of(*(const volatile int *)(vfo + 4), step) + code - SCROLLED, away = receiver - place * step;
        if (place > 0 && (!transmit || (away > -80 * step && away < 80 * step))) {
            v.middle = place * step;       /* never 0, which is Center */
            v.place = place;
            return v;
        }
    }
    int dial = dial_offset(vfo[9], WORD(0x50) >> 4 & 0xfff);
    int seen = transmit ? -xit_of(WORD(RIT_WORD)) : dial - (short)WORD(RIT_WORD);            /* the dial, from the receiver's centre */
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

/* ---- turning, for a scope at a place ---- */

static unsigned turns(int eighths)         /* a frequency, as what it turns by from one sample to the next */
{
    return (unsigned)((float)(eighths % (8 * 48000)) * (4294967296.0f / (8 * 48000)));
}

struct point { float x, y; };
static struct point circle(unsigned angle)                    /* cosine and sine, to 1e-7. Stock's have 2e-5, which adds up here */
{
    unsigned quarter = (angle + (1u << 29)) >> 30;
    float a = (float)(int)(angle - (quarter << 30)) * (3.14159265f / 2147483648.0f), q = a * a;            /* 1/8 of a turn at most */
    float c = 1 - q / 2 * (1 - q / 12 * (1 - q / 30 * (1 - q / 56))), s = a * (1 - q / 6 * (1 - q / 20 * (1 - q / 42)));
    struct point p = quarter & 1 ? (struct point){-s, c} : (struct point){c, s};
    return quarter & 2 ? (struct point){-p.x, -p.y} : p;
}

/* The spectrum that stock gets is mirrored, so to move it up is to turn this way, too. */
static void turn(float (*out)[2], const float (*in)[2], int n, unsigned from, unsigned by)
{
    struct point p = circle(from), d = circle(by);
    float c = p.x, s = p.y, dc = d.x, ds = d.y;
    for (int i = 0; i < n; i++) {
        float re = in[i][0], im = in[i][1], next = c * dc - s * ds;
        out[i][0] = re * c + im * s;
        out[i][1] = im * c - re * s;
        s = s * dc + c * ds;
        c = next;
    }
}

enum { REACH = 8 * 25200, PASSED = 8 * 19200 };               /* of the receiver to both sides, a little more than half of 48 kHz; of the filters */
#define SOFT_DELAY (2 * SOFT - 1)          /* of the filters, in samples of their input */
#define SHARP_DELAY (2 * SHARP - 1)

static void new_middle(struct tap *t, unsigned by)            /* for what is in the filters already */
{
    for (int s = 0, each = 1; 2 * each <= t->rate; s++, each *= 2) {          /* each: samples of the receiver to one of this filter */
        int history = 4 * (2 * each == t->rate ? SHARP : SOFT) - 2;
        turn(t->line[s], (const float (*)[2])t->line[s], history, (unsigned)(-history * each - SOFT_DELAY * (each - 1)) * by, (unsigned)each * by);
    }
}

static struct band both(struct band a, struct band b)
{
    return (struct band){a.from > b.from ? a.from : b.from, a.to < b.to ? a.to : b.to};
}

static void start_again(struct tap *t)
{
    for (float *p = &t->line[0][0][0]; p < &t->avg[0]; p++)
        *p = 0;
    t->pos = 0;
    t->filled = t->still = 0;
    t->count = 0;                          /* at another rate it could step over every PART's first sample from here on */
    for (int i = 0; i < PARTS; i++)        /* until it is full there is nothing better */
        t->heard[i] = (struct band){0, 0x7fffffff};
}

/* The scope or the receiver may have moved. The filters follow the scope in less than 40 ms: a strong station that came in all at once would
 * be seen everywhere on it. */
static void follow(struct tap *t, int transmit, int middle, int now)
{
    int away = middle - t->middle, reach = PASSED / t->rate, most = reach / 64;
    if (away > reach || away < -reach || (transmit && now != t->tuned)) {     /* what is there is far away, or was sent somewhere else */
        start_again(t);
        t->avg_rate = 0;
    } else if (t->rate > 1) {
        middle = away > most ? t->middle + most : away < -most ? t->middle - most : middle;
        if (away)
            new_middle(t, turns(t->middle) - turns(middle));
    }
    t->middle = middle;
    if (t->tuned != now)
        t->still = 0;
    t->tuned = now;
}

static void feed(int transmit)             /* I/Q interrupt, every 667 us */
{
    struct zoom *z = ours();
    struct tap *t = &z->tap[transmit];
    struct view v = view(transmit);
    int rate = rate_for(v), n = 32, placed = v.middle != 0;
    z->transmit = transmit;
    if (t->rate != rate || t->placed != placed) {
        start_again(t);
        t->fresh = 0;
        t->rate = rate;
        if (t->placed != placed)
            t->avg_rate = 0;               /* its bins are others */
        t->placed = placed;
    }
    if (!transmit && settling(MUTED)) {
        if (settling(MUTED) > 40)          /* of 80. Emptying it is a small jolt too, which needs the rest to die away */
            DC_FILTER[1] = DC_FILTER[3] = 0;
        t->fresh = -(z->jolted ? SETTLING_RELAYS : SETTLING) / rate;
        z->doubtful = DOUBTFUL;
        return;
    }
    z->jolted = 0;
    if (!transmit && z->doubtful)
        z->doubtful--;
    if (t->fresh < 4096)
        t->fresh += 32 / rate;
    if (rate == 1 && !transmit && !placed)                    /* the stock FFT will do */
        return;
    float block[32][2];
    const float (*in)[2] = (const float (*)[2])(transmit ? TX_BLOCK : RX_BLOCK), (*from)[2] = in;
    unsigned of_middle = 0, of_tuned = 0;
    if (placed) {
        int now = z->tuned;
        follow(t, transmit, v.middle, now);
        of_middle = rate == 1 ? 0 : turns(t->middle);
        of_tuned = turns(now);
        turn(block, in, 32, t->turn_tuned - t->turn_middle, of_tuned - of_middle);
        in = from = (const float (*)[2])block;
    }
    if (rate > 1)
        from = (const float (*)[2])block;
    for (int s = 0, r = rate; r > 1; s++, r /= 2, n /= 2, in = (const float (*)[2])block)
        halve(t->line[s], in, block, n, r == 2 ? sharp : soft, r == 2 ? SHARP : SOFT);
    if (placed) {
        unsigned late = (unsigned)(rate / 2 * SHARP_DELAY + (rate / 2 - 1) * SOFT_DELAY);                  /* by the filters */
        if (rate > 1)
            turn(block, from, n, t->turn_middle - late * of_middle, (unsigned)rate * of_middle);
        t->turn_middle += 32 * of_middle;
        t->turn_tuned += 32 * of_tuned;
        t->filled = t->filled + n < 1024 ? t->filled + n : 1024;
        t->still = t->still + n < 1024 ? t->still + n : 1024;
        struct band here = {t->tuned - REACH, t->tuned + REACH}, *part = &t->heard[t->count / PART % PARTS];
        if (rate > 1)
            here = both(here, (struct band){t->middle - PASSED / rate, t->middle + PASSED / rate});
        *part = t->count % PART ? both(*part, here) : here;
        t->count += (unsigned)n;
    }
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
            MUTED = QUICK->jolted = AFTER_TRANSMITTING;
    }
    z->relays = word;
    return (unsigned long long)(word >> 16 & 0xff) << 32;
}

/* How much the DC filter took from the noise in a bin, k bins from DC, as a factor. The window (Hann) gives a bin a quarter of the
 * power of each neighbour, which is also why there is something left to restore at DC itself. part: of the samples, if the hole was
 * somewhere else before. */
static float restore(int rate, float k, float part)
{
    float power = 0;
    if (k < -64 || k > 64)                                    /* less than 0.05 dB from here on */
        return 1;
    for (int j = -1; j <= 1; j++) {
        float w = (k + (float)j) * (6.2831853f / 1024) / (float)rate;
        power += (j ? 0.25f : 1) * w * w / (w * w + 0.005f * 0.005f);
    }
    float gain = 1.5f / (part * power + (1 - part) * 1.5f);
    __asm__("vsqrt.f32 %0, %0" : "+t"(gain));
    return gain;
}

/* Is a bin, away bins from where the receiver is tuned, still as it was before the radio transmitted? */
static int hidden(const struct tap *t, int transmit, float away)
{
    float most = 3 + (float)t->rate * (HIDE_HZ / 46.875f);    /* the window makes a carrier 2 bins wide to both sides, and the jolt is not quite one */
    return !transmit && Z->doubtful && t->avg_rate == t->rate && away > -most && away < most;
}

/* Bins of a scope at a place are counted from 0 Hz. bins(): how many there are between a frequency and one nearby, in 1/8 Hz. */
#define BIN 375                                               /* in 1/8 Hz at a rate of 1 */
static float bins(int away, int rate) { return (float)away * (float)rate / BIN; }
static unsigned bin_at(int eighths, int rate) { return (unsigned)eighths * (unsigned)rate / BIN; }             /* up to 67 MHz */

static void spectrum(struct tap *t, float scale, int transmit, int middle, struct band whole)
{
    float *buf = FFT_BUF, *mag = Z->mag, before = 0, all = 0;
    unsigned at = t->pos, ave = (WORD(0x30) >> 20 & 15) - 1;  /* the AVE setting, applied the way stock does */
    float a = t->avg_rate == t->rate ? (float)(10 - (int)(ave > 9 ? 9 : ave)) * 0.1f : 1;
    /* A ring that is not full yet gets a narrower window. A carrier that starts in the middle of a wide one would be seen everywhere. */
    int rate = t->rate, first = t->placed && t->filled >= 32 ? 1024 - t->filled : 0, length = 1024 - first, wide = first ? 1024 * 256 / length : 256;
    scale *= (float)wide / 256;
    for (int i = 0; i < 1024; i++, at = (at + 1) & 1023) {
        float w = i < first ? 0 : WINDOW[2 * ((i - first) * wide / 256)];
        buf[2 * i] = t->ring[at][0] * w * scale;
        buf[2 * i + 1] = t->ring[at][1] * w * scale;
        all += w * w;
        if (i < 1024 - t->still)
            before += w * w;
    }
    cfft(cfft_1024, buf, 0, 1);
    cmplx_mag(buf, mag, 1024);
    if (!t->placed) {
        for (int i = 0; i < 1024; i++)
            if (!hidden(t, transmit, (float)(i < 512 ? i : i - 1024)))
                t->avg[i] = a == 1 ? mag[i] : t->avg[i] + a * (mag[i] - t->avg[i]);
        return;
    }
    unsigned base = bin_at(middle, rate);
    float over = bins((int)((unsigned)middle * (unsigned)rate % BIN), 1), hole = bins(t->tuned - middle, rate) + over;
    float from = bins(t->good.from - middle, rate) + over - 1, to = bins(t->good.to - middle, rate) + over + 1;      /* are in avg[] */
    for (int i = -512; i < 512; i++) {
        unsigned bin = -(base + (unsigned)i) & 1023;
        if (hidden(t, transmit, (float)i - hole) && (float)i >= from && (float)i <= to)
            continue;
        float now = transmit ? mag[bin] : mag[bin] * restore(rate, (float)i - hole, all > 0 ? 1 - before / all : 1);
        t->avg[bin] = (float)i < from || (float)i > to ? now : t->avg[bin] + a * (now - t->avg[bin]);
    }
    t->good = whole;
}

static void drawn_anew(struct tap *t, int full)               /* avg[] is for the ring's rate now, if that had a whole buffer */
{
    if (full && t->avg_rate != t->rate)                       /* there was nothing to keep, so hidden() has nothing to show */
        Z->doubtful = 0;
    t->avg_rate = full ? t->rate : 0;
}

static void picture_at_a_place(struct zoom *z, struct tap *t, struct view v, int full)
{
    int rate = t->rate, step = v.span / 20;
    if (full || t->avg_rate != rate) {
        struct band whole = {v.middle - 81 * step, v.middle + 80 * step};
        for (unsigned i = 0, part = (t->count - 1) / PART; i < 1024 / PART + 2; i++)           /* and what the filters have to settle */
            whole = both(whole, t->heard[(part - i) % PARTS]);
        spectrum(t, z->drawn ? TX_SCALE : 1, z->drawn, v.middle, whole);
        drawn_anew(t, full);
    }
    unsigned base = bin_at(v.middle, rate);
    z->step = bins(step, rate);
    z->first = 1024.5f + bins((int)((unsigned)v.middle * (unsigned)rate % BIN), 1) - 80.5f * z->step;      /* bin k covers k .. k+1 here, too */
    z->base = base - 1024;
    z->shown = rate;
    int first = 80 - (v.middle - t->good.from) / step, last = 80 + (t->good.to - v.middle) / step;
    z->making = (struct sent){place_word(zoom_of(WORD(ZOOM_WORD) & ZOOM_BITS), v.place), first, last};
}

static void undo(const struct tap *t, int i)                  /* what stock has just done */
{
    STOCK_AVG[i] = t->avg[i];
    if (i != 512)                                             /* stock never fills display bin 0 */
        STOCK_BINS[(512 - i) & 1023] = t->avg[i];
}

static void picture(struct zoom *z)        /* once per spectrum, after the stock FFT has been used */
{
    int transmit = z->transmit;
    struct view v = view(transmit);
    struct tap *t = &z->tap[transmit];
    int rate = t->rate, stock = v.span == span_hz[0] && v.centre == 0;
    int full = transmit || t->fresh >= 1024 + 64;             /* a whole buffer, and what is left in the half-band filters */
    if (t->placed != (v.middle != 0))                         /* it has changed this moment: once more what there was */
        return;
    z->shown = 0;
    z->drawn = transmit;
    z->placed = t->placed;
    if (z->placed) {
        picture_at_a_place(z, t, v, full);
        return;
    }
    z->making = (struct sent){0, 0, 160};
    if (full || t->avg_rate != rate) {
        if (rate > 1 || (transmit && !stock))
            spectrum(t, transmit ? TX_SCALE : 1, transmit, 0, t->good);
        else
            for (int i = 0; i < 1024; i++)
                if (hidden(t, transmit, (float)(i < 512 ? i : i - 1024)))
                    undo(t, i);
                else
                    t->avg[i] = STOCK_AVG[i];
        drawn_anew(t, full);
    } else if (rate == 1) {
        for (int i = 0; i < 1024; i++)
            undo(t, i);
    }
    if (stock)
        return;
    float bin = 46.875f / (float)rate, pixel = (float)v.span / 160;
    z->step = pixel / bin;
    z->first = 512.5f + (v.centre - 80 * pixel) / bin;        /* bin k covers k .. k+1 on this scale */
    z->shown = rate;
}

float pixel(int i)                         /* level of pixel i on the stock scale, or -1 for "use the stock code" */
{
    struct zoom *z = Z;
    if (z->magic != MAGIC)
        return -1;
    if (i == 0)
        picture(z);
    if (i == 159)                          /* stock has yet to store this one, and only then the levels go to the head */
        z->made = z->making;
    if (!z->shown)
        return -1;
    const struct tap *t = &z->tap[z->drawn];
    float from = z->first + (float)i * z->step, to = from + z->step, sum = 0;
    for (int k = (int)from; (float)k < to; k++) {
        float lo = (float)k > from ? (float)k : from, hi = (float)(k + 1) < to ? (float)(k + 1) : to;
        if (z->placed) {
            sum += (hi - lo) * t->avg[-(z->base + (unsigned)k) & 1023];
            continue;
        }
        int bin = k < 0 ? 0 : k > 1023 ? 1023 : k;            /* RIT can move a wide view past the end of the FFT */
        sum += (hi - lo) * t->avg[(512 - bin) & 1023] * (z->drawn ? 1 : restore(z->shown, (float)(bin - 512), 1));
    }
    return sum * 6 / z->step;              /* stock adds 6 bins per pixel */
}

__attribute__((naked, weak)) const unsigned short *other_picture(void) { __asm__("movs r0, #0\n bx lr"); }        /* tuner-main puts a branch here */

/* Replaces the call at 0x0800e808 that copies the levels into the frame for the head. It is empty where the receiver does not reach. Not
 * before now, because stock takes the mean of all levels for the noise. */
void send_levels(const unsigned short *from, unsigned short *to, int n)
{
    struct sent s = {0, 0, 160};
    const unsigned short *other = other_picture();
    if (Z->magic == MAGIC)
        s = Z->made;
    for (int i = 0; i < n; i++)
        to[i] = other ? other[i] : i >= s.left && i <= s.right ? from[i] : 0;
    PLACE = s.place;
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
