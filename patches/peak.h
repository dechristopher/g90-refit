/* The peak filter, shared by both units: around the CW tone it lets everything through, the rest gets quieter. extra.h has its bits. */
#include "extra.h"
#define PEAK_WIDTHS 3
static const unsigned char peak_hz[PEAK_WIDTHS] = {40, 80, 150};              /* between the points where it takes 3 dB */
