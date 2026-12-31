/* How soon the receiver is back after CW, head unit V1.81: BK Delay and RX Delay. qsk.h explains them and how they get to the main unit.
 *
 * Stock calls it QSK Time and keeps it in tenths of a second, 0 to 10, and its main unit makes 50 ms of the 0. So 50 ms is what that choice is
 * called here, and the real 0 is the same with a bit of ours, which an older main unit does not know: 50 ms there. */
#include "../direct.h"
#include "../qsk.h"
#include "../menu.h"

#define SETTINGS ((unsigned char *)0x200057ec)
#define HANG SETTINGS[0x33]
#define TICKS (*(volatile unsigned *)0x200055d4)              /* 2000 a second */
int clamp(int *, int, int, int) AT(0x080117a1);               /* value, change, lowest, highest */
int format(char *, const char *, ...) AT(0x0801baed);
void popup(void *, const char *, const char *, ...) AT(0x08009a55);
#define POPUP_CTX ((void *)0x20000224)

enum { LONGEST = 11 };                                        /* 0, 50, 100, 200 ... 1000 ms */
static int time_now(int which)
{
    int hang = HANG > 10 ? 10 : HANG;
    return (void)which, hang ? hang + 1 : !MORE->real_zero;
}
static void choose_time(int which, int n)
{
    (void)which;
    MORE->real_zero = !n;
    HANG = (unsigned char)(n > 1 ? n - 1 : 0);
}
static const char *time_name(int which, int n, char *room)
{
    (void)which;
    format(room, "%d ms", n > 1 ? 100 * (n - 1) : 50 * n);
    return room;
}
const struct setting break_in_delay = {0, LONGEST, time_now, choose_time, time_name, 0};

/* Replaces the call of clamp() in stock's function for it, which then stores what is shown. */
void turn_break_in_delay(int *shown, int clicks)
{
    int n = time_now(0);
    clamp(&n, clicks, 0, LONGEST);
    if (clicks)                                               /* 0 only shows it */
        choose_time(0, n);
    *shown = HANG;
}
void show_break_in_delay(void)
{
    char room[16];
    popup(POPUP_CTX, "BK DELAY", time_name(0, time_now(0), room));
}

/* Stock's own window for the switch. Its name is QSK there. */
void show_break_in(void *context, const char *title, const char *how, const char *value)
{
    (void)title;
    popup(context, "BREAK-IN", how, value);
}

static int delay_now(int which) { return (void)which, (MORE->rx_delay ? MORE->rx_delay : RX_DELAYS) - 1; }
static void choose_delay(int which, int n) { (void)which, MORE->rx_delay = (unsigned char)((n + 1) % RX_DELAYS & 7); }
static const char *delay_name(int which, int n, char *room) { return (void)which, format(room, "%d ms", rx_delay_ms[n + 1]), room; }
const struct setting rx_delay = {0, RX_DELAYS - 1, delay_now, choose_delay, delay_name, 0};

unsigned stuck_code(void);                                    /* stuck-head */
unsigned quick_word(void)                                     /* timer interrupt, for a frame every 28 ms. 0 = not in this one */
{
    if ((TICKS >> 6) % CONFIG_EVERY != CONFIG_EVERY - 1)      /* 32 ms of every 256, so one or two frames */
        return 0;
    return CONFIG_PART << 24 | stuck_code() | (unsigned)(MORE->real_zero * REAL_ZERO | MORE->rx_delay << RX_DELAY_AT) << CONFIG_AT;
}
