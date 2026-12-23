/* What the two knobs can set: the filter knob one function ("User define"), the volume knob another ("User define 2"). The table is in
 * define-head and starts with stock's six, so that a saved choice stays what it was. Stock firmware ignores a choice that it has not.
 * The menus list them in another order. */
struct function {
    const char *name;
    int (*set)(int);                                          /* number of steps; 0 only shows the value */
    const char *step;                                         /* for a function without a popup: what one step is */
};
enum { LAST_FUNCTION = 13 };
extern const struct function functions[LAST_FUNCTION + 1];
int change_function(unsigned char *choice, int delta, int low, int high);     /* for a menu: the next one in its order */
int brief_popup(const char *title, const char *text);         /* for 3 s, and the dial goes on tuning; returns 0 */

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
