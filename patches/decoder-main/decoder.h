/* CW decoder for signals on the air. Plain C without any hardware, so that the tests can run it on hours of simulated signals.
 *
 * 1. received(): the audio, 12 kHz, is moved to 0 Hz and cut down to 500 complex samples a second, +-250 Hz around the CW tone.
 * 2. limit(): whatever is much louder than what lasts for 48 ms is cut down to that: static, clicks.
 * 3. tune_in(): a short FFT every 64 ms finds the station, up to 100 Hz from the tone, and the noise between stations. A steady
 *    carrier does not count, and a station keeps its place through its gaps unless another one is clearly stronger.
 * 4. measure(): the strength of the marks, from a quarter of a second before and an eighth after, so it follows fading.
 * 5. advance(): twelve speeds, 8 to 47 WPM, are tried side by side. Each has a filter that fits its dits, and finds the most likely
 *    sequence of dits, dahs and gaps with the Viterbi algorithm: how well does the signal fit, and how odd are the lengths?
 * 6. All speeds are compared by the same sharp envelope. The best one's letters are printed when they cannot change any more.
 *
 * The start of a transmission is held back for up to a second, until the speed is certain. After that a letter appears about 0.6 s
 * after its end. The gap between words is judged by the operator's own gaps between letters. */
#include "../keyer.h"

typedef struct { float re, im; } complex;

enum {
    IQ = 1024, SUMS = 256,                                    /* samples kept. 500 a second: all times below are in samples of 2 ms */
    CLIP_WAIT = 64, TUNE_WAIT = 96, LEVEL_WAIT = 64,          /* how far the limiter, the tuning and the level look ahead */
    FFT = 128, HOP = 32, BINS = 63, TONE_BIN = BINS / 2,      /* 3.9 Hz each */
    FIRST = 36, SECOND = 56, SMOOTH = 11,                     /* filter taps */
    SPEEDS = 12, DIT = 8,                                     /* every speed counts in steps of 1/8 of its own dit: */
    SHORTEST_MARK = 4, LONGEST_MARK = 40, SHORTEST_GAP = 3, LONGEST_GAP = 60, DAH = 14, LETTER_GAP = 15,
    CERTAIN = 20,                                             /* steps after a letter before it is printed */
    RECENT = 64, HISTORY = 512,                               /* steps kept */
    LASTING = 6, STRONGEST = 5,                               /* times 8 ms */
    HOLD = 500, NEW = 600, OVER = 300,                        /* a gap of NEW starts a new transmission; OVER: it was a short one */
    GAPS = 12, TEXT = 32,
};
#define NOTHING 1e-20f                                        /* a power, far below any signal; keeps us from dividing by 0 */
#define REACH 100.0f                                          /* Hz */
#define BIN 3.90625f                                          /* Hz */
#define FADE 0.98f                                            /* the level can fall 22 dB a second */
#define CLEAR 2.2f                                            /* more evidence than this for each sample is not believed */
#define NOISE_ONLY 1.6f                                       /* marks weaker than this are not looked for */
#define MIDDLE 0.5f
#define TIMING 2                                              /* the lengths count this much more when speeds are compared */
#define WORD_GAP 1.65f                                        /* gap between words / gap between letters, at least */

/* Low-pass filters, Kaiser window: 950 Hz at 12 kHz (-70 dB from 1800) and 250 Hz at 2 kHz (-70 dB from 350); a Hann window. */
/* Dits from 150 to 26 ms. The costs are normal distributions of the logarithm of a length: marks of 1 and 3 dits, sigma 0.18; gaps
 * of 1 and 3 dits, 0.3, and of 7 or more, 0.45; plus a constant, 2 for every mark, 1 and 1.5 for the gaps between letters and words. */
