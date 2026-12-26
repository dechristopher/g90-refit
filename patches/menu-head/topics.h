/* Everything there is to set, and what the menu says about it.
 *
 * The help has room for three lines of 26 small letters below the settings: first what the setting is good for, then, in green, what the
 * present choice does, and in amber which button gets there without the menu. A setting that shows colours has one line, because the
 * colours need the rest. Write for somebody who has never seen the setting, and say something that is worth reading for somebody who has. */

/* Favorites are saved by these numbers: new ones go last. */
enum setting_number {
    NONE, FILTER_MODE, DIGITAL_NR, AUTO_NOTCH, NOTCH, NOTCH_PITCH, NOTCH_WIDTH, NOTCH_FOLLOW, PEAK_FILTER, PEAK_WIDTH, KEY_DEBOUNCE, SIDETONE,
    CLEAN_TX, LICENSE, FAST_DIAL, BAND_STACK, BACKLIGHT, VFO_SCROLL, PALETTE, DECODER, KNOB, VOL, MW, AB, PRE, CMP, NB, MIC_UP_DOWN, MIC_F1, MIC_F2,
    POWER_ON, POWER_OFF, BEEP, BATTERY, AUX_IN, AUX_OUT, CLOCK, FIRMWARE, LINES
};

static const char *const what_a_button_does[HELD_END - 1] = {
    [HELD_QSK - 1] = "send CW, or only practice",
    [HELD_FILTER_MODE - 1] = "next way to set the filter",
    [HELD_NOISE_BLANKER - 1] = "removes ticking noise",
    [HELD_SIDEBAND - 1] = "LSB or USB, CW or CWR",
    [HELD_KEY_TYPE - 1] = "straight key or paddle",
    [HELD_OFFSETS - 1] = "both to 0, then back",
    [HELD_SPAN_WIDE - 1] = "scope shows all, and back",
    [HELD_NOTCH - 1] = "opens its four settings",
    [HELD_NOTCH_ON_OFF - 1] = "cuts out one whistle",
    [HELD_PEAK - 1] = "one CW station stands out",
    [HELD_AUTO_TUNE - 1] = "tunes to the CW you hear",
    [HELD_DIGITAL_NR - 1] = "less hiss behind signals",
    [HELD_AUTO_NOTCH - 1] = "removes whistles in SSB",
};
static const char *const what_a_knob_does[LAST_FUNCTION + 1] = {              /* in the order of its list, see define-head */
    "tunes 100 kHz a click", "tunes 10 kHz a click", "tunes 1 kHz a click", "moves only your receiver", "moves only your signal",
    "how wide the filter is", "where the filter sits", "the lowest pitch you hear", "the highest pitch you hear", "silence below this signal",
    "how much power you send", "how sensitive it receives", "how much the scope shows", "speed of the CW keyer", "pitch of the CW you hear",
    "loudness of your keying",
};
static const char *const what_f1_and_f2_do[] = {
    "preamp, attenuator or none", "send on the other VFO", "removes ticking noise", "makes your voice stronger", "how fast volume adapts",
};

