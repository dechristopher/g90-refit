/* Daylight, head unit V1.81: black on white, to read the screen in the sun.
 *
 * Everything on the screen gets there through two functions, one for a colour that repeats and one for a row of pixels. power-head has
 * their entries, and comes here if the setting is on. So it is all of the radio's pages, stock's too, and nobody who draws knows of it.
 *
 * What was light gets dark and the other way round, but green stays green and red stays red. Strong colours get darker as well: stock's
 * green is nearly as bright as white, and could not be read on it. Blue is the other way: it is the empty band in most waterfalls.
 *
 * Amber would be a dark brown, and small letters in that look black. So the ambers that text is written in get a burnt orange, which has the same
 * contrast to white as to black. */
#include "../daylight.h"
#include "../menu.h"
#include "../saved.h"

static int daylight_now(int which) { return (void)which, NEWER->daylight == 1; }               /* 255 = never saved */
static void choose_daylight(int which, int n) { (void)which, NEWER->daylight = (unsigned char)n, use_daylight(); }
static const char *daylight_name(int which, int n, char *room) { return (void)which, (void)room, n ? "On" : "Off"; }
const struct setting daylight = {0, 1, daylight_now, choose_daylight, daylight_name, 0};

void use_daylight(void) { ON_THE_WAY = daylight_now(0) ? TURNED : 0; }

static const unsigned short ambers[] = {0x05ff, 0x4dde, 0x45de};               /* 0x00bfff, 0x46bcf6, 0x45bcf6 as the screen gets them */
enum { BURNT_ORANGE = 25 | 18 << 5 };                         /* #cd4800 */

unsigned short by_day(unsigned short colour)
{
    for (unsigned i = 0; i < sizeof ambers / sizeof *ambers; i++)
        if (colour == ambers[i])
            return BURNT_ORANGE;
    int red = colour & 31, green = colour >> 5 & 63, blue = colour >> 11, most, least, light, rest;
    red = red << 1 | red >> 4;                                /* all three up to 63 */
    blue = blue << 1 | blue >> 4;
    most = red > green ? red : green;
    most += blue > most ? (blue - most) >> 2 : 0;             /* blue alone is nearly as dark as black */
    least = red < green ? red : green;
    least = least < blue ? least : blue;
    light = 63 - most - least;
    rest = 256 - ((most - least) * 15 >> 3);                  /* of 256: about half of a pure colour */
    red = (red + light) * rest >> 9;
    green = (green + light) * rest >> 8;
    blue += light;
    blue = (blue < 63 ? blue : 63) * rest >> 9;
    return (unsigned short)(red | green << 5 | blue << 11);
}

/* Stock's two, behind the branches of power-head: first the instructions that those have replaced. They wait until all is sent. */
#define STOCK(name, back) \
    __attribute__((naked)) static void name(const unsigned short *from, int count) \
    { \
        __asm__("ldr r3, =0x40013000\n push {r4}\n ldr pc, =" #back "\n .ltorg"); \
    }
STOCK(stock_repeat, 0x080134b1)
STOCK(stock_pixels, 0x080134fd)

void send_repeat_by_day(const unsigned short *from, int count)
{
    unsigned short colour = by_day(*from);
    stock_repeat(&colour, count);
}

void send_pixels_by_day(const unsigned short *from, int count)                /* they may be in the flash, or needed again */
{
    enum { SOME = 40 };
    unsigned short some[SOME], last = *from, turned = by_day(last);
    for (count &= 0xffff; count > 0; count -= SOME, from += SOME) {
        int n = count < SOME ? count : SOME;
        for (int i = 0; i < n; i++) {
            if (from[i] != last)
                last = from[i], turned = by_day(last);        /* mostly there are a few of the same */
            some[i] = turned;
        }
        stock_pixels(some, n);
    }
}
