/* The menus, head unit V1.81. They replace stock's, which show one setting at a time.
 *
 * The system menu (hold FUNC) has ten topics, on a page of their own, and a list of settings for each. The dial goes through the settings of the
 * topic, and PREV and NEXT go to the next topic. The volume knob and the filter knob change the marked setting. So does the dial after a press, till
 * the next one. A press flips a switch, lists all choices if they have names, and goes on to the next digit of a long number. EXIT goes one
 * level up. Below the settings it says what the marked one is for. Changes count at once and stay. PIN puts a setting on the page Favorites, too.
 * topics.h has all settings and texts.
 *
 * FUNC, then a knob or button held, or the filter knob held a second time: the list for that one, User define 1 to 7. FUNC, then PRE or VM: what
 * that does, once it is chosen. */
#pragma clang attribute push(__attribute__((noinline, minsize)), apply_to = function)   /* small, not fast: it waits for somebody's hands */
#include "../direct.h"
#include "../draw.h"
#include "../daylight.h"
#include "../define.h"
#include "../menu.h"
#include "../saved.h"
#include "../version.h"
#include "../zoom.h"
#include "../filter.h"
#include "../messages.h"
#include "../keyer.h"
#include "stock.h"

/* A text that the build tool packs, see internal/firmware/texts.go. The 1 is only for it, and not in the radio any more. */
#define TEXT(text) "\x01" text
extern const unsigned char text_pairs[][2];                   /* what the bytes from 0x80 on stand for; they can be such bytes, too */
enum { DEEPEST = 8 };                                         /* and be inside each other so often at most */

/* ---- stock ---- */

#define KEYS (*(volatile unsigned *)0x200081f0)               /* that are down now */
#define REGION (*(unsigned *)0x20007fdc)
#define MAIN_VERSION (*(const volatile unsigned *)0x2000567c >> 16)           /* in every frame */

int turned(int) AT(0x08012ea5);                               /* steps of a knob since the last call: 0 volume, 1 filter, 2 dial */
void check(void) AT(0x08010d41);                              /* puts back what is out of its range */
#define TICKS (*(volatile unsigned *)0x200055d4)              /* 2000 a second */
enum { SOON = 2000 };
int func_key(int) AT(0x0800b111);                             /* 1 = toggle FUNC */
#define FUNC (*(const volatile unsigned char *)0x200071a9)
void main_screen(void) AT(0x0800bcc1);
int compare(const char *, const char *, int) AT(0x0801bc83); /* at most so many letters. 0 = the same */

enum { WHITE = 0xffffff, BLACK = 0, GREEN = 0x00ff00, GRAY = 0x909090, DARK = 0x505050, LIGHT = 0xd0d0d0, AMBER = 0x46bcf6, BROWN = 0x0070c0 };
enum { KEY_ROW = 112, NEXT_X = 126, HELP_LETTERS = 26 };                    /* what the keys below the screen do; a line of small letters */

static void show_sample(const struct setting *s, int y)
{
    set_background(BLACK);
    if (s->sample)
        s->sample(y);
}

/* ---- the version ---- */

static int version_now(int which) { return (void)which, 0; }
static void choose_version(int which, int n) { (void)which, (void)n; }
static const char *version_name(int which, int n, char *room)                 /* one number if both units have the same */
{
    unsigned other = MAIN_VERSION;
    (void)which, (void)n;
    n = format(room, "V%X.%X", MAJOR(VERSION), MINOR(VERSION));
    if (!other)
        format(room + n, "/--");
    else if (other != VERSION)                                   /* there is no room for the V */
        format(room, "%X.%X/%X.%X", MAJOR(VERSION), MINOR(VERSION), MAJOR(other), MINOR(other));
    return room;
}

/* ---- keys and text ---- */

static void name_keys(int turning, const char *left, const char *right)
{
    box(0, KEY_ROW, 159, 127, BLACK);
    if (turning) {
        write_large("PREV", 2, KEY_ROW, WHITE);
        write_large("NEXT", NEXT_X, KEY_ROW, WHITE);
    }
    write_large(left, 60 - 4 * length(left), KEY_ROW, WHITE);        /* where stock has SAVE and EXIT */
    write_large(right, 102 - 4 * length(right), KEY_ROW, WHITE);
}

enum { HELP = 84, HELP_PITCH = 9, LAST_HELP = HELP + 2 * HELP_PITCH, SAMPLE = 98 };           /* three lines above the keys, or one and a sample */
enum { PART = 3 * (HELP_LETTERS + 1), NAME_LETTERS = 18 };    /* room for the longest part of a text, and for a name */

