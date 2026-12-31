/* Notch filter, head unit V1.81: its settings, where it is, and how it looks on the scope. notch-main filters.
 *
 * The settings work like stock's for the noise blanker. A held button (button-head) opens them, the dial changes one, a press of the
 * same button goes on to the next, and after the last one they close. So does holding it again, or 15 s without a turn.
 *
 * It normally follows a carrier: it stays on one frequency, and its pitch changes with the dial, RIT, the mode and the CW tone. Or it
 * stays at one pitch. In AM and FM it always does, because there the pitch of a whistle does not depend on the dial.
 *
 * CW, SSB, data, and AM with FM each have their own. What the dial has set is saved, and also that it is on. */
#include "../direct.h"
#include "../define.h"
#include "../draw.h"
#include "../menu.h"
#include "../notch.h"
#include "../saved.h"
#include "../zoom.h"

#define SETTINGS ((const unsigned char *)0x200057ec)
#define FRAME_OUT ((const unsigned char *)0x20007604)         /* the copy that is sent */
#define OLD_WIDTHS (OUR_BYTES[2])                             /* saved up to V1.108: bits 4-5 CW, 6-7 other modes; notch_hz[], XOR the default */
#define OLD_FIXED (OUR_BYTES[3])                              /* bit 7 = stay at one pitch */
enum { CW_WIDTH = 1, OTHER_WIDTH = 2 };                       /* the defaults, 100 and 200 Hz */

enum { CW, SSB, DATA, AM_FM, GROUPS };                        /* of modes. Each has one of these in SAVED: */
#define PITCH_BITS 0xfff                                      /* where the dial has put it, in units of 2 Hz; 0 = never */
#define WIDTH_AT 12                                           /* three bits, for notch_hz[] */
#define FIXED 0x8000                                          /* it stays at one pitch */
#define NEVER 0xffff                                          /* never saved */
_Static_assert(sizeof ((struct saved *)0)->notch == 2 * GROUPS && NOTCH_WIDTHS == 1 << 3, "bits for all of them");

#define DIAL_FUNCTION (*(int *)0x200071b0)                    /* 0 = tuning */
#define DIAL_MS (*(int *)0x200071bc)                          /* until it goes back to tuning */
void popup(void *, const char *, const char *, ...) AT(0x08009a55);
#define POPUP_CTX ((void *)0x20000224)
int format(char *, const char *, ...) AT(0x0801baed);
int clamp(int *, int, int, int) AT(0x080117a1);               /* value, change, lowest, highest */
const int *passband(int, int) AT(0x08008c6d);                 /* mode, pitch -> lowest and highest audio; AM and FM: -half, whole */
#define WHITE 0xffffff
#define GRAY 0x909090

int scope_x(int hz);                                          /* zoom-head: the column of a pitch, on the screen or not */
int pixels(int hz);                                           /* and how many columns a distance is */

_Static_assert((int)SAVED + sizeof(struct saved) <= (int)NOTCH, "it follows");
_Static_assert(sizeof ((struct notch *)0)->pitch == 2 * GROUPS && (int)NOTCH + sizeof(struct notch) == 0x2000891c, "menu-head has the memory after it");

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

static int group(int m) { return m > 5 ? AM_FM : m > 3 ? CW : m & 1 ? DATA : SSB; }
static int saved(int m)
{
    int word = SAVED->notch[group(m)], width = group(m) == CW ? (OLD_WIDTHS >> 4 & 3) ^ CW_WIDTH : OLD_WIDTHS >> 6 ^ OTHER_WIDTH;
    return word != NEVER ? word : width << WIDTH_AT | (OLD_FIXED & 0x80 && OLD_FIXED != 255 ? FIXED : 0);          /* 255: never saved, too */
}
static void save(int m, int bits, int value) { SAVED->notch[group(m)] = (unsigned short)((saved(m) & ~bits) | value); }
static int width(int m) { return saved(m) >> WIDTH_AT & (NOTCH_WIDTHS - 1); }
static int is_on(int m) { return NOTCH->on >> group(m) & 1; }

