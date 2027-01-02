/* Fine frequency zoom, head unit V1.81: turns the dead "FFT Scale" control into SPAN and draws the passband to match.
 * The knob handler and the popup are the stock ones, so SPAN works wherever FFT Scale did.
 * The passband also moves with RIT, over a spectrum that zoom-main holds still. An amber line marks the transmit frequency, and while
 * that is not the receive frequency, a light blue one marks that. In CW a station there has the CW tone, wherever the filter is. */
#include "../direct.h"
#include "../draw.h"
#include "../scroll.h"

#define SETTINGS ((unsigned char *)0x200057ec)               /* saved to flash and sent to the main unit */
#define ZOOM (*(SETTINGS + ZOOM_WORD))                        /* the rest of the word: MORE in menu.h */
#define POPUP_CTX ((void *)0x20000224)
void popup(void *, const char *, const char *, ...) AT(0x08009a55);
void clamp(int *, int, int, int) AT(0x080117a1);              /* value, change, lowest, highest */
struct spectrum;
void paint_spectrum(struct spectrum *) AT(0x0800955d);
void set_alpha(int) AT(0x08015489);                           /* for everything drawn; the stock painter is at 0x80 here */
void vline(int, int, int) AT(0x080164a5);
#define AMBER 0x00bfff
#define LIGHT_BLUE 0xffcc66
#define PASSBAND 0x80a6a600                                   /* stock */
enum { NOWHERE = 200 };                                       /* a column that makes the painter leave the passband out */

struct spectrum {                                             /* the fields used here, all in Hz */
    unsigned char gap0[5], transmit, gap1, mode, gap2[8];
    int pitch, shift, gap3[3], high, low;                     /* shift: of the grid and of the dial, in pixels */
};
_Static_assert(__builtin_offsetof(struct spectrum, pitch) == 0x10 && __builtin_offsetof(struct spectrum, low) == 0x28, "layout");

static int zoom(void) { return zoom_of(ZOOM); }
static int to_scale(void) { return zoom() || at_a_place(); }  /* not stock's view */
static int rit_now(void) { return *(short *)(SETTINGS + RIT_WORD); }
static int xit_now(void) { return xit_of(*(unsigned *)(SETTINGS + RIT_WORD)); }

int span_knob(int delta)                                      /* clockwise zooms in; 0 only shows the popup */
{
    int n = zoom();
    clamp(&n, delta, 0, ZOOMS - 1);
    ZOOM = (unsigned char)zoom_code(n);
    int tenths = span_hz[n] / 100;
    popup(POPUP_CTX, "SPAN", tenths % 10 ? "%d.%d kHz" : "%d kHz", tenths / 10, tenths % 10);
    return 0;
}

/* ---- where things are ---- */

