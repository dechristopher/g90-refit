/* User define 3 to 7, head unit V1.81: what holding the MW, A/B, PRE, CMP and NB buttons does. Stock does nothing then. They switch or do
 * something, and the result is shown for 1.5 s, or open the settings of the notch filter. FUNC, then hold: the menu to choose it.
 *
 * FUNC, then a press of PRE or VM, which is nothing in stock either, can do the same things. As long as none is chosen, that opens the menu to choose
 * it. Later FUNC and holding VM does, and for PRE the menu of FUNC and holding PRE has both. */
#include "../direct.h"
#include "../define.h"
#include "../fm.h"
#include "../menu.h"
#include "../zoom.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define FLAGS (*(unsigned *)(SETTINGS + 0x24))
#define NOISE_BLANKER 0x10u
#define BREAK_IN 0x10000u                                     /* stock: QSK */
#define KEYS (*(unsigned *)(SETTINGS + 0x3c))                 /* bits 8 and 9: straight key, paddle, paddle the other way round */
#define MODE (SETTINGS[(SETTINGS[0x36] & 1) * 16 + 9])        /* 0 LSB 1 L-D 2 USB 3 U-D 4 CW 5 CWR 6 NFM 7 AM */
#define MODE_SEEN (*(unsigned char *)0x20000284)              /* by the main loop, which then draws it, and the filter icon, once more */
#define OFFSETS (*(unsigned *)(SETTINGS + RIT_WORD))
#define LAST_OFFSETS (*(unsigned *)0x20008860)                /* 0 after power-on; keyer-head makes room here */
#define BAND_CHECKED (*(unsigned *)0x200071cc)                /* the dial frequency that was last looked up in the band table */
#define ZOOM (*(unsigned char *)(SETTINGS + ZOOM_WORD))
#define LAST_ZOOM (OUR_BYTES[3])                              /* as in ZOOM, 0 = none yet; saved with the settings. Bit 7 is notch-head's */
#define OTHERS 0x80u
enum { ZOOM_5_KHZ = 10, FFT_SPAN = 4 };                       /* in span_hz[], in functions[] */
#define REDRAW (*(unsigned *)0x200071a4)
#define DRAW_MODE 4u                                          /* Break-In too */
#define DRAW_NB 0x20u
void draw_what_changed(void) AT(0x0800c171);                  /* the screen update of the main loop */
#define FUNC (*(volatile unsigned char *)0x200071a9)          /* FUNC has been pressed */
int func_key(int) AT(0x0800b111);                             /* 1 = toggle FUNC */

extern const struct setting filter_mode;                      /* filter-head */
void mode_chosen(int);                                        /* the filter mode has changed */
int notch_open(int button);                                   /* notch-head: its settings, or close them */
int notch_on_off(void);
int peak_on_off(void);                                        /* peak-head */
int peak_width(void);                                         /* the next one, if its popup is still there: 1 = it was */
int auto_tune(void);                                          /* autotune-head */
int noise_on_off(void);                                       /* noise-head */
int noise_amount(void);                                       /* the next one, if its popup is still there: 1 = it was */
int auto_notch(void);

static int say(const char *title, const char *text)
{
    draw_what_changed();                                      /* now, because the filter icon comes with a new mode, over the popup */
    return brief_popup(title, text);
}

static const char *flip(unsigned flag, unsigned draw)
{
    FLAGS ^= flag;
    REDRAW |= draw;
    return FLAGS & flag ? "ON" : "OFF";
}
static int break_in(void) { return say("BREAK-IN", flip(BREAK_IN, DRAW_MODE)); }
static int noise_blanker(void) { return say("NB", flip(NOISE_BLANKER, DRAW_NB)); }

static int filter(void)
{
    int n = filter_mode.now(0);
    n = n < filter_mode.last ? n + 1 : 0;
    filter_mode.choose(0, n);
    mode_chosen(0);
    return say("FILTER", filter_mode.name(0, n, 0));
}

static int sideband(void)                                     /* AM and FM have none */
{
    static const char names[][4] = {"LSB", "L-D", "USB", "U-D", "CW", "CWR", "NFM", "AM"};
    if (MODE < 6)
        MODE ^= MODE < 4 ? 2 : 1;
    MODE_SEEN = MODE;                                         /* its other work is for a change to or from a data mode */
    REDRAW |= DRAW_MODE;
    return say("MODE", MODE == 6 && CALLED_FM ? "FM" : names[MODE & 7]);
}

static int key_type(void)
{
    static const char names[][9] = {"STRAIGHT", "PADDLE L", "PADDLE R"};      /* as in the menu */
    unsigned type = KEYS >> 8 & 3;
    type = type < 2 ? type + 1 : 0;
    KEYS = (KEYS & ~0x300u) | type << 8;
    return say("KEY TYPE", names[type]);
}

static int offsets(void)                                      /* RIT and XIT to 0, then both back to what they were */
{
    unsigned now = OFFSETS;
    int on = (short)now || xit_of(now);
    if (on)
        LAST_OFFSETS = now;
    OFFSETS = on ? 0 : LAST_OFFSETS;
    BAND_CHECKED = 0;                                         /* look again, it may transmit on the other side of a band edge now */
    return say("RIT/XIT", OFFSETS ? "ON" : "OFF");
}

