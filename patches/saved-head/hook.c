/* Every setting, stock's and ours, head unit V1.81: how it gets into the flash, so that it is still there when the DC cable is pulled.
 *
 * Stock saves when the radio is turned off with POWER: it erases the page 0x0803e000 and writes 908 bytes there. If the supply fails, it does the
 * same in a hurry, with what is left of the power. That needs 50 ms or more. If they are not there, the page is erased and not written, or only its
 * first part: up to V1.153 settings were lost that way (seen on the radio, with Recenter, Key Type and Iambic Mode).
 *
 * Now nothing is erased in a hurry. All settings are numbered words, and they are in two places:
 *
 * - The page 0x0803e800, "the log", has all of them, and behind that a list of changes: 8 bytes for each word that is different now. A change gets
 *   there within a second or so, while there is still all the power. If the supply fails, only what is new in that last second is added. That takes
 *   less than a ms.
 * - Stock's page has them each time that the radio is turned off, and when the list is full. Then the log begins anew.
 *
 * So one of the two is always whole while the other one is erased. Each has a number, and the higher one counts. Everything has a sum, and what
 * is not whole does not count.
 *
 * The first words of both pages are where stock has them, for the way back to its firmware. An older one of ours finds its settings, too.
 *
 * And the callsign, which comes back here after the head has been flashed (callsign.h). */
#include "../callsign.h"
#include "../direct.h"
#include "../filter.h"
#include "../notch.h"
#include "../saved.h"

#define TICKS (*(volatile unsigned *)0x200055d4)              /* 2000 a second */
#define ON_AIR (*(volatile unsigned char *)0x200071c7)
#define PEAK_ON (*(volatile unsigned char *)0x20008874)
#define FLASH_STATE (*(volatile unsigned *)0x4002200c)
#define FLASH_CONTROL (*(volatile unsigned *)0x40022010)
enum { ERRORS = 0x14, LOCKED = 0x80 };                        /* after an error it refuses everything, until that bit is written */
#define SUPPLY (*(volatile unsigned *)0x40007004)
enum { IS_LOW = 4, HALF_A_SECOND = 4000000 };
void flash_unlock(void) AT(0x08005405);                       /* never twice: the flash could refuse everything then */
int flash_erase(const volatile void *) AT(0x0800542d);
int flash_word(const volatile void *, unsigned) AT(0x080054f9);
void flash_lock(void) AT(0x0800541d);
void save_page(void) AT(0x0800ff45);                          /* stock's: all of its page, and then save_ours() */
void next_table(void **, int *) AT(0x0800df85);               /* what stock reads next, and how many words */
void load_filters(void);                                      /* filter-head, at power-on: checks them, and makes them fit the mode */
void save_callsign(void) AT(0x0800fed5);                      /* erases its page and writes it */

/* ---- the words ---- */

enum {                                                        /* the first one of each kind. Never change these numbers, they are in the flash */
    MENUS = 0,                                                /* what stock's menus save */
    SETTINGS = 39, DIAL_A = SETTINGS + 1, DIAL_B = SETTINGS + 5, FLAGS = SETTINGS + 9, ASKS = SETTINGS + 18,
    BANDS = 63,                                               /* where the dial was on each band */
    OURS = 231, OURS_TOO = OURS + sizeof(struct saved) / 4,   /* saved.h */
    FILTERS = OURS_TOO + sizeof(struct newer) / 4, SECOND = FILTERS + NCLASS,             /* four edges in units of 50 Hz; a bit for each */
    NOTCHES = SECOND + 1,                                     /* where they are */
    OTHER_NOTCHES = NOTCHES + 6, SWITCHES = OTHER_NOTCHES + 6,                            /* those of the other VFO; which ones are on */
    OURS_AS_WELL = SWITCHES + 1,                              /* saved.h, too */
    UNUSED = OURS_AS_WELL + sizeof(struct latest) / 4,        /* up to here, for settings still to come. All 1 */
    WORDS = 292, NUMBER = WORDS,
};
_Static_assert(sizeof(struct saved) % 4 == 0 && sizeof(struct newer) % 4 == 0 && FILTERS == 265 && OURS_AS_WELL == 284, "they are in the flash");
_Static_assert(sizeof(struct latest) == 4, "filter-head has the memory after it");

