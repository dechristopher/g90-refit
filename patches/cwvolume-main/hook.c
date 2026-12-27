/* CW volume, main unit V1.81: a new cut (cwvolume.h) is a new CW volume, too. Stock remembers the volume it has set in a byte, and this puts
 * the cut into its upper half. The cut itself is made in sidetone-main, where every block of the sidetone comes by. */
#include "../cwvolume.h"

/* Replaces "and r3,r7,#0xf" in the main loop, which then compares r3 with that byte and stores it. r7 = the word from the head. */
__attribute__((naked)) void cw_volume_now(void) { __asm__("ubfx r3, r7, #16, #8\n bfi r3, r7, #0, #4\n bx lr"); }
_Static_assert(CW_CUT_AT == 20 && CW_VOLUME_BITS == 0xf0000f, "that is what it takes");
