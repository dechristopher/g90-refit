/* The sound of the sidetone, shared by both units: chosen in the system menu, made by the main unit. The choice travels in the lowest bits of
 * the part number in the zoom word (keyer.h), while no CW message plays and its editor is closed; the main unit keeps the last one
 * meanwhile. An older head leaves these bits 0, and an older main unit ignores them. The bit above them is clean.h's. */
enum { SOFT, WARM, STRAIGHT, SOUNDS };                        /* 0 is what a radio has that never saved it. STRAIGHT is stock's */
#define SOUND_AT 24
#define SIDETONE (*(volatile float *)0x2000dc2c)              /* the main unit's: how loud it is now, 0 to 1, in the block of samples at hand */
#define NO_MESSAGE 16                                         /* the word from SOUND_AT on is less than this. Its bit 27 is notch.h's */
