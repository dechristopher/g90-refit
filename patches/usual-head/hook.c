/* Details of the usual screen, head unit V1.81, for all who do not use CW Focus:
 *
 *   TX             a red tile in the line at the top as long as the radio transmits, where stock has SQL while it receives with squelch
 *   amber          what is easy to forget, and then puzzling: attenuator, AGC off, lock, split, and CW without Break-In, which stock has in red
 *   small windows  the value large and its unit small, a bar that shows where it is between its limits, and amber or red for a warning
 *   filter         what the knob changes is on light blue, instead of a > before it
 *   scope          the numbers on it have a thin black outline, no zeros in front, and end where the scope does. RIT and XIT are there in words, one
 *                  below the other, in the colours of the lines that they are about: light blue where one hears, amber where one sends. So are the
 *                  shift and the tone for an FM repeater, also while it transmits
 *   mode           FM instead of NFM while FM Deviation makes it wide. NFM has 2.5 kHz of deviation, and FM has 5
 *   memories       EMPTY behind the number of one that is free, where stock has a tiny E, on the page for saving
 *   voltage        two columns further to the left, away from the edge, and 9.8V instead of 09.8V
 *
 * The grey zero of 07.030.00 is license-head's, which has the colours of the digits. */
#pragma clang attribute push(__attribute__((minsize)), apply_to = function)
#include "../direct.h"
#include "../draw.h"
#include "../colours.h"
#include "../daylight.h"
#include "../fm.h"
#include "../window.h"
#include "../zoom.h"

#define ON_AIR (*(const volatile unsigned char *)0x200071c7)
#define SHOWN (*(volatile unsigned char *)0x200098ba)         /* unused, after meter-head's: TX is there. Not cleared at start-up */
#define REDRAW (*(volatile unsigned *)0x200071a4)
#define DRAW_MODE 4u
#define SQUELCH (*(const unsigned char *)0x20005819)
#define SQL ((const void *)0x08020e84)                        /* 18 x 8 */
#define OFFSETS (*(const unsigned *)(0x200057ec + RIT_WORD))

void print_next(int) AT(0x08016f51);                          /* a character, behind the last one */
void print_number(int, int, int) AT(0x080152cb);              /* the same. How many characters; how many of them behind the point */
void print_in(const char *, const short *, int) AT(0x08016d8b);  /* a rectangle */
void draw_bitmap(const void *, int, int) AT(0x08016bad);
int format(char *, const char *, ...) AT(0x0801baed);
#define SMALL_FONT ((const void *)0x08022e34)
enum { BLACK = 0, WHITE = 0xffffff, GREEN = 0x00ff00, RED = 0x4040ff, AMBER = 0x00bfff, LIGHT_BLUE = 0xffcc66, GRAY = 0x808080, PITCH = 6, LARGE_PITCH = 8 };

/* ---- TX ---- */

/* The place in the line at the top that stock has for SQL. Squelch is about receiving, so TX can have it as long as the radio transmits. All the
 * other signs have theirs. */
__attribute__((used)) static void tx_or_squelch(void)
{
    int on = SHOWN;
    set_colour(on ? RED : BLACK);
    fill(41, 1, 58, 10);
    set_colour(on && ON_THE_WAY & TURNED ? BLACK : WHITE);    /* by day black is white, and the red is a dark one */
    if (on) {
        set_font(SMALL_FONT);
        set_background(RED);
        print("TX", 44, 2);
        set_background(BLACK);
    } else if (SQUELCH) {
        draw_bitmap(SQL, 41, 2);
    }
}
static int it_is_wide(void) { return (fm_code() & WIDE_FM) != 0; }
void name_of_fm(const char *stocks, int x, int y) { print(it_is_wide() ? "FM " : stocks, x, y); }

void usual_pass(void)                                         /* cwview-head, every pass, before stock paints its screen */
{
    int on = ON_AIR != 0, wide = it_is_wide();
    if (CALLED_FM != wide) {                                      /* the dial has got to 29 MHz, for example: stock only looks at the mode itself */
        CALLED_FM = (unsigned char)wide;
        REDRAW |= DRAW_MODE;
    }
    if (SHOWN == on)
        return;
    SHOWN = (unsigned char)on;
    tx_or_squelch();
}
/* 0x0800c4ea, stock paints that line: instead of its sign, and on behind it */
__attribute__((naked)) void squelch_painter(void) { __asm__("bl tx_or_squelch\n ldr pc, =0x0800c50b\n .ltorg"); }

/* ---- the other signs ---- */

void set_amber(void) { set_colour(AMBER); }                   /* the mode without Break-In: instead of red */
void print_agc_off(const char *text, int x, int y)
{
    set_colour(AMBER);
    print(text, x, y);
    set_colour(WHITE);
}

