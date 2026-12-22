/* The Version line of the system menu, head unit V1.81: our own version, and where it comes from. The main unit sends its own. */
#include "../version.h"

const char version_text[] = "from V1.81, %s";                 /* the date of stock's build follows: 31 characters at most in all */
const char version_number[] = "%X.%X";                        /* for both units; stock has "%-2X.%2X", which only suits 1.81 */

__attribute__((naked)) void app_version(void)                 /* replaces movs r3,#0x81 and movs r2,#1 */
{
    __asm__("movs r3, %0\n movs r2, %1\n bx lr" : : "i"(VERSION & 255), "i"(VERSION >> 8));
}
