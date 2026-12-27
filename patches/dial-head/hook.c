/* "Fast Dial" in the system menu, head unit V1.81: spun quickly, the dial goes further with each click. Off is stock, where 30 clicks are
 * always 30 steps, and what a radio has that never saved it.
 *
 * Only tuning gets faster, not what else the dial can set. Turned slowly, it is as exact as ever. The frequency moves in whole steps, so
 * its last digits stay what they were. */
#include "../menu.h"

#define SETTINGS 0x200057ec
#define FLAGS (*(volatile unsigned *)(SETTINGS + 0x24))
#define MEMORY 0x40u                                          /* a memory is selected: the dial goes through them */
#define STEP (*(const unsigned char *)(SETTINGS + 0x34))      /* a click is 10 Hz for 0, 100 Hz for 1, and so on */
#define TICKS (*(volatile unsigned *)0x200055d4)              /* 2000 a second */

enum { OFF, LOW, MEDIUM, HIGH };
enum { SLOW = 15, WINDOW = 128, UNIT = 16, ONE = 256, FURTHEST = 10000 };     /* clicks in 1000 ticks; ticks; FURTHEST: Hz a click may go */

static const struct strength {
    const char *name;
    short every, most;                                        /* one step more for so many clicks above SLOW; steps a click at most */
} strengths[] = {{"Off", 0, 1}, {"Low", 20, 4}, {"Medium", 10, 8}, {"High", 5, 16}};

static int strength_now(int which) { return (void)which, MORE->dial; }
static void choose_strength(int which, int n) { (void)which, MORE->dial = (unsigned char)(n & 3); }
static const char *strength_name(int which, int n, char *room) { return (void)which, (void)room, strengths[n].name; }
const struct setting fast_dial = {0, HIGH, strength_now, choose_strength, strength_name, 0};

struct spin {
    unsigned at;                                              /* TICKS at the last click */
    short recent, left;                                       /* clicks of the last WINDOW, in 1 / UNIT, which die away; 1 / ONE steps not yet done */
};
#define SPIN ((struct spin *)0x20008878)                      /* 0 after power-on; keyer-head makes room here */

int faster(int clicks)                                        /* define-head asks when the dial tunes. How many steps it is to go */
{
    const struct strength *s = &strengths[MORE->dial];
    struct spin *spin = SPIN;
    unsigned since = TICKS - spin->at;
    int recent = spin->recent, most = s->most, limit = FURTHEST / 10;
    if (!s->every || !clicks || FLAGS & MEMORY)
        return clicks;
    for (int i = STEP; i > 0; i--)
        limit /= 10;
    if (most > limit)
        most = limit;
    recent = since < WINDOW ? recent - recent * (int)since / WINDOW : 0;
    if ((recent ^ clicks) < 0)                                /* the other way: that is aiming */
        recent = 0;
    recent += clicks * UNIT;
    recent = recent > 4095 ? 4095 : recent < -4095 ? -4095 : recent;
    int speed = (recent < 0 ? -recent : recent) * 1000 / (UNIT * WINDOW), many = ONE + (speed - SLOW) * ONE / s->every;
    if (many > most * ONE)
        many = most * ONE;
    if (many <= ONE)
        many = ONE, spin->left = 0;
    else if ((spin->left ^ clicks) < 0)
        spin->left = 0;
    int steps = clicks * many + spin->left;
    spin->at += since;
    spin->recent = (short)recent;
    spin->left = (short)(steps % ONE);
    return steps / ONE;
}
