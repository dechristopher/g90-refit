/* The antenna tuner's search, main unit V1.81. Stock steps through 338 settings, never looks at what it has saved, reads while the relays
 * still move, and always says that it has found something. search.h has ours, log.h what it tells on the COMM jack, and ../tuner.h the test page.
 *
 * Stock still does all around it: 5 W, the switching, and saving the result for these 100 kHz if we return 1. Its own search is only left for
 * antennas that ours does not get below 1.6. The better one of the two counts. */
#include "../sensors.h"
#include "../tuner.h"
#include "../version.h"

static float root(float x) { __asm__("vsqrt.f32 %0, %0" : "+t"(x)); return x; }
static void sample(float *forward, float *back);
static void move_relays(unsigned word);
static void note_look(unsigned word, char why, int wait);
static void note_result(float forward, float back, float m);
#include "search.h"
#include "log.h"

/* ---- stock ---- */

#define FRAME 0x2000d968u                                     /* the last one from the head */
#define ASKED (*(const volatile unsigned *)(FRAME + ASKED_AT))
#define VFO_NOW (*(const volatile unsigned char *)(FRAME + 0x36))
#define DIAL (*(const volatile unsigned *)(FRAME + 4 + 16u * VFO_NOW))
#define ANSWER (*(volatile unsigned *)0x2000d7fc)             /* fourth word of the frame to the head */
#define FRAME_ON_ITS_WAY (*(volatile unsigned *)0x2000d74c == 1)
#define RELAYS (*(volatile unsigned *)0x20001ed0)
#define send_relays ((void (*)(unsigned))0x080073d5)
#define wait_us ((void (*)(int))0x0800df85)                   /* times 0.978 */
#define CONVERTER ((const volatile unsigned short *)0x200016a0)               /* it writes there all the time: supply voltage, forward, back */
#define set_power ((void (*)(float))0x0800aa85)               /* W. It comes up again from nothing */
#define memory ((int (*)(unsigned, unsigned char *, int))0x0800e17d)          /* Hz; coils, capacitors, side; 1 = read. Returns 0 if there is none */
#define stock_search ((int (*)(void))0x0800deb1)
#define RESULT ((volatile unsigned char *)0x2000d680)         /* of that; stock saves bytes 4 to 6 */
#define stock_tuner ((void (*)(void))0x0800e215)              /* puts it in or out, and what is saved for another 100 kHz */

#define DEBUGGING (*(volatile unsigned *)0xe000edfc)
#define CYCLE_CONTROL (*(volatile unsigned *)0xe0001000)
#define CYCLES (*(const volatile unsigned *)0xe0001004)
enum { TENTH_MS = 18000 };                                    /* cycles, at 180 MHz */

/* What is kept between two tunes, right behind the search. */
struct counters { unsigned relays, moves, started, spare; };
#define COUNTERS ((struct counters *)0x2000fff0)
_Static_assert(sizeof(struct search) <= 0xff0 && sizeof(struct counters) <= 0x10, "room for all of them, and the log is behind it");

/* ---- the radio, for search.h ---- */

static int now(void) { return (int)((CYCLES - COUNTERS->started) / TENTH_MS); }                /* 0.1 ms since it began */

static void measure(float *forward, float *back)              /* half a ms */
{
    int f = 0, b = 0;
    for (int i = 0; i < 4; i++) {
        wait_us(125);
        f += CONVERTER[1] & 0xfff, b += CONVERTER[2] & 0xfff;
    }
    *forward = (float)f / 4, *back = (float)b / 4;
}
static unsigned rounded(float x) { return (unsigned)(x + 0.5f); }
static void sample(float *forward, float *back)
{
    measure(forward, back);
    put_hex(rounded(*forward), 3), put_hex(rounded(*back), 3);
}
static void move_relays(unsigned word)
{
    RELAYS = (RELAYS & ~(unsigned)SETTING) | word | IN;
    send_relays(RELAYS);
}
unsigned long long count_moves(unsigned r0)                   /* a word is on its way to the relays, whoever sends it. Returns r0, and r1 for stock */
{
    unsigned word = RELAYS, moves = (word ^ COUNTERS->relays) & (SETTING | IN);
    for (; moves; moves &= moves - 1)
        COUNTERS->moves++;
    COUNTERS->relays = word;
    return r0 | (unsigned long long)(word >> 8 & 0xff) << 32;
}

