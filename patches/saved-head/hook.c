/* Settings of ours beyond stock's, head unit V1.81, and where they are kept so that they do not get lost.
 *
 * Stock saves its settings when the radio is switched off: it erases the page 0x0803e000 of the flash and fills the first 908 of its 2048 bytes. If
 * the DC cable is pulled while the head is running, it does the same in a hurry, with what is left of the power. That does not last to the end: up
 * to V1.151 ours came last, and were gone then (seen on the radio with Recenter).
 *
 * So ours are in two places. In stock's page, as always. And in a log in the page 0x0803e800, behind what stock's menus save there. An entry is
 * added as soon as something is new, when there is still all the power, and nothing erases that page when the power fails. Each entry has a number
 * and a sum. At power-on the one with the highest number counts, of those that are whole. There is room for 9, and only the next one after them
 * needs the page to be erased, so this does not wear out the flash.
 *
 * The filters are the end of stock's part, and may be missing, too. So an entry also has them, but they are only used in that case.
 *
 * And the callsign, which comes back here after the head has been flashed (callsign.h). */
#include "../callsign.h"
#include "../direct.h"
#include "../filter.h"
#include "../saved.h"

#define TICKS (*(volatile unsigned *)0x200055d4)              /* 2000 a second */
#define ON_AIR (*(volatile unsigned char *)0x200071c7)
#define SETTINGS ((const volatile unsigned *)0x200057ec)      /* stock's, the first 96 of those 908 bytes */
#define MENU_WORDS ((const volatile unsigned *)0x0803e800)    /* what stock's menus save */
void flash_unlock(void) AT(0x08005405);                       /* never twice: the flash could refuse everything then */
int flash_erase(const volatile void *) AT(0x0800542d);
int flash_word(const volatile void *, unsigned) AT(0x080054f9);
void flash_lock(void) AT(0x0800541d);
void next_table(void **, int *) AT(0x0800df85);               /* what stock reads next, and how many words */
void load_filters(void);                                      /* filter-head, at power-on: checks them, and makes them fit the mode */
void save_callsign(void) AT(0x0800fed5);                      /* erases its page and writes it */

enum { FIRST = sizeof(struct saved) / 4, WORDS = FIRST + sizeof(struct newer) / 4, STOCKS_WORDS = 39 };
struct filters { signed char edge[NCLASS][4]; unsigned char second, unused[3]; };              /* edge: in units of 50 Hz. second: a bit for each */
struct entry {
    unsigned ours[WORDS];
    struct filters filters;
    unsigned unused[6], number, sum;                          /* unused: all 1, for settings still to come */
};
enum { CONTENT = __builtin_offsetof(struct entry, number) / 4 };
#define IN_PAGE ((const volatile struct entry *)0x0803e400)
#define LOG ((const volatile struct entry *)0x0803e8a0)
enum { ENTRIES = (0x0803f000 - 0x0803e8a0) / sizeof(struct entry) };
_Static_assert(sizeof(struct saved) % 4 == 0 && sizeof(struct newer) % 4 == 0 && sizeof(struct entry) == 4 * 48, "layout");
_Static_assert(0x0803e800 + 4 * STOCKS_WORDS <= 0x0803e8a0 && 0x0803e400 + sizeof(struct entry) <= 0x0803e800, "layout");
#define LAST_OF_STOCKS ((const volatile unsigned *)0x0803e388)                /* the last word of stock's in the page: of the last filter */
#define COPY_OF_V1_149 ((const volatile unsigned *)0x0803e488)                /* the callsign, and of V1.150. Now filters: never like one */

static volatile unsigned *ours(int i) { return i < FIRST ? (volatile unsigned *)SAVED + i : (volatile unsigned *)NEWER + i - FIRST; }

/* ---- entries ---- */

static unsigned add(unsigned sum, unsigned word) { return (sum << 5 | sum >> 27) ^ word; }
enum { NO_WORDS = 0x53415645 };                               /* where a sum begins */

