/* Which antenna it is, and which coils and capacitors match it. hook.c has the radio: sample(), move_relays(), and the notes for the log.
 *
 * The tuner is a row of 8 coils from the transmitter to the antenna, and 8 capacitors to ground on one end of it or the other.
 *
 * 1. Without any of them, and as it was saved for these 100 kHz.
 * 2. Four settings that tell a lot. From what comes back with each of them follows what the antenna is, and from that, which coils and capacitors
 *    match it best, out of all 131,072 settings.
 * 3. It tries that one. If it reads as it should, that is it. Else the antenna is worked out again, with this reading, too.
 *
 * What the parts and the sensors are was worked out from the logs of one radio (docs/findings.md). The sensor of the reflected power shows nothing
 * at all below an SWR of about 1.5: every match looks perfect there, and only the calculation tells where the middle of that is. If the readings do
 * not fit to these parts, others are tried, and if that does not help either, small steps from the best reading. */

struct complex { float re, im; };
struct reading { unsigned word; float m, weight; };           /* what the relays were told, and what came back: 0 nothing to be seen, 1 all of it */
struct line { struct complex a, b, c, d; };                   /* for an antenna g the sensors see |a + b g| / |c + d g| */
enum { READINGS = 64, MOST_STEPS = 52, MOST_TURNS = 3, PARTS = 8 };

static const float COILS_UH[PARTS] = {0.0377f, 0.0674f, 0.1111f, 0.1635f, 0.376f, 0.7766f, 1.433f, 3.146f};
static const float CAPACITORS_PF[PARTS] = {11.4f, 28.2f, 50.7f, 115.0f, 205.2f, 483.3f, 935.8f, 1732.0f};
#define STRAY_UH 0.0762f                                      /* always there: in the row of coils ... */
#define STRAY_PF 33.3f                                        /* ... with the capacitors, on their side ... */
#define RADIO_PF 48.6f                                        /* ... at the transmitter ... */
#define ANTENNA_PF 10.7f                                      /* ... at the antenna ... */
#define ACROSS_PF 0.1f                                        /* ... and across each coil */
#define LOSS 0.015f                                           /* of the capacitors */
static const struct complex LEAK = {0.013f, -0.0305f};        /* of what goes out, to the other sensor. At 14 MHz; twice that at half of it */
static const struct complex SOURCE = {-0.0538f, 0.0173f};     /* and of what comes back */
#define GAIN 1.059f
#define KNEE 0.1833f                                          /* V that the sensors' diodes take, and how softly they begin */
#define SOFT 0.0273f

#define BLIND 0.002f                                          /* V: less than that is nothing */
#define FAIR 0.24f                                            /* 1.6: worse than that, and stock's search has a go, too */
#define USABLE 0.5f                                           /* 3.0: worse than that is no match */
#define NOTHING_THERE 0.92f                                   /* 24: no antenna, or none for this band */
#define GOOD_ALREADY 0.1f                                     /* 1.2: without the tuner. Then it stays out */
#define AS_GOOD 0.04f                                         /* not worth moving the relays for */
#define FITS 6.0f                                             /* per reading: the parts are what we think */

struct search {
    struct reading seen[READINGS];
    struct line lines[READINGS];
    unsigned char coils[256], capacitors[256];                /* all sums of them, by size */
    int count;
    float omega, band;                                        /* 2 pi MHz; what the frequency does to LEAK */
    struct complex antenna;                                   /* its reflection */
    float coil, capacitor, error;                             /* what the parts are, times what we think; how badly the readings fit to it */
    float possible;                                           /* the least that can come back with any setting, by calculation */
    float zero[2];                                            /* what the sensors show without power, in steps of the converter */
    unsigned last;                                            /* what the relays were told last */
    int settle, lessons;                                      /* so many samples after that they have moved, and how often that was seen */
    int lost;                                                 /* readings in a row without any power */
};
#define SEARCH ((struct search *)0x2000f000)                  /* unused: stock's heap ends before 0x2000e800, and noise-main begins at 0x20014800 */

