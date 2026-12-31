/* The power below 1 W, head unit V1.81: 0.5, 0.2 and 0.1 W come after 1 W, with the POW button, "Power" on a knob and in the menu. Stock's byte
 * is 1 then, and which one it is stays in a byte of ours. CAT only knows stock's: with 1 W it is again what it was. */
#include "../direct.h"
#include "../menu.h"
#include "../define.h"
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

/* ---- "Low Power" ---- */

static int low_now(int which)
{
    int n = LATEST->low_power;
    return (void)which, n > LAST ? ONE_WATT : n;
}
static void choose_low(int which, int n) { (void)which, LATEST->low_power = (unsigned)n & 31; }
const struct setting button_power = {0, LAST, low_now, choose_low, power_name, 0};

/* A button goes to that power, and back to what it was before. Whatever has been set by hand in the meantime is the usual power next time. Without
 * one it stays low: more power than the user has ever chosen would be a surprise for the antenna. */
int low_and_back(void)
{
    char room[16];
    int now = power_choice(0), low = low_now(0), usual = LATEST->usual_power;
    if (low < ONE_WATT && !main_unit_knows_less())
        low = ONE_WATT;                                       /* or that would be taken for the usual one next time */
    if (now != low)
        LATEST->usual_power = (unsigned)now & 31;
    choose_power(0, now != low ? low : usual <= LAST ? usual : low);
    return brief_popup("POWER", power_name(0, power_choice(0), room));
}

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
