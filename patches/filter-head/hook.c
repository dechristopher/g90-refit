/* Simple filter mode, head unit V1.81.
 *
 * Stock has two fixed-width windows per mode group, BPF1 and BPF2; the passband is where they overlap, so changing the width
 * means sliding one against the other. In simple mode both windows are kept equal, and the filter knob sets WIDTH or CENTRE
 * directly. A press swaps between the two. The main unit is not involved: it is sent low and high edges in 50 Hz steps. */
#define SETTINGS ((unsigned char *)0x200057ec)                /* saved to flash */
#define SIMPLE (*(unsigned *)(SETTINGS + 0x5c))               /* unused by stock, which leaves it 0; never sent to the main unit */
#define PITCH ((int)(*(unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff))
#define MODE (SETTINGS[(SETTINGS[0x36] & 1) * 16 + 9])        /* 0 LSB 1 L-D 2 USB 3 U-D 4 CW 5 CWR 6 AM 7 NFM */
#define SELECTED (*(unsigned char *)0x200071a8)               /* filter knob is active */
#define POPUP (*(int *)0x200071b0)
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
static int fixed_centre(struct filter *f) { return f == CLASSES[NFM] || f == CLASSES[AM]; }

static int set(struct filter *f, int low, int high)          /* refuses anything outside the range the icon can show */
{
    int half = f->range / 2 - 50, floor = max(f->middle - half, 50 - (f == CLASSES[CW] ? PITCH / 50 * 50 : 0));
    if (fixed_centre(f)) {
        half = f == CLASSES[AM] ? 4500 : 3000;                /* never wider than stock */
        floor = -half;
    }
    if (low < floor || high > f->middle + half || high - low < 50)
        return 0;
    f->low1 = f->low2 = low;
    f->high1 = f->high2 = high;
    return 1;
}

static void merge(struct filter *f)                          /* keep the passband that the two windows gave */
{
    if (!set(f, max(f->low1, f->low2), min(f->high1, f->high2)))
        f->low2 = f->low1, f->high2 = f->high1;
}

/* Edges sit on a 50 Hz grid, so an odd number of steps cannot be symmetrical. Then the passband sits 25 Hz high, and the next
 * step in either direction puts the centre back, so turning the knob back and forth never moves it. */
static int centre_of(struct filter *f)
{
    int twice = f->low1 + f->high1, odd = ((f->high1 - f->low1) / 50) & 1;
    return (twice - (odd ? 50 : 0)) / 2;
}

static void step(struct filter *f, int up)
{
    int low = f->low1, high = f->high1, width = high - low, odd = (width / 50) & 1;
    if (fixed_centre(f)) {
        set(f, low - (up ? 50 : -50), high + (up ? 50 : -50));
    } else if (f->centre_selected) {
        set(f, low + (up ? 50 : -50), high + (up ? 50 : -50));
    } else if (width + up > 1000 && !odd) {                   /* 100 Hz steps above 1 kHz */
        set(f, low - (up ? 50 : -50), high + (up ? 50 : -50));
    } else if (up) {
        odd ? set(f, low - 50, high) : set(f, low, high + 50);
    } else {
        odd ? set(f, low, high - 50) : set(f, low + 50, high);
    }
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

void mode_chosen(int simple)                                  /* menu: also called when the value did not change */
{
    if (!simple)
        check_windows();
    for (int i = 0; simple && i < NCLASS; i++)
        merge(CLASSES[i]);
}

/* The system menu has no spare entry, so this is a copy with one more. Entries 1-9 and Version are the stock bytes. */
struct item {
    const char *name, *unit;
    const void *names;
    int type;
    void *value;
    int zero, low, high, initial;
    unsigned change, draw;
    void (*apply)(int);
    unsigned custom;
};
static const char *const mode_names[] = {"Stock", "Simple"};
#define STR(a) ((const char *)(a))
#define FN(a) ((void (*)(int))(a))
const struct item menu[11] = {
    {STR(0x08020974), 0, 0, 3, (void *)0x20007fe0, 0, 0, 2, 0, 0x080117dd, 0x08010581, FN(0x08010431), 0},
    {STR(0x08020984), 0, 0, 3, (void *)0x20007fe4, 0, 0, 4, 0, 0x080117dd, 0x08010581, FN(0x08010485), 0},
    {STR(0x08020990), 0, 0, 3, (void *)0x20007fe8, 0, 0, 4, 1, 0x080117dd, 0x08010581, FN(0x080104d9), 0},
    {STR(0x0802099c), STR(0x0802093c), 0, 0, (void *)0x2000800c, 0, 10, 100, 80, 0x080117a1, 0x08010581, FN(0x08013131), 0},
    {STR(0x080209a4), 0, 0, 0, (void *)0x20008014, 0, 0, 15, 8, 0x080117a1, 0x08010581, 0, 0},
    {STR(0x080209b4), 0, 0, 0, (void *)0x20008010, 0, 0, 15, 15, 0x080117a1, 0x08010581, 0, 0},
    {STR(0x080209c4), STR(0x080209d0), 0, 0, (void *)0x20008068, 0, -1000, 1000, 0, 0x080117a1, 0x08010581, 0, 0},
    {STR(0x080209d4), 0, (void *)0x20000338, 2, (void *)0x2000806c, 0, 0, 1, 0, 0x080117a1, 0x08010581, 0, 0},
    {STR(0x080209e8), 0, (void *)0x20000340, 2, (void *)0x20008070, 0, 0, 1, 1, 0x080117a1, 0x08010581, 0, 0},
    {"Filter Mode:", 0, mode_names, 2, &SIMPLE, 0, 0, 1, 0, 0x080117a1, 0x08010581, mode_chosen, 0},
    {STR(0x080209f8), 0, 0, 3, 0, 0, 0, 0, 0, 0, 0x080106b1, 0, 0},
};

/* Entry of the stock filter knob handler, 0x0800aba8. In stock mode, do the two instructions this replaced and go back. */
__attribute__((naked)) int filter_knob(int delta)
{
    __asm__("ldr r1, =0x20005848\n ldr r1, [r1]\n cbnz r1, 1f\n"
            "push {r4, r5, r6, lr}\n ldr r4, =0x200057ec\n ldr pc, =0x0800abad\n"
            "1: b simple_knob\n .ltorg");
}
