/* Voice messages, main unit V1.81. voice.h explains what the head asks for.
 *
 * Recording: the converter samples the microphone all the time, also while receiving, for VOX. So nothing is transmitted. The samples are
 * taken as they come, reduced to 8 kHz, packed into 4 bits each (IMA ADPCM), and kept in RAM until the head says SAVE.
 * Sending: they take the place of the microphone, in the first step of stock's code. So everything behind that is as for the live voice:
 * the filter, the compressor, the limiter of clean-main and the power control. The transmitter is switched by stock, as for VOX or a key, which
 * also checks the band. The microphone's key or a paddle stops the message; with the microphone's key held, it just goes on live. PTT in the socket
 * on the back only counts when the message is over, or in the pause before it repeats.
 * Keeping: each message has a sector of 128 KB in the upper half of the flash, far behind the firmware. Erasing one takes a second or two,
 * and all of this unit stands still for it. Nothing is erased that is neither empty nor ours, unless the head says DELETE.
 * From a computer: a message can also come over the COMM jack (comm-main), into the same RAM, and from there into the flash as if it had been recorded. */
#include "../direct.h"
#include "../zoom.h"
#include "../keyer.h"
#include "../recording.h"

#define FRAME ((const volatile unsigned char *)0x2000d968)    /* last good frame from the head */
#define MODE FRAME[(FRAME[0x36] & 1) * 16 + 9]
#define TRANSMIT_ALLOWED (FRAME[0x26] >> 1 & 1)               /* inside a band */
#define LINK_LOST (*(const volatile unsigned char *)0x2000d752)
#define MICROPHONE_KEY (FRAME[0x24] >> 7)                     /* it is on the head */
#define REQUESTS (*(volatile unsigned *)0x2000bca4)           /* who wants to transmit: bits 1 and 2 as in touched(), 4 the keyer, 5 VOX */
#define REPLY (*(volatile unsigned *)0x2000d7f8)              /* third word of the frame to the head */
#define BY_ITSELF (1u << 30)                                  /* in there: transmitting, and not because of the microphone's key */
#define HAS_BEGUN (*(const volatile unsigned *)0x2000bcac)    /* 1 from the pass that switches over to transmit to the one that switches back */
#define BY_SOCKET 4u
#define BY_VOX 0x20u
#define BY_ANYONE 0x3eu
#define BY_OTHERS 0x7cu                                       /* than the microphone's key */
#define VOX_HEARS (*(volatile unsigned char *)0x20002f88)
#define VOX_LEFT (*(volatile int *)0x20002f8c)                /* until it lets go */
#define VOX_LEVEL (*(volatile float *)0x20002f94)
#define OURS 0x40u                                            /* stock looks at this bit, too, but never sets it */
#define TRANSMITS (*(const volatile unsigned char *)0x20005ae8)
#define MUTED (*(const volatile int *)0x20003028)             /* blocks until the sound is let through after switching over */
#define MICROPHONE (*(const unsigned *const volatile *)0x20001eac)            /* this block: 32 times left and right, halves swapped */
#define RECEIVED ((float *)0x20004be8)                        /* this block of received audio, on its way to the volume control */
#define SIDETONE ((float *)0x20002f9c)
void to_float(const int *, float *, int) AT(0x0800f24d);
int pin_is_high(unsigned, unsigned) AT(0x08012505);

/* PTT in the socket on the back is one wire for both ways. While the radio transmits for any other reason, it pulls that wire down itself (PC14), for
 * an amplifier, and so its pin (PC13) says nothing. Stock only looks at it when nobody else has asked for nine passes of its main loop. Up to V2.0
 * we looked there ourselves: a message took the radio's own PTT for somebody's, stopped, and kept the transmitter on. So what counts here is what
 * stock has found. In the middle of a message that cannot change. */
enum { KEYS = 3, SPEAKS = 4, SOCKET = 8 };                    /* what touched() returns: two contacts, the microphone's key, and that one */

