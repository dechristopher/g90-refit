/* Notch filter, head unit V1.81: its settings, where it is, and how it looks on the scope. notch-main filters.
 *
 * The settings work like stock's for the noise blanker. A held button (button-head) opens them, the dial changes one, a press of the
 * same button goes on to the next, and after the last one they close. So does holding it again, or 30 s without a turn.
 *
 * It normally follows a carrier: it stays on one frequency, and its pitch changes with the dial, RIT, the mode and the CW tone. Or it
 * stays at one pitch. In AM and FM it always does, because there the pitch of a whistle does not depend on the dial. */
#include "../menu.h"
#include "../notch.h"
#include "../zoom.h"

#define SETTINGS ((const unsigned char *)0x200057ec)
#define FRAME_OUT ((const unsigned char *)0x20007604)         /* the copy that is sent */
#define WIDTHS (OUR_BYTES[2])                                 /* saved: bits 4-5 CW, 6-7 other modes; notch_hz[], XOR the default */
#define FIXED (OUR_BYTES[3])                                  /* saved: bit 7 = stay at one pitch */
#define FIXED_BIT 0x80
enum { CW_WIDTH = 1, OTHER_WIDTH = 2 };                       /* the defaults, 100 and 200 Hz */

#define DIAL_FUNCTION (*(int *)0x200071b0)                    /* 0 = tuning */
#define DIAL_MS (*(int *)0x200071bc)                          /* until it goes back to tuning */
#define popup ((void (*)(void *, const char *, const char *, ...))0x08009a55)
#define POPUP_CTX ((void *)0x20000224)
#define clamp ((int (*)(int *, int, int, int))0x080117a1)     /* value, change, lowest, highest */
#define passband ((const int *(*)(int, int))0x08008c6d)       /* mode, pitch -> lowest and highest audio; AM and FM: -half, whole */
#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */
#define fill ((void (*)(int, int, int, int))0x080161ed)       /* x0, y0, x1, y1 */
#define WHITE 0xffffff
#define GRAY 0x909090

int scope_x(int hz);                                          /* zoom-head: the column of a pitch, on the screen or not */
int pixels(int hz);                                           /* and how many columns a distance is */

struct notch {                                                /* 0 after power-on; keyer-head makes room here */
    int frequency;                                            /* on the air, in Hz: this is what stays while it follows a carrier */
    short pitch;                                              /* in the audio, in Hz: this is what stays otherwise. 0 = never set */
    unsigned char on;
    unsigned char page;                                       /* of the settings: which one the dial changes */
    unsigned char button;                                     /* the one that opened them, 1 to 5 */
};
#define NOTCH ((volatile struct notch *)0x20008868)

enum { NOTCH_DIAL = 14 };                                     /* DIAL_FUNCTION; xit-head has the table */
enum { ON_OFF, PITCH, WIDTH, FOLLOW, PAGES };

/* These look at the settings, or at the copy that goes to the main unit, so that a new dial frequency and pitch arrive together. */
static const unsigned char *vfo(const unsigned char *s) { return s + (s[0x36] & 1) * 16; }
static int mode(const unsigned char *s) { return vfo(s)[9]; }
static int tone(const unsigned char *s) { return *(const unsigned *)(s + 0x50) >> 4 & 0xfff; }
static int mirrored(int mode) { return mode < 2 || mode == 5 ? -1 : 1; }      /* LSB, LSB data and CWR: a higher pitch is lower on the air */
static int silent(const unsigned char *s)                     /* the frequency that is heard at 0 Hz */
{
    return *(const int *)(vfo(s) + 4) + *(const short *)(s + RIT_WORD) - dial_offset(mode(s), tone(s));
}

static int fixed(void) { return FIXED & FIXED_BIT && FIXED != 255; }          /* 255: never saved */
static int follows(const unsigned char *s) { return !fixed() && mode(s) < 6; }
static int pitch(const unsigned char *s)                      /* below 0 on the other side of silent() */
{
    return follows(s) ? mirrored(mode(s)) * (NOTCH->frequency - silent(s)) : NOTCH->pitch;
}
static void put(int hz)
{
    NOTCH->pitch = (short)hz;
    NOTCH->frequency = silent(SETTINGS) + mirrored(mode(SETTINGS)) * hz;
}

static void limits(int *low, int *high)                       /* what can be heard */
{
    const int *edges = passband(mode(SETTINGS), tone(SETTINGS));
    int am = mode(SETTINGS) > 5;
    *low = am || edges[0] < 50 ? 50 : edges[0];
    *high = am ? -edges[0] : edges[1];
}

static int width_bits(int m) { return m == 4 || m == 5 ? 4 : 6; }
static int width(int m) { return (WIDTHS >> width_bits(m) & 3) ^ (width_bits(m) == 4 ? CW_WIDTH : OTHER_WIDTH); }

