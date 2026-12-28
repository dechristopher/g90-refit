/* The SWR sweep, shared by both units. The page is in menu-head, the measuring in tuner-main.
 *
 * The head asks with a word of the settings frame that is stock's: a request for a letter of the text on the Version page has its kind in bits 28 to
 * 31, and stock knows 0 to 3, and bit 31. Ours is 4, and stock's main unit does nothing then. Bits 24 to 27 say what the lower 24 bits are, one
 * thing at a time. The main unit sends the same word back in the fourth word of its frame, and then the next one can come.
 *
 * After ARM the next TUNE is a sweep. The dial has to be on a frequency where it may transmit: there it begins and ends. With RESULT the main unit
 * puts the numbers into its frame, instead of the scope's 160 levels, as soon as it has worked them out. */
#pragma once
#define SWEEP_ASK (*(volatile unsigned *)(0x200057ec + 0x48))                 /* head unit: in the settings that it sends */
#define SWEEP_ANSWER (*(const volatile unsigned *)(0x20005678 + 12))          /* head unit */
#define SWEEP_ASKED_AT 0x48                                   /* main unit: in the frame that it gets */
enum { SWEEP = 4, KIND_AT = 28, ITEM_AT = 24, ITEM_BITS = 15, VALUE_BITS = 0xffffff, STEP_BITS = 0xffff, COUNT_AT = 16 };
enum item {
    NOTHING_ASKED,                                            /* but the page is open */
    FROM,                                                     /* the first point, in units of 100 Hz. All of them may be used, until told else */
    STEP,                                                     /* 10 Hz, and from bit 16 on how many points there are */
    MAY_1, MAY_2, MAY_3,                                      /* a bit for each point where it may transmit: 0 to 23, 24 to 47, 48 to 63 */
    ARM,                                                      /* any number but 0. It comes back with the result */
    RESULT
};
static inline unsigned sweep_word(enum item item, unsigned value)
{
    return (unsigned)SWEEP << KIND_AT | (unsigned)item << ITEM_AT | (value & VALUE_BITS);
}

enum { POINTS = 64, MAY_POINTS = 24, SCALE = 240, NOT_SENT = 255, NO_READING = 254 };
struct result {                                               /* in place of the levels */
    unsigned short magic, number, count, unused;
    unsigned char back[POINTS];                               /* how much of the voltage the antenna sends back: 0 nothing, SCALE all of it */
};
enum { RESULT_MAGIC = 0x5357 };
_Static_assert(sizeof(struct result) <= 320, "that is how long the levels are");