enum { BLOCK = 32, BY = 48000 / RATE, TAPS = 96 };
enum { FULL_POWER = 4600 };                                  /* the loudest sample that this takes. From there on the meter is amber */
enum { SETTLE = 300, SETTLE_PTT = 60 };                       /* ms, before recording: the click of REC; until the loudspeaker is silent */
enum { STEP = RATE / 125, STEPS = 18, KEY_NOISE = STEP * STEPS, SHORTEST = RATE / 4, FADE = RATE / 50 };          /* samples */
enum { HALF_SECOND = 535 };                                   /* "ms": the timer gives 1071 a second */
enum { TAIL = 60, TOLD = 150, TOUCHED = 3, PATIENCE = 3000 };                  /* ms: silence at the end; until the head knows that we write; a real touch;
                                                               * until the next piece from the computer */

struct coder { int value, index; };
struct voice {
    unsigned magic;
    volatile unsigned char does, live;                        /* live = the microphone's key has taken over from a message */
    volatile unsigned char shut;                              /* the microphone is, after a message, until the transmitter is off */
    unsigned char number, message, action, held, touched, look, strange, failed, pause;
    unsigned char in_ram;                                     /* the message that ROOM holds, + 1 */
    unsigned char taken, lost;                                /* the one that comes from a computer, + 1; the last of those is not in the flash */
    volatile int ms, at, end;                                 /* ms left or passed; samples */
    int samples, loudest;                                     /* of the one in RAM */
    const unsigned char *from;
    struct coder coder;
    int phase;
    float gain;                                               /* for listening to it */
    float quiet;                                              /* 1 = received audio is off */
    volatile float level;                                     /* of the microphone, 1 = full scale */
    unsigned short recent[STEPS];                             /* the loudest of every STEP that may still be the noise of a key */
    float in, out, sent[BLOCK], last[TAPS / BY], history[TAPS + BLOCK];
    volatile unsigned clock;                                  /* "ms" */
    unsigned code[28];                                        /* flash_work() */
};
enum { IDLE, SENDING, PAUSING, RECORDING, HEARING, WRITING, TAKING };            /* TAKING: what a computer sends, into ROOM */
#define ROOM ((unsigned char *)0x10000000)                    /* the 64 KB of RAM that only the processor can reach. Stock does not use them */
#define CLOCKS (*(volatile unsigned *)0x40023830)
#define CLOCK_OF_ROOM (1u << 20)                              /* on after a reset. We do not rely on it */
_Static_assert(MOST / 2 <= 0x10000, "64 KB");
#define S ((struct voice *)0x2002e000)                        /* behind decoder-main's station finder */
_Static_assert(sizeof(struct voice) <= 0x400, "the stack comes down to 0x2002f800");

static int limit(int x, int low, int high) { return x < low ? low : x > high ? high : x; }

/* ---- 4 bits a sample: IMA ADPCM ---- */

static const unsigned short steps[89] = {
    7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190,
    209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272,
    2499, 2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493, 10442, 11487, 12635, 13899, 15289, 16818, 18500,
    20350, 22385, 24623, 27086, 29794, 32767};

static int unpack(struct coder *c, unsigned code)
{
    static const signed char change[8] = {-1, -1, -1, -1, 2, 4, 6, 8};
    int step = steps[c->index], by = step >> 3;
    by += (code & 4 ? step : 0) + (code & 2 ? step >> 1 : 0) + (code & 1 ? step >> 2 : 0);
    c->value = limit(code & 8 ? c->value - by : c->value + by, -32768, 32767);
    c->index = limit(c->index + change[code & 7], 0, 88);
    return c->value;
}

static unsigned pack(struct coder *c, int sample)
{
    int step = steps[c->index], off = sample - c->value;
    unsigned code = 0;
    if (off < 0)
        code = 8, off = -off;
    for (unsigned bit = 4; bit; bit >>= 1, step >>= 1)
        if (off >= step)
            code |= bit, off -= step;
    unpack(c, code);
    return code;
}

/* ---- between 8 and 48 kHz: 0 to 3 kHz as it is, from 4.9 kHz on 50 dB down ---- */

