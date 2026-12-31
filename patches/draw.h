/* Drawing with Xiegu's graphics library, and the few helpers that everybody needs. The head has each of them once, however many patches use it:
 * The build tool finds that they are the same (internal/firmware/linker.go). So change them here, and do not copy them.
 *
 * Colours are 0xBBGGRR. What is drawn goes to the screen at once, except where stock has made a picture in memory the target. */
#pragma once
#include "direct.h"

const void *set_font(const void *) AT(0x080153c5);           /* gives back the last one */
void set_colour(unsigned) AT(0x080153e1);
void set_background(unsigned) AT(0x080153dd);
void print(const char *, int, int) AT(0x08016d95);            /* x, y */
void fill(int, int, int, int) AT(0x080161ed);                 /* x0, y0, x1, y1 */
void clear_with_background(void) AT(0x0801720d);              /* with the paper of what was written last, whatever that is */
void window(int, int, int, int) AT(0x080118a5);               /* x0, x1, y0, y1: for pixels, past the library */
void begin_pixels(void) AT(0x08011ab1);                       /* they follow, row by row */
void send_pixels(const unsigned short *, int) AT(0x080134f9);

struct font { const void *address; unsigned char width, height; };
static const struct font tiny = {(const void *)0x08023788, 4, 6}, small = {(const void *)0x08022e34, 6, 8}, large = {(const void *)0x080210ac, 8, 14};

#define HELPER static inline __attribute__((noinline))        /* inline only means that it is no mistake not to use it */

HELPER void clear_screen(void)
{
    set_background(0);
    clear_with_background();
}
HELPER int length(const char *s)
{
    int n = 0;
    while (s[n])
        n++;
    return n;
}
HELPER void box(int x0, int y0, int x1, int y1, unsigned colour)              /* nothing if it ends before it begins */
{
    set_colour(colour);
    if (x0 <= x1 && y0 <= y1)
        fill(x0, y0, x1, y1);
}
HELPER void write(const char *s, int x, int y, const struct font *f, unsigned ink, unsigned paper)           /* covers what was there */
{
    set_font(f->address);
    set_colour(ink);
    set_background(paper);
    print(s, x, y);
}
HELPER void write_small(const char *s, int x, int y, unsigned ink) { write(s, x, y, &small, ink, 0); }       /* on black */
HELPER void write_large(const char *s, int x, int y, unsigned ink) { write(s, x, y, &large, ink, 0); }
