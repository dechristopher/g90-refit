/* CW message player, main unit V1.81. keyer.h explains how the text arrives.
 *
 * The stock keyer runs every millisecond. While a message plays, it is told that a straight key is connected and gets the
 * message instead of the paddle, so keying, sidetone, transmit/receive switching, hang time and break-in all stay stock.
 * While the head's message editor is open, it is told that break-in is off, so it cannot transmit.
 * It looks at the paddles only at certain moments, so it misses a quick press between them: any press in the gap after an element
 * that is over before the gap is, and a second press of the same paddle during the element. Here every new press counts.
 * A straight key or a bug is keyed as its contact is, and stock follows every bounce. Here a contact that opens for a few ms only has
 * not opened. That can only be known afterwards, so all of the keying comes that much later, and lengths stay as they were.
 * Stock's transmitter starts while the relay for the antenna still moves, up to 5 ms. Here the keying waits for it, and then all of it comes
 * that much later, until the transmitter is switched off again. (This timer is 7 % fast, and the first of its ms may be a short one.)
 * A second key can be in the jack on the side of the head (sidejack.h), and both work at any time. If both are paddles, or both straight keys,
 * they are like one key with two contacts in parallel. If not, the keyer changes over to the one that is touched while the other one rests.
 * What it keys is always decoded: for the editor, or else for the line of text that the stock CW decoder writes. */
#include "../direct.h"
#include "../zoom.h"
#include "../keyer.h"
#include "../prosign.h"
#include "../station.h"
#include "../voice.h"
#include "../qsk.h"
#include "../sidejack.h"

#define FRAME ((volatile unsigned char *)0x2000d968)          /* last good frame from the head */
#define WORD(off) (*(volatile unsigned *)(FRAME + (off)))
#define REPLY (*(volatile unsigned *)0x2000d7f8)              /* stock only uses bit 30, see voice-main */
#define OURS 0xfffffffu
#define FRAME_ON_ITS_WAY (*(volatile unsigned *)0x2000d74c == 1)              /* to the head, REPLY in it */
#define LINK_LOST (*(volatile unsigned char *)0x2000d752)     /* no good frame from the head for 0.6 s */
#define SWITCHED (*(volatile unsigned char *)0x20005ae8)      /* 1 when the main loop has switched over to transmit, 0 when it is back */
#define WANTED (*(volatile unsigned *)0x2000bcb0)             /* 1 = someone wants to transmit. It changes before SWITCHED does, both ways */
#define TRANSMITS (SWITCHED && WANTED)                        /* bit 30 of REPLY will not do: stock leaves it at 0 for the microphone's key */
#define TRANSMIT_ALLOWED (WORD(0x24) >> 17 & 1)               /* inside a band; stock checks it for the paddle too */

#define RECEIVES (*(volatile unsigned *)0x2000d744)            /* a frame from the head, by DMA, ... */
#define TO_COME (*(volatile unsigned *)0x4002642c)            /* ... so many bytes are still missing ... */
#define ARRIVED ((unsigned *)0x2000d6d0)                      /* ... of FRAME_SIZE here ... */
#define PATIENCE (*(volatile unsigned *)0x2000d73c)           /* ... and stock starts again when nothing has come for so many ms, 10 at first */
void receive(void *, int) AT(0x0800709d);                     /* from the first byte on */
enum { FRAME_SIZE = 0x60 };

struct keyer {                                                /* stock, at 0x2000bcf8 */
    void (*output)(int down, int transmit);
    unsigned (*paddle)(void);
    int gap0, mode, iambic, left, gap, gap1, break_in, gap2, down, transmit, hang, hang_left;    /* left: ms of this element; gap: after it */
    float dit, ratio;                                         /* ms; dah / dit */
    int element;                                              /* the last one: 1 = dit, 2 = dah */
};
enum { STRAIGHT, PADDLE, SWAPPED };                           /* mode */
_Static_assert(__builtin_offsetof(struct keyer, break_in) == 0x20 && __builtin_offsetof(struct keyer, element) == 0x40, "layout");
void stock_keyer(struct keyer *) AT(0x0800e025);
unsigned stock_paddle(void) AT(0x0800ad1d);

int stock_decoded(void *, char *) AT(0x0800cbdd);             /* takes one received character, 0 = there is none */
#define DECODER_TABLE ((const char *)0x08017edc)              /* by code, as in morse[]; 0 = unknown */
#define DECODER_CODES 0x76
#define LINE ((volatile char *)0x2000d804)                    /* what has been decoded, 27 characters, on its way to the head */
int pin_is_high(unsigned, unsigned) AT(0x08012505);

