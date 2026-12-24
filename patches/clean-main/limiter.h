/* Leveller, look-ahead limiter and the search for the right drive, for transmitting SSB. No addresses of the radio in here, so that the
 * tests can run it on a computer, too, with any amplifier they like.
 *
 * Stock has one gain for everything: down when the power sensor shows too much, up again when it shows too little, and that is in every
 * pause between two words. Here the envelope stays at or below FULL, what a CW carrier has, and stock's gain behind it only makes up for
 * the amplifier. How much that is, is learned while something loud is sent, and kept in pauses. */
enum { BLOCK = 32, AHEAD = 96, PART = 8, PARTS = AHEAD / PART + 1, BOX = AHEAD / 3 + 1 };                /* samples at 48 kHz: 2 ms ahead */
#define FULL 0.75f
#define ONE 0x1000000                                         /* 1 in the whole numbers for gains, whose running sums cannot drift */

struct limiter {
    unsigned magic;
    int busy, off;                                            /* busy: with this block */
    int at, part, box;                                        /* places in line[], low[] and boxes[][] */
    float line[2 * AHEAD];                                    /* I and Q on their way */
    int low[PARTS], boxes[3][BOX], sums[3];                   /* the smallest gain that each part ahead needs, and three averages of it */
    float peak, level;                                        /* of the speech; the leveller's gain */
    float mean, noise;                                        /* of the envelope for some 20 ms; the least of that */
    float top;                                                /* the largest squared envelope of the last block */
    float factor;                                             /* stock's gain at the end of it, -1 = there was none */
    float sent, seen, weak;                                   /* for learn() */
    int blocks, hold;
};

static float root(float x)
{
#ifdef __arm__
    __asm__("vsqrt.f32 %0, %0" : "+t"(x));
    return x;
#else
    return __builtin_sqrtf(x);
#endif
}

/* 10 log10 as stock does it: straight lines between the powers of two, so up to 0.26 dB too low */
static float decibels(float power)
{
    union { float f; unsigned u; } x = {power};
    return (float)x.u * (3.0103f / 0x800000) - 127 * 3.0103f;
}

static void create(struct limiter *s)                         /* knows nothing yet */
{
    for (unsigned *p = (unsigned *)s; p < (unsigned *)(s + 1); p++)
        *p = 0;
    s->level = s->noise = 1;
}

static void begin(struct limiter *s)                          /* transmitting starts. What it has learned stays */
{
    for (int i = 0; i < 2 * AHEAD; i++)
        s->line[i] = 0;
    for (int i = 0; i < PARTS; i++)
        s->low[i] = ONE;
    for (int n = 0; n < 3; n++) {
        for (int i = 0; i < BOX; i++)
            s->boxes[n][i] = ONE;
        s->sums[n] = BOX * ONE;
    }
    s->at = s->part = s->box = s->blocks = 0;
    s->top = s->sent = s->seen = 0;
    s->mean = s->noise;
    s->factor = -1;
}

/* A new power or mode sets stock's gain back to -40 dB. If the amplifier is known, this is where it will be again, less 1 dB. */
static float guess(const struct limiter *s, float gain, float wanted)
{
    float full = wanted - s->weak - decibels(FULL * FULL) - 1;
    return gain > -39 || !s->weak || full < gain ? gain : full < 0 ? full : 0;
}

/* The leveller brings the peaks of the speech to push * FULL within some 10 ms, and back up in a second, but not in pauses and not
 * in the first 50 ms: between two beats of PSK31 it has to keep still. It never goes above room, which makes both gains together 1: the
 * most that stock can give. The limiter does the rest. It knows 2 ms ahead what is coming: the smallest gain that is needed in that time,
 * averaged three times over a third of it. */
enum { RISE = 10, MEAN = 30, HOLD = 75, FALL = 1200, FORGET = 1500 };                                   /* blocks of 0.67 ms */

/* How much of the peak goes away in this block. A pause is where the envelope is not much above the least that it was lately, so also with
 * a fan beside the microphone. What is 24 dB below the peak and still not noise is a breath, or all speech after a knock on the microphone:
 * there it is four times slower. A signal from a computer (push is 1) can be as steady as noise. There all counts that is above -40 dB. */
static float forget(struct limiter *s, float loud, float push)
{
    s->mean += (loud - s->mean) * (1.0f / MEAN);
    s->noise += s->noise * (1.0f / FORGET);
    if (s->mean < s->noise)
        s->noise = s->mean;
    if (push <= 1)
        return loud > s->peak * 0.01f ? 1.0f / FALL : 0;
    return s->mean < 2 * s->noise ? 0 : loud > s->peak * 0.06f ? 1.0f / FALL : 0.25f / FALL;
}

