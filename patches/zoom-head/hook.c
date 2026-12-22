/* Fine frequency zoom, head unit V1.81: turns the dead "FFT Scale" control into SPAN and draws the passband to match.
 * The knob handler and the popup are the stock ones, so SPAN works wherever FFT Scale did. */
#include "../zoom.h"

#define SETTINGS ((unsigned char *)0x200057ec)               /* saved to flash and sent to the main unit */
#define ZOOM (*(unsigned *)(SETTINGS + ZOOM_WORD))
#define POPUP_CTX ((void *)0x20000224)
#define popup ((void (*)(void *, const char *, const char *, ...))0x08009a55)
#define clamp ((void (*)(int *, int, int, int))0x080117a1)
#define paint_spectrum ((void (*)(struct spectrum *))0x0800955d)

struct spectrum {                                             /* the fields used here, all in Hz */
    unsigned char gap0[7], mode, gap1[8];
    int pitch, gap2[4], high, low;
};
_Static_assert(__builtin_offsetof(struct spectrum, pitch) == 0x10 && __builtin_offsetof(struct spectrum, low) == 0x28, "layout");

static int zoom(void) { return ZOOM < (unsigned)ZOOMS ? (int)ZOOM : 0; }

int span_knob(int delta)                                      /* clockwise zooms in; 0 only shows the popup */
{
    int code = zoom();
    clamp(&code, delta, 0, ZOOMS - 1);
    ZOOM = (unsigned)code;
    int tenths = span_hz[code] / 100;
    popup(POPUP_CTX, "SPAN", tenths % 10 ? "%d.%dk" : "%dk", tenths / 10, tenths % 10);
    return 0;
}

static int scaled(int hz, int fixed)                          /* the painter draws 300 Hz per pixel, +-80 pixels */
{
    hz = (hz - fixed) * 480 / (span_hz[zoom()] / 100) + fixed;
    return hz < -24000 ? -24000 : hz > 24000 ? 24000 : hz;
}

void paint(struct spectrum *s)
{
    int high = s->high, low = s->low, fixed = s->mode == 4 || s->mode == 5 ? s->pitch : 0;
    s->high = scaled(high, fixed);
    s->low = scaled(low, fixed);
    paint_spectrum(s);
    s->high = high;
    s->low = low;
}
