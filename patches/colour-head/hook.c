/* Colour palettes for the scope and the waterfall, and the colour of the decoder's text, head unit V1.81. Two lines of the system menu. */
#include "../colours.h"
#include "../define.h"
#include "../menu.h"

#define CHOICE (CHOICES[3])
#define STOCK_WATERFALL ((const unsigned *)0x0801f1d4)        /* ten colours for each level ... */
#define STOCK_LAST 383                                        /* ... and this one for all above */
#define LEVELS 36
#define set_colour ((void (*)(unsigned))0x080153e1)           /* the top byte is transparency */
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

static int palette(void) { return (CHOICE & 15) < PALETTES ? CHOICE & 15 : 0; }
static int text(void) { return CHOICE >> 4 < TEXTS ? CHOICE >> 4 : 0; }
static unsigned swapped(unsigned rgb) { return rgb >> 16 | (rgb & 0xff00) | (rgb & 0xff) << 16; }

unsigned waterfall_colour(int tenths)
{
    const struct palette *p = &palettes[palette()];
    if (p == palettes)
        return STOCK_WATERFALL[tenths > STOCK_LAST ? STOCK_LAST : tenths];
    enum { MOST = LEVELS * 10 };
    int at = (tenths > MOST ? MOST : tenths) * (STOPS - 1), stop = at / MOST, part = at % MOST;
    unsigned c = 0, from = p->waterfall[stop], to = part ? p->waterfall[stop + 1] : from;
    for (int shift = 0; shift < 24; shift += 8) {
        int a = from >> shift & 255, b = to >> shift & 255;
        c |= (unsigned)(a + (b - a) * part / MOST) << (16 - shift);
    }
    return c;
}

unsigned trace_colour(void) { return swapped(palettes[palette()].trace); }
unsigned decoder_colour(void) { return text() ? swapped(texts[text()].colour) : trace_colour(); }

/* These replace calls of set_colour(), always with green. */
void set_trace(void) { set_colour(trace_colour()); }
void set_text(void) { set_colour(decoder_colour()); }
void set_shade(void)                                          /* below the trace: half as bright, and transparent */
{
    unsigned c = trace_colour();
    set_colour(0x40000000 | ((c >> 1 & 0x7f7f7f) + (c & 0x010101)));
}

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
        fill(LEFT + level * WIDTH / (LEVELS + 1), y + 4, LEFT + (level + 1) * WIDTH / (LEVELS + 1) - 1, y + 13);
    }
}
static void show_text(int y)
{
    set_font(TEXT_FONT);
    set_text();
    print("CQ CQ DE", LEFT, y + 3);
}

const struct setting scope_colours = {0, PALETTES - 1, palette_now, choose_palette, palette_name, show_palette};
const struct setting text_colour = {0, TEXTS - 1, text_now, choose_text, text_name, show_text};
