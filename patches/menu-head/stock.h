/* Stock's own settings, for topics.h: those of its system menu, and those that it only has on buttons, a small window for each. They stay
 * where stock keeps them, so the menu, the buttons and the main unit always mean the same value. */

#define SETTINGS 0x200057ecu                                  /* saved at power-off, and sent to the main unit about 20 times a second */
#define VFO_B (*(const unsigned char *)(SETTINGS + 0x36) & 1)
#define MODE (*(const unsigned char *)(SETTINGS + 16 * VFO_B + 9))            /* 0 LSB 1 L-D 2 USB 3 U-D 4 CW 5 CWR 6 NFM 7 AM */
#define backlight ((void (*)(int))0x08013131)
#define format ((int (*)(char *, const char *, ...))0x0801baed)

enum {
    UP_DOWN, F1, F2, LIGHT_LEVEL, AUX_IN_LEVEL, AUX_OUT_LEVEL, RCLK, BANDS,                         /* stock's system menu */
    AGC_SPEED, PRE_ATT, RF_LEVEL, SQL_LEVEL, NB_ON, NB_LEVEL, NB_WIDTH, WPM, KEY, MODE_A_B, RATIO, QSK_ON, HANG_TIME, TONE_HZ, TONE_LEVEL,
    DECODER_ON, MIC_LEVEL, LINE_IN, CMP_ON, VOX_ON, VOX_LEVEL, VOX_ANTI, VOX_TIME, WATTS, SWR_THR, SPLIT_ON, TUNER_ON, AVE,
    FIELDS
};
void refit(void);                                             /* filter-head: the CW tone is another one now */
static void new_tone(int hz) { (void)hz, refit(); }
void follow_vfo(void);                                        /* vfo-head: XIT belongs to the VFO that transmits */
static void new_split(int on) { (void)on, follow_vfo(); }

/* Choice n is low + n * step in the word, and shown as that number times "times", plus "plus". */
static const struct field {
    unsigned address;                                         /* of the word */
    unsigned char shift, bits;                                /* the lowest bit, and how many */
    unsigned char of_vfo;                                     /* each VFO has one, and the address is VFO A's */
    short low;
    unsigned char step, times, plus;
    unsigned char point;                                      /* before the last digit */
    const char *unit;
    const char *zero;                                         /* what the first choice is called, if it is not a number like the others */
    const char *const *names;                                 /* or of all of them */
    void (*apply)(int);
} fields[FIELDS] = {
#define NAMES(...) .names = (const char *const[]){__VA_ARGS__}
#define NUMBER .step = 1, .times = 1
#define SWITCH(bit) {SETTINGS + 0x24, bit, 1, NUMBER, NAMES("Off", "On")}
    [UP_DOWN] = {0x20007fe0, 0, 32, NUMBER, NAMES("Frequency", "Band", "Volume")},
    [F1] = {0x20007fe4, 0, 32, NUMBER, NAMES("PRE/ATT", "SPLT", "NB", "COMP", "AGC")},
    [F2] = {0x20007fe8, 0, 32, NUMBER, NAMES("PRE/ATT", "SPLT", "NB", "COMP", "AGC")},
    [LIGHT_LEVEL] = {0x2000800c, 0, 32, NUMBER, .low = 10, .unit = " %", .apply = backlight},
    [AUX_IN_LEVEL] = {0x20008014, 0, 32, NUMBER},
    [AUX_OUT_LEVEL] = {0x20008010, 0, 32, NUMBER},
    [RCLK] = {0x20008068, 0, 32, NUMBER, .low = -1000, .unit = " Hz"},
    [BANDS] = {0x2000806c, 0, 32, NUMBER, NAMES("HAM", "Full")},

    [AGC_SPEED] = {SETTINGS + 8, 16, 8, 1, NUMBER, NAMES("Off", "Slow", "Fast", "Auto")},
    [PRE_ATT] = {SETTINGS + 8, 0, 8, 1, NUMBER, NAMES("Off", "Preamp", "Attenuator")},
    [RF_LEVEL] = {SETTINGS + 0x28, 19, 7, NUMBER, .low = 1, .unit = " %"},
    [SQL_LEVEL] = {SETTINGS + 0x2c, 8, 8, NUMBER, .zero = "Off"},
    [NB_ON] = SWITCH(4),
    [NB_LEVEL] = {SETTINGS + 0x2c, 20, 4, NUMBER},
    [NB_WIDTH] = {SETTINGS + 0x2c, 16, 4, NUMBER},
    [WPM] = {SETTINGS + 0x3c, 0, 8, NUMBER, .low = 5, .unit = " WPM"},
    [KEY] = {SETTINGS + 0x3c, 8, 2, NUMBER, NAMES("Straight", "Paddle L", "Paddle R")},
    [MODE_A_B] = {SETTINGS + 0x3c, 10, 2, NUMBER, NAMES("A", "B")},
    [RATIO] = {SETTINGS + 0x3c, 12, 4, NUMBER, .plus = 20, .point = 1},
    [QSK_ON] = SWITCH(16),
    [HANG_TIME] = {SETTINGS + 0x30, 24, 8, .step = 1, .times = 100, .unit = " ms"},
    [TONE_HZ] = {SETTINGS + 0x50, 4, 12, .low = 300, .step = 10, .times = 1, .unit = " Hz", .apply = new_tone},
    [TONE_LEVEL] = {SETTINGS + 0x50, 0, 4, NUMBER},
    [DECODER_ON] = SWITCH(20),
    [MIC_LEVEL] = {SETTINGS + 0x30, 8, 8, NUMBER},
    [LINE_IN] = {SETTINGS + 0x24, 18, 1, NUMBER, NAMES("Mic", "Line")},
    [CMP_ON] = SWITCH(3),
    [VOX_ON] = SWITCH(19),
    [VOX_LEVEL] = {SETTINGS + 0x28, 0, 7, NUMBER},
    [VOX_ANTI] = {SETTINGS + 0x28, 7, 7, NUMBER},
    [VOX_TIME] = {SETTINGS + 0x28, 14, 5, NUMBER, .point = 1, .unit = " s"},
    [WATTS] = {SETTINGS + 0x2c, 0, 8, NUMBER, .low = 1, .unit = " W"},
    [SWR_THR] = {SETTINGS + 0x50, 16, 4, .step = 1, .times = 2, .plus = 18, .point = 1},
    [SPLIT_ON] = {SETTINGS + 0x24, 1, 1, NUMBER, NAMES("Off", "On"), .apply = new_split},
    [TUNER_ON] = SWITCH(5),
    [AVE] = {SETTINGS + 0x30, 20, 4, NUMBER, .low = 1},
};