enum { COILS = 0xff, CAPACITORS_AT = 8, IN = 1 << 22, AT_ANTENNA = 1 << 23, SETTING = COILS | COILS << CAPACITORS_AT | AT_ANTENNA };
static unsigned setting(int coils, int capacitors, unsigned side) { return (unsigned)coils | (unsigned)capacitors << CAPACITORS_AT | side; }
static int least(int a, int b) { return a < b ? a : b; }
static int most(int a, int b) { return a > b ? a : b; }
static float size(float x) { return x < 0 ? -x : x; }

static struct complex plus(struct complex a, struct complex b) { return (struct complex){a.re + b.re, a.im + b.im}; }
static struct complex minus(struct complex a, struct complex b) { return (struct complex){a.re - b.re, a.im - b.im}; }
static struct complex times(struct complex a, struct complex b) { return (struct complex){a.re * b.re - a.im * b.im, a.re * b.im + a.im * b.re}; }
static struct complex over(struct complex a, struct complex b)
{
    float d = 1 / (b.re * b.re + b.im * b.im);
    return (struct complex){(a.re * b.re + a.im * b.im) * d, (a.im * b.re - a.re * b.im) * d};
}
static float square(struct complex a) { return a.re * a.re + a.im * a.im; }

/* ---- the parts ---- */

static float sum_of(const float *parts, unsigned bits)
{
    float sum = 0;
    for (; bits; bits >>= 1, parts++)
        if (bits & 1)
            sum += *parts;
    return sum;
}
static float reactance(unsigned coils)                        /* in units of 50 ohms. A little more than each coil alone, from what is across it */
{
    float l = sum_of(COILS_UH, coils) * SEARCH->coil, x = 0;
    if (coils & 0xc0) {
        for (int i = 0; i < PARTS; i++)
            if (coils >> i & 1) {
                float one = SEARCH->omega * COILS_UH[i] * SEARCH->coil;
                x += one / (1 - one * SEARCH->omega * ACROSS_PF * 1e-6f);
            }
    } else
        x = SEARCH->omega * l;
    return (x + SEARCH->omega * STRAY_UH) / 50;
}
static struct complex admittance(float pf, float loss)        /* the same, of capacitors */
{
    float b = SEARCH->omega * pf * 50e-6f;
    return (struct complex){b * loss, b};
}
static struct complex capacitance(unsigned capacitors)
{
    return admittance(sum_of(CAPACITORS_PF, capacitors) * SEARCH->capacitor + STRAY_PF, LOSS);
}

static void sort_parts(void)
{
    for (int kind = 0; kind < 2; kind++) {
        const float *parts = kind ? CAPACITORS_PF : COILS_UH;
        unsigned char *order = kind ? SEARCH->capacitors : SEARCH->coils;
        for (int i = 0; i < 256; i++) {
            float value = sum_of(parts, (unsigned)i);
            int at = i;
            for (; at && sum_of(parts, order[at - 1]) > value; at--)
                order[at] = order[at - 1];
            order[at] = (unsigned char)i;
        }
    }
}

struct ends { struct complex volts, amperes; };               /* at one end of the tuner, times 50 ohms */
static struct ends through(struct ends e, float x, struct complex capacitors, unsigned side)   /* from the antenna's end to the transmitter's */
{
    struct complex ends = admittance(ANTENNA_PF, 0), coil = {0, x}, radio = admittance(RADIO_PF, 0);
    if (side)
        ends = plus(ends, capacitors);
    else
        radio = plus(radio, capacitors);
    e.amperes = plus(e.amperes, times(ends, e.volts));
    e.volts = plus(e.volts, times(coil, e.amperes));
    e.amperes = plus(e.amperes, times(radio, e.volts));
    return e;
}