static const float first_half[FIRST / 2] = {7.1143e-05f, 0.00031121f, 0.00072186f, 0.0010999f, 0.00098325f, -0.00024593f,
    -0.0030577f, -0.0073333f, -0.011965f, -0.014733f, -0.012655f, -0.0028234f, 0.016466f, 0.044695f, 0.078653f, 0.11283f, 0.14067f,
    0.15631f};
static const float second_half[SECOND / 2] = {4.167e-05f, 0.00019929f, 0.0003393f, 0.00021963f, -0.00032427f, -0.0011091f,
    -0.0015222f, -0.00084366f, 0.0011055f, 0.0034369f, 0.0043606f, 0.0022629f, -0.0028049f, -0.0083173f, -0.010139f, -0.0050894f,
    0.0061403f, 0.017837f, 0.021448f, 0.010701f, -0.012953f, -0.038201f, -0.04739f, -0.024974f, 0.033151f, 0.11475f, 0.19431f,
    0.24337f};
static const float smooth[SMOOTH] = {0.011165f, 0.041667f, 0.083333f, 0.125f, 0.1555f, 0.16667f, 0.1555f, 0.125f, 0.083333f,
    0.041667f, 0.011165f};
static const float dit_length[SPEEDS] = {75.0f, 63.873f, 54.397f, 46.327f, 39.454f, 33.601f, 28.616f, 24.371f, 20.755f, 17.676f,
    15.054f, 12.821f};
static const float mark_cost[LONGEST_MARK + 1] = {-68.73f, -68.73f, -31.658f, -16.846f, -9.4144f, -5.409f, -3.2772f, -2.2752f,
    -2.0f, -2.2141f, -2.7684f, -3.565f, -4.5371f, -5.6376f, -6.4833f, -5.409f, -4.5371f, -3.8351f, -3.2772f, -2.8422f, -2.513f,
    -2.2752f, -2.1168f, -2.028f, -2.0f, -2.0257f, -2.0989f, -2.2141f, -2.3667f, -2.5527f, -2.7684f, -3.0108f, -3.2772f, -3.565f,
    -3.8722f, -4.1968f, -4.5371f, -4.8915f, -5.2588f, -5.6376f, -6.0269f};
static const float gap_cost[LONGEST_GAP + 1] = {-24.023f, -24.023f, -10.677f, -5.3446f, -2.6692f, -1.2272f, -0.45978f, -0.099059f,
    0.0f, -0.077071f, -0.27663f, -0.5634f, -0.91334f, -1.3095f, -1.7398f, -2.1953f, -1.9133f, -1.6606f, -1.4598f, -1.3032f,
    -1.1847f, -1.0991f, -1.0421f, -1.0101f, -1.0f, -1.0093f, -1.0356f, -1.0771f, -1.132f, -1.199f, -1.2766f, -1.3639f, -1.4598f,
    -1.5634f, -1.674f, -1.7908f, -1.9133f, -1.9241f, -1.8713f, -1.8232f, -1.7795f, -1.74f, -1.7043f, -1.6723f, -1.6436f, -1.6181f,
    -1.5955f, -1.5758f, -1.5587f, -1.544f, -1.5317f, -1.5216f, -1.5136f, -1.5075f, -1.5033f, -1.5008f, -1.5f, -1.5f, -1.5f, -1.5f,
    -1.5f};

struct front {                                                /* filled in the audio interrupt */
    complex phase, turn;
    int first_at, second_at;
    complex first[FIRST + 6], second[SECOND + 4];
    volatile unsigned in;                                     /* samples written to iq[] so far */
    complex iq[IQ];
};
struct path {                                                 /* one speed */
    unsigned at, part;                                        /* when the next step is: sample, and 1/256 of one */
    unsigned step;                                            /* the last one done */
    float mark[RECENT], gap[RECENT], sum[RECENT], idle;       /* best score if a mark or a gap ends here; evidence for a mark so far */
    float fair_mark[RECENT], fair_gap[RECENT], fair_sum[RECENT], fair_idle;       /* the same path, by the sharp envelope */
    float gain, last;                                         /* how fast the fair score has grown lately */
    unsigned char marks[HISTORY], gaps[HISTORY];              /* the length of that mark or gap. LONGER: it began
                                                               * LONGEST_GAP before the latest step whose mark has the IDLE bit */
};
enum { LONGER = 255, IDLE = 128 };
struct text {
    volatile unsigned char in, out;
    char c[TEXT];
    unsigned char any;
};
struct decoder {
    struct text text;                                         /* restart() leaves this and the tables alone */
    float window[FFT];
    complex twiddle[FFT / 2];

