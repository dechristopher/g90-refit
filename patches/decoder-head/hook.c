/* CW decoder line, head unit V1.81. Stock centres the text, so it grows both ways and is cut off at the left when it is long, and
 * it takes the place of the whole waterfall. Now it enters at the right, moves left, and leaves the top of the waterfall in view.
 * Prosigns are underlined. */

#include "../prosign.h"

enum { COLUMNS = 25, PITCH = 6, LEFT = 5 };                   /* pixels; 5 are free at the right, too */
#define RECEIVED 27                                           /* characters in a frame from the main unit */
#define TOP 113                                               /* of the waterfall, which goes down to 127 */
#define TEXT_TOP 119                                          /* the letters are 7 high; the last row of the font is for commas */
#define UNDERLINE 127                                         /* of prosigns. Nobody else draws on this row, or clears it */
#define GREEN 0x07e0
#define ROWS (TEXT_TOP - 1 - TOP)                             /* of the waterfall that stay */

#define LEVELS ((const unsigned short *)0x20006f08)           /* what stock hands to its waterfall */
#define HISTORY ((unsigned short (*)[160])0x20005a5c)         /* stock's 15 rows, a ring */
#define NEWEST (*(unsigned char *)0x200001f8)                 /* the one to write next */
#define COLOURS ((const unsigned *)0x0801f1d4)                /* 0xRRGGBB */
#define lcd_window ((void (*)(int, int, int, int))0x08011979) /* x0, x1, y0, y1 */
#define lcd_pixels ((void (*)(const unsigned short *, int))0x08011a79)
#define print ((void (*)(const char *, int, int))0x08016d95)

static void waterfall(void)                                   /* as stock does it, but draws fewer rows */
{
    int row = NEWEST;
    for (int x = 0; x < 160; x++) {
        unsigned level = LEVELS[x] * 10u, c = COLOURS[level < 0x17f ? level : 0x17f];
        HISTORY[row][x] = (unsigned short)((c >> 8 & 0xf800) | (c >> 5 & 0x7e0) | (c >> 3 & 0x1f));
    }
    NEWEST = (unsigned char)(row ? row - 1 : 14);
    for (int i = 0; i < ROWS; i++, row = row == 14 ? 0 : row + 1) {
        lcd_window(0, 159, TOP + i, TOP + 1 + i);
        lcd_pixels(HISTORY[row], 160);
    }
}

void decoder_line(const char *text)                           /* font and colour are set */
{
    char line[COLUMNS + 1];
    unsigned short row[160];
    int length = 0, at = COLUMNS;
    for (int x = 0; x < 160; x++)
        row[x] = 0;
    while (length < RECEIVED && text[length])
        length++;
    line[at] = 0;
    while (at) {                                              /* from the right */
        unsigned c = length ? (unsigned char)text[--length] : ' ';
        if (c - 1 >= PROSIGNS) {
            line[--at] = (char)c;
            continue;
        }
        const char *letters = prosign_letters[c - 1];
        int n = letters[2] ? 3 : 2;
        if (n > at) {                                         /* no room for all of it, so none of it */
            length = 0;
            continue;
        }
        for (int x = 0; x < PITCH * n - 1; x++)               /* so there is a gap between two prosigns */
            row[LEFT + PITCH * (at - n) + x] = GREEN;
        while (n)
            line[--at] = letters[--n];
    }
    waterfall();
    print(line, LEFT, TEXT_TOP);
    lcd_window(0, 159, UNDERLINE, UNDERLINE + 1);
    lcd_pixels(row, 160);
}
