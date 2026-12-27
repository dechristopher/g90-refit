/* Switching on and off, head unit V1.81. Pictures that move, in place of the word BYE and of the logo that just stands there.
 *
 *   off   CRT        the screen is squeezed to a bright line, and that to a dot that fades
 *         Band fade  the stations sink into the noise, the noise and the S-meter follow, and the light goes out
 *   on    CRT        a line opens into the logo
 *         Dish       the logo sends its waves, then the name appears letter by letter
 *         Noise      static that clears, and the logo is in it
 *         Fade in    the light comes up, and the logo is there
 *
 * They have the time that stock spends waiting, for the main unit when switching off, and with the logo for about as long. CRT waits
 * until the main unit says that it cuts the supply: the screen collapses together with the sound (power-main).
 * "Power On" and "Power Off" in the system menu choose, and Stock is what stock does. "ON/OFF Beep" has one more choice: "dit dit" is
 * sent when switching off, and nothing when switching on (power-main).
 *
 * The screen cannot be read. So to squeeze it, it is drawn once more, but what goes to the screen is kept in unused memory: a number
 * for the colour of each pixel, and only every other row, because that is what fits. */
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
#define TICKS (*(volatile unsigned *)0x200055d4)              /* ms */
#define KEYS (*(volatile unsigned *)0x200081f0)               /* that are down now */
#define POWER_KEY 0x200
#define BEEP (*(int *)0x20008070)                             /* saved: 0 or 1 */
#define BRIGHTNESS (*(const int *)0x2000800c)                 /* percent */
#define PWM_PERIOD (*(volatile unsigned short *)0x4000082c)
#define PWM_WIDTH (*(volatile unsigned short *)0x40000840)
#define DATA_NOT_COMMAND (*(volatile unsigned *)0x4001080c & 8)       /* the pin that tells the screen */
#define CALLSIGN ((const int *)0x2000587c)                    /* 0xaa if there is one, and its length */

#define delay_ms ((void (*)(int))0x0800a465)
#define show_bye ((void (*)(void))0x08009979)
#define draw_bitmap ((void (*)(const void *, int, int))0x08016bad)
#define paint_screen ((void (*)(void))0x0800c171)             /* all that a new frame changes, and what is marked as changed */
#define backlight ((void (*)(int))0x08013131)                 /* percent, 10 to 100 */
#define light ((void (*)(int))0x08013115)                     /* 1 = on, 0 = off */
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
    static const char names[][ON_CHOICES][10] = {{"CRT", "Band fade", "Stock"}, {"CRT", "Dish", "Noise", "Fade in", "Stock"}};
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

enum { WIDTH = 160, HEIGHT = 128, LOW_ROWS = 23, HIGH_ROWS = 45, MOST = 128 };
#define KEEPING (*(volatile unsigned char *)0x20008876)       /* 0 after power-on; keyer-head makes room here */
#define LOW ((unsigned char *)0x20008948)                     /* unused, up to filter-head's. Not cleared at start-up */
#define PICTURE ((struct picture *)0x200097a8)
#define HIGH ((unsigned char *)0x200098c0)                    /* unused, after knob-head's */
#define COLOURS ((unsigned short *)0x2000b4e0)
#define TINTED ((unsigned short *)0x2000b5e0)                 /* the same, as they are shown now. The stack has 2.3 KB above it */
struct picture {
    int top, step, rows, colours, last;                       /* every so many rows of the screen from top on */
    int x0, x1, y0, x, y;                                     /* the window, and where the next pixel goes */
    unsigned char command, count, given[4];
};
_Static_assert(LOW_ROWS * WIDTH <= 0x200097a8 - 0x20008948 && sizeof(struct picture) <= 0x20009800 - 0x200097a8, "filter-head has the memory after it");
_Static_assert(HIGH_ROWS * WIDTH <= 0x2000b4e0 - 0x200098c0, "then the colours");

static unsigned char *row(int n) { return n < LOW_ROWS ? LOW + n * WIDTH : HIGH + (n - LOW_ROWS) * WIDTH; }

static void keep(int top, int step, int rows)                 /* from now on nothing goes to the screen */
{
    struct picture *p = PICTURE;
    *p = (struct picture){.top = top, .step = step, .rows = rows, .colours = 1};
    COLOURS[0] = 0;
    for (int i = 0; i < rows; i++)
        for (int x = 0; x < WIDTH; x++)
            row(i)[x] = 0;
    KEEPING = 1;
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
        int n = p->x1 - p->x + 1, at = p->y - p->top;
        n = n < 1 ? 1 : n > count ? count : n;
        if (at >= 0 && at % p->step == 0 && at / p->step < p->rows) {
            unsigned char *to = row(at / p->step);
            for (int i = 0; i < n; i++)
                if ((unsigned)(p->x + i) < WIDTH)
                    to[p->x + i] = (unsigned char)number(p, from[one ? 0 : i]);
        }
        from += one ? 0 : n;
        count -= n;
        p->x += n;
        if (p->x > p->x1) {
            p->x = p->x0;
            p->y++;
        }
    }
}
void keep_repeat(const unsigned short *from, int count) { keep_run(from, count, 1); }
void keep_pixels(const unsigned short *from, int count) { keep_run(from, count, 0); }

