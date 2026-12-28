/* The SWR that the head shows, main unit V1.81. Stock takes the ratio of what its two sensors show. Their diodes need 0.18 V before they show
 * anything, so what comes back always looked too small: a real 2.0 was 1.3 at 5 W, and 3.0 was 2.1. Here that is made up for.
 *
 * With a good match the sensor shows nothing at all, up to 1.4 at 5 W and 1.2 at 20 W. That is still 1.0. And between the elements of CW, or in
 * the pauses of speech, the last value stays for half a second.
 *
 * After tuning it is what the tuner has worked out for its match, for 3 s or until something else is sent: the sensors see nothing of that.
 *
 * Only the display gets it, and with it the warning of "SWR Limit". Stock's protection of the transmitter goes on with its own number. */
#include "../sensors.h"

#define FORWARD (*(const volatile float *)0x2000d6c0)         /* means of the last 5 ms, in steps of the converter */
#define BACK (*(const volatile float *)0x2000d6bc)
#define STEPS 1241.0f                                         /* for 1 V */
#define ENOUGH 124.0f                                         /* 0.1 V: 0.4 W */
enum { HOLD = 500, KEEP = 3000, STILL_ON = 1 << 16 };          /* ms; STILL_ON: the power of the tuning has not gone yet */
struct meter { float shown, swr; unsigned quiet, kept; };     /* quiet: ms without power; kept: ms for which shown is the tuner's */
#define METER ((volatile struct meter *)0x2000eff0)           /* unused, like tuner-main's memory behind it. Not cleared at start-up */
_Static_assert(0x2000eff0 + sizeof(struct meter) <= 0x2000f000, "tuner-main has the memory after it");

static float swr_now(float forward, float back)
{
    float f = waves((forward - ZERO) / STEPS), b = (back - ZERO) / STEPS, m;
    if (b <= 0)
        return 1;
    m = (b < BLIND ? waves(BLIND) * b / BLIND : waves(b)) / (GAIN * f);
    return m < 0.9f ? (1 + m) / (1 - m) : 19;
}

/* Every ms, where stock takes its own SWR into account: "vldr s15, [r0, #4]" at the end of 0x0800e31c. */
__attribute__((used)) static void measure(void)
{
    volatile struct meter *m = METER;
    int power = FORWARD > ENOUGH;
    if (!(m->swr >= 1 && m->swr < 20) || (m->kept & ~(unsigned)STILL_ON) > KEEP)               /* also if that is no number */
        m->swr = 1, m->quiet = HOLD, m->kept = 0;
    if (power) {
        m->swr += 0.05f * (swr_now(FORWARD, BACK) - m->swr);
        m->quiet = 0;
    } else if (m->quiet < HOLD)
        m->quiet++;
    else
        m->swr = 1;
    if (!power)
        m->kept &= ~(unsigned)STILL_ON;
    else if (!(m->kept & STILL_ON))
        m->kept = 0;
    if (m->kept & ~(unsigned)STILL_ON)
        m->kept--;
    else
        m->kept = 0, m->shown = m->swr;
}
void show_swr(float swr)                                      /* tuner-main, main loop */
{
    METER->kept = KEEP | STILL_ON;                            /* first, or the interrupt could put its own there */
    METER->shown = (swr < 19 ? swr : 19) + 0.034f;            /* half a step: stock cuts off the rest for the head */
}
__attribute__((naked)) void every_ms(void)
{
    __asm__("push {r0, lr}\n vpush {s14}\n bl measure\n vpop {s14}\n pop {r0, lr}\n vldr s15, [r0, #4]\n bx lr");
}

/* The same instruction where the frame for the head is made. */
__attribute__((naked)) void for_the_head(void) { __asm__("vldr s15, 1f\n vmov r2, s15\n vldr s15, [r2]\n bx lr\n .align 2\n 1: .word 0x2000eff0"); }
