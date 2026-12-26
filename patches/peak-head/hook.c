/* Peak filter, head unit V1.81: switches it, sets its width, and shows it in the filter icon. peak-main filters, in CW and CWR only.
 *
 * Holding a button (button-head) switches it on or off. While the popup still shows the width, a press of the same button sets the next
 * one. It is off after power-on; the width is saved. */
#include "../define.h"
#include "../peak.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define MODE (SETTINGS[(SETTINGS[0x36] & 1) * 16 + 9])        /* 4 CW, 5 CWR */
#define ON (*(volatile unsigned char *)0x20008874)            /* 0 after power-on; keyer-head makes room here */
#define DIAL_FUNCTION (*(int *)0x200071b0)                    /* 0 = tuning */
#define POPUP_SHOWN (*(unsigned char *)0x200071c6)
#define WIDTH (((struct filter_byte *)OUR_BYTES)->peak)       /* saved: the width in peak_hz[], XOR the default */
enum { DEFAULT = 1 };
#define ICON 0x20000224                                       /* the filter icon. Popups are drawn in its place */
#define ICON_TEXT ((const char *)(ICON + 0x4c))               /* what is written there, or in the popup */
#define ICON_CORNERS ((const short *)(ICON + 0x18))           /* x and y, four of each filter window, from the right foot to the left */
#define AMBER 0x46bcf6                                        /* 0xBBGGRR */

#define format ((int (*)(char *, const char *, ...))0x0801baed)
#define compare ((int (*)(const char *, const char *, int))0x0801bc83)        /* at most so many letters */
#define set_colour ((void (*)(unsigned))0x080153e1)
#define vline ((void (*)(int, int, int))0x080164a5)           /* x, y0, y1 */

static int in_cw(void) { return (MODE & ~1) == 4; }
static unsigned width(void) { return WIDTH == (3 ^ DEFAULT) ? DEFAULT : WIDTH ^ DEFAULT; }     /* there is no fourth */
static const char *name(char *room) { return format(room, "%d Hz", peak_hz[width()]), room; }

unsigned peak_bits(void) { return ON ? width() + 1 : 0; }     /* for the main unit; timer interrupt */

static int show(void)
{
    char room[16];
    return brief_popup("PEAK", !in_cw() ? "CW ONLY" : ON ? name(room) : "OFF");
}

int peak_on_off(void)
{
    if (in_cw())
        ON ^= 1;
    return show();
}

int peak_width(void)                                          /* the next one, if it is what the popup shows: 1 = it was */
{
    char room[16];
    unsigned next = width() + 1;
    if (!ON || !in_cw() || !POPUP_SHOWN || DIAL_FUNCTION || compare(name(room), ICON_TEXT, sizeof room))
        return 0;
    WIDTH = (next < PEAK_WIDTHS ? next : 0) ^ DEFAULT;
    show();
    return 1;
}

/* The same in the system menu, where it can be switched on in any mode. */
static int menu_now(int which) { return which ? (int)width() : ON & 1; }
static void menu_choose(int which, int n)
{
    if (which)
        WIDTH = (unsigned)(n ^ DEFAULT) & 3;
    else
        ON = (unsigned char)n;
}
static const char *menu_name(int which, int n, char *room)
{
    if (!which)
        return n ? "On" : "Off";
    format(room, "%d Hz", peak_hz[n]);
    return room;
}
const struct setting peak_settings[2] = {{0, 1, menu_now, menu_choose, menu_name, 0}, {1, PEAK_WIDTHS - 1, menu_now, menu_choose, menu_name, 0}};

/* The filter icon: the peak in the middle of the passband, as high as the filter lets each pitch through; a column is 25 Hz. Replaces
 * the call that draws the line in the middle, the last thing in the icon. x is its place, y0 and y1 are the top and the foot. */
void icon_line(int x, int y0, int y1)
{
    static const unsigned char height[4][6] = {{16, 10, 7, 5, 0, 0}, {16, 14, 10, 8, 6, 0}, {16, 15, 13, 11, 10, 8}, {0}};       /* 16ths */
    const short *corner = ICON_CORNERS;
    int left = 0, right = 159;
    for (int i = 0; i < 16; i += 8) {                         /* what both windows let through */
        left = corner[i + 6] > left ? corner[i + 6] : left;
        right = corner[i] < right ? corner[i] : right;
    }
    if (ON && in_cw()) {
        set_colour(AMBER);
        for (int i = -5; i <= 5; i++) {
            int h = height[width()][i < 0 ? -i : i] * (y1 - y0) / 16;
            if (h && x + i >= left && x + i <= right)
                vline(x + i, y1 - h, y1);
        }
        set_colour(0xffffff);
    }
    vline(x, y0, y1);
}