static char *part_of(const char *text, int n, char *room)     /* part n of a TEXT(), unpacked. Empty if it has not so many */
{
    unsigned char later[DEEPEST];
    int waiting = 0;
    char *to = room;
    while (n && *text)                                        /* a | is never in a pair */
        n -= *text++ == '|';
    for (;;) {
        unsigned letter = waiting ? later[--waiting] : (unsigned char)*text++;
        while (letter >= 0x80) {
            const unsigned char *pair = text_pairs[letter - 0x80];
            later[waiting++] = pair[1];
            letter = pair[0];
        }
        *to = 0;
        if (!letter || letter == '|')
            return room;
        *to++ = (char)letter;
    }
}

static int help_text(const char *s, int y, unsigned ink)      /* the next line is at ... */
{
    while (s && *s) {
        char room[HELP_LETTERS + 1];
        int n = 0;
        for (; *s && *s != '\n'; s++)
            if (n < HELP_LETTERS)
                room[n++] = *s;
        s += *s == '\n';
        while (n < HELP_LETTERS)
            room[n++] = ' ';                                  /* over what was there, so that it does not flicker */
        room[n] = 0;
        write_small(room, 2, y, ink);
        y += HELP_PITCH;
    }
    return y;
}

enum action { NOTHING, PREVIOUS, NEXT, LEFT, RIGHT, CLOSE, PRESS, PRESS_DIAL };                /* LEFT and RIGHT: the two in the middle */
#define OPENED_WITH 0x80000000u                               /* still down since the menu was opened with it: not for the menu */

static void no_steps(void)                                    /* forget what the knobs have done so far */
{
    for (int knob = 0; knob < 3; knob++)
        turned(knob);
}
static unsigned keys_at_start(void)
{
    no_steps();
    return KEYS ? KEYS | OPENED_WITH : 0;
}

static enum action key(unsigned *before)                      /* when it is let go, as in stock's menus, and with the same keys */
{
    static const struct { unsigned short key; unsigned char action; } actions[] = {
        {0x14, PREVIOUS}, {0x48, PREVIOUS}, {0x22, NEXT}, {0x88, NEXT}, {0x12, LEFT}, {0x24, RIGHT}, {0x21, CLOSE},           /* BAND, FUNC */
        {0x200, CLOSE}, {0x101, PRESS_DIAL}, {0x102, PRESS}, {0x104, PRESS}};
    unsigned was = *before, now = KEYS;
    *before = now ? now | (was & OPENED_WITH) : 0;
    if (!now && was && !(was & OPENED_WITH))
        for (unsigned i = 0; i < sizeof actions / sizeof *actions; i++)
            if ((was & actions[i].key) == actions[i].key)
                return actions[i].action;
    return NOTHING;
}

/* ---- topics ---- */

static const struct setting version = {0, 0, version_now, choose_version, version_name, 0};
extern const struct setting country, filter_mode, key_debounce, battery_type, scope_colours, text_colour, sidetone_sound, cw_volume, clean_tx, power_on, power_off,
    on_off_beep, fast_dial, license, noise_reduction, automatic_notch, vfo_scroll, vfo_a_b, break_in_delay, rx_delay, side_jack, daylight, dim_after,
    low_power, cw_view, cw_text, stuck_key, time_limit, sent_power, dial_returns, recenter, contrast, func_off, func_wink, button_power, fm_tone, fm_shift, fm_deviation,
    notch_settings[4], peak_settings[2],
    filter_settings[4];
void mode_chosen(int);                                        /* filter-head: makes the filters fit a new mode */
struct filter *filter_for(int mode) AT(0x08008c05);

static struct place {                                         /* what the menu shows. 0 after power-on; keyer-head makes room here */
    unsigned char topic, inside, line[10];                    /* inside: 0 = the page of all topics. Each topic opens where it was left */
    unsigned char message[2];                                 /* the CW and the voice message that is marked */
} *const PLACE = (struct place *)0x2000891c;

/* ---- the messages ---- */

enum { IN_CW, BY_VOICE };
static int message_now(int which) { return PLACE->message[which] & 3; }
static void choose_message(int which, int n) { PLACE->message[which] = (unsigned char)n; }
static const char *message_name(int which, int n, char *room) { return (void)which, format(room, "%d", n + 1), room; }
static const struct setting messages[2] = {{IN_CW, 3, message_now, choose_message, message_name, 0},
                                           {BY_VOICE, 3, message_now, choose_message, message_name, 0}};
static int its_mode(int which) { return which == BY_VOICE ? VOICE_MODE(MODE) : (MODE & ~1) == 4; }
static int open_message(int which) { return its_mode(which) && (edit_message(message_now(which) + 1), 1); }

#include "sweep.h"
#include "about.h"
static int sweep_now(int which) { return (void)which, 0; }
static const char *sweep_name(int which, int n, char *room) { return (void)which, (void)n, (void)room, "Open"; }
static const struct setting sweep_line = {0, 0, sweep_now, choose_version, sweep_name, 0};

#include "topics.h"

