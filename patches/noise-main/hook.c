/* Noise reduction and automatic notch, main unit V1.81. Both work on the spectrum of the received audio, in steps of 10.7 ms, and share one
 * transform. Switched off, not a bit of the sound changes. Never in the data modes, whose decoders want the noise as it is.
 *
 * Noise reduction: every 47 Hz of the audio get their own volume, the lower, the less they stand out from the noise there.
 * - The noise is what remains when nobody seems to talk or key (Gerkmann and Hendriks, 2012), and at most a bit more than in the quietest
 *   moment of the last second or two. Without that, a weak CW signal would in time be taken for noise itself.
 * - The volume is a Wiener gain, with the signal estimated from what the last step let through (Ephraim and Malah, 1984). That keeps the
 *   rest of the noise even; without it single tones would come and go. Nothing gets quieter than the level that was chosen allows.
 * - It listens ahead of the AGC, where the noise does not change, and works behind it. Ahead of it, the AGC would turn the noise up again.
 *
 * Automatic notch, only in SSB: a whistle is a tone whose phase goes on evenly from step to step, for a quarter of a second. The phase also
 * says what pitch it has, to a fraction of a Hz, so the notch can be deep and narrow. It is ahead of the AGC, where notch-main is, so the
 * whistle no longer turns the receiver down. */
#include "../extra.h"

#define FRAME ((const volatile unsigned char *)0x2000d968)    /* last good frame from the head */
#define VFO (FRAME + 4 + (FRAME[0x36] & 1) * 16)              /* Hz; preamplifier, mode, AGC; high and low edge */
#define MODE (*(const volatile unsigned char *)0x200001ca)
enum { LSB, LSB_DATA, USB, USB_DATA, CW, CWR, AM, FM };
#define MUTED (*(const volatile int *)0x20003028)             /* blocks until received audio is let through, after transmitting */
#define SQUELCHED (*(const volatile unsigned char *)0x20004125)
#define AGC_ON (*(const volatile unsigned char *)0x20002f84)
#define AGC_GAIN (*(const volatile float *)0x20002f68)        /* dB */
#define FIXED_GAIN (*(const float *)0x0800a758)               /* without AGC */
#define BLOCK ((float *)0x20004be8)                           /* 32 samples at 48 kHz, on their way through all of this */

#define audio_filter ((void (*)(float *, float *, float *, int))0x080078bd)
#define cosine ((float (*)(float))0x08010f69)
#define exponential ((float (*)(float))0x080165a5)
struct interpolator { unsigned char by; unsigned short taps; const float *filter; float *last; };
#define interpolate ((void (*)(const struct interpolator *, const float *, float *, int))0x0800fe85)
#define STOCKS_FILTER ((const float *)0x20000320)             /* 36 taps, for the same step from 12 to 48 kHz ahead of the AGC */
#define INTERPOLATED 4.07f                                    /* makes up for its gain */
#define CIRCLE ((const float *)0x08029524)                    /* cosine and sine of k/1024 of a turn */

enum { SIZE = 256, HOP = SIZE / 2, BINS = HOP + 1 /* 3 times 43 */, BLOCK_12K = 8, WHISTLES = 3, TRACKS = 8 };
#define RATE 12000.0f
#define PI 3.14159265f

/* What a block of the interrupt has to do, one thing each, so that none takes long. The first is in the block that completes a frame,
 * and the sound is ready ADD blocks later. */
enum { WINDOW, TRANSFORM, TRANSFORM_2, WATCH, GAINS, GAINS_2, GAINS_3, APPLY, REVERSE, BACK, BACK_2, ADD, LISTEN, IDLE };
enum { DELAY = SIZE + (ADD - 1) * BLOCK_12K };                /* in samples at 12 kHz: 28 ms */
enum { AGC_DELAY = 480, AGC_BLOCKS = (4 * DELAY + 18 - AGC_DELAY + 16) / 32 };              /* stock delays the sound by 10 ms itself */
enum { HEARD_FROM = AGC_DELAY / 32 };                         /* MUTED: what was there before is never heard in stock, and not here either */

