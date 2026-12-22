/* Shared by both units. The zoom code is one word of the frame the head sends the main unit about 25 times a second. The
 * stock firmware leaves that word at 0, ignores it, and saves it with the VFO settings, so 0 has to mean "stock view". */
#define ZOOM_WORD 0x58

static const unsigned short span_hz[] = {      /* width of the whole 160 pixel display */
    48000, 44000, 40000, 36000, 33000, 30000, 27000, 25000, 23000, 21000, 19000, 17500, 16000, 14500,
    13000, 12000, 11000, 10000, 9000,  8000,  7500,  7000,  6500,  6000,  5500,  5000,  4600,  4300,
    4000,  3700,  3400,  3100,  2800,  2600,  2400,  2200,  2000,  1800,  1600,  1500};
#define ZOOMS ((int)(sizeof span_hz / sizeof *span_hz))

/* In CW the tuned signal sits one sidetone pitch off centre. It keeps its stock pixel at every zoom, so the view's centre is
 * pitch * (1 - span / 48000) from the stock centre. Head and main must agree on this. */
