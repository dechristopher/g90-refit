/* Noise reduction and automatic notch, head unit V1.81: the settings, and what holding a button does (button-head). noise-main does the work.
 *
 * Holding the button switches the noise reduction on or off; while the popup still shows how much, a press of the same button sets the
 * next one. All of it is saved, so what is on stays on. Neither does anything in the data modes, and the notch only works in SSB. A sign
 * at the top, between the AGC and the voltage, says what is at work now: N, a notch, or both. */
#include "../define.h"
#include "../extra.h"
#include "../menu.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define MODE (SETTINGS[(SETTINGS[0x36] & 1) * 16 + 9])        /* 0 LSB 1 L-D 2 USB 3 U-D 4 CW 5 CWR 6 NFM 7 AM */
#define DIAL_FUNCTION (*(int *)0x200071b0)                    /* 0 = tuning */
#define POPUP_SHOWN (*(unsigned char *)0x200071c6)
#define POPUP_TEXT ((const char *)0x20000270)
#define REDRAW (*(unsigned *)0x200071a4)
#define DRAW_SIGNS 0x20u
#define DRAWN (*(unsigned char *)0x20008877)                  /* bits 4-5 the signs: 0 after power-on. The rest is license-head's */

#define compare ((int (*)(const char *, const char *, int))0x0801bc83)        /* at most so many letters */
#define set_colour ((void (*)(unsigned))0x080153e1)
#define fill ((void (*)(int, int, int, int))0x080161ed)       /* x0, y0, x1, y1 */
struct bitmap { short width, height, bytes, bits; const unsigned char *rows; const void *palette, *method; };
#define draw ((void (*)(const struct bitmap *, int, int))0x08016bad)
#define PALETTE ((const void *)0x08020e00)                    /* that of the sign for the noise blanker: black and the colour set */

enum { LOW, MEDIUM, HIGH, AMOUNTS };
static const char *const names[] = {"Off", "Low", "Medium", "High"}, *const loud[] = {"LOW", "MEDIUM", "HIGH"};

static int data(void) { return MODE == 1 || MODE == 3; }
static int ssb(void) { return MODE == 0 || MODE == 2; }

/* A radio that never saved it has 0: off, and Medium when it is switched on. */
static int amount(void) { return (MORE->amount + MEDIUM) % AMOUNTS; }
static void set_amount(int n) { MORE->amount = (unsigned char)((n + AMOUNTS - MEDIUM) % AMOUNTS & 3); }

static int noise_now(int which) { return (void)which, MORE->reduce ? 1 + amount() : 0; }
static void choose_noise(int which, int n)
{
    (void)which;
    MORE->reduce = n > 0;
    if (n)
        set_amount(n - 1);
}
static const char *noise_name(int which, int n, char *room) { return (void)which, (void)room, names[n]; }
static void hear(int y) { (void)y; }                          /* nothing to see, but a list with a sample makes each choice at once */
const struct setting noise_reduction = {0, AMOUNTS, noise_now, choose_noise, noise_name, hear};

static int notch_now(int which) { return (void)which, MORE->notch; }
static void choose_notch(int which, int n) { (void)which, MORE->notch = n & 1; }
static const char *notch_name(int which, int n, char *room) { return (void)which, (void)room, n ? "On" : "Off"; }
const struct setting automatic_notch = {0, 1, notch_now, choose_notch, notch_name, 0};

unsigned noise_bits(void)                                     /* for the main unit, which knows itself in which modes; timer interrupt */
{
    return (unsigned)noise_now(0) << REDUCE_AT | (MORE->notch ? AUTO_NOTCH : 0);
}

/* ---- held buttons ---- */

static int show(void) { return brief_popup("NR", data() ? "DATA:OFF" : MORE->reduce ? loud[amount()] : "OFF"); }

int noise_on_off(void)
{
    if (!data())
        MORE->reduce ^= 1;
    return show();
}

int noise_amount(void)                                        /* the next one, if it is what the popup shows: 1 = it was */
{
    if (!MORE->reduce || data() || !POPUP_SHOWN || DIAL_FUNCTION || compare(loud[amount()], POPUP_TEXT, 8))
        return 0;
    set_amount((amount() + 1) % AMOUNTS);
    show();
    return 1;
}

int auto_notch(void)
{
    if (ssb())
        MORE->notch ^= 1;
    return brief_popup("A-NOTCH", !ssb() ? "SSB ONLY" : MORE->notch ? "ON" : "OFF");
}

/* ---- signs ---- */

enum { NR_SIGN = 0x10, NOTCH_SIGN = 0x20, SIGNS = NR_SIGN | NOTCH_SIGN };
enum { LEFT = 114, TOP = 2 };                                 /* one sign for both, 2 columns from the AGC and from the voltage */

static int at_work(void) { return (MORE->reduce && !data() ? NR_SIGN : 0) | (MORE->notch && ssb() ? NOTCH_SIGN : 0); }

void check_signs(void)                                        /* with every pass of the painter: zoom-head */
{
    if (at_work() != (DRAWN & SIGNS)) {
        DRAWN = (unsigned char)((DRAWN & ~SIGNS) | at_work());
        REDRAW |= DRAW_SIGNS;
    }
}

int signs(void)                                               /* the other signs have just been drawn. Replaces "r3 = DIAL_FUNCTION" */
{
    static const unsigned char n[] = {0x7c, 0xba, 0x9a, 0xaa, 0xb2, 0xba, 0xba, 0x7c}, v[] = {0x7c, 0xfe, 0x38, 0xba, 0xba, 0xd6, 0xee, 0x7c},
        both[] = {0x7f, 0xfc, 0xbb, 0xfe, 0x9a, 0x72, 0xab, 0x76, 0xb3, 0x76, 0xbb, 0xae, 0xbb, 0xde, 0x7f, 0xfc};
    static const struct bitmap signs[] = {{7, 8, 1, 1, n, PALETTE, 0}, {7, 8, 1, 1, v, PALETTE, 0}, {15, 8, 2, 1, both, PALETTE, 0}};
    int now = (DRAWN & SIGNS) / NR_SIGN;
    set_colour(0);
    fill(LEFT, TOP, LEFT + 14, TOP + 7);
    set_colour(0xffffff);
    if (now)
        draw(&signs[now - 1], LEFT + (15 - signs[now - 1].width) / 2, TOP);
    return DIAL_FUNCTION;
}
