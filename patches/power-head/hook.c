/* Switching on and off, head unit V1.81. Pictures that move, in place of the word BYE and of the logo that just stands there.
 *
 *   off   CRT        the screen is squeezed to a bright line, and that to a dot that fades
 *         Band fade  the stations sink into the noise, the noise and the S-meter follow, and the light goes out
 *   on    CRT        a line opens into the logo
 *         Refit      the logo is put together, letter by letter, then the callsign and the version come
 *         Noise      static that clears, and the logo is in it
 *         Fade in    the light comes up, and the logo is there
 *         any        then the light goes down, and comes up again on the main screen
 *
 * They have the time that stock spends waiting, for the main unit when switching off, and with the logo for about as long. CRT waits
 * until the main unit says that it cuts the supply: the screen collapses together with the sound (power-main).
 * "Power On" and "Power Off" in the system menu choose, and Stock is what stock does. "ON/OFF Beep" has one more choice: "dit dit" is
 * sent when switching off, and nothing when switching on (power-main).
 *
 * The screen cannot be read. So to squeeze it, it is drawn once more, but what goes to the screen is kept in unused memory: a number
 * for the colour of each pixel, and only every other row, because that is what fits. */
#include "../boot.h"
#include "../daylight.h"
#include "../extra.h"
#include "../menu.h"

/* ---- stock ---- */

#define SETTINGS 0x200057ec
#define FLAGS (*(volatile unsigned *)(SETTINGS + 0x24))
#define SWITCH_OFF 0x8000u                                    /* tells the main unit */
#define SIGNAL (*(volatile unsigned char *)0x20005678)        /* of the last frame from the main unit: dBm + 256 */
#define LEVELS ((volatile unsigned short *)0x200056a8)        /* the same: the spectrum */
#define ANSWER (*(volatile unsigned *)0x2000567c)             /* the same: its second word */
#define SWITCHED_OFF 4u
#define NEW_FRAME (*(volatile unsigned char *)0x20000334)
#define SWR_FRAME (*(volatile int *)0x20006d48)               /* 1: draw the frame of the SWR meter too, 0 from then on */
#define RECEIVING (*(volatile unsigned *)0x200075f4)          /* 0 = start, 1 = wait for a frame. With anything else none is taken */
#define TICKS (*(volatile unsigned *)0x200055d4)              /* 2000 a second, so the times for pace() are twice the real ones */
#define KEYS (*(volatile unsigned *)0x200081f0)               /* that are down now */
#define POWER_KEY 0x200
#define BEEP (*(int *)0x20008070)                             /* saved: 0 or 1 */
#define BRIGHTNESS (*(const int *)0x2000800c)                 /* percent */
#define PWM_PERIOD (*(volatile unsigned short *)0x4000082c)
#define PWM_WIDTH (*(volatile unsigned short *)0x40000840)
#define DATA_NOT_COMMAND (*(volatile unsigned *)0x4001080c & 8)       /* the pin that tells the screen */
#define LAST_KEYS (*(volatile unsigned *)0x200071a0)          /* the same, when the start-up or the main loop looked at them last */

#define delay_ms ((void (*)(int))0x0800a465)
#define SCREEN_OFF (*(const volatile unsigned char *)0x200071c9)              /* by a click of POWER. Another key or a knob ends that */
#define leds ((void (*)(void))0x0800c105)                     /* receive and transmit, with every frame */
#define look_at_power ((void (*)(void))0x0800c02d)            /* has it been held for 0.75 s? Then it calls switch_off(), and does not come back */
#define show_bye ((void (*)(void))0x08009979)
#define paint_screen ((void (*)(void))0x0800c171)             /* all that a new frame changes, and what is marked as changed */
#define backlight ((void (*)(int))0x08013131)                 /* percent, 10 to 100 */
#define light ((void (*)(int))0x08013115)                     /* 1 = on, 0 = off */
#define clear_screen ((void (*)(void))0x0801720d)
#define main_loop ((void (*)(void))0x0800d2b9)                /* once */
#define look_at_keys ((void (*)(void))0x080132c1)
#define window ((void (*)(int, int, int, int))0x080118a5)     /* x0, x1, y0, y1 */
#define begin ((void (*)(void))0x08011ab1)                    /* the pixels follow, row by row */
#define pixels ((void (*)(const unsigned short *, int))0x080134f9)
#define repeat ((void (*)(const unsigned short *, int))0x080134ad)            /* one colour so many times */