static struct setting setting_of(const struct line *line)     /* stock's have none of their own, but they are all alike */
{
    int field = (int)line->stocks - 1;
    if (field < 0) {
        struct setting s = *line->setting;
        if (line == &lines[LICENSE])
            s.last = (short)licenses();
        return s;
    }
    return (struct setting){(short)field, (short)fields[field].last, field_now, choose_field, field_name, 0};
}

_Static_assert(sizeof ((struct place *)0)->line == TOPICS, "one for each");
_Static_assert(0x2000891c + sizeof(struct place) <= 0x2000892a, "dial-head has the memory after it");

/* Favorites have room for 76 of them, and more than that cannot be pinned. */
static int is_line(int n) { return n > NONE && n < LINES && n != WAS_JACK_TEST; }   /* anything else may be there after a firmware without favorites */

static int line_at(int topic, int n)                          /* its number in lines[], NONE behind the last one */
{
    if (topic != FAVORITES)
        return topics[topic].lines[n];
    for (unsigned i = 0; i < sizeof SAVED->favorites; i++)
        if (is_line(SAVED->favorites[i]) && !n--)
            return SAVED->favorites[i];
    return NONE;
}
static int count_of(int topic)
{
    int n = 0;
    while (line_at(topic, n))
        n++;
    return n;
}
static int pinned(int line)
{
    for (unsigned i = 0; i < sizeof SAVED->favorites; i++)
        if (SAVED->favorites[i] == line)
            return 1;
    return 0;
}
static void pin(int line)                                     /* behind the others, or not any more */
{
    unsigned to = 0, was = (unsigned)pinned(line);
    for (unsigned i = 0; i < sizeof SAVED->favorites; i++) {
        int n = SAVED->favorites[i];
        if (is_line(n) && n != line)
            SAVED->favorites[to++] = (unsigned char)n;
    }
    if (!was && to < sizeof SAVED->favorites)
        SAVED->favorites[to++] = (unsigned char)line;
    while (to < sizeof SAVED->favorites)
        SAVED->favorites[to++] = NONE;
}

/* ---- help ---- */

static const char *button_that_does(int held, char *room)      /* 0 = none */
{
    char name[NAME_LETTERS];
    for (int i = 0; i < 5; i++)
        if (button_settings[i].now(i + 1) + 1 == held) {
            format(room, "Button: hold %s", part_of(lines[MW + i].text, NAME, name));
            return room;
        }
    for (int i = 0; i < 2; i++)
        if (after_func[i].now(i) == held)
            return part_of(TEXT("Button: FUNC, PRE" "|Button: FUNC, VM"), i, room);
    return 0;
}

static const char *button_for(const struct line *line, char *room)            /* the buttons can be given other things to do */
{
    const char *button = line->held ? button_that_does(line->held, room) : 0;
    int which = line->setting ? line->setting->which : 0, for_filter = EDITING->on == EDITING_ON, knob = -1;
    enum { TURN, PRESS_IT, PRESS_TWICE, HOLD, HOLD_VOL, HOLD_ONLY, HOLD_TWICE };
    for (int i = 1; line->knob && i >= 0; i--)
        if (knob_settings[i].now(i + 1) + 1 == (int)line->knob)
            knob = i ? HOLD_VOL : for_filter ? HOLD : TURN;
    if (line->says == WHY_NO_FILTER && which / 2 + 1 == filter_mode.now(0)) {                  /* Simple has the first two, Edges the others */
        int presses = !for_filter + ((which & 1) != filter_for(MODE)->second);
        if (knob < 0 || !presses)
            knob = presses;
    }
    if (line == &lines[NOTCH]) {                              /* Notch Pitch on a knob: turning turns it on, holding turns it off */
        if (button)
            return button;
        if (knob >= 0 && line->setting->now(which))
            knob = knob == TURN ? HOLD_ONLY : knob - HOLD + HOLD_TWICE;
    }
    if (knob >= 0)
        return part_of(TEXT("Filter knob: turn it" "|Filter knob: press, turn" "|Filter knob: press 2 times" "|Filter knob: hold, turn"
                            "|VOL knob: hold, turn" "|Filter knob: hold" "|Filter knob: hold 2 times" "|VOL knob: hold 2 times"), knob, room);
    if (!button && line->held == HELD_NOTCH_ON_OFF)
        button = button_that_does(HELD_NOTCH, room);          /* that opens its settings */
    if (button)
        return button;
    if (line->page == MESSAGE_PAGE)
        return part_of(HOLDS_FOR_A_MESSAGE, message_now(line->setting->which), room);
    return part_of(line->text, BUTTON, room);
}