static const float taps[TAPS / 2] = {                         /* the other half is the same, backwards */
    -9.094e-05f, -0.0003129f, -0.0005265f, -0.0006375f, -0.0005572f, -0.0002407f, 0.0002813f, 0.0008909f, 0.0014f, 0.001601f, 0.001333f,
    0.0005519f, -0.0006217f, -0.001905f, -0.002909f, -0.003241f, -0.002635f, -0.001068f, 0.001181f, 0.003557f, 0.005349f, 0.005877f, 0.004721f,
    0.001894f, -0.002073f, -0.006196f, -0.009255f, -0.01012f, -0.008096f, -0.003241f, 0.003547f, 0.01062f, 0.01591f, 0.0175f, 0.01412f,
    0.00572f, -0.006357f, -0.01941f, -0.02985f, -0.03391f, -0.02855f, -0.01221f, 0.01459f, 0.04916f, 0.08697f, 0.1224f, 0.1499f, 0.1649f};

static void louder(struct voice *v, int than) { v->loudest = than > v->loudest ? than : v->loudest; }

static void keep(struct voice *v)                             /* a block from the microphone */
{
    float *new = v->history + TAPS, loudest = 0;
    const unsigned *from = MICROPHONE;
    for (int i = 0; i < TAPS; i++)
        v->history[i] = v->history[i + BLOCK];
    for (int i = 0; i < BLOCK; i++) {
        unsigned x = from[2 * i];
        float in = (float)(int)(x >> 16 | x << 16) * 0x1p-31f;
        v->out = in - v->in + 0.995f * v->out;                /* without DC */
        v->in = in;
        new[i] = v->out;
        in = v->out < 0 ? -v->out : v->out;
        loudest = in > loudest ? in : loudest;
    }
    v->level = loudest > v->level ? loudest : 0.99f * v->level;
    if (v->does != RECORDING || v->ms < (v->pause ? SETTLE_PTT : SETTLE))
        return;
    for (; v->phase < BLOCK; v->phase += BY) {
        const float *a = new + v->phase, *b = a - TAPS + 1;
        float sum = 0;
        for (int k = 0; k < TAPS / 2; k++)
            sum += taps[k] * (a[-k] + b[k]);
        if (v->at < MOST) {
            int sample = limit((int)(32768 * sum), -32768, 32767), at = v->at;
            unsigned code = pack(&v->coder, sample);
            ROOM[at / 2] = (unsigned char)(at & 1 ? ROOM[at / 2] | code << 4 : code);
            unsigned short *loud = &v->recent[at / STEP % STEPS];
            if (at % STEP == 0) {
                louder(v, at < KEY_NOISE ? 0 : *loud);
                *loud = 0;
            }
            sample = sample < 0 ? -sample : sample;
            *loud = (unsigned short)(sample > *loud ? sample : *loud);
            v->at = at + 1;
        }
    }
    v->phase -= BLOCK;
}

static float next(struct voice *v)
{
    int at = v->at, left = v->end - at, edge = at < left ? at : left;
    if (left <= 0)
        return 0;
    float x = (float)unpack(&v->coder, v->from[at / 2] >> (at & 1) * 4 & 15) * 0x1p-15f;
    v->at = at + 1;
    return edge < FADE ? x * (float)edge * (1.0f / FADE) : x;
}

static void sound(struct voice *v, float *out)                /* the next block of the message */
{
    for (int i = 0; i < BLOCK; i++) {
        if (!v->phase) {
            for (int k = TAPS / BY - 1; k > 0; k--)
                v->last[k] = v->last[k - 1];
            v->last[0] = next(v);
        }
        float sum = 0;
        const float *a = taps + v->phase, *b = taps + BY - 1 - v->phase, *new = v->last, *old = v->last + TAPS / BY - 1;
        for (int k = 0; k < TAPS / BY / 2; k++)
            sum += a[BY * k] * new[k] + b[BY * k] * old[-k];
        out[i] = BY * sum;
        v->phase = v->phase == BY - 1 ? 0 : v->phase + 1;
    }
}

/* ---- audio interrupt ---- */

void after_reception(void)                                    /* the received block is behind the AGC and the squelch: noise-main */
{
    struct voice *v = S;
    if (v->magic != MAGIC || (v->quiet == 0 && !v->number && v->does != WRITING))
        return;
    float x[BLOCK], goal = v->does >= RECORDING && v->does != TAKING ? 1 : 0;      /* or the microphone would hear the loudspeaker */
    keep(v);
    if (v->does == HEARING)
        sound(v, x);
    for (int i = 0; i < BLOCK; i++) {
        float q = v->quiet;
        q = q < goal ? q + 1.0f / 512 : q > goal ? q - 1.0f / 512 : q;
        v->quiet = q;
        RECEIVED[i] = (1 - q) * RECEIVED[i] + (v->does == HEARING ? v->gain * x[i] : 0);
    }
}

