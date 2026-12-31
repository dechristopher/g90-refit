/* "Separate VFOs" in the system menu, head unit V1.81: what VFO A and B have separately.
 *
 * In stock that is the frequency, the mode, preamp and attenuator, and the AGC. That is Off, and what a radio has that never saved it. With
 * Basic each VFO also has its own volume, RIT, XIT, span, AVE and filters, with Full its own notch, peak filter, Digital NR, Auto Notch,
 * noise blanker, tuning step and VFO Scroll as well.
 *
 * Every setting stays where it always was, so nothing that shows, changes or sends one has to know about this. There it belongs to the VFO that
 * is in use, and what the other one has is kept in saved.h. When the VFO changes, the two are exchanged. Only XIT belongs to the VFO that
 * transmits, which with split is the other one. */
#include "../direct.h"
#include "../filter.h"
#include "../menu.h"
#include "../notch.h"
#include "../saved.h"
#include "../scroll.h"
#include "../volume.h"

#define SETTINGS ((volatile unsigned char *)0x200057ec)
#define VFO_B (SETTINGS[0x36] & 1)
#define SPLIT (SETTINGS[0x24] >> 1 & 1)
#define BLANKER 0x10                                          /* on, in the same byte */
#define BLANKING (SETTINGS[0x2e])                             /* its level and width */
#define AVERAGE (SETTINGS[0x32])                              /* the upper half; volume-head has the lower one */
#define STEP (SETTINGS[0x34])                                 /* which digit the dial tunes, 0 to 4 */
#define ZOOM (SETTINGS[ZOOM_WORD])
#define LAST_ZOOM (OUR_BYTES[3])                              /* Span Wide goes back to it, see button-head. Bit 7 is an old one of notch-head */
#define PEAK_WIDTH (((struct filter_byte *)OUR_BYTES)->peak)
#define PEAK_ON (*(volatile unsigned char *)0x20008874)
enum { RIT, XIT };
#define OFFSETS ((volatile short *)(SETTINGS + RIT_WORD))     /* XIT doubled */
#define LAST_OFFSETS ((volatile short *)0x20008860)           /* the same two: a held button sets them to 0 and back */

#define REDRAW (*(volatile unsigned *)0x200071a4)
#define DRAW_VFO 0x2067u                                      /* all that stock draws again after the A/B key, the filter icon too; and the volume */
#define BAND_CHECKED (*(volatile unsigned *)0x200071cc)       /* the dial frequency that was last looked up in the band table */
#define DIAL_FUNCTION (*(volatile int *)0x200071b0)
#define DIAL_MS (*(volatile int *)0x200071bc)                 /* until it goes back to tuning */
enum { NOTCH_DIAL = 14 };

void copy_vfo(const void *, void *) AT(0x08008bf1);
int clicks_of(int) AT(0x08012ea5);
void save_settings(void) AT(0x0800ff45);
void mode_chosen(int);                                        /* filter-head: makes the filters fit the filter mode and the CW tone */
int volume_step(void);                                        /* volume-head */
int change_volume(int);
void volume_is_known(void);                                   /* cwview-head: no card for it */

#define OTHER ((struct other *)&SAVED->other)
struct lost {                                                 /* what else the other VFO has. saved-head saves it, but not the last RIT and XIT */
    int frequency[4];
    short pitch[4];
    signed last_rit : 10, last_xit : 10;
    unsigned notches : 4, peak : 1;
};
#define LOST ((struct lost *)0x2000892c)                      /* 0 after power-on; keyer-head makes room here */
_Static_assert(0x2000892c + sizeof(struct lost) == (int)NEWER, "saved.h has the memory after it");
_Static_assert(sizeof(struct other) == 40 && sizeof(struct saved) == 0x80, "notch-head has the memory after it");

enum { OFF, BASIC, FULL };
static int known(unsigned how) { return how > FULL ? OFF : (int)how; }     /* 3: never saved */

