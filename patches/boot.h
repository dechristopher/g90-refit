/* The start-up screen: boot-head draws the words, power-head moves it all. Rows of the screen, from the top; 25 to 101 are lit, so it is in
 * the middle. The logo is stock's bitmap of 48 x 48, less the rows of it that are empty. */
#pragma once
enum { LOGO_X = 53, LOGO_WIDTH = 48, LOGO_TOP = 25, LOGO_ROWS = 45, NAME_TOP = 75, NAME_ROWS = 14, DETAIL_TOP = 95, DETAIL_ROWS = 8 };
#define PROJECT "G90 Refit"
#define CALLSIGN ((const int *)0x2000587c)                    /* 0xaa if there is one, and its length */
