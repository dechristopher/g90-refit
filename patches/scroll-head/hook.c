/* "VFO Scroll" in the system menu, head unit V1.81: what the scope and the waterfall do when the dial turns.
 *
 * Center is stock, and what a radio has that never saved it: the dial stays in the middle, so stations move, and leave slanted trails in the
 * waterfall. Straight is the same, but what is in the waterfall moves with them, so their trails stay upright. With Push the scope stands
 * still and the passband moves; near the edge it pushes the scope along. With Page the scope then jumps, so that the passband is in the
 * middle again.
 *
 * Push and Page need room for the passband and some more to both sides. Where a narrow span has none, they do as Straight does. And the scope
 * never gets to where the receiver hears nothing. From 32 kHz on that is sooner than the edge: with Push the passband may then only go so far
 * from the middle, 45 columns at 32 kHz, 19 at 40 and 3 at 48, and at 48 and 40 kHz Page does as Straight does.
 *
 * "Recenter" is for these two: when the dial has rested for some seconds, the scope glides until the passband is in the middle again. */
#include "../direct.h"
#include "../colours.h"
#include "../menu.h"
#include "../saved.h"
#include "../scroll.h"

#define SETTINGS ((const unsigned char *)0x200057ec)
#define SPLIT (*(const unsigned *)(SETTINGS + 0x24) & 2)
#define LEVELS ((unsigned short *)0x20006f08)                 /* on the scope now; stock lets them fall slowly to the new ones */
int format(char *, const char *, ...) AT(0x0801baed);
#define HISTORY ((unsigned short (*)[COLUMNS])0x20005a5c)     /* the waterfall: 15 rows, a ring */
const int *passband(int, int) AT(0x08008c6d);                 /* its low and high end in Hz, for a mode and a CW tone */
enum { COLUMNS = 160, ROWS = 15, MIDDLE = 80, MARGIN = 16 };  /* MARGIN: columns between the passband and the edge */
enum { REACH = 25200 };                                       /* Hz that the receiver hears to both sides, as in zoom-main */

static int scroll_now(int which) { return (void)which, MORE->scroll; }
static void choose_scroll(int which, int n) { (void)which, MORE->scroll = (unsigned char)(n & 3); }
static const char *scroll_name(int which, int n, char *room)
{
    static const char names[][9] = {"Center", "Straight", "Push", "Page"};
    return (void)which, (void)room, names[n];
}
const struct setting vfo_scroll = {0, SCROLLS - 1, scroll_now, choose_scroll, scroll_name, 0};

static const unsigned char rests[] = {0, 3, 5, 10};           /* s */
enum { RESTS = sizeof rests, A_SECOND = 1000 / 85 };          /* pictures */
static int rest_now(int which) { return (void)which, NEWER->recenter < RESTS ? NEWER->recenter : 0; }
static void choose_rest(int which, int n) { (void)which, NEWER->recenter = (unsigned)n & 15; }
static const char *rest_name(int which, int n, char *room) { return (void)which, n ? format(room, "%d s", rests[n]), room : "Off"; }
const struct setting recenter = {0, RESTS - 1, rest_now, choose_rest, rest_name, 0};

static const unsigned char *vfo(void) { return SETTINGS + (SETTINGS[0x36] & 1) * 16; }
static int dial(void) { return *(const int *)(vfo() + 4); }
static int columns(int hz, int step) { return (hz * 8 + (hz < 0 ? -step : step) / 2) / step; }
static int least(int a, int b) { return a < b ? a : b; }
static int most(int a, int b) { return a > b ? a : b; }

static void move(unsigned short *row, int by, unsigned short empty)           /* to the left */
{
    for (int i = 0; i < COLUMNS; i++) {
        int x = by > 0 ? i : COLUMNS - 1 - i, from = x + by;
        row[x] = from >= 0 && from < COLUMNS ? row[from] : empty;
    }
}

/* With every picture. goal: where the passband is in the middle. Two columns at a time, and one for the last ones: 64 columns take 3 s. The scope
 * stays where it is if there is little to go, as after tuning a station in, so that the waterfall does not move for nothing. */
static int glide(volatile struct scope *s, int place, int goal, int at)
{
    enum { NEAR = 8, SOON = 12, GLIDES = 255 };               /* columns; still: it is on its way */
    int away = goal - place, size = away < 0 ? -away : away, after = rests[rest_now(0)] * A_SECOND;
    if (!after || ON_AIR || s->seen != (at & 255)) {          /* turned, or sending: wait from now on */
        s->seen = (unsigned char)at;
        s->still = 0;
    } else if (s->still < after) {
        s->still++;
    } else if (s->still != GLIDES) {
        s->still = size < NEAR ? s->still : GLIDES;
    } else if (!size) {
        s->still = (unsigned char)after;
    } else {
        int by = size > SOON ? 2 : 1;
        place += away < 0 ? -by : by;
    }
    return place;
}

