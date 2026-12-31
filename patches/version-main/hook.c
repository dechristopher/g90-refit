/* The main unit's version, V1.81. The number goes into every frame to the head, and into a line on the serial port. The text comes with
 * the number, when the head asks for it, and so does the day on which this unit was flashed. */
#include "../direct.h"
#include "../version.h"
#include "../flashed.h"

const char version_text[] = BUILT_FROM ", from V1.81";            /* as in menu-head, which shows it up to the comma */

int print(char *to, int size, const char *format, ...) AT(0x08014319);
void about_this_unit(char *to, int size, const char *format)  /* start-up; replaces a call of print. to: all 0 */
{
    _Static_assert(sizeof version_text <= FLASHED_YEAR, "the day comes behind it");
    print(to, size, format);
    to[FLASHED_YEAR] = (char)flashed.year;
    to[FLASHED_MONTH] = (char)flashed.month;
    to[FLASHED_DAY] = (char)flashed.day;
}

__attribute__((naked)) void frame_version(void)               /* into the high half of r3; replaces two orr */
{
    __asm__("movt r3, %0\n bx lr" : : "i"(VERSION));
}

__attribute__((naked)) void serial_version(void)              /* replaces movw r3,#0x181 */
{
    __asm__("movw r3, %0\n bx lr" : : "i"(VERSION));
}
