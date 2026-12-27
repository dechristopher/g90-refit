/* More functions for "User define", head unit V1.81. With stock's, the dial also sets the value for the next 30 s. With ours it goes on
 * tuning, unless it was setting the same thing already, and the popup is gone after 3 s. */
#include "../define.h"
#include "../filter.h"
#include "../zoom.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define OFFSETS (*(unsigned *)(SETTINGS + RIT_WORD))
#define FLAGS (*(unsigned *)(SETTINGS + 0x24))
#define MEMORY 0x40u                                          /* a memory is selected: stock does not let the dial move it */
#define TONE (*(unsigned *)(SETTINGS + 0x50))                 /* bits 4-15: CW tone in Hz */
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
void show_cw_volume(void);                                    /* cwvolume-head */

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
/* As many steps as clicks. dial-head puts a branch here; weak, so that the call stays. */
__attribute__((naked, weak)) int dial_speed(__attribute__((unused)) int clicks) { __asm__("nop\n bx lr"); }

int dial_turned(int delta, int ms, int *left, int (*function)(int))
{
    if (DIAL_FUNCTION || !POPUP_SHOWN || *left > 3000)
        *left = ms;
    return function(DIAL_FUNCTION ? delta : dial_speed(delta));
}

int brief_popup(const char *title, const char *text)
{
    struct before b = before();
    popup(POPUP_CTX, title, text);
    return shown(b, TUNING);
}

int move_dial(int hz)                                         /* autotune-head uses it too */
{
    if (hz && !(FLAGS & MEMORY)) {
        tune(hz);
        REDRAW |= DRAW_FREQUENCY;
    }
    return 0;
}
static int by_100k(int delta) { return move_dial(delta * 100000); }
static int by_10k(int delta) { return move_dial(delta * 10000); }
static int by_1k(int delta) { return move_dial(delta * 1000); }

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

static int filter(int delta, int what)
{
    struct before b = before();
    filter_step(delta, what);
    return shown(b, TUNING);
}
static int width(int delta) { return filter(delta, WIDTH); }
static int centre(int delta) { return filter(delta, CENTRE); }
static int low_edge(int delta) { return filter(delta, LOW); }
static int high_edge(int delta) { return filter(delta, HIGH); }

static int cw(int delta, int page)
{
    struct before b = before();
    CW_PAGE = (unsigned char)page;
    if (delta)
        stock_cw(delta);
    else if (page)
        popup(POPUP_CTX, "CW Tone", "%d", TONE >> 4 & 0xfff);
    else
        show_cw_volume();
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
    {"Filter Low", low_edge, 0},
    {"Filter High", high_edge, 0},
};

/* ---- the menu ---- */

/* The saved numbers stay what they were, so the menu has its own order: the frequency steps together, then the receiver, then the rest. */
static const unsigned char order[LAST_FUNCTION + 1] = {0, 6, 7, 8, 9, 10, 11, 14, 15, 1, 2, 5, 4, 3, 12, 13};

static int function_now(int define)
{
    unsigned choice = define == 1 ? filter_knob_choice() : volume_knob_choice();
    int n = LAST_FUNCTION;
    while (n && order[n] != choice)
        n--;
    return n;
}
static void choose_function(int define, int n)
{
    unsigned to = order[n], other = FILTER_KNOB > 31 ? 0 : FILTER_KNOB & 16;
    if (define == 1) {
        FILTER_KNOB = other | to;
    } else {
        FILTER_KNOB = filter_knob_choice() | (to == 15 ? 16 : 0);
        save_choice(2, to == 15 ? 14 : to);
    }
}

/* Main loop, the filter knob has turned: replaces "ldr r3,[r3,#0x14]; cmp r3,#5", and above the last one stock does nothing. r2 is the
 * number of steps. */
__attribute__((naked)) void filter_knob_function(void)
{
    __asm__("ldr r3, [r3, #0x14]\n cmp r3, #31\n it ls\n andls r3, r3, #15\n cmp r3, #15\n bx lr");
}
static const char *function_name(int define, int n, char *room) { return (void)define, (void)room, functions[order[n]].name; }
const struct setting knob_settings[2] = {{1, LAST_FUNCTION, function_now, choose_function, function_name, 0},
                                         {2, LAST_FUNCTION, function_now, choose_function, function_name, 0}};

__attribute__((weak)) int define_menu(int define) { return (void)define, 0; }                   /* menu-head puts a branch here */