struct bin { float noise, likely, smooth, least, newest, clean, gain; };
struct line { float re, im, x, y, power; };                   /* the last step; how it turns from step to step */
struct section { float x1, x2, y1, y2; };
struct track { float hz, now, a, b; short held, missed; struct section section[2]; };        /* a tone; now = what the notch is made for */
struct state {
    unsigned magic, time;                                     /* samples at 12 kHz */
    int step, reduce, seek, age;                              /* for this frame; age = blocks since the noise reduction is on */
    int undisturbed;                                          /* blocks since the last one that was muted */
    int frames, key, filled;
    float mix;                                                /* 0 = stock's sound, 1 = ours */
    float before[SIZE], after[SIZE];                          /* the audio ahead of the automatic notch, and behind the audio filter */
    float z[2 * SIZE], sound[2 * SIZE], last[9 + BLOCK_12K - 1];
    float level[64];                                          /* the gain of the AGC, block by block */
    struct bin bin[BINS];
    struct line line[BINS];
    struct track track[TRACKS];
};
#define S ((struct state *)0x20014800)                        /* unused SRAM, ahead of zoom-main's. Not cleared at start-up */
_Static_assert(sizeof(struct state) <= 0x3800, "zoom-main has the memory from 0x20018000 on");
#define MAGIC 0x4e4f4953u

static float largest(float a, float b) { return a > b ? a : b; }
static float least(float a, float b) { return a < b ? a : b; }
static int reversed(int i) { __asm__("rbit %0, %0" : "+r"(i)); return (int)((unsigned)i >> 24); }

static void clear(void *from, void *to) { for (int *p = from; p < (int *)to; p++) *p = 0; }

/* ---- transform: 256 complex numbers, in bit-reversed order, by e^-i. Radix 4: apart = 1, 4, 16, 64 ---- */

static void pass(float *z, int apart)
{
    int step = 2 * 256 / apart;
    for (int j = 0; j < apart; j++) {
        const float *w = CIRCLE + j * step, *w2 = w + j * step, *w3 = w2 + j * step;
        float c = w[0], s = w[1], c2 = w2[0], s2 = w2[1], c3 = w3[0], s3 = w3[1];
        for (float *a = z + 2 * j; a < z + 2 * SIZE; a += 8 * apart) {
            float *b = a + 2 * apart, *d = b + 2 * apart, *e = d + 2 * apart;
            float bx = b[0] * c2 + b[1] * s2, by = b[1] * c2 - b[0] * s2, dx = d[0] * c + d[1] * s, dy = d[1] * c - d[0] * s;
            float ex = e[0] * c3 + e[1] * s3, ey = e[1] * c3 - e[0] * s3;
            float px = a[0] + bx, py = a[1] + by, qx = a[0] - bx, qy = a[1] - by, rx = dx + ex, ry = dy + ey, tx = dx - ex, ty = dy - ey;
            a[0] = px + rx, a[1] = py + ry;
            b[0] = qx + ty, b[1] = qy - tx;
            d[0] = px - rx, d[1] = py - ry;
            e[0] = qx - ty, e[1] = qy + tx;
        }
    }
}

/* ---- noise reduction ---- */

#define WINDOWED(i) CIRCLE[2 * (2 * (i) + 1) + 1]             /* sine of (i + 1/2) / 256 of half a turn. Twice, that adds up to 1 */
#define PRIOR 31.6f                                           /* how much louder than the noise is somebody who talks: 15 dB */
#define ALPHA 0.95f                                           /* how much the last step counts for the signal */
#define FAINTEST 0.0158f                                      /* -18 dB */
#define BESIDE 0.7f                                           /* the least volume beside a bin that is let through */
#define ABOVE_LEAST 2.5f                                      /* the noise is at most this much more than its quietest moment */
enum { LEARN = 8, MOMENT = 96 };                              /* steps: at the start all of it is noise; to find the quietest moment, 1 to 2 s */

static const struct amount {
    float rest, times;                                        /* what is left of the noise; how much more of it than measured is taken away */
} amounts[] = {{1, 0}, {0.4f, 1}, {0.2f, 1.2f}, {0.08f, 1.6f}};                                 /* 7, 11 and 17 dB */

static float quick_exp(float x)                               /* within 4 %, x > -80 */
{
    union { int i; float f; } u = {.i = (int)(12102203.0f * x) + 1064866805};
    return u.f;
}

