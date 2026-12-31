/* Stock's own settings, for topics.h: those of its system menu, and those that it only has on buttons, a small window for each. They stay
 * where stock keeps them, so the menu, the buttons and the main unit always mean the same value. */

#include "../direct.h"

#define SETTINGS 0x200057ecu                                  /* saved at power-off, and sent to the main unit about 20 times a second */
#define VFO_B (*(const unsigned char *)(SETTINGS + 0x36) & 1)
#define MODE (*(const unsigned char *)(SETTINGS + 16 * VFO_B + 9))            /* 0 LSB 1 L-D 2 USB 3 U-D 4 CW 5 CWR 6 NFM 7 AM */
void backlight(int) AT(0x08013131);
int format(char *, const char *, ...) AT(0x0801baed);

enum {
    UP_DOWN, F1, F2, LIGHT_LEVEL, AUX_IN_LEVEL, AUX_OUT_LEVEL, RCLK, BANDS,                         /* stock's system menu */
    AGC_SPEED, PRE_ATT, RF_LEVEL, SQL_LEVEL, NB_ON, NB_LEVEL, NB_WIDTH, WPM, KEY, MODE_A_B, RATIO, BREAK_IN_ON, TONE_HZ,
    DECODER_ON, MIC_LEVEL, LINE_IN, CMP_ON, VOX_ON, VOX_LEVEL, VOX_ANTI, VOX_TIME, SWR_THR, SPLIT_ON, TUNER_ON, AVE,
    FIELDS
};
void refit(void);                                             /* filter-head: the CW tone is another one now */
void follow_vfo(void);                                        /* vfo-head: XIT belongs to the VFO that transmits */

/* Choice n is low + n * step in the word, and shown as that number times "times", plus "plus". There are many of these, so they are kept small. */
static const struct field {
    unsigned address : 16;                                    /* of the word, from the beginning of the RAM on */
    unsigned last : 11;                                       /* choice */
    unsigned step : 4;
    unsigned of_vfo : 1;                                      /* each VFO has one, and the address is VFO A's */
    int low : 11;
    unsigned shift : 5, bits : 6;                             /* the lowest bit, and how many */
    unsigned times : 2, plus : 5;
    unsigned point : 1;                                       /* before the last digit */
    unsigned off : 1;                                         /* the first choice is "Off" */
    unsigned named : 1;                                       /* they are no numbers: */
    const char *words;                                        /* the names, with a 0 between them; or what is behind the number */
} fields[FIELDS] = {
#define RAM(address) ((address) & 0xffff)
#define SET(offset) RAM(SETTINGS + (offset))
#define NUMBER .step = 1, .times = 1
#define NAMES(names) .step = 1, .named = 1, .words = names
#define SWITCH(bit) {SET(0x24), 1, .shift = bit, .bits = 1, NAMES("Off\0On")}
    [UP_DOWN] = {RAM(0x20007fe0), 2, .bits = 32, NAMES("Frequency\0Band\0Volume")},
    [F1] = {RAM(0x20007fe4), 4, .bits = 32, NAMES("PRE/ATT\0Split\0NB\0Compressor\0AGC")},
    [F2] = {RAM(0x20007fe8), 4, .bits = 32, NAMES("PRE/ATT\0Split\0NB\0Compressor\0AGC")},
    [LIGHT_LEVEL] = {RAM(0x2000800c), 90, .bits = 32, NUMBER, .low = 10, .words = " %"},
    [AUX_IN_LEVEL] = {RAM(0x20008014), 15, .bits = 32, NUMBER, .words = ""},
    [AUX_OUT_LEVEL] = {RAM(0x20008010), 15, .bits = 32, NUMBER, .words = ""},
    [RCLK] = {RAM(0x20008068), 2000, .bits = 32, NUMBER, .low = -1000, .words = " Hz"},
    [BANDS] = {RAM(0x2000806c), 1, .bits = 32, NAMES("Ham\0Full")},

    [AGC_SPEED] = {SET(8), 3, .of_vfo = 1, .shift = 16, .bits = 8, NAMES("Off\0Slow\0Fast\0Auto")},
    [PRE_ATT] = {SET(8), 2, .of_vfo = 1, .bits = 8, NAMES("Off\0Preamp\0Attenuator")},
    [RF_LEVEL] = {SET(0x28), 99, .shift = 19, .bits = 7, NUMBER, .low = 1, .words = " %"},
    [SQL_LEVEL] = {SET(0x2c), 9, .shift = 8, .bits = 8, NUMBER, .off = 1, .words = ""},
    [NB_ON] = SWITCH(4),
    [NB_LEVEL] = {SET(0x2c), 10, .shift = 20, .bits = 4, NUMBER, .words = ""},
    [NB_WIDTH] = {SET(0x2c), 10, .shift = 16, .bits = 4, NUMBER, .words = ""},
    [WPM] = {SET(0x3c), 45, .bits = 8, NUMBER, .low = 5, .words = " WPM"},
    [KEY] = {SET(0x3c), 2, .shift = 8, .bits = 2, NAMES("Straight\0Paddle L\0Paddle R")},
    [MODE_A_B] = {SET(0x3c), 1, .shift = 10, .bits = 2, NAMES("A\0B")},
    [RATIO] = {SET(0x3c), 15, .shift = 12, .bits = 4, NUMBER, .plus = 20, .point = 1, .words = ""},
    [BREAK_IN_ON] = SWITCH(16),
    [TONE_HZ] = {SET(0x50), 80, .shift = 4, .bits = 12, .low = 300, .step = 10, .times = 1, .words = " Hz"},
    [DECODER_ON] = SWITCH(20),
    [MIC_LEVEL] = {SET(0x30), 20, .shift = 8, .bits = 8, NUMBER, .words = ""},
    [LINE_IN] = {SET(0x24), 1, .shift = 18, .bits = 1, NAMES("Mic\0Line")},
    [CMP_ON] = SWITCH(3),
    [VOX_ON] = SWITCH(19),
    [VOX_LEVEL] = {SET(0x28), 100, .bits = 7, NUMBER, .words = ""},
    [VOX_ANTI] = {SET(0x28), 100, .shift = 7, .bits = 7, NUMBER, .words = ""},
    [VOX_TIME] = {SET(0x28), 20, .shift = 14, .bits = 5, NUMBER, .point = 1, .words = " s"},
    [SWR_THR] = {SET(0x50), 9, .shift = 16, .bits = 4, .step = 1, .times = 2, .plus = 18, .point = 1, .words = ""},
    [SPLIT_ON] = SWITCH(1),
    [TUNER_ON] = SWITCH(5),
    [AVE] = {SET(0x30), 9, .shift = 20, .bits = 4, NUMBER, .low = 1, .words = ""},
};

