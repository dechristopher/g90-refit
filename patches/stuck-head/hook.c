/* A stuck key or PTT, head unit V1.81: the two settings, and the window that tells about it. stuck.h explains it, and the main unit does it.
 *
 * What is here has to let go is only the microphone's key and CAT. They count again when the key has been up, and it has to have been up once since
 * power-on, too. CAT has to ask again. */
#include "../direct.h"
#include "../menu.h"
#include "../messages.h"
#include "../qsk.h"
#include "../saved.h"
#include "../stuck.h"

#define KEYS (*(volatile unsigned *)0x200081f0)               /* that are down now, those of the microphone too */
#define REPLY (*(volatile unsigned *)0x20005680)              /* third word of the last frame from the main unit */
#define TICKS (*(volatile unsigned *)0x200055d4)              /* 2000 a second */
#define CAT_TRANSMITS (*(volatile unsigned char *)0x200071c8)
#define DIAL_FUNCTION (*(volatile int *)0x200071b0)           /* 0 = tuning */
#define POPUP_SHOWN (*(volatile unsigned char *)0x200071c6)   /* stock then puts the filter icon back after ... */
#define POPUP_TIME (*(volatile int *)0x200071bc)              /* ... so many ticks. It also runs when the window is closed already */
void popup(void *, const char *, const char *, ...) AT(0x08009a55);
#define POPUP_CTX ((void *)0x20000224)
int format(char *, const char *, ...) AT(0x0801baed);

/* ---- the settings ---- */

static const struct kind { const unsigned char *list; const char *text; unsigned char last, usual; } kinds[] = {
    {stuck_s, "%d s", STUCK_CHOICES - 1, USUAL_STUCK}, {limit_min, "%d min", LIMIT_CHOICES - 1, USUAL_LIMIT}};
static int choice(int which)                                  /* 0, and all bits set = never saved */
{
    int n = which ? NEWER->time_limit : NEWER->stuck_key;
    return n && n <= kinds[which].last + 1 ? n - 1 : kinds[which].usual;
}
static void choose(int which, int n)
{
    if (which)
        NEWER->time_limit = (unsigned)(n + 1) & 15;
    else
        NEWER->stuck_key = (unsigned)(n + 1) & 15;
}
_Static_assert(LIMIT_CHOICES < 15 && STUCK_CHOICES < 15, "15 is what was never saved");
static const char *name(int which, int n, char *room)
{
    const struct kind *k = &kinds[which];
    return n ? format(room, k->text, k->list[n]), room : "Off";
}
const struct setting stuck_key = {0, STUCK_CHOICES - 1, choice, choose, name, 0}, time_limit = {1, LIMIT_CHOICES - 1, choice, choose, name, 0};

unsigned stuck_code(void)                                     /* for qsk-head */
{
    return (unsigned)(choice(0) + 1) << STUCK_AT | (unsigned)(choice(1) + 1) << LIMIT_AT;
}

/* ---- the window ---- */

enum { PTT_IS_STUCK = TIME_IS_UP + 1 };                       /* one more of enum alarm */
enum { SHOWN = 8000, SOON = 1000 };                           /* ticks */
enum { AGAIN = 30 * 2000 >> 6 };                              /* of TICKS >> 6 */
struct told {
    unsigned char ptt : 2, what : 3;                          /* ptt: can it be believed? */
    unsigned char number;                                     /* in the window: seconds, or 1; 0 = nothing yet */
    unsigned short since;                                     /* TICKS >> 6 */
};
#define TOLD ((struct told *)0x20008854)                      /* between stock's variables and the message player's. 0 after power-on */
_Static_assert(sizeof(struct told) <= (int)PLAY - 0x20008854, "keyer-head has the memory after it");
enum { NOT_UP_YET, GOOD, STOPPED };

static void tell(const char *title, const char *text, int n)
{
    popup(POPUP_CTX, title, text, n);
    DIAL_FUNCTION = 0;
    POPUP_SHOWN = 1;
    POPUP_TIME = SHOWN;
}

unsigned keys_down(void)                                      /* every pass of the main loop, instead of KEYS */
{
    struct told *t = TOLD;
    unsigned keys = KEYS, down = keys & MICROPHONE_KEY, what = REPLY >> ALARM_AT & 3;
    unsigned short now = (unsigned short)(TICKS >> 6), passed;
    if (what == TIME_IS_UP) {
        t->ptt = STOPPED;
        CAT_TRANSMITS = 0;
    } else if (!down || (t->ptt == NOT_UP_YET && !choice(0))) {
        t->ptt = GOOD;
    } else if (t->ptt != GOOD) {
        what = t->ptt == STOPPED ? TIME_IS_UP : PTT_IS_STUCK;
    }

    if (what != t->what) {
        if (t->what == TIME_RUNS_OUT || t->what == TIME_IS_UP)
            POPUP_TIME = 0;                                   /* stock closes it */
        t->what = what & 7;
        t->number = 0;
        t->since = now;
    }
    passed = (unsigned short)(now - t->since);
    if (what == TIME_RUNS_OUT) {
        int left = WARNING - passed * 64 / 2000;
        left = left < 1 ? 1 : left;
        if (left != t->number)
            tell("TX LIMIT", "%d s", left);
        t->number = (unsigned char)left;
    } else if (what == TIME_IS_UP) {
        if (!t->number || !POPUP_SHOWN || POPUP_TIME < SOON)  /* as long as it lasts */
            tell("TX LIMIT", "STOPPED", 0);
        t->number = 1;
    } else if (what && (!t->number || passed >= AGAIN) && !DIAL_FUNCTION && !(POPUP_SHOWN && POPUP_TIME)) {
        tell(what == KEY_IS_STUCK ? "KEY" : "PTT", "STUCK", 0);
        t->number = 1;
        t->since = now;
    }
    return t->ptt == GOOD ? keys : keys & ~MICROPHONE_KEY;
}
__attribute__((naked)) void keys_hook(void)                   /* replaces ldr r2, [r2] and ldr r6, =0x200071a0. Stock needs r3 */
{
    __asm__("push {r3, lr}\n bl keys_down\n mov r2, r0\n ldr r6, =0x200071a0\n pop {r3, pc}");
}
