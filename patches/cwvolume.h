/* How the CW volume is saved, shared by both units. cwvolume-head has the steps.
 *
 * As with the volume (volume.h), stock's four bits still hold one of its settings, 0 to 15. Its 1 is -5 dB, the next one down is silence.
 * What is between stock's and below them is one of its settings minus a cut. That is kept in four bits that stock leaves alone, and the
 * main unit makes it in software. A stock unit simply does not make the cut. */
#define CW_VOLUME_WORD 0x50
#define CW_VOLUME_BITS 0xf0000fu
#define CW_CUT_AT 20

static inline int cw_half_db(int stock) { return 2 * (2 * stock - 7); }      /* of the amplifier; 0, off, gives less than it can do */

static inline int cw_volume_cut(unsigned word)                /* in half dB */
{
    int code = word >> CW_CUT_AT & 15;
    if (code == 15)                                           /* never set: the flash was erased */
        return 0;
    return (word & 15) == 1 ? 3 * code : code > 3 ? 0 : code;
}
