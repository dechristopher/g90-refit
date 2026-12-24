/* Which station would CW Auto Tune go to? Plain C, as decoder.h, whose first filter supplies the signal: 2000 complex samples a second,
 * with the CW tone at 0 Hz. It is flat enough for 500 Hz to either side, and nothing in there comes from further out.
 *
 * A short FFT every 32 ms, and the mean of about the last second. Only what the filter lets through counts, because that is what can be
 * heard. Keying is told from a steady carrier by its gaps, and a station near the tone from one far away: of two that are as loud, the
 * nearer one is meant. A carrier is only taken if nobody is sending. */
enum {
    WIDE = 256, WIDE_HOP = FFT / 2,                           /* samples kept, and between two FFTs */
    SIDE = 32, WIDE_BINS = 2 * SIDE + 3,                      /* 500 Hz to either side, and a neighbour for the last one */
    LATER = 4, SOON = 16, LONG = 32,                          /* FFTs: left out, as the receiver may still be moving; then until there is
                                                               * an answer; how many the mean covers */
};
#define WIDE_BIN 15.625f                                      /* Hz */
#define PRESENT 3                                             /* times the noise */
#define CARRIER 1e-6f                                         /* a steady one counts so much less that any station wins */
#define NEAR 250.0f                                           /* Hz; a station this far off counts half */

struct finder {
    complex ring[WIDE];                                       /* filled in the audio interrupt */
    volatile unsigned in;
    unsigned done;                                            /* samples used */
    int skip, heard;                                          /* FFTs still to be left out, and how many have counted */
    float mean[WIDE_BINS], least[WIDE_BINS];                  /* power; least: in the gaps, forgotten slowly */
    int found, hz;                                            /* 0 = nothing to be heard; how far above the tone, in the audio */
};

/* The receiver was off for a while. What is known stays, but an FFT across the cut would take every carrier for keying. */
static void resume(struct finder *w) { w->skip = LATER; }

static void begin(struct finder *w)                           /* on another frequency */
{
    resume(w);
    w->heard = 0;
    w->found = 0;
}

static void collect(struct finder *w, complex z)
{
    w->ring[w->in % WIDE] = z;
    w->in++;
}

static void look(struct finder *w, float from, float to)      /* Hz from the tone: where the filter lets something through */
{
    float noise = usual_noise(w->mean, WIDE_BINS) + NOTHING, best = 0;
    w->found = 0;
    for (int i = 1; i < WIDE_BINS - 1; i++) {
        const float *m = &w->mean[i], *l = &w->least[i];
        if (m[0] < PRESENT * noise || m[0] < m[-1] || m[0] < m[1])
            continue;
        float all = m[-1] + m[0] + m[1], hz = ((float)(i - SIDE - 1) + (m[1] - m[-1]) / all) * WIDE_BIN;
        if (hz < from || hz > to)
            continue;
        float keyed = all - 1.5f * (l[-1] + l[0] + l[1]);
        float score = (keyed > all / 4 ? keyed : CARRIER * all) / (1 + hz * hz * (1 / (NEAR * NEAR)));
        if (score > best) {
            best = score;
            w->found = 1;
            w->hz = (int)(hz + 1000.5f) - 1000;
        }
    }
}

/* From the main loop. x and the two tables are the decoder's. */
static void find(struct finder *w, struct decoder *d, float from, float to)
{
    unsigned waiting = w->in - w->done;
    if (waiting < WIDE_HOP)
        return;
    if (waiting > WIDE - FFT)                                 /* the main loop was away for too long: leave some out */
        w->done = w->in - WIDE_HOP;
    w->done += WIDE_HOP;
    transform(d, w->ring, WIDE, w->done);
    float power[WIDE_BINS], all = 0;
    for (int i = 0; i < WIDE_BINS; i++)
        all += power[i] = square(d->x[(i - SIDE - 1) & (FFT - 1)]);
    if (!(all < 1e30f))                                       /* not a number: a filter has overflowed. That must not stay */
        return;
    if (w->skip > 0) {
        w->skip--;
        return;
    }
    w->heard = w->heard < LONG ? w->heard + 1 : LONG;
    for (int i = 0; i < WIDE_BINS; i++) {
        float more = w->least[i] * 1.03f;
        w->mean[i] = w->heard == 1 ? power[i] : w->mean[i] + (power[i] - w->mean[i]) / (float)w->heard;
        w->least[i] = w->heard > 1 && more < power[i] ? more : power[i];
    }
    if (w->heard >= SOON)
        look(w, from, to);
}