/* Bits of FLAGS that are no settings: TUNE is busy, and the radio is to be turned off. */
enum { PASSING = 0x2000 | 0x8000 };
struct switches { unsigned notches : 4, peak : 1, other_notches : 4, other_peak : 1, : 22; };
#define OTHERS_LOST ((volatile unsigned *)0x2000892c)         /* vfo-head: struct lost. The last word has the switches in bits 20 to 24 */

static volatile unsigned *place(int i)                        /* 0 = it is made of something else */
{
    static const struct { short from, end; unsigned at; } places[] = {
        {MENUS, SETTINGS, 0x20007fd8}, {SETTINGS, BANDS, 0x200057ec}, {BANDS, OURS, 0x200071dc}, {OURS, OURS_TOO, (unsigned)SAVED},
        {OURS_TOO, FILTERS, (unsigned)NEWER}, {NOTCHES, OTHER_NOTCHES, (unsigned)NOTCH}, {OTHER_NOTCHES, SWITCHES, (unsigned)OTHERS_LOST},
        {OURS_AS_WELL, UNUSED, (unsigned)LATEST}};
    for (unsigned n = 0; n < sizeof places / sizeof *places; n++)
        if (i >= places[n].from && i < places[n].end)
            return (volatile unsigned *)places[n].at + (i - places[n].from);
    return 0;
}

static unsigned get(int i)
{
    const volatile unsigned *p = place(i);
    unsigned word = ~0u;
    if (p)
        return i == ASKS ? 0 : i == FLAGS ? *p & ~(unsigned)PASSING : *p;     /* what the head asks the main unit is no setting */
    if (i >= FILTERS && i < SECOND)
        for (int n = 4; n--;)
            word = word << 8 | (unsigned char)(CLASSES[i - FILTERS]->edge[n] / 50);
    if (i == SECOND)
        for (int n = 0; n < NCLASS; n++)
            word &= ~((unsigned)!CLASSES[n]->second << n);
    if (i == SWITCHES)
        word = (NOTCH->on & 15u) | (PEAK_ON & 1u) << 4 | (OTHERS_LOST[6] >> 20 & 31) << 5;
    return word;
}
static void put(int i, unsigned word)
{
    volatile unsigned *p = place(i);
    if (p)
        *p = word;
    if (i >= FILTERS && i < SECOND)
        for (int n = 0; n < 4; n++)
            CLASSES[i - FILTERS]->edge[n] = (signed char)(word >> 8 * n) * 50;
    if (i == SECOND)
        for (int n = 0; n < NCLASS; n++)
            CLASSES[n]->second = word >> n & 1;
    if (i == SWITCHES && word != ~0u) {
        NOTCH->on = word & 15;
        PEAK_ON = word >> 4 & 1;
        OTHERS_LOST[6] = (word >> 5 & 31) << 20;
    }
}

/* ---- how they are in the flash ---- */

enum { MOST_RENEWED = 30 };
struct change { unsigned key, word; };                        /* key: which word, and in the upper half a sum of both */
struct log { unsigned word[WORDS], number, sum; struct change change[]; };
#define LOG ((const volatile struct log *)0x0803e800)
enum { CHANGES = (0x800 - sizeof(struct log)) / sizeof(struct change), SPARE = 8 };       /* SPARE: for when the supply fails */

struct entry { unsigned ours[NOTCHES - OURS], unused[6], number, sum; };      /* as V1.152 and V1.153 have it, so that they know it */
#define IN_PAGE ((const volatile struct entry *)0x0803e400)
#define OLD_LOG ((const volatile struct entry *)0x0803e8a0)
enum { OLD_ENTRIES = (0x0803f000 - 0x0803e8a0) / sizeof(struct entry), CONTENT = __builtin_offsetof(struct entry, number) / 4 };
#define LAST_OF_STOCKS ((const volatile unsigned *)0x0803e388)                /* the last word of stock's in the page: of the last filter */
#define COPY_OF_V1_149 ((const volatile unsigned *)0x0803e488)                /* the callsign, and of V1.150. Now filters: never like one */

