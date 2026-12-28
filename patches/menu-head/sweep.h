/* Hold POW: the SWR of the antenna over a whole band as a curve, or the best of each band as a table. It replaces stock's scanner, which sends 7 W
 * around the dial's frequency, in a ham band or not. tuner-main does the measuring, ../sweep.h has how the two units talk about it.
 *
 * It transmits 2 W, only when SWEEP is pressed, and only on frequencies of stock's band table that the License setting allows, too. For the time
 * of a sweep the dial is on that band. */
#include "../sweep.h"
#define TICKS (*(const volatile unsigned *)0x200055d4)        /* of half a ms */

int licensed(int class, int mode, int hz);                    /* license-head */
#define BAND_TABLE ((const struct { int from, to, used; } *)0x20000290)       /* stock's, as it is for this region */
#define DIAL_HZ (*(volatile int *)(SETTINGS + 4 + 16 * VFO_B))
#define FLAGS (*(volatile unsigned *)(SETTINGS + 0x24))
#define TUNER_STATE (*(const volatile unsigned *)0x2000567c & 3)              /* 2 = the main unit is at it */
#define ON_AIR (*(volatile unsigned char *)0x200071c7)
#define LIGHTS ((volatile unsigned *)0x40010c10)              /* on, off: 1 receive, 2 transmit */
#define PICTURE ((const volatile struct result *)0x200056a8)  /* the levels in the last frame */
#define delay_ms ((void (*)(int))0x0800a465)
enum { SPLIT_BIT = 2, TUNE_BITS = 0x2080, PERMITTED = 1 << 17, TUNING = 2 };

enum { SWEEP_BANDS = 10, SIXTY = 2, ALL_BANDS = SWEEP_BANDS, FINE = POINTS, COARSE = 16, INSIDE = 100, EXTRA_CLASS = 4, CW_MODE = 4 };
static const char metres[SWEEP_BANDS][4] = {"160", "80", "60", "40", "30", "20", "17", "15", "12", "10"};
struct swept { int from, step; unsigned char count, back[POINTS]; };          /* Hz; count: 0 = not yet */
#define SWEPT ((struct swept *)0x20009900)                    /* power-head has it only while its pictures move */
#define STOPPED (*(volatile unsigned char *)0x20009bff)       /* a key has been pressed during a sweep */
_Static_assert(0x20009900 + SWEEP_BANDS * sizeof(struct swept) < 0x20009bff, "docs/findings.md says so");
enum outcome { DONE, NOT_ALLOWED, NO_ANSWER, NO_POWER };
#define RED 0x4040ffu
#define GRID 0x302828u

static int is_known(int back) { return back < NO_READING; }
static int hz_at(const struct swept *s, int i) { return s->from + i * s->step; }

/* ---- measuring ---- */

static int is_allowed(int band, int hz)
{
    int class = license.now(0);
    if (band == SIXTY && !class)                              /* only parts of what the table has may be used */
        class = EXTRA_CLASS;
    return !class || licensed(class, CW_MODE, hz);
}
static void pause(void)                                       /* 1 ms */
{
    delay_ms(1);
    if (KEYS)
        STOPPED = 1;
}
static int ask(enum item item, unsigned value)                /* 1 = the main unit has got it */
{
    unsigned word = SWEEP_ASK = sweep_word(item, value);
    for (int ms = 0; ms < 700; ms++) {
        if (SWEEP_ANSWER == word)
            return 1;
        pause();
    }
    return 0;
}
static void send(int on)
{
    FLAGS = on ? FLAGS | TUNE_BITS : FLAGS & ~(unsigned)TUNE_BITS;
    ON_AIR = (unsigned char)on;
    LIGHTS[on ? 0 : 1] = 2;
    LIGHTS[on ? 1 : 0] = 1;
}
static void wait_while(int tuning, int most)                  /* ms */
{
    while (most-- && (TUNER_STATE == TUNING) == tuning)
        pause();
}