/* ---- settings ---- */

enum { CRT, OTHER, STOCK, NOISE, FADE };                      /* as saved; 0 if it never was. The last two are for on only */
enum { OFF, ON };
#define SAVED ((struct filter_byte *)OUR_BYTES)
#define DITS 0x80                                             /* in the byte of the battery */

static const unsigned char in_list[] = {CRT, OTHER, NOISE, FADE, STOCK};      /* when switching on. Off is as saved */
enum { ON_CHOICES = sizeof in_list };

static int chosen(int which) { return !which ? SAVED->off == NOISE ? CRT : SAVED->off : MORE->fade ? FADE : SAVED->on; }
static int power_now(int which)
{
    int n = chosen(which), i = 0;
    while (which && in_list[i] != n)
        i++;
    return which ? i : n;
}
static void choose_power(int which, int n)
{
    if (!which) {
        SAVED->off = (unsigned char)(n & 3);
        return;
    }
    MORE->fade = in_list[n] == FADE;                          /* two bits are not enough for it. An older head takes it for CRT */
    SAVED->on = in_list[n] & 3;
}
static const char *power_name(int which, int n, char *room)
{
    static const char names[][ON_CHOICES][10] = {{"CRT", "Band fade", "Stock"}, {"CRT", "Refit", "Noise", "Fade in", "Stock"}};
    return (void)room, names[which][n];
}
const struct setting power_on = {ON, ON_CHOICES - 1, power_now, choose_power, power_name, 0};
const struct setting power_off = {OFF, 2, power_now, choose_power, power_name, 0};

static int beep_now(int which) { return (void)which, BEEP == 1 ? 1 : OUR_BYTES[1] & DITS ? 2 : 0; }
static void choose_beep(int which, int n)
{
    (void)which;
    BEEP = n == 1;                                            /* so an older main unit makes no sound for "dit dit" */
    OUR_BYTES[1] = (unsigned char)((OUR_BYTES[1] & ~DITS) | (n == 2 ? DITS : 0));
}
static const char *beep_name(int which, int n, char *room)
{
    static const char names[][8] = {"Disable", "Enable", "dit dit"};
    return (void)which, (void)room, names[n];
}
const struct setting on_off_beep = {0, 2, beep_now, choose_beep, beep_name, 0};

unsigned beep_bits(void)                                      /* for the main unit; timer interrupt */
{
    return (beep_now(0) == 2 ? DIT_DIT : 0) | (FLAGS & SWITCH_OFF && chosen(OFF) == CRT ? TOGETHER : 0);
}

/* ---- the picture ---- */

enum { WIDTH = 160, HEIGHT = 128, LOW_ROWS = 23, HIGH_ROWS = 45, ALL_ROWS = LOGO_ROWS + NAME_ROWS + DETAIL_ROWS, MOST = 128 };
#define LOW ((unsigned char *)0x20008968)                     /* unused, up to filter-head's. Not cleared at start-up */
#define PICTURE ((struct picture *)0x200097c8)
#define HIGH ((unsigned char *)0x200098c0)                    /* unused, after knob-head's */
#define MORE_ROWS ((unsigned char *)0x20005a5c)               /* stock's waterfall. It is cleared before the main screen is there */
#define COLOURS ((unsigned short *)0x2000b4e0)
#define TINTED ((unsigned short *)0x2000b5e0)                 /* the same, as they are shown now. The stack has 2.3 KB above it */
struct picture {
    int whole, colours, last;                                 /* 1 = every other row of the screen, 0 = those that the start-up screen has */
    int x0, x1, y0, x, y;                                     /* the window, and where the next pixel goes */
    unsigned char command, count, given[4];
};
_Static_assert(LOW_ROWS * WIDTH <= 0x200097c8 - 0x20008968 && sizeof(struct picture) <= 0x200097f0 - 0x200097c8, "cwview-head has the memory after it");
_Static_assert(HIGH_ROWS * WIDTH <= 0x2000b4e0 - 0x200098c0, "then the colours");
_Static_assert(ALL_ROWS - LOW_ROWS - HIGH_ROWS <= 30 && HEIGHT / 2 <= LOW_ROWS + HIGH_ROWS, "they fit");

static unsigned char *row(int n)
{
    int high = n - LOW_ROWS, more = high - HIGH_ROWS;
    return high < 0 ? LOW + n * WIDTH : more < 0 ? HIGH + high * WIDTH : MORE_ROWS + more * WIDTH;
}

