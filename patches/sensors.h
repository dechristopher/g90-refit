/* The two sensors between the transmitter and the tuner, main unit: one for what goes out, one for what comes back. Each is a diode, and shows
 * nothing until the voltage on the line gets over its KNEE. From the logs of one radio (docs/findings.md). */
#pragma once
#define KNEE 0.1833f                                          /* V that the diodes take, and how softly they begin */
#define SOFT 0.0273f
#define BLIND 0.002f                                          /* V: less than that is nothing */
#define GAIN 1.059f                                           /* so much more the second one shows, when all of it comes back */
#define ZERO 3.5f                                             /* steps of the converter without power, 1241 for a V */

static float below_zero(float x)                              /* e to the x, for x from -8 to 0 */
{
    float y = 1 + x / 64;
    for (int i = 0; i < 6; i++)
        y *= y;
    return y;
}
static float logarithm(float x)                               /* for x from 0.05 to 1 */
{
    float sum = 0, t, u;
    for (; x < 0.7f; x *= 2)
        sum -= 0.69314718f;
    t = (x - 1) / (x + 1), u = t * t;
    return sum + 2 * t * (1 + u * (0.33333333f + u * 0.2f));
}
static float waves(float volts)                               /* what is on the line, from what its sensor shows: more by the KNEE */
{
    float x = volts / SOFT;
    return x > 8 ? volts + KNEE : volts + KNEE + SOFT * logarithm(1 - below_zero(-x));
}