    unsigned done;                                            /* samples used */
    unsigned heard_on;                                        /* the latest of them that are from the receiver, without a break */
    int from, to;                                             /* bins that may be tuned to */
    float loud[CLIP_WAIT / 2];
    complex x[FFT];
    unsigned heard;                                           /* FFTs so far */
    float power[BINS], steady[BINS], noise;                   /* noise: power for each sample */
    float hz, held;                                           /* what it is tuned to, from the tone; power there, falling slowly */
    complex phase, turn, line[SMOOTH + 1], sum[SUMS];         /* sum: of all samples so far, moved to 0 Hz */
    float tone[2 * RECENT], sharp[RECENT], level[RECENT], fair[RECENT], peak;     /* every 4 samples */
    struct path path[SPEEDS];
    int best;
    unsigned quiet;                                           /* times 64 ms, since a gap became longer than between words */
    unsigned read, spoken;                                    /* all marks up to this time have been; the end of the last letter */
    unsigned char gaps[GAPS], ngaps;                          /* the latest gaps between letters or words, times 4 samples */
};

static inline complex times(complex a, complex b) { return (complex){a.re * b.re - a.im * b.im, a.re * b.im + a.im * b.re}; }
static inline float square(complex a) { return a.re * a.re + a.im * a.im; }
static inline float distance(complex a, complex b) { return root(square((complex){a.re - b.re, a.im - b.im})); }
static inline complex unit(complex a)                         /* keeps rounding errors from growing */
{
    float g = 1.5f - 0.5f * square(a);
    return (complex){a.re * g, a.im * g};
}

/* ---- interrupt ---- */

struct four { complex z[4]; };                                /* copied at once, that is twice as fast as one after the other */
struct six { complex z[6]; };
_Static_assert(FIRST % 6 == 0 && SECOND % 4 == 0, "so the filters' memory can move on by whole ones");

static void wide(complex z);                                  /* gets what comes out of the first filter, 2 kHz, for finder.h */

static void received(struct front *f, float audio)
{
    complex sum = {0, 0};
    f->first[FIRST + f->first_at] = (complex){audio * f->phase.re, audio * f->phase.im};
    f->phase = times(f->phase, f->turn);
    if (++f->first_at < 6)
        return;
    f->first_at = 0;
    f->phase = unit(f->phase);
    for (int i = 0; i < FIRST / 2; i++) {
        const complex *a = &f->first[6 + i], *b = &f->first[6 + FIRST - 1 - i];
        sum.re += first_half[i] * (a->re + b->re);
        sum.im += first_half[i] * (a->im + b->im);
    }
    for (int i = 0; i < FIRST; i += 6)
        *(struct six *)&f->first[i] = *(const struct six *)&f->first[i + 6];
    f->second[SECOND + f->second_at] = sum;
    wide(sum);
    if (++f->second_at < 4)
        return;
    f->second_at = 0;
    sum = (complex){0, 0};
    for (int i = 0; i < SECOND / 2; i++) {
        const complex *a = &f->second[4 + i], *b = &f->second[4 + SECOND - 1 - i];
        sum.re += second_half[i] * (a->re + b->re);
        sum.im += second_half[i] * (a->im + b->im);
    }
    for (int i = 0; i < SECOND; i += 4)
        *(struct four *)&f->second[i] = *(const struct four *)&f->second[i + 4];
    f->iq[f->in % IQ] = sum;
    f->in++;
}

