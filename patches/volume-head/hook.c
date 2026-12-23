/* Volume, head unit V1.81: the steps of volume.h, a solid bar, and a second user-defined function on the volume knob.
 *
 * Hold the knob and it sets that function, shown in the usual popup, while the bar is grey. A press, holding it again, 30 s
 * without a turn, or giving the dial a function makes it the volume knob again. FUNC, then hold: stock's menu, to choose the
 * function. In that menu the volume knob does what the filter knob does: a turn goes through the functions, a press saves. */
#include "../define.h"
#include "../menu.h"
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

#define popup ((void (*)(void *, const char *, const char *, ...))0x08009a55)
#define POPUP_CTX ((void *)0x20000224)
#define clamp ((int (*)(int *, int, int, int))0x080117a1)     /* value, change, lowest, highest */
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

static const struct function *chosen(void) { return &functions[saved_choice(2) > LAST_FUNCTION ? 0 : saved_choice(2)]; }

static void draw_choice(const char *name, const char *number, const char *unit, int cursor)
{
    (void)number, (void)unit, (void)cursor;
    draw_line(name, chosen()->name, 0, -1);
}
static int change_choice(unsigned char *word, int delta, int low, int high)
{
    unsigned char n = (unsigned char)saved_choice(2);
    int result = change_function(&n, delta, low, high);
    (void)word;
    save_choice(2, n);
    return result;
}
static const struct item choose = {"User define 2:", 0, 0, 0, CHOICES, 0, 0, LAST_FUNCTION, 0, change_choice, draw_choice, 0, 0};

#define VOLUME_KEY 0x104u
#define FILTER_KEY 0x102u                                     /* saves in a menu of one line */
#define steps ((int (*)(int))0x08012ea5)                      /* of a knob since the last call: 0 = volume, 1 = filter */

int menu_steps(int knob, const struct item *items) { return steps(knob) + (items == &choose ? steps(0) : 0); }
unsigned menu_key(unsigned keys, const struct item *items)    /* keys that were down and are not any more */
{
    return items == &choose && (keys & VOLUME_KEY) == VOLUME_KEY ? FILTER_KEY : keys & FILTER_KEY;
}

/* The menu has its table at sp + 8 and the keys in r4. Replaces the call that reads the filter knob ... */
__attribute__((naked)) void read_knob(void) { __asm__("ldr r1, [sp, #8]\n b menu_steps"); }
/* ... and "and r2,r4,#0x102", before it looks whether that is the whole filter key. r0 and r3 are in use. */
__attribute__((naked)) void read_key(void)
{
    __asm__("push {r0, r3, r4, lr}\n ldr r1, [sp, #24]\n mov r0, r4\n bl menu_key\n mov r2, r0\n pop {r0, r3, r4, pc}");
}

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
        open_menu(&choose);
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
