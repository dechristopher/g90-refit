/* The SWR of the antenna over a whole band. ../sweep.h has how the head asks for it, and what it gets.
 *
 * Without the tuner the sensors would see nothing where the antenna is good. So each frequency is measured with four of its settings. Each one is
 * the match for another bad antenna, so at most one of them can be blind at a time, and the antenna follows from what comes back, as in the
 * search. It goes through all frequencies with one setting, and back again with the next: the relays need much longer than the synthesizer.
 * Stock has switched to transmitting on the dial's frequency, which is in this band. */
#include "../direct.h"
#include "../sweep.h"

enum { LOOKS = 4, SETTLES = 24, SLOWEST = 12, FAR = 16, TOO_SLOW = 600, STEADY = 60 };  /* half ms */
struct sweep {
    unsigned magic, word;                                     /* this memory is not cleared at start-up; what the head has asked last */
    unsigned from, step, count, number;                       /* Hz; number: 0 = the next TUNE is a usual one */
    unsigned may[3], setting[LOOKS];
    int measured, ready;                                      /* there are readings; and they have become a result */
    float zero[2];
    unsigned short seen[LOOKS][POINTS][2];                    /* forward, back: 1/8 steps of the converter */
    struct result result;
};
#define SWEPT ((struct sweep *)0x20010000)                    /* unused, behind the search */
_Static_assert(sizeof(struct sweep) <= 0x1000, "docs/findings.md says that this is all");
#define SWEEP_MAGIC 0x53574550u
#define TWO_WATTS 370.0f                                      /* steps of the converter, nearly */
#define WANTED_DB (*(volatile float *)(0x20002010 + 0x14))    /* of stock's power control */
#define TWO_WATTS_DB 33.0f

/* Tells the synthesizer. Its function takes a double, and stock has one that makes it from a number. */
__attribute__((naked)) static void send_on(__attribute__((unused)) unsigned hz)
{
    __asm__("push {r4, lr}\n ldr r3, =0x080045e5\n blx r3\n vmov d0, r0, r1\n ldr r3, =0x2000bc6c\n ldr r3, [r3]\n blx r3\n pop {r4, pc}\n .ltorg");
}

static int sweep_is_next(void) { return SWEPT->magic == SWEEP_MAGIC && SWEPT->number && !SWEPT->measured; }
static int may_send(const struct sweep *s, unsigned i) { return s->may[i / MAY_POINTS] >> i % MAY_POINTS & 1; }

static void measure(struct sweep *s, int k)                   /* all frequencies, with one setting */
{
    float f = 0, b = 0;
    int far = 1;                                              /* the last frequency was not next to this one: the sensors have more to forget */
    move_relays(s->setting[k]);
    for (int i = 0; i < SETTLES; i++)
        sample(&f, &b);
    for (unsigned j = 0; j < s->count; j++) {
        unsigned i = k & 1 ? s->count - 1 - j : j;
        float before[2];
        if (!may_send(s, i)) {
            far = 1;
            continue;
        }
        send_on(s->from + i * s->step);
        for (int n = 0; far && n < FAR; n++)
            sample(&f, &b);
        far = 0;
        sample(&f, &b), sample(&f, &b);
        for (int turn = 0; turn < SLOWEST; turn++) {          /* until it stays the same */
            before[0] = f, before[1] = b;
            sample(&f, &b);
            if (size(before[1] * f - b * before[0]) <= 0.004f * f * before[0])
                break;
        }
        s->seen[k][i][0] = (unsigned short)(4 * (f + before[0]) + 0.5f);
        s->seen[k][i][1] = (unsigned short)(4 * (b + before[1]) + 0.5f);
    }
}

static void choose_settings(struct sweep *s)
{
    static const struct complex bad[LOOKS] = {{0.4f, 0}, {0, 0.4f}, {-0.4f, 0}, {0, -0.4f}};
    float unused;
    SEARCH->omega = 6.2831853e-6f * (float)(s->from + s->count / 2 * s->step);
    for (int k = 0; k < LOOKS; k++) {
        SEARCH->antenna = bad[k];
        s->setting[k] = aim(&unused);
    }
}