void instead_of_speech(const int *in, float *out, int n)      /* transmitting: left is what the microphone hears. Replaces to_float() */
{
    struct voice *v = S;
    float x[BLOCK];
    int sends = v->does == SENDING, silent = !sends || MUTED;
    to_float(in, out, n);
    if (v->magic != MAGIC || (!sends && !v->shut))
        return;
    if (!silent)
        sound(v, x);
    for (int i = 0; i < BLOCK; i++) {
        float now = silent ? 0 : x[i];
        out[2 * i] = v->sent[i] = now;
    }
}

void monitor(void)                                            /* so that one can hear what is sent. Right after that, sidetone-main has it */
{
    struct voice *v = S;
    if (v->magic == MAGIC && v->does == SENDING && TRANSMITS)
        for (int i = 0; i < BLOCK; i++)
            SIDETONE[i] += v->gain * v->sent[i];
}

/* ---- timer, every ms ---- */

static void go(struct voice *v, int does)                     /* the audio interrupt may come at any time, so this goes last */
{
    if (v->does == SENDING && does != SENDING)
        v->shut = 1;
    __asm__ volatile("" ::: "memory");
    v->does = (unsigned char)does;
}

static void rewind(struct voice *v)
{
    int in_ram = v->in_ram == v->message + 1, loudest = in_ram ? v->loudest : SECTOR(v->message)->loudest;
    v->from = in_ram ? ROOM : SECTOR(v->message)->sound;
    v->end = in_ram ? v->samples : stored(v->message);
    /* What is sent is as loud as the sidetone. PLAY is as loud as a station if the recording is enough for full power, and else as much
     * quieter as the transmitter will be. */
    v->gain = v->action == SEND ? 0.5f * 32768 / (float)limit(loudest, 500, 32768) : 0.017f * 32768 / (float)limit(loudest, FULL_POWER, 32768);
    v->at = v->phase = v->coder.value = v->coder.index = 0;
    for (int k = 0; k < TAPS / BY; k++)
        v->last[k] = 0;
}

unsigned side_contacts(void);                                 /* keyer-main: the key in the head's jack */
static unsigned touched(void)
{
    unsigned key = (pin_is_high(0x40020c00, 0x100) ? 0 : 1) | (pin_is_high(0x40020c00, 0x200) ? 0 : 2);
    return ((key | side_contacts()) & KEYS) | (MICROPHONE_KEY ? SPEAKS : 0) | (REQUESTS & BY_SOCKET ? SOCKET : 0);
}

static void hand_over(struct voice *v, int to_speech)         /* the message is over; to_speech: with no gap */
{
    int sent = v->does == SENDING;
    go(v, IDLE);
    v->live = sent && to_speech;
    if (v->live)
        v->shut = 0;
}

static void finish(struct voice *v, int by_key)
{
    int did = v->does;
    if (did == IDLE || did >= WRITING)                        /* the main loop ends that itself */
        return;
    hand_over(v, touched() & ~v->held & SPEAKS);
    if (did == RECORDING) {
        int samples = (v->at - (by_key ? KEY_NOISE : 0)) & ~7;
        for (int i = 0; i < STEPS && !by_key; i++)
            louder(v, v->recent[i]);
        v->samples = samples;
        v->in_ram = samples >= SHORTEST ? v->message + 1 : 0;
    }
}

static void begin(struct voice *v, unsigned word)
{
    int n = word >> VOICE_MESSAGE & 3, action = word >> VOICE_ACTION & 7, does = IDLE;
    v->message = (unsigned char)n;
    v->action = (unsigned char)action;
    v->ms = 0;
    v->failed = 0;
    v->pause = word >> VOICE_PAUSE & 63;
    if (action == LOOK)
        v->look = 1;
    if (action == SEND) {
        v->in_ram = 0;
        v->held = (unsigned char)touched();
        v->touched = 0;
        does = stored(n) ? SENDING : IDLE;
    }
    if (action == RECORD) {
        v->in_ram = 0;
        v->loudest = 0;
        does = RECORDING;
    }
    if (action == HEAR && (v->in_ram == n + 1 || stored(n)))
        does = HEARING;
    if (action == DELETE && v->in_ram)
        v->in_ram = 0;
    else if (action == DELETE || (action == SAVE && v->in_ram == n + 1))
        does = WRITING;
    if (does != IDLE)
        rewind(v);
    go(v, does);
}

