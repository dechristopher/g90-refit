/* Simple filter mode, head unit V1.81.
 *
 * Stock has two fixed-width windows per mode group, BPF1 and BPF2; the passband is where they overlap, so changing the width
 * means sliding one against the other. In simple mode both windows are kept equal, and the filter knob sets WIDTH or CENTRE
 * directly. A press swaps between the two. The main unit is not involved: it is sent low and high edges in 50 Hz steps. */
#include "../menu.h"

#define SETTINGS ((unsigned char *)0x200057ec)                /* saved to flash */
#define SIMPLE (OUR_BYTES[0])
#define PITCH ((int)(*(unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff))
#define MODE (SETTINGS[(SETTINGS[0x36] & 1) * 16 + 9])        /* 0 LSB 1 L-D 2 USB 3 U-D 4 CW 5 CWR 6 AM 7 NFM */
#define SELECTED (*(unsigned char *)0x200071a8)               /* filter knob is active */
#define POPUP (*(int *)0x200071b0)
#define popup ((void (*)(void *, const char *, const char *, ...))0x08009a55)
#define TIMEOUT_MS (*(int *)0x200071bc)
#define ICON_CTX ((void *)0x20000224)

struct filter { int centre_selected, middle, range, low1, high1, low2, high2; };   /* first field: BPF2 selected in stock */
#define CLASSES ((struct filter **)0x20000014)                /* SSB, digital, CW, NFM, AM */
enum { SSB, DIGITAL, CW, NFM, AM, NCLASS };

#define filter_for ((struct filter *(*)(int))0x08008c05)
#define draw_icon ((void (*)(void *, struct filter *, int))0x08009b31)
#define reset_windows ((void (*)(int, int))0x08008cc9)        /* mode, bit 0 = BPF1, bit 1 = BPF2 */
#define check_windows ((void (*)(void))0x08008db1)            /* puts back stock windows wherever a width is not the stock one */
#define format ((int (*)(char *, const char *, ...))0x0801baed)

static int min(int a, int b) { return a < b ? a : b; }
static int max(int a, int b) { return a > b ? a : b; }
static int clamp(int v, int low, int high) { return max(low, min(v, high)); }
static int fixed_centre(struct filter *f) { return f == CLASSES[NFM] || f == CLASSES[AM]; }

static int lowest(struct filter *f)                          /* the limits are what the icon can show, and 50 Hz audio */
{
    return max(f->middle - f->range / 2 + 50, 50 - (f == CLASSES[CW] ? PITCH / 50 * 50 : 0));
}
static int highest(struct filter *f) { return f->middle + f->range / 2 - 50; }
static int widest_half(struct filter *f) { return f == CLASSES[AM] ? 4500 : 3000; }     /* AM and FM: never wider than stock */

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
static int centre_of(struct filter *f)
{
    int twice = f->low1 + f->high1, odd = ((f->high1 - f->low1) / 50) & 1;
    return (twice - (odd ? 50 : 0)) / 2;
}

/* The centre stops when the passband reaches the edge of the range. A growing width pushes the centre along instead, up to the
 * whole range. What was wanted is kept here, so the centre goes back when there is room again. It is only believed while the
 * filter is the one it was made for, so it does not matter what this RAM holds at power-on. */
struct wish { struct filter *f; int low, high, width, centre; };
#define WISH ((struct wish *)0x20009800)                      /* unused: the heap starts at 0x20008878, the stack ends at 0x2000c000 */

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

static void merge(struct filter *f)                          /* keep the passband that the two windows gave, as far as possible */
{
    int low = max(f->low1, f->low2), high = min(f->high1, f->high2);
    if (high - low < 50)
        low = f->low1, high = f->high1;
    if (fixed_centre(f)) {
        high = clamp(high, 50, widest_half(f));
        place(f, -high, high);
    } else {
        place(f, low, high);
        grant(wish_for(f));
    }
}