static int each_has_words(const struct line *line) { return line->says && line->says < THE_MESSAGE; }
static const char *what_it_does(const struct line *line, int n, char *room)   /* choice n of such a setting */
{
    int says = line->says;
    if (says == EACH_CHOICE)
        return part_of(line->text, FIRST_CHOICE + n, room);
    if (says == WHAT_FUNC_DOES) {                             /* the same as a button that is held, behind "Not set" */
        if (!n--)
            return "Opens the list to choose";
        says = WHAT_A_BUTTON_DOES;
    }
    return part_of(shared[says - WHAT_A_BUTTON_DOES], n, room);
}
static const char *chosen(const struct line *line, char *room)                /* the green line: what is set now, in words. 0 = nothing */
{
    struct setting s = setting_of(line);
    int n = s.now(s.which);
    if (each_has_words(line))
        return what_it_does(line, n, room);
    if (line->says != THE_MESSAGE || s.which == BY_VOICE)
        return 0;
    message_text(n + 1, room, HELP_LETTERS + 1);
    return *room ? room : "(empty)";
}
static const char *obstacle(const struct line *line)          /* why it cannot be set now. 0 = it can */
{
    int which = line->setting ? line->setting->which : 0;
    if (line->says == WHY_NO_FILTER)
        return no_filter(which);
    if (line->says == WHY_NO_LIMIT)
        return battery_type.now(0) == battery_type.last ? "Set Battery first" : 0;
    if (line->says != THE_MESSAGE || its_mode(which))
        return 0;
    return which == BY_VOICE ? "Only in LSB, USB, AM, FM" : "Only in CW and CWR";
}

/* What it is good for in gray, the present choice in green right below, and the amber line always in the same place, at the bottom. */
static void explain(const struct line *line, const char *green, const char *amber)
{
    char room[PART];
    int y = help_text(green, help_text(part_of(line->text, PURPOSE, room), HELP, LIGHT), GREEN);
    for (; y <= LAST_HELP; y += HELP_PITCH)
        help_text(y == LAST_HELP && *amber ? amber : line->says ? " " : "", y, AMBER);       /* another choice may have had more */
}

static void draw_help(const struct line *line, int fresh)     /* fresh: another line's is still there */
{
    struct setting s = setting_of(line);
    char green[PART], amber[PART];
    const char *why = obstacle(line);
    if (fresh)
        box(0, HELP - 1, 159, KEY_ROW - 1, BLACK);
    explain(line, chosen(line, green), why ? why : button_for(line, amber));
    show_sample(&s, SAMPLE);                                  /* a little away from the text, and from the keys */
}

/* ---- the list of all choices ---- */

/* Up to six in one column, in large letters, with what they do below them. More go into two columns in small ones, down the first and on in
 * the second. If there are too many for two, the columns move on by one when the next choice is out of sight, and the line below the title
 * becomes a scroll bar. */
struct list {
    const struct line *line;
    const struct setting *setting;
    int was, at;                                              /* the choice so far, which is green, and the one that is marked */
    int rows, columns, seen, left;                            /* columns: in all, on the screen, and the first one there */
};
enum { LIST_TOP = 20, ROWS = 7, ROWS_ABOVE_WHY = 5 };

static void draw_choice(const struct list *l, int n)
{
    int column = n / l->rows - l->left, wide = l->seen == 1, pitch = wide ? 15 : 13, x = 82 * column, y = LIST_TOP + n % l->rows * pitch;
    int marked = n == l->at, right = wide || column ? 159 : 80;
    const struct font *f = wide ? &large : &small;
    unsigned ink = n == l->was ? GREEN : WHITE, paper = BLACK;
    char room[16] = "";
    const char *name = n <= l->setting->last ? l->setting->name(l->setting->which, n, room) : room;
    int wider = 160 - x - f->width * length(name), start = x + (wide ? 8 : !column ? 2 : wider > 4 ? 4 : wider);            /* 13 letters fit */
    if (marked)
        paper = ink, ink = BLACK;
    int top = wide ? y : y + 2, bottom = wide ? y + 13 : y + 11, end = start + f->width * length(name);
    box(x, y, right, top - 1, paper);
    box(x, top, start - 1, bottom, paper);
    box(end, top, right, bottom, paper);
    box(start, top + f->height, end - 1, bottom, paper);
    write(name, start, top, f, ink, paper);
}

static void describe(const struct list *l)                    /* the marked choice */
{
    int top = LIST_TOP + (l->seen == 1 ? 15 : 13) * l->rows + 5;
    show_sample(l->setting, top);                             /* so 10 choices at most with a sample */
    int words_too = each_has_words(l->line);
    if (l->seen > 1 || l->rows > 5 || (l->setting->sample && !words_too))
        return;
    char room[PART];
    const char *words = words_too ? what_it_does(l->line, l->at, room) : "";
    if (l->rows == 5)
        help_text(words, LAST_HELP, GREEN);                   /* there is no room for more */
    else
        explain(l->line, words, "");                          /* where they are in the menu */
}

static void draw_list(const struct list *l)
{
    box(0, 16, 159, 16, l->columns > l->seen ? DARK : GRAY);
    if (l->columns > l->seen)
        box(160 * l->left / l->columns, 15, 160 * (l->left + l->seen) / l->columns - 1, 16, WHITE);
    for (int n = l->left * l->rows; n < (l->left + l->seen) * l->rows; n++)
        draw_choice(l, n);                                    /* empty ones, too */
    describe(l);
}

