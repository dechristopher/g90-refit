/* The power below 1 W, head unit V1.81: 0.5, 0.2 and 0.1 W come after 1 W, with the POW button, "PO Level" on a knob and in the menu. Stock's byte
 * is 1 then, and which one it is stays in a byte of ours. CAT only knows stock's: with 1 W it is again what it was. */
#include "../direct.h"
#include "../menu.h"
#include "../milliwatt.h"
#include "../saved.h"

_Static_assert(0x20008948 + __builtin_offsetof(struct newer, less_power) == 0x2000894f, "LESS_POWER");

#define WATTS (*(volatile unsigned char *)0x20005818)         /* SETTINGS + 0x2c */
int format(char *, const char *, ...) AT(0x0801baed);
int clamp(int *, int, int, int) AT(0x080117a1);               /* value, change, lowest, highest */
enum { MOST_WATTS = 20, ONE_WATT = MILLIWATTS - 1, LAST = ONE_WATT - 1 + MOST_WATTS };         /* the choices: 0.1, 0.2, 0.5, then 1 W and so on */

static int power_choice(int which)
{
    int less = less_than_1_w(), watts = WATTS;
    (void)which;
    return less ? ONE_WATT - less : ONE_WATT - 1 + (watts < 1 ? 1 : watts > MOST_WATTS ? MOST_WATTS : watts);
}
static void choose_power(int which, int n)
{
    int watts = n - (ONE_WATT - 1);
    (void)which;
    if (watts < 1 && !main_unit_knows_less())
        watts = 1;                                            /* it would send 1 W */
    LESS_POWER = (unsigned char)(watts < 1 ? ONE_WATT - n : NOT_LESS);
    WATTS = (unsigned char)(watts < 1 ? 1 : watts);
}
static const char *power_name(int which, int n, char *room)
{
    int watts = n - (ONE_WATT - 1);
    (void)which;
    if (watts < 1)
        format(room, "0.%d W", tenths_of_a_watt[ONE_WATT - n]);
    else
        format(room, "%d W", watts);
    return room;
}
const struct setting sent_power = {0, LAST, power_choice, choose_power, power_name, 0};

unsigned less_for_the_main_unit(void) { return (unsigned)less_than_1_w(); }                    /* timer interrupt */

/* Instead of clamp(&watts, steps, 1, 20). Stock puts the number into its byte then, and shows it. CW Focus looks at what clamp() gets, for the bar
 * in its window. */
int next_power(int *watts, int steps)
{
    int n = power_choice(0);
    clamp(&n, steps, main_unit_knows_less() ? 0 : ONE_WATT, LAST);
    choose_power(0, n);
    return *watts = WATTS;
}