static void send(struct voice *v)                             /* sending, or waiting to do it again */
{
    unsigned now = touched(), new = now & ~v->held;
    v->held &= (unsigned char)now;                            /* what was down from the start does not count until it is let go */
    v->touched = new ? v->touched + 1 : 0;
    int speaks = v->does == PAUSING && REQUESTS & BY_VOX;
    if (v->touched >= TOUCHED || speaks || !VOICE_MODE(MODE) || !TRANSMIT_ALLOWED || LINK_LOST) {
        hand_over(v, v->touched >= TOUCHED && new & SPEAKS);
    } else if (v->does == SENDING) {
        v->ms = v->at < v->end ? 0 : v->ms + 1;
        if (v->ms > TAIL) {
            v->ms = v->pause * HALF_SECOND;
            go(v, v->pause ? PAUSING : IDLE);
        }
    } else if (--v->ms <= 0) {
        rewind(v);
        v->ms = 0;
        go(v, SENDING);
    }
}

unsigned voice(unsigned word)                                 /* what keyer-main answers to the head, if this is about a voice message */
{
    struct voice *v = S;
    unsigned number = (word >> 24 & 31) == VOICE_PART ? word >> 29 : 0, state, level = 0;
    if (v->magic != MAGIC) {
        for (unsigned *p = (unsigned *)v; p < (unsigned *)(v + 1); p++)
            *p = 0;
        CLOCKS |= CLOCK_OF_ROOM;
        __asm__ volatile("dsb");
        v->magic = MAGIC;
    }
    v->clock++;
    if (v->does == TAKING && v->ms > PATIENCE)                /* the computer has gone */
        v->taken = 0, go(v, IDLE);
    if (number != v->number) {
        finish(v, 1);
        if (v->does >= WRITING)                               /* the new command has to wait */
            return v->ms++, v->number | RUNNING | WRITES << VOICE_STATE | VOICE_ANSWER;
        v->number = (unsigned char)number;
        if (number)
            begin(v, word);
        else
            v->in_ram = 0;                                    /* the head has left the page without saving */
    }
    if (v->live && (!MICROPHONE_KEY || LINK_LOST))            /* without the link we would not hear that it is let go */
        v->live = 0;
    if (v->does == SENDING || v->does == PAUSING)
        send(v);
    else if (v->does != IDLE)
        v->ms++;
    if ((v->does == RECORDING && v->at >= MOST) || (v->does == HEARING && v->at >= v->end))
        finish(v, 0);
    if (!number)
        return 0;

    int kept = stored(v->message), in_ram = v->in_ram == v->message + 1, samples = in_ram ? v->samples : kept;
    state = v->failed ? FAILED : in_ram ? UNSAVED : kept ? SAVED : v->strange ? STRANGE : NOTHING;
    if (v->does == RECORDING || v->does == HEARING)
        state = v->does == RECORDING ? RECORDS : PLAYS, samples = v->at;
    if (v->does >= WRITING)
        state = WRITES;
    for (float x = v->level; level < 15 && x > 0.0055f; x *= 0.7079f)          /* -45 to -3 dB */
        level++;
    unsigned tenths = (unsigned)samples / (RATE / 10);
    return number | (v->does != IDLE ? RUNNING : 0) | state << VOICE_STATE | tenths << VOICE_TENTHS | level << VOICE_LEVEL | VOICE_ANSWER;
}

/* ---- main loop ---- */

struct flash { volatile unsigned access, key, option_key, status, control, options; };
#define FLASH ((struct flash *)0x40023c00)
enum { PROGRAM = 1, ERASE = 2, BY_WORDS = 2 << 8, START = 1 << 16, ERRORS = 0xf2, DATA_CACHE = 1 << 10, CLEAR_IT = 1 << 12 };
#define LOCK (1u << 31)
#define SIZE_KB (*(const volatile unsigned short *)0x1fff7a22)
#define TWO_BANKS (1u << 30)

