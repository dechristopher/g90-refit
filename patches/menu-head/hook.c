/* The menus, head unit V1.81. They replace stock's, which show one setting at a time.
 *
 * The system menu (hold FUNC) has pages with several lines, and the names of all pages above them. PREV and NEXT turn the page, the
 * filter knob and the volume knob choose a line, on through all pages. The dial changes it. A press of any knob goes on to the next
 * digit of a number, flips a switch, or lists all choices that there are. SAVE, EXIT and FUNC are what they were.
 *
 * FUNC, then a knob or button held, or the filter knob held a second time: the list for that one, User define 1 to 7. */
#include "../define.h"
#include "../menu.h"
#include "../version.h"

/* ---- stock ---- */

#define KEYS (*(volatile unsigned *)0x200081f0)               /* that are down now */
#define PAGE (*(int *)0x20008864)                             /* the line shown last, of all pages. 0 after power-on; keyer-head makes room here */
#define REGION (*(unsigned *)0x20007fdc)
#define MAIN_VERSION (*(const volatile unsigned *)0x2000567c >> 16)           /* in every frame */
#define BUILD_KNOWN (*(unsigned char *)0x200080e4)            /* the Version page has asked the main unit for its text */

#define turned ((int (*)(int))0x08012ea5)                     /* steps of a knob since the last call: 0 volume, 1 filter, 2 dial */
#define reload ((void (*)(void))0x0800fd59)                   /* what the menus save, 39 words at 0x20007fd8 */
#define check ((void (*)(void))0x08010d41)                    /* puts back what is out of its range */
#define save ((void (*)(void))0x0800fd6d)
#define backlight ((void (*)(int))0x08013131)
#define func_key ((int (*)(int))0x0800b111)                   /* 1 = toggle FUNC */
#define main_screen ((void (*)(void))0x0800bcc1)
#define version_page ((void (*)(const char *))0x080106b1)
#define format ((int (*)(char *, const char *, ...))0x0801baed)

#define clear_screen ((void (*)(void))0x0801720d)
#define set_font ((void (*)(const void *))0x080153c5)
#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */
#define set_background ((void (*)(unsigned))0x080153dd)
#define fill ((void (*)(int, int, int, int))0x080161ed)       /* x0, y0, x1, y1 */
#define print ((void (*)(const char *, int, int))0x08016d95)
struct font { const void *address; int width, height; };
static const struct font small = {(const void *)0x08022e34, 6, 8}, large = {(const void *)0x080210ac, 8, 14};
enum { WHITE = 0xffffff, BLACK = 0, GREEN = 0x00ff00, GRAY = 0x909090, DARK = 0x505050 };
enum { KEY_ROW = 112 };                                       /* what the keys below the screen do */

static int length(const char *s)
{
    int n = 0;
    while (s[n])
        n++;
    return n;
}
static void box(int x0, int y0, int x1, int y1, unsigned colour)
{
    set_colour(colour);
    if (x0 <= x1 && y0 <= y1)
        fill(x0, y0, x1, y1);
}
static void write(const char *s, int x, int y, const struct font *f, unsigned ink, unsigned paper)
{
    set_font(f->address);
    set_colour(ink);
    set_background(paper);
    print(s, x, y);
}

static void show_sample(const struct setting *s, int y)
{
    set_background(BLACK);
    if (s->sample)
        s->sample(y);
}

/* ---- stock's settings ---- */

static const char *const bands[] = {"HAM", "Full"};
static const struct word {
    int *value;
    short low;
    signed char every;                                        /* in stock's tables a name is followed by two other words */
    const char *const *names;                                 /* 0 = a number */
    const char *unit;
    void (*apply)(int);
} words[] = {
    {(int *)0x20007fe0, 0, 3, (const char *const *)0x080204cc, 0, 0},
    {(int *)0x20007fe4, 0, 3, (const char *const *)0x08020490, 0, 0},
    {(int *)0x20007fe8, 0, 3, (const char *const *)0x08020454, 0, 0},
    {(int *)0x2000800c, 10, 0, 0, " %", backlight},
    {(int *)0x20008014, 0, 0, 0, "", 0},
    {(int *)0x20008010, 0, 0, 0, "", 0},
    {(int *)0x20008068, -1000, 0, 0, " Hz", 0},
    {(int *)0x2000806c, 0, 1, bands, 0, 0},
};
enum { UP_DOWN, F1, F2, BACKLIGHT, AUX_IN, AUX_OUT, RCLK, BANDS };

