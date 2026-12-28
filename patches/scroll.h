/* Where the scope is, for the head's patches: zoom-head draws it there, scroll-head moves it. zoom.h says what a place is. */
#pragma once
#include "zoom.h"
enum scroll { CENTER, STRAIGHT, PUSH, PAGE, SCROLLS };
struct scope {
    unsigned magic;
    int place;                                                /* of the middle of pixel 80, a whole number of pixels from 0 Hz */
    unsigned char zoom;                                       /* that is for this span */
    unsigned char way : 4;                                    /* enum scroll */
    unsigned char stands : 4;                                 /* Push and Page, but not where they have to do as Straight does */
    unsigned char seen, still;                                /* scroll-head: where the dial was, and for how many pictures; GLIDES */
};
#define SCOPE ((volatile struct scope *)0x200098a0)           /* unused, after knob-head's. Not cleared at start-up */
#define SCOPE_MAGIC 0x53434f50
#define PLACE (*(const volatile unsigned *)(0x20005678 + PLACE_WORD))         /* which the levels are for, from the main unit */
#define ON_AIR (*(const volatile unsigned char *)0x200071c7)

/* 0 while the scope goes along with the dial. The main unit then shows what is sent that way, too, if it is not on the scope. */
static inline int at_a_place(void) { return SCOPE->magic == SCOPE_MAGIC && SCOPE->way != CENTER && !(ON_AIR && !PLACE); }
