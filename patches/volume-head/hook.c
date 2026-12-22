/* Volume, head unit V1.81: the steps of volume.h, a solid bar, and a second user-defined function on the volume knob.
 *
 * Hold the knob and it sets that function, shown in the usual popup, while the bar is grey. A press, holding it again, 30 s
 * without a turn, or giving the dial a function makes it the volume knob again. FUNC, then hold: stock's menu, to choose the
 * function. */
#include "../volume.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define VOLUME (*(unsigned *)(SETTINGS + VOLUME_WORD))
#define FLAGS (*(unsigned *)(SETTINGS + 0x24))
#define PHONES 4u
#define MEMORY 0x40u                                          /* a memory is selected: stock does not let the dial move it */
#define CHOICE (*(unsigned *)0x20007fd8)                      /* first word of what the stock menus save, not used by stock */
#define USER (*(unsigned char *)0x2000885d)                   /* the knob sets the chosen function; keyer-head makes room here */

#define REDRAW (*(unsigned *)0x200071a4)
#define DRAW_FREQUENCY 1u
#define DRAW_VOLUME 0x40u
#define FUNC (*(volatile unsigned char *)0x200071a9)          /* FUNC has been pressed */
#define DIAL_FUNCTION (*(int *)0x200071b0)                    /* 0 = tuning */
#define POPUP_SHOWN (*(unsigned char *)0x200071c6)            /* stock then puts the filter icon back after ... */
#define POPUP_MS (*(volatile int *)0x200071bc)
#define SECOND_VALUE (*(unsigned char *)0x20006d2b)           /* the power function can also set the SWR limit */

#define popup ((void (*)(void *, const char *, const char *, ...))0x08009a55)
#define POPUP_CTX ((void *)0x20000224)
#define clamp ((int (*)(int *, int, int, int))0x080117a1)     /* value, change, lowest, highest */
#define tune ((int (*)(int))0x08008b31)                       /* change in Hz */
#define func_key ((int (*)(int))0x0800b111)                   /* 1 = toggle FUNC */
#define menu ((void (*)(const struct item *, int, int *, int, int))0x080108dd)
#define main_screen ((void (*)(void))0x0800bcc1)
#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */
#define fill ((void (*)(int, int, int, int))0x080161ed)       /* x0, y0, x1, y1 */

/* ---- volume ---- */

static int step(void)
{
    int stock = VOLUME & 255, below = 2 * (28 - amplifier_db(stock)) + volume_cut(VOLUME);          /* half dB */
    return !stock ? 0 : stock > 28 ? VOLUME_STEPS : VOLUME_STEPS - (below + 1) / 3;
}

int change_volume(int delta)                                  /* replaces the stock function, which the microphone keys use too */
{
    int new = step(), stock = 0, code = 0;
    clamp(&new, delta, 0, VOLUME_STEPS);
    if (new) {
        int half_db = 56 - 3 * (VOLUME_STEPS - new);
        if (half_db < -12) {
            stock = 1;
            code = (-13 - half_db) / 3;
        } else {
            for (stock = 2; 2 * amplifier_db(stock) < half_db; stock++)
                ;
            code = 2 * amplifier_db(stock) - half_db;
        }
    }
    unsigned word = (VOLUME & ~VOLUME_BITS) | (unsigned)code << 16 | (unsigned)stock;
    int changed = word != VOLUME;
    VOLUME = word;
    return changed;
}

#define LEFT 107
#define WIDTH 51                                              /* more pixels than steps, so every step shows */

void draw_volume(void)                                        /* where stock draws up to 28 lines, next to the speaker or phones sign */
{
    int end = LEFT + (WIDTH * step() + VOLUME_STEPS / 2) / VOLUME_STEPS;
    set_colour(USER ? 0x808080 : 0xffffff);
    if (end > LEFT)
        fill(LEFT, 15, end - 1, 20);
    set_colour(0x404040);
    if (end < LEFT + WIDTH)
        fill(end, 15, LEFT + WIDTH - 1, 20);
}

/* Replaces the stock lines, from 0x0800c33a on. */
__attribute__((naked)) void volume_bar(void) { __asm__("bl draw_volume\n ldr r0, =0x0800c39b\n bx r0"); }

/* ---- user define 2 ---- */

struct item {                                                 /* a line of a stock menu */
    const char *name, *unit;
    const void *names;
    int type;
    unsigned *value;
    int zero, low, high, initial;
    unsigned change, draw, draw_value, custom;
};
static const struct item choose = {"User define 2:", 0, 0, 3, &CHOICE, 0, 0, 5, 0, 0x080117dd, 0x08010581, 0x0801052d, 0};

struct function { const char *name; int (*set)(int); int own_line; };
#define FUNCTIONS ((const struct function *)0x0802040c)       /* stock's, for the filter knob: 100 kHz steps, squelch, ... */

static void set_function(int delta)                           /* 0 only shows the value */
{
    unsigned i = CHOICE > 5 ? 0 : CHOICE;
    DIAL_FUNCTION = 0;                                        /* or some would take 0 as a second press */
    SECOND_VALUE = 0;
    if (i) {
        FUNCTIONS[i].set(delta);
    } else {                                                  /* the stock function reads the filter knob itself */
        if (delta && !(FLAGS & MEMORY)) {
            tune(delta * 100000);
            REDRAW |= DRAW_FREQUENCY;
        }
        popup(POPUP_CTX, "FREQ", "100k");
    }
    DIAL_FUNCTION = 0;                                        /* the dial goes on tuning */
    POPUP_SHOWN = 1;
    POPUP_MS = 30000;
}

static int user(void)
{
    if (USER && (DIAL_FUNCTION || !POPUP_SHOWN)) {            /* the popup has timed out, or shows what the dial sets now */
        USER = 0;
        REDRAW |= DRAW_VOLUME;
    }
    return USER;
}

int volume_knob(int delta)
{
    if (!user())
        return change_volume(delta);
    set_function(delta);
    return 0;
}

int volume_key(int pressed)                                   /* 0: held for a second */
{
    int active = user();
    USER = 0;
    if (!pressed && FUNC) {
        func_key(1);
        int page = 0;
        menu(&choose, 1, &page, -1, 1);
        main_screen();
    } else if (active) {
        POPUP_MS = 0;
    } else if (pressed) {
        FLAGS ^= PHONES;
    } else {
        set_function(0);
        USER = 1;
    }
    REDRAW |= DRAW_VOLUME;
    return 0;
}

unsigned what_to_draw(void) { return user(), REDRAW; }

/* Replaces "ldr r3,[r8]" at 0x0800c310, just before the screen update looks at the volume bit. */
__attribute__((naked)) void before_volume(void) { __asm__("push {r4, lr}\n bl what_to_draw\n mov r3, r0\n pop {r4, pc}"); }
