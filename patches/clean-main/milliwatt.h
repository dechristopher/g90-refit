/* Less than 1 W. All of the control goes on as for 1 W, stock's and ours, in all modes, and then everything is made weaker by what is missing. So the
 * control has to hear of more power than there is.
 *
 * The sensor is of little use there: of 0.5 W it shows 103 steps of its converter, of 0.2 W 15, and of 0.1 W 3. But the amplifier is as good as
 * linear so far down. So whenever a steady carrier is sent, in any mode, this notes how much power a sample of a certain size makes on this band, and
 * from then on the power below 1 W is calculated from the samples. If nothing is known yet, what the sensor shows has to do, which can be 1 to
 * 2 dB off for 0.1 W. The better readings count: those of 0.4 to 6 W. */
#include "../milliwatt.h"
#include "../sensors.h"

#define CONVERTER (*(const volatile unsigned short *)0x200016a2 & 0xfff)      /* the sensor for what goes out; it writes there all the time */
#define WATTS_SET (*(const volatile float *)0x20002028)       /* what stock's control aims at, with what set_power() added */
#define IT_TUNES (*(const volatile unsigned char *)0x20005ae9)
#define ONE_WATT 0.93f                                        /* what stock makes of the sensor at a real 1 W, by its own formula */
#define VOLTS_OF_1_W 0.375f                                   /* on the line, before the diode */
enum { STEADY = 12, MEAN_OF = 8, QUIET = 20 };                /* blocks: the sensor has settled; for one reading; it has nothing left to show */
#define LEAST_SEEN 0.0016f                                    /* V: 2 steps, 0.08 W */
#define TOO_STRONG 6.0f                                       /* W: an amplifier gives a little less there than it would */
#define STEPS_OF_1_V 1241.0f

struct milliwatt {
    unsigned magic;
    float zero;                                               /* V that the sensor shows without power */
    float top;                                                /* the largest squared sample of the last block, as it went out */
    float steady, sum;                                        /* that, while it stays the same; and V since then */
    int same, count, silent;                                  /* blocks */
    struct { float watts, sure; } known[BANDS];               /* for a sample of 1; how much of the diode was used for that, 0 to 1. 0 = not known */
};
#define LOW ((struct milliwatt *)0x2002dd80)                  /* behind the finder */
_Static_assert(0x2002dc80 + sizeof(struct finder) <= 0x2002dd80, "the finder ends before it");
_Static_assert(0x2002dd80 + sizeof(struct milliwatt) <= 0x2002e000, "voice-main's memory follows");

static struct milliwatt *low_state(void)
{
    struct milliwatt *l = LOW;
    if (l->magic != MAGIC) {
        for (unsigned *p = (unsigned *)l; p < (unsigned *)(l + 1); p++)
            *p = 0;
        l->zero = ZERO / STEPS_OF_1_V;
        l->magic = MAGIC;
    }
    return l;
}
static int band_now(void)                                     /* the frame has VFO A, 16 bytes on VFO B, which of them, and split */
{
    int vfo = (WORD(0x34) >> 16 ^ WORD(0x24) >> 1) & 1;
    return band_of(WORD(4 + 16 * vfo));
}
static int tenths(void)                                       /* of a watt; 10 = as it is. TUNE has its own power */
{
    unsigned code = WORD(0) >> 8 * MILLIWATT_BYTE & LESS_BITS;
    return code < MILLIWATTS && WATTS_SET < 1.2f ? tenths_of_a_watt[code] : 10;
}
static float weaker(void) { return root((float)tenths() / 10); }

static float watts_of(float volts)                            /* the sensor's */
{
    float line = waves(volts) / VOLTS_OF_1_W;
    return line * line;
}

static void learn_amplifier(struct milliwatt *l, float volts)
{
    float sure, watts;
    if (l->silent > QUIET) {
        float zero = l->zero + (volts - l->zero) * (1.0f / 16);
        l->zero = zero < 0.008f ? zero : 0.008f;
    }
    if (l->same < STEADY || IT_TUNES) {                       /* not while the relays move */
        l->sum = 0, l->count = 0;
        return;
    }
    l->sum += volts - l->zero;
    if (++l->count < MEAN_OF)
        return;
    volts = l->sum / MEAN_OF;
    l->sum = 0, l->count = 0;
    __typeof__(&l->known[0]) known = &l->known[band_now()];
    if (volts < LEAST_SEEN) {
        if (known->sure < 0.3f && known->watts * l->steady > 0.085f)          /* it should show more: that was wrong */
            known->watts *= 0.9f;
        return;
    }
    watts = watts_of(volts);
    sure = volts > 8 * SOFT ? 1 : 1 - below_zero(-volts / SOFT);
    sure = watts > TOO_STRONG ? 0.12f : sure;
    if (sure < 0.7f * known->sure)
        return;
    known->watts += (watts / l->steady - known->watts) * (known->sure > 0 ? 0.2f : 1);
    known->sure = sure;
}

float power_now(float stocks)                                 /* W, once for each block that is sent, before all control */
{
    struct milliwatt *l = low_state();
    float volts = (float)CONVERTER / STEPS_OF_1_V, watts;
    int part = tenths();
    learn_amplifier(l, volts);
    if (part == 10)
        return stocks;
    __typeof__(&l->known[0]) known = &l->known[band_now()];
    volts -= l->zero;
    watts = known->sure > 0 ? known->watts * l->top : volts < LEAST_SEEN ? 0 : watts_of(volts);
    return watts * ONE_WATT * 10 / (float)part;
}

/* Instead of "vstr s15, [r5, #8]", where stock has worked out the power from its sensor. After it stock loads all registers anew that a function may
 * change. */
__attribute__((naked)) void power_is(void) { __asm__("push {r4, lr}\n vmov.f32 s0, s15\n bl power_now\n vstr s0, [r5, #8]\n pop {r4, pc}"); }

/* The start of stock's set_power(), "vmov.f32 s15, #0.5": it adds that to the setting. With 1 W it was 1.5, and really 1.4 to 1.6. */
__attribute__((naked)) void one_watt(void)
{
    __asm__("vmov.f32 s15, #1.0\n vcmp.f32 s0, s15\n vmrs apsr_nzcv, fpscr\n vmov.f32 s15, #0.5\n it eq\n vldreq s15, 1f\n"
            "movw r2, #0xaa8b\n movt r2, #0x0800\n bx r2\n .align 2\n 1: .float -0.07");
}

static void note(struct milliwatt *l, float least, float top) /* the smallest and the largest squared sample of this block */
{
    l->silent = top > 0 ? 0 : l->silent + 1;
    if (top > 0 && least > 0.96f * top && top > 0.98f * l->steady && top < 1.02f * l->steady)
        l->same++;
    else
        l->same = 0, l->steady = top;
    l->top = top;
}
