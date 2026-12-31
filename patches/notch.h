/* The notch filter, shared by both units. The head knows the frequencies and says at which pitch the notch has to be; the main unit
 * filters the audio there. The setting travels in bits of the zoom word that are free while no CW message plays and its editor is
 * closed (keyer.h). Else the main unit keeps the last setting. An older main unit ignores these bits, and an older head leaves them 0.
 *
 *   bit 27      width, the upper bit: the wide ones
 *   bits 22-23  width, the lower bits; in notch_hz[]
 *   bits 10-21  pitch in units of 2 Hz; 0 = off */
#pragma once
#define NOTCH_AT 10                                           /* the lowest of these bits */
#define NOTCH_BITS 0x3fff
#define NOTCH_PITCH 0xfff
#define NOTCH_WIDTH 12                                        /* bit above NOTCH_AT, in the code */
#define NOTCH_WIDE_AT 27                                      /* in the word. In the code it follows the others */
#define NOTCH_AWAY 28                                         /* the word from here on is not 0: these bits are something else */
#define NOTCH_LOWEST 40                                       /* Hz */
#define NOTCH_HIGHEST 5800                                    /* the audio is sampled at 12 kHz */
#define NOTCH_WIDTHS 8
#define NOTCH_WIDE 4                                          /* from this one on it is another kind of filter */
static const unsigned short notch_hz[NOTCH_WIDTHS] = {50, 100, 200, 300, 500, 700, 1000, 1500};    /* where it takes 3 dB, more or less */

static inline unsigned notch_to_word(unsigned code) { return (code & NOTCH_BITS) << NOTCH_AT | code >> 14 << NOTCH_WIDE_AT; }
static inline unsigned notch_from_word(unsigned word) { return (word >> NOTCH_AT & NOTCH_BITS) | (word >> NOTCH_WIDE_AT & 1) << 14; }

struct notch {                                                /* the head's. saved-head saves all but the last three; keyer-head makes room here */
    int frequency[4];                                         /* on the air, in Hz: this is what stays while it follows a carrier */
    short pitch[4];                                           /* in the audio, in Hz: this is what stays otherwise. 0 = not yet needed */
    unsigned char on;                                         /* a bit for each group of modes, see notch-head */
    unsigned char page;                                       /* of the settings: which one the dial changes */
    unsigned char button;                                     /* the one that opened them, 1 to 6: MW, A/B, PRE, CMP, NB, VM */
    unsigned char shown;                                      /* the group of modes whose value is in the popup */
};
#define NOTCH ((volatile struct notch *)0x20008900)
