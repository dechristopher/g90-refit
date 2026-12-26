/* The passband of filter-head, for the functions of "User define" (define-head). */
#pragma once
enum { WIDTH, CENTRE, LOW, HIGH };                            /* what can be set: the first two are Simple's, the others Edges' */
const char *no_filter(int what);                              /* why it cannot be set now, 0 = it can */
int filter_step(int delta, int what);                         /* 0 only shows it */
