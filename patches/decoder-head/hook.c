/* CW decoder line, head unit V1.81. Stock centres the text, so it grows both ways and is cut off at the left when it is long, and
 * it takes the place of the whole waterfall. Now it enters at the right, moves left, and leaves the top of the waterfall in view. */

#define COLUMNS 25                                            /* of 6 pixels, 5 free at either end */
#define RECEIVED 27                                           /* characters in a frame from the main unit */
#define TOP 113                                               /* of the waterfall, which goes down to 127 */
#define TEXT_TOP 120                                          /* the letters are 7 high; the last row of the font is for commas */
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
    int length = 0;
    while (length < RECEIVED && text[length])
        length++;
    for (int i = 0, from = length - COLUMNS; i < COLUMNS; i++, from++)
        line[i] = from < 0 ? ' ' : text[from];
    line[COLUMNS] = 0;
    waterfall();
    print(line, 5, TEXT_TOP);
}
