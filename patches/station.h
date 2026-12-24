/* CW Auto Tune, shared by both units. The main unit always knows where the station is (decoder-main/finder.h), and the head asks with a
 * bit of its own (extra.h). The answer is in the main unit's third word, above the state of a message (keyer.h), where the text of the
 * editor is otherwise. ANSWER is only there with an answer, never with that text, and an older main unit never sets it. */
#include "extra.h"
#define ANSWER (1u << 27)
#define STATION 4                              /* the lowest of 11 bits: Hz above the CW tone, in the audio, + 1024; 0 = none */
