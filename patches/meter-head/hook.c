/* The scales of the usual screen, and the SWR as a number.
 *
 * There is one row of segments for the signal and for the power, with a scale above it and one below. Only one of them counts at a time, so the other
 * one is dimmed, and SWR with the power. The scale of the power stays for 2 s after the radio has sent, as long as the SWR, and that of the signal
 * comes back after half a second: with Break-In both would flicker with every dit otherwise.
 *
 * The number is above stock's bar for it: "SWR 1.7" while the radio transmits and for these 2 s, else only "SWR". Red above 3.0. meter-main
 * has worked it out (it knows the sensors), and CW Focus has a number of its own. */
#include "../direct.h"
#include "../draw.h"
#include "../milliwatt.h"

#define SWR (*(const volatile unsigned char *)0x2000567a)     /* from the main unit: (SWR - 1) * 14.66, 44 is 4.0 or more */
#define ON_AIR (*(const volatile unsigned char *)0x200071c7)
#define TICKS (*(const volatile unsigned *)0x200055d4)        /* of half a ms */
struct number {
    unsigned char tenths;                                     /* 0 = only the word is there */
    unsigned char lit;                                        /* which scales are bright: SIGNAL, POWER */
    unsigned short since;                                     /* when it was last sent, TICKS / 64 */
};
#define NUMBER ((struct number *)0x200098b6)                  /* unused, after tuner-head's */
_Static_assert(sizeof(struct number) == 4 && 0x200098b6 + 4 <= 0x200098c0, "power-head's memory follows");
#define GAUGE ((const void *)0x20006d2c)                      /* stock's, for the SWR: the box begins with its four corners */

int format(char *, const char *, ...) AT(0x0801baed);
void dot(int, int) AT(0x08016569);
void frame(const void *) AT(0x080164e9);
void draw_bitmap(const void *, int, int) AT(0x08016bad);
#define INFINITY ((const void *)0x08020d6c)
enum { WHITE = 0xffffff, YELLOW = 0x00ffff, RED = 0x0000ff, HIGH = 0x4040ff };
enum { STAYS = 4000 / 64, SOON = 1000 / 64, TOP = 53, MIDDLE = 134, LEFT = 114, RIGHT = 158, ROW_1 = 53, ROW_2 = 69 };
enum { SIGNAL = 1, POWER = 2 };

static const struct { unsigned char scale, x, y; char text[4]; unsigned colour; } marks[] = {                  /* as in stock */
    {SIGNAL, 2, 56, "S", WHITE}, {SIGNAL, 10, ROW_1, "1", WHITE}, {SIGNAL, 21, ROW_1, "3", WHITE}, {SIGNAL, 33, ROW_1, "5", WHITE},
    {SIGNAL, 45, ROW_1, "7", WHITE}, {SIGNAL, 57, ROW_1, "9", WHITE}, {SIGNAL, 67, ROW_1, "+20", WHITE}, {SIGNAL, 83, ROW_1, "+40", WHITE},
    {SIGNAL, 99, ROW_1, "+60", WHITE}, {POWER, 2, 68, "Po", WHITE}, {POWER, 12, ROW_2, "1", WHITE}, {POWER, 31, ROW_2, "5", WHITE},
    {POWER, 51, ROW_2, "10", WHITE}, {POWER, 103, ROW_2, "20", WHITE}, {POWER, 114, ROW_2, "1", WHITE}, {POWER, 127, ROW_2, "2", YELLOW},
    {POWER, 140, ROW_2, "3", RED}};
static const struct { unsigned char scale, from, to; } dots[] = {             /* every other pixel in between */
    {SIGNAL, 13, 19}, {SIGNAL, 25, 31}, {SIGNAL, 37, 43}, {SIGNAL, 49, 55}, {SIGNAL, 61, 65}, {SIGNAL, 79, 81}, {SIGNAL, 95, 97},
    {POWER, 17, 27}, {POWER, 36, 46}, {POWER, 60, 98}};

static unsigned shade(unsigned colour, int scale) { return NUMBER->lit & scale ? colour : colour & 0x5f5f5f; }

static void draw_scales(int which)
{
    set_font(tiny.address);
    set_background(0);
    for (unsigned i = 0; i < sizeof marks / sizeof *marks; i++)
        if (marks[i].scale & which) {
            set_colour(shade(marks[i].colour, marks[i].scale));
            print(marks[i].text, marks[i].x, marks[i].y);
        }
    for (unsigned i = 0; i < sizeof dots / sizeof *dots; i++)
        if (dots[i].scale & which) {
            set_colour(shade(WHITE, dots[i].scale));
            for (int x = dots[i].from; x <= dots[i].to; x += 2)
                dot(x, dots[i].scale == SIGNAL ? 55 : 71);
        }
    if (which & POWER) {
        set_colour(shade(RED, POWER));
        draw_bitmap(INFINITY, 152, ROW_2);
        set_colour(shade(WHITE, POWER));
        frame(GAUGE);
    }
}

static void draw_number(void)
{
    char room[12];
    int tenths = NUMBER->tenths;
    if (tenths >= 40)
        format(room, "SWR >4");
    else
        format(room, tenths ? "SWR %d.%d" : "SWR", tenths / 10, tenths % 10);
    box(LEFT, TOP, RIGHT, TOP + 5, 0);                        /* the box for the bar begins below that */
    write(room, tenths >= 40 ? MIDDLE - 12 : tenths ? MIDDLE - 14 : MIDDLE - 6, TOP, &tiny, tenths > 30 ? HIGH : shade(WHITE, POWER), 0);
}

static int passed(void)                                       /* since it was sent, up to STAYS. It has to be asked now and then, or since wraps */
{
    struct number *n = NUMBER;
    unsigned short now = (unsigned short)(TICKS / 64);
    if (ON_AIR)
        n->since = now;
    if ((unsigned short)(now - n->since) > STAYS)
        n->since = (unsigned short)(now - STAYS);
    return (unsigned short)(now - n->since);
}
static unsigned char lit_now(void) { return (unsigned char)((passed() < SOON ? 0 : SIGNAL) | (passed() < STAYS ? POWER : 0)); }

__attribute__((used)) static void paint_scales(void)          /* stock paints all of the screen */
{
    struct number *n = NUMBER;
    n->tenths = 0;
    n->since = (unsigned short)(TICKS / 64 - STAYS);
    n->lit = lit_now();
    draw_scales(SIGNAL | POWER);
    draw_number();
}
__attribute__((naked)) void scales(void) { __asm__("bl paint_scales\n ldr pc, =0x0800bedf\n .ltorg"); }

__attribute__((used)) static unsigned ink_of_frame(const void *gauge) { return gauge == GAUGE ? shade(WHITE, POWER) : WHITE; }
__attribute__((naked)) void frame_ink(void) { __asm__("mov r0, r4\n b ink_of_frame"); }

unsigned swr_number(void)                                     /* once for each frame. Returns the colour that stock sets next */
{
    struct number *n = NUMBER;
    int sends = ON_AIR != 0, stays = passed() < STAYS;
    unsigned tenths = 10 + (SWR * 100u + 73) / 147;
    unsigned char lit = lit_now(), changed = lit ^ n->lit;
    if (less_than_1_w())
        tenths = 0;                                           /* there is too little to measure */
    else if (!sends)
        tenths = stays ? n->tenths : 0;                       /* the last one, or the word alone */
    n->lit = lit;
    if (changed)
        draw_scales(changed);
    if (tenths != n->tenths || changed & POWER) {
        n->tenths = (unsigned char)tenths;
        draw_number();
    }
    return WHITE;
}
