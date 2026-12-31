/* Two more filter modes, Simple and Edges, head unit V1.81.
 *
 * Stock has two fixed-width windows per mode group, BPF1 and BPF2; the passband is where they overlap, so changing the width
 * means sliding one against the other. In our modes both windows are kept equal, and the filter knob sets the passband directly: its
 * WIDTH or its CENTRE in Simple, its LOW or its HIGH end in Edges. A press swaps between the two. AM and FM only have a width.
 * The main unit is not involved: it is sent low and high edges in 50 Hz steps. */
#include "../direct.h"
#include "../menu.h"
#include "../filter.h"

#define SETTINGS ((unsigned char *)0x200057ec)                /* saved to flash */
#define FILTER_MODE (((struct filter_byte *)OUR_BYTES)->mode)
enum { STOCK, SIMPLE, EDGES, LAST_MODE = EDGES };
#define PITCH ((int)(*(unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff))
#define MODE (SETTINGS[(SETTINGS[0x36] & 1) * 16 + 9])        /* 0 LSB 1 L-D 2 USB 3 U-D 4 CW 5 CWR 6 NFM 7 AM */
#define SELECTED (*(unsigned char *)0x200071a8)               /* filter knob is active */
#define POPUP (*(int *)0x200071b0)
void popup(void *, const char *, const char *, ...) AT(0x08009a55);
#define TIMEOUT_MS (*(int *)0x200071bc)
#define POPUP_SHOWN (*(volatile unsigned char *)0x200071c6)
#define FUNC (*(volatile unsigned char *)0x200071a9)
#define ICON_CTX ((void *)0x20000224)

enum { SSB, DIGITAL, CW, AM, NFM };
enum { EDGES_FROM = 120, EDGES_LAST = 300 };                  /* steps of 50 Hz in the menu: -6000 to 9000 Hz */

struct filter *filter_for(int) AT(0x08008c05);
void draw_icon(void *, struct filter *, int) AT(0x08009b31);
void reset_windows(int, int) AT(0x08008cc9);                  /* mode, bit 0 = BPF1, bit 1 = BPF2 */
void check_windows(void) AT(0x08008db1);                      /* puts back stock windows wherever a width is not the stock one */
int format(char *, const char *, ...) AT(0x0801baed);

static int min(int a, int b) { return a < b ? a : b; }
static int max(int a, int b) { return a > b ? a : b; }
static int clamp(int v, int low, int high) { return max(low, min(v, high)); }
static int fixed_centre(const struct filter *f) { return f == CLASSES[NFM] || f == CLASSES[AM]; }

static int lowest(struct filter *f)                          /* the limits are what the icon can show, and 50 Hz audio */
{
    return max(f->middle - f->range / 2 + 50, 50 - (f == CLASSES[CW] ? PITCH / 50 * 50 : 0));
}
static int highest(struct filter *f) { return f->middle + f->range / 2 - 50; }
static int widest_half(struct filter *f) { return f == CLASSES[NFM] ? 4500 : 3000; }     /* AM and FM: never wider than stock */

static int place(struct filter *f, int low, int high)
{
    f->low1 = f->low2 = low;
    f->high1 = f->high2 = high;
    return 1;
}

static int set(struct filter *f, int low, int high)          /* refuses anything out of range */
{
    if (fixed_centre(f))
        return low == -high && high >= 50 && high <= widest_half(f) && place(f, low, high);
    return low >= lowest(f) && high <= highest(f) && high - low >= 50 && place(f, low, high);
}

/* Edges sit on a 50 Hz grid, so an odd number of steps cannot be symmetrical. Then the passband sits 25 Hz high, and the next
 * step in either direction puts the centre back, so turning the knob back and forth never moves it. */
static int middle_of(int low, int high) { return (low + high - ((high - low) / 50 & 1 ? 50 : 0)) / 2; }
static int centre_of(struct filter *f) { return middle_of(f->low1, f->high1); }

/* The centre stops when the passband reaches the edge of the range. A growing width pushes the centre along instead, up to the
 * whole range. What was wanted is kept here, so the centre goes back when there is room again. It is only believed while the
 * filter is the one it was made for, so it does not matter what this RAM holds at power-on. */