static int is_whole(const volatile struct entry *e)
{
    unsigned sum = NO_WORDS;
    for (const volatile unsigned *p = e->ours; p < &e->sum; p++)
        sum = add(sum, *p);
    return e->sum == sum;
}
static const volatile struct entry *last_in_log(void)         /* 0 = none */
{
    for (int i = ENTRIES; i--;)
        if (is_whole(&LOG[i]))
            return &LOG[i];
    return 0;
}
static const volatile struct entry *newest(void)
{
    const volatile struct entry *e = last_in_log();
    return is_whole(IN_PAGE) && (!e || IN_PAGE->number >= e->number) ? IN_PAGE : e;
}
static unsigned next_number(void)
{
    const volatile struct entry *e = newest();
    return e ? e->number + 1 : 1;
}

static void collect(struct entry *e)                          /* what is set now */
{
    for (int i = 0; i < CONTENT; i++)
        ((unsigned *)e)[i] = i < WORDS ? *ours(i) : ~0u;
    for (int i = 0; i < NCLASS; i++) {
        for (int n = 0; n < 4; n++)
            e->filters.edge[i][n] = (signed char)(CLASSES[i]->edge[n] / 50);
        if (!CLASSES[i]->second)
            e->filters.second &= (unsigned char)~(1u << i);
    }
}

static void write_entry(const volatile struct entry *to, unsigned number)     /* the flash is open, and this place erased */
{
    struct entry e;
    unsigned sum = NO_WORDS;
    collect(&e);
    e.number = number;
    for (int i = 0; i <= CONTENT; i++) {
        unsigned word = ((unsigned *)&e)[i];
        sum = add(sum, word);
        if (word != ~0u)                                      /* that is there already */
            flash_word((const volatile unsigned *)to + i, word);
    }
    flash_word(&to->sum, sum);
}

/* ---- when ---- */

void save_ours(void)                                          /* the end of saving stock's page, and the flash is still open */
{
    write_entry(IN_PAGE, next_number());
    flash_lock();
    if (CALLSIGN[0] == ~0u && is_callsign(CALLSIGN_COPY))     /* only a factory reset can have erased the one and not the other */
        keep_callsign();
}

void menu_words_are_saved(void)                               /* the same for the page with the log: all of it has been erased */
{
    write_entry(LOG, next_number());
    flash_lock();
}

static void begin_anew(void)                                  /* it is full */
{
    unsigned stocks[STOCKS_WORDS], number = next_number();
    for (int i = 0; i < STOCKS_WORDS; i++)
        stocks[i] = MENU_WORDS[i];
    flash_unlock();
    flash_erase(MENU_WORDS);
    for (int i = 0; i < STOCKS_WORDS; i++)
        flash_word(MENU_WORDS + i, stocks[i]);
    write_entry(LOG, number);
    flash_lock();
}

static int is_blank(const volatile struct entry *e)           /* and not only not whole: a word can be written once */
{
    for (const volatile unsigned *p = e->ours; p <= &e->sum; p++)
        if (*p != ~0u)
            return 0;
    return 1;
}

static void keep(int words)                                   /* if any of the first ones is new */
{
    const volatile struct entry *last = last_in_log();
    struct entry e;
    int i = 0, free = ENTRIES;
    collect(&e);
    while (last && i < words && ((const volatile unsigned *)last)[i] == ((unsigned *)&e)[i])
        i++;
    if (i == words)
        return;
    while (free && is_blank(&LOG[free - 1]))
        free--;
    if (free == ENTRIES) {
        begin_anew();
        return;
    }
    unsigned number = next_number();
    flash_unlock();
    write_entry(&LOG[free], number);
    flash_lock();
}
void keep_ours(void) { keep(CONTENT); }

/* What is changed outside of the menu, such as the notch or the VFO: when it has been the same for 5 s, so not with every click of a knob. Not because
 * of the filters. They have a knob of their own that is turned all the time, and they go along with everything else. */
