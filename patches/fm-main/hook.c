/* FM for repeaters, main unit V1.81. xit-main does the shift.
 *
 * Transmitting. Stock limits the voice, lets everything up to 3 kHz through, and turns the carrier by it: so this is phase modulation, which is the same as FM
 * with 6 dB more for each octave, as repeaters expect it. Speech gets to 2.0 to 2.5 kHz of deviation, with peaks of 3.2 kHz. "Wide" turns the
 * carrier 1.4 times as far, and peaks get to 4.5 kHz. The tone is one more turn of the carrier, to and fro. Then what the voice has down there has to go:
 * the repeater would take it for a part of the tone. If the head asks for nothing, it is stock's modulator that does it.
 *
 * Receiving. The gain of stock's audio filter depends on its width: 46 dB at 3 kHz, 16 dB at 9 kHz. The AGC makes up for that, but FM goes around the AGC.
 * So in stock it is about 20 dB quieter than SSB with the usual width of 9000, and 26 dB louder than that with 4500. Here the width makes no difference, and the
 * voice is somewhat quieter than in SSB, because without squelch the noise is louder than any voice.
 *
 * Repeaters send a tone themselves, most of them the one that they want to hear. Stock only has a soft filter against it. If a tone is set, there is
 * a steep one. */
#include "../direct.h"
#include "../fm.h"

#define FRAME ((const volatile unsigned char *)0x2000d968)    /* last good frame from the head */
void modulate(const float *voice, float *iq, int count) AT(0x08007ad9);                       /* both have two numbers for each sample */
void demodulate(const float *const *iq, float *audio, int count, int squelch) AT(0x0800793d);
void biquads(const void *filter, const float *from, float *to, int count) AT(0x08010b71);
float cosine(float) AT(0x08010f69);
float sine(float) AT(0x08010ee1);
#define STOCKS_FILTER ((const void *)0x20000054)              /* +38 dB up to 3 kHz, and then down. It remembers the last samples */

enum { BLOCK = 32, STEP = 8948 };                             /* STEP: 2^32 / 48000 / 10, which is 0.002 % too much */
#define TWO_PI 6.2831853f
#define MIC_GAIN 10.0f                                        /* these four are stock's */
#define LIMIT 0.16f
#define TURNS 0.0118946f                                      /* of the carrier, for a 1 behind the filter */
#define CARRIER 0.25f
#define WIDER 1.4f
#define TONE_DEVIATION 600.0f                                 /* Hz. Usual are 500 to 750 */

#define LOW_PASS ((const float (*)[5])0x20001f7c)             /* stock's audio filter, its upper end: b0, b1, b2, a1, a2 of three sections, and a factor */
#define ITS_FACTOR (*(const float *)0x2000000c)
enum { SECTIONS = 3 };
#define LEAST_GAIN 1.0f                                       /* they have 1.6 to 210 */
#define MOST_GAIN 250.0f
#define GAIN_IN_FM 30.0f                                      /* whatever the width is. In stock it is 6 with 9000, and 120 with 4500 */

/* High-pass filters of second order at 300 Hz, by the formulas of the "Audio EQ Cookbook". The highest tone has 254.1 Hz. */
#define COS_300 0.99922904f                                   /* of 300 Hz * 2 pi / 48 kHz */
#define SIN_300 0.03925982f
struct high_pass { float b, a1, a2; };                        /* b, -2 b, b */
#define HIGH_PASS(q) {(1 + COS_300) / 2 / (1 + SIN_300 / (2 * (q))), 2 * COS_300 / (1 + SIN_300 / (2 * (q))), \
                      (SIN_300 / (2 * (q)) - 1) / (1 + SIN_300 / (2 * (q)))}
enum { SENT, HEARD, HEARD_TOO, FILTERS };                     /* Butterworth: one of them for the voice, two in a row against the repeater's tone */
static const struct high_pass high_pass[FILTERS] = {HIGH_PASS(0.70710678f), HIGH_PASS(0.54119610f), HIGH_PASS(1.30656296f)};

struct state {
    unsigned magic, turn;                                     /* of the tone: 2^32 is once around */
    float last[FILTERS][2];
};
#define S ((struct state *)0x2002ddf0)                        /* unused SRAM, after clean-main's. Not cleared at start-up */
#define MAGIC 0x464d5459u

static struct state *state(void)
{
    struct state *s = S;
    if (s->magic != MAGIC) {
        for (unsigned *p = (unsigned *)s; p < (unsigned *)(s + 1); p++)
            *p = 0;
        s->magic = MAGIC;
    }
    return s;
}

static float passed(int which, float x)
{
    const struct high_pass *f = &high_pass[which];
    float *last = state()->last[which], y = f->b * x + last[0];
    last[0] = -2 * f->b * x + f->a1 * y + last[1];
    last[1] = f->b * x + f->a2 * y;
    return y;
}

void to_fm(const float *voice, float *iq, int count)          /* instead of stock's modulator */
{
    unsigned asked = fm_asked(FRAME), which = asked & TONE_BITS, tone = which && which <= TONES ? tones[which - 1] : 0;
    float line[BLOCK], turns = asked & WIDE_FM ? TURNS * WIDER : TURNS;
    if ((!tone && !(asked & WIDE_FM)) || count > BLOCK) {
        modulate(voice, iq, count);
        return;
    }
    struct state *s = state();
    for (int i = 0; i < count; i++) {
        float x = voice[2 * i] * MIC_GAIN;
        line[i] = x > LIMIT ? LIMIT : x < -LIMIT ? -LIMIT : x;
    }
    biquads(STOCKS_FILTER, line, line, count);
    for (int i = 0; i < count; i++) {
        float turn = line[i] * turns;
        if (tone) {
            s->turn += tone * STEP;
            turn = passed(SENT, turn) + sine((float)s->turn * (TWO_PI / 4294967296.0f)) * (TONE_DEVIATION * 10 / TWO_PI) / (float)tone;
        }
        iq[2 * i] = CARRIER * cosine(turn * TWO_PI);
        iq[2 * i + 1] = CARRIER * sine(turn * TWO_PI);
    }
}

static float gain_of_filter(void)                             /* what it makes of everything that it lets through */
{
    float gain = ITS_FACTOR;
    for (int i = 0; i < SECTIONS; i++) {
        const float *s = LOW_PASS[i];
        gain *= (s[0] + s[1] + s[2]) / (1 - s[3] - s[4]);
    }
    return !(gain > LEAST_GAIN) ? LEAST_GAIN : gain > MOST_GAIN ? MOST_GAIN : gain;          /* the main loop may be changing it just now */
}

void from_fm(const float *const *iq, float *audio, int count, int squelch)                   /* behind stock's demodulator, ahead of that filter */
{
    int tone = fm_asked(FRAME) & TONE_BITS;
    float level = GAIN_IN_FM / gain_of_filter();
    demodulate(iq, audio, count, squelch);
    for (int i = 0; i < count; i++) {
        float x = audio[i] * level;
        audio[i] = tone ? passed(HEARD_TOO, passed(HEARD, x)) : x;
    }
}