static const struct line {
    const char *name;                                         /* with the longest value 18 letters */
    const struct setting *setting;
    const char *help;
    const char *const *each;                                  /* what the present choice does, for each of them */
    const char *button;                                       /* that does the same */
    unsigned char held;                                       /* or its number as something that a held button can do, see define.h */
    unsigned char digits, first, zeros;                       /* of a number: how many a press goes through, the one to begin with, those behind */
    const char *title;                                        /* of its list, if it is not the name */
} lines[LINES] = {
#define EACH(...) .each = (const char *const[]){__VA_ARGS__}
    [FILTER_MODE] = {"Filter Mode", &filter_mode, .help = "The filter knob sets the",
        EACH("center. Press it: width", "width. Press it: center", "low end. Press: high end"), .held = HELD_FILTER_MODE},

    [DIGITAL_NR] = {"Digital NR", &noise_reduction, .help = "Less hiss behind signals.",
        EACH("Everything as it comes in", "A little less hiss", "Much less hiss", "Least hiss, weak ones fade"), .held = HELD_DIGITAL_NR},
    [AUTO_NOTCH] = {"Auto Notch", &automatic_notch, .help = "Finds steady whistles and\nremoves them. SSB only.", .held = HELD_AUTO_NOTCH},
    [NOTCH] = {"Notch", &notch_settings[0], .help = "Cuts out one whistle or\nstation that you choose.", .held = HELD_NOTCH},
    [NOTCH_PITCH] = {"Notch Pitch", &notch_settings[1], .help = "Turn on Notch, then change\nthis until it is gone.",
        .held = HELD_NOTCH, .digits = 2, .first = 1, .zeros = 1},
    [NOTCH_WIDTH] = {"Notch Width", &notch_settings[2], .help = "100 or 200 for a whistle,\n500 or more for a station.", .held = HELD_NOTCH},
    [NOTCH_FOLLOW] = {"Notch Follow", &notch_settings[3], .help = "When you turn the dial,",
        EACH("it stays at one pitch", "it moves with the whistle"), .held = HELD_NOTCH},
    [PEAK_FILTER] = {"Peak Filter", &peak_settings[0], .help = "CW only: the station you\ntuned to stands out.", .held = HELD_PEAK},
    [PEAK_WIDTH] = {"Peak Width", &peak_settings[1], .help = "Narrow is quieter, but\nneeds careful tuning.", .held = HELD_PEAK},

    [KEY_DEBOUNCE] = {"Key Debounce", &key_debounce, .help = "For a straight key or bug.\nRaise it if your dits are\nbroken up. Not for paddles"},
    [SIDETONE] = {"Sidetone", &sidetone_sound, .help = "How your own keying sounds\nto you. Not on the air.",
        EACH("Smooth, without clicks", "Smooth and fuller", "Xiegu's, a bit harsher")},

    [CLEAN_TX] = {"Clean TX", &clean_tx, .help = "Keeps loud words from\nspreading onto stations\nnext to you."},

    [LICENSE] = {"License", &license, .help = "The frequency turns amber\nwhere this US class may\nnot send. It only warns."},

    [FAST_DIAL] = {"Fast Dial", &fast_dial, .help = "Spin the dial quickly and\neach click tunes further.",
        EACH("Every click the same", "Up to 4 times as far", "Up to 8 times as far", "Up to 16 times as far")},
    [BAND_STACK] = {"Band Stack", &stock[BANDS], .help = "Where the BAND keys stop:",
        EACH("on the ham bands", "also in between, where you\nhave listened before")},

    [BACKLIGHT] = {"Backlight", &stock[LIGHT_LEVEL], .help = "The brightest step of the\nLOCK key, which dims the\nscreen. Less saves power.",
        .digits = 2, .first = 2},
    [VFO_SCROLL] = {"VFO Scroll", &vfo_scroll, .help = "When you turn the dial,",
        EACH("stations move and leave\nslanted trails below", "stations move, and their\ntrails below are straight",
             "the scope stands still\nuntil you are at its edge", "the scope stands still,\nand jumps at its edge")},
    [PALETTE] = {"Palette", &scope_colours, .help = "Scope and waterfall colors"},
    [DECODER] = {"Decoder", &text_colour, .help = "Color of the decoded CW"},

    [KNOB] = {"KNOB", &knob_settings[0], .help = "Hold the filter knob, then\nturn it. Press: filter.",
        .each = what_a_knob_does, .title = "User define: KNOB"},
    [VOL] = {"VOL", &knob_settings[1], .help = "Hold the volume knob, then\nturn it. Press: volume.",
        .each = what_a_knob_does, .title = "User define 2: VOL"},
#define HOLD(which, name, list) {name, &button_settings[which], .help = "Hold " name " for a second:", .each = what_a_button_does, \
                                  .button = "Shortcut: FUNC, hold " name, .title = list}
    [MW] = HOLD(0, "MW", "User define 3: MW"),
    [AB] = HOLD(1, "A/B", "User define 4: A/B"),
    [PRE] = HOLD(2, "PRE", "User define 5: PRE"),
    [CMP] = HOLD(3, "CMP", "User define 6: CMP"),
    [NB] = HOLD(4, "NB", "User define 7: NB"),
    [MIC_UP_DOWN] = {"Mic Up/Dn", &stock[UP_DOWN], .help = "What UP and DOWN on the\nhand mic change."},
    [MIC_F1] = {"Mic F1", &stock[F1], .help = "F1 on the hand mic:", .each = what_f1_and_f2_do},
    [MIC_F2] = {"Mic F2", &stock[F2], .help = "F2 on the hand mic:", .each = what_f1_and_f2_do},

    [POWER_ON] = {"Power On", &power_on, .help = "What you see when you\nswitch it on.",
        EACH("A line opens to the logo", "The dish sends its waves", "The logo out of static", "The logo")},
    [POWER_OFF] = {"Power Off", &power_off, .help = "What you see when you\nswitch it off.",
        EACH("Like an old TV", "The stations fade away", "BYE")},
    [BEEP] = {"ON/OFF Beep", &on_off_beep, .help = "What you hear when you\nswitch it on or off.",
        EACH("Nothing", "A tune", "Off: two dits. On: nothing")},
    [BATTERY] = {"Battery", &battery_type, .help = "The voltage changes color\nwhen yours is running low:",
        EACH("amber 12.0 V, red 11.5 V", "amber 11.1 V, red 10.8 V", "amber 12.2 V, red 11.8 V", "it stays white")},
    [AUX_IN] = {"AUX IN Volume", &stock[AUX_IN_LEVEL], .help = "For digital modes: sound\nfrom the computer that you\ntransmit. Socket: ACC"},
    [AUX_OUT] = {"AUX OUT Volume", &stock[AUX_OUT_LEVEL], .help = "For digital modes: what\nthe computer hears from\nthe radio. Socket: ACC"},
    [CLOCK] = {"RCLK Tune", &stock[RCLK], .help = "Corrects the radio's clock\nif every station is off by\na few Hz. Normally 0.",
        .digits = 3, .first = 1},
    [FIRMWARE] = {"Version", &version, .help = "Firmware of the display\nunit, and of the main unit\nif it differs. Press: more"},
};