static int word_now(int which) { return *words[which].value - words[which].low; }
static void choose_word(int which, int n)
{
    *words[which].value = n + words[which].low;
    if (words[which].apply)
        words[which].apply(*words[which].value);
}
static const char *number(int which, int n, int digits, char *room)           /* with zeros in front if there are fewer */
{
    static const char formats[][9] = {"%s%d%s", "%s%02d%s", "%s%03d%s"};
    n += words[which].low;
    format(room, formats[digits - 1], n < 0 ? "-" : "", n < 0 ? -n : n, words[which].unit);
    return room;
}
static const char *word_name(int which, int n, char *room)
{
    const struct word *w = &words[which];
    return w->names ? w->names[n * w->every] : number(which, n, 1, room);
}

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

/* ---- pages ---- */

#define WORD(which, last) [which] = {which, last, word_now, choose_word, word_name, 0}
static const struct setting stock[] = {WORD(UP_DOWN, 2), WORD(F1, 4), WORD(F2, 4), WORD(BACKLIGHT, 90), WORD(AUX_IN, 15), WORD(AUX_OUT, 15),
                                       WORD(RCLK, 2000), WORD(BANDS, 1)};
static const struct setting version = {0, 0, version_now, choose_version, version_name, 0};
extern const struct setting filter_mode, key_debounce, battery_type, scope_colours, text_colour, sidetone_sound, clean_tx, power_on, power_off, on_off_beep, fast_dial, license,
    noise_reduction, automatic_notch, vfo_scroll;
void mode_chosen(int);                                        /* filter-head: makes the filters fit a new mode */

static const struct line {
    const char *name;                                         /* with the longest value 18 letters, 7 lines a page, or 6 with colours to see */
    const struct setting *setting;
    unsigned char digits, first;                              /* of a number: how many a press goes through, and the one to begin with */
    const char *title;                                        /* of its list, if it is not the name */
} radio[] = {{"Filter Mode", &filter_mode, 0, 0, 0},
             {"Fast Dial", &fast_dial, 0, 0, 0},
             {"Key Debounce", &key_debounce, 0, 0, 0},
             {"Battery", &battery_type, 0, 0, 0},
             {"Band Stack", &stock[BANDS], 0, 0, 0},
             {"RCLK Tune", &stock[RCLK], 3, 1, 0},
             {"Version", &version, 0, 0, 0}},
  screen[] = {{"Backlight", &stock[BACKLIGHT], 2, 2, 0},
              {"VFO Scroll", &vfo_scroll, 0, 0, 0},
              {"Scope", &scope_colours, 0, 0, 0},
              {"Decoder", &text_colour, 0, 0, 0},
              {"Power On", &power_on, 0, 0, 0},
              {"Power Off", &power_off, 0, 0, 0}},
  audio[] = {{"AUX IN Volume", &stock[AUX_IN], 0, 0, 0},
             {"AUX OUT Volume", &stock[AUX_OUT], 0, 0, 0},
             {"ON/OFF Beep", &on_off_beep, 0, 0, 0},
             {"Sidetone", &sidetone_sound, 0, 0, 0},
             {"Digital NR", &noise_reduction, 0, 0, 0},
             {"Auto Notch", &automatic_notch, 0, 0, 0}},
  handle[] = {{"Up Down", &stock[UP_DOWN], 0, 0, 0}, {"F1", &stock[F1], 0, 0, 0}, {"F2", &stock[F2], 0, 0, 0}, {"Clean TX", &clean_tx, 0, 0, 0},
              {"License", &license, 0, 0, 0}},
  user[] = {{"KNOB", &knob_settings[0], 0, 0, "User define: KNOB"},
            {"VOL", &knob_settings[1], 0, 0, "User define 2: VOL"},
            {"MW", &button_settings[0], 0, 0, "User define 3: MW"},
            {"A/B", &button_settings[1], 0, 0, "User define 4: A/B"},
            {"PRE", &button_settings[2], 0, 0, "User define 5: PRE"},
            {"CMP", &button_settings[3], 0, 0, "User define 6: CMP"},
            {"NB", &button_settings[4], 0, 0, "User define 7: NB"}};

