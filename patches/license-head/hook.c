/* "License" in the system menu, head unit V1.81: the frequency turns amber where this license may not transmit in this mode, and red while
 * it does so all the same. Nothing is blocked. Off, which is what a radio has that never saved it, leaves the digits white.
 *
 * The segments are those of the FCC for ITU region 2, 47 CFR 97.301, 97.303, 97.305 and 97.307, with the 60 m band as it is since 13
 * February 2026. The whole signal has to fit in, not only the frequency on the dial: USB at 14.349 MHz is amber.
 *
 * What counts is where the radio transmits: with XIT, and with split the frequency of the other VFO, so then that one changes colour. Where
 * the radio refuses to transmit by itself, outside the bands, the digits stay white.
 *
 * On the scope and the waterfall dashed lines show where the segments end, for the mode that is set. The signal has to stay between them. */
#include "../colours.h"
#include "../menu.h"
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
#define XIT xit_of(*(const unsigned *)(SETTINGS + RIT_WORD))

#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */
#define set_background ((void (*)(unsigned))0x080153dd)
#define vline ((void (*)(int, int, int))0x080164a5)
#define HISTORY ((unsigned short (*)[160])0x20005a5c)         /* the waterfall: stock's 15 rows, a ring */
#define NEWEST (*(const unsigned char *)0x200001f8)           /* the one that has just been made */
int column(int away);                                         /* zoom-head: where that is on the scope, so many Hz from the dial */

enum { OFF, TECHNICIAN, GENERAL, ADVANCED, EXTRA };
enum { T = 1, G = 2, A = 4, E = 8, HIGHER = G | A | E };

static int license_now(int which) { return (void)which, MORE->license > EXTRA ? OFF : MORE->license; }
static void choose_license(int which, int n) { (void)which, MORE->license = (unsigned char)(n & 7); }
static const char *license_name(int which, int n, char *room)
{
    static const char names[][11] = {"Off", "Technician", "General", "Advanced", "Extra"};
    return (void)which, (void)room, names[n];
}
const struct setting license = {0, EXTRA, license_now, choose_license, license_name, 0};

/* ---- the segments, kHz ---- */

struct segment { unsigned short who, from, to; };

static const struct segment bands[] = {                       /* 97.301 (b) to (e): which license may use them at all */
    {HIGHER, 1800, 2000},
    {E, 3500, 4000}, {T | G | A, 3525, 3600}, {A, 3700, 4000}, {G, 3800, 4000},
    {E, 7000, 7300}, {A, 7025, 7300}, {T | G, 7025, 7125}, {G, 7175, 7300},
    {HIGHER, 10100, 10150},
    {E, 14000, 14350}, {G | A, 14025, 14150}, {A, 14175, 14350}, {G, 14225, 14350},
    {HIGHER, 18068, 18168},
    {E, 21000, 21450}, {T | G | A, 21025, 21200}, {A, 21225, 21450}, {G, 21275, 21450},
    {HIGHER, 24890, 24990},
    {HIGHER, 28000, 29700}, {T, 28000, 28500}};

enum { DATA = 1, SSB = 2, AM_FM = 4, CW = 8, PHONE = SSB | AM_FM };
static const struct segment emissions[] = {                   /* 97.305 (c): what is sent there. CW may be sent everywhere: (a) */
    {DATA | PHONE, 1800, 2000}, {DATA, 3500, 3600}, {PHONE, 3600, 4000}, {DATA, 7000, 7125}, {PHONE, 7125, 7300}, {DATA, 10100, 10150},
    {DATA, 14000, 14150}, {PHONE, 14150, 14350}, {DATA, 18068, 18110}, {PHONE, 18110, 18168}, {DATA, 21000, 21200}, {PHONE, 21200, 21450},
    {DATA, 24890, 24930}, {PHONE, 24930, 24990}, {DATA, 28000, 28300}, {PHONE, 28300, 29700}};

static const struct signal { unsigned char kind; short below, above; } signals[] = {         /* by mode; Hz from the carrier */
    {SSB, 2800, 0}, {DATA, 2800, 0}, {SSB, 0, 2800}, {DATA, 0, 2800}, {CW, 75, 75}, {CW, 75, 75}, {AM_FM, 5500, 5500}, {AM_FM, 3000, 3000}};

