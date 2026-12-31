/* User define 1 to 7: what the filter knob and the volume knob set, and what holding MW, A/B, PRE, CMP and NB does. And two without a number:
 * FUNC, then PRE or VM. menu-head has the menu for them. The descriptions are in define-head and button-head. */
#include "menu.h"
#include "saved.h"
extern const struct setting knob_settings[2], button_settings[5], after_func[2];

/* What a button can do. Saved by these numbers: new ones go last. button-head has the names, and menu-head carries out those from HELD_CW_FOCUS
 * on. */
enum held { HELD_BREAK_IN = 1, HELD_FILTER_MODE, HELD_NOISE_BLANKER, HELD_SIDEBAND, HELD_KEY_TYPE, HELD_OFFSETS, HELD_SPAN_WIDE, HELD_NOTCH,
            HELD_NOTCH_ON_OFF, HELD_PEAK, HELD_AUTO_TUNE, HELD_DIGITAL_NR, HELD_AUTO_NOTCH, HELD_CW_FOCUS, HELD_SPLIT, HELD_DAYLIGHT, HELD_LOW_POWER,
            HELD_FAVORITES, HELD_END };
enum { DEFINE_AFTER_FUNC = 8 };                               /* and 9. They have no number for the user */
int define_menu(int define);                                  /* FUNC, then a knob or button held: choose its function. Draws the main screen */

/* What the two knobs can set. The table is in define-head and starts with stock's six, so that a saved choice stays what it was. Stock
 * firmware ignores a choice that it has not. The menu lists them in another order. */
struct function {
    const char *name;
    int (*set)(int);                                          /* number of steps; 0 only shows the value */
    const char *step;                                         /* for a function without a popup: what one step is */
};
enum { NOTCH_PITCH_FUNCTION = 16, LAST_FUNCTION };
/* The same in the order of the menu, from 1. */
enum knob { TURN_100_KHZ = 1, TURN_10_KHZ, TURN_1_KHZ, TURN_RIT, TURN_XIT, TURN_WIDTH, TURN_CENTER, TURN_LOW, TURN_HIGH, TURN_NOTCH,
            TURN_SQUELCH, TURN_POWER, TURN_RF_GAIN, TURN_SPAN, TURN_SPEED, TURN_TONE, TURN_CW_VOLUME, TURN_MIC_GAIN, TURN_END };
extern const struct function functions[LAST_FUNCTION + 1];
int brief_popup(const char *title, const char *text);         /* for 1.5 s, and the dial goes on tuning; returns 0 */

/* The first word of what the stock menus save: a byte for each menu of ours. A radio that never saved it has -1. Stock never sets it, but
 * starts the system menu with the line of that number, or clears it. menu-head stops that. */
#define CHOICES ((unsigned char *)0x20007fd8)                 /* 3 = colours.h; the others are two choices each: */

/* User define 2 to 4 are in the low halves of bytes 0 to 2, and 5 to 7 in the high ones. 15 is what a new radio has, and 0 what was there
 * before there were 5 to 7. */
static inline unsigned saved_choice(int define) { return CHOICES[(define - 2) % 3] >> (define > 4 ? 4 : 0) & 15; }
static inline void save_choice(int define, unsigned n)
{
    unsigned char *byte = &CHOICES[(define - 2) % 3];
    *byte = (unsigned char)(define > 4 ? (*byte & 15) | n << 4 : (*byte & 0xf0) | n);
}

/* 14 functions of a button fit in there, and there are more. From the 15th on they are 1, 2 and so on again, and a bit of struct latest is 0. */
enum { NEAR_BUTTONS = 14 };

/* The function of the filter knob is in a word of stock's own. User define 2, the volume knob, has its first 16 functions as well, but only half a
 * byte, in which 15 is a new radio. So the last two of them are both 14 there, and bit 4 of the filter knob's word says which one it is. For both
 * knobs the 17th and later ones are 0, 1 and so on again, with a 0 in struct latest. */
#define FILTER_KNOB (*(unsigned *)0x20007fec)
enum { NEAR_FUNCTIONS = 16 };
static inline int is_near(int knob) { return LATEST->near_knobs >> knob & 1; }                 /* 0 = the filter knob, 1 = the volume knob */
static inline unsigned a_function(unsigned n) { return n > LAST_FUNCTION ? 0 : n; }
static inline unsigned filter_knob_choice(void)
{
    unsigned n = FILTER_KNOB > 31 ? 0 : FILTER_KNOB & 15;
    return a_function(is_near(0) ? n : n + NEAR_FUNCTIONS);
}
static inline unsigned volume_knob_choice(void)
{
    unsigned n = saved_choice(2);
    if (!is_near(1))
        return a_function(n + NEAR_FUNCTIONS);
    return n == 15 ? 0 : n == 14 ? n + (FILTER_KNOB >> 4 & 1) : n;
}