static void note_look(unsigned word, char why, int wait)
{
    start_line('R');
    put_number(now()), put(','), put(why), put_setting(word), put_number(wait), put(',');
}
static void note_result(float forward, float back, float m)
{
    end_line();
    start_line('M');
    put_number((int)rounded(forward * 10)), put_number((int)rounded(back * 10)), put_number((int)(m * 1000));
    end_line();
}

/* Waits until there is some; 0 = there is none. calm: until it stays the same. Else until what comes back stays the same part of it, which is much
 * earlier. The first few blocks have no power yet, and show what the sensors' zero is. */
static int power_is_up(int calm)
{
    enum { BLOCK = 16, MOST_BLOCKS = 75 };                    /* 8 ms, 0.6 s */
    float before[2] = {0, 0}, mean[2] = {0, 0};
    int steady = 0;
    start_line('P');
    put_number(now() / 10), put(',');
    for (int block = 0; block < MOST_BLOCKS && steady < (calm ? 2 : 1); block++) {
        float f, b, sum[2] = {0, 0};
        for (int i = 0; i < BLOCK; i++)
            measure(&f, &b), sum[0] += f, sum[1] += b;
        mean[0] = sum[0] / BLOCK, mean[1] = sum[1] / BLOCK;
        put_hex(rounded(mean[0]), 3);
        if (!calm && block < 3 && mean[0] < 12 && mean[1] < 12)
            SEARCH->zero[0] = mean[0], SEARCH->zero[1] = mean[1];
        if (mean[0] <= LITTLE || before[0] <= LITTLE)
            steady = 0;
        else if (calm ? size(mean[0] - before[0]) < 0.02f * mean[0] : size(mean[1] * before[0] - before[1] * mean[0]) < 0.03f * mean[0] * before[0])
            steady++;
        else
            steady = 0;
        before[0] = mean[0], before[1] = mean[1];
    }
    end_line();
    return mean[0] > LITTLE;
}

/* ---- the report ---- */

static unsigned hundredths(float m) { return m < 0.98f ? rounded(100 * (1 + m) / (1 - m)) : MOST_SWR; }        /* SWR */
static unsigned with_time(unsigned word, int tenths)
{
    return hundredths(judged(word)) | (unsigned)least((tenths + 50) / 100, TIME_MOST) << TIME_AT | (by_numbers(seen(word)) ? 1u << ABOUT_AT : 0);
}
static unsigned place(unsigned word, int readings)            /* one bit less for the side than in the word of the relays */
{
    return (word & 0xffff) | (word & AT_ANTENNA ? 1u << 16 : 0) | (unsigned)least(readings, 255) << 17;
}
static struct complex impedance(void)                         /* of the antenna, in ohms */
{
    struct ends e = antenna_ends();
    struct complex z = over(e.volts, e.amperes);
    return (struct complex){z.re * 50, z.im * 50};
}
static int whole(float x) { return (int)(x + (x < 0 ? -0.5f : 0.5f)); }
static unsigned ohms(void)
{
    struct complex z = impedance();
    if (!SEARCH->error)
        return 0;
    return (unsigned)least(whole(z.re), 1023) | (unsigned)(least(1023, most(whole(z.im), -1023)) + 1024) << 10 | 1u << 21;
}
static void note_antenna(void)
{
    struct complex z = impedance();
    if (!SEARCH->error)
        return;
    start_line('F');
    put_number(whole(z.re * 10)), put_number(whole(z.im * 10));
    put_number((int)rounded(100 * SEARCH->coil)), put_number((int)rounded(100 * SEARCH->capacitor)), put_number((int)rounded(10 * SEARCH->error));
    end_line();
}

/* ---- tuning ---- */

