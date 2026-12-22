/* CW decoder line, head unit V1.81. Stock centres the text, so it grows both ways and is cut off at the left when it is long, and
 * it takes the place of the whole waterfall. Now it enters at the right, moves left, and leaves the top of the waterfall in view.
 * Prosigns are underlined.
 *
 * To make room, the spectrum gives up one of its six sections of 6 rows while the decoder is on. The trace is squeezed into the other
 * five, so nothing is cut off, and the labels at the top stay where they are. Band noise is at 8 of 36 levels, with peaks at 12 to 16,
 * and the RIT and XIT label ends 15 rows below the top: with one section less they stay apart, with two they would not. */

#include "../prosign.h"

enum { COLUMNS = 25, PITCH = 6, LEFT = 5 };                   /* pixels; 5 are free at the right, too */
#define RECEIVED 27                                           /* characters in a frame from the main unit */
#define TOP 107                                               /* of the waterfall, which goes down to 127; 113 in stock */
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

#define FLAGS (*(unsigned *)(0x200057ec + 0x24))
#define DECODER 0x100000u
#define SPECTRUM_TOP 76
struct picture { int gap[2]; short width, height; };          /* of the graphics library, held in memory: 160 x 37 */
#define lock ((struct picture *(*)(int))0x08017ab9)
#define unlock ((void (*)(struct picture **))0x08017ad5)
#define show ((void (*)(int, int, int))0x08014661)            /* copy it to the screen; x, y */

static int resize(int handle, int height)                     /* returns the old height */
{
    struct picture *p = lock(handle);
    int old = p->height;
    p->height = (short)height;
    unlock(&p);
    return old;
}

void show_spectrum(int handle, int x, int y)
{
    if (!(FLAGS & DECODER)) {
        show(handle, x, y);
        return;
    }
    int height = resize(handle, TOP - SPECTRUM_TOP);          /* the rows below are drawn as ever, but stay in memory */
    show(handle, x, y);
    resize(handle, height);
}

int trace_row(int level)                                      /* stock: 36 - level, then limited to 1 ... 36 */
{
    return FLAGS & DECODER ? TOP - SPECTRUM_TOP - 1 - (level * 5 + 3) / 6 : 36 - level;
}

/* Replaces "rsb r5,r5,#36; sxth r5,r5" in the stock painter, for the first column and for the others. */
__attribute__((naked)) void trace(void) { __asm__("push {r4, lr}\n mov r0, r5\n bl trace_row\n sxth r5, r0\n pop {r4, pc}"); }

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
