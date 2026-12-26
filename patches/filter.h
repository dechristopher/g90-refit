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
