/* "Country" and "License" in the system menu, head unit V1.81: the frequency turns amber where this license may not transmit in this mode, and
 * red while it does so all the same. Nothing is blocked. Off, which is what a radio has that never saved it, leaves the digits white.
 *
 * The segments of each country are in countries.h, with their sources. In the USA there are more rules, 47 CFR 97.303 and 97.307, with the 60 m
 * band as it is since 13 February 2026. The whole signal has to fit in, not only the frequency on the dial: USB at 14.349 MHz is amber.
 *
 * What counts is where the radio transmits: with XIT, and with split the frequency of the other VFO, so then that one changes colour. Where
 * the radio refuses to transmit by itself, outside the bands, the digits stay white.
 *
 * Two things that need no license: the VFO that is not in use is gray, and its label, too, except with split, when it is the one that sends. And the
 * digit that the dial tunes has no box around it while the dial sets something else.
 *
 * On the scope and the waterfall dashed lines show where the segments end, for the mode that is set. The signal has to stay between them. */
#include "../direct.h"
#include "../draw.h"
#include "../colours.h"
#include "../fm.h"
#include "../menu.h"
#include "../saved.h"
#include "../zoom.h"

#define SETTINGS 0x200057ec
#define SPLIT (*(const unsigned *)(SETTINGS + 0x24) & 2)
#define VFO_IN_USE (*(const unsigned char *)(SETTINGS + 0x36) & 1)
#define VFO(n) ((const struct vfo *)(SETTINGS + 4 + 16 * (n)))
struct vfo { int hz; unsigned char gap, mode; };
#define TRANSMITTING (*(const unsigned char *)0x200071c7)
#define SWAPPED (*(const unsigned char *)0x200071d0 && TRANSMITTING)          /* stock then shows the other VFO above */
#define REDRAW (*(volatile unsigned *)0x200071a4)
#define BOTH_VFOS 3u
int may_transmit(int hz);                                     /* xit-head: the radio does, XIT included */
#define OFFSET (xit_of(*(const unsigned *)(SETTINGS + RIT_WORD)) + shift_now())

void vline(int, int, int) AT(0x080164a5);
#define HISTORY ((unsigned short (*)[160])0x20005a5c)         /* the waterfall: stock's 15 rows, a ring */
#define NEWEST (*(const unsigned char *)0x200001f8)           /* the one that has just been made */
int column(int away);                                         /* zoom-head: where that is on the scope, so many Hz from the dial */

/* ---- the settings ---- */

#include "countries.h"
enum { OFF, SET = 0x80 };                                     /* SET: this byte is ours, and not what an older firmware has had there */
#define REGION (*(const volatile unsigned *)0x20007fdc)       /* stock's: where the radio was sold */

static int chosen(unsigned saved) { return saved & SET && (saved & 127) < COUNTRIES ? (int)(saved & 127) : -1; }
int is_set_up(void) { return chosen(SAVED->country) >= 0 || MORE->license; }  /* up to V1.152 there was only the USA */
static int country_now(int which)
{
    static const unsigned char by_region[] = {REGION_3, JAPAN, REGION_3, REGION_1, USA, USA};    /* CHN, JP, ASIA, EU, NA, OTHER */
    int n = chosen(SAVED->country);
    (void)which;
    return n >= 0 ? n : MORE->license || REGION >= sizeof by_region ? USA : by_region[REGION];
}
static void choose_country(int which, int n) { (void)which, SAVED->country = (unsigned char)(SET | n); }
static const char *country_name(int which, int n, char *room) { return (void)which, (void)room, countries[n].name; }
const struct setting country = {0, COUNTRIES - 1, country_now, choose_country, country_name, 0};
void country_is_set(void) { choose_country(0, country_now(0)); }              /* whatever it is: do not ask again */

int licenses(void)                                            /* how many this country has. menu-head: it is not always the same */
{
    int n = 1;
    for (const char *s = countries[country_now(0)].licenses; s[0] || s[1]; s++)
        n += !*s;
    return n;
}
static int license_now(int which)                             /* one of another country does not count, but it is still there on the way back */
{
    int of = chosen(SAVED->licensed_in);
    (void)which;
    return (of < 0 ? USA : of) != country_now(0) || MORE->license > licenses() ? OFF : MORE->license;
}
static void choose_license(int which, int n)
{
    country_is_set();
    SAVED->licensed_in = SAVED->country;
    (void)which, MORE->license = (unsigned char)(n & 7);
}
static const char *license_name(int which, int n, char *room)
{
    const char *s = countries[country_now(0)].licenses;
    (void)which, (void)room;
    if (!n)
        return "Off";
    while (--n)
        while (*s++)
            ;
    return s;
}
const struct setting license = {0, 7, license_now, choose_license, license_name, 0};           /* 7: see licenses() */