static enum outcome sweep_band(int band, int points)
{
    struct swept *s = &SWEPT[band];
    int from = BAND_TABLE[band].from + INSIDE, to = BAND_TABLE[band].to - INSIDE, middle = -1, known = 0;
    unsigned may[3] = {0, 0, 0}, all = 0, turn = TICKS / 64 % 0xffff + 1;
    enum outcome end = NO_ANSWER;
    s->count = 0;
    if (band == SIXTY)
        from = 5351600, to = 5366400;
    s->from = from, s->step = (to - from) / (points - 1) / 10 * 10;
    for (int i = 0; i < points; i++)
        if (is_allowed(band, hz_at(s, i))) {
            may[i / MAY_POINTS] |= 1u << i % MAY_POINTS;
            all++;
            if (middle < 0 || i <= points / 2)
                middle = i;
        }
    if (middle < 0)
        return NOT_ALLOWED;
    if (!ask(FROM, (unsigned)from / 100) || !ask(STEP, (unsigned)points << COUNT_AT | (unsigned)s->step / 10))
        return end;
    for (int i = 0; i < 3 && all < (unsigned)points; i++)
        if (!ask(MAY_1 + i, may[i]))
            return end;
    DIAL_HZ = hz_at(s, middle);                               /* where stock begins to transmit, and ends */
    if (!ask(ARM, turn))                                      /* then the main unit has the dial's frequency, too */
        return end;
    send(1);
    wait_while(0, 1000);
    wait_while(1, 4000);
    send(0);
    SWEEP_ASK = sweep_word(RESULT, 0);
    for (int ms = 0; ms < 1500 && !(PICTURE->magic == RESULT_MAGIC && PICTURE->number == turn); ms++)
        pause();
    if (PICTURE->magic == RESULT_MAGIC && PICTURE->number == turn) {
        for (int i = 0; i < points; i++)
            s->back[i] = PICTURE->back[i], known |= is_known(s->back[i]);
        s->count = known ? (unsigned char)points : 0;
        end = known ? DONE : NO_POWER;
    }
    return end;
}

/* ---- what it means ---- */

static unsigned swr_of(int back) { return back >= SCALE ? 9999 : 100u * (unsigned)(SCALE + back) / (unsigned)(SCALE - back); }  /* in 1/100 */
static unsigned colour_of(unsigned swr) { return swr <= 200 ? GREEN : swr <= 300 ? AMBER : RED; }

struct best { int at, first, last, beyond; };                 /* points; beyond: -1 it would be better still below this band, 1 above it */
static struct best best_of(const struct swept *s)
{
    struct best b = {-1, -1, -1, 0};
    for (int i = 0; i < s->count; i++)
        if (is_known(s->back[i])) {
            if (b.first < 0)
                b.first = b.at = i;
            b.last = i;
            if (s->back[i] < s->back[b.at])
                b.at = i;
        }
    int low = b.at, high = b.at;
    while (low > b.first && s->back[low - 1] <= s->back[b.at] + 2)
        low--;
    while (high < b.last && s->back[high + 1] <= s->back[b.at] + 2)
        high++;
    if (low > b.first && high < b.last)
        b.at = (low + high) / 2;                              /* the middle of a flat bottom */
    else if (low == b.first && s->back[b.last] > s->back[b.at] + 4)
        b.at = low, b.beyond = -1;
    else if (high == b.last && s->back[b.first] > s->back[b.at] + 4)
        b.at = high, b.beyond = 1;
    return b;
}

static void swr_text(unsigned swr, char *room) { format(room, swr >= 2000 ? ">20" : swr >= 1000 ? "%d" : "%d.%d", swr / 100, swr / 10 % 10); }
static void khz_text(int hz, char *room) { hz = (hz + 500) / 1000, format(room, "%d.%d%d%d", hz / 1000, hz / 100 % 10, hz / 10 % 10, hz % 10); }

/* ---- one band ---- */

enum { X0 = 19, X1 = 157, BOTTOM = 84, ROWS_OF_10 = 63, FREQUENCIES_Y = 86, TEXT_Y = 93 };
static const struct font tiny = {(const void *)0x08023788, 4, 6};

static int rows_up(unsigned swr)                              /* from 1, on a scale where 10 is ROWS_OF_10: each row is 3.72 % more */
{
    int row = 0;
    for (unsigned v = 6400; row < ROWS_OF_10 && v < swr * 64; row++)
        v = v * 10372 / 10000;
    return row;
}

