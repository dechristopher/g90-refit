/* The core of clean-main in a closed loop, for the computer: stock's power control, an amplifier and its power sensor around it. */
#include <math.h>
#include <string.h>
#include "../patches/clean-main/limiter.h"

struct loop {                                                  /* the same in test_limiter.py */
    double watts, small_signal, ends_at, decay_ms, attack_ms, push, on;                            /* small_signal: W for a full scale of 1 */
    double gain, smooth, volts, delayed[3], power;             /* what goes on from call to call */
};
int size(void) { return sizeof(struct limiter); }
void fresh(struct limiter *s) { create(s); }

void transmit(struct limiter *s, struct loop *l, const float *in, float *out, float *gains, int blocks)
{
    double keep = exp(-1 / 48. / l->decay_ms), attack = l->attack_ms ? 1 - exp(-1 / 48. / l->attack_ms) : 1;
    float wanted = decibels(1 + 1000 * (float)(l->watts + 0.5));
    begin(s);
    for (int b = 0; b < blocks; b++, in += 2 * BLOCK, out += 2 * BLOCK) {
        float iq[2 * BLOCK], gain = (float)l->gain, volts = floorf((float)(l->delayed[2] / 8.05664e-4)) * 8.05664e-4f;
        memcpy(iq, in, sizeof iq);
        if (l->on) {
            float change = b ? learn(s, (float)l->power, wanted) : guess(s, gain, wanted) - gain, room = s->factor < 0 ? 1 : 0.971348f / s->factor;
            gain = fminf(gain + change, 0);
            limit(s, iq, (float)l->push, room);
        }
        l->power = volts * (7 * volts + 3.5f);
        l->smooth = l->power > l->smooth ? 0.01 * l->smooth + 0.99 * l->power : 0.5 * l->smooth + 0.5 * l->power;
        float more = wanted - decibels(1 + 1000 * (float)l->smooth);
        gain = fminf(fmaxf(gain + (more < 0 ? 0.5f * more : l->on ? 0 : 0.01f * more), -40), 0);
        float factor = 0.971348f * powf(10, gain / 20), now = s->factor < 0 || !l->on ? factor : s->factor, step = (factor - now) / BLOCK;
        for (int i = 0; i < BLOCK; i++) {
            now += step;
            out[2 * i] = iq[2 * i] * now;
            out[2 * i + 1] = iq[2 * i + 1] * now;
            double p = l->small_signal * (out[2 * i] * out[2 * i] + out[2 * i + 1] * out[2 * i + 1]), v;
            p /= sqrt(1 + p / l->ends_at * (p / l->ends_at));
            v = (sqrt(12.25 + 28 * p) - 3.5) / 14;             /* stock: P = v (7 v + 3.5) */
            l->volts = v > l->volts ? l->volts + (v - l->volts) * attack : fmax(l->volts * keep, v);
        }
        s->factor = factor;
        l->gain = gains[b] = gain;
        l->delayed[2] = l->delayed[1], l->delayed[1] = l->delayed[0], l->delayed[0] = l->volts;
    }
}

void limit_only(struct limiter *s, const float *in, float *out, int blocks, float push, float room)
{
    memcpy(out, in, sizeof(float) * 2 * BLOCK * (size_t)blocks);
    for (int b = 0; b < blocks; b++)
        limit(s, out + 2 * BLOCK * b, push, room);
}
