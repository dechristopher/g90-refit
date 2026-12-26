/* Settings of ours that did not fit into the few bytes that stock has left in its own (menu.h). saved-head saves and loads them together with
 * stock's, in the same page of the flash. After a firmware without this has saved, all bits are 1: "never saved". */
#pragma once
struct saved {
    unsigned short notch[4];                                  /* notch-head */
    unsigned char favorites[80];                              /* menu-head: numbers of settings, in the order in which they were pinned */
};
#define SAVED ((volatile struct saved *)0x20008880)           /* keyer-head makes room here, 0x80 bytes, and notch-head's follows */
