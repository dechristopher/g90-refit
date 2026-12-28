/* The antenna tuner's own search and its test page, shared by both units.
 *
 * While the page "Tuner Test" is open, the head asks for the report with a word of the settings frame that is stock's: a request for a letter of the
 * text on the Version page has its kind in bits 28 to 31, and stock knows 0 to 3, and bit 31. Ours is 4, and stock's main unit does nothing then.
 *
 *   bits 0-3    which word of the report
 *   bit 4       when it tunes now, it is a test: tuner-main measures the parts of the tuner as well, and then lets stock's search do the same
 *   bits 5-7    another number than before: send the whole log again
 *
 * The answer is in the fourth word of the main unit's frame, where the letters are otherwise: which word it is + 1 in bits 27 to 31, 0 with a letter,
 * and the word itself below. */
#pragma once
#define TUNER_ASK (*(volatile unsigned *)(0x200057ec + 0x48))                 /* head unit: in the settings that it sends */
#define ASKED_AT 0x48                                         /* main unit: in the frame that it gets */
enum { TUNER_PAGE = 4, PAGE_AT = 28, IS_TEST = 1 << 4, AGAIN_AT = 5, AGAIN_BITS = 7, WHICH = 15 };
#define TUNER_PAGE_OPEN (TUNER_ASK >> PAGE_AT == TUNER_PAGE)
#define TUNER_ANSWER (*(const volatile unsigned *)(0x20005678 + 12))          /* head unit */
enum { ANSWER_AT = 27, ANSWER_BITS = (1 << 27) - 1 };

/* The words of the report. SWR in hundredths, MOST_SWR at most; times in hundredths of a second. ABOUT_AT: nothing came back that the sensor can
 * see, and the SWR is what the calculation says. */
enum { MOST_SWR = 9999, SWR_BITS = 0x3fff, TIME_AT = 14, TIME_BITS = 0x3ff, TIME_MOST = 1023, ABOUT_AT = 24 };
enum report {
    R_STATE,                                                  /* tunes since power-on, 8 bits; outcome, 3; how, 3; test, 1; tunes in the log, 6 */
    R_BEFORE,                                                 /* SWR without the tuner's parts; from TIME_AT on the wait for relays, in half ms */
    R_OURS, R_OURS_AT, R_OURS_MOVES,                          /* SWR and time; coils, 8 bits, capacitors, 8, side, 1, readings, 8; relays moved */
    R_STOCK, R_STOCK_AT, R_STOCK_MOVES,                       /* the same of stock's search, if there was one: else its time is 0 */
    R_ANTENNA,                                                /* ohms, 10 bits; reactance + 1024, 11 bits; 1 if known */
    REPORT_WORDS
};
enum { OUTCOME_AT = 8, HOW_AT = 11, TEST_AT = 14, LOGGED_AT = 15 };
enum outcome { NOT_TUNED, MATCHED, NO_MATCH, NO_POWER };
enum how { THROUGH, FROM_MEMORY, CALCULATED, BY_STOCK };