static void draw_line(struct line *line, unsigned word)       /* what the sensors see of any antenna, with this setting */
{
    struct complex one = {1, 0}, none = {-1, 0}, leak = {LEAK.re * SEARCH->band, LEAK.im * SEARCH->band};
    struct complex c = capacitance(word >> CAPACITORS_AT & COILS);
    float x = reactance(word & COILS);
    struct ends still = through((struct ends){one, one}, x, c, word & AT_ANTENNA), more = through((struct ends){one, none}, x, c, word & AT_ANTENNA);
    struct complex forward[2] = {plus(still.volts, still.amperes), plus(more.volts, more.amperes)};
    struct complex back[2] = {minus(still.volts, still.amperes), minus(more.volts, more.amperes)};
    line->a = plus(back[0], times(leak, forward[0])), line->b = plus(back[1], times(leak, forward[1]));
    line->c = plus(forward[0], times(SOURCE, back[0])), line->d = plus(forward[1], times(SOURCE, back[1]));
}
static float seen_by_sensors(const struct line *l, struct complex g)
{
    struct complex over_ = plus(l->a, times(l->b, g)), under = plus(l->c, times(l->d, g));
    return GAIN * root(square(over_) / square(under));
}

static struct ends antenna_ends(void)
{
    return (struct ends){{1 + SEARCH->antenna.re, SEARCH->antenna.im}, {1 - SEARCH->antenna.re, -SEARCH->antenna.im}};
}
static float truly(struct ends antenna, unsigned word)        /* the square of the reflection itself, that the sensors may not see */
{
    struct ends e = through(antenna, reactance(word & COILS), capacitance(word >> CAPACITORS_AT & COILS), word & AT_ANTENNA);
    return square(minus(e.volts, e.amperes)) / square(plus(e.volts, e.amperes));
}
static float expected(unsigned word) { return root(truly(antenna_ends(), word)); }

/* ---- which antenna is it ---- */

static float misfit(struct complex g)                         /* 0 = it explains all readings, 1 for each one is normal */
{
    float sum = 0;
    for (int i = 0; i < SEARCH->count; i++) {
        const struct reading *r = &SEARCH->seen[i];
        float d = seen_by_sensors(&SEARCH->lines[i], g) - (r->m < 0 ? -r->m : r->m);
        if (r->m < 0 && d < 0)                                /* it shows nothing, and that is less than this */
            continue;
        d = d * d * r->weight;
        sum += d < 40 ? d : 40;                               /* one wrong reading does not spoil it all */
    }
    return sum;
}
static void take_parts(float coil, float capacitor)
{
    SEARCH->coil = coil, SEARCH->capacitor = capacitor;
    for (int i = 0; i < SEARCH->count; i++)
        draw_line(&SEARCH->lines[i], SEARCH->seen[i].word);
}

struct guess { struct complex g; float coil, capacitor, error; };
static void refine(struct guess *q, int parts_too)
{
    static const signed char ways[12][4] = {{10, 0, 0, 0}, {-10, 0, 0, 0}, {0, 10, 0, 0}, {0, -10, 0, 0}, {7, 7, 0, 0}, {7, -7, 0, 0}, {-7, 7, 0, 0},
                                            {-7, -7, 0, 0}, {0, 0, 1, 0}, {0, 0, -1, 0}, {0, 0, 0, 1}, {0, 0, 0, -1}};
    float step = 0.006f;
    for (int turn = 0; turn < 40 && step > 0.0001f; turn++) {
        struct guess from = *q;
        for (int i = 0; i < (parts_too ? 12 : 8); i++) {
            struct guess p = {{from.g.re + step * (float)ways[i][0], from.g.im + step * (float)ways[i][1]},
                              from.coil * (1 + 15 * step * (float)ways[i][2]), from.capacitor * (1 + 15 * step * (float)ways[i][3]), 0};
            if (square(p.g) > 0.985f)
                continue;
            if (parts_too)
                take_parts(p.coil, p.capacitor);
            p.error = misfit(p.g);
            if (p.error < q->error)
                *q = p;
        }
        if (q->error >= from.error)
            step *= 0.5f;
    }
}

