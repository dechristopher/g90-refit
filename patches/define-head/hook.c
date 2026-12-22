/* More functions for "User define", head unit V1.81. With stock's, the dial also sets the value for the next 30 s. With ours it goes on
 * tuning, unless it was setting the same thing already, and the popup is gone after 3 s. */
#include "../define.h"
#include "../menu.h"
#include "../zoom.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define OFFSETS (*(unsigned *)(SETTINGS + RIT_WORD))
#define FLAGS (*(unsigned *)(SETTINGS + 0x24))
#define MEMORY 0x40u                                          /* a memory is selected: stock does not let the dial move it */
#define TONE (*(unsigned *)(SETTINGS + 0x50))                 /* bits 0-3 CW volume, 4-15 CW tone in Hz */
#define REDRAW (*(unsigned *)0x200071a4)
#define DRAW_FREQUENCY 1u
#define DIAL_FUNCTION (*(int *)0x200071b0)                    /* 0 = tuning */
#define POPUP_SHOWN (*(unsigned char *)0x200071c6)            /* stock then puts the filter icon back after ... */
#define POPUP_MS (*(volatile int *)0x200071bc)

#define popup ((void (*)(void *, const char *, const char *, ...))0x08009a55)
#define POPUP_CTX ((void *)0x20000224)
#define tune ((int (*)(int))0x08008b31)                       /* change in Hz */
#define stock_span ((int (*)(int))0x0800ad95)
#define stock_cw ((int (*)(int))0x0800b615)
#define CW_PAGE (*(unsigned char *)0x20006d1e)                /* what stock_cw sets: 0 = volume, 1 = tone */

enum { TUNING = 0, RIT = 3, CW = 9, XIT = 13 };               /* DIAL_FUNCTION */
int offset_knob(int delta, int which);                        /* xit-head */
int filter_step(int delta, int centre);                       /* filter-head */

struct before { int dial, ms; };                              /* the functions called below change both */
static struct before before(void)
{
    return (struct before){DIAL_FUNCTION, POPUP_SHOWN && !DIAL_FUNCTION ? POPUP_MS : 0};
}

static int shown(struct before b, int function)
{
    int same = b.dial && b.dial == function;
    DIAL_FUNCTION = same ? function : TUNING;
    POPUP_MS = same ? 30000 : b.ms > 3000 ? b.ms : 3000;      /* more than 3 s left: the volume knob has 30 */
    POPUP_SHOWN = 1;
    return 0;
}

/* Stock gives any popup another 30 s when the dial turns, because it is for what the dial sets. Not one that only shows something. */
int dial_turned(int delta, int ms, int *left, int (*function)(int))
{
    if (DIAL_FUNCTION || !POPUP_SHOWN || *left > 3000)
        *left = ms;
    return function(delta);
}

int brief_popup(const char *title, const char *text)
{
    struct before b = before();
    popup(POPUP_CTX, title, text);
    return shown(b, TUNING);
}

static int frequency(int hz)
{
    if (hz && !(FLAGS & MEMORY)) {
        tune(hz);
        REDRAW |= DRAW_FREQUENCY;
    }
    return 0;
}
static int by_100k(int delta) { return frequency(delta * 100000); }
static int by_10k(int delta) { return frequency(delta * 10000); }
static int by_1k(int delta) { return frequency(delta * 1000); }

static int offset(int delta, int which)                       /* to the next multiple of 10 Hz, so that 0 is easy to find */
{
    struct before b = before();
    int hz = which == XIT ? xit_of(OFFSETS) : (short)OFFSETS, over = hz % 10;
    if (delta && over)
        delta = delta * 10 - over + (delta > 0 ? (over < 0 ? -10 : 0) : (over > 0 ? 10 : 0));
    else
        delta *= 10;
    offset_knob(delta, which);
    return shown(b, which);
}
static int rit(int delta) { return offset(delta, RIT); }
static int xit(int delta) { return offset(delta, XIT); }

static int filter(int delta, int centre)
{
    struct before b = before();
    filter_step(delta, centre);
    return shown(b, TUNING);
}
static int width(int delta) { return filter(delta, 0); }
static int centre(int delta) { return filter(delta, 1); }

static int cw(int delta, int page)
{
    struct before b = before();
    CW_PAGE = (unsigned char)page;
    if (delta)
        stock_cw(delta);
    else
        popup(POPUP_CTX, page ? "CW Tone" : "CW Volum", "%d", page ? TONE >> 4 & 0xfff : TONE & 15);
    return shown(b, CW);
}
static int cw_tone(int delta) { return cw(delta, 1); }
static int cw_volume(int delta) { return cw(delta, 0); }

static int span(int delta)                                    /* stock's popup would stay for good */
{
    struct before b = before();
    stock_span(delta);
    return shown(b, TUNING);
}

const struct function functions[LAST_FUNCTION + 1] = {
    {"Freq 100 kHz", by_100k, "100 kHz"},
    {"SQL Level", (int (*)(int))0x0800b2a5, 0},
    {"PO Level", (int (*)(int))0x0800b519, 0},
    {"Key Speed", (int (*)(int))0x0800aaf1, 0},
    {(const char *)0x0801eef8, span, 0},                      /* FFT Span; zoom-head has changed the name */
    {"RF Gain", (int (*)(int))0x0800b209, 0},
    {"Freq 10 kHz", by_10k, "10 kHz"},
    {"Freq 1 kHz", by_1k, "1 kHz"},
    {"RIT", rit, 0},
    {"XIT", xit, 0},
    {"Filter Width", width, 0},
    {"Filter Center", centre, 0},
    {"CW Tone", cw_tone, 0},
    {"CW Volume", cw_volume, 0},
};

/* The saved numbers stay what they were, so the menus have their own order: the frequency steps together. */
static const unsigned char order[LAST_FUNCTION + 1] = {0, 6, 7, 1, 2, 3, 4, 5, 8, 9, 10, 11, 12, 13};

int change_function(unsigned char *choice, int delta, int low, int high)
{
    int at = LAST_FUNCTION;
    while (at && order[at] != *choice)
        at--;
    int result = wrap(&at, clicks(delta), low, high);
    *choice = order[at];
    return result;
}
