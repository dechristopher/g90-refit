/* Colours of the scope, the waterfall and the decoder's text, head unit V1.81: palettes, contrast, and what Daylight needs. Three lines of the
 * system menu. */
#include "../colours.h"
#include "../daylight.h"
#include "../define.h"
#include "../menu.h"
#include "../saved.h"

#define CHOICE (CHOICES[3])
#define STOCK_WATERFALL ((const unsigned *)0x0801f1d4)        /* ten colours for each level ... */
#define STOCK_LAST 383                                        /* ... and this one for all above */
#define LEVELS 36
#define set_colour ((void (*)(unsigned))0x080153e1)           /* the top byte is transparency */
#define set_alpha ((int (*)(int))0x08015489)                  /* for all that is drawn from now on: 0 = it covers, 0x80 = half */
#define set_font ((void (*)(const void *))0x080153c5)
#define TEXT_FONT ((const void *)0x08022e34)                  /* the decoder's */
#define print ((void (*)(const char *, int, int))0x08016d95)
#define fill ((void (*)(int, int, int, int))0x080161ed)       /* x0, y0, x1, y1 */

/* 0xRRGGBB here, because everybody writes them so. The waterfall goes evenly from the first to the last of its colours. Noise is at 8 of
 * 36, so it lies between the second and the third. */
enum { STOPS = 6 };
static const struct palette {                                  /* a new one goes last, because their numbers are saved */
    const char *name;
    unsigned trace, waterfall[STOPS];
} palettes[] = {
    {"Classic", 0x00ff00, {0}},                               /* stock's table: blue, cyan, yellow, red */
    {"Contrast", 0x00e0ff, {0x000000, 0x000050, 0x0050ff, 0x00e8e0, 0xffff30, 0xffffff}},
    {"Ocean", 0xa0f0ff, {0x000008, 0x001838, 0x005090, 0x10a0d0, 0x80e8f0, 0xffffff}},
    {"Fire", 0xff7818, {0x000004, 0x220540, 0x85206a, 0xdd513a, 0xfca50a, 0xfcffa4}},
    {"Viridis", 0x30d088, {0x0c0014, 0x281450, 0x2a608e, 0x20a884, 0x88d850, 0xfde725}},
    {"Phosphor", 0x30ff50, {0x000000, 0x001c06, 0x007020, 0x18c038, 0x60ff70, 0xe8ffe8}},
    {"Amber", 0xe08800, {0x000000, 0x281400, 0x704000, 0xc87800, 0xffb820, 0xfff4d0}},
    {"Night", 0xff2818, {0x000000, 0x1c0000, 0x780000, 0xc01000, 0xff3818, 0xffb8a0}},
    {"Gray", 0xe0e0e0, {0x000000, 0x202020, 0x505050, 0x909090, 0xd0d0d0, 0xffffff}},
    {"Pink", 0xff60c0, {0x040003, 0x2a0420, 0x801058, 0xe82890, 0xff80c8, 0xfff0fa}},
};
static const struct { const char *name; unsigned colour; } texts[] = {
    {"Auto", 0}, {"Green", 0x00ff00}, {"White", 0xffffff}, {"Yellow", 0xffff00}, {"Amber", 0xffb000}, {"Cyan", 0x00e0ff}, {"Pink", 0xff60c0},
    {"Red", 0xff3020}};
enum { PALETTES = sizeof palettes / sizeof *palettes, TEXTS = sizeof texts / sizeof *texts };

/* In Daylight the lightness of all colours is turned round (daylight-head), so what gets brighter with the level gets darker there. That is
 * right for all palettes but stock's, which goes from blue to red and gave a dark teal for the empty band. This one goes from white over light
 * blue, blue and purple to dark red. */
static const unsigned classic_by_day[STOPS] = {0x000000, 0x20386a, 0x627dff, 0xbd38cd, 0xe61462, 0xf6b6bd};
static int by_daylight(void) { return ON_THE_WAY & TURNED; }

static int palette(void) { return (CHOICE & 15) < PALETTES ? CHOICE & 15 : 0; }
static int text(void) { return CHOICE >> 4 < TEXTS ? CHOICE >> 4 : 0; }
static unsigned swapped(unsigned rgb) { return rgb >> 16 | (rgb & 0xff00) | (rgb & 0xff) << 16; }

/* "Contrast". The main unit takes the mean of all levels as the noise and puts that at 8 of 36, on every band, so 1 % of the noise is above 12.
 * What is below is pushed down, and what is just above it up. In 1/5 of a level: up to there, it becomes that. */
enum { STOCKS, MEDIUM, HIGH, CONTRASTS };
static const struct curve { unsigned char from[7], to[7]; } curves[] = {
    {{0, 40, 50, 63, 100, 170, 180}, {0, 18, 28, 65, 118, 180, 180}}, {{0, 40, 52, 63, 90, 160, 180}, {0, 4, 12, 70, 125, 180, 180}}};
