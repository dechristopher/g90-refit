/* The sidetone, main unit V1.81: starts and ends softly, and can have a warmer sound.
 *
 * Stock's is a clean sine, but goes up and down in a straight line of 5 ms. The corners of that line are heard as a click with every dit.
 * Here it rises for 8 ms along a curve, about as fast as before in the middle, and falls for 12. WARM adds a little of the second and
 * third harmonic. It is still stock's oscillator that says when there is a tone and which, so all that uses it is the same: keys and
 * paddles, messages, the editor, the test tone, and the beeps.
 *
 * A new choice plays a sample, dit dah dit, at the pitch of the CW tone. */
#include "../sidetone.h"
#include "../zoom.h"

#define WORD(off) (*(volatile unsigned *)(0x2000d968 + (off)))                /* last good frame from the head */
#define CW_TONE (WORD(0x50) >> 4 & 0xfff)                     /* Hz */
#define ON (*(volatile unsigned char *)0x2000301c)
#define STEP (*(volatile float *)0x20003020)                  /* radians per sample */
#define RADIANS_PER_HZ 1.3089969e-4f                          /* at 48 kHz */
#define TWO_PI 6.2831853f
#define TONE ((float *)0x20002f9c)                            /* stock has just made it. It goes out with the CW volume later on */
#define TRANSMITTING (*(volatile unsigned char *)0x20005ae8)
#define sine ((float (*)(float))0x08010ee1)
#define copy ((void (*)(const float *, float *, int))0x0800f401)

enum { BLOCK = 32, UNIT = 90 };                               /* samples; blocks of 0.67 ms in a dit of the sample, 60 ms */

struct state {
    int known, sound, left;                                   /* known: a frame has come; left: of the sample, in blocks */
    float phase, step, level;                                 /* level: 0 to 1, in a straight line */
};
#define S ((struct state *)0x2000dc18)                        /* the end of what keyer-main reserves. Start-up clears it */
_Static_assert(sizeof(struct state) == 24, "keyer-main leaves this much");
_Static_assert((int)&SIDETONE == 0x2000dc18 + __builtin_offsetof(struct state, level), "decoder-main looks at it");

static int sample(struct state *s)                            /* is there a tone in it now? */
{
    if (!s->left)
        return 0;
    int unit = 6 - --s->left / UNIT;                          /* 0 dit, 1 gap, 2 to 4 dah, 5 gap, 6 dit */
    return unit != 1 && unit != 5;
}

__attribute__((naked, weak)) void add_to_sidetone(void) { __asm__("nop\n bx lr"); }      /* voice-main puts a branch to its own here */

/* Replaces the call of copy() after both of stock's loops that make the sidetone, for receiving and for transmitting. */
void sidetone(const float *from, float *to, int count)
{
    struct state *s = S;
    unsigned word = WORD(ZOOM_WORD) >> SOUND_AT, sound = word < NO_MESSAGE ? word & 3 : (unsigned)s->sound;
    copy(from, to, count);
    if (!s->known) {                                          /* what the first frame says is not a new choice */
        s->known = WORD(4) != 0;                              /* the frequency */
        s->sound = (int)sound;
    }
    if (sound != (unsigned)s->sound) {
        s->sound = (int)sound;
        s->left = 7 * UNIT;
    }
    if (ON || TRANSMITTING)                                   /* there is something else to hear */
        s->left = 0;
    int on = ON || sample(s), straight = sound == STRAIGHT;
    if (on)                                                   /* it fades with the pitch it had */
        s->step = ON ? STEP : (float)CW_TONE * RADIANS_PER_HZ;
    float change = straight ? 1 / 240.0f : on ? 1 / 384.0f : 1 / 576.0f;
    for (int i = 0; i < BLOCK; i++) {
        float p = s->level + (on ? change : -change), out = 0;
        s->level = p = p > 1 ? 1 : p < 0 ? 0 : p;
        if (p > 0) {
            s->phase += s->step;
            if (s->phase > TWO_PI)
                s->phase -= TWO_PI;
            out = sine(s->phase);
            if (sound == WARM)                                /* cos 2x and sin 3x, from the sine alone: -20 and -30 dB */
                out += 0.1f * (1 - 2 * out * out) + 0.03f * out * (3 - 4 * out * out);
            out *= straight ? p : p * p * (3 - 2 * p);
        } else {
            s->phase = 0;
        }
        TONE[i] = out;
    }
    add_to_sidetone();
}
