/* Volume, head unit V1.81: the steps of volume.h, a solid bar, and a second user-defined function on the volume knob.
 *
 * Hold the knob and it sets that function, shown in the usual popup, while the bar is grey. A press, holding it again, 15 s
 * without a turn, or giving the dial a function makes it the volume knob again. FUNC, then hold: the menu to choose the function. With Notch
 * Pitch, holding it again also turns the notch off. */
#include "../direct.h"
#include "../draw.h"
#include "../define.h"
#include "../volume.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define VOLUME (*(unsigned *)(SETTINGS + VOLUME_WORD))
#define FLAGS (*(unsigned *)(SETTINGS + 0x24))
#define PHONES 4u
#define USER (*(unsigned char *)0x2000885d)                   /* the knob sets the chosen function; keyer-head makes room here */

#define REDRAW (*(unsigned *)0x200071a4)
#define DRAW_VOLUME 0x40u
#define FUNC (*(volatile unsigned char *)0x200071a9)          /* FUNC has been pressed */
#define DIAL_FUNCTION (*(int *)0x200071b0)                    /* 0 = tuning */
#define POPUP_SHOWN (*(unsigned char *)0x200071c6)            /* stock then puts the filter icon back after ... */
#define POPUP_MS (*(volatile int *)0x200071bc)
#define SECOND_VALUE (*(unsigned char *)0x20006d2b)           /* the power function can also set the SWR limit */

void popup(void *, const char *, const char *, ...) AT(0x08009a55);
#define POPUP_CTX ((void *)0x20000224)
int clamp(int *, int, int, int) AT(0x080117a1);               /* value, change, lowest, highest */
int notch_ends(unsigned function);                            /* notch-head */

/* ---- volume ---- */

int volume_step(void)                                         /* 0 to VOLUME_STEPS; cwview-head shows it, too */
{
    int stock = VOLUME & 255, below = 2 * (28 - amplifier_db(stock)) + volume_cut(VOLUME);          /* half dB */
    return !stock ? 0 : stock > 28 ? VOLUME_STEPS : VOLUME_STEPS - (below + 1) / 3;
}

int change_volume(int delta)                                  /* replaces the stock function, which the microphone keys use too */
{
    int new = volume_step(), stock = 0, code = 0;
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
    int end = LEFT + (WIDTH * volume_step() + VOLUME_STEPS / 2) / VOLUME_STEPS;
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

static const struct function *chosen(void) { return &functions[volume_knob_choice()]; }

static void set_function(int delta)                           /* 0 only shows the value */
{
    const struct function *f = chosen();
    DIAL_FUNCTION = 0;                                        /* or some would take 0 as a second press */
    SECOND_VALUE = 0;
    f->set(delta);
    if (f->step)
        popup(POPUP_CTX, "FREQ", f->step);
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
        define_menu(2);
    } else if (active) {
        POPUP_MS = 0;
        if (!pressed)
            notch_ends(volume_knob_choice());                 /* its window is there for 1.5 s then */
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