static struct guess fit_with(float coil, float capacitor, int parts_too)       /* the best antenna for these parts */
{
    static const struct ring { float radius, cosine, sine; int points; } rings[] = {               /* of 360 degrees / points */
        {0, 1, 0, 1}, {0.12f, 0.70710678f, 0.70710678f, 8}, {0.24f, 0.90096887f, 0.43388374f, 14}, {0.36f, 0.95105652f, 0.30901699f, 20},
        {0.48f, 0.97094182f, 0.23931566f, 26}, {0.60f, 0.98078528f, 0.19509032f, 32}, {0.70f, 0.98636130f, 0.16459459f, 38},
        {0.78f, 0.98883083f, 0.14904227f, 42}, {0.85f, 0.99068595f, 0.13616665f, 46}, {0.91f, 0.99211470f, 0.12533323f, 50},
        {0.955f, 0.99323836f, 0.11609291f, 54}, {0.98f, 0.99452190f, 0.10452846f, 60}};
    enum { TRIES = 4 };
    struct guess top[TRIES], here = {{0, 0}, coil, capacitor, 0};
    for (int i = 0; i < TRIES; i++)
        top[i] = here, top[i].error = 1e9f;
    take_parts(coil, capacitor);
    for (unsigned k = 0; k < sizeof rings / sizeof *rings; k++) {
        const struct ring *r = &rings[k];
        here.g = (struct complex){r->radius, 0};
        for (int n = 0; n < r->points; n++) {
            here.error = misfit(here.g);
            for (int i = 0; i < TRIES; i++)
                if (here.error < top[i].error) {
                    if (i && square(minus(here.g, top[i - 1].g)) < 0.02f)      /* the same valley */
                        break;
                    if (square(minus(here.g, top[i].g)) >= 0.02f)
                        for (int j = TRIES - 1; j > i; j--)
                            top[j] = top[j - 1];
                    top[i] = here;
                    break;
                }
            here.g = times(here.g, (struct complex){r->cosine, r->sine});
        }
    }
    for (int i = 0; i < TRIES; i++) {
        if (top[i].error > 1e8f)
            break;
        refine(&top[i], 0);
        if (top[i].error < top[0].error)
            top[0] = top[i];
    }
    if (parts_too)
        refine(&top[0], 1);
    return top[0];
}

/* Which antenna explains the readings best? If none does, the parts are a bit different from what we think. */
static void fit(void)
{
    static const float others[4][2] = {{0.83f, 1}, {1.2f, 1}, {1, 0.83f}, {1, 1.2f}};
    struct guess best = fit_with(1, 1, 0);
    if (best.error > FITS * (float)SEARCH->count && SEARCH->count > 5)
        for (int i = 0; i < 4; i++) {
            struct guess q = fit_with(others[i][0], others[i][1], 1);
            if (q.error < best.error * (best.coil == 1 && best.capacitor == 1 ? 0.7f : 1))
                best = q;
        }
    take_parts(best.coil, best.capacitor);
    SEARCH->antenna = best.g;
    SEARCH->error = best.error / (float)most(1, SEARCH->count);
}

/* ---- which setting is the best for it ---- */

static int nearest(const unsigned char *order, const float *parts, float value)                /* the first one that is not smaller */
{
    int low = 0, high = 255;
    while (low < high) {
        int middle = (low + high) / 2;
        if (sum_of(parts, order[middle]) < value)
            low = middle + 1;
        else
            high = middle;
    }
    return low;
}

