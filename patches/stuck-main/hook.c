/* A stuck key or PTT, main unit V1.81. stuck.h explains it. */
#include "../direct.h"
#include "../qsk.h"
#include "../stuck.h"

#define REQUESTS_OF_OTHERS 0x6eu                              /* all but the keyer, see voice-main */
#define SWITCHED (*(volatile unsigned char *)0x20005ae8)      /* 1 while transmitting */
#define REPLY (*(volatile unsigned *)0x2000d7f8)              /* third word of the frame to the head */
#define FRAME_ON_ITS_WAY (*(volatile unsigned *)0x2000d74c == 1)
int pin_is_high(unsigned, unsigned) AT(0x08012505);
#define ACCESSORY_IS_OFF pin_is_high(0x40020800, 0x2000)      /* the PTT in the socket on the back */

enum { CONTACTS = 4, REST = 10, SECOND = 1071 };              /* ms open that are more than a bounce; the timer's "ms" in a second */
_Static_assert(60 * SECOND < 0x10000, "the longest of stuck_s[] fits into closed[]");
struct guard {
    int on_air;                                               /* ms, because of somebody else than the keyer */
    unsigned short closed[CONTACTS];                          /* ms without a real break */
    unsigned char open[CONTACTS];                             /* ms, REST at most */
    unsigned char good;                                       /* a bit for each contact that has been open since it was stuck, or since power-on */
    volatile unsigned char asked, over;                       /* somebody else wants to transmit; but has done so for too long */
};
#define GUARD ((struct guard *)0x2000dc30)                    /* keyer-main makes room here, and start-up clears it */
_Static_assert(sizeof(struct guard) <= 0x20, "keyer-main reserves this much");

/* Every ms, for keyer-main: which of these contacts are stuck? known: those that can be read at all. */
unsigned stuck_contacts(unsigned contacts, unsigned known)
{
    struct guard *g = GUARD;
    unsigned config = QUICK->config << CONFIG_AT, key = config >> STUCK_AT & STUCK_BITS, limit = config >> LIMIT_AT & LIMIT_BITS, stuck, alarm;
    int most = key && key <= STUCK_CHOICES ? stuck_s[key - 1] * SECOND : 0;
    int longest = limit && limit <= LIMIT_CHOICES ? limit_min[limit - 1] * 60 * SECOND : 0;
    for (int i = 0; i < CONTACTS; i++) {
        unsigned bit = 1u << i;
        if (contacts & bit) {
            g->open[i] = 0;
            if (most && g->closed[i] >= most)
                g->good &= (unsigned char)~bit;
            else if (most)
                g->closed[i]++;
        } else if (!(known & bit)) {
            g->open[i] = 0;
        } else if (g->open[i] < REST) {
            g->open[i]++;
        } else {
            g->closed[i] = 0;
            g->good |= (unsigned char)bit;
        }
    }
    stuck = key == 1 ? 0 : ~g->good & ((1u << CONTACTS) - 1);

    g->on_air = g->asked && SWITCHED ? g->on_air + 1 : 0;
    if (longest && g->on_air >= longest)
        g->over = 1;
    alarm = g->over ? TIME_IS_UP : longest && g->on_air >= longest - WARNING * SECOND ? TIME_RUNS_OUT : stuck & contacts ? KEY_IS_STUCK : ALL_IS_WELL;
    if ((REPLY >> ALARM_AT & 3) != alarm && !FRAME_ON_ITS_WAY)
        REPLY = (REPLY & ~(3u << ALARM_AT)) | alarm << ALARM_AT;
    return stuck;
}

unsigned allowed(unsigned requests)                           /* main loop, when it knows who wants to transmit */
{
    struct guard *g = GUARD;
    g->asked = (requests & REQUESTS_OF_OTHERS) != 0;
    if (!g->asked && ACCESSORY_IS_OFF)                        /* stock does not look at that socket for some passes after CW */
        g->over = 0;
    return g->over ? requests & ~REQUESTS_OF_OTHERS : requests;
}
__attribute__((naked)) void allowed_hook(void)                /* replaces ands r0, r3, #0x7e. Stock then stores r3, and goes by the flags */
{
    __asm__("push {r4, lr}\n mov r0, r3\n bl allowed\n mov r3, r0\n ands r0, r3, #0x7e\n pop {r4, pc}");
}
