/* Volume, shared by both units: 0 is off, then VOLUME_STEPS even steps of 1.5 dB up to stock's loudest, 28 dB of amplifier gain.
 *
 * The low byte of the word still holds a stock volume, 0 to 28. Stock's 1 is -6 dB, the least the amplifier can do, and the
 * next step down is silence. So the steps in between and below are the stock volume minus a cut, which is kept in four bits
 * that stock leaves alone, and which the main unit makes in software. A stock unit simply does not make the cut. */
#define VOLUME_WORD 0x30
#define VOLUME_BITS 0xf00ff
#define VOLUME_STEPS 39

static inline int amplifier_db(int stock) { return stock < 22 ? stock - 7 : 2 * stock - 28; }       /* 0, off, gives -7 */

static inline int volume_cut(unsigned word)                   /* in half dB */
{
    int stock = word & 255, code = word >> 16 & 15;
    return stock == 1 ? 1 + 3 * code : code > 3 ? 0 : code;   /* 15 is what a factory reset can leave behind */
}
