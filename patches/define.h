/* What the two knobs can set: the filter knob one function ("User define"), the volume knob another ("User define 2"). The table is in
 * define-head and starts with stock's six, so that a saved choice stays what it was. Stock firmware ignores a choice that it has not. */
struct function {
    const char *name;
    int (*set)(int);                                          /* number of steps; 0 only shows the value */
    const char *step;                                         /* for a function without a popup: what one step is */
};
enum { LAST_FUNCTION = 13 };
extern const struct function functions[LAST_FUNCTION + 1];