static void step(struct filter *f, int up)
{
    int change = up ? 50 : -50, width = f->high1 - f->low1;
    if (fixed_centre(f)) {
        int half = clamp(f->high1 + change, 50, widest_half(f));
        place(f, -half, half);
        return;
    }
    if (f->centre_selected) {
        int low = clamp(f->low1 + change, lowest(f), highest(f) - width);
        place(f, low, low + width);
        return;
    }
    struct wish *w = wish_for(f);                             /* 100 Hz steps above 1 kHz */
    w->width = clamp(width + (width + up > 1000 && !(width / 50 & 1) ? 2 : 1) * change, 50, highest(f) - lowest(f));
    grant(w);
}

int simple_knob(int delta)
{
    struct filter *f = filter_for(MODE);
    if (delta == 0) {
        POPUP = 0;
        if (!SELECTED)
            SELECTED = 1;
        else
            f->centre_selected = !f->centre_selected;
    }
    if (fixed_centre(f))
        f->centre_selected = 0;
    for (int n = min(delta < 0 ? -delta : delta, 5); n > 0; n--)
        step(f, delta > 0);
    TIMEOUT_MS = 30000;
    draw_icon(ICON_CTX, f, SELECTED);
    return 0;
}

int filter_step(int delta, int centre)                        /* for define-head: width or centre, whichever the filter knob has selected */
{
    struct filter *f = filter_for(MODE);
    int selected = f->centre_selected;
    if (!SIMPLE) {                                            /* stock's two windows have neither */
        popup(ICON_CTX, "FILTER", "Stock");
        return 0;
    }
    f->centre_selected = centre && !fixed_centre(f);
    for (int n = min(delta < 0 ? -delta : delta, 5); n > 0 && f->centre_selected == centre; n--)
        step(f, delta > 0);
    draw_icon(ICON_CTX, f, 1);
    f->centre_selected = selected;
    return 0;
}

int icon_label(char *out, const char *stock_format, int width)
{
    struct filter *f = filter_for(MODE);
    int selected = stock_format == (const char *)0x080201fc;  /* "> B%d" rather than "B%d" */
    if (!SIMPLE)
        return format(out, stock_format, width);
    if (selected && f->centre_selected)
        return format(out, "> C%d", centre_of(f) + (f == CLASSES[CW] ? PITCH : 0));
    return format(out, selected ? "> W%d" : "W%d", width);
}

void reset_filter(int mode, int which) { reset_windows(mode, SIMPLE ? 3 : which); }

void load_filters(void)                                       /* at power-on, after the settings are read from flash */
{
    int saved[NCLASS][2];
    if (SIMPLE > 1)
        SIMPLE = 0;
    for (int i = 0; i < NCLASS; i++) {
        saved[i][0] = max(CLASSES[i]->low1, CLASSES[i]->low2);
        saved[i][1] = min(CLASSES[i]->high1, CLASSES[i]->high2);
    }
    check_windows();
    for (int i = 0; SIMPLE && i < NCLASS; i++) {
        int low = saved[i][0], high = saved[i][1];
        if (low < -6000 || high > 6000 || low % 50 || high % 50 || (fixed_centre(CLASSES[i]) && low != -high) ||
            !set(CLASSES[i], low, high))
            merge(CLASSES[i]);
    }
}

void refit(void)                                              /* the CW tone has changed, and the lower limit with it */
{
    if (SIMPLE)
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
    if (!SIMPLE)
        check_windows();
    for (int i = 0; SIMPLE && i < NCLASS; i++)
        merge(CLASSES[i]);
}

static int mode_now(int which) { return (void)which, SIMPLE != 0; }
static void choose_mode(int which, int n) { SIMPLE = (unsigned char)((void)which, n); }        /* menu-head calls mode_chosen() if it is saved */
static const char *mode_name(int which, int n, char *room) { return (void)which, (void)room, n ? "Simple" : "Stock"; }
const struct setting filter_mode = {0, 1, mode_now, choose_mode, mode_name, 0};

/* Entry of the stock filter knob handler, 0x0800aba8. In stock mode, do the two instructions this replaced and go back. */
__attribute__((naked)) int filter_knob(int delta)
{
    __asm__("ldr r1, =0x20005848\n ldrb r1, [r1]\n cbnz r1, 1f\n"
            "push {r4, r5, r6, lr}\n ldr r4, =0x200057ec\n ldr pc, =0x0800abad\n"
            "1: b simple_knob\n .ltorg");
}
