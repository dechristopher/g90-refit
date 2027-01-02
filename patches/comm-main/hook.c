/* The COMM jack, main unit V1.81: a computer can copy the voice messages out of the radio and into it, and have this unit start again.
 *
 * Flashing the main unit erases all of its flash but the bootloader, and the messages with it. So the page of the flasher takes them out before, and
 * puts them back after. It also saves somebody from turning the radio off and on: this unit restarts, and then its bootloader listens.
 *
 * Stock sets up both ways of the serial port (USART1, 115200 baud, 8N1), sends a page about itself once a second, and never listens. Here DMA puts what
 * comes into a ring, all the time, and the main loop looks for a request in there:
 *
 *   "G90>"  what it asks for  message 0 to 3  bytes behind this, 2  place, 4  how many, 2  checksum, 2     and then these bytes
 *
 * The answer has the same form, but with "G90<", with a status in place of "how many", and with the same place, so that one that comes late is not
 * taken for another. The checksum is the one of XMODEM, over all but itself. Numbers have their low byte first. The computer asks again when it hears
 * nothing, and every request can come twice.
 *
 *   L  look      what there is: struct about
 *   G  get       so many bytes of the sound of a message, from this place on
 *   P  put       bytes of a message into RAM. It does not change what is in the flash
 *   K  keep      the message is all there: samples, the loudest of them, and the sum as in recording.h. It goes into the flash, and L tells how that went
 *   B  boot      start again
 *
 * What is not one of these, or is damaged, has no answer. So nothing happens when a terminal is connected, or a CAT cable by mistake. */
#include "../direct.h"
#include "../recording.h"

#define DMA ((volatile unsigned *)0x40026400)                 /* DMA2. Stock uses its streams 0, 1 and 6 */
enum { CLEAR = 0x0c / 4, CLEAR_5 = 0xf40, CLEAR_7 = 0xf400000, STREAM_5 = 0x88 / 4, STREAM_7 = 0xb8 / 4, TO_COME = 1, FROM = 2, MEMORY = 3, ON = 1 };
enum { RECEIVES = 0x08000500, SENDS = 0x08000440 };           /* channel 4, bytes, one after the other in memory. To receive: round and round */
#define USART1 ((volatile unsigned short *)0x40011000)
enum { STATUS = 0, DATA = 2, CONTROL_3 = 10, OVERRUN = 8, ALL_SENT = 0x40, BY_DMA = 0xc0 };
#define TRANSMITS (*(const volatile unsigned char *)0x20005ae8)
#define CHIP ((const unsigned *)0x1fff7a10)                   /* no two have the same number */
int stock_write(int, const char *, int) AT(0x0800ac25);       /* to this jack. It waits for each byte */
void amplifier(int, int) AT(0x0800561d);                      /* 2: speaker and phones; dB, below -6 is off */

enum { RING = 4096, MOST_IN = 1024, MOST_OUT = 2048 };        /* bytes */
enum { QUIET = 3200, STALE = 100 };                           /* "ms": without stock's page after a request; until the rest of one does not come any more */
enum { ASKS = 0x3e303947, ANSWERS = 0x3c303947 };             /* "G90>" and "G90<" */
enum { DONE, NOT_NOW, WRONG };                                /* status */

struct frame { unsigned magic; unsigned char what, message; unsigned short length; unsigned at; unsigned short more, sum; unsigned char data[]; };
enum { HEADER = sizeof(struct frame) };
struct about {
    unsigned char version, state, unused[2];                  /* state: 1 = it is writing one, 2 = the last one could not be written */
    unsigned chip[3];
    struct { int samples, loudest; unsigned sum; } messages[4];                /* 0 samples: there is none */
};
struct comm {
    unsigned taken;                                           /* of the ring, up to here */
    unsigned heard;                                           /* when the last request came */
    unsigned come, since;                                     /* so many bytes wait for the rest of a request, since then */
    unsigned char talks, boots;
    unsigned in[(HEADER + MOST_IN) / 4], out[(HEADER + MOST_OUT) / 4];
    unsigned char ring[RING];
};
#define C ((struct comm *)0x20010800)
_Static_assert(sizeof(struct comm) <= 0x2000, "behind it is nothing of ours, but the map says so");

void start_again(void) __attribute__((noreturn));             /* fault-main */
void every_pass(void);                                        /* voice-main, and these, too */
unsigned char *room_for(int);
void keep_it(int samples, int loudest);
int keeps_it(void);
int makes_sound(void);
unsigned voice_clock(void);

static unsigned checksum(const struct frame *f)
{
    const unsigned char *p = (const unsigned char *)f, *end = f->data + f->length;
    unsigned crc = 0;
    for (; p < end; p = p + 1 == (const unsigned char *)&f->sum ? f->data : p + 1) {
        crc ^= (unsigned)*p << 8;
        for (int i = 0; i < 8; i++)
            crc = crc << 1 ^ (crc & 0x8000 ? 0x1021 : 0);
    }
    return crc & 0xffff;
}