static int blank(const struct sector *s)
{
    for (const unsigned *p = (const unsigned *)s, *end = p + SECTOR_WORDS; p < end; p++)
        if (*p != 0xffffffff)
            return 0;
    return 1;
}

/* While the flash erases or takes a word, nobody is to read it, or the processor stands still in the middle of something. Up to the first builds of
 * V2.2 this program did, and the interrupts did, up to 15,000 times in a message, with the data cache on and with a wait that had no end. Once the
 * radio stood still for good. Others with this processor have seen that, too (docs/findings.md). So this part runs in RAM, with the interrupts off.
 *
 * control: what to do. Then words go from RAM to the flash; 0 = it only erases. An erase takes 2 s at most. If the flash is still busy after twice
 * that, this unit starts again, because nothing else could run any more. */
__attribute__((naked, used)) static void flash_work(void)     /* (const unsigned *from, volatile void *to, int words, unsigned control) */
{
    __asm__("push {r4, r5, r6, lr}\n movw r4, #0x3c00\n movt r4, #0x4002\n str r3, [r4, #16]\n b 2f\n"
            "1: ldr r5, [r0], #4\n str r5, [r1], #4\n"
            "2: dsb\n mov.w r6, #0x6000000\n"                 /* of the next five: 4 s or more */
            "3: ldr r5, [r4, #12]\n lsls r5, r5, #15\n bpl 4f\n subs r6, #1\n bne 3b\n"
            "movw r0, #0xe000\n movt r0, #0x2002\n movs r1, #0\n str r1, [r0]\n"             /* S->magic: what was going on is over */
            "movw r0, #0xed0c\n movt r0, #0xe000\n movw r1, #4\n movt r1, #0x5fa\n str r1, [r0]\n dsb\n b .\n"
            "4: subs r2, #1\n bpl 1b\n pop {r4, r5, r6, pc}\n"
            ".globl flash_work_end\n flash_work_end:");
}
extern const char flash_work_end[];
_Static_assert((unsigned)S == 0x2002e000, "flash_work() has this number, too");

#define IN_RAM ((void (*)(const unsigned *, volatile void *, int, unsigned))((unsigned)S->code | 1))

static void put(const unsigned *from, volatile void *to, int words) { IN_RAM(from, to, words, PROGRAM | BY_WORDS); }

static void open_flash(void)                                  /* until close_flash() there are no interrupts, and the data cache is off */
{
    const unsigned short *code = (const unsigned short *)((unsigned)flash_work & ~1u), *end = (const unsigned short *)((unsigned)flash_work_end & ~1u);
    for (unsigned short *to = (unsigned short *)S->code; code < end;)
        *to++ = *code++;
    __asm__ volatile("cpsid i\n dsb\n isb");
    FLASH->access &= ~(unsigned)DATA_CACHE;
    if (FLASH->control & LOCK) {
        FLASH->key = 0x45670123;
        FLASH->key = 0xcdef89ab;
    }
    FLASH->status = ERRORS;
}

static void close_flash(void)
{
    FLASH->control = LOCK;
    FLASH->access |= CLEAR_IT;                                /* the data cache may still hold what was there */
    FLASH->access &= ~(unsigned)CLEAR_IT;
    FLASH->access |= DATA_CACHE;
    __asm__ volatile("dsb\n cpsie i");
}

static int write(struct voice *v, int n, int delete)          /* 1 = it is in the flash, or, for DELETE, nothing is */
{
    int words = words_of(v->samples);
    struct sector *s = SECTOR(n);
    const unsigned *from = (const unsigned *)ROOM, *to = (const unsigned *)s->sound;
    unsigned sum = sum_of(from, words), control = ERASE | (8 + (unsigned)n) << 3 | BY_WORDS;
    unsigned head[] = {MAGIC, (unsigned)v->samples, (unsigned)v->loudest, sum};              /* in RAM, as all that is written */
    if (SIZE_KB < 1024 || (SIZE_KB == 1024 && FLASH->options & TWO_BANKS))     /* then sector 8 is not where it is expected */
        return 0;
    if (!delete && s->magic != MAGIC && !blank(s)) {
        v->strange = 1;
        return 0;
    }
    open_flash();
    if (!blank(s)) {
        FLASH->control = control;
        IN_RAM(0, 0, 0, control | START);
    }
    if (!delete) {
        put(head, &s->magic, 1);                              /* from here on one can see whose it is */
        put(from, s->sound, words);
        put(head + 1, &s->samples, 3);
        for (int i = 0; i < words; i++)
            sum = to[i] == from[i] ? sum : ~sum;
        if (sum == s->sum && !(FLASH->status & ERRORS))
            put(head, &s->end, 1);                            /* only now it counts */
    }
    close_flash();
    return delete ? blank(s) : stored(n) == v->samples;
}

