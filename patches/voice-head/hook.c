/* Voice messages, head unit V1.81: the keys and the page. The main unit has the messages and does the work; voice.h has what we tell each other.
 *
 * Hold MODE or BAND in LSB, USB, AM or FM: send a message, as in CW. FUNC, then the same key: its page. */
#include "../direct.h"
#include "../draw.h"
#include "../zoom.h"
#include "../keyer.h"
#include "../voice.h"
#include "../messages.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define MODE (SETTINGS[(SETTINGS[0x36] & 1) * 16 + 9])
#define FLAGS_OUT (*(unsigned *)(0x20007604 + 0x24))          /* in the copy of the settings that is about to be sent */
#define MAY_TRANSMIT 0x30080u                                 /* bits 16 and 17: we are inside a band. 7: the microphone's key is down */
#define REPLY (*(volatile unsigned *)0x20005680)              /* third word of the last frame from the main unit */
#define NEW_FRAME (*(volatile unsigned char *)0x20000334)     /* stock sets it with every one. The main loop takes it back, and does not run here */
#define KEYS (*(volatile unsigned *)0x200081f0)               /* buttons that are down now */

int turned(int) AT(0x08012ea5);                               /* steps since the last call: 0 volume, 1 filter knob, 2 dial */
void delay_ms(int) AT(0x0800a465);
int format(char *, const char *, ...) AT(0x0801baed);
void hline(int, int, int) AT(0x08016ac5);                     /* y, x0, x1 */
#define SMALL ((const void *)0x08022e34)                      /* 6 x 8 */
#define LARGE ((const void *)0x080210ac)                      /* 8 x 14 */
#define WHITE 0xffffff
#define AMBER 0x00bfff
#define RED 0x0000ff
#define GREEN 0x00c000
#define GREY 0x808080
#define DARK 0x404040
#define TITLE_LINE 0x909090
#define BLACK 0

/* ---- what the main unit is told, and what it says ---- */

static unsigned command(int n, unsigned action) { return VOICE_PART << 24 | action << VOICE_ACTION | (unsigned)(n - 1) << VOICE_MESSAGE; }

unsigned word_for_voice(void)                                 /* timer interrupt: for the frame that is about to be sent. 0 = nothing */
{
    unsigned page = PLAY->page;
    if (page & VOICE_PAGE) {
        FLAGS_OUT &= ~MAY_TRANSMIT;                           /* whatever else may ask for it */
        return command((int)(page & 3) + 1, page >> 2 & 15);
    }
    if (PLAY->message && PLAY->part == VOICE_PART)
        return command(PLAY->message, SEND) | (unsigned)voice_pause(PLAY->message) << VOICE_PAUSE;
    return 0;
}

static void ask(int n, int action)                            /* on the page. The number goes last: only a new one makes it a new command */
{
    PLAY->page = (unsigned char)(VOICE_PAGE | action << 2 | (n - 1));
    PLAY->number = PLAY->number % 7 + 1;
}

/* ---- sending ---- */

int hold(int n)
{
    if (!VOICE_MODE(MODE))
        return 0;
    PLAY->part = VOICE_PART;
    PLAY->number = PLAY->number % 7 + 1;
    PLAY->released = 0;
    PLAY->message = (unsigned char)n;
    show("VOICE", n, voice_pause(n) ? "REPEAT" : "SEND", 1000);
    return 0;
}

const char *trouble(void)                                     /* the main unit has seen the command */
{
    unsigned reply = REPLY, state = reply >> VOICE_STATE & 7;
    if (PLAY->part != VOICE_PART)
        return 0;
    if (!(reply & VOICE_ANSWER))
        return "OLD MAIN";
    return !(reply & RUNNING) && (state == NOTHING || state == STRANGE) ? "EMPTY" : 0;
}

/* ---- the page ---- */