static const struct setting stock[FIELDS];

static int limited(int n, int last) { return n < 0 ? 0 : n > last ? last : n; }

static volatile unsigned *word_of(const struct field *f) { return (volatile unsigned *)(f->address + (f->of_vfo ? 16u * VFO_B : 0)); }
static unsigned mask_of(const struct field *f) { return f->bits < 32 ? (1u << f->bits) - 1 : ~0u; }

static int field_now(int which)
{
    const struct field *f = &fields[which];
    int value = (int)(*word_of(f) >> f->shift & mask_of(f));
    return limited((value - f->low) / f->step, stock[which].last);
}
static void choose_field(int which, int n)
{
    const struct field *f = &fields[which];
    int value = f->low + n * f->step;
    *word_of(f) = (*word_of(f) & ~(mask_of(f) << f->shift)) | ((unsigned)value & mask_of(f)) << f->shift;
    if (f->apply)
        f->apply(value);
}
static const char *field_name(int which, int n, char *room)
{
    const struct field *f = &fields[which];
    int value = (f->low + n * f->step) * f->times + f->plus;
    const char *unit = f->unit ? f->unit : "";
    if (f->names)
        return f->names[n];
    if (!n && f->zero)
        return f->zero;
    if (f->point)
        format(room, "%d.%d%s", value / 10, value % 10, unit);
    else
        format(room, "%d%s", value, unit);
    return room;
}

#define FIELD(which, last) [which] = {which, last, field_now, choose_field, field_name, 0}
static const struct setting stock[FIELDS] = {
    FIELD(UP_DOWN, 2), FIELD(F1, 4), FIELD(F2, 4), FIELD(LIGHT_LEVEL, 90), FIELD(AUX_IN_LEVEL, 15), FIELD(AUX_OUT_LEVEL, 15), FIELD(RCLK, 2000),
    FIELD(BANDS, 1), FIELD(AGC_SPEED, 3), FIELD(PRE_ATT, 2), FIELD(RF_LEVEL, 99), FIELD(SQL_LEVEL, 9), FIELD(NB_ON, 1), FIELD(NB_LEVEL, 10),
    FIELD(NB_WIDTH, 10), FIELD(WPM, 45), FIELD(KEY, 2), FIELD(MODE_A_B, 1), FIELD(RATIO, 15), FIELD(QSK_ON, 1), FIELD(HANG_TIME, 10),
    FIELD(TONE_HZ, 80), FIELD(TONE_LEVEL, 15), FIELD(DECODER_ON, 1), FIELD(MIC_LEVEL, 20), FIELD(LINE_IN, 1), FIELD(CMP_ON, 1), FIELD(VOX_ON, 1),
    FIELD(VOX_LEVEL, 100), FIELD(VOX_ANTI, 100), FIELD(VOX_TIME, 20), FIELD(WATTS, 19), FIELD(SWR_THR, 9), FIELD(SPLIT_ON, 1), FIELD(TUNER_ON, 1),
    FIELD(AVE, 9)};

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
