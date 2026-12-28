/* Supply voltage, head unit V1.81: the reading at the top right turns amber when the battery is getting low, and red when it is nearly
 * empty. A line in the system menu says what kind of battery it is.
 *
 * The limits are for a battery at rest or receiving. The radio needs 10.5 V, also while transmitting, when the voltage is lower. So
 * the red limit of 3 Li-ion cells is well above where they are empty. Four of them are not in the list: full, they have 16.8 V, and
 * the radio takes 16.5 V at most.
 *
 * The main unit sends one raw sample with every frame, so the readings vote: a colour changes after about two seconds of more
 * readings for it than against it. While transmitting, and just after, the battery sags, so nothing is counted.
 *
 * "Low Batt Power" is the most that is sent from red on, until the voltage is white again: a battery recovers a little when less is asked
 * of it, and must not get the full power again for that. The setting for the power stays as it is. Only the frame to the main unit has
 * less, and a window says so, once when it begins, and in place of stock's when POW is pressed. */

#include "../menu.h"
#include "../messages.h"
#include "../milliwatt.h"
#include "../saved.h"

#define VOLTS (*(const unsigned char *)0x2000567b)            /* in tenths, as shown */
#define TRANSMITTING (*(const unsigned *)0x20005680 >> 30 & 1)        /* in the same frame */
#define WATTS (*(const volatile unsigned char *)0x20005818)   /* SETTINGS + 0x2c: what is set */
#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */
#define format ((int (*)(char *, const char *, ...))0x0801baed)
#define popup ((void (*)(void *, const char *, const char *, ...))0x08009a55)
#define POPUP_CTX ((void *)0x20000224)
#define DIAL_FUNCTION (*(volatile int *)0x200071b0)           /* 0 = tuning */
#define POPUP_SHOWN (*(volatile unsigned char *)0x200071c6)   /* stock then puts the filter icon back after ... */
#define POPUP_TIME (*(volatile int *)0x200071bc)              /* ... so many ticks. It also runs when the window is closed already */

enum { BACK = 2, NO_READING = 50 };                           /* tenths of a volt; BACK: this much more to go back */
enum { VOTES = 47, SETTLE = 12 };                             /* frames, of 85 ms */
enum { MOST_WATTS = 20, NEWS = 8000 };                          /* ticks of half a ms */

struct supply {
    unsigned char level : 2, settle : 4;                      /* level: of colours[] */
    unsigned char low : 1, news : 1;                          /* it has been red, and not white since; and nobody has been told yet */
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
    SUPPLY->level = SUPPLY->low = 0;                          /* start again from white */
    SUPPLY->votes = 0;
}
static const char *battery_name(int which, int n, char *room) { return (void)which, (void)room, batteries[n].name; }
const struct setting battery_type = {0, BATTERIES - 1, battery_now, choose_battery, battery_name, 0};

/* ---- less power from a low battery ---- */

static int most_now(int which) { return (void)which, NEWER->low_power <= MOST_WATTS ? NEWER->low_power : 0; }          /* 255 = never saved */
static void choose_most(int which, int watts) { (void)which, NEWER->low_power = (unsigned char)watts; }
static const char *most_name(int which, int watts, char *room) { return (void)which, watts ? format(room, "%d W", watts), room : "Off"; }
const struct setting low_power = {0, MOST_WATTS, most_now, choose_most, most_name, 0};

unsigned allowed_power(unsigned watts)                        /* for the main unit; timer interrupt */
{
    unsigned most = (unsigned)most_now(0);
    return SUPPLY->low && most && watts > most ? most : watts;
}

void tell_news(void)                                          /* every pass of the main loop, if no message is being sent */
{
    struct supply *s = SUPPLY;
    if (!s->news || DIAL_FUNCTION || (POPUP_SHOWN && POPUP_TIME) || TRANSMITTING)              /* not in the middle of something else */
        return;
    s->news = 0;
    if (allowed_power(WATTS) == WATTS)
        return;
    popup(POPUP_CTX, "LOW BATT", "MAX %dW", allowed_power(WATTS));
    POPUP_SHOWN = 1;
    POPUP_TIME = NEWS;
}

void show_power(void *ctx, const char *title, const char *number, int watts)                   /* the window of the POW button */
{
    int allowed = (int)allowed_power((unsigned)watts);
    if (watts == 1 && less_than_1_w())
        popup(ctx, title, "0.%dW", tenths_of_a_watt[less_than_1_w()]);
    else if (allowed < watts)
        popup(ctx, title, "%d>%dW", watts, allowed);
    else
        popup(ctx, title, number, watts);
}

/* ---- the colour ---- */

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
            if (s->level == 0)
                s->low = s->news = 0;
            if (s->level == 2 && !s->low)
                s->low = s->news = 1;
        }
    }
    set_colour(colours[s->level]);
}