/* ---- start ---- */

static void clear(void *from, void *to)
{
    for (volatile unsigned *p = from; p < (volatile unsigned *)to; p++)
        *p = 0;
}

static void prepare(struct decoder *d)                        /* once */
{
    clear(d, d + 1);
    for (int i = 0; i < FFT; i++)
        d->window[i] = 0.5f - 0.5f * cosine(6.2831853f * (float)i / FFT);
    for (int i = 0; i < FFT / 2; i++)
        d->twiddle[i] = (complex){cosine(6.2831853f * (float)i / FFT), -sine(6.2831853f * (float)i / FFT)};
}

/* Forget the station, but not the text. f must not be in use by the interrupt. */
static void restart(struct decoder *d, struct front *f, float tone)
{
    int from = d->from, to = d->to;
    clear(f, f + 1);
    clear(&d->done, d + 1);
    f->turn = (complex){cosine(6.2831853f / 12000 * tone), -sine(6.2831853f / 12000 * tone)};
    f->phase = d->phase = d->turn = (complex){1, 0};
    d->noise = NOTHING;
    d->from = from;
    d->to = to;
}

static void allow(struct decoder *d, float from, float to)    /* Hz from the tone: where stations may be */
{
    from = from < -REACH ? -REACH : from > REACH ? REACH : from;
    to = to < from ? from : to > REACH ? REACH : to;
    d->from = TONE_BIN + (int)(from / BIN);
    d->to = TONE_BIN + (int)(to / BIN);
}

/* ---- main loop ---- */

/* top[] holds the n largest values, largest first. The last of them is what the signal reaches at least n times. */
static inline void rank(float *top, int n, float v)
{
    int at = n - 1;
    if (v <= top[at])
        return;
    for (; at && top[at - 1] < v; at--)
        top[at] = top[at - 1];
    top[at] = v;
}

static void limit(struct decoder *d, struct front *f, unsigned end)           /* the 4 samples that are CLIP_WAIT old */
{
    float top[LASTING] = {0}, most = 0;
    for (unsigned i = 1; i <= 4; i++) {
        float p = square(f->iq[(end - i) % IQ]);
        most = p > most ? p : most;
    }
    d->loud[end / 4 % (CLIP_WAIT / 2)] = most;
    if (end < 2 * CLIP_WAIT)
        return;
    for (int i = 0; i < CLIP_WAIT / 2; i++)
        rank(top, LASTING, d->loud[i]);
    most = 1.4f * top[LASTING - 1];
    for (unsigned i = 1; i <= 4; i++) {
        complex *z = &f->iq[(end - CLIP_WAIT - i) % IQ];
        float p = square(*z);
        if (p > most) {
            float g = root(most / p);
            *z = (complex){z->re * g, z->im * g};
        }
    }
}

static void transform(struct decoder *d, const complex *ring, unsigned size, unsigned end)       /* of the FFT samples before end */
{
    complex *x = d->x;
    for (unsigned i = 0; i < FFT; i++) {
        unsigned at = 0;
        for (int bit = 0; bit < 7; bit++)
            at |= (i >> bit & 1) << (6 - bit);
        complex z = ring[(end - FFT + i) % size];
        x[at] = (complex){z.re * d->window[i], z.im * d->window[i]};
    }
    for (int half = 1; half < FFT; half *= 2)
        for (int i = 0; i < FFT; i += 2 * half)
            for (int k = 0; k < half; k++) {
                complex a = x[i + k], b = times(x[i + k + half], d->twiddle[k * (FFT / 2 / half)]);
                x[i + k] = (complex){a.re + b.re, a.im + b.im};
                x[i + k + half] = (complex){a.re - b.re, a.im - b.im};
            }
}