#define PAGE_OF(name, lines, colours) {name, lines, sizeof lines / sizeof *lines, colours}
static const struct page {
    const char *name;
    const struct line *lines;
    int count, colours;                                       /* 1: with a sample of them below the lines, which are closer together then */
} pages[] = {PAGE_OF("Radio", radio, 0), PAGE_OF("Screen", screen, 1), PAGE_OF("Audio", audio, 0), PAGE_OF("Mic", handle, 0),
             PAGE_OF("User", user, 0)};
enum { PAGES = sizeof pages / sizeof *pages };

/* ---- keys ---- */

enum action { NOTHING, PREVIOUS, NEXT, SAVE, EXIT, PRESS };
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
        {0x14, PREVIOUS}, {0x48, PREVIOUS}, {0x22, NEXT}, {0x88, NEXT}, {0x12, SAVE}, {0x24, EXIT}, {0x21, EXIT},             /* BAND, FUNC */
        {0x200, EXIT}, {0x101, PRESS}, {0x102, PRESS}, {0x104, PRESS}};
    unsigned was = *before, now = KEYS;
    *before = now ? now | (was & OPENED_WITH) : 0;
    if (!now && was && !(was & OPENED_WITH))
        for (unsigned i = 0; i < sizeof actions / sizeof *actions; i++)
            if ((was & actions[i].key) == actions[i].key)
                return actions[i].action;
    return NOTHING;
}

static void name_keys(int turning, const char *yes, const char *no)
{
    box(0, KEY_ROW, 159, 127, BLACK);
    if (turning) {
        write("PREV", 0, KEY_ROW, &large, WHITE, BLACK);
        write("NEXT", 128, KEY_ROW, &large, WHITE, BLACK);
    }
    write(yes, 58 - 4 * length(yes), KEY_ROW, &large, WHITE, BLACK);          /* where stock has SAVE and EXIT */
    write(no, 102 - 4 * length(no), KEY_ROW, &large, WHITE, BLACK);
}

/* ---- the list of all choices ---- */

/* Up to six in one column, in large letters. More go into two columns in small ones, down the first and on in the second. If there are too
 * many for two, the columns move on by one when the next choice is out of sight, and the line below the title becomes a scroll bar. */
struct list {
    const struct setting *setting;
    int was, at;                                              /* the choice so far, which is green, and the one that is marked */
    int rows, columns, seen, left;                            /* columns: in all, on the screen, and the first one there */
};
enum { LIST_TOP = 20, ROWS = 7 };

static void draw_choice(const struct list *l, int n)
{
    int column = n / l->rows - l->left, wide = l->seen == 1, pitch = wide ? 15 : 13, x = 82 * column, y = LIST_TOP + n % l->rows * pitch;
    int marked = n == l->at, right = wide || column ? 159 : 80, start = x + (wide ? 8 : 2 - column);        /* 13 letters fit */
    const struct font *f = wide ? &large : &small;
    unsigned ink = n == l->was ? GREEN : WHITE, paper = BLACK;
    char room[16] = "";
    const char *name = n <= l->setting->last ? l->setting->name(l->setting->which, n, room) : room;
    if (marked)
        paper = ink, ink = BLACK;
    int top = wide ? y : y + 2, bottom = wide ? y + 13 : y + 11, end = start + f->width * length(name);
    box(x, y, right, top - 1, paper);
    box(x, top, start - 1, bottom, paper);
    box(end, top, right, bottom, paper);
    box(start, top + f->height, end - 1, bottom, paper);
    write(name, start, top, f, ink, paper);
}

static void draw_list(const struct list *l)
{
    box(0, 16, 159, 16, l->columns > l->seen ? DARK : GRAY);
    if (l->columns > l->seen)
        box(160 * l->left / l->columns, 15, 160 * (l->left + l->seen) / l->columns - 1, 16, WHITE);
    for (int n = l->left * l->rows; n < (l->left + l->seen) * l->rows; n++)
        draw_choice(l, n);                                    /* empty ones, too */
    show_sample(l->setting, LIST_TOP + 13 * l->rows + 5);     /* so 10 choices at most with a sample */
}

