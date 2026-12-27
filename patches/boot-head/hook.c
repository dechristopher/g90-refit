/* Start-up screen, head unit V1.81. Under the logo is the name of this firmware instead of XIEGU, and in small letters its version. If a
 * callsign is saved, that is the name, as in stock, and the name of the firmware is in the small line. */
#include "../boot.h"
#include "../version.h"

#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */
#define set_font ((const void *(*)(const void *))0x080153c5)  /* gives back the last one */
#define print_in ((void (*)(const char *, const void *, int, int))0x08016d45)
#define format ((int (*)(char *, const char *, ...))0x0801baed)
#define SMALL ((const void *)0x08022e34)                      /* 6 x 8 */

#define GOLD 0x45bcf6                                         /* #f6bc45; the screen has 5, 6 and 5 bits, so it shows #f6ba41 */
#define GRAY 0x909090                                         /* as the small letters in the menu */
#define WHITE 0xffffff                                        /* what the screen starts with */
#define CENTRED 14
#define ALL_OF_IT 0x7fff

struct box { short x0, y0, x1, y1; };

static void print(const char *text, int top, int rows, unsigned colour)
{
    struct box box = {0, (short)top, 159, (short)(top + rows - 1)};
    set_colour(colour);
    print_in(text, &box, CENTRED, ALL_OF_IT);
}

void boot_words(void)                                         /* replaces both calls that draw the name: the callsign, or XIEGU */
{
    int called = CALLSIGN[0] == 0xaa;
    char detail[24];
    print(called ? (const char *)(CALLSIGN + 2) : PROJECT, NAME_TOP, NAME_ROWS, GOLD);
    format(detail, called ? PROJECT " v%X.%X" : "v%X.%X", MAJOR(VERSION), MINOR(VERSION));
    const void *font = set_font(SMALL);
    print(detail, DETAIL_TOP, DETAIL_ROWS, GRAY);
    set_font(font);
    set_colour(WHITE);
}
