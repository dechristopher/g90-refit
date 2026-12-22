/* Fine frequency zoom, head unit V1.81: turns the dead "FFT Scale" control into SPAN and draws the passband to match.
 * The knob handler and the popup are the stock ones, so SPAN works wherever FFT Scale did.
 * The passband also moves with RIT, over a spectrum that zoom-main holds still, and an amber line marks the transmit frequency. */
#include "../zoom.h"

#define SETTINGS ((unsigned char *)0x200057ec)               /* saved to flash and sent to the main unit */
#define ZOOM (*(unsigned *)(SETTINGS + ZOOM_WORD))
#define POPUP_CTX ((void *)0x20000224)
#define popup ((void (*)(void *, const char *, const char *, ...))0x08009a55)
#define clamp ((void (*)(int *, int, int, int))0x080117a1)
#define paint_spectrum ((void (*)(struct spectrum *))0x0800955d)
#define set_colour ((void (*)(unsigned))0x080153e1)          /* 0xBBGGRR; the top byte is transparency */
#define set_alpha ((void (*)(int))0x08015489)                 /* for everything drawn; the stock painter is at 0x80 here */
#define vline ((void (*)(int, int, int))0x080164a5)
#define AMBER 0x00bfff
#define PASSBAND 0x80a6a600                                   /* stock */

struct spectrum {                                             /* the fields used here, all in Hz */
    unsigned char gap0[5], transmit, gap1, mode, gap2[8];
    int pitch, gap3[4], high, low;
};
_Static_assert(__builtin_offsetof(struct spectrum, pitch) == 0x10 && __builtin_offsetof(struct spectrum, low) == 0x28, "layout");

static int zoom(void) { return ZOOM < (unsigned)ZOOMS ? (int)ZOOM : 0; }

int span_knob(int delta)                                      /* clockwise zooms in; 0 only shows the popup */
{
    int code = zoom();
    clamp(&code, delta, 0, ZOOMS - 1);
    ZOOM = (unsigned)code;
    int tenths = span_hz[code] / 100;
    popup(POPUP_CTX, "SPAN", tenths % 10 ? "%d.%d kHz" : "%d kHz", tenths / 10, tenths % 10);
    return 0;
}

/* The painter draws 300 Hz per pixel, +-80 pixels, and mirrors LSB, LSB data and CWR. */
static int scaled(int hz, int dial, int rit, int side)
{
    hz = (side * hz + rit - dial) * 480 / (span_hz[zoom()] / 100) + dial;
    return side * (hz < -24000 ? -24000 : hz > 24000 ? 24000 : hz);
}

void paint(struct spectrum *s)
{
    int mode = s->mode, pitch = s->pitch, high = s->high, low = s->low;
    int rit = s->transmit ? xit_of(*(unsigned *)(SETTINGS + RIT_WORD)) : *(short *)(SETTINGS + RIT_WORD);
    if (zoom() || rit) {
        int dial = dial_offset(mode, pitch), side = mode < 2 || mode == 5 ? -1 : 1, bottom = low;
        if (mode > 5) {                                       /* AM and FM: drawn as +-high, which cannot move, so ask for CW */
            bottom = -high;
            s->mode = 4;
            s->pitch = dial;
        }
        s->high = scaled(high, dial, rit, side);
        s->low = scaled(bottom, dial, rit, side);
    }
    paint_spectrum(s);
    s->mode = (unsigned char)mode;
    s->pitch = pitch;
    s->high = high;
    s->low = low;
}

static int transmit_pixel(int transmitting)                   /* off the screen if a split puts it outside the view */
{
    const unsigned char *active = SETTINGS + (SETTINGS[0x36] & 1) * 16, *other = SETTINGS + (~SETTINGS[0x36] & 1) * 16;
    int dial = dial_offset(active[9], *(unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff), span = span_hz[zoom()] / 100, up = 0;
    if (!transmitting && *(unsigned *)(SETTINGS + 0x24) & 2) {
        up = *(const int *)(other + 4) - *(const int *)(active + 4);
        if (up < -48000 || up > 48000)
            return -1;
    }
    up += xit_of(*(unsigned *)(SETTINGS + RIT_WORD));
    int hz = (24000 + dial) * span + up * 480;                /* from the left edge, in units of span / 480 */
    return hz < 0 ? -1 : hz / (300 * span);
}

void transmit_line(const struct spectrum *s)
{
    int x = transmit_pixel(s->transmit);
    if (x < 0 || x > 159)
        return;
    set_alpha(0);
    set_colour(AMBER);
    vline(x, 0, 35);
    set_alpha(0x80);
    set_colour(PASSBAND);                                     /* the stock code goes on to use it for the leftmost column */
}

/* Replaces "ldr r7,[r4,#0x34]; cmp r7,#0" at 0x08009654: the passband is drawn, the trace is next. */
__attribute__((naked)) void before_trace(void)
{
    __asm__("push {r4, lr}\n mov r0, r4\n bl transmit_line\n ldr r7, [r4, #0x34]\n cmp r7, #0\n pop {r4, pc}");
}
