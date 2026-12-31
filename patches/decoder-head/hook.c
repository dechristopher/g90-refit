/* CW decoder line, head unit V1.81. Stock centres the text, so it grows both ways and is cut off at the left when it is long, and
 * it takes the place of the whole waterfall. Now it enters at the right, moves left, and leaves the top of the waterfall in view.
 * Prosigns are underlined, and what we send ourselves is amber, as in CW Focus.
 *
 * To make room, the spectrum gives up one of its six sections of 6 rows while the decoder is on. The trace is squeezed into the other
 * five, so nothing is cut off, and the labels at the top stay where they are. Band noise is at 8 of 36 levels, with peaks at 12 to 16,
 * and the RIT and XIT label ends 15 rows below the top: with one section less they stay apart, with two they would not. */

#include "../direct.h"
#include "../draw.h"
#include "../colours.h"
#include "../prosign.h"

enum { COLUMNS = 25, PITCH = 6, LEFT = 5 };                   /* pixels; 5 are free at the right, too */
#define RECEIVED 27                                           /* characters in a frame from the main unit */
#define TOP 107                                               /* of the waterfall, which goes down to 127; 113 in stock */
#define TEXT_TOP 119                                          /* the letters are 7 high; the last row of the font is for commas */
#define UNDERLINE 127                                         /* of prosigns. Nobody else draws on this row, or clears it */
#define ROWS (TEXT_TOP - 1 - TOP)                             /* of the waterfall that stay */

#define LEVELS ((const unsigned short *)0x20006f08)           /* what stock hands to its waterfall */
#define HISTORY ((unsigned short (*)[160])0x20005a5c)         /* stock's 15 rows, a ring */
#define NEWEST (*(unsigned char *)0x200001f8)                 /* the one to write next */
void print_char(int, int, int) AT(0x08016f55);
#define AMBER 0x00bfff
void lcd_window(int, int, int, int) AT(0x08011979);           /* x0, x1, y0, y1 */
void lcd_pixels(const unsigned short *, int) AT(0x08011a79);

#define FLAGS (*(unsigned *)(0x200057ec + 0x24))
#define DECODER 0x100000u
#define SPECTRUM_TOP 76
struct picture { int gap[2]; short width, height; };          /* of the graphics library, held in memory: 160 x 37 */
struct picture *lock(int) AT(0x08017ab9);
void unlock(struct picture **) AT(0x08017ad5);
void show(int, int, int) AT(0x08014661);                      /* copy it to the screen; x, y */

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

__attribute__((naked, weak)) void row_made(int row) { __asm__("nop\n bx lr"); }              /* license-head puts a branch here */

static void waterfall(void)                                   /* as stock does it, but draws fewer rows */
{
    int row = NEWEST;
    for (int x = 0; x < 160; x++)
        HISTORY[row][x] = lcd_colour(waterfall_colour(LEVELS[x] * 10));
    row_made(row);
    NEWEST = (unsigned char)(row ? row - 1 : 14);
    for (int i = 0; i < ROWS; i++, row = row == 14 ? 0 : row + 1) {
        lcd_window(0, 159, TOP + i, TOP + 1 + i);
        lcd_pixels(HISTORY[row], 160);
    }
}

/* cwview-head puts a branch to its own here: a bit for each character of the frame that is our own, bit 0 = the last one. */
__attribute__((naked, weak)) unsigned whose_text(void) { __asm__("movs r0, #0\n bx lr"); }

void decoder_line(const char *text)                           /* the font is set */
{
    char line[COLUMNS];
    unsigned short row[160];
    unsigned whose = whose_text(), theirs = decoder_colour(), colours[COLUMNS];
    int length = 0, at = COLUMNS;
    for (int x = 0; x < 160; x++)
        row[x] = 0;
    while (length < RECEIVED && text[length])
        length++;
    while (at) {                                              /* from the right */
        unsigned c = length ? (unsigned char)text[--length] : ' ', colour = whose >> (RECEIVED - 1 - length) & 1 ? AMBER : theirs;
        if (c - 1 >= PROSIGNS) {
            line[--at] = (char)c;
            colours[at] = colour;
            continue;
        }
        const char *letters = prosign_letters[c - 1];
        int n = letters[2] ? 3 : 2;
        if (n > at) {                                         /* no room for all of it, so none of it */
            length = 0;
            continue;
        }
        for (int x = 0; x < PITCH * n - 1; x++)               /* so there is a gap between two prosigns */
            row[LEFT + PITCH * (at - n) + x] = lcd_colour(colour);
        while (n) {
            line[--at] = letters[--n];
            colours[at] = colour;
        }
    }
    waterfall();
    for (int i = 0; i < COLUMNS; i++) {
        set_colour(colours[i]);
        print_char(line[i], LEFT + PITCH * i, TEXT_TOP);
    }
    lcd_window(0, 159, UNDERLINE, UNDERLINE + 1);
    lcd_pixels(row, 160);
}
