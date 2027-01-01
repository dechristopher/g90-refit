/* A key in the jack on the side of the head, head unit V1.81. sidejack.h explains how it gets to the main unit.
 *
 * Stock has a function that makes the two pins of its CAT port inputs with a pull-up, and never uses it. Each contact has 100 ohms and 1 nF
 * in between, as in the jack on the back. As a port, one of the pins is an output that is high, and a key would short it. So the pins are what
 * the setting says, and they only become the port again when nothing is connected to ground. A contact that has been closed since then does not
 * count until it has opened once: a plug with two contacts only, for example, has the other one always closed.
 *
 * The USB cable for flashing goes into the same jack, and is still there when the head starts again. Its chip holds contact 2 high, which looks like
 * an open key, and when the line then goes low, for example because the other end of the cable is pulled out, that looks like one that is held down.
 * But a key only lets go of the line. So contact 2 is pulled down for a tick now and then: if it stays high, there is a cable, and neither contact
 * counts until it is gone. Nobody is keying at that time, or has not yet, so this is never in the way of an element. A chip without a supply lives
 * on the little that our pull-up gives, so its line may go up and down by itself. So the line has to be good for a whole second before the contacts
 * count. After power-on the start-up screen takes longer than that.
 *
 * All of this is in the timer interrupt, around stock's function for the link: a message needs the time between two frames. Frames wait for
 * the moment after a change while somebody keys, because the next change is far away then; but not for long, as the settings are in them. */
#include "../direct.h"
#include "../menu.h"
#include "../saved.h"
#include "../sidejack.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define KEY_TYPE (SETTINGS[0x3d] & 3)                         /* 0 straight key, 1 "Paddle L", 2 "Paddle R" */
void stock_link(void) AT(0x0800f915);
#define SENDING (*(volatile unsigned *)0x200075fc)            /* 0 = starts a frame, 1 = sends it, 2 = pause ... */
#define PAUSE (*(volatile unsigned *)0x200075f8)              /* ... for so many ticks */
void start_sending(const void *, int) AT(0x080137d9);
#define SENT_FLAGS (*(volatile unsigned *)0x40020004)         /* DMA1: writing a bit clears it */
#define MAIN_VERSION (*(const volatile unsigned short *)0x2000567e)          /* as in version.h, from its frame. Stock: 0x181 */
void jack_pins(int) AT(0x0801315d);                           /* 1 = two inputs, 0 = the CAT port */
#define PIN_MODES (*(volatile unsigned *)0x40011004)          /* bits 8 and 9: PC10 is an output */
#define PULL (*(volatile unsigned *)0x40011010)               /* of an input, which way: bit 11 = PC11 up, bit 27 = down */
enum { PULL_UP = 1u << 11, PULL_DOWN = 1u << 27 };
#define CAT ((volatile unsigned short *)0x40004800)           /* USART3: state, data at +4, control at +12 */
#define MESSAGE ((volatile struct jack_message *)0x200098ac)  /* unused, after scroll-head's */

enum {                                                        /* in ticks of half a ms */
    CAT_LISTENS = 0x24,                                       /* its receiver, and the interrupt */
    APART = 5,                                                /* the main unit looks once a ms, and then it has to get ready for the next one */
    SEEN_OPEN = 40, FREE = 100,                               /* a contact counts; CAT may have the pins */
    REPEAT = 40, AFTER = 120, STILL_HERE = 255,               /* between messages while a contact is closed, and so long after that; else */
    CABLE = 2, TEST_REST = 14, PASSES = 2,                    /* the contact that a cable drives; between two tests; so many say that there is none */
    CLEAN = 2000,                                             /* the line has been good: then the contacts count */
    KEYING = 600, SOON = 10, LATE = 24, LONGEST = 400,        /* somebody is; when a frame may go then; or when it has to */
};

static int kind_now(int which)
{
    int kind = SAVED->other.side_jack;                        /* 255 = never saved */
    return (void)which, kind > FOR_STRAIGHT_KEY ? FOR_CAT : kind;
}
static void choose_kind(int which, int n) { (void)which, SAVED->other.side_jack = (unsigned char)n; }
static const char *kind_name(int which, int n, char *room)
{
    static const char names[][9] = {"CAT", "Paddle", "Straight"};
    return (void)which, (void)room, names[n];
}
const struct setting side_jack = {0, FOR_STRAIGHT_KEY, kind_now, choose_kind, kind_name, 0};

static int main_unit_knows(void)                              /* 1.121 and up, and 2.0 and up. An older one would lose frames */
{
    int version = MAIN_VERSION;
    return version >= 0x1121 || (version >= 0x200 && version < 0x1000);
}

