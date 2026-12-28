/* The antenna tuner's search, main unit V1.81. Stock steps through 338 settings, never looks at what it has saved, reads while the relays
 * still move, and always says that it has found something. search.h has ours.
 *
 * Stock still does all around it: 5 W, the switching, and saving the result for these 100 kHz if we return 1. Its own search is only left for
 * antennas that ours does not get below 1.6. The better one of the two counts. */
#include "../sensors.h"

void show_swr(float swr);                                     /* meter-main */
static float root(float x) { __asm__("vsqrt.f32 %0, %0" : "+t"(x)); return x; }
static void sample(float *forward, float *back);
static void move_relays(unsigned word);
#include "search.h"

#define FRAME 0x2000d968u                                     /* the last one from the head */
#define VFO_NOW (*(const volatile unsigned char *)(FRAME + 0x36))
#define DIAL (*(const volatile unsigned *)(FRAME + 4 + 16u * VFO_NOW))
#define RELAYS (*(volatile unsigned *)0x20001ed0)
#define send_relays ((void (*)(unsigned))0x080073d5)
#define wait_us ((void (*)(int))0x0800df85)                   /* times 0.978 */
#define CONVERTER ((const volatile unsigned short *)0x200016a0)               /* it writes there all the time: supply voltage, forward, back */
#define memory ((int (*)(unsigned, unsigned char *, int))0x0800e17d)          /* Hz; coils, capacitors, side; 1 = read. Returns 0 if there is none */
#define stock_search ((int (*)(void))0x0800deb1)
#define FOUND ((volatile unsigned char *)0x2000d680)          /* of that; stock saves bytes 4 to 6 */
enum { SAVED = 1, NOT_SAVED = 3 };                            /* what stock's search returns */

#define DEBUGGING (*(volatile unsigned *)0xe000edfc)
#define CYCLE_CONTROL (*(volatile unsigned *)0xe0001000)
#define CYCLES (*(const volatile unsigned *)0xe0001004)
_Static_assert(sizeof(struct search) <= 0x1000, "docs/findings.md says that this is all");
#include "sweep.h"

static void sample(float *forward, float *back)               /* half a ms */
{
    int f = 0, b = 0;
    for (int i = 0; i < 4; i++) {
        wait_us(125);
        f += CONVERTER[1] & 0xfff, b += CONVERTER[2] & 0xfff;
    }
    *forward = (float)f / 4, *back = (float)b / 4;
}
static void move_relays(unsigned word)
{
    RELAYS = (RELAYS & ~(unsigned)SETTING) | word | IN;
    send_relays(RELAYS);
}

/* Waits until there is some; 0 = there is none. It comes up for much longer, but look() only needs what comes back in proportion to it. The first few
 * blocks have none yet, and show what the sensors' zero is. */
static int power_is_up(void)
{
    enum { BLOCK = 16, MOST_BLOCKS = 75 };                    /* 8 ms, 0.6 s */
    for (int block = 0, up = 0; block < MOST_BLOCKS; block++) {
        float f, b, mean[2] = {0, 0};
        for (int i = 0; i < BLOCK; i++)
            sample(&f, &b), mean[0] += f / BLOCK, mean[1] += b / BLOCK;
        if (block < 3 && mean[0] < 12 && mean[1] < 12)
            SEARCH->zero[0] = mean[0], SEARCH->zero[1] = mean[1];
        up = mean[0] > LITTLE ? up + 1 : 0;
        if (up == 2)
            return 1;
    }
    return 0;
}

static unsigned look_again(unsigned word)                     /* a single reading can be wrong */
{
    for (int turn = 0;; turn++) {
        struct reading *entry = seen(word);
        float m = look(word, 2 * TAKE), was = entry ? level(entry->m) : 0;
        if (entry)
            entry->m = m;
        if (turn == 3 || !entry || level(m) < was + 0.05f)
            return word;
        word = best_seen();
    }
}

static unsigned by_stock(void)                                /* its own search, as it always was. It takes 2 to 8 s */
{
    unsigned word;
    stock_search();
    word = SEARCH->last = RELAYS & SETTING;
    keep(word, look(word, 2 * TAKE));
    return word;
}

static int match(int saved, unsigned *best, float *swr)       /* 1 = the relays have it. swr: of the best one, 1 = there was no power */
{
    float left;
    int tried;
    move_relays(0);
    if (!power_is_up())
        return 0;
    *best = look_again(find(saved));
    left = judged(*best);
    tried = saved > 0 && judged((unsigned)saved) < left + 0.02f;                               /* that was the better one of both already */
    if (left > FAIR && left < NOTHING_THERE && SEARCH->lost < GIVE_UP && !tried && !no_better(left)) {
        unsigned other = by_stock();
        if (judged(other) < left - 0.02f)
            *best = other, left = judged(other);
    }
    if (SEARCH->lost >= GIVE_UP)
        return 0;
    *swr = left < 0.9f ? (1 + left) / (1 - left) : 19;
    return left < USABLE;
}

static void prepare(unsigned hz)
{
    for (unsigned i = 0; i < sizeof *SEARCH / sizeof(unsigned); i++)
        ((volatile unsigned *)SEARCH)[i] = 0;
    DEBUGGING |= 1u << 24, CYCLE_CONTROL |= 1;
    SEARCH->began = CYCLES;
    SEARCH->omega = 6.2831853e-6f * (float)hz;
    SEARCH->band = 14e6f / (float)hz;
    SEARCH->coil = SEARCH->capacitor = 1;
    SEARCH->zero[0] = SEARCH->zero[1] = ZERO;
    SEARCH->settle = TAKE;
    sort_parts();
}
static void take_time(void)                                   /* the head has to see that it tunes: a frame every 85 ms */
{
    enum { SHORTEST = 130 * 180000 };                         /* cycles, at 180 MHz */
    for (int i = 0; i < 260 && CYCLES - SEARCH->began < SHORTEST; i++)
        wait_us(500);
}

static int sweep_instead(struct sweep *s)
{
    unsigned before = RELAYS;
    choose_settings(s);
    move_relays(0);
    for (unsigned i = 0; i < sizeof s->seen / 2; i++)
        ((volatile unsigned short *)s->seen)[i] = 0;
    s->measured = 1;
    if (power_is_up())
        sweep(s);
    s->zero[0] = SEARCH->zero[0], s->zero[1] = SEARCH->zero[1];
    RELAYS = before;                                          /* the tuner may be out */
    send_relays(before);
    take_time();
    return NOT_SAVED;
}

int tune(void)                                                /* main loop, when all is set up, instead of stock's search. 1 = save it */
{
    unsigned hz = DIAL, before = RELAYS & SETTING, best = before;
    unsigned char bytes[4] = {0, 0, 0, 0};
    int saved, matched;
    float swr = 1;

    prepare(hz);
    if (sweep_is_next())
        return sweep_instead(SWEPT);
    saved = memory(hz, bytes, 1) == 1 ? (int)setting(bytes[0], bytes[1], bytes[2] & 1 ? AT_ANTENNA : 0) : -1;
    matched = match(saved, &best, &swr);
    if (!matched)
        best = before;
    if (best != SEARCH->last)
        move_relays(best);
    FOUND[4] = (unsigned char)best;
    FOUND[5] = (unsigned char)(best >> CAPACITORS_AT);
    FOUND[6] = best & AT_ANTENNA ? 1 : 0;
    take_time();
    show_swr(swr);
    return matched ? SAVED : NOT_SAVED;
}