struct ear {                                                  /* turns keying into characters */
    unsigned heard;                                           /* as in keyer.h, from bit 0 */
    int dit;                                                  /* ms */
    unsigned short ms, last, length[LONGEST_CODE + 1];        /* since the last change; the element before; this character's */
    unsigned char on, down, bounce, count, space;             /* on: for the editor */
    volatile unsigned char in, out;                           /* of text[], for the decoder's line */
    char text[16];
};
struct paddles {
    unsigned (*read)(void);
    unsigned char open[2], closed[2];                         /* ms, FOREVER at most; closed: how long it is, or was */
    unsigned char waiting;                                    /* a bit for each paddle: pressed, but its element has not begun; */
                                                              /* HELD: it counts as closed; NEW: and may become a press to remember */
    unsigned char debounce;                                   /* ms */
    unsigned char stuck;                                      /* a bit for each contact that is not listened to: 0-1 on the back, 2-3 on the side */
    unsigned contact;                                         /* its last 32 ms, latest in bit 0, 1 = closed; short breaks are filled in */
};
enum { HELD = 4, NEW = 16, BUSY = 64, FOREVER = 200 };
struct late {                                                 /* the keying on its way to the transmitter */
    unsigned long long past;                                  /* the key's last 64 ms, latest in bit 0, 1 = down */
    unsigned char lag, air, begun;                            /* ms that all of it comes later, if it has begun; ms since the relay was told */
    unsigned short apart;                                     /* ms that the last two transmissions were */
};
struct side {                                                 /* the jack on the side of the head */
    unsigned past[2];                                         /* its contacts, the latest ms in bit 0, 1 = closed */
    unsigned short apart;                                     /* ms that none has been closed, PAUSE at most */
    unsigned char silent, kind;                               /* ms since the last message, 255 at most; 1 + a mode, 0 = there is no key */
    unsigned char lag, uses;                                  /* ms that all of it comes later; bits: the jacks that the keyer listens to */
    unsigned short taken;                                     /* not the jack's, but here is room: characters for the line of text, see station.h */
};
enum { BACK = 1, SIDE = 2, LOST = 110, LEAST = 2 };           /* uses; the head says it every 20 ms while a contact is closed, else every 128; */
                                                              /* lag: another message may just have been on its way */
enum { CLOSES = 7, EDGE = 8, LATEST = 62, PAUSE = 300 };      /* ms: for the relay; until the last element has faded out; for lag; for apart */
enum { BREAK = 4, REST = 15, PRESS = 10 };                              /* ms open before a press is a new one, and ms it has to last. Both and the */
                                                              /* debounce time: else a contact or an arm that rebounds is one, too */
struct play {
    unsigned got;                                             /* one bit for each part received */
    int left;                                                 /* ms until the next change */
    unsigned short pause;                                     /* half seconds between repeats, 0 = play once */
    unsigned char number, running, down, lead, code, pos, touched;
    unsigned char text[3 * RECORD_PART];
    struct ear ear;
    struct paddles paddles;
    struct late late;
    struct side side;
};
#define PLAY ((struct play *)0x2000db30)                      /* patch.toml moves the heap up, so start-up clears this too */
_Static_assert((int)&OWN_DIT == 0x2000db30 + __builtin_offsetof(struct play, ear.dit), "decoder-main looks at these two");
_Static_assert((int)&OWN_REST == 0x2000db30 + __builtin_offsetof(struct play, ear.ms), "and at this");
_Static_assert(sizeof(struct play) <= 0x100 - 24 - sizeof(struct quick), "patch.toml reserves 0x120: then come qsk.h, sidetone-main and stuck-main");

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

/* Has the head sent a message instead of a frame? What it says may already be up to 11 ms old, if a frame was in the way. So that this does not
 * make an element longer or shorter, all of it comes as much later, until there has been a pause. */
