/* CW Auto Tune, head unit V1.81: hold a button (button-head), and the station that is heard is at the CW tone. decoder-main listens all
 * the time and knows where it is; station.h explains how the head asks.
 *
 * The dial moves, and with it our own frequency, as one wants before calling somebody. If RIT is on, only the receiver moves: then the
 * dial is where we want to transmit. The same goes for a memory, because stock does not let the dial move there. */
#include "../direct.h"
#include "../define.h"
#include "../messages.h"
#include "../station.h"
#include "../zoom.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define VFO (SETTINGS + (SETTINGS[0x36] & 1) * 16)
#define FREQUENCY (*(int *)(VFO + 4))
#define MODE (VFO[9])                                         /* 4 CW, 5 CWR */
#define OFFSETS (*(unsigned *)(SETTINGS + RIT_WORD))
#define FLAGS (*(unsigned *)(SETTINGS + 0x24))
#define MEMORY 0x40u
#define DECODING 0x100000u
#define REPLY (*(volatile unsigned *)0x20005680)              /* third word of the last frame from the main unit */
void delay_ms(int) AT(0x0800a465);
int format(char *, const char *, ...) AT(0x0801baed);
enum { PATIENCE = 1500 };                                     /* ms. It takes 0.1 s, or 0.7 s if the dial has just moved */

int move_dial(int hz);                                        /* define-head */

/* For the main unit; timer interrupt. The answer also says whose the decoded text is, and that is on the usual screen, too. Not on the page of a
 * message, which wants to know what is keyed. */
unsigned ask_bits(void)
{
    int text = FLAGS & DECODING && (MODE & ~1) == 4 && PLAY->page == NO_PAGE;
    return ASKING || text ? ASK : 0;
}

static int say(const char *text) { return brief_popup("CW TUNE", text); }

static int round10(int hz) { return (hz + 100005) / 10 * 10 - 100000; }       /* the display, and RIT, have steps of 10 Hz */

int auto_tune(void)
{
    char room[16];
    unsigned answer = 0;
    int hz, by, rit = (short)OFFSETS;
    if ((MODE & ~1) != 4)
        return say("CW ONLY");
    REPLY = REPLY & ~ANSWER;                                  /* cwview-head asks all the time, and that one may be from before the last click */
    ASKING = 1;
    for (int ms = 0; ms < PATIENCE && !(answer & ANSWER); ms++) {
        delay_ms(1);
        answer = REPLY;
    }
    ASKING = 0;
    hz = (int)(answer >> STATION & 0x7ff) - 1024;
    if (!(answer & ANSWER) || hz == -1024)
        return say("NO SIG");
    if (MODE == 5)                                            /* there a higher pitch is lower on the air */
        hz = -hz;
    if (rit || FLAGS & MEMORY) {
        by = round10(rit + hz) - rit;
        if (rit + by > 500 || rit + by < -500)
            return say("TOO FAR");
        OFFSETS = (OFFSETS & 0xffff0000) | ((unsigned)(rit + by) & 0xffff);
    } else {
        by = round10(FREQUENCY % 10 + hz) - FREQUENCY % 10;
        move_dial(by);
    }
    format(room, by > 0 ? "+%d Hz" : "%d Hz", by);
    return say(room);
}