/* PRE has two lists, for holding it and for FUNC and PRE, and NEXT goes from one to the other. */
static const struct line *beside(const struct line *line) { return line == &lines[PRE] ? &lines[F_PRE] : line == &lines[F_PRE] ? &lines[PRE] : 0; }

enum { AS_IT_WAS, CHOSEN, THE_OTHER_LIST };
static int one_list(const struct line *line, const char *why)                 /* why: words below it, or 0 */
{
    struct setting s = setting_of(line);
    struct list l = {line, &s, s.now(s.which), 0, 0, 1, 1, 0};
    int count = s.last + 1, most = why ? ROWS_ABOVE_WHY : ROWS, defines = (int)(line - lines) - KNOB;
    char title[13 + NAME_LETTERS + 2], name[NAME_LETTERS];
    unsigned keys = keys_at_start();
    l.at = l.was;
    l.rows = count;
    if (count > 6) {
        l.rows = count > 2 * most ? most : (count + 1) / 2;
        l.columns = (count + l.rows - 1) / l.rows;
        l.seen = 2;
    }
    clear_screen();
    part_of(line->text, NAME, name);
    if (defines == 0 || defines == VOL - KNOB)                /* what one has to touch for it */
        format(title, defines ? "Volume knob" : "Filter knob");
    else if (line->says == WHAT_FUNC_DOES)
        format(title, "FUNC, then %s", name + 2);             /* without F+ */
    else
        format(title, defines > 0 && defines <= NB - KNOB ? "Hold %s" : "%s", name);
    write_large(title, 3, 0, WHITE);
    name_keys(0, "OK", "EXIT");
    if (beside(line))
        write_large("NEXT", NEXT_X, KEY_ROW, WHITE);
    if (why)
        help_text("EXIT: not now", help_text(why, LAST_HELP - HELP_PITCH, LIGHT), AMBER);
    for (int drawn = -1;;) {
        int column = l.at / l.rows, left = l.left;
        if (column < left)
            left = column;
        if (column >= left + l.seen)
            left = column - l.seen + 1;
        if (drawn < 0 || left != l.left) {
            box(0, 15, 159, 15, BLACK);
            l.left = left;
            draw_list(&l);
        } else if (drawn != l.at) {
            draw_choice(&l, drawn);
            draw_choice(&l, l.at);
            describe(&l);
        }
        drawn = l.at;
        enum action action = key(&keys);                      /* first, so that the clicks before it count */
        l.at = (l.at + turned(0) + turned(1) + turned(2)) % count;
        if (l.at < 0)
            l.at += count;
        int back = action == RIGHT || action == CLOSE, done = back || action == LEFT || action >= PRESS, to = back ? l.was : l.at;
        if ((done || (l.at != drawn && s.sample)) && to != s.now(s.which))
            s.choose(s.which, to);                            /* one with a sample already when it is marked, to hear or see it */
        if (done)
            return back ? AS_IT_WAS : CHOSEN;
        if (action == NEXT && beside(line))
            return THE_OTHER_LIST;
    }
}

static int choose_from_list(const struct line *line, const char *why)         /* returns 0 if it stays what it was */
{
    int result;
    while ((result = one_list(line, why)) == THE_OTHER_LIST)
        line = beside(line);
    return result;
}

/* ---- the system menu ---- */

enum { ROW = 14, SEEN = 5, RIGHT_END = 154 };                 /* lines of settings, from y = 12 on */
struct menu {
    int topic, inside, line, count, digit;                    /* digit: that the knobs change, 1 = the last one. 0 = none */
    int editing;                                              /* the dial changes the marked setting. Else it goes from one to the next */
    unsigned filter_mode;                                     /* that the filters are made for, see menu.h */
    unsigned since;                                           /* TICKS when something was done */
    int news;                                                 /* and nothing has been saved since */
};

static const struct line *marked_line(const struct menu *m) { return &lines[line_at(m->topic, m->line)]; }

static void use_choices(struct menu *m)                       /* not on the way to them: past Stock the filters would lose what was set, */
{                                                             /* and past Off the other VFO */
    follow_vfo();
    if ((OUR_BYTES[0] ^ m->filter_mode) & 3)
        mode_chosen(0);
    m->filter_mode = OUR_BYTES[0];
}

static void arrive(struct menu *m, int line)
{
    m->line = line < m->count ? line : m->count ? m->count - 1 : 0;
    m->digit = marked_line(m)->first;
    m->editing = 0;
    PLACE->topic = (unsigned char)m->topic;
    PLACE->inside = (unsigned char)m->inside;
    PLACE->line[m->topic] = (unsigned char)m->line;
    use_choices(m);
}
static void open_topic(struct menu *m, int topic, int inside)                 /* where it was left */
{
    m->topic = topic < 0 ? TOPICS - 1 : topic % TOPICS;
    m->inside = inside;
    m->count = count_of(m->topic);
    arrive(m, PLACE->line[m->topic]);
}
static void move(struct menu *m, int by)                      /* not beyond the ends of the topic: PREV and NEXT do that */
{
    int line = limited(m->line + by, m->count - 1);
    if (line != m->line)
        arrive(m, line);
}

