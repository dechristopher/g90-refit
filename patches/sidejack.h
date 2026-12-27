/* A second key in the jack on the side of the head, shared by both units. The jack is stock's CAT port, and its two contacts go to the head's
 * processor. The keyer is in the main unit, and the head's frames of 96 bytes (8 ms) come to it every 30 ms or so, which is far too seldom.
 *
 * So the head sends a short message of its own between two frames, as soon as a contact changes, and every 20 ms while one is closed or has just
 * opened, in case one gets lost. Else every 128 ms, so that the main unit knows that there is a key. It has the last 14 ms of both contacts,
 * because a frame may have been in the way. The main unit takes it for a message if so many bytes have come and the second half is the inverse
 * of the first; a frame starts with 0xaa55 and a frequency.
 *
 *   bits 0-13   contact 1, a bit for each ms, the latest in bit 0, 1 = closed
 *   bits 14-27  contact 2
 *   bits 28-29  what kind of key it is: 1 + the "mode" of stock's keyer, 0 straight key, 1 and 2 paddle one way or the other
 *
 * Contact 1 is what PD8 is in the jack on the back, and contact 2 is PD9: the same paddle closes both. */
#pragma once
struct jack_message { unsigned word, inverse; };
enum { JACK_MS = 14, JACK_KIND = 28 };
#define JACK_MASK ((1u << JACK_MS) - 1)

/* The head's side of it, in jack-head. The page that tests a key (menu-head) counts for itself what it sees. */
enum { FOR_CAT, FOR_PADDLE, FOR_STRAIGHT_KEY };               /* the setting */
struct jack {
    unsigned short past[2];                                   /* as in the message */
    unsigned short still, waited;                             /* ticks since the last change; since the last frame */
    unsigned char open[2];                                    /* ticks that a contact has been open, 255 at most */
    unsigned char line : 3, news : 1, half : 1, seen_open : 2;           /* line: ticks until something else may be sent; half: of a ms */
    unsigned char told;                                       /* ticks since the last message, 255 at most */
    unsigned char is_key;                                     /* the pins are inputs, and CAT is off */
    volatile unsigned char testing;                           /* menu-head: its page is open */
};
#define JACK ((struct jack *)0x20008866)                      /* 0 after power-on; keyer-head makes room here */
_Static_assert(sizeof(struct jack) <= 0x20008874 - 0x20008866, "peak-head has the next byte");
#define JACK_CLOSED (~*(const volatile unsigned *)0x40011008 >> 10 & 3)      /* PC10 and PC11: a closed contact connects them to ground */
#define TICK_IS_HALF_A_MS 2                                   /* the head's timer: 72 MHz / 9 / 4001 */
