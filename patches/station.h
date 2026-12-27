/* CW Auto Tune, shared by both units. The main unit always knows where the station is (decoder-main/finder.h), and the head asks with a
 * bit of its own (extra.h). The answer is in the main unit's third word, above the state of a message (keyer.h), where the text of the
 * editor is otherwise. ANSWER is only there with an answer, never with that text, and an older main unit never sets it. */
#include "extra.h"
#define ANSWER (1u << 27)
#define STATION 4                              /* the lowest of 11 bits: Hz above the CW tone, in the audio, + 1024; 0 = none */
/* The rest of a reply to one that asks is about the line of decoded text, which only has the last 27 characters: how many there have been, in
 * five bits, and which of the latest seven were our own keying, the last one lowest. It is 0 up to V1.122. Newer ones send it without an answer,
 * too, and then NOT_YET is where the Hz would be. No text looks like that. */
#define NOT_YET 0x7ffu
#define TAKEN 15
#define TAKEN_BITS 31
#define OWN 20
#define OWN_BITS 127
static inline int is_reply(unsigned word) { return word & ANSWER || (word >> STATION & 0x7ff) == NOT_YET; }                  /* else it is text */

#define ASKING (*(volatile unsigned char *)0x20008875)        /* head unit: it asks. 0 after power-on; keyer-head makes room here */