static float keyed(const struct decoder *d, int i)            /* power in and beside a bin, without that of a steady carrier */
{
    const float *p = &d->power[i], *s = &d->steady[i];
    return p[-1] + 2 * p[0] + p[1] - 1.5f * (s[-1] + 2 * s[0] + s[1]);
}

static float usual_noise(const float *power, int bins)        /* the power that two fifths of the bins do not reach */
{
    float low = 0, high = 0;
    for (int i = 0; i < bins; i++)
        high = power[i] > high ? power[i] : high;
    for (int n = 0; n < 24; n++) {
        float middle = n < 12 ? root(low * high + high * high * 1e-12f) : (low + high) / 2;           /* it can be very far down */
        int below = 0;
        for (int i = 0; i < bins; i++)
            below += power[i] < middle;
        if (below > bins * 2 / 5)
            high = middle;
        else
            low = middle;
    }
    return high * 1.2f;                                       /* the mean is this much higher */
}

static void tune_in(struct decoder *d, const struct front *f, unsigned end)
{
    float best = 0;
    int at = TONE_BIN, first = d->heard < 4;
    transform(d, f->iq, IQ, end);
    d->heard++;
    for (int i = 0; i < BINS; i++) {
        float p = square(d->x[(i - TONE_BIN) & (FFT - 1)]) * (1.0f / 48);     /* 48 = sum of the squares of the window */
        d->power[i] += (first ? 1 / (float)d->heard : 0.22f) * (p - d->power[i]);
        float more = d->steady[i] * 1.04f;
        d->steady[i] = d->heard > 1 && more < d->power[i] ? more : d->power[i];
    }
    float noise = usual_noise(d->power, BINS) + NOTHING;                   /* the attenuator, or another band, can make it drop at once */
    d->noise += (d->heard < 17 ? 1 / (float)d->heard : noise < d->noise / 4 ? 0.5f : 0.06f) * (noise - d->noise);

    for (int i = d->from; i <= d->to; i++) {                  /* only peaks: not the flank of something outside the filter */
        float p = keyed(d, i);
        if (p > best && p >= keyed(d, i - 1) && p >= keyed(d, i + 1))
            best = p, at = i;
    }
    if (best < 20 * d->noise)
        return;
    const float *p = &d->power[at];
    float hz = ((float)(at - TONE_BIN) + (p[1] - p[-1]) / (p[-1] + p[0] + p[1])) * BIN, away = hz - d->hz;
    float here = keyed(d, (int)(d->hz / BIN + (float)TONE_BIN + 0.5f));
    d->held *= d->quiet > 5 ? 0.6f : 0.94f;                   /* let go of a station that has stopped, but not in the gaps between words */
    d->held = here > d->held ? here : d->held;
    if (away < 14 && away > -14) {
        d->hz += 0.3f * away;
    } else if (best > 2 * d->held) {
        d->hz = hz;
        d->held = best;
    }
    d->turn = (complex){cosine(6.2831853f / 500 * d->hz), -sine(6.2831853f / 500 * d->hz)};
}

/* How much a sample speaks for a mark: the formula for a tone in noise, simplified. strength is a mean of so many samples. From
 * MIDDLE times the level on it speaks for a mark, and in noise from a little more. */
static float evidence(const struct decoder *d, float strength, float level, float samples)
{
    float ratio = 2 * level * level / d->noise;
    if (ratio < NOISE_ONLY) {
        ratio = NOISE_ONLY;
        level = root(NOISE_ONLY / 2 * d->noise);
    }
    float x = strength / level;
    x = x > 1.05f ? 1.05f : x;
    return (ratio < CLEAR ? ratio : CLEAR) * (x - root(MIDDLE * MIDDLE + 2 / (ratio * samples)));
}