/* Out of all. For each capacitor at the antenna, or for each coil, it follows how much of the other is needed. */
static unsigned aim(float *m)
{
    struct ends antenna = antenna_ends();
    struct complex y = over(antenna.amperes, antenna.volts), stray = admittance(ANTENNA_PF, 0), radio = admittance(RADIO_PF, 0);
    float per_coil = 50 / (SEARCH->omega * SEARCH->coil), per_capacitor = 1 / (SEARCH->omega * 50e-6f * SEARCH->capacitor), best = 4;
    struct complex one = {1, 0};
    unsigned word = 0;
    y = plus(y, stray);
    for (unsigned i = 0; i < 512; i++) {
        unsigned some = i & 255, side = i >> 8 ? AT_ANTENNA : 0;
        int at;
        if (side) {
            struct complex z = over(one, plus(y, capacitance(some)));
            float x = radio.im * z.re * z.re - z.im;
            at = nearest(SEARCH->coils, COILS_UH, x * per_coil - STRAY_UH / SEARCH->coil);
        } else {
            struct complex z = over(one, y);
            z.im += reactance(some);
            at = nearest(SEARCH->capacitors, CAPACITORS_PF, (-over(one, z).im - radio.im) * per_capacitor - STRAY_PF / SEARCH->capacitor);
        }
        for (int j = most(0, at - 1); j <= at; j++) {
            unsigned w = side ? setting(SEARCH->coils[j], (int)some, side) : setting((int)some, SEARCH->capacitors[j], 0);
            float e = truly(antenna, w);
            if (e < best)
                best = e, word = w;
        }
    }
    *m = root(best);
    return word;
}

/* ---- measuring ---- */

/* Samples are half a ms apart. The relays need up to 7 ms, and the sensor for what comes back takes some more to fade: the first readings wait for
 * 12 ms, and see when it stops to change. Later ones wait as long as the slowest so far, and a little more. If it still changes then, they go on
 * until it does not. Only what comes back in proportion to what goes out counts: the power itself is still coming up all the time. */
enum { TAKE = 6, SLOW = 24, MARGIN = 3, LONGEST = 48, GIVE_UP = 3 };
#define LITTLE 124.0f                                         /* 0.1 V from the sensor: less than half a watt */
#define FADING 40.0f                                          /* so little may be left from before, and each step of the converter counts */

static float below_zero(float x)                              /* e to the x, for x from -8 to 0 */
{
    float y = 1 + x / 64;
    for (int i = 0; i < 6; i++)
        y *= y;
    return y;
}
static float logarithm(float x)                               /* for x from 0.05 to 1 */
{
    float sum = 0, t, u;
    for (; x < 0.7f; x *= 2)
        sum -= 0.69314718f;
    t = (x - 1) / (x + 1), u = t * t;
    return sum + 2 * t * (1 + u * (0.33333333f + u * 0.2f));
}
static float waves(float volts)                               /* what is on the line, from what its sensor shows: more by the diode's KNEE */
{
    float x = volts / SOFT;
    return x > 8 ? volts + KNEE : volts + KNEE + SOFT * logarithm(1 - below_zero(-x));
}
/* What comes back, or, if nothing can be seen, minus the most that it can be. */
static float reflection(float forward, float back)
{
    float f = (forward - SEARCH->zero[0]) / 1241, b = (back - SEARCH->zero[1]) / 1241, m;
    if (forward < LITTLE)
        return 1;
    m = waves(b > BLIND ? b : BLIND) / waves(f);
    if (b <= BLIND)
        return -m;
    return m < 1.3f ? m : 1.3f;
}
static float level(float m) { return m < 0 ? 0 : m < 1 ? m : 1; }              /* to compare: all that is blind is the same */

