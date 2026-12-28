/* Transmit, "Tuner Test": what the tuner did last, and a test that has it tune in our way and in stock's. ../tuner.h explains how the numbers
 * get here, and tuner-main does the rest. The whole log goes out of the main unit's COMM jack, again with SEND. */
#include "../tuner.h"

#define TUNE_KEY 0x41u
#define tune_now ((int (*)(int))0x0800cb51)                   /* what holding TUNE does */
#define delay_ms ((void (*)(int))0x0800a465)
enum { HELD = 1000 * TICK_IS_HALF_A_MS, FRESH = 300 };        /* ms after which all that the main unit says is from after the test */
#define MAY_TRANSMIT (*(const volatile unsigned *)0x20005810 >> 17 & 1)       /* the frequency is in a ham band. Stock's TUNE does not ask */
enum { ROWS_Y = 27, ROW_PITCH = 9, NEW_X = 50, STOCK_X = 106, MORE_Y = 64, TEXT_Y = 84, NO_ANTENNA = 6000 };

static int main_unit_can(void) { unsigned v = MAIN_VERSION; return v >= 0x1127 || (v >= 0x200 && v < 0x1000); }

static void cell(int row, int x, const char *s)               /* 8 letters */
{
    char room[9];
    int n = 0;
    for (; n < 8; n++)
        room[n] = *s ? *s++ : ' ';
    room[n] = 0;
    write(room, x, ROWS_Y + row * ROW_PITCH, &small, WHITE, BLACK);
}
static const char *swr_text(unsigned n, char *room)
{
    if (n < 1000)
        format(room, "%d.%d%d", n / 100, n / 10 % 10, n % 10);
    else
        format(room, n < MOST_SWR ? "%d" : "> 90", n / 100);
    return room;
}
static void draw_try(const unsigned *report, int x)           /* one column. report: three words */
{
    char room[16];
    unsigned swr = report[0] & SWR_BITS, time = report[0] >> TIME_AT & TIME_BITS, at = report[1];
    if (!swr) {
        for (int row = 0; row < 4; row++)
            cell(row, x, "-");
        return;
    }
    room[0] = '~';                                            /* by calculation: the sensors see nothing below 1.5 or so */
    cell(0, x, report[0] >> ABOUT_AT & 1 ? (swr_text(swr, room + 1), room) : swr_text(swr, room));
    format(room, "%d.%d%d s", time / 100, time / 10 % 10, time % 10);
    cell(1, x, room);
    format(room, "%d", report[2]);
    cell(2, x, room);
    format(room, "%d/%d%s", at & 255, at >> 8 & 255, at >> 16 & 1 ? "a" : "t");
    cell(3, x, room);
}
static void draw_report(const unsigned *report)
{
    char room[32], swr[16];
    unsigned antenna = report[R_ANTENNA], before = report[R_BEFORE];
    int x = (int)(antenna >> 10 & 2047) - 1024;
    draw_try(&report[R_OURS], NEW_X);
    draw_try(&report[R_STOCK], STOCK_X);
    help_text(" \n ", MORE_Y, BLACK);
    if (!(before & SWR_BITS))
        return;
    if (antenna >> 21 && (before & SWR_BITS) < NO_ANTENNA)
        format(room, "Antenna: %d%s%dj ohms", antenna & 1023, x < 0 ? "-" : "+", x < 0 ? -x : x), help_text(room, MORE_Y, LIGHT);
    format(room, "Its SWR %s, relays %d ms", swr_text(before & SWR_BITS, swr), ((before >> TIME_AT) + 1) >> 1);
    help_text(room, MORE_Y + ROW_PITCH, LIGHT);
}

static int test_tuner(int which)
{
    static const char *const labels[] = {"SWR", "Time", "Relays", "L/C"};
    static const char *const outcomes[][2] = {
        {"Not tuned yet.", "Hold TUNE for a test. It\ntransmits 5 W up to 10 s."}, {"Matched, and saved.", 0}, {"No match. Nothing saved.", 0},
        {"No power came out.", 0}};
    unsigned report[REPORT_WORDS], keys = keys_at_start(), asked = TUNER_PAGE << PAGE_AT, down = 0, next = 0, again = 0, state = 0;
    int known = 0, armed = 0, can = main_unit_can();
    (void)which;
    for (int i = 0; i < REPORT_WORDS; i++)
        report[i] = 0;
    clear_screen();
    write("Tuner Test", 3, 0, &large, WHITE, BLACK);
    box(0, 15, 159, 15, GRAY);
    write("New", NEW_X, 18, &small, GREEN, BLACK);
    write("Xiegu's", STOCK_X, 18, &small, GREEN, BLACK);
    for (int row = 0; row < 4; row++)
        write(labels[row], 2, ROWS_Y + row * ROW_PITCH, &small, LIGHT, BLACK);
    name_keys(0, can ? "SEND" : "", "EXIT");
    if (!can)
        help_text("The main unit needs V1.127\nfor this, too.", TEXT_Y, AMBER);
    for (;;) {
        unsigned answer = TUNER_ANSWER, now = KEYS;
        TUNER_ASK = asked | next;
        if (can && answer >> ANSWER_AT == next + 1) {
            answer &= ANSWER_BITS;
            if (next || !known || answer != state) {
                report[next] = answer;
                if (!next)
                    known = 0, state = answer;
                if (++next == REPORT_WORDS) {                 /* all of one tune */
                    const char *const *text = outcomes[state >> OUTCOME_AT & 3];
                    int y;
                    next = 0, known = 1;
                    draw_report(report);
                    y = help_text(text[0], TEXT_Y, GREEN);
                    help_text(text[1] ? text[1] : "SEND: log to the COMM jack\nHold TUNE to test it.", y, LIGHT);
                }
            }
        }
        if (now != TUNE_KEY)
            armed = 1, down = TICKS;
        if (can && known && armed && now == TUNE_KEY && TICKS - down >= HELD && !MAY_TRANSMIT) {
            armed = 0;
            help_text("Not in a ham band.\nNothing was sent.\n ", TEXT_Y, AMBER);
        } else if (can && known && armed && now == TUNE_KEY && TICKS - down >= HELD) {
            help_text("Testing. It transmits 5 W,\nup to 10 s.\n ", TEXT_Y, AMBER);
            TUNER_ASK = asked | IS_TEST;
            tune_now(0);
            TUNER_ASK = asked;
            delay_ms(FRESH);
            known = armed = 0, next = 0;
            keys = keys_at_start();
        }
        enum action action = key(&keys);
        no_steps();
        if (action == LEFT && can) {
            again = again % AGAIN_BITS + 1;
            asked = TUNER_PAGE << PAGE_AT | again << AGAIN_AT;
        }
        if (action == RIGHT || action == CLOSE)
            break;
    }
    TUNER_ASK = 0;
    return 1;
}
