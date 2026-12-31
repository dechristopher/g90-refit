/* "CW Focus" in the system menu, head unit V1.81: a screen of its own for CW and CWR. The other modes look as usual, and so does CW when it is off,
 * which is what a radio has that never saved it.
 *
 *   left      tiles: BK for Break-In, and RIT/XIT are always there, below them what is on or needs attention, and then what was used last, dimmed
 *   top       VFO, mode, speed, filter width, battery; the frequency; signal strength, or power and SWR; how far a station is from the CW tone
 *   middle    the waterfall, all of the scope's 160 columns squeezed into 129, with the passband as a bar above it
 *   bottom    decoded text: what is received, and in amber what is sent. One thin line that moves to the left, or with "Decoder Style" on Big two
 *             lines with large letters. Without the decoder the waterfall goes on
 *   right     the S-meter, or power and beside it SWR
 *
 * What stock has in small windows, and the volume and the filter, is in the corner in place of the signal strength for a moment after each change, so
 * that nothing is in the way of what can be seen changing in the waterfall. Stock's windows stay for 15 s, as long as the dial or the volume knob
 * is for that setting and not for its own. For that time the name stays there. The filter stays in the corner while it is edited, until one goes on
 * with something else: tunes, transmits, or opens another setting. The knob is still for the filter then, as the line at the top says. Only a warning
 * and the antenna tuner have a card over the waterfall.
 *
 * Stock has one function that paints the main screen, and paint_view() takes its place. It looks at everything in every pass and draws what is not
 * as it was: news() remembers. What stock has only while its own screen is there, and clears before that comes back, is free meanwhile: the memory
 * of its waterfall and of its scope. */
#pragma clang attribute push(__attribute__((minsize)), apply_to = function)     /* it is long, and fast enough */
#include "../direct.h"
#include "../draw.h"
#include "../colours.h"
#include "../define.h"
#include "../filter.h"
#include "../menu.h"
#include "../messages.h"
#include "../milliwatt.h"
#include "../notch.h"
#include "../peak.h"
#include "../prosign.h"
#include "../saved.h"
#include "../scroll.h"
#include "../sidejack.h"
#include "../station.h"
#include "../volume.h"
#include "../window.h"
#include "tiles.h"

/* ---- stock ---- */

#define SETTINGS ((volatile unsigned char *)0x200057ec)
#define VFO_IN_USE (SETTINGS[0x36] & 1)
#define VFO(n) (SETTINGS + 16 * ((n) & 1))
#define HZ(n) (*(volatile int *)(VFO(n) + 4))
#define MODE (VFO(VFO_IN_USE)[9])                             /* 4 CW, 5 CWR */
#define CWR 5
#define PREAMP (VFO(VFO_IN_USE)[8])                           /* 0 none, 1 preamp, 2 attenuator */
#define AGC_SPEED (VFO(VFO_IN_USE)[10])                       /* 0 off, 1 slow, 2 fast, 3 auto */
#define FLAGS (*(volatile unsigned *)(SETTINGS + 0x24))
enum {
    LOCKED = 1, SPLIT = 2, PHONES = 4, BLANKING = 0x10, TUNER_IN = 0x20, MEMORY = 0x40, TUNING = 0x2000, BREAK_IN = 0x10000, DECODING = 0x100000
};
#define WATTS (SETTINGS[0x2c])
#define VOLUME (*(volatile unsigned *)(SETTINGS + VOLUME_WORD))
#define DIGIT (SETTINGS[0x34])                                /* the one that the dial tunes */
#define CHANNEL (SETTINGS[0x35])
#define WPM (SETTINGS[0x3c])
#define TONE ((int)(*(volatile unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff))
#define OFFSETS (*(volatile unsigned *)(SETTINGS + RIT_WORD))

#define FRAME ((volatile unsigned char *)0x20005678)          /* the last one from the main unit */
#define SIGNAL (FRAME[0])                                     /* dBm + 256 */
#define SENT_POWER (FRAME[1])                                 /* tenths of a watt */
#define REFLECTED (FRAME[2])                                  /* (SWR - 1) * 14.66 */
#define VOLTS (FRAME[3])                                      /* tenths */
#define KEYED (FRAME[4] & 0x20)
#define MAIN_VERSION (*(volatile unsigned short *)(FRAME + 6))                /* as in version.h */
#define REPLY (*(volatile unsigned *)(FRAME + 8))
#define TRANSMITS 0x40000000u                                 /* in it */
#define TEXT ((const volatile unsigned char *)(FRAME + 0x14))
#define LEVELS ((const unsigned short *)0x200056a8)           /* FRAME + 0x30 */
#define NEW_FRAME (*(volatile unsigned char *)0x20000334)
#define UNTIL_LOST (*(volatile unsigned short *)0x20000286)   /* ticks */
#define LOST (*(volatile unsigned char *)0x200071c0)
#define SWAPPED (*(volatile unsigned char *)0x200071d0 && ON_AIR)             /* with split the other VFO is the one that is shown, while it sends */

#define TICKS (*(volatile unsigned *)0x200055d4)              /* 2000 a second */
#define REDRAW (*(volatile unsigned *)0x200071a4)
#define FILTER_ICON 4u                                        /* with the mode; it takes the place of a window */
#define DIAL_FUNCTION (*(volatile int *)0x200071b0)           /* 0 = tuning */
#define POPUP_TIME (*(const volatile int *)0x200071bc)        /* ticks until stock closes its window */
#define VOLUME_KNOB_LENT (*(const volatile unsigned char *)0x2000885d)        /* volume-head: it sets something else */
#define SELECTED (*(volatile unsigned char *)0x200071a8)      /* the filter knob sets the filter now */
#define WINDOW_TEXT ((const char *)0x20000270)                /* what has just been written into the small window, or below the filter icon */

void main_screen(void) AT(0x0800bcc1);
void stock_paint(void) AT(0x0800c171);
void show_picture(int, int, int) AT(0x08014661);              /* copy it from memory to the screen; x, y */
void digits(int, int, const void *, int) AT(0x0800ae75);      /* a frequency; the digit in a box, or -1; font; y */
const int *passband(int, int) AT(0x08008c6d);                 /* its low and high end in Hz, for a mode and a CW tone */
int format(char *, const char *, ...) AT(0x0801baed);
#define LED_PORT ((void *)0x40010c00)
#define LED_PIN 0x800
void led_on(void *, int) AT(0x08005981);
void led_off(void *, int) AT(0x0800597d);

/* ---- other patches ---- */

void voltage_colour(void);                                    /* voltage-head: once for each frame */
unsigned allowed_power(unsigned watts);
#define VOLTS_COLOUR (*(volatile unsigned char *)0x2000885e & 3)              /* 0 white, 1 amber, 2 red */
void check_license(void);                                     /* license-head: with every pass */
void boundaries(void (*line)(int x, int row), int row);
#define NOT_LICENSED (*(volatile unsigned char *)0x20008877)  /* 1 or 2 for the large frequency, from bit 2 on for the other VFO's */
void notch_mode(void);                                        /* notch-head: with every pass */
int notch_place(int *hz, int *half);
int scope_at(int hz, int offset);                             /* zoom-head */
int column(int away);
int volume_step(void);                                        /* volume-head */
unsigned what_to_draw(void);                                  /* and this one gives the volume knob back when its time is up */
#define PEAK_ON (*(volatile unsigned char *)0x20008874)
unsigned peak_bits(void);                                     /* peak-head: 0 = off, or its width + 1 */
__attribute__((naked, weak)) void take_levels(const unsigned short *from, unsigned short *to) { __asm__("nop\n bx lr"); }  /* scroll-head: a branch */

/* ---- memory ---- */

enum { SLOTS = 5, USED = 7 };
enum { WIDE = 129 };                                          /* columns of the waterfall */
struct view {                                                 /* 0 after power-on; keyer-head makes room here */
    unsigned char shown, lent;                                /* this is on the screen; stock has it for a moment */
    unsigned char fresh, part;                                /* 1 = a value has been changed since the last pass, 2 = and it can be negative; */
                                                              /* where it is between its limits, of BAR */
    unsigned char slot[SLOTS], used[USED];                    /* what the tiles show, and what was switched last, the latest first; 1 + its number */
};
#define VIEW ((volatile struct view *)0x20008958)
_Static_assert(sizeof(struct view) == 16, "that is all there is");

enum { ROW_BYTES = 65, RING_ROWS = 73 };                      /* of the waterfall: two columns in a byte */
#define RING ((unsigned char (*)[ROW_BYTES])0x20005a5c)       /* stock's */
_Static_assert(ROW_BYTES * RING_ROWS <= 0x12c0, "that is how long it is");

