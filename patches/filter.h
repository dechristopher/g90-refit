/* The passband of filter-head, for the functions of "User define" (define-head). */
#pragma once
enum { WIDTH, CENTRE, LOW, HIGH };                            /* what can be set: the first two are Simple's, the others Edges' */
int filter_step(int delta, int what);                         /* 0 only shows it */
