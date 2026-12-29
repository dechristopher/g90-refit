/* The three knobs, head unit V1.81: which way was that click?
 *
 * A knob has two contacts, A and B, both open while it rests in a click. On the way to the next one A closes and opens, and so does B, a
 * quarter of a click later when turned forward, and earlier when turned back:
 *
 *            forward             back
 *     A   --.______.--      --.______.--
 *     B   -----.______      ______.-----
 *
 * Stock looks at both every half ms. When A has opened it counts one step, and B just then says which way: closed = forward. So if B
 * is worn or dirty and just then makes no contact, a step forward becomes one back.
 *
 * Here stock still finds out when a click is over, but the direction comes from all that B did meanwhile. A bad contact is open when it
 * should be closed, not the other way round. So where B was closed is certain, and a click counts if the knob went through it: in on
 * one side and out on the other. Every whole click of a good knob counts as in stock, and at the same time. */

#include "../direct.h"

struct pins { volatile unsigned *a_port; unsigned a; volatile unsigned *b_port; unsigned b; };
struct knob {                                                 /* stock's */
    const struct pins *pins;
    int steps;                                                /* turned since the main loop has looked */
    int gap0[4];
    unsigned char gap1[3], b, a, gap2[4], changing, gap3[2];  /* b: when A changed; changing: A has, but not for 3 looks yet */
};
_Static_assert(sizeof(struct knob) == 0x24 && __builtin_offsetof(struct knob, b) == 0x1b && __builtin_offsetof(struct knob, changing) == 0x21,
               "layout");
#define KNOBS ((struct knob *)0x20000368)                     /* main dial, filter, volume */

struct click {                                                /* in looks, while A is closed */
    int time;                                                 /* since it closed */
    int closed, sum;                                          /* how often B was closed, and the sum of those times */
    int first, gaps;                                          /* B open: before it closed, and between then and the last time it was closed */
    int open;                                                 /* B open: since it was last closed, maybe long before A was */
    int shut;                                                 /* B closed: since it was last open */
    int open_before, shut_before;                             /* the same two when A closed */
    int start;                                                /* B closed: from then on without a break */
};
#define CLICKS ((struct click *)0x20009820)                   /* unused, after filter-head's. Not cleared at start-up, but set when A closes */
void stock_read_knobs(void) AT(0x08012edd);

enum {
    SURE = 4,                                                 /* stock counts the step 4 samples after the last one with A closed */
    BOUNCE = 3,                                               /* a good contact may take this long to close or open */
    LONG = 10000,                                             /* resting halfway */
};

static int open(volatile unsigned *port, unsigned pin) { return (port[2] & pin) != 0; }

void read_knobs(void)                                         /* every half ms */
{
    for (int i = 0; i < 3; i++) {
        struct knob *k = &KNOBS[i];
        struct click *c = &CLICKS[i];
        const struct pins *p = k->pins;
        int a_open = open(p->a_port, p->a);
        if (!a_open && k->a && !k->changing)                  /* it has just closed */
            *c = (struct click){.open = c->open, .shut = c->shut, .open_before = c->open, .shut_before = c->shut};
        if (c->time < LONG)
            c->time++;
        if (open(p->b_port, p->b)) {
            if (c->open < LONG)
                c->open++;
            c->shut = 0;
            continue;
        }
        if (!a_open && c->time < LONG) {                      /* later it may be the next click already */
            int ms = c->open < c->time ? c->open : c->time - 1;
            if (!c->closed)
                c->first = ms;
            else
                c->gaps += ms;
            c->closed++;
            c->sum += c->time;
            if (c->closed == c->time)
                c->start = c->time;
        }
        c->open = 0;
        if (c->shut < LONG)
            c->shut++;
    }
    stock_read_knobs();
}

int direction(const struct knob *k)                           /* of the click that is over: 1, -1, or 0 = it was none */
{
    const struct click *c = &CLICKS[k - KNOBS];
    int time = c->time - SURE, slack = time / 4 < BOUNCE ? time / 4 : BOUNCE;
    int back = time > 0 ? k->b : c->open;                     /* if A was closed for 3 ms only, k->b is from when it closed */
    if (c->time >= LONG)
        return back ? -1 : 1;
    if (!back)                                                /* out in front: 1. If in there too: 0 */
        return c->shut_before < BOUNCE || c->start < BOUNCE;
    if (c->open_before < BOUNCE)                                   /* in there, and out at the back */
        return -1;
    if (c->closed && c->first + c->gaps <= slack)             /* closed from the start until it opened for good */
        return -1;
    if (c->open < SURE && time > 4 * SURE)                    /* closed again since A has opened, and too soon for the next click */
        return 1;
    if (!c->closed || (!c->gaps && c->open - SURE > BOUNCE))  /* in and out at the back, maybe from halfway. Or B is dead */
        return 0;
    return 2 * c->sum > c->closed * (time + 1) ? 1 : -1;      /* closed rather late or early? */
}

/* r4 = the knob, r0 = 1. Stock goes on to add 1 to r1 if r3 is 0, else to subtract 1, and stores that as the steps. */
__attribute__((naked)) void click_hook(void)
{
    __asm__("push {r4, lr}\n mov r0, r4\n bl direction\n ldr r1, [r4, #4]\n movs r3, #1\n cmp r0, #0\n bmi 1f\n ite eq\n"
            "addeq r1, #1\n movne r3, #0\n 1: movs r0, #1\n pop {r4, pc}");
}