struct wish { struct filter *f; int low, high, width, centre; };
#define WISH ((struct wish *)0x20009800)                      /* unused: the heap starts at 0x20008948, the stack ends at 0x2000c000 */
_Static_assert(0x20009800 + sizeof(struct wish) <= (int)EDITING, "filter.h");
_Static_assert((int)EDITING + sizeof(struct editing) <= 0x20009820, "knob-head has the memory after it");

static struct wish *wish_for(struct filter *f)
{
    struct wish *w = WISH;
    if (w->f != f || w->low != f->low1 || w->high != f->high1) {
        w->f = f;
        w->width = f->high1 - f->low1;
        w->centre = centre_of(f);
    }
    return w;
}

static void grant(struct wish *w)
{
    int bottom = lowest(w->f), top = highest(w->f), width = clamp(w->width, 50, top - bottom);
    w->low = clamp(w->centre - width / 100 * 50, bottom, top - width);
    w->high = w->low + width;
    place(w->f, w->low, w->high);
}

static int selected(const struct filter *f)                   /* what the knob sets, and the label shows */
{
    return fixed_centre(f) ? WIDTH : (FILTER_MODE == EDGES ? LOW : WIDTH) + (f->second != 0);
}

static int passes(const struct filter *f, int what)          /* what the two windows leave open: its LOW, HIGH or WIDTH */
{
    int low = max(f->low1, f->low2), high = min(f->high1, f->high2);
    if (high - low < 50)
        low = f->low1, high = f->high1;
    return what == LOW ? low : what == HIGH ? high : high - low;
}

static void merge(struct filter *f)                          /* keep that passband, as far as possible */
{
    int low = passes(f, LOW), high = passes(f, HIGH);
    if (fixed_centre(f)) {
        high = clamp(high, 50, widest_half(f));
        place(f, -high, high);
    } else {
        place(f, low, high);
        grant(wish_for(f));
    }
}

static int by_100(int hz, int up) { return hz + up > 1000 && !(hz / 50 & 1); }                  /* 100 Hz steps above 1 kHz */

static void step(struct filter *f, int what, int up)
{
    int change = up ? 50 : -50, width = f->high1 - f->low1;
    if (fixed_centre(f)) {
        int half = clamp(f->high1 + change, 50, widest_half(f));
        place(f, -half, half);
        return;
    }
    if (what == CENTRE) {
        int low = clamp(f->low1 + change, lowest(f), highest(f) - width);
        place(f, low, low + width);
        return;
    }
    if (what == LOW || what == HIGH) {                        /* the other end stays. 50 Hz steps as long as the passband is narrow */
        int edge = what == LOW ? f->low1 : f->high1, wider = up == (what == HIGH);
        edge += by_100(edge, up) && width + wider > 1000 ? 2 * change : change;
        WISH->f = 0;                                          /* this is what is wanted now */
        if (what == LOW)
            place(f, clamp(edge, lowest(f), f->high1 - 50), f->high1);
        else
            place(f, f->low1, clamp(edge, f->low1 + 50, highest(f)));
        return;
    }
    struct wish *w = wish_for(f);
    w->width = clamp(width + (by_100(width, up) ? 2 : 1) * change, 50, highest(f) - lowest(f));
    grant(w);
}

int our_knob(int delta)
{
    struct filter *f = filter_for(MODE);
    if (delta == 0) {
        POPUP = 0;
        if (!SELECTED)
            SELECTED = 1;
        else
            f->second = !f->second;
    }
    if (fixed_centre(f))
        f->second = 0;
    for (int n = min(delta < 0 ? -delta : delta, 5); n > 0; n--)
        step(f, selected(f), delta > 0);
    TIMEOUT_MS = 30000;
    draw_icon(ICON_CTX, f, SELECTED);
    return 0;
}

