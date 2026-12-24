/* What can be set in a menu of the head. A patch only describes its setting; menu-head has the pages and lists, and draws them all.
 *
 * SETTINGS + 0x5c is saved with the VFO settings, stock leaves it 0, and it is never sent to the main unit. We keep a byte each for the
 * filter mode, the battery, the debounce time and the last span. They have other things in their upper bits. */
#pragma once
struct setting {
    int which;                                                /* for the functions, if several settings share them */
    int last;                                                 /* the choices are 0 to this one, in the order of the menu */
    int (*now)(int which);
    void (*choose)(int which, int n);                         /* takes effect at once; menu-head can put it back */
    const char *(*name)(int which, int n, char *room);        /* up to 13 letters; those that are not constant go into room[16] */
    void (*sample)(int y);                                    /* 0, or shows on 14 rows from y what the choice looks like */
};
#define OUR_BYTES ((unsigned char *)0x20005848)               /* SETTINGS + 0x5c: 0 = filter mode, 1 = battery, 2 = debounce, 3 = last zoom */
struct filter_byte { unsigned char mode : 2, peak : 2, off : 2, on : 2; };     /* the first one: filter-head, peak-head, power-head */
#define BATTERY_BITS 15                                       /* sidetone-head has bits 4 and 5 of that byte, clean-head bit 6, power-head bit 7 */

/* Two bytes more, in the saved copy of the zoom word (zoom.h). keyer-head fills these bits of the copy that is sent with other things. An
 * older head takes all of the word for the zoom: it starts at 48 kHz then, and forgets these with the next turn of the knob. Only bytes 1
 * and 2: a head from before the CW messages sends the word as it is, and byte 3 would start one. */
struct more { unsigned char dial : 2, license : 3, reduce : 1, amount : 2, notch : 1, : 7; };          /* dial-head, license-head, noise-head */
#define MORE ((struct more *)0x20005845)                      /* SETTINGS + ZOOM_WORD + 1 */
