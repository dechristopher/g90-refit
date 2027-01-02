/* XIT, main unit V1.81: the one place where the radio is tuned to the dial frequency to transmit now adds the offset, and the shift of FM repeaters (fm.h).
 * The band filters and the tuner's own carrier keep using the dial frequency, as they do with RIT. */
#include "../direct.h"
#include "../fm.h"
#include "../zoom.h"

#define FRAME ((const volatile unsigned char *)0x2000d968)    /* last good frame from the head */
#define OFFSETS (*(const volatile unsigned *)(FRAME + RIT_WORD))
long long to_double(int) AT(0x080045e5);                      /* soft float: the double comes back in r0 and r1 */

long long transmit_frequency(int dial) { return to_double(dial + xit_of(OFFSETS) + (fm_asked(FRAME) & SHIFTED ? SHIFT : 0)); }
