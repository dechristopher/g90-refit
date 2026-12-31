/* More functions for "User define", head unit V1.81. With stock's, the dial also sets the value for the next 15 s. With ours it goes on
 * tuning, unless it was setting the same thing already, and the popup is gone after 1.5 s. */
#include "../direct.h"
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
#define POPUP_MS (*(volatile int *)0x200071bc)                /* really in half ms */

void popup(void *, const char *, const char *, ...) AT(0x08009a55);
#define POPUP_CTX ((void *)0x20000224)
int tune(int) AT(0x08008b31);                                 /* change in Hz */
int stock_span(int) AT(0x0800ad95);
int stock_cw(int) AT(0x0800b615);
#define CW_PAGE (*(unsigned char *)0x20006d1e)                /* what stock_cw sets: 0 = volume, 1 = tone */
int stock_microphone(int) AT(0x0800b419);
#define MICROPHONE_PAGE (*(unsigned char *)0x20006d2a)        /* 0 = its gain, 1 = microphone or line */

enum { TUNING = 0, RIT = 3, MICROPHONE = 5, CW = 9, XIT = 13, NOTCH_DIAL };    /* DIAL_FUNCTION */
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
    POPUP_MS = same ? 30000 : b.ms > 3000 ? b.ms : 3000;      /* more than 1.5 s left: the volume knob has 15 */
    POPUP_SHOWN = 1;
    return 0;
}

/* Stock gives any popup another 15 s when the dial turns, because it is for what the dial sets. Not one that only shows something. */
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
        popup(POPUP_CTX, "CW TONE", "%d", TONE >> 4 & 0xfff);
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

static int mic_gain(int delta)
{
    struct before b = before();
    MICROPHONE_PAGE = 0;
    stock_microphone(delta);
    return shown(b, MICROPHONE);
}

__attribute__((weak)) int pitch_of_notch(int delta) { return (void)delta, 0; }                /* notch-head puts a branch here */
static int notch_pitch(int delta)
{
    struct before b = before();
    pitch_of_notch(delta);
    return shown(b, NOTCH_DIAL);
}

const struct function functions[LAST_FUNCTION + 1] = {
    {"Freq 100 kHz", by_100k, "100 kHz"},
    {"Squelch", (int (*)(int))0x0800b2a5, 0},
    {"Power", (int (*)(int))0x0800b519, 0},
    {"Speed", (int (*)(int))0x0800aaf1, 0},
    {"Span", span, 0},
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
    [NOTCH_PITCH_FUNCTION] = {"Notch Pitch", notch_pitch, 0},
    {"Mic Gain", mic_gain, 0},
};

/* ---- the menu ---- */

/* The saved numbers stay what they were, so the menu has its own order: the frequency steps together, then the receiver, then the rest. */
static const unsigned char order[LAST_FUNCTION + 1] = {0, 6, 7, 8, 9, 10, 11, 14, 15, 16, 1, 2, 5, 4, 3, 12, 13, 17};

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
    unsigned to = order[n], word = FILTER_KNOB > 31 ? 0 : FILTER_KNOB, bit = 1u << (define - 1), near = LATEST->near_knobs;
    LATEST->near_knobs = to < NEAR_FUNCTIONS ? near | bit : near & ~bit;
    if (define == 1) {
        FILTER_KNOB = (word & 16) | (to & 15);
    } else {
        FILTER_KNOB = (word & 15) | (to == 15 ? 16 : 0);
        save_choice(2, to == 15 ? 14 : to & 15);
    }
}

/* Main loop, the filter knob has turned: replaces "ldr r3,[r3,#0x14]; cmp r3,#5", and above the last one stock does nothing. r0 is the
 * number of steps, and r2 is 0. */
unsigned on_the_filter_knob(void) { return FILTER_KNOB > 31 ? LAST_FUNCTION + 1 : filter_knob_choice(); }
__attribute__((naked)) void filter_knob_function(void)
{
    __asm__("push {r0, r1, r2, lr}\n bl on_the_filter_knob\n mov r3, r0\n pop {r0, r1, r2, lr}\n cmp r3, %0\n bx lr" : : "i"(LAST_FUNCTION));
}
static const char *function_name(int define, int n, char *room) { return (void)define, (void)room, functions[order[n]].name; }
const struct setting knob_settings[2] = {{1, LAST_FUNCTION, function_now, choose_function, function_name, 0},
                                         {2, LAST_FUNCTION, function_now, choose_function, function_name, 0}};

__attribute__((weak)) int define_menu(int define) { return (void)define, 0; }                   /* menu-head puts a branch here */