int filter_step(int delta, int what)                          /* in either of our modes, and whatever the filter knob has selected */
{
    struct filter *f = filter_for(MODE);
    int mode = FILTER_MODE, second = f->second, fixed = fixed_centre(f);
    if (FILTER_MODE == STOCK) {                               /* its two windows have none of these */
        popup(ICON_CTX, "FILTER", "Stock");
        return 0;
    }
    if (fixed && what == HIGH)                                /* the high end is the width, twice */
        what = WIDTH;
    for (int n = min(delta < 0 ? -delta : delta, 5); n > 0 && !(fixed && what != WIDTH); n--)
        step(f, what, delta > 0);
    FILTER_MODE = what < LOW ? SIMPLE : EDGES;                /* for the label */
    f->second = (what == CENTRE || what == HIGH) && !fixed;
    draw_icon(ICON_CTX, f, 1);
    f->second = second;
    FILTER_MODE = (unsigned char)mode;
    return 0;
}

int icon_label(char *out, const char *stock_format, int width)
{
    struct filter *f = filter_for(MODE);
    int active = stock_format == (const char *)0x080201fc;    /* "> B%d" rather than "B%d" */
    int carrier = f == CLASSES[CW] ? PITCH : 0, low = f->low1 + carrier, high = f->high1 + carrier;             /* as you hear them */
    if (FILTER_MODE == STOCK)
        return format(out, stock_format, width);
    if (!active)
        return FILTER_MODE == EDGES && !fixed_centre(f) ? format(out, "%d-%d", low, high) : format(out, "W%d", width);
    switch (selected(f)) {
    case CENTRE:
        return format(out, "> C%d", centre_of(f) + carrier);
    case LOW:
        return format(out, "> L%d", low);
    case HIGH:
        return format(out, "> H%d", high);
    }
    return format(out, "> W%d", width);
}

void reset_filter(int mode, int which) { reset_windows(mode, FILTER_MODE ? 3 : which); }

void load_filters(void)                                       /* at power-on, after the settings are read from flash */
{
    int saved[NCLASS][2];
    EDITING->on = EDITING->again = 0;
    if (FILTER_MODE > LAST_MODE)
        OUR_BYTES[0] = STOCK;                                 /* nor is the rest of it to be trusted */
    for (int i = 0; i < NCLASS; i++) {
        saved[i][0] = max(CLASSES[i]->low1, CLASSES[i]->low2);
        saved[i][1] = min(CLASSES[i]->high1, CLASSES[i]->high2);
    }
    check_windows();
    for (int i = 0; FILTER_MODE && i < NCLASS; i++) {
        int low = saved[i][0], high = saved[i][1];
        if (low < -6000 || high > 6000 || low % 50 || high % 50 || (fixed_centre(CLASSES[i]) && low != -high) ||
            !set(CLASSES[i], low, high))
            merge(CLASSES[i]);
    }
}

void refit(void)                                              /* the CW tone has changed, and the lower limit with it */
{
    if (FILTER_MODE)
        merge(CLASSES[CW]);
}

/* End of the stock CW tone handler, 0x0800b6c6: "str r3,[r5,#0x50]", then return 0. */
__attribute__((naked)) void tone_changed(void)
{
    __asm__("str r3, [r5, #0x50]\n bl refit\n movs r0, #0\n add sp, #0xc\n pop {r4, r5, pc}");
}

void mode_chosen(int word)
{
    (void)word;
    if (!FILTER_MODE)
        check_windows();
    for (int i = 0; FILTER_MODE && i < NCLASS; i++)
        merge(CLASSES[i]);
}

static int mode_now(int which) { return (void)which, FILTER_MODE > LAST_MODE ? STOCK : FILTER_MODE; }
static void choose_mode(int which, int n) { FILTER_MODE = (unsigned char)((void)which, n); }   /* menu-head calls mode_chosen() if it is saved */
static const char *mode_name(int which, int n, char *room)
{
    static const char names[][7] = {"Stock", "Simple", "Edges"};
    return (void)which, (void)room, names[n];
}
const struct setting filter_mode = {0, LAST_MODE, mode_now, choose_mode, mode_name, 0};

/* ---- the passband itself in the system menu, in steps of 50 Hz ---- */

const char *no_filter(int what)                               /* 26 letters at most */
{
    if (FILTER_MODE == STOCK)
        return "Not with Filter Mode Stock";
    return what != WIDTH && fixed_centre(filter_for(MODE)) ? "AM, FM: only Filter Width" : 0;
}