enum { REST = SETTINGS + WORDS - NOTCHES };                   /* behind the entry, what V1.153 did not have there: stock's menus, notches ... */
#define REST_IN_PAGE ((const volatile unsigned *)0x0803e4c0)
static int word_in_rest(int n) { return n < SETTINGS ? n : n - SETTINGS + NOTCHES; }
_Static_assert(sizeof(struct entry) == 4 * 48 && 0x0803e400 + sizeof(struct entry) == 0x0803e4c0 && 0x0803e4c0 + 4 * (REST + 1) <= 0x0803e800 && CHANGES == 109, "layout");

static unsigned add(unsigned sum, unsigned word) { return (sum << 5 | sum >> 27) ^ word; }
enum { NO_WORDS = 0x53415645 };                               /* where a sum begins */
static unsigned sum_of(const volatile unsigned *p, int words)
{
    unsigned sum = NO_WORDS;
    while (words--)
        sum = add(sum, *p++);
    return sum;
}

static int is_whole(const volatile struct entry *e) { return e->sum == sum_of(e->ours, CONTENT + 1); }
static int log_is_whole(void) { return LOG->sum == sum_of(LOG->word, WORDS + 1); }

static unsigned key_of(int i, unsigned word)
{
    unsigned sum = add(add(NO_WORDS, (unsigned)i), word);
    return (unsigned)i | (sum ^ sum >> 16) << 16;
}
static int changed_word(const volatile struct change *c)      /* below 0 = it is not whole, or none */
{
    int i = c->key & 0xffff;
    return i <= NUMBER && c->key == key_of(i, c->word) ? i : -1;
}
static int changes(void)                                      /* also those that are not whole: a place can be written once */
{
    int n = CHANGES;
    while (n && (LOG->change[n - 1].key & LOG->change[n - 1].word) == ~0u)
        n--;
    return n;
}

static unsigned log_number(void)
{
    unsigned number = LOG->number;
    for (int n = 0; n < CHANGES; n++)
        if (changed_word(&LOG->change[n]) == NUMBER)
            number = LOG->change[n].word;
    return number;
}
static const volatile struct entry *old_entry(void)           /* the last one of V1.152 or V1.153, 0 = none */
{
    for (int i = OLD_ENTRIES; i--;)
        if (is_whole(&OLD_LOG[i]))
            return &OLD_LOG[i];
    return 0;
}
static unsigned next_number(void)
{
    const volatile struct entry *old = old_entry();
    unsigned page = is_whole(IN_PAGE) ? IN_PAGE->number : 0, log = log_is_whole() ? log_number() : old ? old->number : 0;
    return (page > log ? page : log) + 1;
}

/* ---- writing ---- */

static void open_flash(void)
{
    flash_unlock();
    FLASH_STATE = ERRORS;
}

static unsigned write(const volatile unsigned *to, unsigned word, unsigned sum)               /* returns the sum with it */
{
    if (word != ~0u)                                          /* that is there already */
        flash_word(to, word);
    return add(sum, word);
}

#define RENEWED (*(volatile unsigned char *)0x200098be)       /* how often since power-on. Unused memory, after LOOKED */
static void write_log(void)                                   /* all of it. The page has to be whole */
{
    unsigned sum = NO_WORDS, number = next_number();
    open_flash();
    flash_erase(LOG);
    for (int i = 0; i <= NUMBER; i++)
        sum = write(&LOG->word[i], i == NUMBER ? number : get(i), sum);
    flash_word(&LOG->sum, sum);
    flash_lock();
    RENEWED = (unsigned char)(RENEWED + (RENEWED < MOST_RENEWED));
}

static int write_change(int n, int i, unsigned word)          /* returns the next place */
{
    while (n < CHANGES) {
        const volatile struct change *c = &LOG->change[n++];
        write(&c->word, word, 0);
        write(&c->key, key_of(i, word), 0);
        if (changed_word(c) == i && c->word == word)          /* else that place is worn out */
            break;
    }
    return n;
}