static int inside(const struct segment *s, unsigned count, unsigned who, int from, int to)
{
    for (; count--; s++)
        if (s->who & who && from >= s->from * 1000 && to <= s->to * 1000)
            return 1;
    return 0;
}

static const unsigned short channels[] = {5332, 5348, 5373, 5405};            /* 60 m: the middle of the signal */
enum { NEAR = 50 };

static int on_60_m(int hz, const struct signal *s)            /* 97.303 (h), without the limits for the power */
{
    if (s->kind == AM_FM)                                     /* wider than 2.8 kHz */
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

static int covered(int class, unsigned kind, int from, int to)                /* 60 m is not in the tables */
{
    if (class == TECHNICIAN && (from < 28000000 ? kind != CW : kind == AM_FM))                 /* 97.307 (f) (9) and (10) */
        return 0;
    return inside(bands, COUNT(bands), 1u << (class - 1), from, to) && (kind == CW || inside(emissions, COUNT(emissions), kind, from, to));
}

int licensed(int class, int mode, int hz)
{
    const struct signal *s = &signals[mode & 7];
    if (hz > 5250000 && hz < 5450000)
        return class > TECHNICIAN && on_60_m(hz, s);
    return covered(class, s->kind, hz - s->below, hz + s->above);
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
    const struct vfo *v = VFO(VFO_IN_USE ^ (SPLIT ? 1 : 0));  /* the one that transmits */
    const struct signal *s = &signals[v->mode & 7];
    int dial = TRANSMITTING ? v->hz : VFO(VFO_IN_USE)->hz;
    if (!class)
        return;
    for (unsigned i = 0; i < 2 * (COUNT(bands) + COUNT(emissions)); i++) {
        const struct segment *e = i / 2 < COUNT(bands) ? &bands[i / 2] : &emissions[i / 2 - COUNT(bands)];
        int hz = (i & 1 ? e->to : e->from) * 1000;
        if (covered(class, s->kind, hz - 1, hz - 1) != covered(class, s->kind, hz + 1, hz + 1))
            mark(hz - dial, line, row);
    }
    if (class == TECHNICIAN || s->kind == AM_FM)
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

#define COLOURS (*(volatile unsigned char *)0x20008877)       /* bits 0-1 the large frequency, 2-3 the small one, 4-5 noise-head's */
static const unsigned colours[] = {0xffffff, 0x00bfff, 0x4040ff};             /* as the voltage has them */

void check_license(void)                                      /* with every pass of the painter, before it draws the digits: zoom-head */
{
    unsigned now = 0;
    if (license_now(0)) {
        const struct vfo *v = VFO(VFO_IN_USE ^ (SPLIT ? 1 : 0));
        if (may_transmit(v->hz) && !licensed(license_now(0), v->mode, v->hz + XIT))
            now = (TRANSMITTING ? 2u : 1u) << (SPLIT && !SWAPPED ? 2 : 0);
    }
    if (now != (COLOURS & 15)) {
        COLOURS = (unsigned char)((COLOURS & ~15) | now);
        REDRAW |= BOTH_VFOS;
    }
}

static unsigned colour_of(int y) { return colours[COLOURS >> (y > 20 ? 2 : 0) & 3]; }
void ink(int y, int digit, unsigned hz)                       /* the zero in front of 7 MHz is there, but does not count */
{
    set_colour(digit == 6 && hz < 10000000 ? GREY : colour_of(y));
}
void paper(int y) { set_background(colour_of(y)); }

/* In the routine for both frequencies, where the row is in r6, which digit it is in r11, from the last one on, and the frequency in r9: white for the
 * digits, for the dots, and for the box of the digit that is tuned. */
__attribute__((naked)) void digit_ink(void) { __asm__("mov r0, r6\n mov r1, r11\n mov r2, r9\n b ink"); }
__attribute__((naked)) void digit_paper(void) { __asm__("mov r0, r6\n b paper"); }
