/* Lines of our own in the head's system menu. A patch lists its lines in patch.toml, menu = ["name"], and g90fw.py puts them into a
 * copy of the stock table, before its last line, "Version".
 *
 * SETTINGS + 0x5c is saved with the VFO settings, stock leaves it 0, and it is never sent to the main unit. We keep a byte for each
 * line in it. The menu itself only knows whole words. It turns the word into a number, which draw() ignores, and a press of the knob
 * selects a digit of it, so that a turn counts 10 or 100: change_byte() makes that a single step again. */
struct item {
    const char *name, *unit;
    const void *names;
    int type;                                                 /* 0 = a number */
    void *value;
    int zero, low, high, initial;
    int (*change)(unsigned char *word, int delta, int low, int high);
    void (*draw)(const char *name, const char *number, const char *unit, int cursor);
    void (*apply)(int word);                                  /* after a turn of the knob, even if nothing changed */
    unsigned custom;
};
#define OUR_BYTES ((unsigned char *)0x20005848)               /* SETTINGS + 0x5c: 0 = filter mode, 1 = battery, 2 = debounce */
#define draw_line ((void (*)(const char *, const char *, const char *, int))0x08010581)       /* stock; cursor -1 = none */

static inline int change_byte(unsigned char *byte, int delta, int low, int high)
{
    int value = *byte, result = ((int (*)(int *, int, int, int))0x080117a1)(&value, delta > 0 ? 1 : -1, low, high);
    *byte = (unsigned char)value;
    return result;
}