static int choose_from_list(const struct line *line, const char *yes, const char *no)        /* 0 = it stays what it was */
{
    const struct setting *s = line->setting;
    struct list l = {s, s->now(s->which), 0, 0, 1, 1, 0};
    int count = s->last + 1;
    unsigned keys = keys_at_start();
    l.at = l.was;
    l.rows = count;
    if (count > 6) {
        l.rows = count > 2 * ROWS ? ROWS : (count + 1) / 2;
        l.columns = (count + l.rows - 1) / l.rows;
        l.seen = 2;
    }
    clear_screen();
    write(line->title ? line->title : line->name, 3, 0, &large, WHITE, BLACK);
    name_keys(0, yes, no);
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
            show_sample(s, LIST_TOP + 13 * l.rows + 5);
        }
        drawn = l.at;
        enum action action = key(&keys);                      /* first, so that the clicks before it count */
        l.at = (l.at + turned(0) + turned(1) + turned(2)) % count;
        if (l.at < 0)
            l.at += count;
        if (action == SAVE || action == PRESS || action == EXIT) {
            int to = action == EXIT ? l.was : l.at;
            if (to != s->now(s->which))
                s->choose(s->which, to);
            return action != EXIT;
        }
        if (l.at != drawn && s->sample)
            s->choose(s->which, l.at);                        /* already now, to show it */
    }
}

/* ---- the system menu ---- */

struct menu {
    const struct page *page;
    int line, digit;                                          /* digit: that the dial changes, 1 = the last one. 0 = none */
};

static void go_to(struct menu *m, int at)                     /* a line, counted through all pages */
{
    int all = 0;
    for (int i = 0; i < PAGES; i++)
        all += pages[i].count;
    at %= all;
    if (at < 0)
        at += all;
    PAGE = at;
    for (m->page = pages; at >= m->page->count; m->page++)
        at -= m->page->count;
    m->line = at;
    m->digit = m->page->lines[at].first;
}

static void turn_page(struct menu *m, int by)                 /* to its first line */
{
    int to = (int)(m->page - pages) + by, first = 0;
    to = to < 0 ? PAGES - 1 : to == PAGES ? 0 : to;
    for (int i = 0; i < to; i++)
        first += pages[i].count;
    go_to(m, first);
}

static void draw_line(const struct menu *m, int n)
{
    const struct line *line = &m->page->lines[n];
    const struct setting *s = line->setting;
    int full = m->page->count > 6 || m->page->colours, pitch = full ? 14 : 15, y = (full ? 12 : 16) + n * pitch, marked = n == m->line;
    int digit = marked ? m->digit : 0;
    char room[16];
    const char *value = digit ? number(s->which, s->now(s->which), digit, room) : s->name(s->which, s->now(s->which), room);
    int end = 4 + 8 * length(line->name), start = 156 - 8 * length(value);
    unsigned paper = marked ? WHITE : BLACK;
    box(0, y, 3, y + 13, paper);
    write(line->name, 4, y, &large, marked ? BLACK : WHITE, paper);
    box(end, y, start - 1, y + 13, paper);
    write(value, start, y, &large, marked ? BLACK : GREEN, paper);
    box(156, y, 159, y + 13, paper);
    box(0, y + 14, 159, y + pitch - 1, paper);
    if (digit) {                                              /* stock's cursor: the digit is the other way round */
        char one[2] = {value[length(value) - length(words[s->which].unit) - digit], 0};
        write(one, start + 8 * (length(value) - length(words[s->which].unit) - digit), y, &large, WHITE, BLACK);
    }
}

static void draw_sample(const struct menu *m, int new_line)
{
    const struct setting *s = m->page->lines[m->line].setting;
    if (new_line && m->page->colours)
        box(0, 12 + 14 * m->page->count, 159, KEY_ROW - 1, BLACK);
    show_sample(s, 98);                                       /* a little away from the lines, and from the keys */
}

static void draw_page(const struct menu *m)
{
    int letters = 0, x = 2;
    for (int i = 0; i < PAGES; i++)
        letters += length(pages[i].name);
    box(0, 0, 159, KEY_ROW - 1, BLACK);
    for (int i = 0; i < PAGES; i++) {
        const char *name = pages[i].name;
        int here = &pages[i] == m->page, end = x + 6 * length(name);
        if (here)
            box(x - 2, 0, end + 1, 10, WHITE);
        write(name, x, 1, &small, here ? BLACK : GRAY, here ? WHITE : BLACK);
        x = end + (156 - 6 * letters) / (PAGES - 1);
    }
    box(0, 11, 159, 11, GRAY);
    for (int n = 0; n < m->page->count; n++)
        draw_line(m, n);
    draw_sample(m, 0);
}