static void draw_grid(const struct swept *s)
{
    static const struct { unsigned char tenths; char name[4]; } lines_[] = {{10, "1"}, {15, "1.5"}, {20, "2"}, {30, "3"}, {50, "5"}, {100, "10"}};
    char room[12];
    for (unsigned i = 0; i < sizeof lines_ / sizeof *lines_; i++) {
        int y = BOTTOM - rows_up(lines_[i].tenths * 10u);
        box(X0, y, X1, y, GRID);
        write(lines_[i].name, X0 - 2 - 4 * length(lines_[i].name), y - 3, &tiny, GRAY, BLACK);
        for (int x = X0; lines_[i].tenths == 20 && x < X1; x += 4)
            box(x, y, x + 1, y, 0x009000);
    }
    for (int i = 0; i < 3; i++) {
        khz_text(s->from + (s->count - 1) * s->step / 2 * i, room);
        write(room, X0 + (X1 + 1 - X0 - 4 * length(room)) * i / 2, FREQUENCIES_Y, &tiny, GRAY, BLACK);
    }
}

static void draw_curve(const struct swept *s)
{
    int before = -1, points = s->count - 1, wide = X1 - X0;
    for (int x = 0; x <= wide; x++) {
        int at = x * points * 16 / wide, i = at / 16, part = at % 16, next = i + (part != 0), y;
        if (!is_known(s->back[i]) || !is_known(s->back[next])) {
            before = -1;
            continue;
        }
        unsigned swr = swr_of((s->back[i] * (16 - part) + s->back[next] * part + 8) / 16);
        y = BOTTOM - rows_up(swr);
        if (before < 0)
            before = y;
        box(X0 + x, y < before ? y : before, X0 + x, (y < before ? before : y) + 1, colour_of(swr));
        before = y;
    }
}

static void draw_verdict(const struct swept *s)               /* the two lines below the curve */
{
    struct best b = best_of(s);
    unsigned swr = swr_of(s->back[b.at]);
    char room[32], one[12], two[12];
    int low = b.at, high = b.at;
    swr_text(swr, one), khz_text(hz_at(s, b.at), two);
    format(room, "Best %s at %s", one, two);
    write(room, 2, TEXT_Y, &small, colour_of(swr), BLACK);
    while (low > b.first && is_known(s->back[low - 1]) && swr_of(s->back[low - 1]) <= 200)
        low--;
    while (high < b.last && is_known(s->back[high + 1]) && swr_of(s->back[high + 1]) <= 200)
        high++;
    if (swr <= 200 && low == 0 && high == s->count - 1)
        format(room, "Under 2 on the whole band");
    else if (swr <= 200)
        khz_text(hz_at(s, low), one), khz_text(hz_at(s, high), two), format(room, "Under 2: %s-%s", one, two);
    else if (swr >= 1000)
        format(room, "Not an antenna for %s m", metres[s - SWEPT]);
    else
        format(room, b.beyond < 0 ? "Too long: resonant below" : b.beyond ? "Too short: resonant above" : "Nowhere under 2");
    write(room, 2, TEXT_Y + HELP_PITCH, &small, LIGHT, BLACK);
}

static void draw_band(int band)
{
    const struct swept *s = &SWEPT[band];
    int across = s->step * (s->count - 1), away = DIAL_HZ - s->from, dial;
    if (!s->count) {
        help_text("Shows where in this band\nyour antenna is good.\n \nSWEEP sends 2 W across\nthe band for a second.\nListen first.", 24, LIGHT);
        return;
    }
    draw_grid(s);
    dial = X0 + limited(away / 100, across / 100) * (X1 - X0) / (across / 100);
    if (away >= -INSIDE && away <= across + 2 * INSIDE)
        box(dial, BOTTOM - ROWS_OF_10, dial, BOTTOM, AMBER);
    draw_curve(s);
    draw_verdict(s);
}

/* ---- all bands ---- */

static void draw_row(int band)
{
    const struct swept *s = &SWEPT[band];
    int y = 19, full = 62;
    char room[12];
    for (int i = 0; i < band; i++)
        y += BAND_TABLE[i].used ? HELP_PITCH : 0;
    write(metres[band], 2, y, &small, WHITE, BLACK);
    box(24, y + 1, 24 + full - 1, y + 5, GRID);
    if (!s->count)
        return;
    struct best b = best_of(s);
    unsigned swr = swr_of(s->back[b.at]);
    int hz = (hz_at(s, b.at) + 5000) / 10000, up = rows_up(swr) * full / ROWS_OF_10;
    box(24, y + 1, 24 + (up < 2 ? 2 : up) - 1, y + 5, colour_of(swr));
    swr_text(swr, room);
    write(room, 92, y, &small, colour_of(swr), BLACK);
    if (swr >= 1000)                                          /* where that is says nothing */
        return;
    format(room, "%d.%d%d", hz / 100, hz / 10 % 10, hz % 10);
    write(room, 120, y, &small, LIGHT, BLACK);
    if (b.beyond)
        write(b.beyond < 0 ? "<" : ">", 152, y, &small, AMBER, BLACK);
}