static void measure(struct decoder *d, unsigned now)          /* the level LEVEL_WAIT ago, from what came before and after */
{
    complex sum = d->sum[now % SUMS];
    unsigned at = (now - LEVEL_WAIT) / 4;
    float top[STRONGEST] = {0}, fade = 1;
    d->tone[now / 4 % (2 * RECENT)] = distance(sum, d->sum[(now - 16) % SUMS]) / 16;
    d->sharp[now / 4 % RECENT] = distance(sum, d->sum[(now - 8) % SUMS]) / 8;
    rank(top, STRONGEST, d->tone[at % (2 * RECENT)]);
    for (unsigned i = 1; i <= LEVEL_WAIT / 4; i++) {
        fade *= FADE;
        rank(top, STRONGEST, d->tone[(at + i) % (2 * RECENT)] * fade);
        rank(top, STRONGEST, d->tone[(at - i) % (2 * RECENT)] * fade);
    }
    d->peak = top[STRONGEST - 1] > d->peak * FADE ? top[STRONGEST - 1] : d->peak * FADE;
    d->level[at % RECENT] = d->peak;
    d->fair[at % RECENT] = evidence(d, d->sharp[(at + 1) % RECENT], d->peak, 8 + 5);
}

static void advance(struct path *p, float mark, float fair)   /* one step: the evidence for a mark, by its own and by the sharp envelope */
{
    unsigned t = ++p->step, length = 0;
    float best = -1e9f, sum = p->sum[(t - 1) % RECENT] + mark, fair_sum = p->fair_sum[(t - 1) % RECENT] + fair;
    p->sum[t % RECENT] = sum;
    p->fair_sum[t % RECENT] = fair_sum;
    for (unsigned i = SHORTEST_MARK; i <= LONGEST_MARK; i++) {
        float v = p->gap[(t - i) % RECENT] - p->sum[(t - i) % RECENT] + mark_cost[i];
        if (v > best)
            best = v, length = i;
    }
    p->mark[t % RECENT] = best + sum;
    p->marks[t % HISTORY] = (unsigned char)length;
    p->fair_mark[t % RECENT] = p->fair_gap[(t - length) % RECENT] + fair_sum - p->fair_sum[(t - length) % RECENT] + TIMING * mark_cost[length];

    if (p->mark[(t - LONGEST_GAP) % RECENT] + gap_cost[LONGEST_GAP] > p->idle) {
        p->idle = p->mark[(t - LONGEST_GAP) % RECENT] + gap_cost[LONGEST_GAP];
        p->fair_idle = p->fair_mark[(t - LONGEST_GAP) % RECENT] + TIMING * gap_cost[LONGEST_GAP];
        p->marks[t % HISTORY] |= IDLE;
    }
    best = p->idle;
    length = LONGER;
    for (unsigned i = SHORTEST_GAP; i < LONGEST_GAP; i++) {
        float v = p->mark[(t - i) % RECENT] + gap_cost[i];
        if (v > best)
            best = v, length = i;
    }
    p->gap[t % RECENT] = best;
    p->fair_gap[t % RECENT] = length == LONGER ? p->fair_idle : p->fair_mark[(t - length) % RECENT] + TIMING * gap_cost[length];
    p->gaps[t % HISTORY] = (unsigned char)length;

    if (sum > 1000 || sum < -1000 || best > 1000) {           /* only differences matter: keep the numbers small, and so exact */
        for (int i = 0; i < RECENT; i++)
            p->sum[i] -= sum, p->mark[i] -= best, p->gap[i] -= best;
        p->idle -= best;
    }
    if (fair_sum > 1000 || fair_sum < -1000 || p->fair_idle > 1000 || p->fair_idle < -1000) {
        float less = p->fair_idle;
        for (int i = 0; i < RECENT; i++)
            p->fair_sum[i] -= fair_sum, p->fair_mark[i] -= less, p->fair_gap[i] -= less;
        p->fair_idle -= less;
        p->last -= less;
    }
}

static void print(struct decoder *d, char c)
{
    d->text.c[d->text.in % TEXT] = c;
    d->text.in++;
}