enum field {                                                  /* what can change by itself */
    F_VFO, F_MODE, F_SPEED, F_WIDTH, F_VOLTS, F_FREQUENCY, F_STRENGTH, F_ROW_1, F_ROW_2, F_TUNING, F_PASSBAND, F_SPAN, F_LINE_1, F_LINE_2,
    F_RULE, F_TILES, F_CARD = F_TILES + 2 + SLOTS, F_TITLE, F_VALUE, F_BELOW, FIELDS
};
enum { SEGMENTS = 42, LETTERS = 16, IN_FRAME = 27 };          /* of the meter; in a line of text; in the main unit's line */
struct words { char c[LETTERS]; unsigned short own, sign; unsigned char length, ended; };       /* own, sign: a bit for each letter */
enum { MANY = 21 };                                           /* letters in the thin line */
struct ticker { char c[MANY]; unsigned own, sign, first; };   /* the latest at the end, and in bit 0; first: of a prosign */
struct top { unsigned char value, left; };                    /* the highest value lately, and frames until it falls */
enum readout { NONE, WINDOW, LOUDNESS, FILTER };
enum popup { CLOSED, NEW, OPEN, WARNS };                      /* stock's window. NEW: not yet known whether it is a warning */
struct state {                                                /* all 0 before anything has been drawn: main_screen() clears it */
    unsigned char drawn;                                      /* 0 = all of the screen has to be drawn */
    unsigned char begun;
    unsigned char newest, unused;                             /* row of the waterfall */
    unsigned as[FIELDS];
    unsigned char segment[SEGMENTS];                          /* 1 + how it looks */
    unsigned char states[ITEMS];
    unsigned char level, swr, volts, volts_left;
    struct top signal, power;
    int here, station, away;                                  /* Hz: where we listen; a station; what is shown of the difference */
    int ends_at;                                              /* Hz: where these are for: */
    unsigned ends[WIDE / 32 + 1];                             /* a bit for each column where a segment of the license ends */
    unsigned char moved, sure;                                /* frames until an answer is about this frequency; until the station is forgotten */
    unsigned char has_text, count;
    char text[IN_FRAME];                                      /* as it was in the last frame */
    struct words line[2];
    struct ticker ticker;                                     /* the same text. Both are kept, so the style can change at any time */
    unsigned volume;
    unsigned readout_until, card_until;                       /* ticks */
    unsigned char readout, popup, part;                       /* what is in the corner; enum popup; where its value is, of BAR, NO_BAR = none */
    unsigned char middle;                                     /* the bar begins in the middle */
    int edited_at;                                            /* Hz: the filter is being changed, and nothing else; 0 = not, or not any more */
    unsigned edited;                                          /* ticks: the last click for that */
    char title[14], value[12];                                /* stock's window, or the filter */
    const char *card;                                         /* its title, 0 = there has not been any */
    char large[12], below[16];                                /* and what it says, copied: who says it may have it on the stack */
    unsigned card_colour;
};
#define STATE ((struct state *)0x20006dc8)                    /* stock's peaks and levels of the scope */
#define NEW_LEVELS ((unsigned short *)0x20007048)             /* stock's, too, and used as it does */
_Static_assert(sizeof(struct state) <= 0x20007048 - 0x20006dc8, "layout");

/* ---- drawing ---- */

#define APART __attribute__((noinline))                       /* there is one copy of it */

enum { BLACK = 0, WHITE = 0xffffff, GREEN = 0x00ff00, AMBER = 0x00bfff, RED = 0x4040ff, LIGHT_BLUE = 0xffcc66, GRAY = 0x928c8c, DIM = 0x4a4646,
       TILE_ON = 0x227000, TILE_MIND = 0x00548c, EMPTY = 0x282424, HAIRLINE = 0x2c2828, EDGE = 0xe0c090 };
#define DIGITS ((const void *)0x080219dc)

static unsigned mix(unsigned hash, unsigned value) { return (hash ^ value) * 16777619u; }
APART static unsigned hash(const char *text, unsigned h)
{
    while (*text)
        h = mix(h, (unsigned char)*text++);
    return h;
}
APART static int news(int field, unsigned what)                     /* 1 = it is not on the screen yet */
{
    struct state *s = STATE;
    what = mix(what, 2166136261u) | 1;                        /* never 0, which is nothing */
    if (s->as[field] == what)
        return 0;
    s->as[field] = what;
    return 1;
}

static int same(const char *a, const char *b)
{
    while (*a && *a == *b)
        a++, b++;
    return *a == *b;
}
static int least(int a, int b) { return a < b ? a : b; }
static int most(int a, int b) { return a > b ? a : b; }
static int limited(int v, int low, int high) { return most(low, least(v, high)); }
static int distance(int v) { return v < 0 ? -v : v; }
static int copied(char *to, const char *from, int size)
{
    int n = 0;
    for (; n < size - 1 && from[n]; n++)
        to[n] = from[n];
    to[n] = 0;
    return n;
}

APART static unsigned blend(unsigned a, unsigned b, int part)       /* of 256 */
{
    unsigned c = 0;
    for (int shift = 0; shift < 24; shift += 8) {
        int from = a >> shift & 255, to = b >> shift & 255;
        c |= (unsigned)(from + ((to - from) * part >> 8)) << shift;
    }
    return c;
}

/* ---- where things are ---- */

enum { FAR = 500 };                                           /* Hz: a station that is not worth to be shown as one to be tuned */
enum {
    LEFT = 19, RIGHT = LEFT + WIDE - 1,                       /* the waterfall, and all between the tiles and the meter */
    TOP = 46, SHORT = 49, MEDIUM = 69, LONG = RING_ROWS,      /* its rows with large text, with the thin line, and without the decoder */
    CORNER = 97, CORNER_END = 146,
};

/* Two settings in one byte: bit 0 = this screen is on, bit 1 = large text. Never saved: 255, and that is off and thin. A head from before V1.148 only
 * knows 1 as on. */
static unsigned choices(void) { return NEWER->cw_view < 4 ? NEWER->cw_view : 0; }
static int layout_now(void) { return FLAGS & DECODING ? choices() & 2 ? SHORT : MEDIUM : LONG; }              /* rows of the waterfall */

static int squeezed(int x)                                    /* from a column of the scope to one of ours. The middle stays there */
{
    int n = WIDE * (x - 80) + 80;
    return (n < 0 ? n - 159 : n) / 160 + WIDE / 2;
}

struct places { int low, high, sends, hears, notch, notch_low, notch_high; };                   /* columns of ours, -1 = none, or not to be shown */

static int visible(int x) { return x >= 0 && x < WIDE ? x : -1; }

static void find_places(struct places *p)
{
    const int *edges = passband(MODE, TONE);
    int rit = (short)OFFSETS, xit = xit_of(OFFSETS), now = ON_AIR ? xit : rit, up = xit, hz, half;
    int a = squeezed(scope_at(edges[0], now)), b = squeezed(scope_at(edges[1], now));
    if (!ON_AIR && FLAGS & SPLIT)
        up += limited(HZ(VFO_IN_USE ^ 1) - HZ(VFO_IN_USE), -48000, 48000);
    p->low = least(a, b);
    p->high = most(a, b);
    p->sends = visible(squeezed(column(up)));
    p->hears = up != now ? visible(squeezed(column(now))) : -1;
    p->notch = -1;
    if (notch_place(&hz, &half) && !ON_AIR) {
        a = squeezed(scope_at(hz - half, now));
        b = squeezed(scope_at(hz + half, now));
        p->notch = visible(squeezed(scope_at(hz, now)));
        p->notch_low = least(a, b);
        p->notch_high = half ? most(a, b) : p->notch_low - 1;
    }
}

/* ---- the lines at the top ---- */

enum { BLINK = 1000 };                                        /* ticks: half a second */

APART static void status(int field, const char *text, int x, unsigned ink)
{
    if (news(field, hash(text, ink)))
        write_small(text, x, 2, ink);
}

static void status_line(const struct state *s)
{
    char t[16];
    int other = SWAPPED ? 1 : 0, vfo = VFO_IN_USE ^ other, memory = FLAGS & MEMORY;
    if (memory) {
        format(t, "%02d", CHANNEL);
    } else {
        t[0] = (char)('A' + vfo);
        t[1] = 0;
    }
    if (news(F_VFO, hash(t, 0))) {
        box(LEFT, 2, 29, 9, BLACK);
        write(t, memory ? LEFT : LEFT + 2, 2, memory ? &tiny : &small, AMBER, BLACK);
    }
    status(F_MODE, MODE == CWR ? "CWR" : "CW ", 30, GRAY);
    format(t, "%2dWPM", WPM);
    status(F_SPEED, t, 51, WHITE);
    const int *edges = passband(MODE, TONE);
    format(t, "W%d", edges[1] - edges[0]);
    int lit = SELECTED && !(s->edited_at && (TICKS - s->edited) / BLINK & 1);  /* the knob changes it; it blinks as long as nothing else is done */
    if (news(F_WIDTH, hash(t, (unsigned)lit))) {
        int end = 84 + small.width * length(t);
        box(83, 1, 114, 10, BLACK);
        if (lit)
            box(83, 1, end - 1, 10, LIGHT_BLUE);
        write(t, 84, 2, &small, lit ? BLACK : LIGHT_BLUE, lit ? LIGHT_BLUE : BLACK);
    }
}

static void voltage(struct state *s, int new_frame)           /* the readings differ a little, so only one a second is shown */
{
    static const unsigned colours[] = {WHITE, AMBER, RED, RED};
    char t[16];
    if (new_frame && !s->volts_left--) {
        s->volts = VOLTS;
        s->volts_left = 11;
    }
    format(t, "%2d.%dV", s->volts / 10, s->volts % 10);
    status(F_VOLTS, t, 117, colours[VOLTS_COLOUR]);
}

static void frequency(void)
{
    int hz = HZ(SWAPPED ? VFO_IN_USE ^ 1 : VFO_IN_USE), digit = FLAGS & MEMORY || DIAL_FUNCTION ? -1 : DIGIT;      /* that the dial tunes */
    if (news(F_FREQUENCY, mix(mix((unsigned)hz, (unsigned)digit), NOT_LICENSED & 3)))
        digits(hz, digit, DIGITS, 12);
    set_background(BLACK);
}