int view_moves(int was, int place);                           /* cwview-head: 1 = it has done that with its own waterfall */

/* The scope for the dial and the passband as they are now. What is on it goes along, unless the span has changed. Another way starts in the middle:
 * it can come from the menu, or with the other VFO, which may be on another band. */
static void follow(void)
{
    volatile struct scope *s = SCOPE;
    int way = MORE->scroll, zoom = zoom_of(SETTINGS[ZOOM_WORD]), step = step_of(zoom), was = s->place, middle = place_of(dial(), step);
    int same = s->magic == SCOPE_MAGIC && s->zoom == zoom, known = same && s->way == way, stands = 0, place = middle;
    if (way == PUSH || (way == PAGE && span_hz[zoom] <= 32000)) {
        /* All that is drawn has to stay in view: the dial, the passband, and where the radio transmits, unless that is the other VFO's. */
        int mode = vfo()[9], pitch = *(const unsigned *)(SETTINGS + 0x50) >> 4 & 0xfff, to_dial = dial_offset(mode, pitch);
        int rit = *(const short *)(SETTINGS + RIT_WORD), xit = SPLIT ? 0 : xit_of(*(const unsigned *)(SETTINGS + RIT_WORD));
        const int *edge = passband(mode, pitch);
        int high = edge[1], low = mode > 5 ? -high : edge[0], mirrored = mode < 2 || mode == 5;
        int a = (mirrored ? -high : low) - to_dial, b = (mirrored ? -low : high) - to_dial;
        int left = middle + columns(least(a, 0) + least(least(rit, xit), 0), step);
        int right = middle + columns(most(b, 0) + most(most(rit, xit), 0), step);
        if (right - left < COLUMNS - 2 * MARGIN) {
            int first = was - MIDDLE + MARGIN, last = was + COLUMNS - 1 - MIDDLE - MARGIN;
            stands = 1;
            if (!known || right < first - MARGIN || left > last + MARGIN || (way == PAGE && (left < first || right > last)))
                place = (left + right + 1) / 2;
            else
                place = left < first ? was - (first - left) : right > last ? was + (right - last) : was;
            int hears = middle + columns(rit - to_dial, step), most_away = REACH * 8 / step - MIDDLE - 1;
            if (known)
                place = glide(s, place, (left + right + 1) / 2, (dial() + rit + xit) / 10);
            if (way == PAGE && (place > hears + most_away || place < hears - most_away))
                place = (left + right + 1) / 2;
            place = least(hears + most_away, most(hears - most_away, place));
        }
    }
    if (way != CENTER && same && place != was && !view_moves(was, place)) {
        unsigned short empty = lcd_colour(waterfall_colour(0));
        move(LEVELS, place - was, 0);
        for (int i = 0; i < ROWS; i++)
            move(HISTORY[i], place - was, empty);
    }
    s->place = place;
    s->zoom = (unsigned char)zoom;
    s->way = (unsigned)way & 15;
    s->stands = (unsigned)stands & 15;
    s->magic = SCOPE_MAGIC;
}

/* Instead of stock's copy from the main unit's frame. The levels may be for a place where the scope was a moment ago. */
void new_levels(const unsigned short *from, unsigned short *to)
{
    follow();
    unsigned made_for = PLACE;
    int by = at_a_place() && made_for >> 16 == (1u << 15 | SCOPE->zoom) ? (short)(SCOPE->place - (int)made_for) : 0;
    for (int x = 0; x < COLUMNS; x++)
        to[x] = x + by >= 0 && x + by < COLUMNS ? from[x + by] : 0;
}

unsigned place_code(void)                                     /* SCROLL_BYTE of the frame for the main unit; timer interrupt */
{
    const volatile struct scope *s = SCOPE;
    int zoom = zoom_of(SETTINGS[ZOOM_WORD]);
    if (MORE->scroll == CENTER)
        return 0;
    if (s->magic != SCOPE_MAGIC || s->way != MORE->scroll || s->zoom != zoom || !s->stands)
        return SCROLLED;                                      /* the dial is in the middle, also if it has just moved */
    int away = s->place - place_of(dial(), step_of(zoom));
    return (unsigned)(SCROLLED + (away < 1 - SCROLLED ? 1 - SCROLLED : away > SCROLLED - 1 ? SCROLLED - 1 : away));
}
