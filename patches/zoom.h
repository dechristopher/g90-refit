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

/* Every span has a grid with lines a round number of Hz and a whole number of pixels apart (zoom-head). Except for the first, which is
 * stock's view, each is about a fifth less than the one before.
 *
 * Codes 1 to 39 were other spans up to V1.106. They mean stock's view now, and so do the codes from here in an older version. */
static const unsigned short span_hz[] = {      /* width of the whole 160 pixel display */
    48000, 40000, 32000, 25000, 20000, 16000, 12800, 10000, 8000, 6400, 5000, 4000, 3200, 2500, 2000, 1600};
#define ZOOMS ((int)(sizeof span_hz / sizeof *span_hz))
#define ZOOM_CODES 40
static inline int zoom_of(unsigned code) { return code - ZOOM_CODES < (unsigned)ZOOMS ? (int)code - ZOOM_CODES : 0; }        /* in span_hz[] */
static inline int zoom_code(int zoom) { return zoom ? ZOOM_CODES + zoom : 0; }

/* The spectrum is centred on the receiver, which is not tuned to the dial frequency: it is one sidetone pitch away in CW, 100 Hz
 * up in AM and FM, and RIT moves it further. dial_offset() is where the dial lies from the receiver's centre when RIT is 0.
 *
 * The dial has the same pixel at every RIT setting, so signals stand still when RIT moves, and the passband slides over them. In stock's
 * view it is the pixel that stock has it in, which is 80 + dial_offset / 300. In the others it is the middle of pixel 80, where the grid has
 * a line. So their pixel i is (i - 80) * span / 160 from the dial, give or take half a pixel. Head and main must agree.
 *
 * To transmit, the radio retunes to the dial frequency plus XIT, with no pitch, offset or RIT. The carrier is then at 0, and the dial
 * at -XIT. */
static inline int dial_offset(int mode, int pitch)
{
    return mode == 4 ? pitch : mode == 5 ? -pitch : mode == 6 || mode == 7 ? -100 : 0;
}

/* "VFO Scroll" (scroll-head). Unless that is Center, the scope does not go along with the dial. The middle of its pixel 80 is at a place, which
 * is a whole number of pixels from 0 Hz, so that what is on the screen can be moved by whole pixels when the scope moves. In 1/8 Hz, a pixel
 * of every span is a whole number, too.
 *
 * The head decides on the place, and says so in a byte of its frame that is part of stock's 0x0000aa55: the main unit never reads it, and an
 * older head sends 0, for Center. Else it is SCROLLED + the pixels from the place nearest to the dial. The main unit answers with the place
 * that the levels in its frame are for, in a word that no stock unit uses: bit 31, the span from bit 16 on, the lowest 16 bits of the place.
 * It is 0 for Center, and also when the radio transmits where the scope does not reach: that is shown as in Center. */
#define SCROLL_BYTE 2
#define SCROLLED 128
#define PLACE_WORD 0x10
static inline int step_of(int zoom) { return span_hz[zoom] / 20; }                           /* a pixel, in 1/8 Hz */
static inline int place_of(int hz, int step) { return (8 * hz + step / 2) / step; }          /* nearest to a frequency */
static inline unsigned place_word(int zoom, int place) { return 1u << 31 | (unsigned)zoom << 16 | (place & 0xffff); }