static void side_jack(struct side *s)
{
    unsigned got = RECEIVES == 1 ? FRAME_SIZE - TO_COME : 0, *last = ARRIVED + got / 4 - 2, old = LEAST;
    for (int i = 0; i < 2; i++)
        s->past[i] = s->past[i] << 1 | (s->past[i] & 1);
    if (got && got <= 24 && got % sizeof(struct jack_message) == 0 && last[0] == ~last[1]) {
        for (int i = 0; i < 2; i++) {
            unsigned other = (s->past[i] ^ last[0] >> JACK_MS * i) & JACK_MASK, news = other & other >> 1 & other >> 2;
            s->past[i] ^= other;                              /* a ms or two only mean that the two clocks do not agree */
            if (news && old < 33u - (unsigned)__builtin_clz(news))
                old = 33u - (unsigned)__builtin_clz(news);
        }
        s->kind = last[0] >> JACK_KIND & 3;
        s->silent = 0;
        if (s->apart == PAUSE || old > s->lag)
            s->lag = (unsigned char)old;
        receive(ARRIVED, FRAME_SIZE);
    } else {
        if (s->silent >= LOST)
            s->past[0] = s->past[1] = 0;
        if (s->silent < 255)
            s->silent++;
        else
            s->kind = 0;
        if (s->kind && RECEIVES == 1 && !got)
            PATIENCE = 10;                                    /* to start again would lose a message that comes at the same time */
    }
    s->apart = (s->past[0] | s->past[1]) << 16 ? 0 : s->apart < PAUSE ? s->apart + 1 : PAUSE;
}
static unsigned side_pin(const struct side *s) { return (s->past[0] >> s->lag & 1) | (s->past[1] >> s->lag & 1) << 1; }
static unsigned back_pin(void) { return (pin_is_high(0x40020c00, 0x100) ? 0 : 1) | (pin_is_high(0x40020c00, 0x200) ? 0 : 2); }

__attribute__((weak)) unsigned stuck(unsigned contacts, unsigned known) { return (void)contacts, (void)known, 0; }     /* stuck-main's */
static unsigned find_stuck(const struct side *s)              /* what the head has not told us is not open for certain */
{
    return stuck(back_pin() | side_pin(s) << 2, s->kind && s->silent < LOST ? 15 : 3);
}
unsigned side_contacts(void) { return side_pin(&PLAY->side) & ~(unsigned)PLAY->paddles.stuck >> 2; }           /* voice-main asks, too */
static unsigned back_contacts(void) { return back_pin() & ~(unsigned)PLAY->paddles.stuck; }
static unsigned any_paddle(void)                              /* stock's is dead outside the amateur bands */
{
    return (PLAY->side.uses & BACK ? back_contacts() : 0) | (PLAY->side.uses & SIDE ? side_contacts() : 0);
}
static unsigned both_paddles(void)                            /* instead of stock's */
{
    unsigned side = PLAY->side.uses & SIDE && TRANSMIT_ALLOWED && !LINK_LOST ? side_contacts() : 0;
    return (PLAY->side.uses & BACK ? stock_paddle() & back_contacts() : 0) | side;
}

static void forget(struct paddles *p)
{
    p->open[0] = p->open[1] = p->closed[0] = p->closed[1] = p->waiting = 0;
    p->contact = 0;
}

static void choose_jack(struct keyer *k)                      /* and the mode that goes with it */
{
    struct side *s = &PLAY->side;
    int kind = s->kind - 1, resting = !k->left && !k->gap && !k->down && !(PLAY->paddles.waiting & 3);
    if (kind < 0 || kind == k->mode) {
        s->uses = BACK | SIDE;
        return;
    }
    if (s->uses == (BACK | SIDE))
        s->uses = BACK;
    if (resting && !any_paddle()) {
        s->uses ^= BACK | SIDE;
        if (any_paddle())
            forget(&PLAY->paddles);
        else
            s->uses ^= BACK | SIDE;
    }
    if (s->uses == SIDE)
        k->mode = kind;
}

/* A paddle, without its bounces, and it stays closed until its element begins. After a rest it counts at once. While something is being sent, or
 * when a contact has just opened, only when it has been closed for the debounce time. It is open when it has been open for that time. */
static unsigned remember(void)
{
    struct paddles *p = &PLAY->paddles;
    unsigned now = p->read(), bits = p->waiting, late = p->debounce, rest = REST + late, same = late > BREAK ? late : BREAK;
    int rested = !(bits & BUSY) && p->open[0] >= rest && p->open[1] >= rest;
    for (unsigned i = 0; i < 2; i++) {
        unsigned held = HELD << i, new = NEW << i;
        if (now >> i & 1) {
            if (p->open[i] > same) {                          /* else it is still the same press */
                p->closed[i] = 0;
                bits = p->open[i] >= rest ? bits | new : bits & ~new;
            }
            p->open[i] = 0;
            if (p->closed[i] < FOREVER)
                p->closed[i]++;
            if (rested || p->closed[i] >= late)
                bits |= held;
            if (bits & new && p->closed[i] >= PRESS + late)
                bits = (bits & ~new) | 1u << i;
        } else {
            if (p->open[i] < FOREVER)
                p->open[i]++;
            if (p->open[i] > late)
                bits &= ~held;
        }
    }
    p->waiting = (unsigned char)bits;
    return (bits / HELD | bits) & 3;
}

