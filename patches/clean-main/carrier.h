/* Full power from the first dit of CW.
 *
 * Stock's gain starts at -40 dB after power-on, a new power, a new mode and TUNE, and goes up by 0.008 of the difference in each block, and
 * only while the key is down: about eight dits. Here the gain that a band needed is remembered for it, and the next start is 1 dB below that.
 * On a band that is new since power-on it is measured in the first dit. Either way the rest is made up for as soon as the power is known.
 * After that, all is up to stock's control again, and at any time it takes back what is too much, at once, also for a bad match. */
enum { BANDS = 10, SETTLES = 6, TRIES = 3 };                  /* the power comes some blocks after what was sent: 4 ms */
#define FLAT 0.749f                                           /* a carrier has 0.75, but at its edges */
#define NO_GAIN (-39.0f)                                      /* dB. Stock starts at -40, and may have changed it already */
#define LEAST_GAIN (-60.0f)                                   /* dB. Stock never went below -40, which is too much for 0.1 W with a good amplifier */
#define SENSED 0.5f                                           /* W: for less than that the sensor is not good */
#define UP 6.0f                                               /* dB at a time, until there is that much */
#define CAREFUL 3.0f                                          /* the same, for less than 1 W */
#define STEP 2.0f                                             /* dB in a block */
#define SPARE 1.0f                                            /* dB below what should be right */

struct finder {
    unsigned magic;
    int band, next, blocks, tries, sure;                      /* blocks: for so long gain and carrier have not changed */
    float wanted, left, before, least;                        /* dB; dB still to go up; W in the last block; dB that the last step up should give */
    struct known { float amplifier, highest, wanted; } known[BANDS];          /* dB from the gain to the power: the last, the highest ever, and
                                                               * at which power. 0 = not known */
};

static int band_of(unsigned hz)                               /* as stock divides them for its filters, and for the bias of the amplifier */
{
    static const unsigned short ends[BANDS - 1] = {200, 400, 600, 800, 1050, 1450, 1850, 2150, 2500};        /* 10 kHz */
    int band = 0;
    while (band < BANDS - 1 && hz > ends[band] * 10000u)
        band++;
    return band;
}

/* The new gain, once for each block, after this one has got its own. power is in W, with what stock adds to it for a bad match and a low supply. */
static float find(struct finder *f, float gain, float power, float wanted, int first, int flat, int band, float up)
{
    struct known *known = &f->known[band];
    float got = decibels(1 + 1000 * power), less = wanted - got;
    if ((first && (band != f->band || gain < NO_GAIN)) || wanted != f->wanted) {
        float amplifier = !known->amplifier || wanted < known->wanted - 0.5f ? known->highest : known->amplifier;
        if (amplifier > 0 && (gain < NO_GAIN || band != f->band)) {
            gain = wanted - amplifier - SPARE;
            gain = gain > 0 ? 0 : gain > LEAST_GAIN ? gain : LEAST_GAIN;
        }
        f->band = band;
        f->wanted = wanted;
        f->blocks = f->tries = f->sure = 0;
        f->left = f->before = f->least = 0;
        return gain;
    }
    int settled = f->blocks >= SETTLES && (power < f->before * 1.05f || f->blocks > 2 * SETTLES);
    f->blocks = flat ? f->blocks + 1 : 0;
    f->before = power;
    if (less < 0)                                             /* stock takes it back */
        f->left = 0;
    if (f->left > 0) {
        float step = f->left < STEP ? f->left : STEP;
        f->left -= step;
        f->blocks = 0;
        return gain + step < 0 ? gain + step : 0;
    }
    if (!flat || !settled)
        return gain;
    if (power > SENSED && got - gain > known->highest)
        known->highest = got - gain;
    if (!f->sure && !(less < 0.3f || gain >= 0 || f->tries == TRIES || got < f->least)) {
        f->left = power < SENSED && less > up ? up : less > 3 ? less - SPARE : less;
        if (power > SENSED) {
            f->least = got + f->left * 0.5f;                  /* or it is at its end */
            f->tries++;
        }
        f->blocks = 0;
        return gain;
    }
    if (power > SENSED && (less < 0.5f || (!f->sure && (!known->amplifier || wanted != known->wanted)))) {
        /* An amplifier at its end is driven on and on by stock. The next start is where it began to be too much, not where that was */
        known->amplifier = (less < 0.5f ? got : wanted) - gain;
        known->wanted = wanted;
    }
    f->sure = 1;
    return gain;
}