static void use_pins(struct jack *j, int as_key)
{
    if (as_key) {
        if (!j->is_key || PIN_MODES & 0x300 || CAT[6] & CAT_LISTENS) {       /* also if the main loop has just put them back */
            CAT[6] = (unsigned short)(CAT[6] & ~CAT_LISTENS);
            jack_pins(1);                                     /* pulls both up */
            j->pulled_down = 0;
            if (!j->is_key)
                j->still = KEYING;
            j->is_key = 1;
        }
    } else if (j->is_key && j->open[0] >= FREE && j->open[1] >= FREE) {
        PULL = PULL_UP;
        j->pulled_down = j->passed = 0;
        jack_pins(0);
        (void)CAT[0], (void)CAT[2];                           /* what came in last does not count */
        CAT[6] = (unsigned short)(CAT[6] | CAT_LISTENS);
        j->is_key = 0;
    }
}

static unsigned without_cable(struct jack *j, unsigned closed)               /* the contacts that are closed, and is there a cable? */
{
    if (j->pulled_down) {
        PULL = PULL_UP;
        j->pulled_down = 0;
        j->rest = TEST_REST;
        if (!(closed & CABLE))
            j->passed = j->seen_open = 0, j->still = KEYING;  /* from here on it counts again */
        else if (j->passed < PASSES)
            j->passed++;
        return closed & ~CABLE;                               /* as it was a tick ago */
    }
    if (closed & CABLE & ~j->seen_open)
        j->passed = 0, j->still = KEYING;
    if (j->rest)
        j->rest--;
    else if (!(closed & CABLE) && (!(j->seen_open & CABLE) || j->still >= KEYING))
        PULL = PULL_DOWN, j->pulled_down = 1;
    return closed;
}

static void look(struct jack *j, unsigned closed, unsigned which)            /* which: the contacts that this kind of key has */
{
    unsigned known;
    closed = without_cable(j, closed);
    known = j->seen_open;
    for (int i = 0; i < 2; i++) {
        j->open[i] = closed >> i & 1 ? 0 : j->open[i] < 255 ? j->open[i] + 1 : 255;
        if (j->open[i] >= SEEN_OPEN && j->passed == PASSES && (known || j->still >= KEYING + CLEAN))
            known |= 1u << i;
    }
    j->seen_open = known & 3;
    closed &= known & which;
    j->still += j->still < 0xffff;
    j->half ^= 1;
    for (int i = 0; i < 2; i++) {
        unsigned now = closed >> i & 1, past = j->past[i];
        if (now != (past & 1))
            j->news = 1, j->still = 0;
        j->past[i] = (unsigned short)(j->half ? past << 1 | now : (past & ~1u) | now);
    }
}

static void tell(struct jack *j, int kind)
{
    unsigned hand = KEY_TYPE;
    int closed = (j->past[0] | j->past[1]) & 1;
    if (hand && hand != SAVED->other.hand)                    /* for a paddle here while the other key is a straight one */
        SAVED->other.hand = (unsigned char)hand;
    hand = SAVED->other.hand == 1 ? 1 : 2;

    j->waited += j->waited < 0xffff;
    j->told += j->told < 255;
    if (SENDING == 1) {
        j->line = APART;
        j->waited = 0;
        return;
    }
    if (j->line)
        j->line--;
    SENT_FLAGS = 0x2000;                                      /* or stock takes our message for the frame that it starts next */
    if (!j->line && (j->news || (j->told >= REPEAT && (closed || j->still < AFTER)) || j->told >= STILL_HERE)) {
        unsigned word = (j->past[0] & JACK_MASK) | (j->past[1] & JACK_MASK) << JACK_MS | (1 + (kind == FOR_PADDLE ? hand : 0)) << JACK_KIND;
        MESSAGE->word = word;
        MESSAGE->inverse = ~word;
        start_sending((const void *)MESSAGE, sizeof *MESSAGE);
        j->line = APART;
        j->news = 0;
        j->told = 0;
    }
    if ((j->line || (j->still < KEYING && (j->still < SOON || j->still >= LATE) && j->waited < LONGEST)) && (!SENDING || !PAUSE))
        SENDING = 2, PAUSE = 1;                               /* no frame yet */
}

void link(void)                                               /* timer interrupt, every half ms, instead of the call of stock's */
{
    struct jack *j = JACK;
    int kind = kind_now(0);
    use_pins(j, kind);
    if (j->is_key)
        look(j, JACK_CLOSED, kind == FOR_STRAIGHT_KEY ? 2 : 3);
    else
        j->past[0] = j->past[1] = j->news = j->seen_open = 0;
    if (j->is_key && kind && main_unit_knows())
        tell(j, kind);
    stock_link();
}
