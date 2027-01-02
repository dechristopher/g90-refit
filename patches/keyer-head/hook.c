/* CW message memories, head unit V1.81.
 *
 * Hold MODE or BAND in CW: send a message. FUNC, then the same key: edit it. The texts live in a flash page of their own.
 * keyer.h explains how they reach the main unit, which does the sending. */
#include "../callsign.h"
#include "../direct.h"
#include "../draw.h"
#include "../zoom.h"
#include "../keyer.h"
#include "../menu.h"
#include "../extra.h"
#include "../fm.h"
#include "../station.h"
#include "../messages.h"
#include "../voice.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define ZOOM (*(unsigned *)(SETTINGS + ZOOM_WORD))
#define MODE (SETTINGS[(SETTINGS[0x36] & 1) * 16 + 9])        /* 4 CW, 5 CWR */
#define FRAME_OUT ((unsigned char *)0x20007604)               /* copy of the settings that is about to be sent */
#define REPLY (*(volatile unsigned *)0x20005680)              /* third word of the last frame from the main unit */
#define POWER_BYTE 0x2c                                       /* of the frame, and of the settings: watts */
#define KEYS (*(volatile unsigned *)0x200081f0)               /* buttons that are down now */
#define KEY_USED (*(volatile unsigned char *)0x200071c1)      /* stock: this press has done something, ignore the release */
#define PORT_A_INPUT (*(const volatile unsigned *)0x40010808)
#define POWER_IS_UP 4u                                        /* in there */
#define POWER_TIME (*(volatile unsigned short *)0x200071c2)   /* stock counts it down, and at 0 switches off */
#define POWER_TICKS 1500                                      /* 0.75 s */

void popup(void *, const char *, const char *, ...) AT(0x08009a55);
#define POPUP_CTX ((void *)0x20000224)
#define DIAL_FUNCTION (*(int *)0x200071b0)                    /* 0 = tuning */
#define POPUP_SHOWN (*(unsigned char *)0x200071c6)            /* stock then puts the filter icon back after ... */
#define POPUP_MS (*(volatile int *)0x200071bc)

void crc_reset(void) AT(0x080052dd);
unsigned mic_key(void) AT(0x08012e71);
int turned(int) AT(0x08012ea5);                               /* steps since the last call: 0 volume, 1 filter knob, 2 dial */
void delay_ms(int) AT(0x0800a465);
int func_key(int) AT(0x0800b111);                             /* 1 = toggle FUNC */
#define FUNC (*(volatile unsigned char *)0x200071a9)          /* it has been pressed */
void main_screen(void) AT(0x0800bcc1);
void flash_unlock(void) AT(0x08005405);
int flash_erase(const void *) AT(0x0800542d);
int flash_word(const void *, unsigned) AT(0x080054f9);
void flash_lock(void) AT(0x0800541d);
int format(char *, const char *, ...) AT(0x0801baed);

#define WHITE 0xffffff
#define AMBER 0x00bfff
#define GREY 0x808080
#define BLACK 0

/* ---- storage ---- */

/* The pauses are in half seconds, 0 = no repeat. The last one belongs to the voice message with the same number: that byte was always 0. */
struct message { unsigned char length, pause; char text[MAX_TEXT + 2]; unsigned char voice_pause; };
struct store { unsigned magic; struct message message[4]; unsigned sum; };
#define STORE ((const struct store *)0x0803f000)              /* the page that stock leaves free in between its settings */
#define MAGIC 0x314d5743
#define WORDS (sizeof(struct store) / 4)
_Static_assert(sizeof(struct message) == MAX_TEXT + 5, "as it is in the flash of radios that have one");
_Static_assert(0x0803f000 + sizeof(struct store) <= 0x0803f7e0, "the callsign is at the end of the page: callsign.h");

static unsigned sum_of(const struct store *s)
{
    unsigned sum = 0;
    for (const unsigned *p = &s->magic; p < &s->sum; p++)
        sum = (sum << 5 | sum >> 27) ^ *p;
    return sum;
}
static int valid(const struct store *s) { return s->magic == MAGIC && s->sum == sum_of(s); }

