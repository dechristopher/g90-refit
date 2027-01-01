/* "Fast Dial" in the system menu, head unit V1.81: spun quickly, the dial goes further with each click. Off is stock, where 30 clicks are
 * always 30 steps, and what a radio has that never saved it.
 *
 * Only tuning gets faster, not what else the dial can set. Turned slowly, it is as exact as ever. The frequency moves in whole steps, so
 * its last digits stay what they were. */
#include "../direct.h"
#include "../menu.h"
#include "../saved.h"

#define SETTINGS 0x200057ec
#define FLAGS (*(volatile unsigned *)(SETTINGS + 0x24))
#define MEMORY 0x40u                                          /* a memory is selected: the dial goes through them */
#define STEP (*(const unsigned char *)(SETTINGS + 0x34))      /* a click is 10 Hz for 0, 100 Hz for 1, and so on */
#define TICKS (*(volatile unsigned *)0x200055d4)              /* 2000 a second */
int format(char *, const char *, ...) AT(0x0801baed);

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

/* ---- "Dial Returns" ---- */

/* After POW, KEY and many others the dial sets what is in the small window, and tunes again when nothing has been turned for 15 s. In between one may
 * have forgotten that, and changes the power instead of the frequency. So this can be made shorter, and while the radio transmits it is 3 s in any
 * case: whoever sends has finished with the setting, or turns the dial now. Not for RIT, XIT and the notch, which one sets by ear, with pauses. */
#define DIAL_FUNCTION (*(const volatile int *)0x200071b0)     /* 0 = tuning */
#define DIAL_TIME (*(volatile int *)0x200071bc)               /* ticks */
#define ON_AIR (*(const volatile unsigned char *)0x200071c7)
enum { RIT = 3, XIT = 13, NOTCH_DIAL = 14, SECOND = 2000, STOCKS = 3 };
static const unsigned char returns_s[] = {3, 5, 10, 15};

static int returns_now(int which)
{
    unsigned n = SAVED->other.returns;
    return (void)which, n && n <= STOCKS ? (int)n - 1 : STOCKS;
}
static void choose_returns(int which, int n) { (void)which, SAVED->other.returns = n == STOCKS ? 0 : (unsigned)(n + 1) & 7; }
static const char *returns_name(int which, int n, char *room) { return (void)which, format(room, "%d s", returns_s[n]), room; }
const struct setting dial_returns = {0, STOCKS, returns_now, choose_returns, returns_name, 0};

/* ---- "De-FUNC" ---- */

/* In stock, FUNC stays on until it is pressed again, or the dial is, also after A=B and the others that are done at once. The next key then does something
 * else than one thinks. So it goes off when no key has been pressed for a while. As long as the dial sets what a key has opened, it stays on: that key
 * goes on to the next value, and is another one without FUNC. */
#define FUNC (*(const volatile unsigned char *)0x200071a9)
#define KEYS (*(const volatile unsigned *)0x200081f0)         /* that are down now */
#define FUNC_USED (*(volatile unsigned short *)0x2000892a)    /* TICKS / UNIT_OF_TIME, when it was. keyer-head makes room here */
int func_key(int) AT(0x0800b111);                             /* 1 = toggle FUNC */
enum { UNIT_OF_TIME = 64, USUAL = 2, TIMES = 5 };
static const unsigned char func_s[TIMES] = {0, 3, 5, 10, 30};

static int func_now(int which)
{
    unsigned n = LATEST->func_off;
    return (void)which, n < TIMES ? (int)n : USUAL;
}
static void choose_func(int which, int n) { (void)which, LATEST->func_off = (unsigned)n & 7; }
static const char *func_name(int which, int n, char *room) { return (void)which, n ? format(room, "%d s", func_s[n]), room : "Off"; }
const struct setting func_off = {0, TIMES - 1, func_now, choose_func, func_name, 0};

static int wink_now(int which) { return (void)which, (int)LATEST->func_wink; }
static void choose_wink(int which, int n) { (void)which, LATEST->func_wink = (unsigned)n & 1; }
static const char *wink_name(int which, int n, char *room) { return (void)which, (void)room, n ? "On" : "Off"; }
const struct setting func_wink = {0, 1, wink_now, choose_wink, wink_name, 0};

/* With that on, its light winks as long as it waits for a key, twice a second: on for 470 ms and off for 30 ms, as a call on hold does on an old office telephone.
 * It is steady while something is open that FUNC and a key have opened. The main loop may be busy with the scope for longer than a wink takes, so the timer does all of
 * it. A page has a loop of its own, and nothing winks there: the timer asks whether the main loop has just been through. */
#define LIGHT_ON (*(volatile unsigned *)0x40010c14 = 0x400)
#define LIGHT_OFF (*(volatile unsigned *)0x40010c10 = 0x400)
#define PASSED (*(volatile unsigned char *)0x2000981c)        /* ticks that are left of JUST_NOW since the main loop went through. Not cleared at start-up */
enum { LIT = 940, DARK = 60, JUST_NOW = 200 };                /* ticks of half a ms */
void after_the_keys(void) AT(0x08012c2d);

static int func_waits(void) { return (unsigned short)(TICKS / UNIT_OF_TIME - FUNC_USED); }
static int func_is_over(void)
{
    int most = func_s[func_now(0)] * SECOND / UNIT_OF_TIME;
    return most && func_waits() >= most;
}

void func_light(void)                                         /* timer interrupt, every tick; replaces the call of what it ends with */
{
    int passed = PASSED;
    if (passed)
        PASSED = (unsigned char)(passed - 1);
    if (FUNC) {
        int winks = passed && LATEST->func_wink;              /* the last one goes on until the main loop has turned FUNC off */
        if (winks && (func_is_over() || (func_waits() * UNIT_OF_TIME + (int)(TICKS % UNIT_OF_TIME)) % (LIT + DARK) >= LIT))
            LIGHT_OFF;
        else
            LIGHT_ON;
    }
    after_the_keys();
}

static void func_goes_off(void)
{
    PASSED = JUST_NOW;
    if (!FUNC || KEYS || DIAL_FUNCTION)
        FUNC_USED = (unsigned short)(TICKS / UNIT_OF_TIME);
    else if (func_is_over())
        func_key(1);
}

void dial_comes_back(void)                                    /* vfo-head, every pass of the main loop */
{
    func_goes_off();
    int function = DIAL_FUNCTION, most = returns_s[ON_AIR ? 0 : returns_now(0)] * SECOND;
    if (function && function != RIT && function != XIT && function != NOTCH_DIAL && DIAL_TIME > most)
        DIAL_TIME = most;
}