/* The corner has three lines, the first one in large letters. */
enum { ROW_0 = 12, ROW_1 = 27, ROW_2 = 35 };
APART static void in_corner(int field, const char *text, const struct font *f, unsigned ink)                  /* at its right end */
{
    int x = CORNER_END + 1 - f->width * length(text), y = field == F_ROW_2 ? ROW_2 : field == F_ROW_1 ? ROW_1 : ROW_0;
    int bottom = y + (y == ROW_0 ? 13 : 7);
    if (!news(field, hash(text, ink)))
        return;
    box(CORNER, y, x - 1, bottom, BLACK);
    if (*text)
        write(text, x, y, f, ink, BLACK);
    box(x, y + f->height, CORNER_END, bottom, BLACK);
}
APART static void nothing_in_corner(int field) { in_corner(field, "", &small, 0); }

APART static void show_offset(int field, const char *name, int hz, unsigned ink)
{
    char t[16];
    format(t, "%s %s%d", name, hz > 0 ? "+" : "", hz);
    in_corner(field, t, &small, ink);
}

enum { BEAT = 1500 };                                         /* ticks: 0.75 s after the last change the corner is as it was */
enum { WARNING = 8000, WARNED = 400 };                        /* a warning has 4 s in stock's window, and so many of them can be over already */
enum { FRAME_COLOUR = 0x524642 };

static void read_out(struct state *s, enum readout what)
{
    s->readout = (unsigned char)what;
    s->readout_until = TICKS + BEAT;
}

/* The small letters, twice as high: for words that are too long for the large ones. The library cannot do it, it cuts them off after eight rows. */
static void write_tall(const char *t, int x, int y, unsigned ink)             /* on what is there */
{
    const unsigned char (*glyphs)[8] = (const unsigned char (*)[8])0x08022e58;                /* from the space on. The last row is for commas */
    set_colour(ink);
    for (; *t; t++, x += small.width)
        for (int i = 0; i < 7 * small.width; i++) {
            int column = i % small.width, row = i / small.width;
            if (glyphs[*t - ' '][row] & 0x80 >> column)
                fill(x + column, y + 2 * row, x + column, y + 2 * row + 1);
        }
}

void draw_title(const char *t, int x1, int y, unsigned ink)   /* ends there. Nine letters have a narrow space, or they are wider than the window */
{
    int many = length(t), less = many > 8 ? 4 : 0, x = x1 + 1 - small.width * many + less;
    for (; *t; t++) {
        char letter[2] = {*t, 0};
        write_small(letter, x, y, ink);
        x += small.width - (*t == ' ' ? less : 0);
    }
}
void draw_value(const char *t, int x0, int x1, int y, unsigned ink)           /* a number is large, its unit small behind it. Words as large as they fit */
{
    int n = 0, digits_ = 0, wide = x1 + 1 - x0, all = length(t);
    for (; t[n] == '-' || t[n] == '+' || t[n] == '.' || (t[n] >= '0' && t[n] <= '9'); n++)
        digits_ += t[n] >= '0';
    const char *unit = t + n + (t[n] == ' ');
    box(x0, y, x1, y + large.height - 1, BLACK);
    if (digits_ && ((*unit | 32) >= 'a' || *unit == '%') && *unit) {
        char number[12];
        int x = x1 + 1 - small.width * length(unit), from = x - large.width * n;
        copied(number, t, n + 1);
        write_large(number, from - (from > x0), y, ink);
        write_small(unit, x, y + 5, ink);
    } else if (all * large.width > wide && all * small.width <= wide) {
        write_tall(t, x1 + 1 - small.width * all, y, ink);
    } else if (*t) {
        const struct font *f = all * large.width <= wide ? &large : &tiny;
        write(t, x1 + 1 - f->width * all, y, f, ink, BLACK);
    }
}
void draw_bar(int part, int middle, int x1, int y)
{
    int x = x1 - BAR - 1, from = middle ? BAR / 2 : 0;
    box(x, y + 2, x1, y + 3, FRAME_COLOUR);
    box(x + least(from, part), y + 2, x + most(from, part), y + 3, GREEN);
    box(x + part, y, x + part + 1, y + 5, WHITE);
}
static void large_value(const char *t)
{
    if (news(F_STRENGTH, hash(t, GREEN)))
        draw_value(t, CORNER, CORNER_END, ROW_0, GREEN);
}
static void small_bar(int part, int middle)
{
    if (!news(F_ROW_2, 1 + (unsigned)(part << 1 | middle)))   /* never 0, which is what has not been drawn */
        return;
    box(CORNER, ROW_2, CORNER_END, ROW_2 + 7, BLACK);
    draw_bar(part, middle, CORNER_END, ROW_2 + 1);
}

static int is_reading_out(struct state *s)                    /* 1 = the corner is taken */
{
    char t[16];
    const char *title = s->title, *value = s->value;
    if (s->readout && (int)(TICKS - s->readout_until) >= 0)
        s->readout = NONE;
    enum readout what = s->readout ? s->readout : s->edited_at ? FILTER : NONE;
    int part = what == WINDOW ? s->part : NO_BAR;
    if (!what)
        return 0;
    if (what == LOUDNESS) {
        title = FLAGS & PHONES ? "PHONES" : "SPEAKER";
        format(t, "%d %%", (volume_step() * 100 + VOLUME_STEPS / 2) / VOLUME_STEPS);
        value = t;
        part = volume_step() * BAR / VOLUME_STEPS;
    }
    large_value(value);
    if (what == FILTER) {                                     /* what gets through; stock has two filters */
        const struct filter *f = CLASSES[2];
        format(t, "%d-%d Hz", most(f->low1, f->low2) + TONE, least(f->high1, f->high2) + TONE);
        in_corner(F_ROW_2, t, &tiny, GRAY);
    } else if (part == NO_BAR) {
        nothing_in_corner(F_ROW_2);
    } else {
        small_bar(part, what == WINDOW && s->middle);
    }
    if (news(F_ROW_1, hash(title, GREEN))) {
        box(CORNER, ROW_1, CORNER_END, ROW_1 + 7, BLACK);
        draw_title(title, CORNER_END, ROW_1, GREEN);
    }
    return 1;
}

static int is_lent(void) { return DIAL_FUNCTION || VOLUME_KNOB_LENT; }         /* the dial or the volume knob is for what is in stock's window */

static void corner(struct state *s)
{
    enum { S9 = 50 };                                         /* dB above the lowest */
    char t[16];
    int rit = (short)OFFSETS, xit = xit_of(OFFSETS), split = FLAGS & SPLIT && !ON_AIR, away = s->away;
    int offset = s->popup == OPEN && is_lent() && s->title[1] == 'I' && s->title[2] == 'T';               /* RIT or XIT is being set */
    if (is_reading_out(s))
        return;
    if (ON_AIR) {
        int less = less_than_1_w(), tenths = less ? tenths_of_a_watt[less] : s->power.value;               /* the sensor sees too little then */
        tenths += !less && tenths >= 6 && tenths < 12;        /* stock's formula makes 0.9 of a real 1 W */
        if (tenths < 100)
            format(t, "%d.%dW", tenths / 10, tenths % 10);
        else
            format(t, "%dW", (tenths + 5) / 10);
        in_corner(F_STRENGTH, t, &large, AMBER);
        tenths = 10 + s->swr * 682 / 1000;
        format(t, "SWR %d.%d", tenths / 10, tenths % 10);
        in_corner(F_ROW_1, less ? "" : t, &small, tenths > 30 ? RED : AMBER);
    } else {
        int db = s->signal.value, over = (db - S9 + 5) / 10 * 10;
        format(t, over > 0 ? "S9+%d" : "S%d", over > 0 ? over : least((db + 7) / 6, 9));
        in_corner(F_STRENGTH, t, &large, WHITE);
        if (rit && (split || xit)) {
            show_offset(F_ROW_1, "RIT", rit, LIGHT_BLUE);
        } else if (!s->sure || distance(away) > FAR) {
            nothing_in_corner(F_ROW_1);
        } else if (distance(away) <= 5) {
            in_corner(F_ROW_1, "TUNED", &small, GREEN);
        } else {
            format(t, "%s%d HZ", away > 0 ? "+" : "", away);
            in_corner(F_ROW_1, t, &small, GRAY);
        }
    }
    if (offset) {
        copied(t, s->title, 4);
        show_offset(F_ROW_2, t, t[0] == 'R' ? rit : xit, GREEN);
    } else if (split) {                                       /* where exactly it sends */
        int hz = HZ(VFO_IN_USE ^ 1) + xit, near = hz / 100000 == HZ(VFO_IN_USE) / 100000;
        if (near)                                             /* the digits that can differ, and larger */
            format(t, "TX %02d.%02d", hz / 1000 % 100, hz / 10 % 100);
        else
            format(t, "%d.%03d.%02d", hz / 1000000, hz / 1000 % 1000, hz / 10 % 100);
        in_corner(F_ROW_2, t, near ? &small : &tiny, NOT_LICENSED >> 2 & 3 ? RED : AMBER);
    } else if (xit) {
        show_offset(F_ROW_2, "XIT", xit, AMBER);
    } else if (rit) {
        show_offset(F_ROW_2, "RIT", rit, LIGHT_BLUE);
    } else {
        nothing_in_corner(F_ROW_2);
    }
}

