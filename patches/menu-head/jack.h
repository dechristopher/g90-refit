/* CW, "Jack Test": what a key in the jack on the side of the head does. jack-head has the pins (sidejack.h); here they are only looked at.
 *
 * It looks every few us, so it sees how a contact bounces, which the keyer does not: that one looks once a ms, and has Key Debounce.
 * A contact that closes less than 10 ms after it opened has bounced. Nobody presses that soon.
 *
 * While the page is open, the pins are for a key whatever "Side Jack" says, and nothing goes to the main unit. If it says CAT, they become
 * the CAT port again after that. A key that is still down then would short what the radio talks with, so better unplug it first. */
#include "../sidejack.h"

#define TICKS (*(const volatile unsigned *)0x200055d4)        /* of half a ms */
enum { CONTACT_Y = 48, CONTACT_PITCH = 25, WARNING_Y = 100, BOUNCE = 10 * TICK_IS_HALF_A_MS, REDRAW = 50 * TICK_IS_HALF_A_MS };

static int help_text(const char *s, int y, unsigned ink);
static void name_keys(int turning, const char *left, const char *right);

struct contact { int closed, presses, bounces; unsigned opened; };

static int watch(struct contact *c, unsigned now)             /* 1 = there is something new */
{
    if (c->closed == (int)now)
        return 0;
    c->closed = (int)now;
    if (!now)
        c->opened = TICKS;
    else if (c->presses && TICKS - c->opened < BOUNCE)
        c->bounces += c->bounces < 9999;
    else
        c->presses += c->presses < 999;
    return 1;
}

static void draw_contact(const struct contact *c, int which)
{
    char room[32];
    int y = CONTACT_Y + which * CONTACT_PITCH;
    format(room, "Contact %d", which + 1);
    write(room, 3, y, &large, WHITE, BLACK);
    box(92, y, 156, y + 13, c->closed ? GREEN : BLACK);
    write(c->closed ? "CLOSED" : "open", 100, y, &large, c->closed ? BLACK : GRAY, c->closed ? GREEN : BLACK);
    format(room, "%d press%s, %d bounce%s   ", c->presses, c->presses == 1 ? "" : "es", c->bounces, c->bounces == 1 ? "" : "s");
    room[HELP_LETTERS] = 0;
    write(room, 3, y + 15, &small, LIGHT, BLACK);
}

static int test_side_jack(int which)
{
    struct contact contacts[2] = {{0, 0, 0, 0}, {0, 0, 0, 0}};
    unsigned keys = keys_at_start(), drawn = TICKS - REDRAW;
    int fresh = 3, warned = 0, for_cat = side_jack.now(0) == FOR_CAT;
    (void)which;
    JACK->testing = 1;
    clear_screen();
    write("Side Jack Test", 3, 0, &large, WHITE, BLACK);
    box(0, 15, 159, 15, GRAY);
    help_text("Plug in your key and press\nit. Nothing is sent, and\nCAT is off on this page.", 18, LIGHT);
    if (for_cat)
        help_text("Unplug it before you EXIT.", WARNING_Y, LIGHT);
    name_keys(0, "", "EXIT");
    for (;;) {
        unsigned now = JACK_CLOSED;
        for (int i = 0; i < 2; i++)
            fresh |= watch(&contacts[i], now >> i & 1) << i;
        if (fresh && TICKS - drawn >= REDRAW) {               /* in between it only looks, so that it does not miss much */
            drawn = TICKS;
            for (int i = 0; i < 2; i++)
                if (fresh >> i & 1)
                    draw_contact(&contacts[i], i);
            fresh = 0;
        }
        enum action action = key(&keys);
        no_steps();
        if (action != RIGHT && action != CLOSE)
            continue;
        if (!now || !for_cat)
            break;
        if (!warned)
            help_text("First unplug the key.     ", WARNING_Y, AMBER);
        warned = 1;
    }
    JACK->testing = 0;
    return 1;
}

static int jack_now(int which) { return (void)which, 0; }
static void choose_jack(int which, int n) { (void)which, (void)n; }
static const char *jack_name(int which, int n, char *room) { return (void)which, (void)n, format(room, "Open"), room; }
static const struct setting jack_test = {0, 0, jack_now, choose_jack, jack_name, 0};