/* What comm-main asks for, in the main loop. */
unsigned char *room_for(int n)                                /* where message n from a computer goes, at any time; 0 = not now */
{
    struct voice *v = S;
    __asm__ volatile("cpsid i");
    int ready = v->magic == MAGIC && !v->in_ram && (v->does == IDLE || (v->does == TAKING && v->taken == n + 1));
    if (ready) {
        v->taken = (unsigned char)(n + 1);
        v->ms = 0;
        v->does = TAKING;
    }
    __asm__ volatile("cpsie i");
    return ready ? ROOM : 0;
}
void keep_it(int samples, int loudest)                        /* it is there, so into the flash with it */
{
    struct voice *v = S;
    v->samples = samples;
    v->loudest = loudest;
    v->lost = 0;
    v->ms = 0;
    go(v, WRITING);
}
int keeps_it(void) { return S->does >= WRITING ? 1 : S->lost ? 2 : 0; }        /* 1 = it is still at it, 2 = the last one could not be written */
int makes_sound(void) { return S->magic == MAGIC && S->does != IDLE; }
unsigned voice_clock(void) { return S->clock; }
__attribute__((naked, weak)) void every_pass(void) { __asm__("nop\n bx lr"); }              /* comm-main puts a branch to its own here */

unsigned request(void)                                        /* every pass, where stock looks who wants to transmit */
{
    struct voice *v = S;
    unsigned all;
    if (v->magic == MAGIC) {
        if (v->look) {
            v->look = 0;
            v->strange = SECTOR(v->message)->magic != MAGIC && !blank(SECTOR(v->message));
        }
        if (v->does == WRITING && v->ms > TOLD && !TRANSMITS) {
            int copy = v->taken, lost = !write(v, copy ? copy - 1 : v->message, !copy && v->action != SAVE);
            if (copy)
                v->lost = (unsigned char)lost;
            else
                v->failed = (unsigned char)lost;
            if (!copy && !lost)
                v->in_ram = v->strange = 0;
            v->taken = 0;
            v->does = IDLE;
        }
    }
    every_pass();
    if (v->magic == MAGIC && v->does == SENDING) {            /* VOX hears the message out of the loudspeaker, and would hang on after it */
        VOX_HEARS = 0;
        VOX_LEFT = 0;
        VOX_LEVEL = 0;
    }
    __asm__ volatile("cpsid i");                              /* the keyer has its bit in there, from the timer */
    all = REQUESTS & ~OURS;
    if (v->magic == MAGIC && v->does != SENDING && (!TRANSMITS || all & BY_ANYONE))
        v->shut = 0;
    if (v->magic == MAGIC && (v->does == SENDING || v->live))
        all |= OURS;
    REQUESTS = all;
    /* Stock sets this bit when it begins to transmit, and clears it when it ends. But the head only tells us that the microphone's key has been let go
     * while the bit is not set. So with that key and VOX or the paddle at the same moment, each unit waited for the other, and the transmitter stayed
     * on. And if anything else has set it, the head says that we transmit until we really have. */
    unsigned itself = HAS_BEGUN && all & BY_OTHERS && !MICROPHONE_KEY ? BY_ITSELF : 0;
    if ((REPLY & BY_ITSELF) != itself)
        REPLY ^= BY_ITSELF;
    __asm__ volatile("cpsie i");
    return all;
}

__attribute__((naked)) void request_hook(void)                /* replaces ldr r3, [r9] */
{
    __asm__("push {r4, lr}\n bl request\n mov r3, r0\n pop {r4, pc}");
}