/* ---- the tuning line ---- */

/* The main unit answers in every frame how far the station is from the CW tone (station.h). It needs half a second of the station after the dial has
 * moved, and its answer another moment. So the station is kept as a frequency on the air, and the mark moves as soon as the dial does. */
static void find_station(struct state *s)                     /* with every frame */
{
    enum { LATE = 4, REMEMBERED = 30 };                       /* frames */
    int here = HZ(VFO_IN_USE) + (short)OFFSETS, off = (int)(REPLY >> STATION & 0x7ff) - 1024;
    if (here != s->here)
        s->moved = LATE;
    s->here = here;
    if (s->moved) {
        s->moved--;
    } else if (REPLY & ANSWER && off != -1024) {
        s->station = here + (MODE == CWR ? -off : off);
        s->sure = REMEMBERED;
    }
    if (s->sure)
        s->sure--;
}

static void tuning_line(struct state *s)
{
    enum { X = 24, COLUMNS = 72, Y = 39, ROWS = 4, REACH = 35, FULL = 100 };  /* pixels to either side, for so many Hz */
    int here = HZ(VFO_IN_USE) + (short)OFFSETS, away = s->station - here, known = s->sure && !ON_AIR && distance(away) <= FAR;
    if (distance(away - s->away) > 2 || !s->sure)
        s->away = away;                                       /* not every Hz, or it is never still */
    int at = limited(s->away * REACH / FULL, -REACH, REACH), to = distance(at), warm = limited((distance(s->away) - 8) * 6, 0, 256);
    if (!news(F_TUNING, ON_AIR ? 1 : known ? mix((unsigned)at, (unsigned)warm) : 2))
        return;
    unsigned colour = blend(GREEN, AMBER, warm);
    unsigned short line[COLUMNS];
    window(X, X + COLUMNS - 1, Y, Y + ROWS - 1);
    begin_pixels();
    for (int y = 0; y < ROWS; y++) {
        for (int i = 0; i < COLUMNS; i++) {
            int x = i - COLUMNS / 2, inner = y > 0 && y < ROWS - 1, along = at < 0 ? -x : x;
            unsigned c = inner ? HAIRLINE : BLACK;
            if (known && inner && along > 0 && along <= to)
                c = blend(HAIRLINE, colour, 90 + 166 * along / to);
            if (!x)
                c = GRAY;
            if (known && distance(x - at) <= 1)
                c = colour;
            line[i] = ON_AIR ? 0 : lcd_colour(c);
        }
        send_pixels(line, COLUMNS);
    }
}

/* ---- the waterfall ---- */

enum { SHADES = 15 };
static const unsigned char shades[SHADES] = {0, 4, 6, 8, 9, 10, 11, 12, 13, 15, 18, 21, 25, 30, 35};    /* levels: close together where noise ends */

static int code_at(const unsigned char *row, int x) { return row[x / 2] >> (x & 1) * 4 & 15; }
static void set_code(unsigned char *row, int x, int code)
{
    int shift = (x & 1) * 4;
    row[x / 2] = (unsigned char)((row[x / 2] & ~(15 << shift)) | code << shift);
}

/* Where license-head has its dashed lines. They stand still here, as on stock's scope: in the rows of the waterfall they moved down, like a
 * station that sends dots. */
static void one_end(int x, int row)
{
    (void)row;
    if (visible(squeezed(x)) >= 0)
        STATE->ends[squeezed(x) / 32] |= 1u << squeezed(x) % 32;
}
static void find_ends(struct state *s)
{
    for (int i = 0; i <= WIDE / 32; i++)
        s->ends[i] = 0;
    boundaries(one_end, 0);
}
static int is_end(const struct state *s, int x) { return s->ends[x / 32] >> x % 32 & 1; }

static void new_row(struct state *s)
{
    int n = s->newest = s->newest ? (unsigned char)(s->newest - 1) : RING_ROWS - 1;
    for (int x = 0; x < WIDE; x++)
        set_code(RING[n], x, 0);
    for (int i = 0; i < 160; i++) {                           /* what falls into the same column: the stronger one */
        int x = squeezed(i), code = 0;
        while (code < SHADES - 1 && 2 * NEW_LEVELS[i] >= shades[code] + shades[code + 1])
            code++;                                           /* the nearest */
        if (code > code_at(RING[n], x))
            set_code(RING[n], x, code);
    }
}

static int in_steps(int place) { return WIDE * place / 160; }

int view_moves(int was, int place)                            /* scroll-head: the scope has moved. 1 = what is on it here went along */
{
    if (!VIEW->shown)
        return 0;
    int by = in_steps(place) - in_steps(was);                 /* so it does not add up to a wrong place */
    for (int n = 0; n < RING_ROWS; n++)
        for (int i = 0; i < WIDE; i++) {
            int x = by > 0 ? i : WIDE - 1 - i, from = x + by;
            set_code(RING[n], x, from >= 0 && from < WIDE ? code_at(RING[n], from) : 0);
        }
    return 1;
}

struct rectangle { int x0, y0, x1, y1; };                     /* all of them included */

static void waterfall_part(const struct state *s, const struct places *p, const unsigned short *colours, int x0, int y0, int x1, int y1)
{
    unsigned short line[WIDE + 1];                            /* a byte has two columns, and WIDE is odd */
    if (x0 > x1 || y0 > y1)
        return;
    window(x0, x1, y0, y1);
    begin_pixels();
    for (int y = y0 - TOP; y <= y1 - TOP; y++) {
        const unsigned char *row = RING[(s->newest + y) % RING_ROWS];
        for (unsigned short *to = line; to < line + WIDE; to += 2, row++) {                   /* most of the time goes here */
            to[0] = colours[*row & 15];
            to[1] = colours[*row >> 4];
        }
        for (int i = 0; i <= WIDE / 32 && y % 5 < 3; i++)
            for (unsigned ends = s->ends[i]; ends; ends &= ends - 1)
                line[32 * i + __builtin_ctz(ends)] = lcd_colour(RED);
        if (!(y & 1)) {
            unsigned short edge = lcd_colour(EDGE);
            if (visible(p->low) >= 0)
                line[p->low] = edge;
            if (visible(p->high) >= 0)
                line[p->high] = edge;
        }
        if ((y & 3) < 2) {
            if (p->notch >= 0)
                line[p->notch] = lcd_colour(p->notch_high < p->notch_low ? GRAY : WHITE);
            if (p->hears >= 0 && p->sends >= 0)
                line[p->sends] = lcd_colour(AMBER);
            if (p->hears >= 0)
                line[p->hears] = lcd_colour(LIGHT_BLUE);
        }
        send_pixels(line + x0 - LEFT, x1 - x0 + 1);
    }
}

static void waterfall(const struct state *s, const struct places *p, const struct rectangle *card)              /* and not where the card is */
{
    int bottom = TOP + layout_now() - 1;
    unsigned short colours[SHADES];
    for (int i = 0; i < SHADES; i++)
        colours[i] = lcd_colour(waterfall_colour(10 * shades[i]));
    waterfall_part(s, p, colours, LEFT, TOP, RIGHT, card->y0 - 1);
    waterfall_part(s, p, colours, LEFT, card->y0, card->x0 - 1, card->y1);
    waterfall_part(s, p, colours, card->x1 + 1, card->y0, RIGHT, card->y1);
    waterfall_part(s, p, colours, LEFT, card->y1 + 1, RIGHT, bottom);
}

static int passband_bar(const struct state *s, const struct places *p)       /* above it. 1 = something has moved */
{
    enum { Y = TOP - 3, ROWS = 3 };
    unsigned h = 0;
    for (const int *n = &p->low; n <= &p->notch_high; n++)
        if (p->notch >= 0 || n <= &p->notch)
            h = mix(h, (unsigned)*n);
    for (int i = 0; i <= WIDE / 32; i++)
        h = mix(h, s->ends[i]);
    if (!news(F_PASSBAND, h))
        return 0;
    window(LEFT, RIGHT, Y, Y + ROWS - 1);
    begin_pixels();
    for (int y = 0; y < ROWS; y++) {
        unsigned short line[WIDE];
        for (int x = 0; x < WIDE; x++) {
            int gap = p->notch >= 0 && x >= p->notch_low && x <= p->notch_high;
            line[x] = is_end(s, x) ? lcd_colour(RED) : y == 1 && x >= p->low && x <= p->high && !gap ? lcd_colour(LIGHT_BLUE) : 0;
        }
        if (p->hears >= 0)
            line[p->hears] = lcd_colour(LIGHT_BLUE);
        if (p->sends >= 0)
            line[p->sends] = lcd_colour(AMBER);
        send_pixels(line, WIDE);
    }
    return 1;
}

static void span_line(void)                                   /* below it, when there is no text */
{
    enum { Y = 120, MIDDLE = Y + 3 };
    char t[16];
    int tenths = span_hz[zoom_of(SETTINGS[ZOOM_WORD])] / 100;
    format(t, tenths % 10 ? "%d.%d kHz" : "%d kHz", tenths / 10, tenths % 10);
    if (!news(F_SPAN, hash(t, 0)))
        return;
    int half = tiny.width * length(t) / 2, middle = LEFT + WIDE / 2;
    box(LEFT, Y, RIGHT, Y + 7, BLACK);
    write(t, middle - half + 1, Y, &tiny, GRAY, BLACK);
    box(LEFT, MIDDLE, middle - half - 4, MIDDLE, DIM);
    box(middle + half + 4, MIDDLE, RIGHT, MIDDLE, DIM);
    box(LEFT, MIDDLE - 2, LEFT, MIDDLE + 2, GRAY);
    box(RIGHT, MIDDLE - 2, RIGHT, MIDDLE + 2, GRAY);
}

