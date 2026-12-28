/* Hold POW: the SWR of the antenna over a whole band as a curve, or the best of each band as a tile. It replaces stock's scanner, which sends 7 W
 * around the dial's frequency, in a ham band or not. tuner-main does the measuring, ../sweep.h has how the two units talk about it.
 *
 * On the page of a band the dial moves a cursor, and the frequency and the SWR there are at the top. Among the tiles it moves the mark. A press goes
 * from the marked tile to its band, and back. PREV, NEXT and the other knobs go from one page to the next.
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
static int last_of(const struct swept *s) { return (s->count ? s->count : FINE) - 1; }

/* ---- where things are ---- */

enum { X0 = 4, X1 = 155, TOP = 21, BOTTOM = 95, ROWS_OF_10 = BOTTOM - TOP, STRIP = 97, NUMBERS = 102 };         /* of the curve, and below it */
enum { ZONE = 0x081800, LINE = 0x3e3634, LINE_OF_2 = 0x206000, TILE = 0x3e3634, OUT = 0x1e1a1a };
static const struct font tiny = {(const void *)0x08023788, 4, 6};

static int least(int a, int b) { return a < b ? a : b; }
static int most(int a, int b) { return a > b ? a : b; }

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
static void wait_while(int tuning, int most, int points)      /* ms; points: show how far it is, for so many of them, 0 = not */
{
    for (int ms = 0; ms < most && (TUNER_STATE == TUNING) == tuning; ms++) {
        if (points)
            box(X0, STRIP, X0 + least(ms * (X1 - X0) / (points * 13), X1 - X0), STRIP + 2, AMBER);
        pause();
    }
}

static void set_points(int band, int points)                  /* from one edge of the band to the other */
{
    struct swept *s = &SWEPT[band];
    int from = BAND_TABLE[band].from + INSIDE, to = BAND_TABLE[band].to - INSIDE;
    if (band == SIXTY)
        from = 5351600, to = 5366400;
    s->from = from, s->step = (to - from) / (points - 1) / 10 * 10, s->count = 0;
}