static int limited(int n, int last) { return n < 0 ? 0 : n > last ? last : n; }

static volatile unsigned *word_of(const struct field *f)
{
    return (volatile unsigned *)(0x20000000 + f->address + (f->of_vfo ? 16u * VFO_B : 0));
}
static unsigned mask_of(const struct field *f) { return ~0u >> (32 - f->bits); }

static int field_now(int which)
{
    const struct field *f = &fields[which];
    int value = (int)(*word_of(f) >> f->shift & mask_of(f));
    return limited((value - f->low) / (int)f->step, (int)f->last);
}
static void choose_field(int which, int n)
{
    const struct field *f = &fields[which];
    int value = f->low + n * (int)f->step;
    *word_of(f) = (*word_of(f) & ~(mask_of(f) << f->shift)) | ((unsigned)value & mask_of(f)) << f->shift;
    if (which == LIGHT_LEVEL)                                 /* and those that have to do something at once */
        backlight(value);
    if (which == TONE_HZ)
        refit();
    if (which == SPLIT_ON)
        follow_vfo();
}
static const char *field_name(int which, int n, char *room)
{
    const struct field *f = &fields[which];
    const char *words = f->words;
    int value = (f->low + n * (int)f->step) * (int)f->times + (int)f->plus;
    if (f->named) {
        while (n)
            n -= !*words++;
        return words;
    }
    if (!n && f->off)
        return "Off";
    if (f->point)
        format(room, "%d.%d%s", value / 10, value % 10, words);
    else
        format(room, "%d%s", value, words);
    return room;
}

/* ---- RIT and XIT, which share a word (zoom.h), and the span ---- */

enum { FARTHEST = 500 };                                      /* as stock has it for RIT */
#define OFFSETS (*(volatile unsigned *)(SETTINGS + RIT_WORD))
#define BAND_CHECKED (*(unsigned *)0x200071cc)                /* the dial frequency that was last looked up in the band table */
#define ZOOM (*(volatile unsigned char *)(SETTINGS + ZOOM_WORD))

static int offset_now(int xit) { return limited((xit ? xit_of(OFFSETS) : (short)OFFSETS) + FARTHEST, 2 * FARTHEST); }
static void choose_offset(int xit, int n)
{
    int hz = n - FARTHEST;
    if (xit)
        OFFSETS = (OFFSETS & 0xffff) | (unsigned)(2 * hz) << 16, BAND_CHECKED = 0;               /* it may transmit outside the band now */
    else
        OFFSETS = (unsigned)(2 * xit_of(OFFSETS)) << 16 | ((unsigned)hz & 0xffff);
}
static const char *offset_name(int xit, int n, char *room) { return (void)xit, format(room, "%d Hz", n - FARTHEST), room; }
static const struct setting offsets[2] = {{0, 2 * FARTHEST, offset_now, choose_offset, offset_name, 0},
                                          {1, 2 * FARTHEST, offset_now, choose_offset, offset_name, 0}};

static int span_now(int which) { return (void)which, zoom_of(ZOOM); }
static void choose_span(int which, int n) { (void)which, ZOOM = (unsigned char)zoom_code(n); }
static const char *span_name(int which, int n, char *room)
{
    int tenths = span_hz[n] / 100;
    (void)which;
    if (tenths % 10)
        format(room, "%d.%d kHz", tenths / 10, tenths % 10);
    else
        format(room, "%d kHz", tenths / 10);
    return room;
}
static const struct setting span = {0, ZOOMS - 1, span_now, choose_span, span_name, 0};