static float letter_gap(const struct decoder *d, float dit)   /* of this operator, in samples: a quarter of the latest gaps are shorter */
{
    int n = d->ngaps < GAPS ? d->ngaps : GAPS;
    if (n < 4)
        return 3 * dit;
    for (int i = 0; i < n; i++) {
        int below = 0;
        for (int k = 0; k < n; k++)
            below += d->gaps[k] < d->gaps[i] || (d->gaps[k] == d->gaps[i] && k < i);
        if (below == n / 4) {
            float gap = 4.0f * d->gaps[i];
            return gap < 2.4f * dit ? 2.4f * dit : gap > 7.5f * dit ? 7.5f * dit : gap;
        }
    }
    return 3 * dit;
}

static void read_letters(struct decoder *d, int speed)        /* from the path that is best now: what is new, and certain */
{
    struct { unsigned char length, gap; unsigned end; } mark[HISTORY / (SHORTEST_MARK + SHORTEST_GAP) + 1];  /* latest first; the gap comes after it */
    const struct path *p = &d->path[speed];
    float step = dit_length[speed] / DIT;
    unsigned t = p->step, code = 0, now = p->at;
    int n = 0, count = 0, before = 250, fresh = 0;
    unsigned oldest = t > HISTORY - 80 ? t - (HISTORY - 80) : 0;
#define WHEN(at) (now - (unsigned)((float)(p->step + 1 - (at)) * step))       /* in samples */

    if (p->mark[t % RECENT] > p->gap[t % RECENT])             /* a mark that has not ended yet */
        t -= p->marks[t % HISTORY] & (IDLE - 1);
    for (;;) {
        unsigned gap = p->gaps[t % HISTORY], end = t;
        if (gap == LONGER) {
            while ((int)(t - oldest) > 0 && !(p->marks[t % HISTORY] & IDLE))
                t--;
            gap = end - t + LONGEST_GAP;
        }
        t = end - gap;
        if ((int)(t - oldest) <= 0)
            break;
        mark[n].gap = (unsigned char)(gap > 250 ? 250 : gap);
        mark[n].length = p->marks[t % HISTORY] & (IDLE - 1);
        mark[n].end = t;
        t -= mark[n++].length;
    }
    for (int i = n - 1; i >= 0; i--) {
        unsigned begin = WHEN(mark[i].end - mark[i].length);
        if ((int)(begin - d->read) < 0)
            continue;
        if (!count) {
            if (!fresh && (!d->spoken || (int)(begin - d->spoken) > NEW)) {                 /* a new transmission: which speed? */
                if ((int)(now - begin) < HOLD && (int)(now - WHEN(mark[0].end)) < OVER)
                    return;
                fresh = 1;
            }
            before = i == n - 1 ? 250 : mark[i + 1].gap;
            code = 0;
        }
        if (count <= LONGEST_CODE)                            /* nothing is longer */
            code |= (unsigned)(mark[i].length >= DAH) << count++;
        if (mark[i].gap < LETTER_GAP)
            continue;
        if ((int)(p->step - mark[i].end) < CERTAIN)
            return;
        float between_words = WORD_GAP * letter_gap(d, step * DIT);
        if (fresh == 1 && count == 1 && (float)mark[i].gap * step >= between_words) {
            fresh = 0;                                        /* one mark on its own is a click */
        } else {
            char c = count <= LONGEST_CODE ? meaning(code | 1u << count) : 0;       /* as in keyer.h */
            fresh = 2;
            if (d->text.any && (float)before * step >= between_words)
                print(d, ' ');
            if (before < 200) {
                float gap = (float)before * step / 4;
                d->gaps[d->ngaps % GAPS] = (unsigned char)(gap > 255 ? 255 : gap);
                d->ngaps = d->ngaps == 21 * GAPS - 1 ? 20 * GAPS : d->ngaps + 1;
            }
            if (c)
                print(d, c);
            d->text.any = 1;
            d->spoken = WHEN(mark[i].end);
        }
        d->read = WHEN(mark[i].end) + 1;
        count = 0;
    }
}

