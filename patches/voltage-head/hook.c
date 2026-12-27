/* Supply voltage, head unit V1.81: the reading at the top right turns amber when the battery is getting low, and red when it is nearly
 * empty. A line in the system menu says what kind of battery it is.
 *
 * The limits are for a battery at rest or receiving. The radio needs 10.5 V, also while transmitting, when the voltage is lower. So
 * the red limit of 3 Li-ion cells is well above where they are empty. Four of them are not in the list: full, they have 16.8 V, and
 * the radio takes 16.5 V at most.
 *
 * The main unit sends one raw sample with every frame, so the readings vote: a colour changes after about two seconds of more
 * readings for it than against it. While transmitting, and just after, the battery sags, so nothing is counted. */

#include "../menu.h"

#define VOLTS (*(const unsigned char *)0x2000567b)            /* in tenths, as shown */
#define TRANSMITTING (*(const unsigned *)0x20005680 >> 30 & 1)        /* in the same frame */
#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */

enum { BACK = 2, NO_READING = 50 };                           /* tenths of a volt; BACK: this much more to go back */
enum { VOTES = 47, SETTLE = 12 };                             /* frames, of 85 ms */

struct supply {
    unsigned char level : 2, settle : 6;                      /* level: of colours[] */
    signed char votes;                                        /* for a worse level, or if negative for a better one */
};
#define SUPPLY ((struct supply *)0x2000885e)                  /* after USER of volume-head; keyer-head makes room here */
_Static_assert(sizeof(struct supply) == 2, "keyer-head reserves this much");

static const unsigned colours[] = {0xffffff, 0x00bfff, 0x4040ff};
static const struct battery {
    const char *name;
    unsigned char below[3];                                   /* tenths of a volt: amber, red, and nothing is worse than red */
} batteries[] = {{"LiFePO4", {120, 115, 0}}, {"Li-ion 3S", {111, 108, 0}}, {"Lead-acid", {122, 118, 0}}, {"Off", {0, 0, 0}}};
enum { BATTERIES = sizeof batteries / sizeof *batteries };

static int battery_now(int which)
{
    int n = OUR_BYTES[1] & BATTERY_BITS;
    return (void)which, n < BATTERIES ? n : 0;
}
static void choose_battery(int which, int n)
{
    (void)which;
    OUR_BYTES[1] = (unsigned char)((OUR_BYTES[1] & ~BATTERY_BITS) | n);
    SUPPLY->level = 0;                                        /* start again from white */
    SUPPLY->votes = 0;
}
static const char *battery_name(int which, int n, char *room) { return (void)which, (void)room, batteries[n].name; }
const struct setting battery_type = {0, BATTERIES - 1, battery_now, choose_battery, battery_name, 0};

void voltage_colour(void)                                     /* once for each frame; stock then prints the number and its V */
{
    struct supply *s = SUPPLY;
    const unsigned char *below = batteries[battery_now(0)].below;
    int volts = VOLTS;
    if (TRANSMITTING) {
        s->settle = SETTLE;
    } else if (s->settle) {
        s->settle--;
    } else if (volts >= NO_READING) {
        if (volts < below[s->level])
            s->votes++;
        else if (s->level && volts >= below[s->level - 1] + BACK)
            s->votes--;
        else if (s->votes)
            s->votes += s->votes < 0 ? 1 : -1;
        if (s->votes >= VOTES || s->votes <= -VOTES) {
            s->level += s->votes > 0 ? 1 : -1;
            s->votes = 0;
        }
    }
    set_colour(colours[s->level]);
}
