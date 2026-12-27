/* System, "Side Jack": what a key in the jack on the side of the head does. The jack is stock's CAT port, and the way in for new firmware. Its two
 * contacts go to the processor, PC10 where the radio talks and PC11 where it listens, each with 100 ohms and a little filter in between, as
 * in the key jack on the back of the main unit. So a key fits, if the port gives them up.
 *
 * This page is only for looking. It makes both contacts inputs with a pull-up, by a function that stock has and never uses, and the CAT port deaf,
 * so that a contact that chatters does not look like a command. When it closes, all is as before. A key that is still down then would short what
 * the radio talks with, so it does not close until both contacts are open. */

#define CONTACTS (~*(const volatile unsigned *)0x40011008)    /* a closed one connects the pin to ground */
#define jack_pins ((void (*)(int))0x0801315d)                 /* 1 = two inputs, 0 = the CAT port */
#define CAT ((volatile unsigned short *)0x40004800)           /* USART3: state, data at +4, control at +12 */
#define TICKS (*(const volatile unsigned *)0x200055d4)        /* ms */
enum { FIRST_CONTACT = 10, CAT_LISTENS = 0x24, CONTACT_Y = 48, CONTACT_PITCH = 25, WARNING_Y = 100 };        /* its receiver, and the interrupt */

static int help_text(const char *s, int y, unsigned ink);
static void name_keys(int turning, const char *left, const char *right);

struct contact { int closed, times; unsigned since, ms; };    /* ms: how long it was closed the last time */

static int watch(struct contact *c, unsigned now)             /* 1 = there is something new */
{
    if (c->closed == (int)now)
        return 0;
    c->closed = (int)now;
    if (now) {
        c->since = TICKS;
        c->times += c->times < 999;
    } else {
        c->ms = TICKS - c->since;
        c->ms = c->ms > 9999 ? 9999 : c->ms;
    }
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
    format(room, !c->times ? " " : c->ms ? "Closed: %d. Last: %d ms   " : "Closed: %d", c->times, c->ms);
    room[HELP_LETTERS] = 0;
    write(room, 3, y + 15, &small, LIGHT, BLACK);
}

static int test_side_jack(int which)
{
    struct contact contacts[2] = {{0, 0, 0, 0}, {0, 0, 0, 0}};
    unsigned keys = keys_at_start(), listened = CAT[6], drawn = TICKS - 50;
    int fresh = 3, warned = 0;
    (void)which;
    CAT[6] = (unsigned short)(listened & ~CAT_LISTENS);
    jack_pins(1);
    clear_screen();
    write("Side Jack Test", 3, 0, &large, WHITE, BLACK);
    box(0, 15, 159, 15, GRAY);
    help_text("Plug in your key and press\nit. Nothing is sent, and\nCAT is off on this page.", 18, LIGHT);
    help_text("Unplug it before you EXIT.", WARNING_Y, LIGHT);
    name_keys(0, "", "EXIT");
    for (;;) {
        unsigned now = CONTACTS >> FIRST_CONTACT;
        for (int i = 0; i < 2; i++)
            fresh |= watch(&contacts[i], now >> i & 1) << i;
        if (fresh && TICKS - drawn >= 50) {                   /* in between it only looks, so that it does not miss much */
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
        if (!(now & 3))
            break;
        if (!warned)
            help_text("First unplug the key.     ", WARNING_Y, AMBER);
        warned = 1;
    }
    jack_pins(0);
    (void)CAT[0], (void)CAT[2];                               /* what came in last does not count */
    CAT[6] = (unsigned short)listened;
    return 1;
}

static int jack_now(int which) { return (void)which, 0; }
static void choose_jack(int which, int n) { (void)which, (void)n; }
static const char *jack_name(int which, int n, char *room) { return (void)which, (void)n, format(room, "Test"), room; }
static const struct setting side_jack = {0, 0, jack_now, choose_jack, jack_name, 0};
