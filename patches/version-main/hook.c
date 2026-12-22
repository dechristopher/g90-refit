/* The main unit's version, V1.81. The number goes into every frame to the head, and into a line on the serial port. The text comes with
 * the number, when the head asks for it. */
#include "../version.h"

const char version_text[] = "from V1.81, %s";                 /* the date of stock's build follows: 32 bytes at most in all */

__attribute__((naked)) void frame_version(void)               /* into the high half of r3; replaces two orr */
{
    __asm__("movt r3, %0\n bx lr" : : "i"(VERSION));
}

__attribute__((naked)) void serial_version(void)              /* replaces movw r3,#0x181 */
{
    __asm__("movw r3, %0\n bx lr" : : "i"(VERSION));
}
