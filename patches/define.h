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
#define CHOICES ((unsigned char *)0x20007fd8)                 /* 0 = User define 2, 1 = 3, 2 = 4; 3 = colours.h */