static int contrast_now(int which)                            /* Daylight has its own, and begins with High. The other begins with Stock */
{
    int day = by_daylight(), n = day ? NEWER->contrast_by_day : NEWER->contrast;
    n = n < CONTRASTS ? n : 0;
    return (void)which, day ? HIGH - n : n;
}
static void choose_contrast(int which, int n)
{
    (void)which;
    if (by_daylight())
        NEWER->contrast_by_day = (unsigned)(HIGH - n) & 3;
    else
        NEWER->contrast = (unsigned)n & 3;
}
static const char *contrast_name(int which, int n, char *room)
{
    static const char names[][7] = {"Stock", "Medium", "High"};
    return (void)which, (void)room, names[n];
}
static int with_contrast(int tenths)
{
    int which = contrast_now(0), i = 1;
    const struct curve *c = &curves[which - 1];
    if (which == STOCKS)
        return tenths;
    if (tenths >= LEVELS * 10)
        return LEVELS * 10;
    while (tenths >= 2 * c->from[i])
        i++;
    return 2 * c->to[i - 1] + (tenths - 2 * c->from[i - 1]) * (c->to[i] - c->to[i - 1]) / (c->from[i] - c->from[i - 1]);
}

unsigned waterfall_colour(int tenths)
{
    const struct palette *p = &palettes[palette()];
    const unsigned *stops = p == palettes ? classic_by_day : p->waterfall;
    tenths = with_contrast(tenths);
    if (p == palettes && !by_daylight())
        return STOCK_WATERFALL[tenths > STOCK_LAST ? STOCK_LAST : tenths];
    enum { MOST = LEVELS * 10 };
    int at = (tenths > MOST ? MOST : tenths) * (STOPS - 1), stop = at / MOST, part = at % MOST;
    unsigned c = 0, from = stops[stop], to = part ? stops[stop + 1] : from;
    for (int shift = 0; shift < 24; shift += 8) {
        int a = from >> shift & 255, b = to >> shift & 255;
        c |= (unsigned)(a + (b - a) * part / MOST) << (16 - shift);
    }
    return c;
}

static unsigned half(unsigned c) { return (c >> 1 & 0x7f7f7f) + (c & 0x010101); }
static unsigned trace(void) { return swapped(palettes[palette()].trace); }
unsigned trace_colour(void) { return by_daylight() ? half(trace()) + 0x7f7f7f : trace(); }     /* halfway to white is twice as dark there */
unsigned decoder_colour(void) { return text() ? swapped(texts[text()].colour) : trace_colour(); }

/* These replace calls of set_colour(), always with green. For each column of the scope the trace comes first, and then what is below. Stock draws
 * both half transparent, but in Daylight the trace covers what is behind it: it has to be dark on light. */
void set_trace(void)
{
    if (by_daylight())
        set_alpha(0);
    set_colour(trace_colour());
}
void set_text(void) { set_colour(decoder_colour()); }
void set_shade(void)                                          /* below the trace: half as bright, and transparent */
{
    if (by_daylight())
        set_alpha(0x80);
    set_colour(0x40000000 | half(trace()));
}
void set_grid(unsigned stocks) { set_colour(by_daylight() ? 0x181818 : stocks); }

/* Replaces "ldr.w r7,[r6,r3,lsl #2]" in the loop that makes a row of the waterfall. r3 is the level in tenths. */
__attribute__((naked)) void row_colour(void)
{
    __asm__("push {r0-r3, r12, lr}\n mov r0, r3\n bl waterfall_colour\n mov r7, r0\n pop {r0-r3, r12, pc}");
}

/* ---- the menu ---- */

enum { LEFT = 16, WIDTH = 128 };                              /* of the sample */

static int palette_now(int which) { return (void)which, palette(); }
static int text_now(int which) { return (void)which, text(); }
static void choose_palette(int which, int n) { CHOICE = (unsigned char)((void)which, text() << 4 | n); }
static void choose_text(int which, int n) { CHOICE = (unsigned char)((void)which, n << 4 | palette()); }
static const char *palette_name(int which, int n, char *room) { return (void)which, (void)room, palettes[n].name; }
static const char *text_name(int which, int n, char *room) { return (void)which, (void)room, texts[n].name; }

static void show_palette(int y)
{
    set_trace();
    fill(LEFT, y, LEFT + WIDTH - 1, y + 1);
    for (int level = 0; level <= LEVELS; level++) {
        set_colour(waterfall_colour(10 * level));
        fill(LEFT + level * WIDTH / (LEVELS + 1), y + 4, LEFT + (level + 1) * WIDTH / (LEVELS + 1) - 1, y + 11);
    }
}
static void show_text(int y)
{
    set_font(TEXT_FONT);
    set_text();
    print("CQ CQ DE", LEFT, y + 3);
}

const struct setting scope_colours = {0, PALETTES - 1, palette_now, choose_palette, palette_name, show_palette};
const struct setting contrast = {0, CONTRASTS - 1, contrast_now, choose_contrast, contrast_name, show_palette};
const struct setting text_colour = {0, TEXTS - 1, text_now, choose_text, text_name, show_text};