static void show_version(void)                                /* stock's page. Asks the main unit for its text, letter by letter, once */
{
    static const char regions[][6] = {"CHN", "JP", "ASIA", "EU", "NA", "OTHER"};
    clear_screen();
    write("BACK", 86, KEY_ROW, &large, WHITE, BLACK);
    version_page("Version:");
    if (REGION < sizeof regions / sizeof *regions)
        write(regions[REGION], 0, 100, &small, WHITE, BLACK);
    for (unsigned keys = keys_at_start(); key(&keys) == NOTHING;)
        no_steps();
}

static int limited(int n, int last) { return n < 0 ? 0 : n > last ? last : n; }

static void change(const struct menu *m, int clicks)
{
    const struct line *line = &m->page->lines[m->line];
    const struct setting *s = line->setting;
    char room[16];
    int n = s->now(s->which), count = s->last + 1;
    for (int d = m->digit; d > 1; d--)
        clicks *= 10;
    if (count < 3 || s->name(s->which, s->last, room) == room) {               /* switches and numbers have two ends */
        n = limited(n + clicks, s->last);
    } else {                                                  /* names go round */
        n = (n + clicks) % count;
        n += n < 0 ? count : 0;
    }
    s->choose(s->which, n);
}

static int press(struct menu *m)                              /* 1 = the whole screen is something else now */
{
    const struct line *line = &m->page->lines[m->line];
    const struct setting *s = line->setting;
    char room[16];
    if (!s->last) {
        show_version();
        return 1;
    }
    if (line->digits)
        m->digit = m->digit % line->digits + 1;
    else if (s->last == 1)
        s->choose(s->which, !s->now(s->which));
    else if (s->name(s->which, s->last, room) != room)
        return choose_from_list(line, "OK", "BACK"), 1;
    return 0;
}

void system_menu(void)                                        /* replaces stock's. Its caller draws the main screen */
{
    unsigned ours = *(unsigned *)OUR_BYTES, keys = keys_at_start();
    const struct more more = *MORE;
    struct menu m;
    reload();
    check();
    go_to(&m, PAGE);
    clear_screen();
    name_keys(1, "SAVE", "EXIT");
    draw_page(&m);
    for (;;) {
        const struct page *page = m.page;
        enum action action = key(&keys);                      /* first, so that the clicks before it count */
        int line = m.line, lines = turned(0) + turned(1), clicks = turned(2), redraw = 0;
        if (lines)
            go_to(&m, PAGE + lines);
        else if (clicks)
            change(&m, clicks);
        if (action == SAVE || action == EXIT) {
            if (action == SAVE)
                save();
            else
                *(unsigned *)OUR_BYTES = ours, *MORE = more;
            if ((OUR_BYTES[0] ^ ours) & 3)                    /* the filter mode, see menu.h */
                mode_chosen(0);
            break;
        }
        if (action == PREVIOUS || action == NEXT)
            turn_page(&m, action == NEXT ? 1 : -1);
        else if (action == PRESS)
            redraw = press(&m);
        else if (!lines && !clicks)
            continue;
        if (redraw) {
            clear_screen();
            name_keys(1, "SAVE", "EXIT");
            keys = keys_at_start();
        }
        if (redraw || page != m.page) {
            draw_page(&m);
            continue;
        }
        if (line != m.line)
            draw_line(&m, line);
        draw_line(&m, m.line);
        draw_sample(&m, line != m.line);
    }
    reload();                                                 /* what has been saved, now or before */
    check();
    backlight(*words[BACKLIGHT].value);
    BUILD_KNOWN = 0;
    clear_screen();
}

/* ---- User define ---- */

static void define(int which)
{
    if (choose_from_list(&user[which - 1], "SAVE", "EXIT"))
        save();
    clear_screen();
}

int define_choice(int which)                                  /* FUNC, then a knob or button held */
{
    func_key(1);                                              /* it is used up */
    define(which);
    main_screen();
    return 0;
}

void define_knob(void) { define(1); }                         /* the filter knob held a second time: replaces stock's menu; its caller draws, too */