/* ---- decoded text ---- */

static void break_line(struct state *s)                       /* the word that is being received moves on to the next line */
{
    struct words *upper = &s->line[0], *l = &s->line[1];
    int from = l->length, end;
    while (!l->ended && from && l->c[from - 1] != ' ')
        from--;
    from = from ? from : l->length;                           /* it fills all of the line */
    for (int i = 0; i < from; i++)
        upper->c[i] = l->c[i];
    upper->own = l->own;
    upper->sign = l->sign;
    for (end = from; end && upper->c[end - 1] == ' '; end--)
        ;
    upper->length = (unsigned char)end;
    l->length = (unsigned char)(l->length - from);
    for (int i = 0; i < l->length; i++)
        l->c[i] = l->c[i + from];
    l->own = (unsigned short)(l->own >> from);
    l->sign = (unsigned short)(l->sign >> from);
    l->ended = 0;
}

static void push(struct ticker *t, char c, int own, int sign, int first)
{
    if (c == ' ' && t->c[MANY - 1] <= ' ')                    /* 0: nothing yet */
        return;
    for (int i = 0; i < MANY - 1; i++)
        t->c[i] = t->c[i + 1];
    t->c[MANY - 1] = c;
    t->own = t->own << 1 | (unsigned)own;
    t->sign = t->sign << 1 | (unsigned)sign;
    t->first = t->first << 1 | (unsigned)first;
}

static void add_character(struct state *s, unsigned c, int own)
{
    struct words *l = &s->line[1];
    const char *letters = 0;
    int n = 1;
    if (c == ' ') {
        push(&s->ticker, ' ', 0, 0, 0);
        if (l->length == LETTERS)
            l->ended = 1;                                     /* there is no room for the space, but the word is complete */
        if (!l->length || l->length == LETTERS || l->c[l->length - 1] == ' ')
            return;
    }
    if (c - 1 < PROSIGNS) {
        letters = prosign_letters[c - 1];
        n = letters[2] ? 3 : 2;
    }
    while (l->length + n > LETTERS)
        break_line(s);
    for (int i = 0; i < n; i++) {
        unsigned bit = 1u << l->length;
        l->own = (unsigned short)(own ? l->own | bit : l->own & ~bit);
        l->sign = (unsigned short)(letters ? l->sign | bit : l->sign & ~bit);
        l->c[l->length++] = letters ? letters[i] : c > ' ' && c < 127 ? (char)c : ' ';
        if (c != ' ')
            push(&s->ticker, l->c[l->length - 1], own != 0, letters != 0, letters && !i);
    }
}

static int follows(const struct state *s, int n)              /* the frame has n characters more than the last one */
{
    for (int i = 0; i < IN_FRAME - n; i++)
        if (TEXT[i] != (unsigned char)s->text[i + n])
            return 0;
    return 1;
}

/* The frame only says of the last seven characters whose they are. All else that is known is in memory that stock clears for every menu, and then the
 * older ones of our own would be green. So whose they are is kept here, with the last four characters and the count to find them again. */
struct before { unsigned own; unsigned char tail[4], count; };                 /* own: bit 0 = the last one */
#define BEFORE ((volatile struct before *)0x200097f0)         /* unused, after power-head's. Not cleared at start-up */
_Static_assert(0x200097f0 + sizeof(struct before) <= 0x20009800, "filter-head has the memory after it");

static unsigned whose_before(unsigned count)
{
    int since = (int)((count - BEFORE->count) & TAKEN_BITS), from = IN_FRAME - since - 4;
    if (from < 0)
        return 0;                                             /* too long ago */
    for (int i = 0; i < 4; i++)
        if (TEXT[from + i] != BEFORE->tail[i])
            return 0;
    return BEFORE->own << since;
}

static int is_counted(void)                                   /* the main unit says how much it was and whose */
{
    return (MAIN_VERSION >= 0x1123 || (MAIN_VERSION >= 0x200 && MAIN_VERSION < 0x1000)) && is_reply(REPLY);
}
static void remember(unsigned own)
{
    BEFORE->own = own;
    for (int i = 0; i < 4; i++)
        BEFORE->tail[i] = TEXT[IN_FRAME - 4 + i];
}
enum { NEAR = 2 };                                            /* the count and the text can be from slightly different moments */

/* For decoder-head, which has the same text on the usual screen: whose it is, bit 0 = the last character. With every frame. There BEFORE is all
 * that is kept from the last one. */
unsigned whose_text_is(void)
{
    int counts = is_counted(), n = IN_FRAME, off;
    unsigned count = REPLY >> TAKEN & TAKEN_BITS, own = REPLY >> OWN & OWN_BITS, all;
    int told = counts ? (int)((count - BEFORE->count) & TAKEN_BITS) : 0;
    if (!TEXT[0])
        return 0;
    for (int i = 0; i <= NEAR + IN_FRAME && n == IN_FRAME; i++) {             /* as many as the main unit says, if that can be, or the fewest that fit */
        int some = i <= NEAR ? told + i : i - NEAR - 1, from = IN_FRAME - some - 4, k = 0;
        while (k < 4 && from >= 0 && TEXT[from + k] == BEFORE->tail[k])
            k++;
        n = k == 4 ? some : n;
    }
    off = counts && distance(n - told) <= NEAR ? n - told : 0;
    all = BEFORE->own << n;
    for (int back = 0; back < n; back++) {
        int at = most(back - off, 0);
        all |= (counts ? at < 7 ? own >> at & 1 : 0 : n < IN_FRAME && ON_AIR ? 1u : 0) << back;
    }
    remember(all);
    if (counts)
        BEFORE->count = (unsigned char)((count + (unsigned)off) & TAKEN_BITS);
    return all;
}

static void take_text(struct state *s)                        /* with every frame. It has the last 27 characters of all */
{
    int counts = is_counted(), n = IN_FRAME, off = 0;
    unsigned count = REPLY >> TAKEN & TAKEN_BITS, own = REPLY >> OWN & OWN_BITS;
    if (!TEXT[0])                                             /* the decoder has not begun yet */
        return;
    unsigned before = counts && !s->has_text ? whose_before(count) : 0, all = BEFORE->own;
    if (s->has_text) {                                        /* as many as the main unit says, if that can be; else the fewest that fit */
        int told = counts ? (int)((count - s->count) & TAKEN_BITS) : 0;
        for (int i = 0; i <= NEAR + IN_FRAME; i++) {
            int some = i <= NEAR ? told + i : i - NEAR - 1;
            if (some < IN_FRAME && follows(s, some)) {
                n = some;
                break;
            }
        }
        off = counts && distance(n - told) <= NEAR ? n - told : 0;
    }
    for (int i = IN_FRAME - n; i < IN_FRAME; i++) {
        int back = most(IN_FRAME - 1 - i - off, 0);           /* from the last one that is counted */
        int ours = counts ? (back < 7 ? own : before) >> back & 1 : s->has_text && ON_AIR;
        add_character(s, TEXT[i], ours);
        all = all << 1 | (unsigned)ours;
    }
    remember(all);
    for (int i = 0; i < IN_FRAME; i++)
        s->text[i] = (char)TEXT[i];
    if (counts || !s->has_text)
        s->count = BEFORE->count = (unsigned char)((count + (unsigned)off) & TAKEN_BITS);
    s->has_text = 1;
}

static void text_line(struct state *s, int n)
{
    enum { X = 20, UPPER = 98, PITCH = 15 };
    const struct words *l = &s->line[n];
    int y = UPPER + n * PITCH;
    unsigned colours[2] = {decoder_colour(), AMBER}, h = mix(colours[0], l->length);
    for (int i = 0; i < l->length; i++)
        h = mix(h, (unsigned char)l->c[i]);
    if (!news(F_LINE_1 + n, mix(mix(h, l->own), l->sign)))
        return;
    unsigned short below[LETTERS * 8];                        /* the row of pixels under the letters, for prosigns */
    for (int own = 0; own < 2 && !n; own++)
        colours[own] = blend(BLACK, colours[own], 160);
    for (int i = 0; i < LETTERS; i++) {
        char letter[2] = {i < l->length ? l->c[i] : ' ', 0};
        unsigned colour = colours[l->own >> i & 1];
        int sign = i < l->length && l->sign >> i & 1, last = i + 1 >= l->length || !(l->sign >> (i + 1) & 1);
        write_large(letter, X + 8 * i, y, colour);
        for (int x = 0; x < 8; x++)
            below[8 * i + x] = sign && !(last && x == 7) ? lcd_colour(colour) : 0;
    }
    window(X, X + LETTERS * 8 - 1, y + 14, y + 14);
    begin_pixels();
    send_pixels(below, LETTERS * 8);
    if (n && l->length < LETTERS)                             /* where the next one comes */
        box(X + 8 * l->length + 1, y + 11, X + 8 * l->length + 6, y + 12, decoder_colour());
}