/* At least so many digits, with zeros in front. Returns where the first one is. */
static int pad(char *value, int digits)
{
    int sign = value[0] == '-', n = 0;
    while (value[sign + n] >= '0' && value[sign + n] <= '9')
        n++;
    for (; n < digits; n++) {
        for (int i = length(value); i >= sign; i--)
            value[i + 1] = value[i];
        value[sign] = '0';
    }
    return sign + n;
}

static void star(int x, int y, unsigned colour)               /* 5 x 5, on a favorite */
{
    box(x + 2, y, x + 2, y + 1, colour);
    box(x, y + 2, x + 4, y + 2, colour);
    box(x + 1, y + 3, x + 3, y + 3, colour);
    box(x + 1, y + 4, x + 1, y + 4, colour);
    box(x + 3, y + 4, x + 3, y + 4, colour);
}

static int first_seen(const struct menu *m)                   /* the marked line is in the middle, but not beyond the ends */
{
    int first = m->line - SEEN / 2, most = m->count - SEEN;
    first = first > most ? most : first;
    return first < 0 ? 0 : first;
}

static int nothing(const char *value)                         /* it is off: gray in the menu, so that what is on stands out */
{
    static const char words[][8] = {"Off", "Not set", "---"};
    for (unsigned i = 0; i < sizeof words / sizeof *words; i++)
        if (!compare(value, words[i], sizeof *words))
            return 1;
    return 0;
}

static void draw_line(const struct menu *m, int n)
{
    int id = line_at(m->topic, n), y = 12 + (n - first_seen(m)) * ROW, marked = n == m->line, digit = marked ? m->digit : 0, at = 0;
    const struct line *line = &lines[id];
    struct setting s = setting_of(line);
    char room[16], name[NAME_LETTERS];
    const char *value = s.name(s.which, s.now(s.which), room);
    if (digit && value == room)
        at = pad(room, digit + (int)line->zeros) - digit - (int)line->zeros;
    int end = 3 + 8 * length(part_of(line->text, NAME, name)), start = RIGHT_END - 8 * length(value), editing = marked && m->editing;
    unsigned paper = marked && !editing ? WHITE : BLACK;
    box(0, y, 2, y + ROW - 1, paper);
    write(name, 3, y, &large, WHITE ^ paper, paper);
    box(end, y, start - 1, y + ROW - 1, paper);
    if (m->topic != FAVORITES && pinned(id))
        star(end + 1, y + 4, paper ? BROWN : AMBER);
    if (editing)                                              /* then the bar is only on the value, and in its colour */
        paper = GREEN, box(start - 1, y, start - 1, y + ROW - 1, paper);
    write(value, start, y, &large, paper ? BLACK : nothing(value) ? GRAY : GREEN, paper);
    box(RIGHT_END, y, RIGHT_END + 1, y + ROW - 1, paper);
    if (digit && value == room) {                             /* stock's cursor: the digit is the other way round */
        char one[2] = {value[at], 0};
        write_large(one, start + 8 * at, y, editing ? GREEN : WHITE);
    }
}

static void draw_lines(const struct menu *m)
{
    int first = first_seen(m), height = SEEN * ROW;
    for (int n = first; n < m->count && n < first + SEEN; n++)
        draw_line(m, n);
    if (m->count > SEEN) {
        box(158, 12, 159, 11 + height, DARK);
        box(158, 12 + height * first / m->count, 159, 11 + height * (first + SEEN) / m->count, WHITE);
    }
}

static void draw_pin(const struct menu *m)
{
    name_keys(1, !m->count ? "" : pinned(line_at(m->topic, m->line)) ? "UNPIN" : "PIN", "EXIT");
}

static const char *topic_name(int topic, char *room) { return part_of(topics[topic % TOPICS].text, NAME, room); }
static void describe_topic(const struct menu *m)
{
    char room[PART];
    for (int y = help_text(part_of(topics[m->topic].text, PURPOSE, room), HELP, LIGHT); y < KEY_ROW - HELP_PITCH;)
        y = help_text(" ", y, BLACK);
}