static unsigned char *kept(int y)                             /* this row of the screen; 0 if it is empty */
{
    const struct { int top, rows; } parts[] = {{logo_top(), LOGO_ROWS}, {NAME_TOP, is_called() ? NAME_ROWS : 0}, {detail_top(), DETAIL_ROWS}};
    if (PICTURE->whole)
        return row(y / 2);
    for (int i = 0, n = 0; i < 3; n += parts[i++].rows)
        if (y >= parts[i].top && y < parts[i].top + parts[i].rows)
            return row(n + y - parts[i].top);
    return 0;
}

static unsigned short shown(unsigned short colour) { return ON_THE_WAY & TURNED ? by_day(colour) : colour; }

static void keep(int whole)                                   /* from now on nothing goes to the screen */
{
    for (unsigned i = 0; i < sizeof(struct picture); i++)
        ((unsigned char *)PICTURE)[i] = 0;
    PICTURE->whole = whole;
    PICTURE->colours = 1;
    COLOURS[0] = shown(0);
    for (int i = 0; i < (whole ? HEIGHT / 2 : ALL_ROWS); i++)
        for (int x = 0; x < WIDTH; x++)
            row(i)[x] = 0;
    ON_THE_WAY |= KEPT;
}

static int number(struct picture *p, unsigned short colour)
{
    if (COLOURS[p->last] == colour)
        return p->last;
    int i = 0;
    while (i < p->colours && COLOURS[i] != colour)
        i++;
    if (i == MOST)                                            /* the main screen has about 60 */
        return p->last;
    if (i == p->colours)
        COLOURS[p->colours++] = colour;
    return p->last = i;
}

/* What the three functions that send to the screen do meanwhile. */
void keep_bytes(const unsigned char *from, int count)
{
    struct picture *p = PICTURE;
    count &= 0xffff;
    if (!DATA_NOT_COMMAND) {
        p->command = from[0];
        p->count = 0;
        p->x = p->x0;
        p->y = p->y0;
        return;
    }
    while (count--) {
        p->given[p->count++ & 3] = *from++;
        if (p->count != 4)
            continue;
        int first = p->given[0] << 8 | p->given[1];
        if (p->command == 0x2a) {
            p->x0 = first;
            p->x1 = p->given[2] << 8 | p->given[3];
        }
        if (p->command == 0x2b)
            p->y0 = first;
    }
}
static void keep_run(const unsigned short *from, int count, int one)
{
    struct picture *p = PICTURE;
    for (count &= 0xffff; count > 0;) {
        int n = p->x1 - p->x + 1;
        unsigned char *to = (unsigned)p->y >= HEIGHT || (p->whole && p->y & 1) ? 0 : kept(p->y);
        n = n < 1 ? 1 : n > count ? count : n;
        for (int i = 0; to && i < n; i++)
            if ((unsigned)(p->x + i) < WIDTH)
                to[p->x + i] = (unsigned char)number(p, shown(from[one ? 0 : i]));
        from += one ? 0 : n;
        count -= n;
        p->x += n;
        if (p->x > p->x1) {
            p->x = p->x0;
            p->y++;
        }
    }
}
void other_repeat(const unsigned short *from, int count)
{
    if (ON_THE_WAY & KEPT)
        keep_run(from, count, 1);
    else
        send_repeat_by_day(from, count);
}
void other_pixels(const unsigned short *from, int count)
{
    if (ON_THE_WAY & KEPT)
        keep_run(from, count, 0);
    else
        send_pixels_by_day(from, count);
}

/* Entries of those three. Mostly there is nothing to do: then the two instructions this replaced, and back. mask: a shift that leaves
 * the bits that count. */