static float look(unsigned word, int take, char why)          /* sets the relays, and measures */
{
    float f[LONGEST], b[LONGEST], forward = 0, back = 0, m;
    int n = 0, moves = word != SEARCH->last, wait = !moves ? 0 : SEARCH->lessons < 2 ? most(SLOW, SEARCH->settle) : SEARCH->settle, arrived = 0;
    note_look(word, why, wait);
    if (moves)
        move_relays(word), SEARCH->last = word;
    while (n < LONGEST) {
        float half[2][2] = {{0, 0}, {0, 0}};
        sample(&f[n], &b[n]);
        if (++n < wait + take)
            continue;
        for (int i = 0; i < take; i++)
            half[2 * i / take][0] += f[n - take + i], half[2 * i / take][1] += b[n - take + i];
        float still = half[1][1] < FADING * (float)(take / 2) ? 0.0012f : 0.008f;
        if (size(half[0][1] * half[1][0] - half[1][1] * half[0][0]) <= still * half[0][0] * half[1][0])
            break;
    }
    for (int i = n - take; i < n; i++)
        forward += f[i], back += b[i];
    for (int i = 0; i < n - take; i++)
        if (size(b[i] * forward - back * f[i]) > 0.03f * f[i] * forward)
            arrived = i + 1;
    if (moves && arrived) {
        SEARCH->settle = least(SLOW + TAKE, most(SEARCH->settle, arrived + MARGIN));
        SEARCH->lessons += size(b[0] * forward - back * f[0]) > 0.08f * f[0] * forward;
    }
    forward /= (float)take, back /= (float)take;
    m = reflection(forward, back);
    SEARCH->lost = forward < LITTLE ? SEARCH->lost + 1 : 0;
    note_result(forward, back, m);
    return m;
}

static struct reading *seen(unsigned word)
{
    for (int i = 0; i < SEARCH->count; i++)
        if (SEARCH->seen[i].word == word)
            return &SEARCH->seen[i];
    return 0;
}
static void keep(unsigned word, float m)
{
    float sure = m < 0 ? 0.02f : m < 0.25f ? 0.035f : 0.012f + 0.025f * m;                      /* the diode hardly begins */
    if (SEARCH->count == READINGS || SEARCH->lost || seen(word))
        return;
    draw_line(&SEARCH->lines[SEARCH->count], word);
    SEARCH->seen[SEARCH->count++] = (struct reading){word, m, 1 / (sure * sure)};
}
static float read(unsigned word, char why)                    /* each setting only once */
{
    const struct reading *known = seen(word);
    float m;
    if (known)
        return known->m;
    if (SEARCH->count == READINGS || SEARCH->lost >= GIVE_UP)
        return 1;
    m = look(word, TAKE, why);
    keep(word, m);
    return m;
}

/* ---- the search ---- */

static int as_calculated(const struct reading *r)             /* one of those seen: does it read as it should? */
{
    float should;
    if (!r || SEARCH->error > FITS)
        return 0;
    should = seen_by_sensors(&SEARCH->lines[r - SEARCH->seen], SEARCH->antenna);
    return r->m < 0 ? should < 0.08f - r->m : size(r->m - should) < 0.08f;
}
static int by_numbers(const struct reading *r) { return as_calculated(r) && r->m < 0.4f; }     /* near a match they say more than the sensors */
static float judged(unsigned word)                            /* what really comes back, as far as we know */
{
    const struct reading *r = seen(word);
    return !r ? 2 : by_numbers(r) ? expected(word) : size(r->m);
}
static unsigned best_seen(void)
{
    unsigned best = 0;
    float least_ = 2;
    for (int i = 0; i < SEARCH->count; i++) {
        float m = judged(SEARCH->seen[i].word);
        if (m < least_)
            least_ = m, best = SEARCH->seen[i].word;
    }
    return best;
}

