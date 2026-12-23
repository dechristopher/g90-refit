/* The notch filter, shared by both units. The head knows the frequencies and says at which pitch the notch has to be; the main unit
 * filters the audio there. The setting travels in bits of the zoom word that are free while no CW message plays (keyer.h). While one
 * plays, the main unit keeps the last setting. An older main unit ignores these bits, and an older head leaves them 0.
 *
 *   bits 22-23  width, in notch_hz[]
 *   bits 10-21  pitch in units of 2 Hz; 0 = off */
#define NOTCH_AT 10                                           /* the lowest of these bits */
#define NOTCH_BITS 0x3fff
#define NOTCH_PITCH 0xfff
#define NOTCH_WIDTH 12                                        /* bit above NOTCH_AT */
#define NOTCH_LOWEST 40                                       /* Hz */
#define NOTCH_HIGHEST 5800                                    /* the audio is sampled at 12 kHz */
static const unsigned short notch_hz[] = {50, 100, 200, 300}; /* between the points where it takes 3 dB, more or less */