static int hz_of(struct filter *f, int what)                  /* from the carrier, but what is heard is higher by the pitch in CW */
{
    return what == CENTRE ? middle_of(passes(f, LOW), passes(f, HIGH)) : passes(f, what);     /* the windows of Stock may not be merged yet */
}
static int passband_now(int what) { return clamp(hz_of(filter_for(MODE), what) / 50 + EDGES_FROM, 0, EDGES_LAST); }
static void choose_passband(int what, int n)
{
    struct filter *f = filter_for(MODE);
    int hz = 50 * (n - EDGES_FROM), was = hz_of(f, what), width = f->high1 - f->low1, low;
    if (no_filter(what) || hz == was)
        return;
    if (fixed_centre(f)) {
        int half = clamp((hz + (hz > was ? 50 : 0)) / 100 * 50, 50, widest_half(f));
        place(f, -half, half);
    } else if (what == WIDTH) {
        struct wish *w = wish_for(f);
        w->width = clamp(hz, 50, highest(f) - lowest(f));
        grant(w);
    } else if (what == CENTRE) {
        low = clamp(f->low1 + hz - was, lowest(f), highest(f) - width);
        place(f, low, low + width);
    } else {
        WISH->f = 0;                                          /* this is what is wanted now */
        if (what == LOW)
            place(f, clamp(hz, lowest(f), f->high1 - 50), f->high1);
        else
            place(f, f->low1, clamp(hz, f->low1 + 50, highest(f)));
    }
}
static const char *passband_name(int what, int n, char *room)                  /* Hz, but there is no room for that beside the name */
{
    struct filter *f = filter_for(MODE);
    if (no_filter(what))
        format(room, "---");
    else
        format(room, "%d", 50 * (n - EDGES_FROM) + (what != WIDTH && f == CLASSES[CW] ? PITCH : 0));
    return room;
}
#define PASSBAND(what) {what, EDGES_LAST, passband_now, choose_passband, passband_name, 0}
const struct setting filter_settings[4] = {PASSBAND(WIDTH), PASSBAND(CENTRE), PASSBAND(LOW), PASSBAND(HIGH)};

/* ---- how long the knob is for the filter ---- */

/* Stock takes it away with every small window that closes, whatever that was for and up to 15 s after it was needed, and with FUNC. The next click
 * is for User define then: the radio jumps by 100 kHz. Here only holding the knob does that. */
void edits_filter(void) { EDITING->on = EDITING_ON; }

void keep_filter_knob(void)                                   /* vfo-head, every pass of the main loop */
{
    if (EDITING->on != EDITING_ON || SELECTED)
        return;
    SELECTED = 1;
    if (POPUP_SHOWN)                                          /* that window is over the icon, and stock draws the icon when it closes */
        return;
    EDITING->again = 1;
    draw_icon(ICON_CTX, filter_for(MODE), 1);
    EDITING->again = 0;
}

__attribute__((weak)) int its_function_ends(void) { return 0; }                /* notch-head puts a branch here. 1 = there was something to end */
__attribute__((used)) static int stop_editing(void)           /* the knob is held: 0 = stock goes on, with User define or the menu for it */
{
    EDITING->on = 0;
    if (FUNC)                                                 /* that is for the menu */
        SELECTED = 0;
    return !FUNC && !SELECTED && its_function_ends();
}
__attribute__((naked)) void filter_knob_held(void)            /* 0x0800bf50: push {r4,lr}; ldr r4,[pc] */
{
    __asm__("push {r4, lr}\n bl stop_editing\n cbnz r0, 1f\n ldr r4, =0x200071a8\n ldr pc, =0x0800bf55\n 1: movs r0, #0\n pop {r4, pc}\n .ltorg");
}

/* Entry of the stock filter knob handler, 0x0800aba8. In stock mode, do the two instructions this replaced and go back. */
__attribute__((naked)) int filter_knob(int delta)
{
    __asm__("push {r0, lr}\n bl edits_filter\n pop.w {r0, lr}\n ldr r1, =0x20005848\n ldrb r1, [r1]\n lsls r1, r1, #30\n cbnz r1, 1f\n"
            "push {r4, r5, r6, lr}\n ldr r4, =0x200057ec\n ldr pc, =0x0800abad\n"
            "1: b our_knob\n .ltorg");
}
