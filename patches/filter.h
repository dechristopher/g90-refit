/* The passband of filter-head, for the functions of "User define" (define-head) and for vfo-head. */
#pragma once
struct filter {
    int second, middle, range;                                /* second: the knob sets BPF2; in our modes CENTRE or HIGH */
    union { struct { int low1, high1, low2, high2; }; int edge[4]; };
};
#define CLASSES ((struct filter **)0x20000014)                /* SSB, digital, CW, AM, NFM */
enum { NCLASS = 5 };
enum { WIDTH, CENTRE, LOW, HIGH };                            /* what can be set: the first two are Simple's, the others Edges' */
const char *no_filter(int what);                              /* why it cannot be set now, 0 = it can */
int filter_step(int delta, int what);                         /* 0 only shows it */

/* The filter knob is for the filter from a press until it is held (filter-head). */
struct editing { unsigned on; unsigned char again; };         /* EDITING_ON, or it is not. again: it has only come back by itself */
#define EDITING ((volatile struct editing *)0x20009814)       /* unused, after filter-head's own. Not cleared at start-up */
#define EDITING_ON 0x46494c54u