enum { SURE = 8, OLDER, SILENT, KEPT, TALKS, STATES };        /* more than the main unit has: asks before it deletes, ... */
static const struct { char name[16]; unsigned colour; char hint[26]; } states[STATES] = {
    [NOTHING] = {"EMPTY", GREY, "HOLD PTT AND SPEAK"},
    [SAVED] = {"SAVED", WHITE, ""},
    [UNSAVED] = {"NOT SAVED YET", AMBER, ""},
    [RECORDS] = {"RECORDING", RED, "ANY KEY STOPS"},
    [PLAYS] = {"PLAYING", GREEN, "ANY KEY STOPS"},
    [WRITES] = {"ONE MOMENT", AMBER, ""},
    [FAILED] = {"FAILED", RED, "IT IS NOT SAVED"},
    [STRANGE] = {"IN USE", AMBER, "DEL MAKES ROOM FOR IT"},
    [SURE] = {"DELETE IT?", AMBER, "PRESS DEL AGAIN"},
    [OLDER] = {"OLD MAIN UNIT", RED, "IT NEEDS V1.103, TOO"},
    [SILENT] = {"NO ANSWER", RED, "FROM THE MAIN UNIT"},
    [KEPT] = {"SAVED", GREEN, ""},
    [TALKS] = {"RECORDING", RED, "LET GO TO STOP"},
};
enum { LEFT = 5, WIDTH = 10 * VOICE_SECONDS, STEP = 8, METER = 29 };           /* a pixel for a tenth of a second */
enum { ANSWER_MS = 1000, WRITING_MS = 9000, SURE_MS = 4000 };                  /* while it writes, the main unit says nothing for 1 to 4 s */

static void centred(const char *text, int y, int width, int letters)           /* and spaces around it, up to so many letters */
{
    char line[28];
    int n = 0, i = 0;
    while (text[n])
        n++;
    for (; i < letters; i++) {
        int at = i - (letters - n) / 2;
        line[i] = at >= 0 && at < n ? text[at] : ' ';
    }
    line[i] = 0;
    print(line, 80 - letters * width / 2 + (letters - n) % 2 * width / 2, y);
}

static void draw_state(int state, int pause)
{
    char text[24];
    set_font(LARGE);
    set_colour(BLACK);
    fill(0, 18, 159, 32);
    set_colour(states[state].colour);
    centred(states[state].name, 18, 8, 14);
    set_font(SMALL);
    set_colour(BLACK);
    fill(0, 84, 159, 106);
    set_colour(GREY);
    centred(states[state].hint, 98, 6, 25);
    set_colour(pause ? AMBER : GREY);
    format(text, pause ? "REPEAT AFTER %d.%ds" : "NO REPEAT", pause / 2, pause % 2 * 5);
    centred(text, 84, 6, 20);
}

static void draw_time(int state, int length, int at)          /* tenths of a second */
{
    char text[16];
    int moves = state == RECORDS || state == PLAYS, done = moves ? at : length;
    length = length > WIDTH ? WIDTH : length;
    done = done > WIDTH ? WIDTH : done;
    set_colour(state == RECORDS ? RED : state == PLAYS ? GREEN : WHITE);
    if (done)
        fill(LEFT, 37, LEFT + done - 1, 43);
    set_colour(DARK);
    if (state != RECORDS && length > done)
        fill(LEFT + done, 37, LEFT + length - 1, 43);
    done = state != RECORDS && length > done ? length : done;
    set_colour(BLACK);
    if (done < WIDTH)
        fill(LEFT + done, 37, LEFT + WIDTH - 1, 43);
    at = moves ? at : length;
    set_colour(GREY);
    format(text, "%2d.%ds", at / 10, at % 10);
    print(text, 126, 5);
}

static void draw_level(int level)                             /* of 15 */
{
    for (int i = 0; i < 15; i++) {
        set_colour(i >= level ? DARK : i > 12 ? RED : i > 9 ? AMBER : GREEN);
        fill(METER + i * STEP, 66, METER + i * STEP + STEP - 3, 72);
    }
}

static void draw_page(int n)
{
    char title[20];
    clear_screen();
    format(title, "Voice Message %d", n);
    write_large(title, 3, 0, WHITE);                          /* as on the page of a CW message */
    set_colour(TITLE_LINE);
    hline(16, 0, 159);
    set_font(SMALL);
    set_colour(WHITE);
    print("SAVE", 1, 118);
    print("REC", 37, 118);
    print("DEL", 69, 118);
    print("PLAY", 99, 118);
    print("EXIT", 133, 118);
    hline(110, 0, 159);
    set_colour(GREY);
    print("MIC", 5, 65);
    hline(45, LEFT, LEFT + WIDTH);
    for (int s = 0; s <= VOICE_SECONDS; s += 5)
        fill(LEFT + 10 * s, 46, LEFT + 10 * s, 48);
    print("0", 3, 51);
    print("5", 53, 51);
    print("10", 100, 51);
    print("15", 146, 51);
}