/* ---- the settings in use, and those that are kept ---- */

static void keep_basic(struct other *o)
{
    unsigned second = 0;
    for (int i = 0; i < NCLASS; i++) {
        for (int n = 0; n < 4; n++)
            o->edge[i][n] = (signed char)(CLASSES[i]->edge[n] / 50);
        second |= (unsigned)(CLASSES[i]->second != 0) << i;
    }
    o->second = second & 31;
    o->zoom = zoom_of(ZOOM) & 15;
    o->last_zoom = (LAST_ZOOM == 255 ? 0 : zoom_of(LAST_ZOOM & 127)) & 15;
    o->average = AVERAGE >> 4;
    NEWER->volume = (unsigned char)(1 + volume_step());
}
static void use_basic(const struct other *o, int volume)
{
    if (volume && volume <= 1 + VOLUME_STEPS) {               /* else Basic was chosen with a firmware that did not have this */
        change_volume(volume - 1 - volume_step());
        volume_is_known();
    }
    for (int i = 0; i < NCLASS; i++) {
        for (int n = 0; n < 4; n++)
            CLASSES[i]->edge[n] = o->edge[i][n] * 50;
        CLASSES[i]->second = o->second >> i & 1;
    }
    ZOOM = (unsigned char)zoom_code(o->zoom);
    LAST_ZOOM = (unsigned char)((LAST_ZOOM == 255 ? 0 : LAST_ZOOM & 128) | zoom_code(o->last_zoom));
    AVERAGE = (unsigned char)((AVERAGE & 15) | o->average << 4);
    mode_chosen(0);                                           /* that may have changed since, and so may the CW tone */
}

static void keep_rest(struct other *o, struct lost *l)
{
    for (int i = 0; i < 4; i++) {
        o->notch[i] = SAVED->notch[i];
        l->frequency[i] = NOTCH->frequency[i];
        l->pitch[i] = NOTCH->pitch[i];
    }
    l->notches = NOTCH->on & 15;
    l->peak = PEAK_ON & 1;
    o->peak = PEAK_WIDTH;
    o->reduce = MORE->reduce;
    o->amount = MORE->amount;
    o->auto_notch = MORE->notch;
    o->blanker = (SETTINGS[0x24] & BLANKER) != 0;
    o->blanking = BLANKING;
    o->step = STEP & 7;
    o->scroll = (MORE->scroll + 1) & 7;
}
static void use_rest(const struct other *o, const struct lost *l)
{
    for (int i = 0; i < 4; i++) {
        SAVED->notch[i] = o->notch[i];
        NOTCH->frequency[i] = l->frequency[i];
        NOTCH->pitch[i] = l->pitch[i];
    }
    NOTCH->on = l->notches;
    PEAK_ON = l->peak;
    PEAK_WIDTH = o->peak;
    MORE->reduce = o->reduce;
    MORE->amount = o->amount;
    MORE->notch = o->auto_notch;
    SETTINGS[0x24] = (unsigned char)((SETTINGS[0x24] & ~BLANKER) | (o->blanker ? BLANKER : 0));
    BLANKING = o->blanking;
    STEP = o->step;
    if (o->scroll && o->scroll <= SCROLLS)                    /* else Full was chosen with a firmware that did not have this */
        MORE->scroll = (unsigned char)(o->scroll - 1) & 3;
    if (DIAL_FUNCTION == NOTCH_DIAL)                          /* its settings are open, and they were the other VFO's */
        DIAL_MS = 0;
}