static void step_around(unsigned word)                        /* small steps, but larger ones first */
{
    static const signed char ways[8][2] = {{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {-1, -1}, {1, -1}, {-1, 1}};
    unsigned side = word & AT_ANTENNA;
    int at[2] = {(int)(word & COILS), (int)(word >> CAPACITORS_AT & COILS)}, step[2] = {most(1, at[0] / 8), most(1, at[1] / 8)};
    float m = level(read(word, 'r'));
    while (m > 0 && SEARCH->count < MOST_STEPS && SEARCH->lost < GIVE_UP) {
        int better = 0, smallest = step[0] == 1 && step[1] == 1;
        for (int way = 0; way < (smallest && !better ? 8 : 4) && m > 0; way++) {
            for (;;) {                                        /* on as long as it helps */
                int l = least(255, most(0, at[0] + ways[way][0] * step[0])), c = least(255, most(0, at[1] + ways[way][1] * step[1]));
                float now = level(read(setting(l, c, side), 'r'));
                if (now >= m - 0.002f)
                    break;
                m = now, at[0] = l, at[1] = c, better = 1;
                if (m <= 0)
                    break;
            }
        }
        if (better)
            continue;
        if (smallest)
            break;
        for (int i = 0; i < 2; i++)
            step[i] = most(1, step[i] / 2);
    }
}

static int number_for(const unsigned char *order, const float *parts, float value) { return order[nearest(order, parts, value)]; }

static void by_calculation(void)                              /* tries what the calculation says until that is right */
{
    for (int turn = 0; turn < 7 && SEARCH->lost < GIVE_UP; turn++) {
        float m;
        unsigned word;
        fit();
        if (judged(0) < GOOD_ALREADY)
            break;
        word = aim(&m);
        SEARCH->possible = m;
        if (judged(best_seen()) < m + 0.01f || seen(word) || (turn > 2 && judged(best_seen()) > NOTHING_THERE))
            break;
        read(word, 'a');
    }
}

static int no_better(float m)                                 /* than this, with any setting: then there is no use in going on */
{
    return SEARCH->error < FITS && m < SEARCH->possible + 0.06f;
}

static enum how find(int saved, unsigned *word)               /* saved: the setting for this frequency, or -1 */
{
    float l = 50 / SEARCH->omega, c = 1 / (SEARCH->omega * 50e-6f), best;      /* uH and pF that are 50 ohms */
    int coils[2] = {number_for(SEARCH->coils, COILS_UH, l * 0.7f), number_for(SEARCH->coils, COILS_UH, l)};
    int some[2] = {number_for(SEARCH->capacitors, CAPACITORS_PF, c * 0.7f), number_for(SEARCH->capacitors, CAPACITORS_PF, c)};
    unsigned probes[] = {setting(0, some[0], 0), setting(coils[0], 0, 0), setting(coils[1], some[1], 0), setting(coils[1], some[1], AT_ANTENNA)};
    read(0, 'b');
    if (saved > 0)
        read((unsigned)saved, 's');
    for (unsigned i = 0; i < sizeof probes / sizeof *probes; i++)
        read(probes[i], 'p');
    by_calculation();
    /* The readings do not fit to our parts, or it cannot be matched any better. */
    int nothing = judged(best_seen()) > NOTHING_THERE && SEARCH->error < FITS;
    for (int turn = 0; turn <= MOST_TURNS && !nothing && SEARCH->lost < GIVE_UP; turn++) {
        int was = SEARCH->count;
        float m = judged(best_seen());
        if (m < FAIR || no_better(m))
            break;
        step_around(best_seen());
        if (judged(best_seen()) < FAIR || (turn && judged(best_seen()) > NOTHING_THERE))
            break;
        fit();
        *word = aim(&m);
        if (!seen(*word))
            step_around(*word);
        if (SEARCH->count == was)
            break;
    }
    *word = best_seen();
    best = judged(*word) + AS_GOOD;
    if (judged(0) < (best + AS_GOOD > GOOD_ALREADY ? best + AS_GOOD : GOOD_ALREADY))
        *word = 0;
    else if (saved > 0 && judged((unsigned)saved) < best)
        *word = (unsigned)saved;
    return !*word ? THROUGH : (int)*word == saved ? FROM_MEMORY : CALCULATED;
}
