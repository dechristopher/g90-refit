/* User define 3 to 7, head unit V1.81: what holding the MW, A/B, PRE, CMP and NB buttons does. Stock does nothing then. They switch
 * something, and the new state is shown for 3 s, or open the settings of the notch filter. FUNC, then hold: the menu to choose it. */
#include "../define.h"
#include "../menu.h"
#include "../zoom.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define FLAGS (*(unsigned *)(SETTINGS + 0x24))
#define NOISE_BLANKER 0x10u
#define QSK 0x10000u
#define KEYS (*(unsigned *)(SETTINGS + 0x3c))                 /* bits 8 and 9: straight key, paddle, paddle the other way round */
#define MODE (SETTINGS[(SETTINGS[0x36] & 1) * 16 + 9])        /* 0 LSB 1 L-D 2 USB 3 U-D 4 CW 5 CWR 6 AM 7 NFM */
#define MODE_SEEN (*(unsigned char *)0x20000284)              /* by the main loop, which then draws it, and the filter icon, once more */
#define SIMPLE (OUR_BYTES[0])                                 /* filter-head */
#define OFFSETS (*(unsigned *)(SETTINGS + RIT_WORD))
#define LAST_OFFSETS (*(unsigned *)0x20008860)                /* 0 after power-on; keyer-head makes room here */
#define BAND_CHECKED (*(unsigned *)0x200071cc)                /* the dial frequency that was last looked up in the band table */
#define ZOOM (*(unsigned *)(SETTINGS + ZOOM_WORD))
#define LAST_ZOOM (OUR_BYTES[3])                              /* 0 = none yet; saved with the settings. Bit 7 is notch-head's */
#define OTHERS 0x80u
enum { ZOOM_5_KHZ = 25, FFT_SPAN = 4 };                       /* in span_hz[], in functions[] */
#define REDRAW (*(unsigned *)0x200071a4)
#define DRAW_MODE 4u                                          /* QSK too */
#define DRAW_NB 0x20u
#define draw_what_changed ((void (*)(void))0x0800c171)        /* the screen update of the main loop */
#define FUNC (*(volatile unsigned char *)0x200071a9)          /* FUNC has been pressed */

void mode_chosen(int);                                        /* filter-head: the filter mode has changed */
int notch_open(int button);                                   /* notch-head: its settings, or close them */
int notch_on_off(void);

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
static int qsk(void) { return say("QSK", flip(QSK, DRAW_MODE)); }
static int noise_blanker(void) { return say("NB", flip(NOISE_BLANKER, DRAW_NB)); }

static int filter(void)
{
    SIMPLE = !SIMPLE;
    mode_chosen(0);
    return say("FILTER", SIMPLE ? "Simple" : "Stock");
}

static int sideband(void)                                     /* AM and FM have none */
{
    static const char names[][4] = {"LSB", "L-D", "USB", "U-D", "CW", "CWR", "AM", "NFM"};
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
    if (ZOOM - 1 < ZOOMS - 1u) {
        LAST_ZOOM = (unsigned char)((LAST_ZOOM == 255 ? 0 : LAST_ZOOM & OTHERS) | ZOOM);         /* 255: never saved */
        ZOOM = 0;
    } else {
        unsigned last = LAST_ZOOM & ~OTHERS;
        ZOOM = last - 1 < ZOOMS - 1u ? last : ZOOM_5_KHZ;
    }
    return functions[FFT_SPAN].set(0);                        /* its popup */
}

static int notch(void) { return say("NOTCH", notch_on_off() ? "ON" : "OFF"); }

static const struct { const char *name; int (*press)(void); } switches[] = {                      /* new ones go last: their numbers are saved */
    {"QSK", qsk}, {"Filter Mode", filter}, {"Noise Blanker", noise_blanker}, {"Sideband", sideband}, {"Key Type", key_type},
    {"RIT/XIT", offsets}, {"Span Wide", span_wide}, {"Notch", 0}, {"Notch On/Off", notch}};
enum { QSK_ON_OFF, FILTER_MODE, RIT_XIT = 5, SPAN_WIDE, NOTCH_SETTINGS, LAST = sizeof switches / sizeof *switches - 1 };

/* Saved as 1 to 9. Anything else, such as the 0 of an older version or the 15 of a radio that never saved it, is what the button starts
 * with. User define 3 to 7 are the buttons 1 to 5: MW, A/B, PRE, CMP and NB. */
static int chosen(int which)
{
    static const unsigned char first[] = {FILTER_MODE, QSK_ON_OFF, SPAN_WIDE, RIT_XIT, NOTCH_SETTINGS};
    unsigned n = saved_choice(which + 2) - 1u;
    return n <= LAST ? (int)n : first[which - 1];
}

/* All five menus share these. The menu gives change() the address in its item, and draw() the title, "User define 3:". */
static int change(unsigned char *word, int delta, int low, int high)
{
    int which = word - CHOICES + 1, n = chosen(which), result = wrap(&n, clicks(delta), low, high);
    save_choice(which + 2, (unsigned)n + 1);
    return result;
}
static void draw(const char *name, const char *number, const char *unit, int cursor)
{
    const char *end = name;
    (void)number, (void)unit, (void)cursor;
    while (*end)
        end++;
    draw_line(name, switches[chosen(end[-2] - '0' - 2)].name, 0, -1);
}
#define MENU(n) {"User define " #n ":", 0, 0, 0, CHOICES + n - 3, 0, 0, LAST, 0, change, draw, 0, 0}
static const struct item menus[] = {MENU(3), MENU(4), MENU(5), MENU(6), MENU(7)};

int button(int which)                                         /* held for a second */
{
    if (FUNC) {
        open_menu(&menus[which - 1]);
        return 0;
    }
    int (*press)(void) = switches[chosen(which)].press;
    return press ? press() : notch_open(which);               /* its settings listen to this button from now on */
}