static void listen(void)                                      /* after any kind of reset, and should DMA ever stop */
{
    DMA[STREAM_5] = 0;
    DMA[CLEAR] = CLEAR_5;
    DMA[STREAM_5 + TO_COME] = RING;
    DMA[STREAM_5 + FROM] = (unsigned)&USART1[DATA];
    DMA[STREAM_5 + MEMORY] = (unsigned)C->ring;
    C->taken = C->come = C->talks = C->boots = 0;
    USART1[CONTROL_3] |= BY_DMA;
    DMA[STREAM_5] = RECEIVES;
    DMA[STREAM_5] = RECEIVES | ON;
}

static int sends(void) { return DMA[STREAM_7] & ON; }
static void answer(const struct frame *asked, unsigned status, int length)     /* data is in there already */
{
    struct frame *f = (struct frame *)C->out;
    f->magic = ANSWERS;
    f->what = asked->what;
    f->message = asked->message;
    f->length = (unsigned short)length;
    f->at = asked->at;
    f->more = (unsigned short)status;
    f->sum = (unsigned short)checksum(f);
    DMA[CLEAR] = CLEAR_7;
    DMA[STREAM_7 + TO_COME] = (unsigned)(HEADER + length);
    DMA[STREAM_7 + FROM] = (unsigned)&USART1[DATA];
    DMA[STREAM_7 + MEMORY] = (unsigned)f;
    USART1[STATUS] = (unsigned short)~ALL_SENT;
    DMA[STREAM_7] = SENDS;
    DMA[STREAM_7] = SENDS | ON;
}

static void copy(unsigned char *to, const unsigned char *from, unsigned n)
{
    while (n--)
        *to++ = *from++;
}

static int look(struct about *a)
{
    a->version = 1;
    a->state = (unsigned char)keeps_it();
    a->unused[0] = a->unused[1] = 0;
    for (int i = 0; i < 3; i++)
        a->chip[i] = CHIP[i];
    for (int i = 0; i < 4; i++) {
        int there = stored(i);
        a->messages[i].samples = there;
        a->messages[i].loudest = there ? SECTOR(i)->loudest : 0;
        a->messages[i].sum = there ? SECTOR(i)->sum : 0;
    }
    return sizeof *a;
}

static void request(const struct frame *f)
{
    unsigned char *data = ((struct frame *)C->out)->data, *room;
    const unsigned *keep = (const unsigned *)(const void *)f->data;
    int n = f->message & 3, length = 0;
    unsigned status = DONE, end = f->at + (f->what == 'G' ? f->more : f->length);
    if (f->what == 'L') {
        length = look((struct about *)(void *)data);
    } else if (f->what == 'G') {
        if (f->more > MOST_OUT || f->at > MOST / 2 || end > (unsigned)words_of(stored(n)) * 4)
            status = WRONG;
        else
            copy(data, SECTOR(n)->sound + f->at, (unsigned)(length = f->more));
    } else if (f->what == 'P') {
        if (f->at > MOST / 2 || end > MOST / 2)
            status = WRONG;
        else if (!(room = room_for(n)))
            status = NOT_NOW;
        else
            copy(room + f->at, f->data, f->length);
    } else if (f->what == 'K') {
        if (f->length != 12 || keep[0] - 1 >= MOST || keep[1] > 32768)
            status = WRONG;
        else if (!(room = room_for(n)))
            status = NOT_NOW;
        else if (sum_of((const unsigned *)(const void *)room, words_of((int)keep[0])) != keep[2])
            status = WRONG;
        else
            keep_it((int)keep[0], (int)keep[1]);
    } else if (f->what == 'B') {
        C->boots = !TRANSMITS && !makes_sound();
        status = C->boots ? DONE : NOT_NOW;
    } else {
        return;
    }
    C->talks = 1;
    C->heard = voice_clock();
    answer(f, status, length);
}

void look_for_requests(void)                                  /* main loop */
{
    struct comm *c = C;
    if (!(DMA[STREAM_5] & ON)) {
        listen();
        return;
    }
    if (USART1[STATUS] & OVERRUN)                             /* bytes that came before there was DMA */
        (void)USART1[DATA];
    if (c->talks && voice_clock() - c->heard > QUIET)
        c->talks = 0;
    if (sends())
        return;
    if (c->boots) {
        if (TRANSMITS)
            c->boots = 0;
        else if (USART1[STATUS] & ALL_SENT) {
            amplifier(2, -7);
            start_again();
        }
        return;
    }
    for (;; c->taken = (c->taken + 1) % RING) {
        unsigned come = (RING - DMA[STREAM_5 + TO_COME] - c->taken) % RING, length = HEADER;
        struct frame *f = (struct frame *)c->in;
        if (come && c->ring[c->taken] != (ASKS & 255))
            continue;
        for (unsigned i = 0; i < length && i < come; i++) {
            ((unsigned char *)f)[i] = c->ring[(c->taken + i) % RING];
            if (i == HEADER - 1 && f->magic == ASKS && f->length <= MOST_IN)
                length = HEADER + f->length;
        }
        if (come < length) {
            if (come != c->come)
                c->come = come, c->since = voice_clock();
            if (!come || voice_clock() - c->since < STALE)
                return;
        } else if (f->magic == ASKS && f->length <= MOST_IN && checksum(f) == f->sum) {
            c->taken = (c->taken + length) % RING;
            request(f);
            return;
        }
    }
}

int print_page(int file, const char *text, int size)          /* stock's page, or nothing of it while a computer talks with us */
{
    return DMA[STREAM_5] & ON && (C->talks || sends()) ? size : stock_write(file, text, size);
}