static void draw_all(void)
{
    int known = 0;
    for (int band = 0; band < SWEEP_BANDS; band++)
        known += SWEPT[band].count;
    if (!known) {
        help_text("Shows on which bands your\nantenna is good.\n \nSWEEP sends 2 W on each\nband, a second or less.\nListen first.", 24, LIGHT);
        return;
    }
    for (int band = 0; band < SWEEP_BANDS; band++)
        if (BAND_TABLE[band].used)
            draw_row(band);
}

/* ---- the page ---- */

static void draw_page(int at, const char *trouble)
{
    char room[16];
    box(0, 0, 159, KEY_ROW - 1, BLACK);
    format(room, at == ALL_BANDS ? "SWR, all bands" : "SWR %s m", metres[at % SWEEP_BANDS]);
    write(room, 3, 0, &large, WHITE, BLACK);
    box(0, 15, 159, 15, GRAY);
    if (trouble)
        help_text(trouble, 24, AMBER);
    else if (at == ALL_BANDS)
        draw_all();
    else
        draw_band(at);
}

static const char *run(int at, unsigned *keys)                /* returns what went wrong, or 0 */
{
    static const char *const troubles[] = {0, "Your license has no part\nof this band.\n \nSet it in the menu, topic\nTransmit.",
                                           "The main unit does not\nanswer. It needs V1.133\nfor this, too.", "No power came out."};
    enum outcome end = DONE;
    int dial = DIAL_HZ, all = at == ALL_BANDS;
    unsigned before = FLAGS & (SPLIT_BIT | PERMITTED);
    write("ON AIR", 122, 3, &small, RED, BLACK);
    FLAGS = (FLAGS & ~(unsigned)SPLIT_BIT) | PERMITTED;       /* as for the dial in a band: only such frequencies are used */
    STOPPED = 0;
    if (all) {
        box(0, 16, 159, KEY_ROW - 1, BLACK);
        for (int band = 0; band < SWEEP_BANDS; band++)
            SWEPT[band].count = 0;
        for (int band = 0; band < SWEEP_BANDS && (end == DONE || end == NOT_ALLOWED) && !STOPPED; band++)
            if (BAND_TABLE[band].used) {
                end = sweep_band(band, COARSE);
                draw_row(band);
            }
    } else
        end = sweep_band(at, FINE);
    DIAL_HZ = dial;
    FLAGS = (FLAGS & ~(unsigned)(SPLIT_BIT | PERMITTED)) | before;
    ask(NOTHING_ASKED, 0);                                    /* the dial has arrived there, too */
    *keys = keys_at_start();
    return all && end == NOT_ALLOWED ? 0 : troubles[end];
}

static int next_band(int at, int by)
{
    do
        at = (at + by + SWEEP_BANDS + 1) % (SWEEP_BANDS + 1);
    while (at != ALL_BANDS && !BAND_TABLE[at].used);
    return at;
}

void swr_page(void)                                           /* instead of stock's. Its caller draws the main screen, onto a black one */
{
    int at = ALL_BANDS, hz = DIAL_HZ;
    const char *trouble = 0;
    unsigned keys = keys_at_start();
    for (int band = 0; band < SWEEP_BANDS; band++) {
        SWEPT[band].count = 0;
        if (BAND_TABLE[band].used && hz >= BAND_TABLE[band].from && hz <= BAND_TABLE[band].to)
            at = band;
    }
    clear_screen();
    name_keys(1, "SWEEP", "EXIT");
    for (int drawn = -1;;) {
        if (drawn != at)
            draw_page(at, trouble);
        drawn = at;
        enum action action = key(&keys);
        int by = turned(0) + turned(1) + turned(2) + (action == NEXT) - (action == PREVIOUS);
        if (action == RIGHT || action == CLOSE)
            break;
        if (by) {
            trouble = 0;
            for (; by; by += by < 0 ? 1 : -1)
                at = next_band(at, by < 0 ? -1 : 1);
        } else if (action == LEFT || action >= PRESS) {
            trouble = run(at, &keys);
            drawn = -1;
        }
    }
    SWEEP_ASK = 0;
    for (int ms = 0; ms < 400 && PICTURE->magic == RESULT_MAGIC; ms++)        /* that is no picture for the scope */
        pause();
    clear_screen();                                           /* stock only draws over what is there */
}