static void limit(struct limiter *s, float *iq, float push, float room)
{
    float loud = 0, level = s->level, top = 0;
    for (int i = 0; i < 2 * BLOCK; i += 2) {
        float x = iq[i] * iq[i] + iq[i + 1] * iq[i + 1];
        loud = x > loud ? x : loud;
    }
    loud = root(loud);
    float less = forget(s, loud, push);
    if (loud > s->peak) {
        s->peak += (loud - s->peak) * (1.0f / RISE);
        s->hold = HOLD;
    } else if (s->hold)
        s->hold--;
    else
        s->peak -= s->peak * less;
    float to = push * FULL < room * s->peak ? push * FULL / s->peak : room, step = (to - level) * (1.0f / BLOCK);

    for (float *x = iq; x < iq + 2 * BLOCK; x += 2 * PART) {
        int least = ONE;
        for (int i = 0; i < 2 * PART; i += 2) {
            level += step;
            x[i] *= level;
            x[i + 1] *= level;
            float size = x[i] * x[i] + x[i + 1] * x[i + 1];
            if (size > FULL * FULL) {
                int gain = (int)(FULL * ONE / root(size));
                least = gain < least ? gain : least;
            }
        }
        s->low[s->part] = least;
        s->part = s->part + 1 < PARTS ? s->part + 1 : 0;
        for (int i = 0; i < PARTS; i++)
            least = s->low[i] < least ? s->low[i] : least;
        for (int i = 0; i < 2 * PART; i += 2) {
            int gain = least;
            for (int n = 0; n < 3; n++) {
                s->sums[n] += gain - s->boxes[n][s->box];
                s->boxes[n][s->box] = gain;
                gain = s->sums[n] / BOX;
            }
            s->box = s->box + 1 < BOX ? s->box + 1 : 0;
            float *old = &s->line[s->at], g = (float)gain * (1.0f / ONE), a = old[0] * g, b = old[1] * g;
            old[0] = x[i];
            old[1] = x[i + 1];
            s->at = s->at + 2 < 2 * AHEAD ? s->at + 2 : 0;
            x[i] = a;
            x[i + 1] = b;
            a = a * a + b * b;
            top = a > top ? a : top;
        }
    }
    s->level = to;
    s->top = top;
}

/* How much to add to stock's gain, in dB, once for each block, before limit(). power is in W, with what stock adds to it for a bad match,
 * and wanted in dB above 1 mW, plus 1 mW, as stock has it.
 *
 * It compares the largest envelope in 10 ms with the largest power in the same time and a little longer, because the power comes some
 * blocks later. So it knows what the amplifier would do at FULL, also from something weaker. Only a loud window counts, and only for more
 * drive: when it is too much, stock itself takes it back, and at once.
 *
 * An amplifier at its end gives no more power for more drive, only a wider signal, and stock drives it on and on. So this remembers what
 * a weaker signal gets, and stays, or goes back to, where a loud one gets less by SQUEEZE. After a loud word the sensor may show too much
 * for a while, so of the weaker ones those with the least count. */
enum { WINDOW = 15, LATE = 5 };
#define SQUEEZE 2.0f                                          /* dB */

static float learn(struct limiter *s, float power, float wanted)
{
    float now = s->factor * s->factor, full = FULL * FULL * now, sent = s->top * now;
    if (s->factor < 0)
        return 0;
    if (s->blocks < WINDOW && sent > s->sent)
        s->sent = sent;
    if (power > s->seen)
        s->seen = power;
    if (++s->blocks < WINDOW + LATE)
        return 0;
    sent = s->sent;
    power = s->seen;
    s->blocks = 0;
    s->sent = s->seen = 0;
    if (sent < 0.2f * full)                                   /* -7 dB */
        return 0;
    float got = decibels(1 + 1000 * power), amplifier = got - decibels(sent), below = decibels(full) - decibels(sent);
    if (got < wanted - 13)                                    /* next to nothing: the first words after a new power or mode */
        return 3;
    float more = (wanted - got - below) * 0.3f;
    if (got < wanted - 6) {
        if (power > 0.5f)                                     /* the sensor is not good for less */
            s->weak += (amplifier - s->weak) * (!s->weak ? 1 : amplifier < s->weak ? 0.3f : 0.03f);
    } else if (s->weak && power > 2) {
        float left = SQUEEZE + amplifier - s->weak;
        if (left < 0)
            return left - below > -3 ? (left - below) * 0.3f : -1;
        more = left < more ? left : more;
    }
    return more < 0 ? 0 : more < 1.5f ? more : 1.5f;
}