static const unsigned char *vfo(int other) { return SETTINGS + ((SETTINGS[0x36] ^ other) & 1) * 16; }
static int dial_hz(void) { return *(const int *)(vfo(ON_AIR && *(unsigned *)(SETTINGS + 0x24) & 2) + 4); }                /* split */
static int dial_now(void) { return dial_offset(vfo(0)[9], *(unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff); }
static int mirrored(int mode) { return mode < 2 || mode == 5 ? -1 : 1; }                     /* LSB, LSB data and CWR */

int column(int away)                                          /* of what is so many Hz from the dial, on the screen or not; for license-head, too */
{
    int n = zoom(), pixel = 2 * span_hz[n], x = 320 * away + (n ? 161 * span_hz[n] : 320 * (24000 + dial_now())), step = step_of(n);
    if (at_a_place()) {
        pixel = 2 * step;
        x = 16 * away + 2 * (8 * dial_hz() - SCOPE->place * step) + 161 * step;
    }
    return (x < 0 ? x - pixel + 1 : x) / pixel;
}

int pixels(int hz)                                            /* a distance: to both sides the same, and the same wherever it is */
{
    int span = span_hz[zoom()], x = 320 * hz;
    return (x < 0 ? x - span : x + span) / (2 * span);
}

int scope_at(int hz, int offset)                              /* the column where a pitch is with so much RIT; for cwview-head */
{
    hz = mirrored(vfo(0)[9]) * hz + offset;
    return to_scale() ? column(hz - dial_now()) : 80 + hz / 300;              /* stock's rounding, as it has the passband */
}
int scope_x(int hz) { return scope_at(hz, rit_now()); }       /* the same as it is now; for notch-head */

/* ---- what is drawn ---- */

/* The grid. Stock has a line every 20 pixels, 6 kHz apart, and moves them with the dial. Here one is at the dial, but if the scope stands still,
 * the lines do as well, at frequencies in round numbers. */
static const unsigned char between_lines[] = {20, 20, 25, 32, 16, 20, 25, 16, 20, 25, 16, 20, 25, 32, 16, 20};             /* pixels */
_Static_assert(sizeof between_lines == ZOOMS, "one for every span");

void upright_lines(const struct spectrum *s)
{
    int n = zoom(), apart = between_lines[n], shift = to_scale() ? 0 : s->shift, first = 80 % apart;
    if (at_a_place() && SCOPE->stands)
        first = (80 + apart - SCOPE->place % apart) % apart;
    for (int x = first ? first : apart; x < 160; x += apart)
        vline(x + shift, 0, 35);
}

/* Replaces stock's loop for them, "movs r5,#20; ldr r0,[r4,#0x14]" at 0x080095e4 and what follows. */
__attribute__((naked)) void grid(void) { __asm__("mov r0, r4\n bl upright_lines\n ldr pc, =0x080095f9\n .ltorg"); }

__attribute__((naked, weak)) void before_digits(void) { __asm__("nop\n bx lr"); }            /* license-head puts a branch here */
__attribute__((naked, weak)) void before_signs(void) { __asm__("nop\n bx lr"); }             /* and noise-head here */
__attribute__((naked, weak)) void before_popup(void) { __asm__("nop\n bx lr"); }             /* and notch-head here */

/* The painter draws 300 Hz per pixel, +-80 pixels, and mirrors LSB, LSB data and CWR. For another span it gets 300 for every pixel that an
 * edge is to be away from pixel 80. The passband moves in one piece with the receive line. */
void paint(struct spectrum *s)
{
    int mode = s->mode, pitch = s->pitch, high = s->high, low = s->low, side = mirrored(mode);
    int rit = s->transmit ? xit_now() : rit_now();
    if (to_scale() || rit) {
        int dial = dial_offset(mode, pitch), bottom = low;
        if (mode > 5) {                                       /* AM and FM: drawn as +-high, which cannot move, so ask for CW */
            bottom = -high;
            s->mode = 4;
            s->pitch = dial;
        }
        if (to_scale()) {
            int here = column(rit), a = here + pixels(side * bottom - dial), b = here + pixels(side * high - dial);
            int gone = (a < 0 && b < 0) || (a > 159 && b > 159);
            s->low = side * 300 * ((gone ? NOWHERE : a < 0 ? 0 : a > 159 ? 159 : a) - 80);
            s->high = side * 300 * ((gone ? NOWHERE : b < 0 ? 0 : b > 159 ? 159 : b) - 80);
        } else {
            s->low = bottom + side * rit;
            s->high = high + side * rit;
        }
    }
    before_digits();
    before_signs();
    before_popup();
    paint_spectrum(s);
    s->mode = (unsigned char)mode;
    s->pitch = pitch;
    s->high = high;
    s->low = low;
}

__attribute__((weak)) int before_lines(void) { return 0; }    /* and it puts a branch here. Weak: the compiler must not leave the call out */
__attribute__((naked, weak)) void behind_lines(void) { __asm__("nop\n bx lr"); }             /* and license-head here */

static void line(int x, unsigned colour)
{
    if (x < 0 || x > 159)
        return;
    set_colour(colour);
    vline(x, 0, 35);
}

__attribute__((weak)) int to_the_input(void) { return 0; }    /* of an FM repeater, in Hz: fm-head puts a branch here */
void lines(const struct spectrum *s)                          /* both are off the screen if that is where they belong */
{
    int rit = rit_now(), up = 0;                              /* up: to the transmit frequency */
    if (!s->transmit && *(unsigned *)(SETTINGS + 0x24) & 2) {                 /* split */
        up = *(const int *)(vfo(1) + 4) - *(const int *)(vfo(0) + 4);
        up = up < -48000 ? -48000 : up > 48000 ? 48000 : up;
    } else if (!s->transmit) {
        up = to_the_input();                                  /* that is never on the scope */
    }
    up += xit_now();
    set_alpha(0);
    behind_lines();
    if (!s->transmit)
        before_lines();
    if (!s->transmit && up != rit)
        line(column(rit), LIGHT_BLUE);
    line(column(up), AMBER);
    set_alpha(0x80);
    set_colour(PASSBAND);                                     /* the stock code goes on to use it for the leftmost column */
}

/* Replaces "ldr r7,[r4,#0x34]; cmp r7,#0" at 0x08009654: the passband is drawn, the trace is next. */
__attribute__((naked)) void before_trace(void)
{
    __asm__("push {r4, lr}\n mov r0, r4\n bl lines\n ldr r7, [r4, #0x34]\n cmp r7, #0\n pop {r4, pc}");
}