#define ENTRY(name, mask, back, instead) \
    __attribute__((naked)) void name(void) \
    { \
        __asm__("ldr r3, =0x20008876\n ldrb r3, [r3]\n lsls r3, r3, #" #mask "\n bne 1f\n ldr r3, =0x40013000\n push {r4}\n ldr pc, =" #back "\n" \
                "1: b " #instead "\n .ltorg"); \
    }
_Static_assert(KEPT == 1 && TURNED == 2, "the shifts");
ENTRY(send_bytes, 31, 0x08013461, keep_bytes)
ENTRY(send_repeat, 30, 0x080134b1, other_repeat)
ENTRY(send_pixels, 30, 0x080134fd, other_pixels)

/* ---- drawing it ---- */

static const unsigned short black = 0;

static unsigned pace(unsigned since, int ms)                  /* go on when so much time has passed. Also if the clock should stand still */
{
    for (int i = 0; i < ms && TICKS - since < (unsigned)ms; i++)
        delay_ms(1);
    return TICKS;
}

static void blank(int y0, int y1)
{
    if (y0 > y1)
        return;
    window(0, WIDTH - 1, y0, y1);
    begin();
    repeat(&black, WIDTH * (y1 - y0 + 1));
}

static unsigned next(unsigned random) { return random * 1664525 + 1013904223; }                /* the upper bits are the good ones */

static unsigned short pack(int red, int green, int blue) { return (unsigned short)(red | green << 5 | blue << 11); }           /* 5, 6, 5 bits */

static void tint(int bright, int white)                       /* both of 256: first darker, then towards white */
{
    white = (31 * white + 128) >> 8;                          /* whole steps of red and blue, or grey would be greenish */
    for (int i = 0; i < PICTURE->colours; i++) {
        int c = COLOURS[i], red = (c & 31) * bright >> 8, green = (c >> 5 & 63) * bright >> 8, blue = (c >> 11) * bright >> 8;
        TINTED[i] = pack(red + (31 - red) * white / 31, green + (63 - green) * white / 31, blue + (31 - blue) * white / 31);
    }
}

static void squeeze(int height, int white)                    /* the whole picture, so many rows high */
{
    unsigned short line[WIDTH];
    int y0 = HEIGHT / 2 - height / 2, drawn = -1;
    tint(256, white);
    window(0, WIDTH - 1, y0, y0 + height - 1);
    begin();
    for (int i = 0; i < height; i++) {
        int y = (2 * i + 1) * (HEIGHT / 2) / height;
        if (y != drawn) {
            const unsigned char *from = kept(y);
            for (int x = 0; from && x < WIDTH; x++)
                line[x] = TINTED[from[x]];
            for (int x = 0; !from && x < WIDTH; x++)
                line[x] = TINTED[0];
        }
        drawn = y;
        pixels(line, WIDTH);
    }
}

enum { LINE_TOP = 56, LINE_ROWS = 16 };
static void bright_line(int length, int bright)               /* in the middle, with a glow around it; bright: of 256 */
{
    static const unsigned char glow[][3] = {                  /* red, green, blue, by the square of the distance */
        {255, 255, 255}, {183, 211, 244}, {83, 105, 133}, {52, 71, 95}, {47, 63, 85}, {41, 56, 75}, {37, 50, 67}, {33, 44, 59},
        {29, 39, 53}, {26, 35, 47}, {23, 31, 41}, {20, 28, 37}, {18, 25, 33}, {16, 22, 29}, {14, 19, 26}, {13, 17, 23}, {11, 15, 20},
        {10, 14, 18}, {9, 12, 16}, {8, 11, 14}, {7, 9, 13}, {6, 8, 11}, {5, 7, 10}, {5, 7, 9}};
    enum { FAR = sizeof glow / sizeof *glow };
    unsigned short colour[FAR + 1], line[WIDTH];
    for (int i = 0; i < FAR; i++)
        colour[i] = pack(glow[i][0] * bright >> 11, glow[i][1] * bright >> 10, glow[i][2] * bright >> 11);
    colour[FAR] = 0;
    window(0, WIDTH - 1, LINE_TOP, LINE_TOP + LINE_ROWS - 1);
    begin();
    for (int y = LINE_TOP; y < LINE_TOP + LINE_ROWS; y++) {
        for (int x = 0; x < WIDTH; x++) {                     /* in half pixels */
            int across = 2 * x - (WIDTH - 1), down = 2 * y - (HEIGHT - 1);
            across = (across < 0 ? -across : across) - length;
            int square = ((across > 0 ? across * across : 0) + down * down) >> 2;
            line[x] = colour[square < FAR ? square : FAR];
        }
        pixels(line, WIDTH);
    }
}

/* ---- off ---- */

enum { FRAME = 20, NO_ANSWER = 2200 };                        /* ms. The slowest "dit dit" takes 1.5 s */

/* The words and scales of the main screen, from the middle of the stock function on that draws it: the start of it would clear the
 * waterfall and the scope, which are drawn from memory here. */
__attribute__((naked)) static void draw_labels(void) { __asm__("push {r4, r5, r6, lr}\n ldr pc, =0x0800bd67\n .ltorg"); }

static void crt_off(void)
{
    static const struct { unsigned char height, white; } squeezed[] = {
        {126, 1}, {120, 4}, {112, 11}, {102, 23}, {90, 41}, {75, 64}, {60, 94}, {42, 132}, {23, 177}, {2, 230}};
    static const unsigned char lengths[] = {157, 150, 133, 108, 79, 50, 25, 8, 1};
    unsigned time;
    int before = HEIGHT;
    keep(1);
    draw_labels();
    SWR_FRAME = 1;
    NEW_FRAME = 1;
    paint_screen();
    ON_THE_WAY = 0;                                           /* it has its colours already, and around it the tube is black */
    for (int i = 0; i < NO_ANSWER && !(ANSWER & SWITCHED_OFF); i++)           /* that comes with the cut, or after 1 s from an older main unit */
        delay_ms(1);
    time = TICKS;
    for (unsigned i = 0; i < sizeof squeezed / sizeof *squeezed; i++) {
        int height = squeezed[i].height;
        squeeze(height, squeezed[i].white);
        blank((HEIGHT - before) / 2, (HEIGHT - height) / 2 - 1);
        blank((HEIGHT + height) / 2, (HEIGHT + before) / 2 - 1);
        before = height;
        time = pace(time, FRAME);
    }
    for (unsigned i = 0; i < sizeof lengths; i++) {
        bright_line(lengths[i], 256);
        time = pace(time, FRAME);
    }
    for (int bright = 256; bright > 12; bright = bright * 222 >> 8) {
        bright_line(1, bright);
        time = pace(time, FRAME);
    }
    blank(LINE_TOP, LINE_TOP + LINE_ROWS - 1);
}

static void shine(int n, int of)                              /* n = of: as bright as stock makes it */
{
    PWM_WIDTH = (unsigned short)(PWM_PERIOD * BRIGHTNESS / 125 * n * n / (of * of));
}

static void band_fade(void)
{
    enum { SINKING = 20, DIMMING = 20, STEP = 30, NOTHING = 256 - 127 };       /* frames; ms; dBm */
    unsigned char *levels = LOW;
    unsigned time = TICKS, random = 1;
    int signal = SIGNAL;
    RECEIVING = 2;                                            /* the main unit still sends what it heard last */
    for (int x = 0; x < WIDTH; x++)
        levels[x] = (unsigned char)LEVELS[x];
    for (int n = 1; n <= SINKING; n++) {
        for (int x = 0; x < WIDTH; x++) {
            random = next(random);
            int level = levels[x] * (SINKING - n) / SINKING;
            level += level ? (int)(random >> 30) - 1 : 0;     /* noise is never the same twice */
            LEVELS[x] = (unsigned short)(level > 0 ? level : 0);
        }
        signal = signal - 6 > NOTHING ? signal - 6 : signal < NOTHING ? signal : NOTHING;
        SIGNAL = (unsigned char)signal;
        NEW_FRAME = 1;
        paint_screen();
        time = pace(time, STEP);
    }
    for (int n = DIMMING - 1; n >= 0; n--) {
        shine(n, DIMMING);
        time = pace(time, STEP / 2);
    }
    blank(0, HEIGHT - 1);
    RECEIVING = 0;
}

/* The end of the main loop while the screen is off, 0x0800d388. Stock only does the first of these there, so holding POWER did nothing. */
void dark_pass(void)
{
    leds();
    look_at_power();
}

void switch_off(void)                                         /* replaces the call that draws BYE; the settings have just been saved */
{
    int choice = chosen(OFF);
    if (SCREEN_OFF)
        return;                                               /* and it stays off. Stock tells the main unit, and waits for it */
    if (choice == STOCK) {
        show_bye();
        return;                                               /* stock now waits for 0.1 s, tells the main unit, and waits for it */
    }
    FLAGS |= SWITCH_OFF;                                      /* already now: it takes a second */
    if (choice == CRT)
        crt_off();
    else
        band_fade();
    light(0);                                                 /* the main unit may need longer, for slow dits */
}

/* ---- on ---- */

enum { FAINT = 5 };                                           /* steps in which something comes up */
enum { TIME = 1100, TO_READ = 700 };                          /* ms: as long as stock shows it, and at least so long when it stands still */

void keep_logo(void)                                          /* boot-head is about to draw it, and then the words */
{
    int choice = chosen(ON);
    if (choice != STOCK && choice != FADE)
        keep(0);
}

static int key_down(void) { return KEYS && KEYS != POWER_KEY; }               /* stock then goes on at once; FUNC leads to its reset */

static void crt_on(unsigned time)
{
    static const unsigned char lengths[] = {13, 41, 79, 117, 145, 157};
    static const struct { unsigned char height, white; } opened[] = {
        {28, 165}, {50, 139}, {69, 115}, {85, 93}, {99, 73}, {109, 54}, {117, 38}, {122, 24}, {126, 13}, {128, 4}, {128, 0}};
    for (unsigned i = 0; i < sizeof lengths && !key_down(); i++) {
        bright_line(lengths[i], 256);
        time = pace(time, FRAME);
    }
    for (unsigned i = 0; i < sizeof opened / sizeof *opened && !key_down(); i++) {
        squeeze(opened[i].height, opened[i].white);
        time = pace(time, FRAME);
    }
}

static void draw_part(int x0, int x1, int y0, int y1)
{
    unsigned short line[WIDTH];
    window(x0, x1, y0, y1);
    begin();
    for (int y = y0; y <= y1; y++) {
        const unsigned char *from = kept(y);
        for (int x = x0; x <= x1; x++)
            line[x - x0] = TINTED[from ? from[x] : 0];
        pixels(line, x1 - x0 + 1);
    }
}

/* G, 9 and 0 come up one after the other, REFIT grows beside them, and the line runs out in the zero. Then the callsign, letter by letter. */
static void put_together(unsigned time)
{
    enum { GROWING = 200, STEPS = 10, RUNNING = 14, NAMING = 180 };           /* ms, in so many steps; ms for each row on both sides; ms */
    int top = logo_top(), bottom = top + LOGO_ROWS - 1, line = LOGO_X + LINE_X, middle = top + LINE_Y + LINE_HEIGHT / 2;
    for (int i = 0; i < 3; i++)
        for (int bright = 1; bright <= FAINT && !key_down(); bright++) {
            int x = LOGO_X + i * LETTER_PITCH;
            tint(bright * 256 / FAINT, 0);
            if (i < 2) {
                draw_part(x, x + LETTER - 1, top, bottom);
            } else {                                          /* the zero, but not yet its line */
                draw_part(x, line - 1, top, bottom);
                draw_part(line, line + LINE_WIDTH - 1, top, top + LINE_Y - 1);
                draw_part(line, line + LINE_WIDTH - 1, top + LINE_Y + LINE_HEIGHT, bottom);
                draw_part(line + LINE_WIDTH, x + LETTER - 1, top, bottom);
            }
            time = pace(time, FRAME);
        }
    tint(256, 0);
    for (int i = 1; i <= STEPS && !key_down(); i++) {         /* it reads from the bottom to the top */
        draw_part(LOGO_X + REFIT_X, LOGO_X + LOGO_WIDTH - 1, bottom + 1 - LOGO_ROWS * i / STEPS, bottom);
        time = pace(time, GROWING / STEPS);
    }
    for (int i = 1; i <= LINE_HEIGHT / 2 && !key_down(); i++) {
        draw_part(line, line + LINE_WIDTH - 1, middle - i, middle + i - 1);
        time = pace(time, RUNNING);
    }
    draw_part(LOGO_X, LOGO_X + LOGO_WIDTH - 1, top, bottom);  /* if a key has ended it */
    if (is_called()) {
        int letters = CALLSIGN[1] < 1 ? 1 : CALLSIGN[1] > 19 ? 19 : CALLSIGN[1], left = (WIDTH - 1 - 8 * letters) / 2;             /* as stock centres it */
        for (int i = 0; i < letters && !key_down(); i++) {
            draw_part(left + 8 * i, left + 8 * i + 7, NAME_TOP, NAME_TOP + NAME_ROWS - 1);
            time = pace(time, NAMING / letters);
        }
        draw_part(0, WIDTH - 1, NAME_TOP, NAME_TOP + NAME_ROWS - 1);
    }
    for (int bright = 1; bright <= FAINT; bright++) {
        if (key_down())
            bright = FAINT;
        tint(bright * 256 / FAINT, 0);
        draw_part(0, WIDTH - 1, detail_top(), detail_top() + DETAIL_ROWS - 1);
        time = pace(time, FRAME);
    }
}

static void noise_clears(unsigned time)              /* grains of 2 x 2 pixels, and each is there or gone by chance */
{
    enum { PICTURES = 18, EACH = 30 };                        /* ms */
    unsigned random = time;
    tint(256, 0);
    for (int n = 0; n < PICTURES && !key_down(); n++) {
        const int last = PICTURES - 1, clear = 256 * n * n * (3 * last - 2 * n) / (last * last * last);        /* of 256 grains: slow, fast, slow */
        unsigned short grey[32], line[WIDTH];
        for (int i = 0; i < 32; i++) {                        /* a little blue, and weaker as it clears: up to 3/4, and to 1/2 */
            int bright = i * (192 - 67 * n / last) / 31;
            grey[i] = pack(bright * 8 / 10 * 31 >> 8, bright * 9 / 10 * 63 >> 8, bright * 31 >> 8);
        }
        window(0, WIDTH - 1, 0, HEIGHT - 1);
        begin();
        for (int y = 0; y < HEIGHT; y++) {
            const unsigned char *logo = kept(y);
            unsigned grain = random;                          /* the same ones for both rows */
            for (int x = 0; x < WIDTH; x += 2) {
                grain = next(grain);
                int gone = (int)(grain >> 24) < clear;
                line[x] = gone ? TINTED[logo ? logo[x] : 0] : grey[grain >> 19 & 31];
                line[x + 1] = gone ? TINTED[logo ? logo[x + 1] : 0] : line[x];
            }
            if (y & 1)
                random = grain;
            pixels(line, WIDTH);
        }
        time = pace(time, EACH);
    }
}

void first_light(int percent)                                 /* replaces the call that sets the backlight, before it is switched on */
{
    if (chosen(ON) == FADE)
        PWM_WIDTH = 0;
    else
        backlight(percent);
}

static void light_rises(unsigned time)
{
    enum { STEPS = 70, EACH = 10 };                           /* ms */
    for (int n = 1; n < STEPS && !key_down(); n++) {
        shine(n, STEPS);
        time = pace(time, EACH);
    }
    backlight(BRIGHTNESS);
}

int switch_on(int ms)                                         /* replaces a wait of 0.1 s with the logo. How often 10 ms are left to wait */
{
    unsigned start = TICKS;
    ON_THE_WAY = 0;
    switch (chosen(ON)) {
    case STOCK: delay_ms(ms); return 100;
    case CRT: crt_on(start); break;
    case NOISE: noise_clears(start); break;
    case FADE: light_rises(start); break;
    default: put_together(start);
    }
    int left = TIME - (int)(TICKS - start);
    return (left > TO_READ ? left : TO_READ) / 10;            /* a key ends that, too */
}

/* ---- and from there to the main screen ---- */

/* The light goes down on the start-up screen and comes up again on the main screen. In between the main loop draws all of that, and what the
 * main unit has sent: without it there would be 00.0V and -256dBm for a moment. */
enum { DOWN = 16, UP = 240, IN_THE_DARK = 300 };              /* steps of 10 ms; ms; the most ms to wait for the main unit */
#define RISING (*(volatile short *)0x20008864)                /* up to UP: for so many ms already; below 0: wait; 0, as after power-on: done */

void leave_logo(void)                                         /* replaces the call that clears the screen when it has been shown long enough */
{
    if (!LAST_KEYS || LAST_KEYS == POWER_KEY) {               /* somebody at the keys is in a hurry, or wants stock's reset */
        unsigned time = TICKS;
        for (int n = DOWN - 1; n >= 0; n--) {
            shine(n, DOWN);
            time = pace(time, 10);
        }
        RISING = -IN_THE_DARK;
    }
    use_daylight();                                           /* the start-up pictures are made for a dark screen */
    clear_screen();
}

void main_loop_once(void)                                     /* replaces its call */
{
    int heard = ANSWER != 0;                                  /* the main unit's version is in it, too. Stock sets NEW_FRAME once without one */
    main_loop();
    if (RISING < 0 && heard)                                  /* so that is painted */
        RISING = 1;
}

void each_ms(void)                                            /* timer interrupt; replaces the call of what it ends with */
{
    int n = RISING;
    if (n) {
        if (n > 0)
            shine(n, UP);
        RISING = (short)(n == -1 ? 1 : n == UP ? 0 : n + 1);
    }
    look_at_keys();
}
