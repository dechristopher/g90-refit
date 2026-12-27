/* A key or a PTT that is stuck, shared by both units.
 *
 * "Stuck Key" is for the paddles and the straight key, in both jacks. A contact that has been closed for so many seconds without a break is not
 * listened to any more until it has been open, and neither is one that has been closed since power-on: a paddle that lies under something, a wet
 * cable, a mono plug in a jack for a paddle. "TX Limit" is for all else that keeps the transmitter on: the microphone's key, CAT,
 * the ACC socket, VOX. CW does not count there: a long over in CW never holds a contact for long.
 *
 * Both are done by the main unit, which goes on working if the head hangs. The limits travel with those of qsk.h. 0 is an older head, or none
 * has come yet: then only a contact that has never been open counts as stuck.
 *
 *   bits 14-16  1 + the choice in stuck_s[]
 *   bits 17-20  1 + the choice in limit_min[]
 *
 * The main unit answers in two bits of the third word of its frame that stock leaves 0. The microphone's key and CAT are on the head: when their
 * time is up, the head lets go of them, too, or it would go on showing that it transmits. */
#pragma once
#define STUCK_AT 14
#define STUCK_BITS 7
#define LIMIT_AT 17
#define LIMIT_BITS 15
static const unsigned char stuck_s[] = {0, 5, 10, 20, 30, 60}, limit_min[] = {0, 1, 2, 3, 5, 10, 15, 20, 30};              /* 0 = off */
enum { STUCK_CHOICES = sizeof stuck_s, LIMIT_CHOICES = sizeof limit_min, USUAL_STUCK = 2, USUAL_LIMIT = 5 };

#define ALARM_AT 28
enum alarm { ALL_IS_WELL, KEY_IS_STUCK, TIME_RUNS_OUT, TIME_IS_UP };
enum { WARNING = 10 };                                        /* s before the time is up */