static void draw_topic(const struct menu *m)
{
    char before[NAME_LETTERS], here[NAME_LETTERS], after[NAME_LETTERS];
    topic_name(m->topic + TOPICS - 1, before), topic_name(m->topic, here), topic_name(m->topic + 1, after);
    int width = 6 * length(here), x = 80 - width / 2, left = 2 + 6 * length(before) + 8, right = 158 - 6 * length(after) - 8 - width;
    x = x < left ? left : x > right ? right : x;              /* the names beside it are long */
    box(0, 0, 159, KEY_ROW - 1, BLACK);
    write_small(before, 2, 1, GRAY);
    write_small(after, 158 - 6 * length(after), 1, GRAY);
    box(x - 4, 0, x + width + 3, 10, WHITE);
    write(here, x, 1, &small, BLACK, WHITE);
    box(0, 11, 159, 11, GRAY);
    draw_lines(m);
    if (m->count)
        draw_help(marked_line(m), 0);
    else
        write_large("Nothing pinned yet", 8, 40, GRAY), describe_topic(m);
    draw_pin(m);
}

static void draw_choice_of_topic(const struct menu *m, int n)
{
    char name[NAME_LETTERS];
    int x = n / SEEN * 82, y = 12 + n % SEEN * ROW, marked = n == m->topic, end = x + 4 + 8 * length(topic_name(n, name));
    unsigned paper = marked ? WHITE : BLACK;
    box(x, y, x + 3, y + ROW - 1, paper);
    write(name, x + 4, y, &large, marked ? BLACK : WHITE, paper);
    box(end, y, x + 77, y + ROW - 1, paper);
}

static void draw_topics(const struct menu *m)
{
    char room[16];
    version_name(0, 0, room);
    box(0, 0, 159, KEY_ROW - 1, BLACK);
    write_small("Menu", 2, 1, WHITE);
    write_small(room, 158 - 6 * length(room), 1, GRAY);
    box(0, 11, 159, 11, GRAY);
    for (int n = 0; n < TOPICS; n++)
        draw_choice_of_topic(m, n);
    describe_topic(m);
    name_keys(0, "OPEN", "EXIT");
}

static void change(const struct menu *m, int clicks)
{
    struct setting s = setting_of(marked_line(m));
    char room[16];
    int n = s.now(s.which), count = s.last + 1;
    for (int d = m->digit; d > 1; d--)
        clicks *= 10;
    if (count < 3 || s.name(s.which, s.last, room) == room) {                 /* switches and numbers have two ends */
        n = limited(n + clicks, s.last);
    } else {                                                  /* names go round */
        n = (n + clicks) % count;
        n += n < 0 ? count : 0;
    }
    s.choose(s.which, n);
}

/* The two small knobs are always at the marked setting. The dial goes from one to the next, so its first press only gets it there, where there
 * is something to turn, and the last one lets go again. 1 = the whole screen is something else now. */
static int press(struct menu *m, int dial)
{
    const struct line *line = marked_line(m);
    struct setting s = setting_of(line);
    char room[HELP_LETTERS + 1];
    int number = s.last > 1 && s.name(s.which, s.last, room) == room, was_editing = m->editing;
    if (!line->page && obstacle(line))
        return 0;                                             /* it says so */
    if (dial && number && !was_editing) {
        m->editing = 1;
        m->digit = line->first;
        return 0;
    }
    if (line->digits)
        m->digit = m->digit % (int)line->digits + 1;
    m->editing = was_editing && line->digits && m->digit != (int)line->first;
    if (line->page == MESSAGE_PAGE)
        return open_message(s.which);
    if (line->page)
        return line->page == SWEEP_PAGE ? swr_page() : show_version(), 1;
    if (s.last == 1)
        s.choose(s.which, !s.now(s.which));
    else if (!number)
        return choose_from_list(line, 0), 1;
    return 0;
}

/* The page of all topics. 1 = close the menu. */
static int choose_topic(struct menu *m, enum action action, int clicks)
{
    int was = m->topic;
    if (clicks)
        open_topic(m, ((was + clicks) % TOPICS + TOPICS) % TOPICS, 0);
    if (action == RIGHT || action == CLOSE)
        return 1;
    if (action == LEFT || action >= PRESS) {
        open_topic(m, m->topic, 1);
        draw_topic(m);
    } else if (was != m->topic) {
        draw_choice_of_topic(m, was);
        draw_choice_of_topic(m, m->topic);
        describe_topic(m);
    }
    return 0;
}

