/* CW volume, head unit V1.81, for KEY after FUNC, both knobs and the system menu: percent instead of stock's 0 to 15.
 *
 * A percent is what the ear makes of it. 10 dB less sound half as loud, so with stock's loudest as 100 % its default is 50 %, and its
 * quietest 14 %. The steps are finer at the low end, where one percent is much: no click changes the sound by more than 3 dB. */
#include "../direct.h"
#include "../cwvolume.h"
#include "../menu.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define WORD (*(volatile unsigned *)(SETTINGS + CW_VOLUME_WORD))
int clamp(int *, int, int, int) AT(0x080117a1);               /* value, change, lowest, highest */
int format(char *, const char *, ...) AT(0x0801baed);
void popup(void *, const char *, const char *, ...) AT(0x08009a55);
#define POPUP_CTX ((void *)0x20000224)

/* 23 dB + 10 dB * log2(percent / 100), in half dB of the amplifier: the nearest that cwvolume.h can say. Below -5 dB that is every 1.5 dB. */
static const struct { signed char percent, half_db; } steps[] = {
    {0, 0}, {5, -40}, {6, -34}, {7, -31}, {8, -28}, {9, -22}, {10, -19}, {12, -16}, {14, -10}, {16, -7}, {18, -3}, {20, 0},
    {25, 6}, {30, 11}, {35, 16}, {40, 20}, {45, 23}, {50, 26}, {55, 29}, {60, 31}, {65, 34}, {70, 36}, {75, 38}, {80, 40},
    {85, 41}, {90, 43}, {95, 45}, {100, 46}};
enum { LAST = sizeof steps / sizeof *steps - 1 };

static int step_now(int which)                                /* the nearest one, if stock or an older version has set it */
{
    unsigned word = WORD;
    int now = cw_half_db(word & 15) - cw_volume_cut(word), n = LAST;
    if (!(word & 15))
        return 0;
    while (n > 1 && steps[n].half_db + steps[n - 1].half_db > 2 * now)
        n--;
    return (void)which, n;
}

static void choose_step(int which, int n)
{
    int stock = 0, code = 0, half_db = steps[n].half_db;
    if (n && half_db <= cw_half_db(1)) {
        stock = 1;
        code = (cw_half_db(1) - half_db) / 3;
    } else if (n) {
        stock = (half_db + 17) / 4;                           /* the next one up */
        code = cw_half_db(stock) - half_db;
    }
    (void)which;
    WORD = (WORD & ~CW_VOLUME_BITS) | (unsigned)(code << CW_CUT_AT | stock);
}

static const char *step_name(int which, int n, char *room)
{
    (void)which;
    format(room, n ? "%d %%" : "Off", steps[n].percent);
    return room;
}
const struct setting cw_volume = {0, LAST, step_now, choose_step, step_name, 0};

/* Replaces the call of clamp() in stock's function for the CW volume. */
void turn_cw_volume(int *shown, int clicks)
{
    *shown = step_now(0);
    clamp(shown, clicks, 0, LAST);
    if (clicks)                                               /* 0 only shows it */
        choose_step(0, *shown);
}

void show_cw_volume(void)                                     /* and its popup; define-head has the same one when a knob gets this function */
{
    char room[16];
    popup(POPUP_CTX, "CW VOLUME", "%s", step_name(0, step_now(0), room));
}