static void learn(struct bin *b, float power, int frames)      /* what the noise is */
{
    float noise = b->noise, smooth = b->smooth;
    if (frames < LEARN) {
        noise = frames ? noise + (power - noise) / (float)(frames + 1) : power;
        smooth = frames ? 0.8f * smooth + 0.2f * power : power;
        b->likely = 0.5f;
        b->least = b->newest = smooth;
    } else {
        float is = 1 / (1 + (1 + PRIOR) * quick_exp(-PRIOR / (1 + PRIOR) * least(power / noise, 60)));
        b->likely = 0.9f * b->likely + 0.1f * is;
        if (b->likely > 0.99f && is > 0.99f)                  /* for so long: the noise itself has become louder */
            is = 0.99f;
        noise = 0.8f * noise + 0.2f * (is * noise + (1 - is) * power);
        smooth = 0.8f * smooth + 0.2f * power;
        b->newest = least(b->newest, smooth);
        b->least = least(b->least, smooth);
        noise = least(noise, ABOVE_LEAST * b->least);
        if (frames % MOMENT == 0) {
            b->least = b->newest;
            b->newest = smooth;
        }
    }
    b->smooth = smooth;
    b->noise = noise + 1e-20f;
}

static void estimate(struct bin *b, float power, float times)  /* the volume */
{
    float noise = b->noise * times;
    if (!(noise > 0)) {                                       /* nothing known yet */
        b->clean = 0;
        b->gain = 1;
        return;
    }
    float signal = largest(ALPHA * b->clean + (1 - ALPHA) * largest(power - noise, 0), FAINTEST * noise), gain = signal / (noise + signal);
    b->clean = gain * gain * power;
    b->gain = gain;
}

/* ---- automatic notch ---- */

#define STEADY 0.81f                                          /* square of how much of the power goes on evenly: 0.9 */
#define PEAK 4.0f                                             /* power, against 140 Hz beside it */
#define NOTCH_HZ 50.0f                                        /* between -3 dB, each of two sections */
enum { SURE = 24, GONE = 40, LOWEST = 4, HIGHEST = 109, NEAR = 4, STILL_NEAR = 40 };        /* steps; bins, 190 Hz to 5.1 kHz; Hz */

static float angle(float x, float y)                          /* within 0.005 of atan2(y, x) */
{
    float ax = x < 0 ? -x : x, ay = y < 0 ? -y : y, q = ay > ax ? ax / ay : ay / (ax + 1e-30f), a = q * (0.7854f + 0.273f * (1 - q));
    a = ay > ax ? PI / 2 - a : a;
    a = x < 0 ? PI - a : a;
    return y < 0 ? -a : a;
}

static void heard_tone(struct state *s, float hz, int now)    /* now = it is there now, and not only on average */
{
    struct track *free = 0;
    for (struct track *t = s->track; t < s->track + TRACKS; t++) {
        float off = t->hz > hz ? t->hz - hz : hz - t->hz;
        if (!t->held)
            free = t;
        else if (off < (t->held < SURE ? NEAR : STILL_NEAR)) {
            t->hz = hz;
            if (now || t->held < SURE)
                t->missed = 0;
            if (now && t->held < SURE)
                t->held++;
            return;
        }
    }
    if (free && now) {
        clear(free, free + 1);
        free->hz = hz;
        free->held = 1;
    }
}

static void listen(struct state *s)
{
    for (struct track *t = s->track; t < s->track + TRACKS; t++)
        t->missed++;
    for (int k = LOWEST; k <= HIGHEST; k++) {
        const struct line *l = s->line + k;
        float x = l->x, y = l->y, p = l->power;
        if (p < l[-1].power || p < l[1].power || 2 * p < PEAK * (l[-3].power + l[3].power) || x * x + y * y < STEADY * p * p)
            continue;
        if (k & 1)                                            /* in the middle of a bin the phase goes on by k half turns a step */
            x = -x, y = -y;
        heard_tone(s, RATE / SIZE * (float)k + RATE / HOP / (2 * PI) * angle(x, y), l->re * l->re + l->im * l->im > p / 4);
    }
    int notches = 0;
    for (struct track *t = s->track; t < s->track + TRACKS; t++) {
        if (t->missed > (t->held < SURE ? 0 : GONE))
            t->held = 0;
        if (t->held < SURE || ++notches > WHISTLES)
            t->now = 0;
        else if (t->now - t->hz > 0.2f || t->hz - t->now > 0.2f) {
            float r = 1 - PI * NOTCH_HZ / RATE;
            t->now = t->hz;
            t->b = -2 * cosine(2 * PI / RATE * t->hz);
            t->a = r * r;
        }
    }
}