static void thin_line(const struct state *s)                  /* it enters at the right, as on the usual screen */
{
    enum { X = 21, Y = 117, UNDERLINE = 125, PITCH = 6 };
    const struct ticker *t = &s->ticker;
    unsigned colours[2] = {decoder_colour(), AMBER}, h = mix(mix(mix(colours[0], t->own), t->sign), t->first);
    int cut = 1;                                              /* a prosign is there as a whole or not at all */
    for (int i = 0; i < MANY; i++)
        h = mix(h, (unsigned char)t->c[i]);
    if (!news(F_LINE_1, h))
        return;
    unsigned short below[MANY * PITCH];
    for (int i = 0; i < MANY; i++) {
        unsigned bit = 1u << (MANY - 1 - i), colour = colours[(t->own & bit) != 0];
        int sign = (t->sign & bit) != 0, goes_on = t->sign & bit >> 1 && !(t->first & bit >> 1);
        cut = cut && sign && !(t->first & bit);
        char letter[2] = {cut || !t->c[i] ? ' ' : t->c[i], 0};
        write_small(letter, X + PITCH * i, Y, colour);
        for (int x = 0; x < PITCH; x++)
            below[PITCH * i + x] = sign && !cut && (x < PITCH - 1 || goes_on) ? lcd_colour(colour) : 0;
    }
    window(X, X + MANY * PITCH - 1, UNDERLINE, UNDERLINE);
    begin_pixels();
    send_pixels(below, MANY * PITCH);
}

/* ---- the meter ---- */

static void raise(struct top *t, int value)                   /* with every frame */
{
    if (value >= t->value) {
        t->value = (unsigned char)value;
        t->left = 12;
    } else if (t->left) {
        t->left--;
    } else {
        t->value = (unsigned char)(t->value - (t->value - value + 3) / 4);
    }
}

static void measure(struct state *s)                          /* with every frame */
{
    enum { NOTHING = 256 - 123, MOST = 100 };                 /* dBm; dB above that. S9 is in the middle */
    if (ON_AIR) {
        raise(&s->power, least(SENT_POWER, 200));
        if (SENT_POWER > 5)                                   /* there is none to measure between dits */
            s->swr = REFLECTED;
        s->level = (unsigned char)least(SENT_POWER, 200);
        s->signal = (struct top){0, 0};
        return;
    }
    int db = limited(SIGNAL - NOTHING, 0, MOST);
    raise(&s->signal, db);
    s->level = (unsigned char)(db >= s->level ? db : s->level - (s->level - db + 2) / 3);
    s->power = (struct top){0, 0};
    s->swr = 0;
}

static void meter(struct state *s)                            /* only the segments that look different now */
{
    enum { X = 150, WIDTH = 9, SLIM = 3, BOTTOM = 125, PITCH = 3, S9 = 21, STRONG = 33 };
    enum { DARK, LOW, MIDDLE, HIGH, HELD, SENDS };
    static const unsigned colours[] = {EMPTY, GREEN, AMBER, RED, WHITE, AMBER};
    int full = ON_AIR ? 200 : 100, on = (s->level * SEGMENTS + full / 2) / full, held = ON_AIR ? -1 : s->signal.value * SEGMENTS / full - 1;
    int swr = ON_AIR ? least(s->swr * SEGMENTS / 44, SEGMENTS) : 0;
    for (int i = 0; i < SEGMENTS; i++) {
        int main = i < on ? ON_AIR ? SENDS : i < S9 ? LOW : i < STRONG ? MIDDLE : HIGH : i == held && held > 0 ? HELD : DARK;
        int slim = !ON_AIR ? HELD : i >= swr ? DARK : i < 14 ? LOW : i < 24 ? MIDDLE : HIGH;                    /* up to 2, and up to 3 */
        unsigned char code = (unsigned char)(1 + main + 16 * slim);
        int y = BOTTOM - PITCH * i, end = X + WIDTH - 1, split = end - SLIM;
        if (code == s->segment[i])
            continue;
        s->segment[i] = code;
        box(X, y, ON_AIR ? split - 1 : end, y + 1, colours[main]);
        if (!ON_AIR)
            continue;
        box(split, y, split, y + 1, BLACK);
        box(split + 1, y, end, y + 1, colours[slim]);
    }
}

/* ---- tiles ---- */

enum { OFF, ON, MIND };                                       /* dimmed; green; amber: something that is easy to forget, and then puzzling */

static int state_of(int item)
{
    int agc = AGC_SPEED;
    switch (item) {
    case NR: return MORE->reduce;
    case NB: return FLAGS & BLANKING ? ON : OFF;
    case PK: return PEAK_ON & 1;
    case NF: return NOTCH->on & 1;                            /* the one for CW */
    case PRE: return PREAMP == 1 ? ON : PREAMP == 2 ? MIND : OFF;
    case AGC: return agc == 3 ? OFF : agc ? ON : MIND;
    case SPL: return FLAGS & SPLIT ? MIND : OFF;
    case TUN: return FLAGS & TUNER_IN ? ON : OFF;
    case LCK: return FLAGS & LOCKED ? MIND : OFF;
    case PHN: return FLAGS & PHONES ? ON : OFF;
    case MSG: return PLAY->message ? MIND : OFF;
    case KEY: return SAVED->other.side_jack == FOR_PADDLE || SAVED->other.side_jack == FOR_STRAIGHT_KEY;
    case BAT: return allowed_power(WATTS) < WATTS ? MIND : OFF;
    case LIC: return NOT_LICENSED >> (FLAGS & SPLIT ? 2 : 0) & 3 ? MIND : OFF;                               /* where it would send */
    }
    return OFF;
}

static unsigned letter(char c)
{
    for (unsigned i = 0; i < sizeof letters / sizeof *letters; i++)
        if (letters[i] >> 20 == (unsigned char)c)
            return letters[i];
    return 0;
}

static void tile(int slot, int picture, const char *name, int state)
{
    static const unsigned papers[] = {BLACK, TILE_ON, TILE_MIND};
    enum { SIZE = 17, PITCH = 18, GAP = 2 };
    int y = slot * PITCH + (slot > 1 ? GAP : 0), last = SIZE - 1;
    if (!news(F_TILES + slot, picture < 0 ? 0 : hash(name, mix((unsigned)picture + 1, (unsigned)state))))
        return;
    unsigned short line[SIZE], paper = lcd_colour(papers[state]), ink = lcd_colour(state ? WHITE : DIM);
    box(0, y, last, y + last, papers[state]);
    if (picture < 0)
        return;
    if (state)
        for (int i = 0; i < 4; i++) {
            int x = i & 1 ? last : 0, at = i & 2 ? y + last : y;
            box(x, at, x, at, BLACK);
        }
    window(4, 11, y + 1, y + 8);
    begin_pixels();
    for (int row = 0; row < 8; row++) {
        for (int x = 0; x < 8; x++)
            line[x] = tiles[picture].rows[row] & 0x80 >> x ? ink : paper;
        send_pixels(line, 8);
    }
    int wide = 5 * length(name) - 1;
    window((SIZE - wide) / 2, (SIZE - wide) / 2 + wide - 1, y + 10, y + 14);
    begin_pixels();
    for (int row = 0; row < 5; row++) {
        for (int x = 0; x < wide; x++)
            line[x] = x % 5 < 4 && letter(name[x / 5]) & 0x80000u >> (4 * row + x % 5) ? ink : paper;
        send_pixels(line, wide);
    }
}

static void choose_tiles(struct state *s, int first)          /* which five are to be seen. One that stays keeps its place */
{
    volatile struct view *v = VIEW;
    unsigned chosen = 0;
    unsigned char pick[SLOTS];
    int n = 0;
    for (int i = 0; i < ITEMS; i++) {
        int now = state_of(i);
        if (now == s->states[i])
            continue;
        s->states[i] = (unsigned char)now;
        if (first || i >= SWITCHES)                           /* it only has been looked at, or it changes by itself */
            continue;
        int at = 0;
        while (at < USED - 1 && v->used[at] != i + 1)
            at++;
        for (; at; at--)
            v->used[at] = v->used[at - 1];
        v->used[0] = (unsigned char)(i + 1);
    }
    for (int state = MIND; state >= OFF; state--)             /* first what needs attention, then what is on, and what has been. The latest first */
        for (int k = 0; k < (state ? USED + ITEMS : USED) && n < SLOTS; k++) {
            int i = k < USED ? v->used[k] - 1 : k - USED;
            if (i < 0 || i >= ITEMS || chosen >> i & 1 || s->states[i] != state)
                continue;
            chosen |= 1u << i;
            pick[n++] = (unsigned char)i;
        }
    for (int slot = 0; slot < SLOTS; slot++) {
        int i = v->slot[slot] - 1;
        if (i >= 0 && i < ITEMS && chosen >> i & 1)
            chosen &= ~(1u << i);
        else
            v->slot[slot] = 0;
    }
    for (int slot = 0, k = 0; slot < SLOTS; slot++) {
        while (!v->slot[slot] && k < n) {
            if (chosen >> pick[k] & 1)
                v->slot[slot] = (unsigned char)(pick[k] + 1);
            k++;
        }
    }
}

