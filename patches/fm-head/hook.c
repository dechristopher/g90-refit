/* FM for repeaters on 10 m, head unit V1.81: the tone, the shift and the deviation, and when they are to be used.
 *
 * All of it is only for FM from 29 MHz up. There are no FM repeaters below that, and in the USA no wide FM: 47 CFR 97.307 (f) (1).
 *
 * The shift is for a dial between 29.61 and 29.7 MHz, where the repeaters send: they listen from 29.51 to 29.6. So 29.6 MHz stays what it is, the
 * frequency for calls without a repeater, and it never transmits outside the FM part of the band. With split the other VFO says where it transmits. */
#include "../direct.h"
#include "../fm.h"
#include "../menu.h"
#include "../saved.h"

#define SETTINGS 0x200057ec
#define SPLIT (*(const volatile unsigned *)(SETTINGS + 0x24) >> 1 & 1)
#define VFO_IN_USE (*(const volatile unsigned char *)(SETTINGS + 0x36) & 1)
struct vfo { int hz; unsigned char gap, mode; };
#define VFO(n) ((const volatile struct vfo *)(SETTINGS + 4 + 16 * (n)))
int format(char *, const char *, ...) AT(0x0801baed);
enum { FM = 6, FM_FROM = 29000000, OUTPUTS_FROM = 29610000, OUTPUTS_TO = 29700000 };

/* ---- the settings ---- */

/* They are saved as the bits of FM_BYTE. Never saved is all 1, or 0 where favorites have been before: up to V2.1 that was their place. */
static unsigned saved(void)
{
    unsigned bits = SAVED->fm;
    return bits < 0x100 && (bits & TONE_BITS) <= TONES ? bits : 0;
}
static int fm_now(int shift, int last) { return (int)(saved() >> shift) & last; }
static void choose_fm(unsigned mask, unsigned bits) { SAVED->fm = (unsigned short)((saved() & ~mask) | bits); }

static int tone_now(int which) { return (void)which, fm_now(0, TONE_BITS); }
static void choose_tone(int which, int n) { (void)which, choose_fm(TONE_BITS, (unsigned)n); }
static const char *tone_name(int which, int n, char *room)
{
    (void)which;
    if (!n)
        return "Off";
    format(room, "%d.%d Hz", tones[n - 1] / 10, tones[n - 1] % 10);
    return room;
}
const struct setting fm_tone = {0, TONES, tone_now, choose_tone, tone_name, 0};

/* which: the bit */
static int switch_now(int which) { return !!(saved() & (unsigned)which); }
static void choose_switch(int which, int n) { choose_fm((unsigned)which, n ? (unsigned)which : 0); }
static const char *switch_name(int which, int n, char *room)
{
    return (void)room, which == WIDE_FM ? n ? "Wide" : "Narrow" : n ? "-100 kHz" : "Off";
}
const struct setting fm_shift = {SHIFTED, 1, switch_now, choose_switch, switch_name, 0};
const struct setting fm_deviation = {WIDE_FM, 1, switch_now, choose_switch, switch_name, 0};

/* ---- what is done now ---- */

static int main_unit_knows_fm(void)                           /* its version is in every frame; 0 = none has come yet */
{
    unsigned v = *(const volatile unsigned *)0x2000567c >> 16;
    return v >= 0x202 && v < 0x1000;
}

unsigned fm_code(void)                                        /* keyer-head sends it, in the timer interrupt, and others show it */
{
    const volatile struct vfo *v = VFO(VFO_IN_USE ^ SPLIT);   /* the one that transmits */
    unsigned bits = saved();
    if (v->mode != FM || v->hz < FM_FROM || !main_unit_knows_fm())
        return 0;
    return SPLIT || v->hz < OUTPUTS_FROM || v->hz > OUTPUTS_TO ? bits & ~(unsigned)SHIFTED : bits;
}
int shift_now(void) { return fm_code() & SHIFTED ? SHIFT : 0; }

const char *fm_sign(char *room)
{
    unsigned code = fm_code(), n = code & TONE_BITS, tone = n ? tones[n - 1] : 0;
    format(room, tone ? "%sT%d.%d" : "%s", !(code & SHIFTED) ? "" : tone ? "-100k " : "-100k", tone / 10, tone % 10);
    return room;
}