static void add_callsign(void)                                /* the flash is open, and its place erased */
{
    for (int i = 0; i < CALLSIGN_WORDS && is_callsign(CALLSIGN); i++)
        flash_word((const void *)(CALLSIGN_COPY + i), CALLSIGN[i]);
}

static int save(struct store *s)
{
    s->sum = sum_of(s);
    flash_unlock();
    flash_erase(STORE);
    for (unsigned i = 0; i < WORDS; i++)
        flash_word((const unsigned *)STORE + i, ((const unsigned *)s)[i]);
    add_callsign();
    flash_lock();
    return valid(STORE) && STORE->sum == s->sum;
}

static void load(struct store *s)
{
    int loaded = valid(STORE);
    for (unsigned i = 0; i < WORDS; i++)
        ((volatile unsigned *)s)[i] = loaded ? ((const unsigned *)STORE)[i] : 0;
    s->magic = MAGIC;
}

void keep_callsign(void)
{
    struct store s;
    if (CALLSIGN_COPY[0] == ~0u) {                                     /* there has not been any: the messages can stay as they are */
        flash_unlock();
        add_callsign();
        flash_lock();
        return;
    }
    load(&s);
    save(&s);
}

int voice_pause(int n) { return valid(STORE) ? STORE->message[n - 1].voice_pause : 0; }
int keep_voice_pause(int n, int pause)
{
    struct store s;
    load(&s);
    s.message[n - 1].voice_pause = (unsigned char)pause;
    return save(&s);
}

/* ---- playing ---- */

__attribute__((naked)) void news_code(void) { __asm__("nop\n bx lr"); }        /* voltage-head puts a branch to its own here */

void show(const char *what, int n, const char *text, int ms)
{
    char title[16];
    format(title, "%s %d", what, n);
    popup(POPUP_CTX, title, text);
    DIAL_FUNCTION = 0;
    POPUP_SHOWN = 1;
    POPUP_MS = ms;
}

/* voice-head puts branches to its own here. Weak, so that the compiler does not reckon with the 0. */
__attribute__((weak)) int send_voice(int n) { return (void)n, 0; }             /* the key is held, in another mode than CW */
__attribute__((weak)) int edit_voice(int n) { return (void)n, 0; }             /* 1 = it had its page open */
__attribute__((weak)) unsigned voice_word(void) { return 0; }                  /* what to tell the main unit, if this is about one */
__attribute__((weak)) const char *voice_trouble(void) { return 0; }            /* why the main unit does not send it */

int send_message(int n)                                       /* MODE or BAND held for the stock second */
{
    const struct message *m = &STORE->message[n - 1];
    if ((MODE & ~1) != 4)
        return send_voice(n);
    if (!valid(STORE) || !m->length) {
        show("MEM", n, "EMPTY", 2000);
        return 0;
    }
    PLAY->number = PLAY->number % 7 + 1;
    PLAY->part = 0;
    PLAY->released = 0;
    PLAY->message = (unsigned char)n;
    show("MEM", n, m->pause ? "REPEAT" : "SEND", 1000);
    return 0;
}

unsigned before_keys(void)                                    /* start of every pass of the main loop: replaces mic_key() */
{
    unsigned mic = mic_key(), keys = KEYS;
    int n = PLAY->message;
    const char *trouble = 0;
    if (!n) {
        news_code();
        return mic;
    }
    if (!keys)
        PLAY->released = 1;                                   /* the key that started it */
    if (mic || (keys && PLAY->released)) {                    /* any other key only stops the message */
        /* Stock ignores the microphone's key while the main unit transmits by itself. After a voice message one wants to speak at once: tell
         * the main unit what stock would, in the frame that ends the message. voice-main sees to it that stock notices the release. */
        if (keys & MICROPHONE_KEY && PLAY->part == VOICE_PART && REPLY & 1u << 30)
            *(volatile unsigned *)(SETTINGS + 0x24) |= 0x80;
        PLAY->message = 0;
        KEY_USED = keys != 0;
        mic = 0;
    } else if ((REPLY & 7) == PLAY->number) {
        trouble = voice_trouble();
        if (trouble || !(REPLY & RUNNING))                    /* finished, or stopped by the paddle */
            PLAY->message = 0;
    }
    POPUP_MS = PLAY->message ? 1000 : 0;
    if (trouble)
        show("VOICE", n, trouble, 2000);
    return mic;
}