#define TOPIC(name, help, ...) {name, help, (const unsigned char[]){__VA_ARGS__, NONE}}
static const struct topic {
    const char *name, *help;
    const unsigned char *lines;                               /* NONE is behind the last one */
} topics[] = {
    {"Favorites", "Settings you use most. To\nadd one, go to it in its\ntopic and press PIN.", 0},
    TOPIC("Receive", "How the filter knob shapes\nwhat you hear.", FILTER_MODE),
    TOPIC("Noise", "Against hiss, whistles and\nstations close to yours.", DIGITAL_NR, AUTO_NOTCH, NOTCH, NOTCH_PITCH, NOTCH_WIDTH, NOTCH_FOLLOW,
          PEAK_FILTER, PEAK_WIDTH),
    TOPIC("CW", "Morse code: your key, and\nhow it sounds to you.", SIDETONE, KEY_DEBOUNCE),
    TOPIC("Voice", "How your voice goes out.", CLEAN_TX),
    TOPIC("Transmit", "Where you may transmit.", LICENSE),
    TOPIC("Tuning", "The dial and the BAND\nkeys.", FAST_DIAL, BAND_STACK),
    TOPIC("Display", "Scope, waterfall, colors,\nbrightness.", BACKLIGHT, VFO_SCROLL, PALETTE, DECODER),
    TOPIC("Buttons", "Choose what the knobs and\nbuttons do when you hold\nthem.", KNOB, VOL, MW, AB, PRE, CMP, NB, MIC_UP_DOWN, MIC_F1, MIC_F2),
    TOPIC("System", "Battery, power on and off,\ncomputer sound, version.", BATTERY, POWER_ON, POWER_OFF, BEEP, AUX_IN, AUX_OUT, CLOCK, FIRMWARE),
};
enum { FAVORITES, TOPICS = sizeof topics / sizeof *topics };
