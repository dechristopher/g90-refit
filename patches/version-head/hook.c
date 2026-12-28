/* The Version line of the system menu, head unit V1.81: our own version, and where it comes from. The main unit sends its own. */
#include "../version.h"

const char version_text[] = BUILT_FROM ", from V1.81";            /* 26 letters at most fit. Stock has the date of its build there */
const char version_number[] = "%X.%X";                        /* for both units; stock has "%-2X.%2X", which only suits 1.81 */

__attribute__((naked)) void app_version(void)                 /* replaces movs r3,#0x81 and movs r2,#1 */
{
    __asm__("movw r3, %0\n movs r2, %1\n bx lr" : : "i"(MINOR(VERSION)), "i"(MAJOR(VERSION)));
}

__attribute__((naked)) void main_version(void)                /* replaces ubfx r3,r2,#16,#8. Stock takes the 8 bits above for r2 after that */
{
    __asm__("lsrs r3, r2, #28\n itee eq\n ubfxeq r3, r2, #16, #8\n ubfxne r3, r2, #16, #12\n lsrne r2, r2, #4\n bx lr");
}
