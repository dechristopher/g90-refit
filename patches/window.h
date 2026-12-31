/* What a small window says, for both screens: cwview-head reads what stock is about to show, and gives it the names of the menu. It has the parts to
 * draw it, too, and usual-head draws the window of the usual screen with them. */
#pragma once

struct small_window {
    char title[12], value[16];
    unsigned ink;                                             /* green; amber or red for a warning */
    unsigned char part, middle;                               /* where the value is between its limits, of BAR, or NO_BAR; the bar begins in the middle */
};
enum { BAR = 42, NO_BAR = 255 };

void draw_title(const char *title, int x1, int y, unsigned ink);              /* 8 rows; ends at x1 */
void draw_value(const char *value, int x0, int x1, int y, unsigned ink);      /* 14 rows */
void draw_bar(int part, int middle, int x1, int y);           /* 6 rows */
