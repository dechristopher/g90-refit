/* Which antenna it is, and which coils and capacitors match it. hook.c has the radio: sample(), move_relays(), and the notes for the log.
 *
 * The tuner is a row of 8 coils from the transmitter to the antenna, and 8 capacitors to ground on one end of it or the other.
 *
 * 1. Without any of them: good enough?
 * 2. As it was saved for these 100 kHz: then small steps from there.
 * 3. Else six settings that tell a lot. From what the reflection is with each of them follows which impedance the antenna has, and from
 *    that, which coils and capacitors match it. Every further reading makes that better.
 * 4. Small steps from the best one.
 *
 * Nobody knows what the parts really are, so COIL and CAPACITOR are a guess. If they are up to a quarter off, the readings show it, and then
 * it calculates with others. The small steps do not depend on them at all. If they do not get anywhere, it asks the readings once more, and then the
 * parts may be anything. */

struct antenna { float r, x; };                               /* impedance, in units of 50 ohms */
struct parts { float coil, stray_coil, capacitor, stray_capacitor; };         /* reactance of a step, and what is always there. The same units */
struct reading { unsigned word; float m, weight; };           /* what the relays were told, and the reflection: 0 matched, 1 all comes back */
enum { READINGS = 96, MOST_STEPS = 80, MOST_TURNS = 3 };

#define COIL 0.05e-6f                                         /* H and F, the smallest one of each. The others are twice, 4 times ... that */
#define CAPACITOR 10e-12f
#define STRAY_COIL 0.04e-6f
#define STRAY_CAPACITOR 15e-12f
#define LOSS (1 / 120.0f)                                     /* of a coil */
#define GOOD 0.048f                                           /* SWR 1.10: nothing more to do */
#define GOOD_ALREADY 0.072f                                   /* 1.16: without the tuner, or as it was saved */
#define FAIR 0.2f                                             /* 1.5: worse than that, and stock's search has a go, too */
#define USABLE 0.5f                                           /* 3.0: worse than that is no match */
#define NOTHING_THERE 0.82f                                   /* 10: no antenna, or none for this band */