/* notch-head, sidetone-head, clean-head, peak-head, autotune-head, power-head, noise-head, scroll-head, fm-head and qsk-head put branches to their own here.
 * Weak, so that the compiler does not reckon with the 0. */
__attribute__((weak)) unsigned notch_code(void) { return 0; }
__attribute__((weak)) unsigned sidetone_code(void) { return 0; }
__attribute__((weak)) unsigned clean_code(void) { return 0; }
__attribute__((weak)) unsigned peak_code(void) { return 0; }
__attribute__((weak)) unsigned ask_code(void) { return 0; }
__attribute__((weak)) unsigned beep_code(void) { return 0; }
__attribute__((weak)) unsigned noise_code(void) { return 0; }
__attribute__((weak)) unsigned scroll_code(void) { return 0; }
__attribute__((naked)) unsigned less_code(void) { __asm__("movs r0, #0\n bx lr"); }          /* milliwatt-head puts a branch here */
__attribute__((weak)) unsigned quick_code(void) { return 0; }
__attribute__((weak)) unsigned repeater_code(void) { return 0; }
__attribute__((naked)) unsigned power_code(unsigned watts) { __asm__("nop\n bx lr"); }      /* voltage-head's: the same, or less */

void before_crc(void)                                         /* timer interrupt, about 20 times a second */
{
    unsigned word = ZOOM & ZOOM_BITS, part = PLAY->part, voice = voice_word();
    if (voice) {
        word |= voice | (unsigned)PLAY->number << 29;
    } else if (PLAY->message) {
        const struct message *m = &STORE->message[PLAY->message - 1];
        unsigned payload = m->pause, following = 0;
        if (part != PAUSE_PART) {
            payload = 0;
            for (unsigned i = 0, at = 3 * part; i < 3; i++, at++)
                payload |= (at < m->length ? (unsigned)(m->text[at] - ' ') & 63 : END) << 6 * i;
            following = 3 * part + 2 < m->length ? part + 1 : PAUSE_PART;       /* the last part is the one with END in it */
        }
        word |= payload << 6 | part << 24 | (unsigned)PLAY->number << 29;
        PLAY->part = (unsigned char)following;
    } else {
        unsigned quick = PLAY->page ? 0 : quick_code();       /* now and then, instead of the other things */
        word |= (OUR_BYTES[2] & DEBOUNCE_MAX) << 6;
        word |= quick ? quick : (PLAY->page ? RECORD_PART << 24 : sidetone_code() | clean_code()) | notch_code();
    }
    *(unsigned *)(FRAME_OUT + ZOOM_WORD) = word;
    FRAME_OUT[EXTRA_BYTE] = (unsigned char)(peak_code() | ask_code() | beep_code() | noise_code());
    FRAME_OUT[SCROLL_BYTE] = (unsigned char)scroll_code();
    unsigned fm = repeater_code();
    FRAME_OUT[MILLIWATT_BYTE] = (unsigned char)(less_code() | (fm ? FM_IS_OURS : 0));
    if (fm)
        FRAME_OUT[FM_BYTE] = (unsigned char)fm;
    FRAME_OUT[POWER_BYTE] = (unsigned char)power_code(FRAME_OUT[POWER_BYTE]);
    crc_reset();
}

/* ---- system menu: debounce of a straight key ---- */

