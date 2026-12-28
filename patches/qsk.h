/* How soon the receiver is back after CW, shared by both units. "BK Delay" (stock: QSK Time) has a real 0: stock makes 50 ms of its 0, and that
 * is a choice of its own. "RX Delay" is how long the receiver stays silent after switching over, 53 ms in stock.
 *
 * These settings travel in the zoom word (keyer.h) as part CONFIG_PART of play number 0, in one of CONFIG_EVERY frames while no message plays and
 * no editor is open. Then the notch, the sidetone and Clean TX are not in it, and the main unit keeps the last ones: an older one also does.
 * The debounce time is where it always is.
 *
 *   bit 10      BK Delay 0 really is 0
 *   bits 11-13  RX Delay, in rx_delay_ms[]
 *   bits 14-20  see stuck.h */
#pragma once
#define CONFIG_PART 16
#define CONFIG_EVERY 8                                        /* and that is two times a second */
#define CONFIG_AT 10
#define CONFIG_BITS 0x3fffu
#define REAL_ZERO 1u
#define RX_DELAY_AT 1
#define RX_DELAYS 7
static const unsigned char rx_delay_ms[RX_DELAYS + 1] = {53, 20, 25, 30, 35, 40, 45, 53};                   /* 0 is stock's */

/* What patches of the main unit share about it. keyer-main makes room here, and start-up clears it. */
struct quick {
    float key;                                                /* not 0 while the transmitter's key is down. The audio interrupt reads this one */
    int jolted;                                               /* what MUTED would be if it was stock's 53 ms, in blocks of 0.67 ms */
    unsigned config;                                          /* the last one that has arrived */
};
#define QUICK ((volatile struct quick *)0x2000dc0c)
#define STOCKS_MUTE 80                                        /* blocks after switching over */

/* Blocks until the jolt of switching over has died away, so that what comes in can be measured. That does not depend on when it is heard. */
static inline int settling(int muted) { return muted > QUICK->jolted ? muted : QUICK->jolted; }
