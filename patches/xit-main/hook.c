/* XIT, main unit V1.81: the one place where the radio is tuned to the dial frequency to transmit now adds the offset.
 * The band filters and the tuner's own carrier keep using the dial frequency, as they do with RIT. */
#include "../direct.h"
#include "../zoom.h"

#define WORD(off) (*(volatile unsigned *)(0x2000d968 + (off)))                  /* last good frame from the head */
long long to_double(int) AT(0x080045e5);                      /* soft float: the double comes back in r0 and r1 */

long long transmit_frequency(int dial) { return to_double(dial + xit_of(WORD(RIT_WORD))); }
