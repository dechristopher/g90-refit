/* Start-up screen, head unit V1.81: the logo of G90 Refit instead of Xiegu's, and the version instead of XIEGU. If a callsign is saved, it
 * is between them, as large as in stock. */
#include "../boot.h"
#include "../version.h"
#include "logo.h"

#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */
#define set_font ((const void *(*)(const void *))0x080153c5)  /* gives back the last one */
#define print_in ((void (*)(const char *, const void *, int, int))0x08016d45)
#define format ((int (*)(char *, const char *, ...))0x0801baed)
#define window ((void (*)(int, int, int, int))0x080118a5)     /* x0, x1, y0, y1 */
#define begin ((void (*)(void))0x08011ab1)                    /* the pixels follow, row by row */
#define pixels ((void (*)(const unsigned short *, int))0x080134f9)
#define SMALL ((const void *)0x08022e34)                      /* 6 x 8 */

#define GOLD 0x45bcf6                                         /* #f6bc45; the screen has 5, 6 and 5 bits, so it shows #f6ba41 */
#define GRAY 0x909090                                         /* as the small letters in the menu */
#define WHITE 0xffffff                                        /* what the screen starts with */
#define CENTRED 14
#define ALL_OF_IT 0x7fff

struct box { short x0, y0, x1, y1; };

__attribute__((naked, weak)) void logo_begins(void) { __asm__("nop\n bx lr"); }              /* power-head puts a branch here */

void draw_logo(void)                                          /* replaces the call that draws Xiegu's */
{
#define INK(red, green, blue) (red) | (green) << 5 | (blue) << 11
    static const unsigned short inks[2][4] = {{0, INK(10, 15, 3), INK(20, 31, 5), INK(30, 46, 8)}, {0, INK(10, 21, 10), INK(21, 42, 21), INK(31, 63, 31)}};
    unsigned short row[LOGO_WIDTH];
    const unsigned char *code = logo;
    logo_begins();
    window(LOGO_X, LOGO_X + LOGO_WIDTH - 1, logo_top(), logo_top() + LOGO_ROWS - 1);
    begin();
    for (int y = 0; y < LOGO_ROWS; y++) {
        for (int x = 0; x < LOGO_WIDTH; code++) {
            if (!*code)
                x = REFIT_X - 6;                              /* what is before that is still there */
            for (int n = *code & 63; n; n--, x++)             /* above and below the line the zero is golden */
                row[x] = inks[x >= REFIT_X || ((unsigned)(x - LINE_X) < LINE_WIDTH && y >= 10 && y < 40)][*code >> 6];
        }
        pixels(row, LOGO_WIDTH);
    }
}

static void print(const char *text, int top, int rows, unsigned colour)
{
    struct box box = {0, (short)top, 159, (short)(top + rows - 1)};
    set_colour(colour);
    print_in(text, &box, CENTRED, ALL_OF_IT);
}

void boot_words(void)                                         /* replaces both calls that draw the name: the callsign, or XIEGU */
{
    char detail[16];
    if (is_called())
        print((const char *)(CALLSIGN + 2), NAME_TOP, NAME_ROWS, GOLD);
    format(detail, "v%X.%X", MAJOR(VERSION), MINOR(VERSION));
    const void *font = set_font(SMALL);
    print(detail, detail_top(), DETAIL_ROWS, GRAY);
    set_font(font);
    set_colour(WHITE);
}