static void all_tiles(struct state *s)
{
    int rit = (short)OFFSETS != 0, xit = xit_of(OFFSETS) != 0, both = xit ? rit ? BOTH_TILE : XIT_TILE : RIT_TILE;
    if (news(F_RULE, 1))
        box(3, 36, 13, 36, DIM);
    tile(0, BREAK_IN_TILE, tiles[BREAK_IN_TILE].name, FLAGS & BREAK_IN ? ON : OFF);
    tile(1, both, tiles[both].name, xit ? MIND : rit ? ON : OFF);
    for (int i = 0; i < SLOTS; i++) {
        static const char speeds[][4] = {"A--", "A-S", "A-F", "AGC"};         /* as stock writes them */
        int item = VIEW->slot[i] - 1, state = item < 0 ? OFF : s->states[item], picture = item == PRE && state == MIND ? ATT : item;
        tile(2 + i, picture, item < 0 ? "" : item == AGC ? speeds[AGC_SPEED & 3] : tiles[picture].name, state);
    }
}

/* ---- cards ---- */

enum { CARD_LEFT = 36, CARD_RIGHT = 131, CARD_TOP = 50, CARD_BOTTOM = 89, PAPER = 0x181010, TITLE = 0xbeb0aa };

static void open_card(struct state *s, const char *title, const char *value, const char *below, unsigned colour, int ticks)
{
    s->card = title;
    copied(s->large, value, sizeof s->large);
    copied(s->below, below, sizeof s->below);
    s->card_colour = colour;
    s->card_until = TICKS + (unsigned)ticks;
}
static void notice(struct state *s, const char *title, const char *value)      /* stays as long as this comes in every pass */
{
    open_card(s, title, value, "", AMBER, 1000);
}
int tuner_card(const char *value, const char *below, unsigned colour)         /* tuner-head: how it went. 0 = it is the usual screen */
{
    if (VIEW->shown)
        open_card(STATE, "ANTENNA TUNER", value, below, colour, 5000);
    return VIEW->shown;
}

#define TUNING_CARD "ANTENNA TUNER", "TUNING"

static const char *filter_value(char *value)                  /* from the label below stock's icon, such as "> W250": what the knob sets */
{
    static const struct { char letter; char name[8]; } names[] = {{'W', "WIDTH"}, {'C', "CENTER"}, {'L', "LOW"}, {'H', "HIGH"}};
    const char *t = WINDOW_TEXT;
    while (*t == '>' || *t == ' ')
        t++;
    format(value, "%s Hz", *t ? t + 1 : t);
    for (unsigned i = 0; i < sizeof names / sizeof *names; i++)
        if (names[i].letter == *t)
            return names[i].name;
    return CLASSES[2]->second ? "BPF 2" : "BPF 1";
}

APART static void on_card(int field, const char *text, int y, const struct font *f, unsigned ink)              /* in the middle */
{
    enum { X0 = CARD_LEFT + 2, X1 = CARD_RIGHT - 2 };
    int wide = f->width * length(text), x = (X0 + X1 + 1 - wide) / 2, bottom = y + f->height - 1;
    if (!news(field, hash(text, ink)))
        return;
    box(X0, y, x - 1, bottom, PAPER);
    write(text, x, y, f, ink, PAPER);
    box(x + wide, y, X1, bottom, PAPER);
}

static unsigned ink_of(const char *title, const char *value)  /* red: it does not send any more. Amber: something else that one should know */
{
    static const struct { char text[9]; unsigned ink; } warnings[] = {
        {"STUCK", RED}, {"STOPPED", RED}, {"LOW BATT", AMBER}, {"TX LIMIT", AMBER}, {"OFF BAND", AMBER}, {"NO MATCH", AMBER}, {"NO POWER", AMBER}};
    for (unsigned i = 0; i < sizeof warnings / sizeof *warnings; i++)
        if (same(title, warnings[i].text) || same(value, warnings[i].text))
            return warnings[i].ink;
    return GREEN;
}

static int draw_card(struct state *s, struct rectangle *r)    /* where it is, with a border around it. 1 = the waterfall has another shape now */
{
    int own = s->card && (int)(TICKS - s->card_until) < 0, card = own || s->popup == WARNS, below = own && *s->below;
    int y = CARD_TOP + (below ? -1 : 5);
    int other = news(F_CARD, (unsigned)(card ? 2 + below : 1));
    *r = (struct rectangle){CARD_LEFT - 1, CARD_TOP - 1, CARD_RIGHT + 1, card ? CARD_BOTTOM + 1 : CARD_TOP - 2};
    if (!card)
        return other;
    if (other) {
        box(r->x0, r->y0, r->x1, r->y1, BLACK);
        box(CARD_LEFT + 1, CARD_TOP, CARD_RIGHT - 1, CARD_TOP, FRAME_COLOUR);
        box(CARD_LEFT + 1, CARD_BOTTOM, CARD_RIGHT - 1, CARD_BOTTOM, FRAME_COLOUR);
        box(CARD_LEFT, CARD_TOP + 1, CARD_LEFT, CARD_BOTTOM - 1, FRAME_COLOUR);
        box(CARD_RIGHT, CARD_TOP + 1, CARD_RIGHT, CARD_BOTTOM - 1, FRAME_COLOUR);
        box(CARD_LEFT + 1, CARD_TOP + 1, CARD_RIGHT - 1, CARD_BOTTOM - 1, PAPER);
        for (int field = F_TITLE; field < FIELDS; field++)
            s->as[field] = 0;
    }
    on_card(F_TITLE, own ? s->card : s->title, y + 4, &small, TITLE);
    on_card(F_VALUE, own ? s->large : s->value, y + 14, &large, own ? s->card_colour : ink_of(s->title, s->value));
    if (below)
        on_card(F_BELOW, s->below, y + 30, &small, s->card_colour);
    return other;
}

/* ---- what stock draws by itself ---- */

/* usual-head puts branches here. Without it they do nothing. */
__attribute__((naked, weak)) void usual_screen_passes(void) { __asm__("nop\n bx lr"); }
__attribute__((naked, weak)) void usual_screen_window(const struct small_window *w) { __asm__("nop\n bx lr"); }

static void capitals(char *t)
{
    for (; *t; t++)
        if (*t >= 'a' && *t <= 'z')
            *t = (char)(*t - 32);
}

/* The menu's names, for what stock calls otherwise. Whoever has set something in the one place finds it in the other. */
static void read_window(struct small_window *w, const char *title, const char *value)
{
    static const struct { char was[8], is[11]; } names[] = {
        {"SWR THR", "SWR LIMIT"}, {"INPUT", "MIC INPUT"}, {"M/L/R", "KEY TYPE"}, {"Ratio", "DAH RATIO"},
        {"VOX DLY", "VOX DELAY"}, {"AVE", "AVERAGE"}, {"NB SW", "NB"},
        {"MAN", "STRAIGHT"}, {"L", "PADDLE L"}, {"R", "PADDLE R"}, {"MODE-A", "MODE A"}, {"MODE-B", "MODE B"}};
    enum { TITLES = 7, NAMES = sizeof names / sizeof *names, LOWEST_TONE = 300, HIGHEST_TONE = 1100 };
    if (same(title, "MODE") && value[0] == 'M')               /* else it is that of the radio: LSB, CW */
        title = "IAMBIC";
    for (int i = 0; i < NAMES; i++) {
        const char **is = i < TITLES ? &title : &value;
        if (same(*is, names[i].was))
            *is = names[i].is;
    }
    copied(w->title, title, sizeof w->title);
    copied(w->value, value, sizeof w->value);
    capitals(w->title);
    if (w->value[0] >= 'A')                                   /* a word. Units stay as they are */
        capitals(w->value);
    w->part = VIEW->fresh ? VIEW->part : NO_BAR;              /* the value that has just been changed is the one in the window */
    w->middle = VIEW->fresh == 2;
    if (same(w->title, "CW TONE")) {                          /* stock has the number alone, and limits that are not the menu's */
        int tone = 0;
        for (const char *t = value; *t >= '0' && *t <= '9'; t++)
            tone = 10 * tone + *t - '0';
        format(w->value, "%d Hz", tone);
        w->part = (unsigned char)((limited(tone, LOWEST_TONE, HIGHEST_TONE) - LOWEST_TONE) * BAR / (HIGHEST_TONE - LOWEST_TONE));
    }
}

/* The small window is in memory now, and the memory is still what is drawn into. So this only remembers what it says. */
void window_text(int handle, int x, int y, const char *title)
{
    struct state *s = STATE;
    struct small_window w;
    read_window(&w, title, WINDOW_TEXT);
    w.ink = ink_of(w.title, w.value);
    if (!VIEW->shown) {
        usual_screen_window(&w);                              /* it draws into the picture, too */
        show_picture(handle, x, y);
        return;
    }
    copied(s->title, w.title, sizeof s->title);
    copied(s->value, w.value, sizeof s->value);
    s->part = w.part;
    s->middle = w.middle;
    s->popup = NEW;
    read_out(s, WINDOW);
}
__attribute__((naked)) void window_made(void) { __asm__("mov r3, r7\n b window_text"); }

/* The filter icon: stock draws it when a window closes, too, and with "selected" while the knob sets the filter. */
void icon(int handle, int x, int y, int selected)
{
    struct state *s = STATE;
    if (!VIEW->shown) {
        show_picture(handle, x, y);
        return;
    }
    s->popup = CLOSED;
    if (s->readout != LOUDNESS)
        s->readout = NONE;
    if (!selected || EDITING->again)
        return;
    copied(s->title, filter_value(s->value), sizeof s->title);
    read_out(s, FILTER);
    s->edited_at = HZ(VFO_IN_USE);
    s->edited = TICKS;
}
__attribute__((naked)) void icon_made(void) { __asm__("ldr r3, [sp]\n b icon"); }

