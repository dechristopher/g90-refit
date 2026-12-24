/* Fine frequency zoom, head unit V1.81: turns the dead "FFT Scale" control into SPAN and draws the passband to match.
 * The knob handler and the popup are the stock ones, so SPAN works wherever FFT Scale did.
 * The passband also moves with RIT, over a spectrum that zoom-main holds still. An amber line marks the transmit frequency, and while
 * that is not the receive frequency, a light blue one marks the middle of the passband. */
#include "../zoom.h"

#define SETTINGS ((unsigned char *)0x200057ec)               /* saved to flash and sent to the main unit */
#define ZOOM (*(SETTINGS + ZOOM_WORD))                        /* the rest of the word: MORE in menu.h */
#define POPUP_CTX ((void *)0x20000224)
#define popup ((void (*)(void *, const char *, const char *, ...))0x08009a55)
#define clamp ((void (*)(int *, int, int, int))0x080117a1)
#define paint_spectrum ((void (*)(struct spectrum *))0x0800955d)
#define set_colour ((void (*)(unsigned))0x080153e1)          /* 0xBBGGRR; the top byte is transparency */
#define set_alpha ((void (*)(int))0x08015489)                 /* for everything drawn; the stock painter is at 0x80 here */
#define vline ((void (*)(int, int, int))0x080164a5)
#define passband ((const int *(*)(int, int))0x08008c6d)       /* mode, pitch -> lowest and highest audio, in CW from the dial */
#define AMBER 0x00bfff
#define LIGHT_BLUE 0xffcc66
#define PASSBAND 0x80a6a600                                   /* stock */

struct spectrum {                                             /* the fields used here, all in Hz */
    unsigned char gap0[5], transmit, gap1, mode, gap2[8];
    int pitch, gap3[4], high, low;
};
_Static_assert(__builtin_offsetof(struct spectrum, pitch) == 0x10 && __builtin_offsetof(struct spectrum, low) == 0x28, "layout");

static int zoom(void) { return ZOOM < ZOOMS ? ZOOM : 0; }

int span_knob(int delta)                                      /* clockwise zooms in; 0 only shows the popup */
{
    int code = zoom();
    clamp(&code, delta, 0, ZOOMS - 1);
    ZOOM = (unsigned char)code;
    int tenths = span_hz[code] / 100;
    popup(POPUP_CTX, "SPAN", tenths % 10 ? "%d.%d kHz" : "%d kHz", tenths / 10, tenths % 10);
    return 0;
}

/* The painter draws 300 Hz per pixel, +-80 pixels, and mirrors LSB, LSB data and CWR. */
static int mirrored(int mode) { return mode < 2 || mode == 5 ? -1 : 1; }
static int placed(int hz, int dial, int rit, int side)
{
    return (side * hz + rit - dial) * 480 / (span_hz[zoom()] / 100) + dial;
}
static int scaled(int hz, int dial, int rit, int side)
{
    hz = placed(hz, dial, rit, side);
    return side * (hz < -24000 ? -24000 : hz > 24000 ? 24000 : hz);
}

__attribute__((naked, weak)) void before_digits(void) { __asm__("nop\n bx lr"); }            /* license-head puts a branch here */
__attribute__((naked, weak)) void before_signs(void) { __asm__("nop\n bx lr"); }             /* and noise-head here */

void paint(struct spectrum *s)
{
    int mode = s->mode, pitch = s->pitch, high = s->high, low = s->low;
    int rit = s->transmit ? xit_of(*(unsigned *)(SETTINGS + RIT_WORD)) : *(short *)(SETTINGS + RIT_WORD);
    if (zoom() || rit) {
        int dial = dial_offset(mode, pitch), side = mirrored(mode), bottom = low;
        if (mode > 5) {                                       /* AM and FM: drawn as +-high, which cannot move, so ask for CW */
            bottom = -high;
            s->mode = 4;
            s->pitch = dial;
        }
        s->high = scaled(high, dial, rit, side);
        s->low = scaled(bottom, dial, rit, side);
    }
    before_digits();
    before_signs();
    paint_spectrum(s);
    s->mode = (unsigned char)mode;
    s->pitch = pitch;
    s->high = high;
    s->low = low;
}

static const unsigned char *vfo(int other) { return SETTINGS + ((SETTINGS[0x36] ^ other) & 1) * 16; }

int scope_x(int hz)                                           /* the column where a pitch is now, on the screen or not; for notch-head */
{
    int mode = vfo(0)[9], dial = dial_offset(mode, *(unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff);
    return 80 + placed(hz, dial, *(short *)(SETTINGS + RIT_WORD), mirrored(mode)) / 300;
}
__attribute__((weak)) int before_lines(void) { return 0; }    /* and it puts a branch here. Weak: the compiler must not leave the call out */

static void line(int x, unsigned colour)
{
    if (x < 0 || x > 159)
        return;
    set_colour(colour);
    vline(x, 0, 35);
}

void lines(const struct spectrum *s)                          /* both are off the screen if that is where they belong */
{
    int mode = vfo(0)[9], pitch = *(unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff, dial = dial_offset(mode, pitch);
    int span = span_hz[zoom()] / 100, rit = *(short *)(SETTINGS + RIT_WORD), up = 0;          /* up: to the transmit frequency */
    if (!s->transmit && *(unsigned *)(SETTINGS + 0x24) & 2) {                 /* split */
        up = *(const int *)(vfo(1) + 4) - *(const int *)(vfo(0) + 4);
        up = up < -48000 ? -48000 : up > 48000 ? 48000 : up;
    }
    up += xit_of(*(unsigned *)(SETTINGS + RIT_WORD));
    set_alpha(0);
    if (!s->transmit)
        before_lines();
    if (!s->transmit && up != rit) {
        const int *edges = passband(mode, pitch);
        int side = mirrored(mode), low = mode > 5 ? -edges[1] : edges[0];
        line((160 + placed(low, dial, rit, side) / 300 + placed(edges[1], dial, rit, side) / 300) >> 1, LIGHT_BLUE);
    }
    int hz = (24000 + dial) * span + up * 480;                /* from the left edge, in units of span / 480 */
    line(hz < 0 ? -1 : hz / (300 * span), AMBER);
    set_alpha(0x80);
    set_colour(PASSBAND);                                     /* the stock code goes on to use it for the leftmost column */
}

/* Replaces "ldr r7,[r4,#0x34]; cmp r7,#0" at 0x08009654: the passband is drawn, the trace is next. */
__attribute__((naked)) void before_trace(void)
{
    __asm__("push {r4, lr}\n mov r0, r4\n bl lines\n ldr r7, [r4, #0x34]\n cmp r7, #0\n pop {r4, pc}");
}
