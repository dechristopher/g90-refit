/* The start-up screen: boot-head draws it, power-head moves it. The logo, below it the callsign if one is saved, and the version in small
 * letters. Without a callsign the other two move together, so that all of it is in the middle again. */
#pragma once
enum { LOGO_X = 25, LOGO_WIDTH = 110, LOGO_ROWS = 50, NAME_TOP = 81, NAME_ROWS = 14, DETAIL_ROWS = 8 };
enum { LETTER = 25, LETTER_PITCH = 29, REFIT_X = 89 };        /* in the logo: the three of G90, and where REFIT begins */
enum { LINE_X = 69, LINE_WIDTH = 3, LINE_Y = 16, LINE_HEIGHT = 18 };          /* the white line in its zero */
#define CALLSIGN ((const int *)0x2000587c)                    /* 0xaa if there is one, and its length */
static inline int is_called(void) { return CALLSIGN[0] == 0xaa; }
static inline int logo_top(void) { return is_called() ? 19 : 28; }
static inline int detail_top(void) { return is_called() ? 101 : 93; }