static void sweep(struct sweep *s)                            /* instead of tuning, once the power is on */
{
    float usual = WANTED_DB, f, b;
    for (int i = 0; i < TOO_SLOW; i++) {                      /* on the way to 5 W it gets there sooner */
        sample(&f, &b);
        if (f > TWO_WATTS)
            break;
    }
    WANTED_DB = TWO_WATTS_DB;
    for (int i = 0; i < STEADY; i++)
        sample(&f, &b);
    for (int k = 0; k < LOOKS; k++)
        measure(s, k);
    send_on(DIAL);
    WANTED_DB = usual;                                        /* stock only works that out anew if the watts are others */
}

static void work_out(struct sweep *s)                         /* afterwards: 2 ms for each point */
{
    struct result *r = &s->result;
    SEARCH->zero[0] = s->zero[0], SEARCH->zero[1] = s->zero[1];
    SEARCH->lost = 0;
    for (unsigned i = 0; i < s->count; i++) {
        float hz = (float)(s->from + i * s->step);
        SEARCH->omega = 6.2831853e-6f * hz, SEARCH->band = 14e6f / hz;
        SEARCH->coil = SEARCH->capacitor = 1;
        SEARCH->count = 0;
        for (int k = 0; k < LOOKS; k++) {
            float f = s->seen[k][i][0] / 8.0f, b = s->seen[k][i][1] / 8.0f;
            if (f > LITTLE)
                keep(s->setting[k], reflection(f, b));
        }
        r->back[i] = may_send(s, i) ? NO_READING : NOT_SENT;
        if (r->back[i] == NOT_SENT || SEARCH->count < 3)
            continue;
        fit();
        r->back[i] = (unsigned char)(root(square(SEARCH->antenna)) * SCALE + 0.5f);
    }
    r->magic = RESULT_MAGIC;
    r->number = (unsigned short)s->number;
    r->count = (unsigned short)s->count;
}

#define ASKED (*(const volatile unsigned *)(FRAME + SWEEP_ASKED_AT))
#define ANSWER (*(volatile unsigned *)0x2000d7fc)             /* fourth word of the frame to the head */
#define FRAME_ON_ITS_WAY (*(volatile unsigned *)0x2000d74c == 1)
void stock_tuner(void) AT(0x0800e215);                        /* puts the tuner in or out, and sets it to what is saved */

static void hear(struct sweep *s, unsigned item, unsigned value)              /* a new word */
{
    if (item == FROM) {
        s->from = value * 100, s->count = s->number = 0;
        s->measured = s->ready = 0;
        s->may[0] = s->may[1] = s->may[2] = ~0u;
    } else if (item == STEP) {
        s->step = (value & STEP_BITS) * 10;
        s->count = value >> COUNT_AT > POINTS ? POINTS : value >> COUNT_AT;
    } else if (item >= MAY_1 && item <= MAY_3) {
        s->may[item - MAY_1] = value;
    } else if (item == ARM && s->count) {
        s->number = value;
    }
}

void every_frame(void)                                        /* main loop, for each frame from the head, instead of the call of stock's tuner */
{
    struct sweep *s = SWEPT;
    unsigned word = ASKED, open = word >> KIND_AT == SWEEP, item = open ? word >> ITEM_AT & ITEM_BITS : NOTHING_ASKED;
    if (s->magic != SWEEP_MAGIC || !item) {                   /* the first time, or the page is closed, or it has what it wanted */
        s->magic = SWEEP_MAGIC;
        s->word = s->number = 0;
        s->measured = s->ready = 0;
    }
    if (item) {
        if (word != s->word)
            hear(s, item, word & VALUE_BITS);
        s->word = word;
        if (item == RESULT && s->measured && !s->ready)
            work_out(s), s->ready = 1;
    }
    if (open) {
        __asm__ volatile("cpsid i" : : : "memory");           /* the timer interrupt starts a frame */
        if (!FRAME_ON_ITS_WAY)
            ANSWER = word;
        __asm__ volatile("cpsie i" : : : "memory");
    }
    stock_tuner();
}

const unsigned short *sweep_picture(void)                     /* zoom-main asks what to send instead of the scope's levels: 0 = nothing */
{
    const struct sweep *s = SWEPT;
    int wanted = ASKED >> ITEM_AT == (SWEEP << (KIND_AT - ITEM_AT) | RESULT);
    return s->magic == SWEEP_MAGIC && s->ready && wanted ? (const unsigned short *)&s->result : 0;
}