static unsigned steady(void)                                  /* a straight key, without its short breaks */
{
    struct paddles *p = &PLAY->paddles;
    unsigned now = p->read(), past = p->contact << 1, closed = past & -past;   /* closed: the last time that it was */
    forget(p);
    if (now)
        past |= closed && closed <= 2u << p->debounce ? closed | (closed - 1) : 1;
    p->contact = past;
    return p->debounce ? past >> p->debounce & 1 : now;
}

/* Stock's keyer, and then what the transmitter gets of it. Stock makes 50 ms of a hang time of 0, unless it gets another number. */
static void keyed(struct keyer *k, int more)                  /* more: ms of hang time */
{
    struct late *l = &PLAY->late;
    int hang = k->hang, on = TRANSMITS;
    k->hang = (hang ? hang : QUICK->config & REAL_ZERO ? 1 : 50) + more;
    stock_keyer(k);
    k->hang = hang;

    if (!on) {
        if (l->begun)                                         /* what has not been sent yet waits for the next time */
            l->past &= (1ull << l->lag) - 1;
        l->begun = l->air = 0;
        l->apart += l->apart < PAUSE;
    } else if (l->air < CLOSES)
        l->air++;
    l->past = l->past << 1 | (k->down != 0);
    if (!on && !k->transmit)                                  /* only practising */
        l->past = 0;
    if (!l->begun && l->air == CLOSES) {
        int needed = l->past ? 63 - __builtin_clzll(l->past) : 0;
        if (l->apart == PAUSE || l->lag < needed)             /* the main loop, which switches over, is not equally quick each time. That would */
            l->lag = (unsigned char)(needed > LATEST ? LATEST : needed);                    /* be heard in the rhythm, so in a word all are late */
        l->begun = 1;
        l->apart = 0;
    }
    QUICK->key = l->begun && l->past >> l->lag & 1 ? 0.5f : 0;
    if (k->transmit && k->hang_left < EDGE && (l->begun ? l->past << (LATEST - l->lag) : l->past))
        k->hang_left = EDGE;                                  /* there is still something to send */
}