static void compare(struct decoder *d)                        /* which speed fits best? */
{
    float top = -1e9f;
    int best = 0;
    for (int i = 0; i < SPEEDS; i++) {
        struct path *p = &d->path[i];
        unsigned at = p->step % RECENT;
        float score = p->gap[at] > p->mark[at] ? p->fair_gap[at] : p->fair_mark[at];
        p->gain = p->gain * (d->quiet > 10 ? 0.9f : 0.985f) + score - p->last;
        p->last = score;
        if (p->gain > top)
            top = p->gain, best = i;
    }
    if (top > d->path[d->best].gain + 3)
        d->best = best;
    const struct path *p = &d->path[d->best];
    unsigned at = p->step;
    d->quiet = p->gaps[at % HISTORY] == LONGER && p->gap[at % RECENT] >= p->mark[at % RECENT] ? d->quiet + 1 : 0;
    if (d->quiet == 40)
        d->ngaps = 0;
}

/* One sample further; 0 = there is none. While frozen, tuning and noise stay as they are: the samples are not from the receiver. That goes on
 * until none of them are left in what tune_in() looks at. Half silence would make the noise seem low, and then noise becomes letters. */
static int decode(struct decoder *d, struct front *f, int frozen)
{
    if (d->done == f->in)
        return 0;
    unsigned n = ++d->done, hop = n % HOP;
    d->heard_on = frozen ? 0 : d->heard_on + 1;
    if (n % 4 == 0)
        limit(d, f, n);
    if (n < CLIP_WAIT + FFT)
        return 1;
    n -= CLIP_WAIT;
    if (n % HOP == 0 && d->heard_on >= CLIP_WAIT + FFT)
        tune_in(d, f, n);
    if (n < TUNE_WAIT + SMOOTH + 1)
        return 1;

    n -= TUNE_WAIT + 1;
    d->phase = unit(times(d->phase, d->turn));
    d->line[n % (SMOOTH + 1)] = times(f->iq[n % IQ], d->phase);
    complex sum = {0, 0};
    for (unsigned i = 0; i < SMOOTH; i++) {
        complex z = d->line[(n - i) % (SMOOTH + 1)];
        sum.re += smooth[i] * z.re, sum.im += smooth[i] * z.im;
    }
    n -= SMOOTH / 2;
    complex last = d->sum[(n - 1) % SUMS];
    if (n % SUMS == 0) {                                      /* start at 0 again, so that the sums stay exact */
        for (int i = 0; i < SUMS; i++)
            d->sum[i].re -= last.re, d->sum[i].im -= last.im;
        last = (complex){0, 0};
    }
    d->sum[n % SUMS] = (complex){last.re + sum.re, last.im + sum.im};
    if (n < 2 * LEVEL_WAIT)
        return 1;
    if (n % 4 == 0)
        measure(d, n);

    n -= LEVEL_WAIT;
    for (int i = 0; i < SPEEDS; i++) {
        struct path *p = &d->path[i];
        float dit = dit_length[i], step = dit / DIT;
        unsigned width = (unsigned)(0.4f * dit + 0.5f);
        while ((int)(n - p->at) >= 0) {
            unsigned from = p->at - width / 2, level = p->at / 4 % RECENT;
            float strength = distance(d->sum[(from + width) % SUMS], d->sum[from % SUMS]) / (float)width;
            advance(p, evidence(d, strength, d->level[level], (float)(width + 5)) * step, d->fair[level] * step);
            p->part += (unsigned)(step * 256 + 0.5f);
            p->at += p->part >> 8;
            p->part &= 255;
        }
    }
    if (hop == HOP / 2) {
        compare(d);
        read_letters(d, d->best);
    }
    return 1;
}