static unsigned by_stock(char why)                      /* its own search, as it always was. It takes 2 to 8 s */
{
    int began = now(), moves = (int)COUNTERS->moves, took;
    unsigned word;
    stock_search();
    took = now() - began, moves = (int)COUNTERS->moves - moves;
    word = SEARCH->last = RELAYS & SETTING;
    start_line('S');
    put_number(took), put_number(moves), put_setting(word);
    end_line();
    keep(word, look(word, 2 * TAKE, why));
    LOG->report[R_STOCK] = with_time(word, took);
    LOG->report[R_STOCK_AT] = place(word, 0);
    LOG->report[R_STOCK_MOVES] = (unsigned)moves;
    return word;
}

static unsigned look_again(unsigned word)                     /* a single reading can be wrong */
{
    for (int turn = 0;; turn++) {
        struct reading *entry = seen(word);
        float m = look(word, 2 * TAKE, 'v'), was = entry ? level(entry->m) : 0;
        if (entry)
            entry->m = m;
        if (turn == 3 || !entry || level(m) < was + 0.05f)
            return word;
        word = best_seen();
    }
}

/* Only for the test page: what each coil and each capacitor does, eight settings around the best one, and four again with less power, which shows
 * whether the curve of the sensors is right. From this the parts can be worked out, with a log of several bands. */
static void measure_parts(unsigned best)
{
    static const signed char ways[8][2] = {{10, 0}, {-10, 0}, {0, 10}, {0, -10}, {7, 7}, {-7, -7}, {7, -7}, {-7, 7}};
    static const unsigned char some[] = {0, 1, 4, 11};
    unsigned again[] = {0, 0, 0, best}, side = best & AT_ANTENNA;
    float coils = sum_of(COILS_UH, best & COILS), capacitors = sum_of(CAPACITORS_PF, best >> CAPACITORS_AT & COILS);
    for (int i = 0; i < 24; i++) {
        unsigned word = 1u << (i & 15);
        if (i >= 16)                                          /* half of 50 ohms away */
            word = setting(number_for(SEARCH->coils, COILS_UH, coils + (float)ways[i - 16][0] * 2.5f / SEARCH->omega),
                           number_for(SEARCH->capacitors, CAPACITORS_PF, capacitors + (float)ways[i - 16][1] * 1000 / SEARCH->omega), side);
        if (!seen(word))
            keep(word, look(word, 2 * TAKE, 'c'));
    }
    for (int i = 1; i < 3; i++)
        again[i] = 1u << some[i + 1];
    set_power(2);
    if (power_is_up(1))
        for (int i = 0; i < 4; i++)
            look(again[i], 2 * TAKE, 'l');
    set_power(5);
    power_is_up(1);
}