/* Entries of those three. If nothing is kept, do the two instructions this replaced and go back. */
#define ENTRY(name, back, instead) \
    __attribute__((naked)) void name(void) \
    { \
        __asm__("ldr r3, =0x20008876\n ldrb r3, [r3]\n cbnz r3, 1f\n ldr r3, =0x40013000\n push {r4}\n ldr pc, =" #back "\n" \
                "1: b " #instead "\n .ltorg"); \
    }
ENTRY(send_bytes, 0x08013461, keep_bytes)
ENTRY(send_repeat, 0x080134b1, keep_repeat)
ENTRY(send_pixels, 0x080134fd, keep_pixels)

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
    const struct picture *p = PICTURE;
    unsigned short line[WIDTH];
    int y0 = HEIGHT / 2 - height / 2, drawn = -2;
    tint(256, white);
    window(0, WIDTH - 1, y0, y0 + height - 1);
    begin();
    for (int i = 0; i < height; i++) {
        int from = (2 * i + 1) * (HEIGHT / 2) / height - p->top, n = from < 0 || from / p->step >= p->rows ? -1 : from / p->step;
        if (n != drawn)
            for (int x = 0; x < WIDTH; x++)
                line[x] = TINTED[n < 0 ? 0 : row(n)[x]];
        drawn = n;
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
    keep(0, 2, HEIGHT / 2);
    draw_labels();
    SWR_FRAME = 1;
    NEW_FRAME = 1;
    paint_screen();
    KEEPING = 0;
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
    PWM_WIDTH = (unsigned short)(PWM_PERIOD * BRIGHTNESS * n * n / (of * of) / 125);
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

void switch_off(void)                                         /* replaces the call that draws BYE; the settings have just been saved */
{
    int choice = chosen(OFF);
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

enum { LOGO_TOP = 38, LOGO_ROWS = LOW_ROWS + HIGH_ROWS, NAME_TOP = 89, WAVES = 3 };                         /* the name is below the logo */
enum { TIME = 1100 };                                         /* ms: as long as stock shows them */

void draw_logo(const void *bitmap, int x, int y)              /* replaces the call for the logo. boot-head draws the name after it */
{
    int choice = chosen(ON);
    if (choice != STOCK && choice != FADE)
        keep(LOGO_TOP, 1, LOGO_ROWS);
    draw_bitmap(bitmap, x, y);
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

/* A part of the logo with its first waves, or of the name up to a column. The newest wave is golden. */
static void draw_part(int x0, int x1, int y0, int y1, int waves, int newest)
{
    static const unsigned short gold = 30 | 46 << 5 | 8 << 11;                                 /* as the name is, see boot-head */
    unsigned short line[WIDTH];
    window(x0, x1, y0, y1);
    begin();
    for (int y = y0; y <= y1; y++) {
        for (int x = x0; x <= x1; x++) {
            int out = x - y - 16;                             /* across the waves, which run down to the right: 17 to 20, 23 to 27 and 31 to 34 */
            int wave = y >= 60 || out < 14 ? 0 : out < 22 ? 1 : out < 29 ? 2 : 3, n = row(y - LOGO_TOP)[x];
            line[x - x0] = wave > waves ? 0 : n && wave && wave == newest ? gold : TINTED[n];
        }
        pixels(line, x1 - x0 + 1);
    }
}

static void dish(unsigned time)
{
    enum { X0 = 53, X1 = X0 + 47, Y1 = NAME_TOP - 1 };        /* the logo */
    enum { SENDING = 60, NAMING = 240 };                      /* ms for each wave, and for the whole name */
    int letters = CALLSIGN[0] == 0xaa ? CALLSIGN[1] : 5;
    letters = letters < 1 ? 1 : letters > 19 ? 19 : letters;
    int left = (WIDTH - 1 - 8 * letters) / 2;                 /* as stock centres it */
    for (int bright = 1; bright <= 5 && !key_down(); bright++) {
        tint(bright * 256 / 5, 0);
        draw_part(X0, X1, LOGO_TOP, Y1, 0, 0);
        time = pace(time, FRAME);
    }
    for (int i = 0; i < 2 * (WAVES + 1) && !key_down(); i++) {
        int waves = i % (WAVES + 1);
        draw_part(X0 + 27, X1, LOGO_TOP, 59, waves, waves);
        time = pace(time, SENDING);
    }
    draw_part(X0 + 27, X1, LOGO_TOP, 59, WAVES, 0);
    for (int i = 0; i < letters && !key_down(); i++) {
        draw_part(left + 8 * i, left + 8 * i + 7, NAME_TOP, LOGO_TOP + LOGO_ROWS - 1, WAVES, 0);
        time = pace(time, NAMING / letters);
    }
    draw_part(0, WIDTH - 1, NAME_TOP, LOGO_TOP + LOGO_ROWS - 1, WAVES, 0);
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
            int from = y - LOGO_TOP;
            const unsigned char *logo = from >= 0 && from < LOGO_ROWS ? row(from) : 0;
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
    KEEPING = 0;
    switch (chosen(ON)) {
    case STOCK: delay_ms(ms); return 100;
    case CRT: crt_on(start); break;
    case NOISE: noise_clears(start); break;
    case FADE: light_rises(start); break;
    default: dish(start);
    }
    int left = (TIME - (int)(TICKS - start)) / 10;
    return left > 1 ? left : 1;
}
