/* CW message player, main unit V1.81. keyer.h explains how the text arrives.
 *
 * The stock keyer runs every millisecond. While a message plays, it is told that a straight key is connected and gets the
 * message instead of the paddle, so keying, sidetone, transmit/receive switching, hang time and QSK all stay stock. */
#include "../zoom.h"
#include "../keyer.h"

#define FRAME ((volatile unsigned char *)0x2000d968)          /* last good frame from the head */
#define WORD(off) (*(volatile unsigned *)(FRAME + (off)))
#define REPLY (*(volatile unsigned *)0x2000d7f8)              /* stock only uses bit 30 */
#define LINK_LOST (*(volatile unsigned char *)0x2000d752)     /* no good frame from the head for 0.6 s */
#define TRANSMIT_ALLOWED (WORD(0x24) >> 17 & 1)               /* inside a band; stock checks it for the paddle too */

struct keyer {                                                /* stock, at 0x2000bcf8 */
    void (*output)(int down, int transmit);
    unsigned (*paddle)(void);
    int gap0, mode, gap1[4], break_in, gap2, down, transmit, hang, hang_left;       /* mode 0 = straight key */
    float dit, ratio;                                         /* ms; dah / dit */
};
_Static_assert(__builtin_offsetof(struct keyer, break_in) == 0x20 && __builtin_offsetof(struct keyer, ratio) == 0x3c, "layout");
#define stock_keyer ((void (*)(struct keyer *))0x0800e025)

struct play {
    unsigned got;                                             /* one bit for each part received */
    int left;                                                 /* ms until the next change */
    unsigned short pause;                                     /* half seconds between repeats, 0 = play once */
    unsigned char number, running, down, lead, code, pos, touched;
    unsigned char text[3 * PAUSE_PART];
};
#define PLAY ((struct play *)0x2000db30)                      /* patch.toml moves the heap up, so start-up clears this too */
_Static_assert(sizeof(struct play) <= 0x80, "patch.toml reserves this much");

static unsigned message_key(void) { return PLAY->down; }

static void next(struct play *p, int dit, int dah)
{
    if (p->down) {                                            /* one dit of silence after every element */
        p->down = 0;
        p->left = dit;
    } else if (p->code > 1) {
        p->left = p->code & 1 ? dah : dit;
        p->code >>= 1;
        p->down = 1;
        p->lead = 0;
    } else if (p->got >> (p->pos / 3) & 1) {                  /* otherwise wait for that part */
        unsigned c = p->text[p->pos];
        if (c != END) {
            p->lead = p->pos == 0;
            p->pos++;
            p->code = morse[c];
            p->left = c ? 2 * dit : 4 * dit;                  /* letters are 3 dits apart, words 7 */
        } else if (p->got >> PAUSE_PART) {
            p->pos = 0;
            p->left = p->pause * 500;
            p->running = p->pause != 0;
        }
    }
}

void keyer(struct keyer *k)                                   /* every ms, just after a new frame may have been taken */
{
    struct play *p = PLAY;
    unsigned word = WORD(ZOOM_WORD), number = word >> 29, part = word >> 24 & 31;
    unsigned mode = FRAME[(FRAME[0x36] & 1) * 16 + 9], state;

    p->touched = p->running && k->paddle() ? p->touched + 1 : 0;
    if (number != p->number || (p->running && (p->touched > 2 || (mode & ~1u) != 4 || !TRANSMIT_ALLOWED || LINK_LOST))) {
        p->left = p->down ? (int)k->dit : 0;                  /* do not run the last element into the first one of the paddle */
        p->down = p->lead = p->code = 0;
        p->running = 0;
        if (number != p->number) {
            p->number = (unsigned char)number;
            p->running = number != 0;
            p->got = p->pos = 0;
        }
    }
    if (p->running) {
        if (part == PAUSE_PART)
            p->pause = (unsigned short)(word >> 6);
        else
            for (int i = 0; i < 3; i++)
                p->text[3 * part + (unsigned)i] = word >> (6 + 6 * i) & 63;
        p->got |= 1u << part;
    }
    if (p->left)
        p->left--;
    if (p->running && !p->left)
        next(p, (int)k->dit, (int)(k->dit * k->ratio));

    if (p->running || p->left) {
        int stock_mode = k->mode;
        unsigned (*paddle)(void) = k->paddle;
        k->mode = 0;
        k->paddle = message_key;
        if (p->lead && k->break_in) {                         /* switch to transmit before the first element, not during it */
            k->transmit = 1;
            k->hang_left = k->hang ? k->hang : 50;
        }
        stock_keyer(k);
        k->mode = stock_mode;
        k->paddle = paddle;
    } else {
        stock_keyer(k);
    }
    state = p->number | (p->running ? RUNNING : 0);
    if ((REPLY & 15) != state)
        REPLY = (REPLY & ~15u) | state;
}