enum { SIGN_X = 48, SIGN_Y = 41 };
void sign_for_empty(void) { write_small("EMPTY", SIGN_X, SIGN_Y, GRAY); }
void no_sign_for_empty(int x0, int y0, int x1, int y1)        /* stock's place for its E */
{
    (void)x1;
    fill(x0, y0, SIGN_X + 5 * PITCH, y1);
}

/* ---- the small windows, and the label of the filter icon ---- */

enum { WIDE = 54, HIGH = 29 };                                /* of the picture in memory that stock draws both into, and shows when it is ready */

void usual_window(const struct small_window *w)               /* instead of what stock has drawn there */
{
    enum { X1 = WIDE - 3 };                                   /* its last two columns are the edge of the screen */
    box(0, 0, WIDE - 1, HIGH - 1, BLACK);
    draw_title(w->title, X1, 1, w->ink);
    const char *number = w->value;                            /* "SWR 1.2": large, behind a small word */
    while (*number && !(*number == ' ' && number[1] >= '0' && number[1] <= '9'))
        number++;
    if (*number) {
        int from = X1 - 1 - LARGE_PITCH * length(number + 1);
        write_small(w->value, from - 2 - PITCH * (number - w->value), 9 + 5, w->ink);         /* all of it. The number is painted over */
        draw_value(number + 1, from, X1, 9, w->ink);
    } else {
        draw_value(w->value, 0, X1, 9, w->ink);
    }
    if (w->part != NO_BAR)
        draw_bar(w->part, w->middle, X1, HIGH - 6);
}

void filter_label(const char *text, const short *where, int how)
{
    if (*text != '>') {
        print_in(text, where, how);
        return;
    }
    text += 2;
    int wide = PITCH * length(text), x = (WIDE - wide) / 2;
    set_colour(LIGHT_BLUE);
    fill(x - 2, 1, x + wide, 9);
    set_colour(BLACK);
    set_background(LIGHT_BLUE);
    print(text, x, 2);
    set_background(BLACK);
}

/* ---- the scope ---- */

struct spectrum {                                             /* signal: dBm; power: tenths of a watt; alc: of 255 */
    unsigned char gap[5], transmit;
    short gap2[11];
    int signal, power, gap3[2], alc;
};
_Static_assert(__builtin_offsetof(struct spectrum, signal) == 0x1c && __builtin_offsetof(struct spectrum, alc) == 0x2c, "as in stock");
enum { END = 158, ROW_1 = 1, ROW_2 = 9, ROW_3 = 17 };

static void outlined(const char *text, int end, int y, unsigned ink)
{
    int x = end - PITCH * length(text);
    set_colour(BLACK);
    for (int i = -1; i <= 1; i += 2) {
        print(text, x + i, y);
        print(text, x, y + i);
    }
    set_colour(ink);
    print(text, x, y);
}
static int offset(const char *name, int hz, int y, unsigned ink)              /* the row for the next one */
{
    char t[12];
    if (!hz)
        return y;
    format(t, hz > 0 ? "%s +%d" : "%s %d", name, hz);
    outlined(t, END, y, ink);
    return y + ROW_3 - ROW_2;
}

static void repeater(int y)                                   /* how it transmits in FM, if that is not as in stock: below RIT and XIT */
{
    char t[16];
    outlined(fm_sign(t), END, y, AMBER);
}

__attribute__((used)) static void numbers(const struct spectrum *s)
{
    char t[16];
    unsigned ink = trace_colour();
    if (s->transmit) {
        int less = less_than_1_w(), tenths = less ? tenths_of_a_watt[less] : s->power;
        tenths += !less && tenths >= 6 && tenths < 12;        /* stock's formula makes 0.9 of a real 1 W */
        format(t, "%d.%d W", tenths / 10, tenths % 10);
        outlined(t, END, ROW_1, ink);
        format(t, "ALC %d", s->alc * 100 / 255);
        outlined(t, END, ROW_2, ink);
        repeater(ROW_3);
        return;
    }
    format(t, "%d dBm", s->signal);
    outlined(t, END, ROW_1, ink);
    repeater(offset("XIT", xit_of(OFFSETS), offset("RIT", (short)OFFSETS, ROW_2, LIGHT_BLUE), AMBER));
}
/* 0x08009774, where stock is about to print them: movs r1,#1; movs r0,#0x74. r4 is what to draw. It goes on behind all of its numbers. */
__attribute__((naked)) void scope_numbers(void) { __asm__("mov r0, r4\n bl numbers\n ldr pc, =0x0800979b\n .ltorg"); }

/* ---- the voltage ---- */

void volts(int tenths, int width, int decimals)               /* at the place that stock has set */
{
    if (tenths < 100) {
        print_next(' ');
        width--;
    }
    print_number(tenths, width, decimals);
}
#pragma clang attribute pop