static enum outcome sweep_band(int band, int points)
{
    struct swept *s = &SWEPT[band];
    int middle = -1, known = 0;
    unsigned may[3] = {0, 0, 0}, all = 0, turn = TICKS / 64 % 0xffff + 1;
    enum outcome end = NO_ANSWER;
    set_points(band, points);
    for (int i = 0; i < points; i++)
        if (is_allowed(band, hz_at(s, i))) {
            may[i / MAY_POINTS] |= 1u << i % MAY_POINTS;
            all++;
            if (middle < 0 || i <= points / 2)
                middle = i;
        }
    if (middle < 0)
        return NOT_ALLOWED;
    if (!ask(FROM, (unsigned)s->from / 100) || !ask(STEP, (unsigned)points << COUNT_AT | (unsigned)s->step / 10))
        return end;
    for (int i = 0; i < 3 && all < (unsigned)points; i++)
        if (!ask(MAY_1 + i, may[i]))
            return end;
    DIAL_HZ = hz_at(s, middle);                               /* where stock begins to transmit, and ends */
    if (!ask(ARM, turn))                                      /* then the main unit has the dial's frequency, too */
        return end;
    send(1);
    wait_while(0, 1000, 0);
    wait_while(1, 4000, points == FINE ? points : 0);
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

static void swr_text(unsigned swr, char *room)
{
    swr = (swr + 5) / 10;
    format(room, !swr ? " --" : swr >= 100 ? ">10" : "%d.%d", swr / 10, swr % 10);
}
static void mhz_text(int hz, char *room) { hz = (hz + 500) / 1000, format(room, "%d.%03d", hz / 1000, hz % 1000); }
static unsigned darker(unsigned colour) { return (colour >> 2 & 0x3f3f3f) + (colour >> 3 & 0x1f1f1f); }

static void tile(int x, int y, int wide, int high, unsigned colour)           /* without its corners */
{
    box(x + 1, y, x + wide - 2, y + high - 1, colour);
    box(x, y + 1, x + wide - 1, y + high - 2, colour);
}
static void show_tx(void)
{
    tile(139, 2, 17, 12, RED);
    write("TX", 142, 4, &small, WHITE, RED);
}

/* ---- one band ---- */

static int row_of(unsigned swr)                               /* on a scale from 1 to 10: each row is 3.16 % more */
{
    int row = BOTTOM;
    for (unsigned v = 6502; row > TOP && v < swr * 64; row--)                 /* 6502: half a row above 1 */
        v = v * 10316 / 10000;
    return row;
}
static unsigned swr_at(const struct swept *s, int x)          /* in this column; 0 = not known */
{
    int at = (x - X0) * last_of(s) * 16 / (X1 - X0), i = at / 16, part = at % 16, next = i + (part != 0);
    if (x < X0 || !s->count || !is_known(s->back[i]) || !is_known(s->back[next]))
        return 0;
    return swr_of((s->back[i] * (16 - part) + s->back[next] * part + 8) / 16);
}

static const struct { unsigned char tenths; char name[2]; } levels[] = {{20, "2"}, {30, "3"}, {50, "5"}};

static void draw_column(const struct swept *s, int x)         /* all of it, so that the cursor leaves nothing behind */
{
    unsigned swr = swr_at(s, x), before = swr_at(s, x - 1);
    if (x < X0 || x > X1) {
        box(x, TOP, x, BOTTOM, BLACK);
        return;
    }
    box(x, TOP, x, row_of(200) - 1, BLACK);
    box(x, row_of(200), x, BOTTOM, ZONE);
    for (unsigned i = 0; i < sizeof levels / sizeof *levels; i++) {
        int y = row_of(levels[i].tenths * 10u);
        box(x, y, x, y, i ? LINE : LINE_OF_2);
    }
    if (swr) {
        int y = row_of(swr), other = before ? row_of(before) : y;
        box(x, y, x, BOTTOM, darker(colour_of(swr)));
        box(x, least(y, other), x, least(most(y, other) + 1, BOTTOM), colour_of(swr));
    }
    box(x, STRIP, x, STRIP + 2, swr && swr <= 200 ? GREEN : LINE);
}

static int column_of(const struct swept *s, int hz)
{
    int across = last_of(s) * s->step / 100;
    return X0 + limited((hz - s->from) / 100, across) * (X1 - X0) / across;
}

/* The cursor, and what the antenna does there. was: where it has been. It is on one of the points that have been measured. */
static void draw_cursor(const struct swept *s, int was, int at)
{
    char room[12];
    int x = column_of(s, hz_at(s, was));
    unsigned swr = 0;
    for (int i = -2; i <= 2 && was != at; i++)
        draw_column(s, x + i);
    if (at >= 0) {
        swr = is_known(s->back[at]) ? swr_of(s->back[at]) : 0;
        x = column_of(s, hz_at(s, at));
        box(x, TOP, x, BOTTOM, LIGHT);
        if (swr) {
            int y = limited(row_of(swr) - TOP - 2, ROWS_OF_10 - 4) + TOP;
            box(x - 2, y, x + 2, y + 4, WHITE);
            box(x - 1, y + 1, x + 1, y + 3, colour_of(swr));
        }
        mhz_text(hz_at(s, at), room);
        write(room, 31, 1, &large, WHITE, BLACK);
    }
    for (unsigned i = 0; i < sizeof levels / sizeof *levels; i++)
        write(levels[i].name, X0 + 2, row_of(levels[i].tenths * 10u) - 3, &tiny, LIGHT, BLACK);
    swr_text(swr, room);
    write("SWR", 112, 6, &small, GRAY, BLACK);
    write(room, 133, 1, &large, swr ? colour_of(swr) : GRAY, BLACK);
}

static void draw_numbers(const struct swept *s)               /* round ones, below the curve */
{
    static const unsigned short steps[] = {5, 10, 20, 50, 100, 200, 500};     /* kHz */
    int from = (s->from - INSIDE) / 1000, to = (hz_at(s, last_of(s)) + s->step) / 1000, i = 0;
    char room[12];
    while (2 * (to - from) > 9 * steps[i])                    /* five at most */
        i++;
    for (int khz = (from + steps[i] - 1) / steps[i] * steps[i]; khz <= to; khz += steps[i]) {
        int n = format(room, "%d.%03d", khz / 1000, khz % 1000) - (steps[i] >= 100 ? 2 : steps[i] >= 10);
        room[n] = 0;
        write(room, most(X0, least(column_of(s, khz * 1000) - 2 * n, X1 + 1 - 4 * n)), NUMBERS, &tiny, GRAY, BLACK);
    }
}

static int draw_band(int band)                                /* returns where the cursor is */
{
    const struct swept *s = &SWEPT[band];
    int dial = DIAL_HZ, x = column_of(s, dial), at = -1;
    char room[16];
    for (int i = X0; i <= X1; i++)
        draw_column(s, i);
    draw_numbers(s);
    if (dial >= BAND_TABLE[band].from && dial <= BAND_TABLE[band].to) {
        for (int i = 0; i < 4; i++)
            box(x - 3 + i, 16 + i, x + 3 - i, 16 + i, AMBER);
        mhz_text(dial, room);
        write(room, 31, 1, &large, GRAY, BLACK);
    }
    if (s->count) {
        struct best b = best_of(s);
        unsigned swr = swr_of(s->back[b.at]);
        at = b.at;
        *room = 0;
        if (swr >= 1000)
            format(room, "not for %s m", metres[band]);
        else if (swr > 200 && b.beyond)
            format(room, b.beyond < 0 ? "< too long" : "too short >");
        write(room, b.beyond > 0 && swr < 1000 ? 82 : 14, BOTTOM - 12, &small, AMBER, darker(RED));
    } else {
        write("SWEEP sends 2 W for 1 s", 14, 48, &small, GRAY, BLACK);
    }
    draw_cursor(s, at, at);
    return at;
}

/* ---- all bands ---- */

enum { WIDE = 30, TALL = 43 };                                /* of a tile */

static void draw_mark(int x, int y, unsigned colour)
{
    box(x - 1, y - 1, x + WIDE, y - 1, colour);
    box(x - 1, y + TALL, x + WIDE, y + TALL, colour);
    box(x - 1, y, x - 1, y + TALL - 1, colour);
    box(x + WIDE, y, x + WIDE, y + TALL - 1, colour);
}
static void draw_tile(int band, unsigned mark)                /* mark: the colour around it */
{
    const struct swept *s = &SWEPT[band];
    int x = 2 + band % 5 * 32 - band % 5 / 2, y = 18 + band / 5 * 46;
    char room[12];
    struct best b = best_of(s);
    unsigned swr = s->count ? swr_of(s->back[b.at]) : 0, good = swr && swr < 1000, ink = good ? colour_of(swr) : GRAY;
    unsigned paper = good ? ink >> 2 & 0x3f3f3f : OUT;
    if (!BAND_TABLE[band].used)
        return;
    tile(x, y, WIDE, TALL, paper);
    draw_mark(x, y, mark);
    write(metres[band], x + 15 - 3 * length(metres[band]), y + 3, &small, good ? WHITE : GRAY, paper);
    swr_text(swr, room);
    write(swr ? room : "--", swr ? x + 3 : x + 7, y + 14, &large, ink, paper);
    if (good) {
        int hz = (hz_at(s, b.at) + 5000) / 10000, n = format(room, "%d.%02d", hz / 100, hz % 100);
        write(room, x + 15 - 2 * n, y + 33, &tiny, LIGHT, paper);
    }
}

static void draw_all(int marked)
{
    int known = 0;
    for (int band = 0; band < SWEEP_BANDS; band++)
        known |= SWEPT[band].count;
    write(known ? "SWR" : "sends 2 W", known ? 138 : 102, 6, &small, GRAY, BLACK);
    for (int band = 0; band < SWEEP_BANDS; band++)
        draw_tile(band, BLACK);
    draw_tile(marked, WHITE);                                 /* last, because neighbours share a side */
}

/* ---- the page ---- */

static void draw_page(int at, const char *trouble, int marked, int *cursor)
{
    char room[8];
    box(0, 0, 159, KEY_ROW - 1, BLACK);
    if (at == ALL_BANDS) {
        write("All bands", 3, 1, &large, WHITE, BLACK);
    } else {
        int n = format(room, "%sm", metres[at]);
        tile(2, 2, 6 * n + 5, 12, TILE);
        write(room, 5, 4, &small, WHITE, TILE);
    }
    if (trouble)
        help_text(trouble, 40, AMBER);
    else if (at == ALL_BANDS)
        draw_all(marked);
    else
        *cursor = draw_band(at);
}

static const char *run(int at, unsigned *keys)                /* returns what went wrong, or 0 */
{
    static const char *const troubles[] = {0, "Not in your license.\n \nMenu: Transmit, License", "No answer from the main\nunit. It needs V1.133.",
                                           "No power came out."};
    enum outcome end = DONE;
    int dial = DIAL_HZ, all = at == ALL_BANDS;
    unsigned before = FLAGS & (SPLIT_BIT | PERMITTED);
    box(100, 0, 159, 14, BLACK);
    show_tx();
    FLAGS = (FLAGS & ~(unsigned)SPLIT_BIT) | PERMITTED;       /* as for the dial in a band: only such frequencies are used */
    STOPPED = 0;
    for (int band = 0; all && band < SWEEP_BANDS; band++)
        SWEPT[band].count = 0, draw_tile(band, BLACK);
    for (int band = all ? 0 : at; band < (all ? SWEEP_BANDS : at + 1) && (end == DONE || end == NOT_ALLOWED) && !(all && STOPPED); band++)
        if (BAND_TABLE[band].used) {
            if (all)
                draw_tile(band, AMBER);
            end = sweep_band(band, all ? COARSE : FINE);
            if (all)
                draw_tile(band, BLACK);
        }
    DIAL_HZ = dial;
    FLAGS = (FLAGS & ~(unsigned)(SPLIT_BIT | PERMITTED)) | before;
    ask(NOTHING_ASKED, 0);                                    /* the dial has arrived there, too */
    *keys = keys_at_start();
    return all && end == NOT_ALLOWED ? 0 : troubles[end];
}

static int next_band(int at, int by, int pages)               /* pages: with the one for all of them */
{
    int count = SWEEP_BANDS + pages;
    do
        at = (at + by + count) % count;
    while (at != ALL_BANDS && !BAND_TABLE[at].used);
    return at;
}

void swr_page(void)                                           /* instead of stock's. Its caller draws the main screen, onto a black one */
{
    int at = ALL_BANDS, marked = 0, cursor = -1, hz = DIAL_HZ;
    const char *trouble = 0;
    unsigned keys = keys_at_start();
    for (int band = 0; band < SWEEP_BANDS; band++) {
        set_points(band, FINE);
        if (BAND_TABLE[band].used && hz >= BAND_TABLE[band].from && hz <= BAND_TABLE[band].to)
            at = marked = band;
    }
    clear_screen();
    name_keys(1, "SWEEP", "EXIT");
    for (int drawn = -1;;) {
        if (drawn != at)
            draw_page(at, trouble, marked, &cursor);
        drawn = at;
        enum action action = key(&keys);
        int steps = turned(2), by = turned(0) + turned(1) + (action == NEXT) - (action == PREVIOUS);
        if (action == RIGHT || action == CLOSE)
            break;
        if (action == LEFT) {
            trouble = run(at, &keys);
            drawn = -1;
        } else if (action >= PRESS || by) {
            trouble = 0;
            drawn = -1;
            if (by)
                for (; by; by += by < 0 ? 1 : -1)
                    at = next_band(at, by < 0 ? -1 : 1, 1);
            else
                at = at == ALL_BANDS ? marked : ALL_BANDS;
            if (at != ALL_BANDS)
                marked = at;
        } else if (steps && at == ALL_BANDS && !trouble) {
            draw_tile(marked, BLACK);
            for (; steps; steps += steps < 0 ? 1 : -1)
                marked = next_band(marked, steps < 0 ? -1 : 1, 0);
            draw_tile(marked, WHITE);
        } else if (steps && cursor >= 0 && !trouble) {
            int was = cursor;
            cursor = limited(cursor + steps, SWEPT[at].count - 1);
            draw_cursor(&SWEPT[at], was, cursor);
        }
    }
    SWEEP_ASK = 0;
    for (int ms = 0; ms < 400 && PICTURE->magic == RESULT_MAGIC; ms++)        /* that is no picture for the scope */
        pause();
    clear_screen();                                           /* stock only draws over what is there */
}