enum why { FOR_A_SETTING, FOR_ANYTHING };                     /* or not only because the dial is somewhere else */
static int is_dial(int i) { return i == DIAL_A || i == DIAL_B || (i >= BANDS && i < OURS && !((i - BANDS) % 4)); }         /* a band has four words */

static int add_changes(enum why why, int spare)               /* The log is whole. 0 = there is no room */
{
    unsigned known[WORDS / 32 + 1], news[WORDS / 32 + 1];
    int count = 0, matters = 0, from = changes();
    for (unsigned n = 0; n < sizeof known / sizeof *known; n++)
        known[n] = news[n] = 0;
    for (int n = from + WORDS; n--;) {                        /* the last changes first, and then the words before all changes */
        int i = n < WORDS ? n : changed_word(&LOG->change[n - WORDS]);
        if (i < 0 || i == NUMBER || known[i / 32] >> i % 32 & 1)
            continue;
        known[i / 32] |= 1u << i % 32;
        if ((n < WORDS ? LOG->word[n] : LOG->change[n - WORDS].word) != get(i)) {
            news[i / 32] |= 1u << i % 32;
            matters |= why == FOR_ANYTHING || !is_dial(i);
            count++;
        }
    }
    if (!matters)
        return 1;
    if (from + count + 1 > CHANGES - spare)
        return 0;
    open_flash();
    for (int i = 0; i < WORDS; i++)
        if (news[i / 32] >> i % 32 & 1)
            from = write_change(from, i, get(i));
    if (is_whole(IN_PAGE) && log_number() <= IN_PAGE->number) /* only now it has everything */
        write_change(from, NUMBER, IN_PAGE->number + 1);
    flash_lock();
    return 1;
}

static void keep(enum why why)
{
    int whole = log_is_whole(), added = whole && add_changes(why, SPARE);
    if (added && is_whole(IN_PAGE))
        return;
    if (whole || !is_whole(IN_PAGE)) {                        /* the list is full; or another firmware has written that page */
        FLASH_STATE = ERRORS;
        save_page();
    }
    if (!added && is_whole(IN_PAGE))
        write_log();
}
void keep_ours(void) { keep(FOR_ANYTHING); }                  /* and instead of stock's function that saves the words of its menus */

void save_ours(void)                                          /* the end of saving stock's page, and the flash is still open */
{
    unsigned sum = NO_WORDS, number = next_number();
    for (int n = 0; n < REST; n++)
        sum = write(&REST_IN_PAGE[n], get(word_in_rest(n)), sum);
    flash_word(&REST_IN_PAGE[REST], sum);
    sum = NO_WORDS;
    for (int i = 0; i <= CONTENT; i++)                        /* the last one. If it is whole, everything is */
        sum = write(&IN_PAGE->ours[i], i == CONTENT ? number : OURS + i < NOTCHES ? get(OURS + i) : ~0u, sum);
    flash_word(&IN_PAGE->sum, sum);
    flash_lock();
    if (CALLSIGN[0] == ~0u && is_callsign(CALLSIGN_COPY))     /* only a factory reset can have erased the one and not the other */
        keep_callsign();
}

void save_at_the_end(void)                                    /* turned off with POWER, instead of saving stock's page only */
{
    int whole = log_is_whole(), i = 0;
    if (whole)
        add_changes(FOR_ANYTHING, 0);                         /* the DC cable may be pulled right now */
    FLASH_STATE = ERRORS;
    save_page();
    while (i < SETTINGS && LOG->word[i] == get(i))            /* stock would find the old ones there */
        i++;
    if (is_whole(IN_PAGE) && (!whole || i < SETTINGS || changes() > CHANGES / 2))
        write_log();
}

/* The supply fails, interrupt: instead of erasing stock's page and writing it again. The lights are off, and stock restarts the head after this. That
 * is of no use before the supply is back, or gone. */
void last_words(void)
{
    if (FLASH_CONTROL & LOCKED && log_is_whole())             /* else the flash is being written right now */
        add_changes(FOR_ANYTHING, 0);
    for (volatile int n = 0; n < HALF_A_SECOND && SUPPLY & IS_LOW; n++)
        ;
}