static unsigned volume_now(void) { return (VOLUME & VOLUME_BITS) + (FLAGS & PHONES) * 0x10000000u; }
void volume_is_known(void)                                    /* vfo-head: it is the other VFO's now, and that is no reason for a card */
{
    if (VIEW->shown)
        STATE->volume = volume_now();
}

/* Stock's knobs keep their value between two limits with this, just before they show it. */
void note_limits(int result, const int *value, int low, int high)
{
    (void)result;
    if (high <= low)
        return;
    VIEW->part = (unsigned char)((*value - low) * BAR / (high - low));
    VIEW->fresh = low == -high ? 2 : 1;
}
__attribute__((naked)) void keep_between(void)
{
    __asm__("push {r0, r2, r3, lr}\n mov r12, r0\n ldr r0, [r0]\n ldr lr, =0x080117a5\n blx lr\n"
            "pop {r1, r2, r3, lr}\n push {r0, lr}\n bl note_limits\n pop {r0, pc}\n .ltorg");
}

static void print_or_card(const char *text, int x, int y, const char *title, const char *value)                /* stock now waits */
{
    struct rectangle r;
    if (!VIEW->shown) {
        print(text, x, y);
        return;
    }
    notice(STATE, title, value);
    draw_card(STATE, &r);
}
void print_tuning(const char *text, int x, int y) { print_or_card(text, x, y, TUNING_CARD); }
void print_no_memory(const char *text, int x, int y) { print_or_card(text, x, y, "MEMORY", "EMPTY"); }         /* six times */
void print_blank(const char *text, int x, int y)              /* in between */
{
    if (!VIEW->shown)
        print(text, x, y);
}
/* The microphone's key outside of the bands of the region, as long as it is down. Stock has "TX ERROR" for it, across the scope, and nothing there
 * says what is wrong. */
void out_of_band(void)                                        /* four times, and stock waits 0.2 s after each */
{
    struct rectangle r;
    if (!VIEW->shown) {
        brief_popup("OFF BAND", "NO TX");
        return;
    }
    notice(STATE, "OUT OF BAND", "NO TX");
    draw_card(STATE, &r);
}

/* FUNC, then A/B: the other VFO gets the frequency and the mode of this one. Stock's screen shows both. */
__attribute__((used)) static void both_the_same(void)
{
    struct state *s = STATE;
    if (!VIEW->shown)
        return;
    copied(s->title, "VFO", sizeof s->title);
    copied(s->value, "A=B", sizeof s->value);
    s->part = NO_BAR;
    s->popup = CLOSED;
    read_out(s, WINDOW);
}
__attribute__((naked)) void copied_vfo(void) { __asm__("bl both_the_same\n movs r0, #0\n pop {r3, r4, r5, pc}"); }

/* The two pages where a memory is chosen have their own loop, and print the number into stock's screen. So they get it. */
static void lend(void)
{
    VIEW->lent = 1;
    if (!VIEW->shown)
        return;
    NEW_FRAME = 1;                                            /* with the last one again, because "NO MEMO" does not wait for another */
    stock_paint();                                            /* which notices that it is lent */
}
__attribute__((naked)) static int stock_memory_to_use(void) { __asm__("push.w {r4, r5, r6, r8, r9, r10, r11, lr}\n ldr pc, =0x0800cc9d\n .ltorg"); }
__attribute__((naked)) static int stock_memory_to_save(void)
{
    __asm__("movs r3, #0\n push.w {r4, r5, r6, r8, r9, r10, r11, lr}\n ldr pc, =0x0800cefb\n .ltorg");
}
int memory_to_use(void)
{
    lend();
    int result = stock_memory_to_use();
    VIEW->lent = 0;
    return result;
}
int memory_to_save(void)
{
    lend();
    int result = stock_memory_to_save();
    VIEW->lent = 0;
    return result;
}

/* ---- all of it ---- */

static int view_now(int which) { return choices() >> which & 1; }
static void choose_view(int which, int n) { NEWER->cw_view = (unsigned char)((choices() & ~(1u << which)) | (unsigned)n << which); }
static const char *view_name(int which, int n, char *room)
{
    static const char names[][2][5] = {{"Off", "On"}, {"Thin", "Big"}};
    return (void)room, names[which][n];
}
const struct setting cw_view = {0, 1, view_now, choose_view, view_name, 0};
const struct setting cw_text = {1, 1, view_now, choose_view, view_name, 0};

static int wanted(void) { return view_now(0) && (MODE & ~1) == 4 && !VIEW->lent; }

int view_instead(void)                                        /* stock is about to draw the words and scales of its own screen */
{
    int now = wanted();
    if (!now && VIEW->shown)
        ASKING = 0;
    VIEW->shown = (unsigned char)now;
    STATE->drawn = 0;
    return now;
}
__attribute__((naked)) void labels_or_view(void)
{
    __asm__("bl view_instead\n cbnz r0, 1f\n mvn r0, #0xff000000\n ldr pc, =0x0800bd6b\n 1: ldr pc, =0x0800bedf\n .ltorg");
}

static void clear_memory(void)
{
    for (volatile unsigned *p = (volatile unsigned *)STATE; p < (volatile unsigned *)(STATE + 1); p++)
        *p = 0;
    for (volatile unsigned *p = (volatile unsigned *)RING; p < (volatile unsigned *)RING + ROW_BYTES * RING_ROWS / 4 + 1; p++)
        *p = 0;
}

static void draw_all_again(struct state *s)
{
    box(0, 0, 159, 127, BLACK);
    for (int i = 0; i < FIELDS; i++)
        s->as[i] = 0;
    for (int i = 0; i < SEGMENTS; i++)
        s->segment[i] = 0;
}

int paint_view(void)                                          /* every pass of the main loop. 0 = it is stock's turn */
{
    volatile struct view *v = VIEW;
    struct state *s = STATE;
    struct places places;
    struct rectangle card;
    int now = wanted(), new_frame = NEW_FRAME, first, water;
    if (now != v->shown) {
        if (now) {
            clear_memory();
            v->shown = 1;
        } else {
            clear_screen();
            main_screen();                                    /* and view_instead() sees that it is not wanted */
        }
    }
    if (!now) {
        v->fresh = 0;
        usual_screen_passes();
        return 0;
    }

    first = !s->begun;
    if (new_frame) {
        NEW_FRAME = 0;
        UNTIL_LOST = 8000;
        LOST = 0;
        take_levels(LEVELS, NEW_LEVELS);
        new_row(s);
        voltage_colour();
        measure(s);
        find_station(s);
        if (FLAGS & DECODING)
            take_text(s);
    } else if (!UNTIL_LOST) {
        LOST = 1;
        REPLY &= ~TRANSMITS;
    }
    ASKING = 1;                                               /* CW Auto Tune stops asking when it is done */
    what_to_draw();
    if (REDRAW & FILTER_ICON)
        s->popup = CLOSED;
    if (s->popup == NEW) {
        s->popup = !is_lent() && POPUP_TIME > WARNING - WARNED && POPUP_TIME <= WARNING ? WARNS : OPEN;
        if (s->popup == WARNS)
            s->readout = NONE;
    }
    if (!SELECTED || ON_AIR || s->popup || s->edited_at != HZ(VFO_IN_USE))
        s->edited_at = 0;
    check_license();
    notch_mode();
    REDRAW = 0;                                               /* there is nothing of stock's to be drawn */
    if (KEYED)
        led_on(LED_PORT, LED_PIN);
    else
        led_off(LED_PORT, LED_PIN);

    if (first || s->volume != volume_now()) {
        s->volume = volume_now();
        if (!first)
            read_out(s, LOUDNESS);
    }
    if (FLAGS & TUNING)
        notice(s, TUNING_CARD);                               /* as long as it lasts */
    else if (LOST)
        notice(s, "MAIN UNIT", "COMM LOST");
    choose_tiles(s, first);
    s->begun = 1;
    v->fresh = 0;

    int layout = layout_now();
    water = new_frame;
    if (s->drawn != layout) {
        draw_all_again(s);
        s->drawn = (unsigned char)layout;
        water = 1;
    }
    all_tiles(s);
    status_line(s);
    voltage(s, new_frame);
    frequency();
    tuning_line(s);
    corner(s);
    find_places(&places);
    if (new_frame || s->ends_at != HZ(VFO_IN_USE)) {
        s->ends_at = HZ(VFO_IN_USE);
        find_ends(s);
    }
    water |= passband_bar(s, &places);
    water |= draw_card(s, &card);
    if (water)
        waterfall(s, &places, &card);
    if (layout == SHORT) {
        text_line(s, 0);
        text_line(s, 1);
    } else if (layout == MEDIUM) {
        thin_line(s);
    } else {
        span_line();
    }
    meter(s);
    set_background(BLACK);
    return 1;
}
__attribute__((naked)) void paint_screen_or_view(void)
{
    __asm__("push {r4, lr}\n bl paint_view\n pop.w {r4, lr}\n cbz r0, 1f\n bx lr\n"
            "1: push.w {r4, r5, r6, r8, r9, r10, r11, lr}\n ldr pc, =0x0800c175\n .ltorg");
}
#pragma clang attribute pop