static int span_wide(void)                                    /* 48 kHz, then back to the last zoom */
{
    if (zoom_of(ZOOM)) {
        LAST_ZOOM = (unsigned char)((LAST_ZOOM == 255 ? 0 : LAST_ZOOM & OTHERS) | ZOOM);         /* 255: never saved */
        ZOOM = 0;
    } else {
        int last = zoom_of(LAST_ZOOM & ~OTHERS);
        ZOOM = (unsigned char)zoom_code(last ? last : ZOOM_5_KHZ);
    }
    return functions[FFT_SPAN].set(0);                        /* its popup */
}

static int notch(void) { return say("NOTCH", notch_on_off() ? "ON" : "OFF"); }

static const struct { const char *name; int (*press)(void); } switches[HELD_END] = {
    [HELD_BREAK_IN] = {"Break-In", break_in}, [HELD_FILTER_MODE] = {"Filter Mode", filter}, [HELD_NOISE_BLANKER] = {"Noise Blanker", noise_blanker},
    [HELD_SIDEBAND] = {"Sideband", sideband}, [HELD_KEY_TYPE] = {"Key Type", key_type}, [HELD_OFFSETS] = {"RIT/XIT", offsets},
    [HELD_SPAN_WIDE] = {"Span Wide", span_wide}, [HELD_NOTCH] = {"Notch", 0}, [HELD_NOTCH_ON_OFF] = {"Notch On/Off", notch},
    [HELD_PEAK] = {"Peak Filter", peak_on_off}, [HELD_AUTO_TUNE] = {"CW Auto Tune", auto_tune}, [HELD_DIGITAL_NR] = {"Digital NR", noise_on_off},
    [HELD_AUTO_NOTCH] = {"Auto Notch", auto_notch}, [HELD_CW_FOCUS] = {"CW Focus", 0}, [HELD_SPLIT] = {"Split", 0}, [HELD_DAYLIGHT] = {"Daylight", 0},
    [HELD_LOW_POWER] = {"Low Power", 0}, [HELD_FAVORITES] = {"Favorites", 0}};

/* Saved as in define.h. The 0 of an older version, or the 15 of a radio that never saved it, is what the button starts with. User define 3 to 7
 * are the buttons 1 to 5: MW, A/B, PRE, CMP and NB. */
static int chosen(int which)
{
    static const unsigned char first[] = {HELD_FILTER_MODE, HELD_BREAK_IN, HELD_SPAN_WIDE, HELD_PEAK, HELD_NOTCH};
    unsigned n = saved_choice(which + 2);
    if (n > NEAR_BUTTONS)
        n = 0;
    else if (n && !(LATEST->near_buttons >> (which - 1) & 1))
        n += NEAR_BUTTONS;
    return n && n < HELD_END ? (int)n : first[which - 1];
}

static int now(int which) { return chosen(which) - 1; }
static void choose(int which, int n)
{
    unsigned near = LATEST->near_buttons, bit = 1u << (which - 1);
    LATEST->near_buttons = ++n <= NEAR_BUTTONS ? near | bit : near & ~bit;
    save_choice(which + 2, (unsigned)(n <= NEAR_BUTTONS ? n : n - NEAR_BUTTONS));
}
static const char *name(int which, int n, char *room) { return (void)which, (void)room, switches[n + 1].name; }
#define BUTTON(which) {which, HELD_END - 2, now, choose, name, 0}
const struct setting button_settings[5] = {BUTTON(1), BUTTON(2), BUTTON(3), BUTTON(4), BUTTON(5)};

int button_press(int which)                                   /* a short press: 1 = it was for us */
{
    int does = which > 5 ? 0 : chosen(which);                 /* VM has none */
    return does == HELD_PEAK ? peak_width() : does == HELD_DIGITAL_NR && noise_amount();
}

__attribute__((weak)) int do_later_one(int does) { return (void)does, 0; }                    /* menu-head puts a branch here */
static int act(int does, int which)
{
    if (does >= HELD_CW_FOCUS)
        return do_later_one(does);
    int (*press)(void) = switches[does].press;
    return press ? press() : notch_open(which);               /* its settings listen to this button from now on */
}

int button(int which) { return FUNC ? define_menu(which + 2) : act(chosen(which), which); }    /* held for a second */

/* ---- FUNC, then PRE or VM ---- */

static int after_now(int which)
{
    unsigned n = which ? LATEST->after_vm : LATEST->after_pre;
    return n < HELD_END ? (int)n : 0;
}
static void choose_after(int which, int n)
{
    if (which)
        LATEST->after_vm = (unsigned)n & 31;
    else
        LATEST->after_pre = (unsigned)n & 31;
}
static const char *after_name(int which, int n, char *room) { return (void)which, (void)room, n ? switches[n].name : "Not set"; }
#define AFTER_FUNC(which) {which, HELD_END - 1, after_now, choose_after, after_name, 0}
const struct setting after_func[2] = {AFTER_FUNC(0), AFTER_FUNC(1)};

int func_and_button(int which)                                /* pressed */
{
    int does = after_now(which);
    if (!does)
        return define_menu(DEFINE_AFTER_FUNC + which);
    func_key(1);                                              /* it is used up */
    return act(does, which ? 6 : 3);
}

int func_and_vm_held(void)
{
    if (!FUNC)
        return 0;
    define_menu(DEFINE_AFTER_FUNC + 1);
    return 1;
}