static int last_xit(void) { return xit_of((unsigned)LAST_OFFSETS[XIT] << 16); }
static void keep_offsets(void)
{
    OTHER->offset[RIT] = OFFSETS[RIT];
    OTHER->offset[XIT] = OFFSETS[XIT];
    LOST->last_rit = LAST_OFFSETS[RIT];
    LOST->last_xit = last_xit();
}
static void exchange_rit(void)
{
    short rit = OFFSETS[RIT], last = LAST_OFFSETS[RIT];
    OFFSETS[RIT] = OTHER->offset[RIT];
    LAST_OFFSETS[RIT] = LOST->last_rit;
    OTHER->offset[RIT] = rit;
    LOST->last_rit = last;
}
static void exchange_xit(void)
{
    short xit = OFFSETS[XIT];
    int last = last_xit();
    OFFSETS[XIT] = OTHER->offset[XIT];
    LAST_OFFSETS[XIT] = (short)(2 * LOST->last_xit);
    OTHER->offset[XIT] = xit;
    LOST->last_xit = last;
    BAND_CHECKED = 0;                                         /* look again, it may transmit outside the band now */
}

/* ---- when ---- */

/* Whose the settings in use have to be may have changed: by the A/B key, by the CAT, by split, which can be switched in many places, or by
 * the menu. The frame for the main unit is built by an interrupt, and must not get one half of each. */
void follow_vfo(void)
{
    struct other *o = OTHER;
    unsigned listens = VFO_B, sends = listens ^ SPLIT;
    int how = known(o->separate), wanted = known(o->chosen);
    if (listens == o->listens && sends == o->sends && how == wanted)
        return;
    __asm__ volatile("cpsid i");
    if (how && listens != o->listens) {
        struct other others = *o;
        struct lost lost = *LOST;
        int volume = NEWER->volume;
        keep_basic(o);
        keep_rest(o, LOST);
        exchange_rit();
        use_basic(&others, volume);
        if (how == FULL)
            use_rest(&others, &lost);
        REDRAW |= DRAW_VFO;
    }
    if (how && sends != o->sends)
        exchange_xit();
    o->listens = listens & 1;
    o->sends = sends & 1;
    if (how == OFF && wanted)                                 /* what is separate from now on starts out the same */
        keep_basic(o), keep_offsets();
    if (how < FULL && wanted == FULL)
        keep_rest(o, LOST);
    o->separate = (unsigned)wanted & 3;
    __asm__ volatile("cpsie i");
}

/* The VFO and its settings change in the same frame. Stock has REDRAW in r3 already, and writes it back: then with the volume in it. */
__attribute__((naked)) void vfo_key(void)
{
    __asm__("push {r0, r2, r3, lr}\n cpsid i\n strb.w r1, [r4, #0x36]\n bl follow_vfo\n cpsie i\n pop {r0, r2, r3, lr}\n orr r3, r3, #0x40\n bx lr");
}

void keep_filter_knob(void);                                  /* filter-head */
void dial_comes_back(void);                                   /* dial-head */
int before_knobs(int which) { return follow_vfo(), keep_in_time(), keep_filter_knob(), dial_comes_back(), clicks_of(which); }

static void keep_all(void) { keep_basic(OTHER), keep_offsets(), keep_rest(OTHER, LOST); }

void make_equal(const void *active, void *other)
{
    copy_vfo(active, other);
    follow_vfo();
    if (known(OTHER->separate) && SPLIT)                      /* the XIT in use is the other VFO's, and gets to be as the active one's */
        exchange_xit();
    keep_all();
}

void after_reset(void) { keep_all(), save_settings(); }       /* stock's settings have their defaults, and so has the other VFO */

/* ---- system menu ---- */

static int separate_now(int which) { return (void)which, known(OTHER->chosen); }
static void choose_separate(int which, int n) { (void)which, OTHER->chosen = (unsigned)n & 3; }     /* follow_vfo() when the menu leaves the line: */
static const char *separate_name(int which, int n, char *room)                  /* on the way past Off nothing must be lost */
{
    static const char names[][6] = {"Off", "Basic", "Full"};
    return (void)which, (void)room, names[n];
}
const struct setting vfo_a_b = {0, FULL, separate_now, choose_separate, separate_name, 0};
