/* Shared by both units. The zoom code is one word of the frame the head sends the main unit about 25 times a second. The
 * stock firmware leaves that word at 0, ignores it, and saves it with the VFO settings, so 0 has to mean "stock view". */
#define ZOOM_WORD 0x58
#define ZOOM_BITS 63                           /* the main unit must ignore the rest: keyer.h uses it */
#define RIT_WORD 0x54                          /* stock: signed low half, Hz, -500 to 500; xit-head keeps XIT in the high half */

/* Stock has no use for the high half, but fills it with ones when RIT is negative. XIT is stored doubled, so odd means none. */
static inline int xit_of(unsigned word)
{
    int twice = (int)word >> 16;
    return twice & 1 || twice < -1000 || twice > 1000 ? 0 : twice / 2;
}

static const unsigned short span_hz[] = {      /* width of the whole 160 pixel display */
    48000, 44000, 40000, 36000, 33000, 30000, 27000, 25000, 23000, 21000, 19000, 17500, 16000, 14500,
    13000, 12000, 11000, 10000, 9000,  8000,  7500,  7000,  6500,  6000,  5500,  5000,  4600,  4300,
    4000,  3700,  3400,  3100,  2800,  2600,  2400,  2200,  2000,  1800,  1600,  1500};
#define ZOOMS ((int)(sizeof span_hz / sizeof *span_hz))

/* The spectrum is centred on the receiver, which is not tuned to the dial frequency: it is one sidetone pitch away in CW, 100 Hz
 * up in AM and FM, and RIT moves it further. This is where the dial lies from the receiver's centre when RIT is 0.
 *
 * The dial keeps its stock pixel at every zoom and every RIT setting, so the view's centre is dial * (1 - span / 48000) - RIT
 * from the receiver's. Signals then stand still when RIT moves, and the passband slides over them. Head and main must agree.
 *
 * To transmit, the radio retunes to the dial frequency plus XIT, with no pitch, offset or RIT. The carrier is then at 0, and
 * the dial at -XIT, so the centre has to be -XIT - dial * span / 48000 for the dial to keep its pixel. */
static inline int dial_offset(int mode, int pitch)
{
    return mode == 4 ? pitch : mode == 5 ? -pitch : mode == 6 || mode == 7 ? -100 : 0;
}