int page(int n)
{
    int kept = voice_pause(n), pause = kept, sure = 0, silent = 0, saving = 0, length = 0, state = -1;
    int old_state = -1, old_pause = -1, old_time = -1, old_level = -1;
    int fresh = 0, talking = 0, by_ptt = 0;                   /* the microphone's key: has been up; records now; the last recording was with it */
    unsigned last = KEYS & ~MICROPHONE_KEY;
    if (!VOICE_MODE(MODE))
        return 0;
    draw_page(n);
    ask(n, LOOK);
    turned(0), turned(1), turned(2);
    for (;;) {
        unsigned keys = KEYS, key = keys & ~MICROPHONE_KEY, ptt = keys & MICROPHONE_KEY, act = key != last ? key : 0, reply = REPLY;
        int dial = turned(2) + turned(1) + turned(0), at = (int)(reply >> VOICE_TENTHS & 255), level = 0, shown;
        int answer = (reply & 7) == PLAY->number;             /* to what we have asked last */
        last = key;
        if (power_is_held())
            break;
        delay_ms(1);
        sure -= sure > 0;
        /* Only a new frame counts, because the last one stays there. Up to the first V2.2 a main unit that was gone so said for ever that it writes,
         * and this page waited for it until somebody pulled the DC cable. */
        silent = answer && NEW_FRAME ? 0 : silent + 1;
        NEW_FRAME = 0;
        if (silent >= (saving || state == WRITES ? WRITING_MS : ANSWER_MS)) {
            state = SILENT;
            answer = 0;
        } else if (answer) {
            state = reply & VOICE_ANSWER ? (int)(reply >> VOICE_STATE & 7) : OLDER;
            level = (int)(reply >> VOICE_LEVEL & 15);
            if (state != RECORDS && state != PLAYS && state != WRITES)
                length = state == OLDER ? 0 : at;
        } else if (saving) {
            state = WRITES;
        }

        pause += dial;
        pause = pause < 0 ? 0 : pause > 60 ? 60 : pause;
        fresh |= !ptt;
        if (talking && answer && state != RECORDS)
            talking = 0;                                      /* the 15 s are over */
        if (talking) {
            if (!ptt || act)
                ask(n, STOP), talking = 0;
        } else if (ptt && fresh && answer && !saving && state != WRITES) {    /* pressed too early, it counts a moment later */
            fresh = 0;
            if (state != STRANGE && state != OLDER)
                ask(n, RECORD | BY_PTT), talking = by_ptt = 1, sure = 0;
        } else if (state == RECORDS || state == PLAYS) {
            if (act)
                ask(n, STOP);
        } else if (act == 0x22 && (answer || !saving || state == SILENT)) {    /* also while it writes: once it knows, it does that anyway */
            if (saving && pause != kept)
                keep_voice_pause(n, pause);
            break;
        } else if (state == WRITES) {
            act = 0;                                          /* it will not take long */
        } else if (act && answer) {
            int full = state == SAVED || state == UNSAVED || state == FAILED;
            if (act == 0x12 && (full || state == NOTHING))
                ask(n, RECORD), by_ptt = 0;
            if (act == 0x24 && full)
                ask(n, HEAR);
            if (act == 0x11 && (sure || state == UNSAVED || state == FAILED))
                ask(n, DELETE), sure = 0;
            else
                sure = act == 0x11 && (state == SAVED || state == STRANGE) ? SURE_MS : 0;
            if (act == 0x14 && (state == UNSAVED || state == FAILED)) {
                ask(n, SAVE);
                saving = 1;
                continue;
            }
        }
        if (saving && answer && state != WRITES) {
            if (state == SAVED)
                act = 0x14;                                   /* now the pause, and that is all */
            saving = 0;
        }
        if (act == 0x14 && (state == SAVED || state == NOTHING) && answer) {
            int good = pause == kept || keep_voice_pause(n, pause);
            draw_state(good ? KEPT : FAILED, pause);
            delay_ms(good ? 400 : 3000);
            break;
        }

        if (state < 0)
            continue;                                         /* it takes a moment until the first answer */
        shown = sure ? SURE : state == RECORDS && by_ptt ? TALKS : state;
        if (shown != old_state || pause != old_pause)
            draw_state(shown, pause);
        if (shown != old_state || at != old_time)
            draw_time(state, length, at);
        if (level != old_level)
            draw_level(level);
        old_state = shown, old_pause = pause, old_time = at, old_level = level;
    }
    PLAY->page = NO_PAGE;
    leave_page();
    return 1;
}