/* ---- what may be sent ---- */

static const struct signal { unsigned char kind; short below, above; } signals[] = {         /* by mode; Hz from the carrier */
    {SSB, 2800, 0}, {DATA, 2800, 0}, {SSB, 0, 2800}, {DATA, 0, 2800}, {CW, 75, 75}, {CW, 75, 75}, {FM, 5500, 5500}, {AM, 3000, 3000}};

static int inside(const struct segment *s, unsigned count, unsigned who, int from, int to)
{
    for (; count--; s++)
        if (s->who & who && from >= s->from * 500 && to <= s->to * 500)
            return 1;
    return 0;
}

static const unsigned short channels[] = {5332, 5348, 5373, 5405};            /* 60 m: the middle of the signal */
enum { NEAR = 50 };

static int on_60_m(int hz, const struct signal *s)            /* 97.303 (h), without the limits for the power. In Canada it is the same */
{
    if (s->kind & (AM | FM))                                  /* wider than 2.8 kHz */
        return 0;
    if (hz - s->below >= 5351500 && hz + s->above <= 5366500)
        return 1;
    if (s->kind != CW)
        hz += s->above ? 1500 : -1000000;                    /* upper sideband only */
    for (unsigned i = 0; i < sizeof channels / sizeof *channels; i++)
        if (hz >= channels[i] * 1000 - NEAR && hz <= channels[i] * 1000 + NEAR)
            return 1;
    return 0;
}

#define COUNT(table) (sizeof table / sizeof *table)
enum { M60_FROM = 5250000, M60_TO = 5450000 };

static int covered(const struct country *c, int class, unsigned kind, int from, int to)        /* 60 m only where it is in the tables */
{
    if (!inside(c->bands, c->bands_count, 1u << (class - 1), from, to))
        return 0;
    if (c == &countries[USA] && class == TECHNICIAN && (from < 28000000 ? kind != CW : kind & (AM | FM)))      /* 97.307 (f) (9) and (10) */
        return 0;
    if (kind == CW)
        return !(c == &countries[JAPAN] && class == FOURTH);
    if (from > M60_FROM && to < M60_TO)                       /* no plan is worth it there. Ofcom has 6 kHz, the others less */
        return kind != FM && (kind != AM || c == &countries[UK]);
    return inside(c->plan, c->plan_count, kind, from, to);
}

int licensed(int class, int mode, int hz)
{
    const struct country *c = &countries[country_now(0)];
    const struct signal *s = &signals[mode & 7];
    if (c->on_channels && hz > M60_FROM && hz < M60_TO)
        return class >= c->on_channels && on_60_m(hz, s);
    int more = s->kind == FM && fm_code() & WIDE_FM ? 2500 : 0;
    return covered(c, class, s->kind, hz - s->below - more, hz + s->above + more);
}

/* ---- where they end ---- */

enum { DASH = 3, GAP = 2 };                                   /* rows. The waterfall has 15, so the dashes go round without a seam */
#define BOUNDARY 0x4040ff
#define GREY 0x606060

typedef void draw(int x, int row);                            /* the column on the scope, and the row that boundaries() is called with */

static void in_a_row(int x, int row) { HISTORY[row][x] = lcd_colour(BOUNDARY); }
static void from_top_to_bottom(int x, int row)
{
    for (int y = row; y < 36; y += DASH + GAP)
        vline(x, y, y + DASH - 1);
}

static void mark(int away, draw *line, int row)
{
    int x = away < -30000 || away > 30000 ? -1 : column(away);
    if (x >= 0 && x <= 159)
        line(x, row);
}

void boundaries(draw *line, int row)                          /* cwview-head has its own waterfall */
{
    int class = license_now(0);
    const struct country *c = &countries[country_now(0)];
    const struct vfo *v = VFO(VFO_IN_USE ^ (SPLIT ? 1 : 0));  /* the one that transmits */
    const struct signal *s = &signals[v->mode & 7];
    int dial = TRANSMITTING ? v->hz + shift_now() : VFO(VFO_IN_USE)->hz;          /* what the middle of the scope is for */
    if (!class)
        return;
    for (unsigned i = 0; i < 2u * (c->bands_count + c->plan_count); i++) {
        const struct segment *e = i / 2 < c->bands_count ? &c->bands[i / 2] : &c->plan[i / 2 - c->bands_count];
        int hz = (i & 1 ? e->to : e->from) * 500;
        if (covered(c, class, s->kind, hz - 1, hz - 1) != covered(c, class, s->kind, hz + 1, hz + 1))
            mark(hz - dial, line, row);
    }
    if (!c->on_channels || class < c->on_channels || s->kind & (AM | FM))
        return;
    mark(5351500 - dial, line, row);
    mark(5366500 - dial, line, row);
    for (unsigned i = 0; i < COUNT(channels) && (s->above || s->kind == CW); i++) {
        int half = s->kind == CW ? NEAR + s->above : 1400;
        mark(channels[i] * 1000 - half - dial, line, row);
        mark(channels[i] * 1000 + half - dial, line, row);
    }
}