/* One topic. 1 = close the menu. */
static int use_topic(struct menu *m, enum action action, int steps, int clicks, unsigned *keys)
{
    int topic = m->topic, line = m->line, first = first_seen(m), day = ON_THE_WAY, redraw = 0, others;
    if (m->editing)
        steps += clicks, clicks = 0;
    others = (steps || action >= PRESS) && marked_line(m)->group;
    if (steps && m->count)
        change(m, steps);
    if (clicks && m->count)
        move(m, clicks);
    if (action == CLOSE)
        return 1;
    if (action == RIGHT && !m->editing) {
        open_topic(m, m->topic, 0);
        draw_topics(m);
        return 0;
    }
    if (action == RIGHT) {                                    /* one level up is the line here */
        m->editing = 0;
        m->digit = marked_line(m)->first;
    } else if (action == PREVIOUS || action == NEXT) {
        open_topic(m, m->topic + (action == NEXT ? 1 : -1), 1);
        redraw = 1;
    } else if (action == LEFT && m->count) {
        pin(line_at(m->topic, m->line));
        if (m->topic == FAVORITES) {                          /* it is gone, and the next one is marked */
            open_topic(m, FAVORITES, 1);
            redraw = 1;
        } else {
            draw_pin(m);
        }
    } else if (action >= PRESS && m->count) {
        redraw = press(m, action == PRESS_DIAL);
        if (redraw) {
            clear_screen();
            *keys = keys_at_start();
        }
    } else if (!steps && !clicks) {
        return 0;
    }
    if (day != ON_THE_WAY) {                                  /* Daylight is another one now, and so is all that is there already */
        clear_screen();
        redraw = 1;
    }
    if (redraw || topic != m->topic) {
        draw_topic(m);
        return 0;
    }
    if (!m->count)                                            /* no favorites: there is nothing to change */
        return 0;
    if (first != first_seen(m) || others) {
        draw_lines(m);
    } else {
        if (line != m->line)
            draw_line(m, line);
        draw_line(m, m->line);
    }
    draw_help(marked_line(m), line != m->line);
    if (line != m->line)
        draw_pin(m);
    return 0;
}

void system_menu(void)                                        /* replaces stock's. Its caller draws the main screen */
{
    unsigned keys = keys_at_start();
    struct menu m;
    check();
    m.filter_mode = OUR_BYTES[0];
    m.news = 0;
    open_topic(&m, PLACE->topic, PLACE->inside);
    clear_screen();
    if (m.inside)
        draw_topic(&m);
    else
        draw_topics(&m);
    for (int done = 0; !done;) {
        enum action action = key(&keys);                      /* first, so that the clicks before it count */
        int steps = turned(0) + turned(1), clicks = turned(2);
        if (m.inside)
            done = use_topic(&m, action, steps, clicks, &keys);
        else
            done = choose_topic(&m, action, steps + clicks);
        if (action || steps || clicks)
            m.news = 1, m.since = TICKS;
        else if (m.news && TICKS - m.since > SOON && !ON_AIR) /* the processor stands still while the flash is written */
            keep_ours(), m.news = 0;
    }
    use_choices(&m);
    keep_ours();
    BUILT_KNOWN = 0;
    clear_screen();
}

/* ---- the first start ---- */

/* Refit cannot know where it is, and a menu with 90 lines does not tell anybody that it could. So it asks once, when the main screen is there and the
 * main unit has answered. EXIT leaves everything as in stock. */
int is_set_up(void);                                          /* license-head */
void country_is_set(void);

void first_start(void)                                        /* power-head, every pass of the main loop */
{
    if (is_set_up())
        return;
    if (choose_from_list(&lines[COUNTRY], "Marks where you may send."))
        choose_from_list(&lines[LICENSE], 0);
    country_is_set();
    keep_ours();
    clear_screen();
    main_screen();
}

/* ---- User define ---- */

static void define(int which)
{
    if (choose_from_list(&lines[which < DEFINE_AFTER_FUNC ? KNOB + which - 1 : F_PRE + which - DEFINE_AFTER_FUNC], 0))
        keep_ours();
    clear_screen();
    if (FUNC)
        func_key(1);                                          /* it is used up. Its light was on until here */
}

int define_choice(int which)                                  /* FUNC, then a knob or button held */
{
    define(which);
    main_screen();
    return 0;
}

void define_knob(void) { define(1); }                         /* the filter knob held a second time: replaces stock's menu; its caller draws, too */

/* ---- what a button does, if it needs the patches behind button-head ---- */

int stock_split(int) AT(0x0800a855);                          /* 1 = the other way */
void draw_what_changed(void) AT(0x0800c171);
int low_and_back(void);                                       /* milliwatt-head */

static int flip(const struct setting *s, const char *title)   /* what changes the whole screen */
{
    int on = !s->now(s->which);
    s->choose(s->which, on);
    clear_screen();
    main_screen();
    draw_what_changed();                                      /* now, because the filter icon would come over the popup */
    return brief_popup(title, on ? "ON" : "OFF");
}

int later_one(int does)
{
    if (does == HELD_CW_FOCUS)
        return flip(&cw_view, "CW FOCUS");
    if (does == HELD_DAYLIGHT)
        return flip(&daylight, "DAYLIGHT");
    if (does == HELD_LOW_POWER)
        return low_and_back();
    if (does == HELD_SPLIT) {
        stock_split(1);
        draw_what_changed();
        return brief_popup("SPLIT", field_now(SPLIT_ON) ? "ON" : "OFF");
    }
    PLACE->topic = FAVORITES;
    PLACE->inside = 1;
    system_menu();
    main_screen();
    return 0;
}
#pragma clang attribute pop