static struct news { unsigned short sum, since; } *const NEWS = (struct news *)0x200098bc;       /* unused, after usual-head's. Not cleared */
enum { UNIT = 32, SETTLED = 5 * 2000 / UNIT };                /* ticks */

void keep_in_time(void)                                       /* vfo-head, every pass of the main loop */
{
    unsigned sum = 0;
    unsigned short now = (unsigned short)(TICKS / UNIT);
    for (int i = 0; i < WORDS; i++)
        sum = add(sum, *ours(i));
    sum ^= sum >> 16;
    if ((unsigned short)sum != NEWS->sum) {
        NEWS->sum = (unsigned short)sum;
        NEWS->since = now;
    } else if ((unsigned short)(now - NEWS->since) >= SETTLED && !ON_AIR) {
        NEWS->since = now;                                    /* look again in 5 s */
        keep(WORDS);
    }
}

unsigned settings_sum(void)                                   /* of stock's settings and the filters; some of ours are among them */
{
    enum { ASKS = 0x48 / 4 };                                 /* what the head asks the main unit is no setting */
    unsigned sum = 0;
    for (int i = 0; i < 0x60 / 4; i++)
        sum = add(sum, i == ASKS ? 0 : SETTINGS[i]);
    for (int i = 0; i < NCLASS; i++)
        for (unsigned n = 0; n < sizeof(struct filter) / 4; n++)
            sum = add(sum, ((unsigned *)CLASSES[i])[n]);
    return sum;
}

/* ---- power-on ---- */

void load_ours(void **table, int *words)                      /* stock's first 96 bytes have been read, and checked */
{
    const volatile struct entry *e = newest();
    for (int i = 0; i < WORDS; i++)
        *ours(i) = (e ? e : IN_PAGE)->ours[i];                /* up to V1.151 they are there without a number. Never saved is all 1 */
    next_table(table, words);
}

static void filters_from_log(void)                            /* the emergency did not get as far as them */
{
    const volatile struct entry *e = last_in_log();
    if (*LAST_OF_STOCKS != ~0u || !e)
        return;
    for (int i = 0; i < NCLASS; i++) {
        for (int n = 0; n < 4; n++)
            CLASSES[i]->edge[n] = e->filters.edge[i][n] * 50;
        CLASSES[i]->second = e->filters.second >> i & 1;
    }
    load_filters();
}

/* ---- the callsign ---- */

static int is_kept(void)
{
    if (!is_callsign(CALLSIGN))
        return !is_callsign(CALLSIGN_COPY);
    for (int i = 0; i < CALLSIGN_WORDS; i++)
        if (CALLSIGN_COPY[i] != CALLSIGN[i])
            return 0;
    return 1;
}

/* When all has been loaded. If there is a callsign in stock's page, that one counts: an older firmware may have changed it. */
static __attribute__((used)) void bring_back(void)
{
    filters_from_log();
    if (!is_callsign(CALLSIGN) && CALLSIGN[0]) {              /* it is not there, and nobody has deleted it */
        const volatile unsigned *from = is_callsign(CALLSIGN_COPY) ? CALLSIGN_COPY : COPY_OF_V1_149;
        if (!is_callsign(from))
            return;
        for (int i = 0; i < CALLSIGN_WORDS; i++)
            CALLSIGN[i] = from[i];
        save_callsign();                                      /* stock's editor reads it from there */
    }
    if (!is_kept())
        keep_callsign();
}

/* The end of loading everything at power-on: the last two words of the callsign, and back. */
__attribute__((naked)) void callsign_is_read(void) { __asm__("strd r1, r2, [r3, #20]\n bl bring_back\n pop {r4, pc}"); }

void callsign_is_edited(void)                                 /* replaces the call that saves it */
{
    save_callsign();
    if (!is_kept())
        keep_callsign();
}