void on_the_scope(void)                                       /* zoom-head: the grid and the passband are drawn, the other lines not yet */
{
    set_colour(BOUNDARY);
    boundaries(from_top_to_bottom, 0);
}

void on_the_waterfall(int row)                                /* decoder-head has made this row */
{
    if (row % (DASH + GAP) < DASH)
        boundaries(in_a_row, row);
}

void newest_row(void) { on_the_waterfall(NEWEST); }

/* Without the decoder it is stock that makes the row. Replaces "movs r6,#0; ldr r7,=0x88888889", before it shows them all. */
__attribute__((naked)) void stock_row(void)
{
    __asm__("push {r3, lr}\n bl newest_row\n movs r6, #0\n ldr r7, =0x88888889\n pop {r3, pc}\n .ltorg");
}

/* ---- the digits ---- */

#define COLOURS (*(volatile unsigned char *)0x20008877)       /* bits 0-1 the large frequency, 2-3 the small one, 4-5 noise-head's, and: */
enum { SPARE = 0x40, NOT_TUNING = 0x80, OURS = 0xcf };        /* the small one is not in use; the dial sets something else */
static const unsigned colours[] = {0xffffff, 0x00bfff, 0x4040ff};             /* as the voltage has them */
enum { SPARE_COLOUR = 0x6c6c6c, SPARE_ZERO = 0x383838, LOWER = 20 };          /* the small one is below that row */
#define DIAL_FUNCTION (*(const unsigned char *)0x200071b0)    /* 0 = it tunes */
#define VFO_LABELS 0x2000u

void check_license(void)                                      /* with every pass of the painter, before it draws the digits: zoom-head */
{
    unsigned now = 0;
    if (license_now(0)) {
        const struct vfo *v = VFO(VFO_IN_USE ^ (SPLIT ? 1 : 0));
        if (may_transmit(v->hz) && !licensed(license_now(0), v->mode, v->hz + OFFSET))
            now = (TRANSMITTING ? 2u : 1u) << (SPLIT && !SWAPPED ? 2 : 0);
    }
    now |= (SPLIT ? 0 : SPARE) | (DIAL_FUNCTION ? NOT_TUNING : 0);
    unsigned other = now ^ (COLOURS & OURS);
    if (other) {
        COLOURS = (unsigned char)((COLOURS & ~OURS) | now);
        REDRAW |= BOTH_VFOS | (other & SPARE ? VFO_LABELS : 0);
    }
}

static int is_spare(int y) { return y > LOWER && COLOURS & SPARE; }
static unsigned colour_of(int y) { return is_spare(y) ? SPARE_COLOUR : colours[COLOURS >> (y > LOWER ? 2 : 0) & 3]; }
void ink(int y, int digit, unsigned hz)                       /* the zero in front of 7 MHz is there, but does not count */
{
    set_colour(digit == 6 && hz < 10000000 ? is_spare(y) ? SPARE_ZERO : GREY : colour_of(y));
}
void other_label(const char *text, int x, int y)              /* V-A or V-B in front of the small one. The large one's is there already */
{
    set_colour(colour_of(y));
    print(text, x, y);
    set_colour(colours[0]);
}
void paper(int y) { set_background(colour_of(y)); }

/* In the routine for both frequencies, where the row is in r6, which digit it is in r11, from the last one on, and the frequency in r9: white for the
 * digits, for the dots, and for the box of the digit that is tuned. */
__attribute__((naked)) void digit_ink(void) { __asm__("mov r0, r6\n mov r1, r11\n mov r2, r9\n b ink"); }
__attribute__((naked)) void digit_paper(void) { __asm__("mov r0, r6\n b paper"); }

/* 0x0800c402, stock is about to draw the large one, and r1 is the digit that has a box: ldrb.w r1,[r5,#0x34]. -1 is none. It has r0, r2 and r3 already. */
__attribute__((naked)) void tuned_digit(void)
{
    __asm__("ldr r1, =0x200071b0\n ldrb r1, [r1]\n cbz r1, 1f\n mov.w r1, #-1\n bx lr\n 1: ldrb.w r1, [r5, #0x34]\n bx lr\n .ltorg");
}