static void paddle_keyer(struct keyer *k)
{
    struct paddles *p = &PLAY->paddles;
    int left = k->left, straight = k->mode == STRAIGHT;
    p->read = k->paddle;
    k->paddle = straight ? steady : remember;
    p->waiting = (unsigned char)((p->waiting & ~BUSY) | (k->left || k->gap || k->down ? BUSY : 0));
    keyed(k, 0);
    k->paddle = p->read;
    if (straight)
        return;
    p->contact = 0;
    if (!left && k->left) {                                   /* an element has begun: that press is dealt with */
        int i = (k->element == 2) != (k->mode == SWAPPED);
        p->waiting &= (unsigned char)~(1 << i | NEW << i);
    }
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
    char sign = e->on ? 0 : prosign(code);                    /* the editor has no place for them */
    if (sign)
        return sign;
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
            if (e->count <= LONGEST_CODE)                     /* one too many: no character */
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

/* Main loop, instead of the stock function that takes a received character. What the stock decoder makes of our own keying, or of the
 * gaps in it, is dropped, until a word space has passed. decoder-main does not listen while we transmit, but takes its time: what
 * it still prints then was heard before, so it goes first. */
static int next_character(void *decoder, char *c, int *own)
{
    struct ear *e = &PLAY->ear;
    if (!LINE[0])                                             /* start with it full: stock swaps two characters when it gets there */
        for (int i = 0; i < 27; i++)
            LINE[i] = ' ';
    if (RECEIVER == ENDING || RECEIVER == SHUT) {
        if (stock_decoded(decoder, c))
            return 1;
        if (RECEIVER == ENDING)
            return 0;
    }
    if (e->out != e->in) {
        *c = e->text[e->out % sizeof e->text];
        e->out++;
        *own = 1;
        return 1;
    }
    while (stock_decoded(decoder, c))
        if (!e->down && !e->count && e->ms >= 7 * e->dit)
            return 1;
    return 0;
}

int decoded(void *decoder, char *c)
{
    int own = 0, one = next_character(decoder, c, &own);
    unsigned t = PLAY->side.taken;
    if (one)
        PLAY->side.taken = (unsigned short)(((t + 1) & TAKEN_BITS) | (((t >> (OWN - TAKEN)) << 1 | (unsigned)own) & OWN_BITS) << (OWN - TAKEN));
    return one;
}

static void record(struct keyer *k)
{
    int break_in = k->break_in;
    unsigned (*paddle)(void) = k->paddle;
    k->break_in = 0;
    k->transmit = 0;
    k->paddle = any_paddle;
    paddle_keyer(k);
    k->break_in = break_in;
    k->paddle = paddle;
}

__attribute__((weak)) unsigned station(void) { return 0; }    /* decoder-main puts a branch to its own here */

/* The head may ask all the time, and the answer changes often. A frame that is on its way must not change, or it does not count. */
static unsigned about_text(void)
{
    if (FRAME_ON_ITS_WAY)
        return REPLY & 0xffffff0;
    unsigned answer = station();
    return (answer ? answer : NOT_YET << STATION) | (unsigned)PLAY->side.taken << TAKEN;
}
__attribute__((weak)) unsigned voice_message(unsigned word) { return (void)word, 0; }         /* voice-main, too. 0 = it is not about one */

void keyer(struct keyer *k)                                   /* every ms, just after a new frame may have been taken */
{
    struct play *p = PLAY;
    unsigned word = WORD(ZOOM_WORD), number = word >> 29, part = word >> 24 & 31;
    unsigned mode = FRAME[(FRAME[0x36] & 1) * 16 + 9], state, spoken = voice_message(word);
    int backs_mode = k->mode, straight, recording = 0;
    unsigned (*backs_paddle)(void) = k->paddle;

    side_jack(&p->side);
    p->paddles.stuck = (unsigned char)find_stuck(&p->side);
    choose_jack(k);
    k->paddle = both_paddles;
    straight = k->mode == STRAIGHT;
    p->touched = p->running && ((stock_paddle() & back_contacts()) | side_contacts()) ? p->touched + 1 : 0;    /* also the jack that is not in use */
    if (number != p->number || (p->running && (p->touched > 2 || (mode & ~1u) != 4 || !TRANSMIT_ALLOWED || LINK_LOST))) {
        p->left = p->down ? (int)k->dit : 0;                  /* do not run the last element into the first one of the paddle */
        p->down = p->lead = p->code = 0;
        p->running = 0;
        if (number != p->number) {
            p->number = (unsigned char)number;
            p->running = number && part != VOICE_PART;
            p->got = p->pos = 0;
        }
    }
    if (!number)
        p->paddles.debounce = (word >> 6 & DEBOUNCE_MAX) ^ DEBOUNCE;
    if (!number && part == CONFIG_PART)
        QUICK->config = word >> CONFIG_AT & CONFIG_BITS;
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
        k->mode = STRAIGHT;
        k->paddle = message_key;
        if (p->lead && k->break_in) {                         /* switch to transmit before the first element, not during it */
            k->transmit = 1;
            k->hang_left = k->hang ? k->hang : 50;
        }
        keyed(k, (int)k->dit);                                /* not to receive between its dits, just as with a paddle */
        k->mode = stock_mode;
        k->paddle = paddle;
        straight = 0;
        forget(&p->paddles);
    } else if (!number && part == RECORD_PART && !LINK_LOST) {
        recording = 1;
        record(k);
    } else {
        if (!TRANSMIT_ALLOWED || LINK_LOST)                   /* the paddle is dead then */
            forget(&p->paddles);
        paddle_keyer(k);
    }
    if (p->ear.on != recording || !p->ear.dit) {              /* start afresh, but remember the speed of a straight key */
        p->ear.on = (unsigned char)recording;
        p->ear.down = p->ear.bounce = p->ear.count = p->ear.space = 0;
        p->ear.last = 0;
        p->ear.ms = 60000;
    }
    listen(&p->ear, k, straight);
    k->mode = backs_mode;
    k->paddle = backs_paddle;
    state = spoken ? spoken : p->number | (p->running ? RUNNING : 0) | (FRAME[EXTRA_BYTE] & ASK && !recording ? about_text() : p->ear.heard << HEARD);
    state &= OURS;                                            /* the bits above say that we transmit, and what is stuck */
    if ((REPLY & OURS) != state)
        REPLY = (REPLY & ~OURS) | state;
}
