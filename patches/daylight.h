/* Dark on light instead of light on dark: daylight-head turns the colours round on their way to the screen. */
#pragma once
#define ON_THE_WAY (*(volatile unsigned char *)0x20008876)    /* what happens to pixels there. 0 after power-on; keyer-head makes room here */
enum { KEPT = 1, TURNED = 2 };                                /* they are kept in memory, see power-head; they get daylight's colours */

void use_daylight(void);                                      /* as the setting says, from the next pixel on */
unsigned short by_day(unsigned short colour);                 /* red in the lowest 5 bits, 6 of green, 5 of blue */
void send_repeat_by_day(const unsigned short *from, int count);
void send_pixels_by_day(const unsigned short *from, int count);
