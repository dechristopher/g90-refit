/* Dim After, head unit V1.81: the light goes down when nothing has been touched for so long, and that saves power.
 *
 * All of it is in the timer interrupt, after stock's look at the knobs and keys, so it works on every page and in every menu. A touch, or
 * a transmission, brings the light back before the main loop has even seen the key. So the first touch also does what it always does, and
 * the LOCK key, which goes through steps of brightness, finds the step that was there. */
#include "../direct.h"
#include "../menu.h"
#include "../saved.h"

#define TICKS (*(volatile unsigned *)0x200055d4)              /* 2000 a second */
#define KEYS (*(volatile unsigned *)0x200081f0)               /* that are down now, those of the microphone too */
#define STEPS(knob) (((volatile int *)0x2000036c)[9 * (knob)])                /* turned since the main loop has looked */
#define TRANSMITTING (*(volatile unsigned *)0x20005680 >> 30 & 1)             /* in the last frame from the main unit */
#define PWM_PERIOD (*(volatile unsigned short *)0x4000082c)
#define PWM_WIDTH (*(volatile unsigned short *)0x40000840)
void count_down(void) AT(0x0800bfc5);

struct hands {
    unsigned touched;                                         /* when, in ticks */
    unsigned short width;                                     /* of the light's pulses before it went down */
    unsigned char steps, dim;
};
#define HANDS ((struct hands *)0x20008950)                    /* 0 after power-on; keyer-head makes room here */
_Static_assert(sizeof(struct hands) == 8 && (int)HANDS >= (int)NEWER + (int)sizeof(struct newer), "layout");

enum { FADE = 2000, LEAST = 10 };                             /* ticks; percent, as low as stock goes */
static const struct { const char *name; unsigned short seconds; } times[] = {
    {"Off", 0}, {"15 s", 15}, {"30 s", 30}, {"1 min", 60}, {"2 min", 120}, {"5 min", 300}, {"10 min", 600}};
enum { TIMES = sizeof times / sizeof *times };

static int time_now(int which) { return (void)which, NEWER->dim_after < TIMES ? NEWER->dim_after : 0; }       /* 255 = never saved */
static void choose_time(int which, int n) { (void)which, NEWER->dim_after = (unsigned char)n; }
static const char *time_name(int which, int n, char *room) { return (void)which, (void)room, times[n].name; }
const struct setting dim_after = {0, TIMES - 1, time_now, choose_time, time_name, 0};

void look_for_hands(void)                                     /* every half ms */
{
    struct hands *h = HANDS;
    unsigned char steps = (unsigned char)(STEPS(0) + STEPS(1) + STEPS(2));
    unsigned limit = times[time_now(0)].seconds * 2000u, since;
    if (KEYS || steps != h->steps || TRANSMITTING || !limit) {
        h->touched = TICKS;
        h->steps = steps;
        if (h->dim)
            PWM_WIDTH = h->width;
        h->dim = 0;
    }
    since = TICKS - h->touched;
    if (limit && since >= limit) {
        int least = PWM_PERIOD * LEAST / 125, n = since - limit < FADE ? (int)(since - limit) : FADE;             /* as stock reckons */
        if (!h->dim)
            h->width = PWM_WIDTH;
        h->dim = 1;
        if (h->width > least)
            PWM_WIDTH = (unsigned short)(h->width - (h->width - least) * n / FADE);
    }
    count_down();
}