static int audible(int hz) { return NOTCH->on && hz >= NOTCH_LOWEST && hz <= NOTCH_HIGHEST; }

unsigned notch_word(void)                                         /* for the main unit; timer interrupt */
{
    int hz = pitch(FRAME_OUT);
    return audible(hz) ? (unsigned)(hz / 2 | width(mode(FRAME_OUT)) << NOTCH_WIDTH) << NOTCH_AT : 0;
}

/* ---- settings ---- */

static void find_a_place(void)                                /* on what is heard, but beside a CW station, unless it is there already */
{
    int low, high, now = pitch(SETTINGS), cw = tone(SETTINGS) + 200;
    limits(&low, &high);
    if (NOTCH->on || (NOTCH->pitch && now >= low && now <= high))
        return;
    now = mode(SETTINGS) == 4 || mode(SETTINGS) == 5 ? cw : 1000;
    put(now < low ? low : now > high ? high : now);
}

static const char *say_on(int on) { return on ? "ON" : "OFF"; }

int notch_knob(int delta)                                         /* 0 only shows the value */
{
    int hz = pitch(SETTINGS), m = mode(SETTINGS), w = width(m), low, high;
    DIAL_FUNCTION = NOTCH_DIAL;
    DIAL_MS = 30000;
    switch (NOTCH->page) {
    case ON_OFF:
        if (delta)
            NOTCH->on ^= 1;
        popup(POPUP_CTX, "NOTCH", say_on(NOTCH->on));
        break;
    case PITCH:
        if (delta) {
            limits(&low, &high);
            hz = hz < low ? low : hz > high ? high : hz;
            hz = (hz + 5) / 10 * 10;
            clamp(&hz, 10 * delta, low, high);
            put(hz);
        }
        popup(POPUP_CTX, "N PITCH", hz < NOTCH_LOWEST || hz > NOTCH_HIGHEST ? "---" : "%d Hz", hz);
        break;
    case WIDTH:
        clamp(&w, delta, 0, sizeof notch_hz / sizeof *notch_hz - 1);
        WIDTHS = (unsigned char)((WIDTHS & ~(3 << width_bits(m))) | (w ^ (width_bits(m) == 4 ? CW_WIDTH : OTHER_WIDTH)) << width_bits(m));
        popup(POPUP_CTX, "N WIDTH", "%d Hz", notch_hz[w]);
        break;
    default:
        if (delta) {                                          /* it stays where it is now */
            if (m < 6)
                put(hz);
            FIXED = (unsigned char)(fixed() ? FIXED & ~FIXED_BIT : FIXED == 255 ? FIXED_BIT : FIXED | FIXED_BIT);
        }
        popup(POPUP_CTX, "N FOLLOW", say_on(!fixed()));
    }
    return 0;
}

static int close(void)
{
    DIAL_MS = 0;                                              /* the main loop does the rest, as after 30 s */
    return 0;
}

int notch_open(int button)
{
    if (DIAL_FUNCTION == NOTCH_DIAL && DIAL_MS)
        return close();
    find_a_place();
    NOTCH->button = (unsigned char)button;
    NOTCH->page = ON_OFF;
    return notch_knob(0);
}

int notch_press(int button)                                         /* a short press: 1 = it was for us */
{
    if (DIAL_FUNCTION != NOTCH_DIAL || !DIAL_MS || button != NOTCH->button)
        return 0;
    if (++NOTCH->page == PAGES)
        close();
    else
        notch_knob(0);
    return 1;
}

int notch_on_off(void)
{
    find_a_place();
    return NOTCH->on ^= 1;
}

/* ---- scope ---- */

static void draw(int hz, int half)
{
    int x = scope_x(hz), left = x - pixels(half), right = x + pixels(half);
    if (half && right - left > 2 && right >= 0 && left < 160) {                /* else there would be only the line */
        set_colour(0);
        fill(left < 0 ? 0 : left, 1, right > 159 ? 159 : right, 35);
    }
    if (x < 0 || x > 159)
        return;
    set_colour(half ? WHITE : GRAY);
    fill(x, 0, x, 35);
}

int notch_lines(void)                                          /* the passband is drawn, the trace is next: a gap in the one, a line in it */
{
    int m = mode(SETTINGS), hz = pitch(SETTINGS), half = audible(hz) ? notch_hz[width(m)] / 2 : 0;
    if (m == 7 || !NOTCH->pitch || !(NOTCH->on || DIAL_FUNCTION == NOTCH_DIAL))                    /* a pitch in FM is not a place there */
        return 0;
    draw(hz, half);
    if (m == 6)
        draw(-hz, half);
    return 0;
}