/* When something has been the same for a while: so not with every click of a knob. The dial never rests for long, and a program can turn it day and
 * night. The flash wears out, and so the frequency waits for longer, or goes along with everything else. And everything waits for a bit longer
 * each time that the list has been full since power-on: if anything ever changes by itself, that ends it. */
static struct news { unsigned short sum, since; } *const NEWS = (struct news *)0x20009898;       /* unused, after knob-head's. Not cleared */
#define LOOKED (*(volatile unsigned short *)0x200098bc)       /* the same, after usual-head's */
enum { UNIT = 32, LOOK = 2000 / UNIT / 8, SETTLED = 2000 / UNIT, DIAL_SETTLED = 30 * 2000 / UNIT };                    /* ticks */
_Static_assert(DIAL_SETTLED * (1 + MOST_RENEWED) < 0x10000, "NEWS cannot count further");

void keep_in_time(void)                                       /* vfo-head, every pass of the main loop */
{
    unsigned sum[2] = {0, 0}, due = 0;
    unsigned short now = (unsigned short)(TICKS / UNIT);
    if ((unsigned short)(now - LOOKED) < LOOK)
        return;
    LOOKED = now;
    for (int i = 0; i < WORDS; i++)
        sum[is_dial(i)] = add(sum[is_dial(i)], get(i));
    for (int n = 0; n < 2; n++) {
        unsigned short s = (unsigned short)(sum[n] ^ sum[n] >> 16);
        if (s != NEWS[n].sum) {
            NEWS[n].sum = s;
            NEWS[n].since = now;
        } else if ((unsigned short)(now - NEWS[n].since) >= (n ? DIAL_SETTLED : SETTLED) * (1 + RENEWED) && !ON_AIR) {
            NEWS[n].since = now;                              /* look again after the same time */
            due |= 1u << n;
        }
    }
    if (due)                                                  /* the processor stands still while the flash is written: not on the air */
        keep(due > 1 ? FOR_ANYTHING : FOR_A_SETTING);
}

/* ---- power-on ---- */

static int log_counts(void)                                   /* and not the page: that is older, or the power has failed there */
{
    int i = 0;
    if (!log_is_whole())
        return 0;
    if (is_whole(IN_PAGE))
        return log_number() > IN_PAGE->number;
    while (i < CONTENT + 2 + REST + 1 && IN_PAGE->ours[i] == ~0u)
        i++;
    return i < CONTENT + 2 + REST + 1 || *LAST_OF_STOCKS == ~0u;              /* else stock's firmware has written it, without ours */
}
static int log_has_ours(void) { return log_counts() || (log_is_whole() && !is_whole(IN_PAGE)); }

static void take(int from, int end)                           /* out of the log */
{
    for (int i = from; i < end; i++)
        put(i, LOG->word[i]);
    for (int n = 0; n < CHANGES; n++) {
        int i = changed_word(&LOG->change[n]);
        if (i >= from && i < end)
            put(i, LOG->change[n].word);
    }
}

void load_ours(void **table, int *words)                      /* stock's first 96 bytes have been read, and checked */
{
    if (log_counts())
        take(SETTINGS, BANDS);
    if (log_has_ours())
        take(OURS, FILTERS);
    else {
        const volatile struct entry *e = old_entry();
        if (!e || (is_whole(IN_PAGE) && IN_PAGE->number >= e->number))
            e = IN_PAGE;                                      /* up to V1.151 they are there without a number. Never saved is all 1 */
        for (int i = OURS; i < FILTERS; i++)
            put(i, e->ours[i - OURS]);
    }
    next_table(table, words);
}

static void load_the_rest(void)                               /* stock has read everything out of its page */
{
    RENEWED = 0;
    put(OURS_AS_WELL, ~0u);
    if (log_counts()) {
        take(BANDS, OURS);
        take(FILTERS, NOTCHES);
        load_filters();
    }
    if (log_has_ours()) {
        take(MENUS, SETTINGS);
        take(NOTCHES, UNUSED);
    } else if (is_whole(IN_PAGE) && REST_IN_PAGE[REST] == sum_of(REST_IN_PAGE, REST))
        for (int n = 0; n < REST; n++)
            put(word_in_rest(n), REST_IN_PAGE[n]);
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
    load_the_rest();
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