float without_whistles(float audio)                           /* every sample at 12 kHz, in SSB and CW */
{
    struct state *s = S;
    if (!(FRAME[EXTRA_BYTE] & AUTO_NOTCH) || s->magic != MAGIC || !s->seek)
        return audio;
    s->before[(s->time + (unsigned)s->filled++) % SIZE] = MUTED >= HEARD_FROM ? 0 : audio;
    for (struct track *t = s->track; t < s->track + TRACKS; t++) {
        if (t->now == 0)
            continue;
        float half = (1 + t->a) / 2;
        for (struct section *c = t->section; c < t->section + 2; c++) {        /* 1 at 0 and at 6 kHz, and nothing left of the tone */
            float y = half * (audio + t->b * c->x1 + c->x2 - t->b * c->y1) - t->a * c->y2;
            c->x2 = c->x1, c->x1 = audio;
            c->y2 = c->y1, c->y1 = y;
            audio = y;
        }
    }
    return audio;
}

/* ---- step by step ---- */

static void gains(struct state *s, int from, int end, int known)
{
    float times = amounts[s->reduce].times;
    for (int k = from; k < end; k++) {
        const float *a = s->z + 2 * k, *b = s->z + 2 * (-k & (SIZE - 1));
        float re = 0.5f * (a[1] + b[1]), im = 0.5f * (b[0] - a[0]), power = re * re + im * im;
        if (known)
            learn(s->bin + k, power, s->frames);
        estimate(s->bin + k, power, times);
    }
}

static void watch(struct state *s)                            /* for the automatic notch: how each bin has turned since the last step */
{
    for (int k = 0; k < BINS; k++) {
        const float *a = s->z + 2 * k, *b = s->z + 2 * (-k & (SIZE - 1));
        struct line *l = s->line + k;
        float x = 0.5f * (a[0] + b[0]), y = 0.5f * (a[1] - b[1]), re = l->re, im = l->im;
        l->x += 0.07f * (x * re + y * im - l->x);
        l->y += 0.07f * (y * re - x * im - l->y);
        l->power += 0.07f * (x * x + y * y - l->power);
        l->re = x, l->im = y;
    }
}

static void apply(struct state *s)
{
    float floor = amounts[s->reduce].rest, left = 0, here = s->bin[0].gain;
    for (int k = 0; k < BINS; k++) {
        float *a = s->z + 2 * k, *b = s->z + 2 * (-k & (SIZE - 1)), right = k < BINS - 1 ? s->bin[k + 1].gain : 0;
        float g = (floor + (1 - floor) * largest(here, BESIDE * largest(left, right))) * (0.5f / SIZE);
        float re = g * (a[1] + b[1]), im = g * (b[0] - a[0]);
        a[0] = b[0] = re;                                     /* real sound: both halves are the same, and the way back is the same transform */
        a[1] = -im, b[1] = im;
        left = here, here = right;
    }
}

static void work(struct state *s)
{
    float *z = s->z;
    int known = s->undisturbed >= SIZE / BLOCK_12K;
    if (!s->reduce && s->step >= GAINS && s->step < LISTEN)   /* only the notch: one transform is all it needs */
        s->step = LISTEN;
    switch (s->step) {
    case WINDOW:
        for (int i = 0; i < SIZE; i++) {
            float *to = z + 2 * reversed(i), w = WINDOWED(i);
            unsigned at = (s->time + (unsigned)i) % SIZE;
            to[0] = s->seek ? w * s->before[at] : 0;
            to[1] = s->reduce ? w * s->after[at] : 0;
        }
        break;
    case TRANSFORM: case BACK:
        pass(z, 1), pass(z, 4);
        break;
    case TRANSFORM_2: case BACK_2:
        pass(z, 16), pass(z, 64);
        break;
    case WATCH:
        if (s->seek && known)
            watch(s);
        break;
    case GAINS: case GAINS_2: case GAINS_3: {
        int part = s->step - GAINS;
        gains(s, part * (BINS / 3), (part + 1) * (BINS / 3), known);
        s->frames += known && part == 2;
        break;
    }
    case APPLY:
        apply(s);
        break;
    case REVERSE:
        for (int i = 0; i < SIZE; i++) {
            int j = reversed(i);
            if (j > i) {
                float re = z[2 * i], im = z[2 * i + 1];
                z[2 * i] = z[2 * j], z[2 * i + 1] = z[2 * j + 1];
                z[2 * j] = re, z[2 * j + 1] = im;
            }
        }
        break;
    case ADD:
        for (int i = 0; i < SIZE; i++) {
            float *to = &s->sound[(s->time + (unsigned)(i - SIZE - ADD * BLOCK_12K)) % (2 * SIZE)];
            *to = (i < HOP ? *to : 0) + WINDOWED(i) * z[2 * i];
        }
        break;
    case LISTEN:
        if (s->seek && known)
            listen(s);
        break;
    default:
        return;
    }
    s->step++;
}