static int follows(const unsigned char *s) { return !(saved(mode(s)) & FIXED) && mode(s) < 6; }
static int pitch(const unsigned char *s)                      /* below 0 on the other side of silent() */
{
    int g = group(mode(s));
    return follows(s) ? mirrored(mode(s)) * (NOTCH->frequency[g] - silent(s)) : NOTCH->pitch[g];
}
static void put(int hz)
{
    int m = mode(SETTINGS), g = group(m);
    NOTCH->pitch[g] = (short)hz;
    NOTCH->frequency[g] = silent(SETTINGS) + mirrored(m) * hz;
}
static int possible(int hz) { return hz >= NOTCH_LOWEST && hz <= NOTCH_HIGHEST; }
static void put_and_save(int hz)
{
    put(hz);
    if (possible(hz))
        save(mode(SETTINGS), PITCH_BITS, hz / 2);
}

static void limits(int *low, int *high)                       /* what can be heard */
{
    const int *edges = passband(mode(SETTINGS), tone(SETTINGS));
    int am = mode(SETTINGS) > 5;
    *low = am || edges[0] < 50 ? 50 : edges[0];
    *high = am ? -edges[0] : edges[1];
}

unsigned notch_word(void)                                         /* for the main unit; timer interrupt */
{
    int hz = pitch(FRAME_OUT), m = mode(FRAME_OUT);
    return is_on(m) && possible(hz) ? notch_to_word((unsigned)(hz / 2 | width(m) << NOTCH_WIDTH)) : 0;
}

/* ---- settings ---- */

static void find_a_place(void)                                /* unless it is on what is heard already */
{
    int low, high, now = pitch(SETTINGS), m = mode(SETTINGS), last = 2 * (saved(m) & PITCH_BITS);
    limits(&low, &high);
    if (is_on(m) || (NOTCH->pitch[group(m)] && now >= low && now <= high))
        return;
    now = last ? last : group(m) == CW ? tone(SETTINGS) + 200 : 1000;                 /* where the dial had put it, or beside the CW station */
    put(now < low ? low : now > high ? high : now);
}

static const char *say_on(int on) { return on ? "ON" : "OFF"; }

static void follow_or_not(void)                               /* it stays where it is now */
{
    int m = mode(SETTINGS);
    if (m < 6)
        put_and_save(pitch(SETTINGS));
    save(m, FIXED, ~saved(m) & FIXED);
}

int notch_on_off(void);
int notch_knob(int delta)                                         /* 0 only shows the value */
{
    int hz, m = mode(SETTINGS), w = width(m), low, high;
    find_a_place();                                           /* the mode may be another one now */
    hz = pitch(SETTINGS);
    NOTCH->shown = (unsigned char)group(m);
    DIAL_FUNCTION = NOTCH_DIAL;
    DIAL_MS = 30000;
    switch (NOTCH->page) {
    case ON_OFF:
        if (delta)
            NOTCH->on ^= 1 << group(m);
        popup(POPUP_CTX, "NOTCH", say_on(is_on(m)));
        break;
    case PITCH:
        if (delta) {
            limits(&low, &high);
            hz = hz < low ? low : hz > high ? high : hz;
            hz = (hz + 5) / 10 * 10;
            clamp(&hz, 10 * delta, low, high);
            put_and_save(hz);
        }
        popup(POPUP_CTX, "N PITCH", possible(hz) ? "%d Hz" : "---", hz);
        break;
    case WIDTH:
        clamp(&w, delta, 0, NOTCH_WIDTHS - 1);
        if (delta)
            save(m, (NOTCH_WIDTHS - 1) << WIDTH_AT, w << WIDTH_AT);
        popup(POPUP_CTX, "N WIDTH", "%d Hz", notch_hz[w]);
        break;
    default:
        if (delta)
            follow_or_not();
        popup(POPUP_CTX, "N FOLLOW", say_on(!(saved(m) & FIXED)));
    }
    return 0;
}

int notch_pitch(int delta)                                    /* define-head, a knob: what one turns should be heard, so that turns it on */
{
    NOTCH->page = PITCH;
    if (delta && !is_on(mode(SETTINGS)))
        notch_on_off();
    return notch_knob(delta);
}

void notch_mode(void)                                         /* before every picture: the value belongs to the mode it is in now */
{
    if (DIAL_FUNCTION == NOTCH_DIAL && DIAL_MS && NOTCH->shown != group(mode(SETTINGS)))
        notch_knob(0);
}

