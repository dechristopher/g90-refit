/* User define 3 to 7, head unit V1.81: what holding the MW, A/B, PRE, CMP and NB buttons does. Stock does nothing then. They switch or do
 * something, and the result is shown for 3 s, or open the settings of the notch filter. FUNC, then hold: the menu to choose it. */
#include "../direct.h"
#include "../define.h"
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
static int break_in(void) { return say("Break-In", flip(BREAK_IN, DRAW_MODE)); }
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
    return say("MODE", names[MODE & 7]);
}

static int key_type(void)
{
    static const char names[][7] = {"MAN", "AUTO-L", "AUTO-R"};               /* as stock calls them */
    unsigned type = KEYS >> 8 & 3;
    type = type < 2 ? type + 1 : 0;
    KEYS = (KEYS & ~0x300u) | type << 8;
    return say("KEY", names[type]);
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
    [HELD_AUTO_NOTCH] = {"Auto Notch", auto_notch}};

/* Saved as 1 to 13. Anything else, such as the 0 of an older version or the 15 of a radio that never saved it, is what the button starts
 * with. User define 3 to 7 are the buttons 1 to 5: MW, A/B, PRE, CMP and NB. */
static int chosen(int which)
{
    static const unsigned char first[] = {HELD_FILTER_MODE, HELD_BREAK_IN, HELD_SPAN_WIDE, HELD_PEAK, HELD_NOTCH};
    unsigned n = saved_choice(which + 2);
    return n && n < HELD_END ? (int)n : first[which - 1];
}

static int now(int which) { return chosen(which) - 1; }
static void choose(int which, int n) { save_choice(which + 2, (unsigned)n + 1); }
static const char *name(int which, int n, char *room) { return (void)which, (void)room, switches[n + 1].name; }
#define BUTTON(which) {which, HELD_END - 2, now, choose, name, 0}
const struct setting button_settings[5] = {BUTTON(1), BUTTON(2), BUTTON(3), BUTTON(4), BUTTON(5)};

int button_press(int which)                                   /* a short press: 1 = it was for us */
{
    int does = chosen(which);
    return does == HELD_PEAK ? peak_width() : does == HELD_DIGITAL_NR && noise_amount();
}

int button(int which)                                         /* held for a second */
{
    if (FUNC)
        return define_menu(which + 2);
    int (*press)(void) = switches[chosen(which)].press;
    return press ? press() : notch_open(which);               /* its settings listen to this button from now on */
}
