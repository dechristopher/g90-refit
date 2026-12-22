/* CW message player, main unit V1.81. keyer.h explains how the text arrives.
 *
 * The stock keyer runs every millisecond. While a message plays, it is told that a straight key is connected and gets the
 * message instead of the paddle, so keying, sidetone, transmit/receive switching, hang time and QSK all stay stock.
 * While the head's message editor is open, it is told that QSK is off, so it cannot transmit.
 * What it keys is always decoded: for the editor, or else for the line of text that the stock CW decoder writes. */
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

#define stock_decoded ((int (*)(void *, char *))0x0800cbdd)   /* takes one received character, 0 = there is none */
#define DECODER_TABLE ((const char *)0x08017edc)              /* by code, as in morse[]; 0 = unknown */
#define DECODER_CODES 0x76
#define LINE ((volatile char *)0x2000d804)                    /* what has been decoded, 27 characters, on its way to the head */
#define pin_is_high ((int (*)(unsigned, unsigned))0x08012505)

struct ear {                                                  /* turns keying into characters */
    unsigned heard;                                           /* as in keyer.h, from bit 0 */
    int dit;                                                  /* ms */
    unsigned short ms, last, length[7];                       /* since the last change; the element before; this character's */
    unsigned char on, down, bounce, count, space;             /* on: for the editor */
    volatile unsigned char in, out;                           /* of text[], for the decoder's line */
    char text[16];
};
struct play {
    unsigned got;                                             /* one bit for each part received */
    int left;                                                 /* ms until the next change */
    unsigned short pause;                                     /* half seconds between repeats, 0 = play once */
    unsigned char number, running, down, lead, code, pos, touched;
    unsigned char text[3 * RECORD_PART];
    struct ear ear;
};
#define PLAY ((struct play *)0x2000db30)                      /* patch.toml moves the heap up, so start-up clears this too */
_Static_assert(sizeof(struct play) <= 0x100, "patch.toml reserves this much");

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

static unsigned any_paddle(void)                              /* the stock one is dead outside the amateur bands */
{
    return (pin_is_high(0x40020c00, 0x100) ? 0 : 1) | (pin_is_high(0x40020c00, 0x200) ? 0 : 2);
}

static void hear(struct ear *e, char c)
{
    if (e->on) {
        e->heard = ((e->heard >> HEARD_COUNT) + 1 & 31) << HEARD_COUNT | (e->heard & 0xfff) << 6 | (unsigned)(c - ' ');
    } else {
        e->text[e->in % sizeof e->text] = c;
        e->in++;
    }
}

static char meaning(const struct ear *e, unsigned code)       /* 0 = none */
{
    for (unsigned c = 1; c < 64; c++)
        if (morse[c] == code)
            return (char)(' ' + c);
    return !e->on && code < DECODER_CODES ? DECODER_TABLE[code] : 0;
}

static void listen(struct ear *e, const struct keyer *k, int straight)
{
    int dit, dah;
    if (!straight || !e->dit)
        e->dit = (int)k->dit;
    if (e->ms < 60000)
        e->ms++;
    e->bounce = k->down != e->down ? e->bounce + 1 : 0;
    if (e->bounce == 4) {                                     /* every change counts 4 ms late, so lengths stay right */
        e->bounce = 0;
        e->down = (unsigned char)k->down;
        if (e->down) {
            if (!e->count && e->ms >= 5 * e->dit)
                e->space = 1;
        } else {
            if (e->count < 7)
                e->length[e->count++] = e->ms;
            int less = e->ms < e->last ? e->ms : e->last, more = e->ms + e->last - less;
            if (straight && more >= 2 * less && more <= 6 * less)     /* a dit and a dah show the speed; tuning up does not */
                e->dit = (less + more / 3) / 2;
            e->last = e->ms;
        }
        e->ms = 0;
    }
    dit = e->dit;
    dah = straight ? 2 * dit : (int)(k->dit * (1 + k->ratio) / 2);              /* at least this long */
    if (!e->down && e->count && e->ms >= 2 * dit) {
        unsigned code = 1;
        while (e->count)
            code = code << 1 | (e->length[--e->count] >= dah);
        char c = meaning(e, code);
        if (c) {
            if (e->space)
                hear(e, ' ');
            e->space = 0;
            hear(e, c);
        }
    }
}

/* Main loop, instead of the stock function that takes a received character. What the receiver makes of our own keying, or of the
 * gaps in it, is dropped, until a word space has passed. */
int decoded(void *decoder, char *c)
{
    struct ear *e = &PLAY->ear;
    if (!LINE[0])                                             /* start with it full: stock swaps two characters when it gets there */
        for (int i = 0; i < 27; i++)
            LINE[i] = ' ';
    if (e->out != e->in) {
        *c = e->text[e->out % sizeof e->text];
        e->out++;
        return 1;
    }
    while (stock_decoded(decoder, c))
        if (!e->down && !e->count && e->ms >= 7 * e->dit)
            return 1;
    return 0;
}

static void record(struct keyer *k)
{
    int break_in = k->break_in;
    unsigned (*paddle)(void) = k->paddle;
    k->break_in = 0;
    k->transmit = 0;
    k->paddle = any_paddle;
    stock_keyer(k);
    k->break_in = break_in;
    k->paddle = paddle;
}

void keyer(struct keyer *k)                                   /* every ms, just after a new frame may have been taken */
{
    struct play *p = PLAY;
    unsigned word = WORD(ZOOM_WORD), number = word >> 29, part = word >> 24 & 31;
    unsigned mode = FRAME[(FRAME[0x36] & 1) * 16 + 9], state;
    int straight = k->mode == 0, recording = 0;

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
    if (p->running && part != RECORD_PART) {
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
        straight = 0;
    } else if (!number && part == RECORD_PART && !LINK_LOST) {
        recording = 1;
        record(k);
    } else {
        stock_keyer(k);
    }
    if (p->ear.on != recording || !p->ear.dit) {              /* start afresh, but remember the speed of a straight key */
        p->ear.on = (unsigned char)recording;
        p->ear.down = p->ear.bounce = p->ear.count = p->ear.space = 0;
        p->ear.last = 0;
        p->ear.ms = 60000;
    }
    listen(&p->ear, k, straight);
    state = p->number | (p->running ? RUNNING : 0) | p->ear.heard << HEARD;
    if ((REPLY & 0x7ffffff) != state)
        REPLY = (REPLY & ~0x7ffffffu) | state;
}