static int debounce_now(int which) { return (void)which, (OUR_BYTES[2] & DEBOUNCE_MAX) ^ DEBOUNCE; }
static void choose_debounce(int which, int ms)
{
    (void)which;
    OUR_BYTES[2] = (unsigned char)((OUR_BYTES[2] & ~DEBOUNCE_MAX) | (ms ^ DEBOUNCE));          /* the rest is notch-head's */
}
static const char *debounce_name(int which, int ms, char *room)
{
    (void)which;
    return ms ? format(room, "%d ms", ms), room : "Off";
}
const struct setting key_debounce = {0, DEBOUNCE_MAX, debounce_now, choose_debounce, debounce_name, 0};

/* ---- editor ---- */

/* One page for the four messages and, as number 0, for the callsign of the start-up screen. Stock has a page of its own for that one, where the dial
 * goes through a single row of letters. The large font has its place below the title. */
enum { THE_CALLSIGN = 0, PER_LINE = 25, TEXT_LEFT = 3, TITLE_LINE = 0x909090 };
static const char letters_and_signs[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/?.,=+(> ";          /* 13 to a row; the space is one left of A */
static const char for_a_callsign[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/?.- ";
static const char *grid_of(int n) { return n ? letters_and_signs : for_a_callsign; }
static int most_of(int n) { return n ? MAX_TEXT : MOST_LETTERS; }

static void draw_cell(const char *grid, int i, int selected)
{
    int x = 2 + i % 13 * 12, y = 52 + i / 13 * 11, wide = grid[i] == ' ' ? 5 * 6 : 6;
    char letter[2] = {grid[i], 0};
    unsigned paper = selected ? AMBER : BLACK;
    box(x, y, x + wide + 2, y + 9, paper);
    write(grid[i] == ' ' ? "SPACE" : letter, x + 2, y + 1, &small, selected ? BLACK : WHITE, paper);
}

static void draw_text(const struct message *m, int caret, int n)
{
    const struct font *f = n ? &small : &large;
    int most = most_of(n);
    for (int i = 0; i <= most; i++) {                         /* one place more, for the caret at the end */
        int line = i == MAX_TEXT ? 2 : i / PER_LINE, x = TEXT_LEFT + (i - line * PER_LINE) * f->width, y = n ? 19 + 19 * line / 2 : 25;
        char letter[2] = {i < m->length ? m->text[i] : ' ', 0};
        if (i < most)
            write(letter, x, y, f, WHITE, BLACK);
        box(x, y + f->height, x + f->width - 1, y + f->height + !n, i == caret ? AMBER : BLACK);
    }
    if (!m->length)
        write_small("SEND CW OR TURN THE DIAL", TEXT_LEFT, 30, GREY);
}

static int insert(struct message *m, int caret, char c, int most)             /* returns the new caret */
{
    if (m->length == most)
        return caret;
    for (int i = m->length++; i > caret; i--)
        m->text[i] = m->text[i - 1];
    m->text[caret] = c;
    return caret + 1;
}

/* The main unit puts a space before a letter if the key has rested for that long. That is right for one word after the other, but whoever has gone
 * back to mend something has rested, too. So there is none right before a letter or inside a word, and what is keyed first after a change by hand
 * goes just where that was. At the end of the text a new word begins, unless something was deleted or added there. A callsign is one word. */
enum hand { AT_THE_KEY, MOVED, CHANGED };                     /* what one did last */
static int insert_keyed(struct message *m, int caret, unsigned heard, unsigned new, enum hand *hand, int n)
{
    for (unsigned i = new < 3 ? new : 3; i-- > 0;) {
        char c = (char)(' ' + (heard >> 6 * i & 63));
        int at_end = caret == m->length;
        if (c == ' ' && (!n || !caret || m->text[caret - 1] == ' ' || (!at_end && m->text[caret] != ' ') || *hand == CHANGED || (*hand == MOVED && !at_end)))
            continue;
        caret = insert(m, caret, c, most_of(n));
        if (c != ' ')
            *hand = AT_THE_KEY;
    }
    return caret;
}

enum { STATUS_ROW = 99 };
static void draw_status(const struct message *m, char selected, int n)
{
    char text[24];
    format(text, "%2d/%d", m->length, most_of(n));
    write_small(text, 126, 5, GREY);
    if (!n)
        return;
    write_small(selected == '+' ? "AR" : selected == '=' ? "BT" : selected == '(' ? "KN" : selected == '>' ? "SK" : "  ", 5, STATUS_ROW, GREY);
    if (m->pause)
        format(text, " REPEAT AFTER %2d.%ds", m->pause / 2, m->pause % 2 * 5);
    else
        format(text, "          NO REPEAT ");
    write_small(text, 35, STATUS_ROW, m->pause ? AMBER : GREY);
}

static void draw_page(const struct message *m, int caret, int n)
{
    static const struct { char name[5]; unsigned char x; } keys[] = {{"SAVE", 1}, {"REP-", 33}, {"DEL", 69}, {"REP+", 99}, {"EXIT", 133}};
    char title[16];
    const char *grid = grid_of(n);
    format(title, n ? "CW Message %d" : "Callsign", n);
    clear_screen();
    write_large(title, TEXT_LEFT, 0, WHITE);
    box(0, 16, 159, 16, TITLE_LINE);
    box(0, 48, 159, 48, WHITE);
    box(0, 110, 159, 110, WHITE);
    if (n) {
        for (unsigned i = 0; i < sizeof keys / sizeof *keys; i++)
            write_small(keys[i].name, keys[i].x, 118, WHITE);
    } else {                                                  /* above the same keys, and there is room for large ones, as in the menu */
        write_small("Shown when you turn it on", TEXT_LEFT, STATUS_ROW, GREY);
        write_large("SAVE", 2, 113, WHITE);
        write_large("DEL", 68, 113, WHITE);
        write_large("EXIT", 126, 113, WHITE);
    }
    for (int i = 0; grid[i]; i++)
        draw_cell(grid, i, i == 0);
    draw_text(m, caret, n);
    draw_status(m, grid[0], n);
}

/* Stock only looks at POWER in the main loop, which waits while a page of ours is open. So that has to look, and to close. Then the main loop finds the
 * same 0, and switches off at once. */
int power_is_held(void)
{
    if (PORT_A_INPUT & POWER_IS_UP)
        POWER_TIME = POWER_TICKS;
    return !POWER_TIME;
}

int leave_page(void)
{
    while (KEYS)                                              /* or the release would switch between VFO and memory */
        delay_ms(1);
    turned(0), turned(1), turned(2);                          /* or they would change the volume and the frequency now */
    clear_screen();
    if (FUNC) {                                               /* or it was opened in the system menu, which draws itself */
        func_key(1);
        main_screen();
    }
    return 0;
}

void message_text(int n, char *text, int size)
{
    const struct message *m = &STORE->message[n - 1];
    int length = valid(STORE) ? m->length : 0, i = 0;
    for (; i < length && i < size - 1; i++)
        text[i] = m->text[i];
    text[i] = 0;
}

__attribute__((naked)) void callsign_is_saved(void) { __asm__("nop\n bx lr"); }              /* saved-head puts a branch to its own here */
int save_callsign(const struct message *m)                    /* 1 = it is in the flash */
{
    volatile char *to = (volatile char *)(CALLSIGN + 2);
    CALLSIGN[0] = m->length ? IS_CALLED : 0;
    CALLSIGN[1] = m->length;
    for (int i = 0; i < 4 * (CALLSIGN_WORDS - 2); i++)
        to[i] = i < m->length ? m->text[i] : 0;
    save_callsign_page();
    callsign_is_saved();
    for (int i = 0; i < CALLSIGN_WORDS; i++)
        if (CALLSIGN_PAGE[i] != CALLSIGN[i])
            return 0;
    return 1;
}

enum { COUNT_AT = HEARD + HEARD_COUNT };

static void edit(int n)                                       /* a message, or THE_CALLSIGN */
{
    struct store s;
    struct message *m = &s.message[n ? n - 1 : 0];
    const char *grid = grid_of(n);
    int cells = length(grid), cell = 0, caret, held = 0, saving = 0, off;
    enum hand hand = AT_THE_KEY;
    unsigned last = KEYS, heard = REPLY;                      /* that may still be about a station, see station.h */
    ASKING = 0;
    load(&s);
    if (!n) {
        const volatile char *from = (const volatile char *)(CALLSIGN + 2);
        m->length = is_callsign(CALLSIGN) ? (unsigned char)CALLSIGN[1] : 0;
        for (int i = 0; i < m->length; i++)
            m->text[i] = from[i];
    }
    caret = m->length;
    PLAY->page = CW_PAGE;                                     /* the paddle writes, and does not send, in every mode */
    draw_page(m, caret, n);
    turned(0), turned(1), turned(2);

    for (;;) {
        unsigned key = KEYS, act = 0, now = REPLY, keyed = ((now >> COUNT_AT) - (heard >> COUNT_AT)) & 31;
        int dial = turned(2), knob = turned(1) + turned(0), all = m->length;
        delay_ms(1);
        if (is_reply(heard) || is_reply(now))
            keyed = 0;
        if (key != last)
            act = key, held = 0;
        else if ((key == 0x11 || key == 0x12 || key == 0x24) && ++held >= 500 && held % 100 == 0)
            act = key;                                        /* DEL and REP repeat */
        last = key;
        heard = now;
        off = power_is_held();
        if (!act && !dial && !knob && !keyed && !off)
            continue;
        if (dial) {
            draw_cell(grid, cell, 0);
            cell = ((cell + dial) % cells + cells) % cells;
            draw_cell(grid, cell, 1);
        }
        caret += knob;
        caret = caret < 0 ? 0 : caret > all ? all : caret;
        if (act == 0x104)                                     /* volume knob: to the end, and from there to the beginning */
            caret = caret < all ? all : 0;
        if (knob || act == 0x104)
            hand = MOVED;
        if (act == 0x101 || act == 0x11)
            hand = CHANGED;
        if (act == 0x101 || act == 0x102)                     /* dial: the chosen character; filter knob: a space */
            caret = insert(m, caret, act == 0x101 ? grid[cell] : ' ', most_of(n));
        if (act == 0x11 && caret > 0) {
            caret--;
            for (int i = caret; i < all - 1; i++)
                m->text[i] = m->text[i + 1];
            m->text[--m->length] = 0;
        }
        if (keyed)
            caret = insert_keyed(m, caret, now >> HEARD, keyed, &hand, n);
        if (act == 0x12 && m->pause > 0)
            m->pause--;
        if (act == 0x24 && m->pause < 60)
            m->pause++;
        saving = act == 0x14;
        if (saving || act == 0x22 || off)
            break;
        if (act || knob || keyed)
            draw_text(m, caret, n);
        draw_status(m, grid[cell], n);
    }
    PLAY->page = NO_PAGE;
    if (saving) {
        int saved = n ? save(&s) : save_callsign(m);
        box(0, STATUS_ROW, 159, STATUS_ROW + 7, BLACK);
        write_small(saved ? "SAVED" : "SAVE FAILED", saved ? 65 : 47, STATUS_ROW, AMBER);
        delay_ms(saved ? 400 : 3000);
    }
    leave_page();
}

int edit_message(int n)                                       /* FUNC, then MODE or BAND */
{
    if (!edit_voice(n))
        edit(n);
    return 0;
}
void edit_callsign(void) { edit(THE_CALLSIGN); }              /* VM held, instead of stock's page. Stock draws the main screen after it */

/* ---- keys ---- */

/* MW, A/B, PRE, CMP, NB and VM, in this order from 1. Holding one of the first five: button-head puts a branch to its own here. Pressing one:
 * notch-head and then button-head have a look first, and return 1 if it was for them. Stock does nothing when the five are held, or has a
 * handler that does nothing. */
int button_held(int which) { return (void)which, 0; }
__attribute__((weak)) int press_used(int which) { return (void)which, 0; }
__attribute__((weak)) int press_used_too(int which) { return (void)which, 0; }
__attribute__((weak)) int after_func_pressed(int which) { return (void)which, 0; }            /* button-head, too: PRE = 0, VM = 1 */
__attribute__((weak)) int is_to_be_changed(void) { return 0; }                                /* and this: 1 = it has shown the list for FUNC and VM */
int vm_held(int argument) { return is_to_be_changed() ? 0 : ((int (*)(int))0x0800bfb5)(argument); }     /* stock: the callsign */
int button_pressed(int which)
{
    static const struct { int argument; int (*handler)(int); } stock[] = {
        {0, (int (*)(int))0x0800cef5}, {1, (int (*)(int))0x0800a9f9}, {1, (int (*)(int))0x0800a805}, {1, (int (*)(int))0x0800a89d},
        {0, (int (*)(int))0x0800b73d}, {1, (int (*)(int))0x0800aca9}};
    return press_used(which) || press_used_too(which) ? 0 : stock[which - 1].handler(stock[which - 1].argument);
}

/* Our entries, then the stock table of the main loop, which goes through all of it and calls every entry that fits. So the six that
 * button_pressed() calls are not in stock[]. The first entry is special: stock's code has its key and handler as constants, and only
 * looks at it for a press. It has to be the one of PRE, as in stock, and patch.toml puts our handler there, too.
 *
 * 0x40000000: held for a second. 0x80000000: pressed after FUNC. The last one in stock[] is new: holding the volume knob, for
 * volume-head. Without that patch it only redraws the volume. */
struct event { unsigned keys; int argument; unsigned handler; };
struct own_event { unsigned keys; int argument; int (*handler)(int); };
const struct { struct own_event own[22]; struct event stock[34], end; } events = {{
    {0x14, 3, button_pressed}, {0x44, 1, button_pressed}, {0x42, 2, button_pressed}, {0x12, 4, button_pressed}, {0x11, 5, button_pressed},
    {0x40000018, 1, send_message}, {0x40000028, 2, send_message}, {0x40000048, 3, send_message}, {0x40000088, 4, send_message},
    {0x80000018, 1, edit_message}, {0x80000028, 2, edit_message}, {0x80000048, 3, edit_message}, {0x80000088, 4, edit_message},
    {0x40000044, 1, button_held}, {0x40000042, 2, button_held}, {0x40000014, 3, button_held}, {0x40000012, 4, button_held},
    {0x40000011, 5, button_held}, {0x22, 6, button_pressed}, {0x40000022, 0, vm_held}, {0x80000014, 0, after_func_pressed},
    {0x80000022, 1, after_func_pressed}}, {
    {0x80000012, 0, 0x0800b0d1}, {0x40000012, 0, 0x0800ae71},
    {0x80000011, 0, 0x0800b091}, {0x40000011, 0, 0x0800a9b5}, {0x24, 1, 0x0800a8e5},
    {0x80000024, 1, 0x0800a855}, {0x40000024, 0, 0x0800b209},
    {0x21, 1, 0x0800b111}, {0x40000021, 1, 0x0800bfa5}, {0x80000044, 0, 0x0800cc99},
    {0x80000042, 0, 0x0800aa35}, {0x41, 1, 0x0800a929}, {0x40000041, 0, 0x0800cb51},
    {0x84, 0, 0x0800b519}, {0x80000084, 0, 0x0800b419}, {0x40000084, 0, 0x0800bf95}, {0x82, 0, 0x0800ba6d},
    {0x80000082, 0, 0x0800b615}, {0x40000082, 1, 0x0800ae45}, {0x81, 0, 0x0800a94d}, {0x40000081, 1, 0x0800a879},
    {0x80000081, 0, 0x0800b34d}, {0x101, -1, 0x0800b17d}, {0x40000101, 0, 0x0800ab45}, {0x80000101, 1, 0x0800b17d},
    {0x104, 1, 0x0800a8c1}, {0x80000104, 0, 0x0800b8a9}, {0x102, 0, 0x0800aba9}, {0x40000102, 0, 0x0800bf51},
    {0x28, 1, 0x0800b029}, {0x18, -1, 0x0800b029}, {0x88, 1, 0x0800afb1}, {0x48, -1, 0x0800afb1},
    {0x40000104, 0, 0x0800a8c1}}, {0, 0, 0}};