struct search {
    struct reading seen[READINGS];
    int count;
    float omega;                                              /* 2 pi f */
    struct antenna antenna;
    struct parts parts;                                       /* that fit best */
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

static struct parts parts_of(float coil, float capacitor)     /* times what we think that they are */
{
    float x = SEARCH->omega / 50, b = SEARCH->omega * 50;
    return (struct parts){x * COIL * coil, x * STRAY_COIL, b * CAPACITOR * capacitor, b * STRAY_CAPACITOR};
}

/* The reflection that this antenna would show with this setting. */
static float shown(struct antenna a, unsigned word, const struct parts *p)
{
    float x = p->coil * (float)(word & COILS) + p->stray_coil, r = a.r, i = a.x, d;
    float b = p->capacitor * (float)(word >> CAPACITORS_AT & COILS) + p->stray_capacitor;
    if (word & AT_ANTENNA) {
        d = 1 / (r * r + i * i);
        r *= d, i = b - i * d;
        d = 1 / (r * r + i * i);
        r = r * d + x * LOSS, i = x - i * d;
    } else {                                                  /* that is the admittance in the end, and its reflection is as large */
        r += x * LOSS, i += x;
        d = 1 / (r * r + i * i);
        r *= d, i = b - i * d;
    }
    return root(((r - 1) * (r - 1) + i * i) / ((r + 1) * (r + 1) + i * i));
}

/* ---- which antenna is it ---- */

struct point { float re, im; };                               /* the antenna's own reflection */
static struct antenna antenna_at(struct point p)
{
    float square = p.re * p.re + p.im * p.im, d = 1 / (1 - 2 * p.re + square);
    return (struct antenna){(1 - square) * d, 2 * p.im * d};
}
static float misfit(struct point p, const struct parts *parts)                /* 0 = it explains all readings */
{
    struct antenna a = antenna_at(p);
    float sum = 0;
    for (int i = 0; i < SEARCH->count; i++) {
        float d = shown(a, SEARCH->seen[i].word, parts) - SEARCH->seen[i].m;
        sum += d * d * SEARCH->seen[i].weight;
    }
    return sum;
}

struct guess { struct point p; float coil, capacitor; };       /* what the parts are, times what we think */
static float misfit_of(const struct guess *g)
{
    struct parts parts = parts_of(g->coil, g->capacitor);
    return misfit(g->p, &parts);
}
static float refine(struct guess *g, float best, int parts_too)
{
    static const signed char ways[12][4] = {{10, 0, 0, 0}, {-10, 0, 0, 0}, {0, 10, 0, 0}, {0, -10, 0, 0}, {7, 7, 0, 0}, {7, -7, 0, 0}, {-7, 7, 0, 0},
                                            {-7, -7, 0, 0}, {0, 0, 1, 0}, {0, 0, -1, 0}, {0, 0, 0, 1}, {0, 0, 0, -1}};
    float step = 0.008f;
    for (int turn = 0; turn < (parts_too ? 30 : 9) && step > 0.0002f; turn++) {
        struct guess from = *g;
        int better = 0;
        for (int i = 0; i < (parts_too ? 12 : 8); i++) {
            const signed char *way = ways[i];
            struct guess q = {{from.p.re + step * (float)way[0], from.p.im + step * (float)way[1]}, from.coil * (1 + 15 * step * (float)way[2]),
                              from.capacitor * (1 + 15 * step * (float)way[3])};
            float e;
            if (q.p.re * q.p.re + q.p.im * q.p.im < 0.97f && (e = misfit_of(&q)) < best)
                best = e, *g = q, better = 1;
        }
        if (!better)
            step *= 0.5f;
    }
    return best;
}

/* Which antenna and which parts explain the readings best? wide: the parts may be anything, else up to a quarter off, and not at all with few
 * readings. */
static void fit(int wide)
{
    static const struct ring { float radius, cosine, sine; int points; } rings[] = {               /* of 360 degrees / points */
        {0, 1, 0, 1}, {0.12f, 0.70710678f, 0.70710678f, 8}, {0.24f, 0.90096887f, 0.43388374f, 14}, {0.36f, 0.95105652f, 0.30901699f, 20},
        {0.48f, 0.97094182f, 0.23931566f, 26}, {0.60f, 0.98078528f, 0.19509032f, 32}, {0.70f, 0.98636130f, 0.16459459f, 38},
        {0.78f, 0.98883083f, 0.14904227f, 42}, {0.85f, 0.99068595f, 0.13616665f, 46}, {0.91f, 0.99211470f, 0.12533323f, 50},
        {0.96f, 0.99323836f, 0.11609291f, 54}};
    static const float near[5][2] = {{1, 1}, {0.8f, 1}, {1.25f, 1}, {1, 0.8f}, {1, 1.25f}}, far[5] = {1, 0.67f, 1.5f, 0.45f, 2.2f};
    enum { TRIES = 3 };
    float best = 1e9f;
    for (int s = 0; s < (wide ? 25 : SEARCH->count > 7 ? 5 : 1); s++) {
        struct guess top[TRIES], here = {{0, 0}, wide ? far[s / 5] : near[s][0], wide ? far[s % 5] : near[s][1]};
        struct parts parts = parts_of(here.coil, here.capacitor);
        float error[TRIES] = {1e9f, 1e9f, 1e9f};
        for (int i = 0; i < TRIES; i++)
            top[i] = here;
        for (unsigned k = 0; k < sizeof rings / sizeof *rings; k++) {
            const struct ring *r = &rings[k];
            here.p = (struct point){r->radius, 0};
            for (int n = 0; n < r->points; n++) {
                float e = misfit(here.p, &parts);
                for (int i = 0; i < TRIES; i++)
                    if (e < error[i]) {
                        for (int j = TRIES - 1; j > i; j--)
                            error[j] = error[j - 1], top[j] = top[j - 1];
                        error[i] = e, top[i] = here;
                        break;
                    }
                here.p = (struct point){here.p.re * r->cosine - here.p.im * r->sine, here.p.re * r->sine + here.p.im * r->cosine};
            }
        }
        for (int i = 0; i < (wide ? 1 : TRIES); i++) {
            float e = refine(&top[i], error[i], wide);
            if (e < best * (s && !wide && best < 1e8f && !i ? 0.85f : 1)) {
                best = e;
                SEARCH->antenna = antenna_at(top[i].p);
                SEARCH->parts = parts_of(top[i].coil, top[i].capacitor);
            }
        }
    }
}

/* The coils and capacitors that match it best, on this side. */
static unsigned aim(unsigned side, float *m)
{
    static const unsigned char some[] = {0, 1, 2, 3, 4, 6, 8, 11, 16, 22, 32, 45, 64, 90, 128, 180, 255};
    enum { SOME = sizeof some };
    int at[2] = {0, 0}, step[2];
    *m = 2;
    for (int i = 0; i < SOME * SOME; i++) {
        float e = shown(SEARCH->antenna, setting(some[i / SOME], some[i % SOME], side), &SEARCH->parts);
        if (e < *m)
            *m = e, at[0] = some[i / SOME], at[1] = some[i % SOME];
    }
    for (int i = 0; i < 2; i++)
        step[i] = most(1, at[i] / 4);
    for (;;) {
        int from[2] = {at[0], at[1]}, better = 0;
        for (int way = 0; way < 9; way++) {
            int l = least(255, most(0, from[0] + (way / 3 - 1) * step[0])), c = least(255, most(0, from[1] + (way % 3 - 1) * step[1]));
            float e = shown(SEARCH->antenna, setting(l, c, side), &SEARCH->parts);
            if (e < *m)
                *m = e, at[0] = l, at[1] = c, better = 1;
        }
        if (better)
            continue;
        if (step[0] == 1 && step[1] == 1)
            return setting(at[0], at[1], side);
        for (int i = 0; i < 2; i++)
            step[i] = most(1, step[i] / 2);
    }
}

/* ---- measuring ---- */

/* Samples are half a ms apart. How long the relays take is not known either: the first readings wait for 12 ms, and see when it stops to
 * change. Later ones wait as long as the slowest so far, and a little more. If it still changes then, they go on until it does not. */
enum { TAKE = 6, SLOW = 24, MARGIN = 3, LONGEST = 48, GIVE_UP = 3 };
#define LITTLE 124.0f                                         /* 0.1 V from the sensor: less than half a watt */

static float reflection(float forward, float back)            /* sensors are not linear: stock's power meter has P = V (7 V + 3.5) */
{
    float f = forward / 1241, b = back / 1241, m;             /* V */
    if (forward < LITTLE)
        return 1;
    m = root(b * (7 * b + 3.5f) / (f * (7 * f + 3.5f)));
    return m < 1 ? m : 1;
}

static float look(unsigned word, int take, char why)          /* sets the relays, and measures */
{
    float f[LONGEST], b[LONGEST], forward = 0, back = 0, m;
    int n = 0, moves = word != SEARCH->last, wait = !moves ? 0 : SEARCH->lessons < 2 ? most(SLOW, SEARCH->settle) : SEARCH->settle, arrived = 0;
    note_look(word, why, wait);
    if (moves)
        move_relays(word), SEARCH->last = word;
    while (n < LONGEST) {
        float half[2] = {0, 0}, both = 0;
        sample(&f[n], &b[n]);
        if (++n < wait + take)
            continue;
        for (int i = 0; i < take; i++)
            half[2 * i / take] += b[n - take + i], both += f[n - take + i];
        if (size(half[0] - half[1]) < 0.006f * both)          /* 1 % of the power's voltage */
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
static float read(unsigned word, char why)                    /* each setting only once */
{
    const struct reading *known = seen(word);
    float m;
    if (known)
        return known->m;
    if (SEARCH->count == READINGS || SEARCH->lost >= GIVE_UP)
        return 1;
    m = look(word, TAKE, why);
    if (!SEARCH->lost)
        SEARCH->seen[SEARCH->count++] = (struct reading){word, m, 1 / (0.03f + 0.05f * m)};
    return m;
}

/* ---- the search ---- */

static struct reading best_seen(int tuned)                    /* tuned: only with coils or capacitors. Else without them, if that is as good */
{
    struct reading best = {0, 1, 0};
    for (int i = 0; i < SEARCH->count; i++) {
        struct reading r = SEARCH->seen[i];
        if (!r.word)
            r.m = tuned ? 2 : r.m - 0.01f;
        if (r.m < best.m)
            best = r;
    }
    if (!best.word && !tuned)
        best.m += 0.01f;
    return best;
}

static void step_around(unsigned word)                        /* small steps, but larger ones first */
{
    static const signed char ways[8][2] = {{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {-1, -1}, {1, -1}, {-1, 1}};
    unsigned side = word & AT_ANTENNA;
    int at[2] = {(int)(word & COILS), (int)(word >> CAPACITORS_AT & COILS)}, step[2] = {most(1, at[0] / 8), most(1, at[1] / 8)};
    float m = read(word, 'r');
    while (m > GOOD && SEARCH->count < MOST_STEPS && SEARCH->lost < GIVE_UP) {
        int better = 0, smallest = step[0] == 1 && step[1] == 1;
        for (int way = 0; way < (smallest && !better ? 8 : 4) && m > GOOD; way++) {
            for (;;) {                                        /* on as long as it helps */
                int l = least(255, most(0, at[0] + ways[way][0] * step[0])), c = least(255, most(0, at[1] + ways[way][1] * step[1]));
                float now = read(setting(l, c, side), 'r');
                if (now >= m - 0.002f)
                    break;
                m = now, at[0] = l, at[1] = c, better = 1;
                if (m <= GOOD)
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

static int steps_for(float x) { return x < 1 ? 1 : x > 255 ? 255 : (int)(x + 0.5f); }

static enum how find(int saved)                               /* the setting that is saved for this frequency, or -1 */
{
    struct parts p = parts_of(1, 1);
    float l = 1 / p.coil, c = 1 / p.capacitor;                /* so many of the smallest are 50 ohms */
    unsigned probes[] = {setting(0, steps_for(c * 0.7f), 0), setting(0, steps_for(c * 2), 0), setting(steps_for(l * 0.7f), 0, 0),
                         setting(steps_for(l * 2), 0, 0), setting(steps_for(l), steps_for(c), 0), setting(steps_for(l), steps_for(c), AT_ANTENNA)};
    if (read(0, 'b') <= GOOD_ALREADY)
        return THROUGH;
    if (saved > 0 && read((unsigned)saved, 's') < 0.3f) {
        if (read((unsigned)saved, 's') > GOOD_ALREADY)
            step_around((unsigned)saved);
        if (best_seen(1).m < 0.1f)
            return FROM_MEMORY;
    }
    for (unsigned i = 0; i < sizeof probes / sizeof *probes; i++)
        read(probes[i], 'p');
    for (int turn = 0; turn < 5 && SEARCH->lost < GIVE_UP; turn++) {
        float m[2];
        fit(0);
        unsigned at[2] = {aim(0, &m[0]), aim(AT_ANTENNA, &m[1])};
        int first = m[1] < m[0], other = !first;
        if (seen(at[first]))
            first = other;
        if (seen(at[first]))
            break;
        read(at[first], 'a');
        if (!turn && first != other && m[other] < m[first] + 0.03f)
            read(at[other], 'a');
        if (best_seen(1).m < 0.12f)
            break;
    }
    for (int turn = 0;; turn++) {
        int was = SEARCH->count;
        step_around(best_seen(1).word);
        if (best_seen(1).m <= 0.12f || turn == MOST_TURNS || (turn && best_seen(1).m > NOTHING_THERE))
            break;
        fit(1);                                               /* what do we have wrong? The parts, or the valley that it is in */
        for (unsigned side = 0; side <= AT_ANTENNA; side += AT_ANTENNA) {
            float m;
            unsigned word = aim(side, &m);
            if (best_seen(1).m > 0.12f && !seen(word))
                step_around(word);
        }
        if (SEARCH->count == was)
            break;
    }
    return best_seen(0).word ? CALCULATED : THROUGH;
}

static struct reading settle_on_best(void)                    /* and look again: a single reading can be wrong */
{
    for (int turn = 0;; turn++) {
        struct reading best = best_seen(0), *entry = seen(best.word);
        float m = look(best.word, 2 * TAKE, 'v');
        if (turn == 3 || !entry || m < entry->m + 0.03f)
            return (struct reading){best.word, m, 0};
        entry->m = m;
    }
}