static int close(void)
{
    DIAL_MS = 0;                                              /* the main loop does the rest, as after 15 s */
    return 0;
}

int notch_open(int button)
{
    if (DIAL_FUNCTION == NOTCH_DIAL && DIAL_MS)
        return close();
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
    int m = mode(SETTINGS);
    find_a_place();
    NOTCH->on ^= 1 << group(m);
    return is_on(m);
}

/* A knob that sets Notch Pitch turns the notch on. Holding the knob turns it off: 1 = it was on. A press would be in the way, because it gives the
 * knob back to the filter or the volume, and then the whistle has to stay away. */
int notch_ends(unsigned function)
{
    if (function != NOTCH_PITCH_FUNCTION || !is_on(mode(SETTINGS)))
        return 0;
    brief_popup("NOTCH", say_on(notch_on_off()));
    return 1;
}
unsigned on_the_filter_knob(void);                            /* define-head */
int filter_knob_ends(void) { return notch_ends(on_the_filter_knob()); }

/* The same in the system menu, for the mode that is set. */
static int menu_now(int which)
{
    int m = mode(SETTINGS);
    find_a_place();
    int hz = pitch(SETTINGS);
    return which == ON_OFF ? is_on(m) : which == PITCH ? (possible(hz) ? (hz + 5) / 10 : 0) : which == WIDTH ? width(m) : !(saved(m) & FIXED);
}
static void menu_choose(int which, int n)
{
    int m = mode(SETTINGS), low, high;
    if (which == PITCH) {
        limits(&low, &high);
        n *= 10;
        put_and_save(n < low ? low : n > high ? high : n);
    } else if (which == WIDTH) {
        save(m, (NOTCH_WIDTHS - 1) << WIDTH_AT, n << WIDTH_AT);
    } else if (n != menu_now(which)) {
        if (which == ON_OFF)
            notch_on_off();
        else
            follow_or_not();
    }
}
static const char *menu_name(int which, int n, char *room)
{
    int hz = pitch(SETTINGS);
    if (which == ON_OFF || which == FOLLOW)
        return n ? "On" : "Off";
    if (which == PITCH && !possible(hz))
        return "---";
    format(room, "%d Hz", which == PITCH ? hz : notch_hz[n]);
    return room;
}
#define NOTCH_SETTING(which, last) {which, last, menu_now, menu_choose, menu_name, 0}
const struct setting notch_settings[4] = {NOTCH_SETTING(ON_OFF, 1), NOTCH_SETTING(PITCH, NOTCH_HIGHEST / 10), NOTCH_SETTING(WIDTH, NOTCH_WIDTHS - 1),
                                          NOTCH_SETTING(FOLLOW, 1)};

/* ---- scope ---- */

static void draw(int hz, int half)
{
    int x = scope_x(hz), silence = scope_x(0), left = x - pixels(half), right = x + pixels(half);
    if (silence <= x && left < silence)                       /* a wide one ends at 0 Hz: beyond is another station, or the rest of the grid */
        left = silence;
    if (silence >= x && right > silence)
        right = silence;
    if (half && right - left > 2 && right >= 0 && left < 160) {                /* else there would be only the line */
        set_colour(0);
        fill(left < 0 ? 0 : left, 1, right > 159 ? 159 : right, 35);
    }
    if (x < 0 || x > 159)
        return;
    set_colour(half ? WHITE : GRAY);
    fill(x, 0, x, 35);
}

int notch_place(int *hz, int *half)                            /* 1 = to be shown: its pitch, and half its width or 0 if it is off */
{
    int m = mode(SETTINGS);
    *hz = pitch(SETTINGS);
    *half = is_on(m) && possible(*hz) ? notch_hz[width(m)] / 2 : 0;
    return m != 6 && NOTCH->pitch[group(m)] && (is_on(m) || DIAL_FUNCTION == NOTCH_DIAL);                     /* a pitch in FM is not a place there */
}

int notch_lines(void)                                          /* the passband is drawn, the trace is next: a gap in the one, a line in it */
{
    int m = mode(SETTINGS), hz, half;
    if (!notch_place(&hz, &half))
        return 0;
    draw(hz, half);
    if (m == 7)
        draw(-hz, half);
    return 0;
}
