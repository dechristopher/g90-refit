/* Back to receiving, main unit V1.81: first the transmitter goes off, and then the radio is tuned.
 *
 * Stock does it the other way round. It tunes to where the receiver listens, which takes about 1 ms, then switches the amplifier off and lets go of the
 * relay for the antenna, which needs up to 5 ms. So for a moment the transmitter is on the air in another place. In CW that is one pitch away, where
 * the rest of the carrier that the mixer lets through is heard as a click. In FM it is all of the carrier: 100 Hz away in stock, and 100 kHz with FM Shift.
 * In CW the amplifier is usually off by then, because the audio interrupt does that 68 ms after the last element. With BK Delay 0 it is not, nor with a
 * straight key.
 *
 * Here it is tuned when the relay has opened. Stock does all of it once more and waits for 10 ms. patch.toml takes the time for the relay out of that. */
#include "../direct.h"

#define PORT_C 0x40020800
#define PORT_D 0x40020c00
enum { AMPLIFIER_OFF = 2, ANTENNA = 1 };                      /* PC1, high; PD0, high while it transmits */
enum { OPENS = 7 };                                           /* for stock's function, which waits for 1 ms less */
void set_pin(unsigned, unsigned) AT(0x08012539);
void clear_pin(unsigned, unsigned) AT(0x08012557);
void delay_ms(int) AT(0x0800dfad);
long long to_double(int) AT(0x080045e5);                      /* soft float: the double comes back in r0 and r1 */

long long receive_frequency(int hz)                           /* stock makes a double of it, and tunes the radio to that */
{
    set_pin(PORT_C, AMPLIFIER_OFF);
    clear_pin(PORT_D, ANTENNA);
    delay_ms(OPENS);
    return to_double(hz);
}