int tune(void)                                                /* main loop, when all is set up, instead of stock's search. 1 = save it */
{
    enum { SHORTEST = 1300 };                                 /* 0.1 ms: the head has to see that it tunes, and it gets a frame every 85 ms */
    unsigned hz = DIAL, before = RELAYS & SETTING, moves, test = ASKED >> PAGE_AT == TUNER_PAGE && ASKED & IS_TEST;
    unsigned char bytes[4] = {0, 0, 0, 0};
    int saved = memory(hz, bytes, 1) == 1 ? (int)setting(bytes[0], bytes[1], bytes[2] & 1 ? AT_ANTENNA : 0) : -1, took = 0;
    unsigned best = before;
    float left = 1;
    enum outcome outcome = NO_POWER;
    enum how how = THROUGH;

    DEBUGGING |= 1u << 24, CYCLE_CONTROL |= 1;
    COUNTERS->started = CYCLES;
    prepare_log();
    stop_sending();
    LOG->sent = LOG->length;                                  /* what was still to go out can be had on the page */
    for (unsigned i = 0; i < sizeof *SEARCH / sizeof(unsigned); i++)
        ((volatile unsigned *)SEARCH)[i] = 0;
    SEARCH->omega = 6.2831853e-6f * (float)hz;
    SEARCH->band = 14e6f / (float)hz;
    SEARCH->coil = SEARCH->capacitor = 1;
    SEARCH->zero[0] = SEARCH->zero[1] = ZERO;
    SEARCH->settle = TAKE;
    sort_parts();
    unsigned number = LOG->report[R_STATE] + 1 & 0xff;
    for (int i = 1; i < REPORT_WORDS; i++)
        LOG->report[i] = 0;
    start_line('T');
    put_number((int)number), put(','), put_hex(VERSION, 4), put_number((int)hz), put_number(test != 0), put_setting(before);
    end_line();

    moves = COUNTERS->moves;
    move_relays(0);
    if (power_is_up(0)) {
        unsigned word;
        how = find(saved, &word);
        best = look_again(word);
        took = now();
        if (best != word)
            how = CALCULATED;
        moves = COUNTERS->moves - moves;
        LOG->report[R_OURS_AT] = place(best, SEARCH->count);
        LOG->report[R_OURS_MOVES] = moves;
        if (test)
            measure_parts(best), fit();                      /* it knows the antenna better then */
        LOG->report[R_OURS] = with_time(best, took);
        LOG->report[R_BEFORE] = hundredths(SEARCH->error < FITS ? root(square(SEARCH->antenna)) : level(read(0, 'b')))
                                | (unsigned)SEARCH->settle << TIME_AT;
        note_antenna();
        LOG->report[R_ANTENNA] = ohms();
        left = judged(best);
        int tried = saved > 0 && judged((unsigned)saved) < left + 0.02f;                       /* that was the better one of both already */
        if (test || (left > FAIR && left < NOTHING_THERE && SEARCH->lost < GIVE_UP && !tried && !no_better(left))) {
            unsigned other = by_stock('x');
            if (judged(other) < left - 0.02f)
                best = other, how = BY_STOCK, left = judged(best);
        }
        outcome = SEARCH->lost >= GIVE_UP ? NO_POWER : left < USABLE ? MATCHED : NO_MATCH;
    }
    if (outcome != MATCHED)
        best = before;
    if (best != SEARCH->last)
        move_relays(best);
    RESULT[4] = (unsigned char)best;
    RESULT[5] = (unsigned char)(best >> CAPACITORS_AT);
    RESULT[6] = best & AT_ANTENNA ? 1 : 0;
    start_line('E');
    put_number(outcome), put_number(how), put_setting(best), put_number((int)hundredths(left)), put_number(took), put_number((int)moves);
    put_number(SEARCH->count), put_number(SEARCH->settle), put_number(by_numbers(seen(best)));
    end_line();
    LOG->report[R_STATE] = number | (unsigned)outcome << OUTCOME_AT | (unsigned)how << HOW_AT | (test ? 1u << TEST_AT : 0)
                           | (unsigned)least(logged(), 63) << LOGGED_AT;
    for (int i = 0; i < 2 * SHORTEST / 10 && now() < SHORTEST; i++)
        wait_us(500);
    return outcome == MATCHED ? 1 : 3;
}

/* ---- the page, and the jack ---- */

void every_frame(void)                                        /* main loop, for each frame from the head, instead of the call of stock's tuner */
{
    unsigned asked = ASKED, open = asked >> PAGE_AT == TUNER_PAGE, which = asked & WHICH, again = open ? asked >> AGAIN_AT & AGAIN_BITS : 0;
    prepare_log();
    if (open && which < REPORT_WORDS) {
        unsigned word = (which + 1) << ANSWER_AT | (LOG->report[which] & ANSWER_BITS);
        __asm__ volatile("cpsid i" : : : "memory");           /* the timer interrupt starts a frame */
        if (!FRAME_ON_ITS_WAY)
            ANSWER = word;
        __asm__ volatile("cpsie i" : : : "memory");
    }
    if (again != LOG->again) {
        LOG->again = again;
        if (again)
            stop_sending(), LOG->sent = 0;
    }
    send_log();
    stock_tuner();
}

int write_out(int file, const char *text, int count)          /* what stock prints. It writes to the port itself, and would get into our lines */
{
    return log_is_ready() && log_is_busy() ? count : stock_write(file, text, count);
}