void filtered(float *in, float *out, float *between, int n)   /* the audio filter, and then this block's share of the work */
{
    struct state *s = S;
    unsigned mode = MODE, bits = mode == LSB_DATA || mode == USB_DATA ? 0 : FRAME[EXTRA_BYTE];
    int reduce = (int)(bits >> REDUCE_AT & 3), seek = mode <= USB && bits & AUTO_NOTCH;
    audio_filter(in, out, between, n);
    if (s->magic != MAGIC) {
        clear(s, s + 1);
        s->magic = MAGIC;
        s->step = IDLE;
    }
    if (!reduce && !seek && s->mix == 0) {
        s->reduce = s->seek = s->age = 0;
        s->step = IDLE;
        return;
    }
    if (seek && !s->seek)
        clear(s->line, s + 1);
    if (reduce && !s->age)                                    /* what is in there is from the last time */
        clear(s->sound, s->last + 9 + BLOCK_12K - 1), clear(s->bin, s->bin + BINS), s->frames = 0;
    if (s->step == IDLE || !s->seek)
        s->seek = seek;

    int muted = MUTED >= HEARD_FROM;
    s->undisturbed = muted ? 0 : s->undisturbed + 1;
    for (int i = 0; i < BLOCK_12K; i++)
        s->after[(s->time + (unsigned)i) % SIZE] = muted ? 0 : out[4 * i];
    s->time += BLOCK_12K;
    s->filled = 0;
    s->age = reduce ? s->age + 1 : 0;

    if (s->time % HOP == 0) {
        const volatile unsigned *vfo = (const volatile unsigned *)VFO;
        int key = (int)(vfo[0] >> 17 ^ vfo[1] << 8 ^ vfo[2] * 0x01000193 ^ (FRAME[EXTRA_BYTE] & PEAK_BITS));
        if (key != s->key)                                    /* another band, mode, filter or preamplifier: other noise */
            s->frames = 0;
        s->key = key;
        s->reduce = reduce;
        s->seek = seek;
        s->step = WINDOW;
    }
    work(s);
}

void gained(void)                                             /* the block is behind the AGC now */
{
    struct state *s = S;
    if (!s->reduce && s->mix == 0)
        return;
    float gain = MODE == AM ? 1 : AGC_ON ? 0.1f * exponential(0.11512925f * AGC_GAIN) : FIXED_GAIN;
    unsigned block = s->time / BLOCK_12K;
    s->level[block % 64] = gain;
    float sound[BLOCK_12K], out[4 * BLOCK_12K];
    for (int i = 0; i < BLOCK_12K; i++)
        sound[i] = s->sound[(s->time + (unsigned)(i - BLOCK_12K - DELAY)) % (2 * SIZE)];
    struct interpolator up = {4, 9, STOCKS_FILTER, s->last};
    interpolate(&up, sound, out, BLOCK_12K);
    float now = INTERPOLATED * s->level[(block - AGC_BLOCKS - 1) % 64], slope = (INTERPOLATED * s->level[(block - AGC_BLOCKS) % 64] - now) / 32;
    int on = s->age > (2 * SIZE + DELAY) / BLOCK_12K;         /* until then there is nothing to hear yet */
    float mix = s->mix, by = on ? 1.0f / 128 : -1.0f / 128;
    for (int i = 0; i < 32; i++) {
        mix = largest(0, least(1, mix + by));
        now += slope;
        float ours = now * out[i];
        if (!(ours > -4 && ours < 4))                         /* stock's filter behind this would never forget one that is not a number */
            ours = 0;
        if (!SQUELCHED)
            BLOCK[i] += mix * (ours - BLOCK[i]);
    }
    s->mix = mix;
}
__attribute__((naked, weak)) void last_in_block(void) { __asm__("nop\n bx lr"); }        /* voice-main puts a branch to its own here */

__attribute__((naked)) void gained_hook(void)                 /* replaces ldr r6,=0x20002f9c; str r6,[sp,#4] */
{
    __asm__("ldr r6, =0x20002f9c\n str r6, [sp, #4]\n push {r4, lr}\n bl gained\n bl last_in_block\n pop {r4, pc}");
}
