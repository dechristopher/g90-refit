/* Everything there is to set, and what the menu says about it.
 *
 * The help has room for three lines of 26 small letters below the settings: first what the setting is good for, then, in green, what the
 * present choice does, and in amber which button gets there without the menu. A setting that shows colours has one line, because the
 * colours need the rest. Write for somebody who has never seen the setting, and say something that is worth reading for somebody who has. */

/* Favorites are saved by these numbers: new ones go last, and WAS_JACK_TEST is one that is no more. */
enum setting_number {
    NONE, FILTER_MODE, DIGITAL_NR, AUTO_NOTCH, NOTCH, NOTCH_PITCH, NOTCH_WIDTH, NOTCH_FOLLOW, PEAK_FILTER, PEAK_WIDTH, KEY_DEBOUNCE, SIDETONE,
    CLEAN_TX, LICENSE, FAST_DIAL, BAND_STACK, BACKLIGHT, VFO_SCROLL, PALETTE, DECODER, KNOB, VOL, MW, AB, PRE, CMP, NB, MIC_UP_DOWN, MIC_F1, MIC_F2,
    POWER_ON, POWER_OFF, BEEP, BATTERY, AUX_IN, AUX_OUT, CLOCK, FIRMWARE,
    AGC, PREAMP, RF_GAIN, SQUELCH, FILTER_WIDTH, FILTER_CENTER, FILTER_LOW, FILTER_HIGH, BLANKER, BLANKER_LEVEL, BLANKER_WIDTH, SPEED, KEY_TYPE,
    IAMBIC, DAH_RATIO, BREAK_IN, BREAK_IN_DELAY, CW_TONE, CW_VOLUME, CW_DECODER, CW_MESSAGE, MIC_GAIN, MIC_INPUT, COMPRESSOR, VOX, VOX_GAIN, ANTI_VOX,
    VOX_DELAY, VOICE_MESSAGE, POWER, SWR_LIMIT, SPLIT, TUNER, RIT, XIT, SPAN, AVERAGING, VFO_A_B, RX_DELAY, WAS_JACK_TEST, SIDE_JACK, DAYLIGHT,
    DIM_AFTER, LOW_POWER, CW_VIEW, STUCK_KEY, TIME_LIMIT, SWR_SWEEP, DIAL_RETURNS, RECENTER, CONTRAST, CW_TEXT, LINES
};

static const char *const what_a_button_does[HELD_END - 1] = {
    [HELD_BREAK_IN - 1] = "send CW, or only practice",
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
static const char *const what_a_knob_does[TURN_END - 1] = {
    [TURN_100_KHZ - 1] = "tunes 100 kHz a click",
    [TURN_10_KHZ - 1] = "tunes 10 kHz a click",
    [TURN_1_KHZ - 1] = "tunes 1 kHz a click",
    [TURN_RIT - 1] = "moves only your receiver",
    [TURN_XIT - 1] = "moves only your signal",
    [TURN_WIDTH - 1] = "how wide the filter is",
    [TURN_CENTER - 1] = "where the filter sits",
    [TURN_LOW - 1] = "the lowest pitch you hear",
    [TURN_HIGH - 1] = "the highest pitch you hear",
    [TURN_SQUELCH - 1] = "silence below this signal",
    [TURN_POWER - 1] = "how much power you send",
    [TURN_RF_GAIN - 1] = "how sensitive it receives",
    [TURN_SPAN - 1] = "how much the scope shows",
    [TURN_SPEED - 1] = "speed of the CW keyer",
    [TURN_TONE - 1] = "pitch of the CW you hear",
    [TURN_CW_VOLUME - 1] = "loudness of your keying",
};
static const char *const what_f1_and_f2_do[] = {
    "preamp, attenuator or none", "send on the other VFO", "removes ticking noise", "makes your voice stronger", "how fast volume adapts",
};

static const char *const holds_for_a_message[] = {
    "Send it: hold MODE left", "Send it: hold MODE right", "Send it: hold BAND left", "Send it: hold BAND right",
};

/* What cannot be said beforehand, as the green line; 0 = nothing. */
static const char *when_nearly_qsk(int which, int n, char *room) { return (void)which, (void)room, n ? 0 : "0 ms is the closest to QSK"; }
static const char *why_no_filter(int which, int n, char *room) { return (void)n, (void)room, no_filter(which); }
static const char *why_no_limit(int which, int n, char *room)
{
    return (void)which, (void)n, (void)room, battery_type.now(0) == battery_type.last ? "Set Battery first" : 0;
}
static const char *about_message(int which, int n, char *room)
{
    if (which == BY_VOICE)
        return its_mode(which) ? 0 : "Only in LSB, USB, AM, FM";
    message_text(n + 1, room, HELP_LETTERS + 1);
    return !its_mode(which) ? "Only in CW and CWR" : *room ? room : "(empty)";
}

static const struct line {
    const char *name;                                         /* with the longest value 18 letters */
    const struct setting *setting;
    const char *help;
    const char *const *each;                                  /* what the present choice does, for each of them */
    const char *(*tell)(int which, int n, char *room);        /* or this one finds the words */
    const char *button;                                       /* that does the same */
    const char *const *buttons;                               /* or one for each choice */
    unsigned char held, knob;                                 /* or its number as something that a held button or knob can do, see define.h */
    unsigned char digits, first, zeros;                       /* of a number: how many a press goes through, the one to begin with, those behind */
    unsigned char group;                                      /* others beside it can change with it */
    const char *title;                                        /* of its list, if it is not the name */
    int (*open)(int which);                                   /* what a press of a knob does, if it is something special: 1 = the screen is used */
} lines[LINES] = {
#define EACH(...) .each = (const char *const[]){__VA_ARGS__}
    [AGC] = {"AGC", &stock[AGC_SPEED], .help = "Evens out loud and weak:", .button = "Button: AGC",
        EACH("not at all, use RF Gain", "slowly, restful for voice", "quickly, best for CW", "fast in CW, medium in SSB")},
    [PREAMP] = {"PRE/ATT", &stock[PRE_ATT], .help = "Signals from the antenna:", .button = "Button: PRE",
        EACH("as they come in", "stronger, for quiet bands", "weaker, if they overload")},
    [RF_GAIN] = {"RF Gain", &stock[RF_LEVEL], .help = "Turn it down until noise\nfades and stations stay.",
        .button = "Button: hold AGC", .knob = TURN_RF_GAIN, .digits = 2, .first = 1},
    [SQUELCH] = {"Squelch", &stock[SQL_LEVEL], .help = "Silent until the S-meter\nshows about this much.", .knob = TURN_SQUELCH},
    [FILTER_MODE] = {"Filter Mode", &filter_mode, .help = "The filter knob sets the",
        EACH("overlap of two filters", "width. Press it: center", "low end. Press: high end"), .held = HELD_FILTER_MODE,
        .group = 1},
    [FILTER_WIDTH] = {"Filter Width", &filter_settings[WIDTH], .help = "In Hz. Narrow keeps others\nout. Voice 2400, CW 500",
        .tell = why_no_filter, .knob = TURN_WIDTH, .group = 1},
    [FILTER_CENTER] = {"Filter Center", &filter_settings[CENTRE], .help = "The middle in Hz. Move it\naway from other stations.",
        .tell = why_no_filter, .knob = TURN_CENTER, .group = 1},
    [FILTER_LOW] = {"Filter Low", &filter_settings[LOW], .help = "The lowest pitch in Hz.\nRaise it against hum.",
        .tell = why_no_filter, .knob = TURN_LOW, .group = 1},
    [FILTER_HIGH] = {"Filter High", &filter_settings[HIGH], .help = "The highest pitch in Hz.\nLower it against hiss.",
        .tell = why_no_filter, .knob = TURN_HIGH, .group = 1},

    [DIGITAL_NR] = {"Digital NR", &noise_reduction, .help = "Less hiss behind signals.",
        EACH("Everything as it comes in", "A little less hiss", "Much less hiss", "Least hiss, weak ones fade"), .held = HELD_DIGITAL_NR},
    [BLANKER] = {"Noise Blanker", &stock[NB_ON], .help = "Cuts out ticking, as from\na fence. Not in AM or FM.", .button = "Button: NB",
        .held = HELD_NOISE_BLANKER},
    [BLANKER_LEVEL] = {"NB Level", &stock[NB_LEVEL], .help = "Higher removes more ticks.\nToo high distorts voices.",
        .button = "Button: NB 2 times"},
    [BLANKER_WIDTH] = {"NB Width", &stock[NB_WIDTH], .help = "Higher for longer ticks.\nToo high distorts voices.",
        .button = "Button: NB 3 times"},
    [AUTO_NOTCH] = {"Auto Notch", &automatic_notch, .help = "Finds steady whistles and\nremoves them. SSB only.", .held = HELD_AUTO_NOTCH},
    [NOTCH] = {"Notch", &notch_settings[0], .help = "Cuts out one whistle or\nstation that you choose.", .held = HELD_NOTCH},
    [NOTCH_PITCH] = {"Notch Pitch", &notch_settings[1], .help = "Turn on Notch, then change\nthis until it is gone.",
        .held = HELD_NOTCH, .digits = 2, .first = 1, .zeros = 1},
    [NOTCH_WIDTH] = {"Notch Width", &notch_settings[2], .help = "100 or 200 for a whistle,\n500 or more for a station.", .held = HELD_NOTCH},
    [NOTCH_FOLLOW] = {"Notch Follow", &notch_settings[3], .help = "When you turn the dial,",
        EACH("it stays at one pitch", "it moves with the whistle"), .held = HELD_NOTCH},
    [PEAK_FILTER] = {"Peak Filter", &peak_settings[0], .help = "CW only: the station you\ntuned to stands out.", .held = HELD_PEAK},
    [PEAK_WIDTH] = {"Peak Width", &peak_settings[1], .help = "Narrow is quieter, but\nneeds careful tuning.", .held = HELD_PEAK},

    [SPEED] = {"Speed", &stock[WPM], .help = "Words a minute, for your\npaddle and the messages.", .button = "Button: KEY", .knob = TURN_SPEED},
    [KEY_TYPE] = {"Key Type", &stock[KEY], .help = "What you send with:", .button = "Button: KEY 2 times", .held = HELD_KEY_TYPE,
        EACH("straight key or bug", "paddle", "paddle, sides swapped")},
    [SIDE_JACK] = {"Side Jack", &side_jack, .help = "What the side jack is for:",
        EACH("a computer, for CAT", "a second paddle. Set this\nbefore you plug it in", "a straight key or bug. Set\nthis before you plug it in")},
    [IAMBIC] = {"Iambic Mode", &stock[MODE_A_B], .help = "You squeeze and let go:", .button = "Button: KEY 3 times",
        EACH("it finishes what it sends", "it adds one dit or dah")},
    [DAH_RATIO] = {"Dah Ratio", &stock[RATIO], .help = "A dah is as long as this\nmany dits. Usual: 3.0", .button = "Button: KEY 6 times"},
    [BREAK_IN] = {"Break-In", &stock[BREAK_IN_ON], .help = "Xiegu's QSK. When you key:", .button = "Button: KEY 4 times",
        .held = HELD_BREAK_IN, EACH("practice. Hold PTT to send", "you transmit")},
    [BREAK_IN_DELAY] = {"BK Delay", &break_in_delay, .help = "Break-in delay: the wait\nfrom last dit to receive.",
        .button = "Button: KEY 5 times", .tell = when_nearly_qsk},
    [RX_DELAY] = {"RX Delay", &rx_delay, .help = "Silence after you send CW.\nLower hears more, but may\nclick. Usual: 53 ms"},
    [CW_TONE] = {"CW Tone", &stock[TONE_HZ], .help = "Pitch of your keying, and\nof a station tuned right.", .button = "Button: FUNC, KEY 2 times",
        .knob = TURN_TONE},
    [CW_VOLUME] = {"CW Volume", &cw_volume, .help = "How loud you hear your\nown keying. Usual: 50 %", .button = "Button: FUNC, KEY",
        .knob = TURN_CW_VOLUME},
    [CW_DECODER] = {"CW Decoder", &stock[DECODER_ON], .help = "Shows CW as text, what you\nhear and what you send.", .button = "Button: hold KEY"},
    [CW_VIEW] = {"CW Focus", &cw_view, .help = "A screen made for CW: tall\nwaterfall, text and icons.\nOther modes look as usual."},
    [CW_TEXT] = {"Decoder Style", &cw_text, .help = "Decoded text in CW Focus:",
        EACH("one thin line that moves", "two lines of large letters")},
    [CW_MESSAGE] = {"CW Message", &messages[IN_CW], .help = "Press to write or change:", .tell = about_message, .buttons = holds_for_a_message,
        .open = open_message},
    [KEY_DEBOUNCE] = {"Key Debounce", &key_debounce, .help = "Ignores contacts that\nbounce. Raise it if dits\nare doubled or broken up."},
    [STUCK_KEY] = {"Stuck Key", &stuck_key, .help = "If your key stays down for\nthis long, sending stops\nuntil you let it go."},
    [SIDETONE] = {"Sidetone", &sidetone_sound, .help = "How your own keying sounds\nto you. Not on the air.",
        EACH("Smooth, without clicks", "Smooth and fuller", "Xiegu's, a bit harsher")},

    [MIC_GAIN] = {"Mic Gain", &stock[MIC_LEVEL], .help = "How strongly the mic picks\nyou up. Too high distorts.", .button = "Button: FUNC, POW"},
    [MIC_INPUT] = {"Mic Input", &stock[LINE_IN], .help = "What you transmit:", .button = "Button: FUNC, POW 2 times",
        EACH("the microphone", "sound from the ACC socket")},
    [COMPRESSOR] = {"Compressor", &stock[CMP_ON], .help = "Makes your voice carry\nbetter when you are weak.", .button = "Button: CMP"},
    [VOX] = {"VOX", &stock[VOX_ON], .help = "Transmits when you speak,\nwithout pressing PTT.", .button = "Button: FUNC, VOL"},
    [VOX_GAIN] = {"VOX Gain", &stock[VOX_LEVEL], .help = "Raise it until it starts\nat your normal voice.", .button = "Button: FUNC, VOL 2 times",
        .digits = 2, .first = 1},
    [ANTI_VOX] = {"Anti-VOX", &stock[VOX_ANTI], .help = "Raise it if the speaker\nmakes it transmit.", .button = "Button: FUNC, VOL 3 times",
        .digits = 2, .first = 1},
    [VOX_DELAY] = {"VOX Delay", &stock[VOX_TIME], .help = "How long it still sends\nwhen you stop speaking.", .button = "Button: FUNC, VOL 4 times"},
    [VOICE_MESSAGE] = {"Voice Message", &messages[BY_VOICE], .help = "Press to record or play.", .tell = about_message,
        .buttons = holds_for_a_message, .open = open_message},
    [CLEAN_TX] = {"Clean TX", &clean_tx, .help = "Keeps loud words from\nspreading onto stations\nnext to you."},

    [POWER] = {"Power", &sent_power, .help = "20 W need 13.8 V or more.\nAM sends a quarter of it.", .button = "Button: POW", .knob = TURN_POWER},
    [SWR_LIMIT] = {"SWR Limit", &stock[SWR_THR], .help = "It warns you above this:\nthe antenna does not match", .button = "Button: POW 2 times"},
    [SWR_SWEEP] = {"SWR Sweep", &sweep_line, .help = "Shows at which frequencies\nyour antenna is good.", .button = "Button: hold POW",
        .open = open_sweep},
    [SPLIT] = {"Split", &stock[SPLIT_ON], .help = "Receive on this VFO, send\non the other one.", .button = "Button: FUNC, AGC",
        .group = 1},
    [TUNER] = {"Tuner", &stock[TUNER_ON], .help = "Matches your antenna. Hold\nTUNE to find the match.", .button = "Button: TUNE"},
    [TIME_LIMIT] = {"TX Limit", &time_limit, .help = "The longest you can talk\nor send data in one go. It\nstops a mic that is stuck."},
    [LICENSE] = {"License", &license, .help = "The frequency turns amber\nwhere this US class may\nnot send. It only warns."},

    [RIT] = {"RIT", &offsets[0], .help = "Moves what you hear. You\nstill send on the dial.", .button = "Button: hold DIAL", .knob = TURN_RIT,
        .digits = 3, .first = 2},
    [XIT] = {"XIT", &offsets[1], .help = "Moves what you send. You\nstill hear on the dial.", .button = "Button: FUNC, hold DIAL", .knob = TURN_XIT,
        .digits = 3, .first = 2},
    [FAST_DIAL] = {"Fast Dial", &fast_dial, .help = "Spin the dial quickly and\neach click tunes further.",
        EACH("Every click the same", "Up to 4 times as far", "Up to 8 times as far", "Up to 16 times as far")},
    [DIAL_RETURNS] = {"Dial Returns", &dial_returns, .help = "How long POW, KEY and such\nkeep the dial. 3 s on air.\nRIT, XIT and notch: 15 s."},
    [VFO_A_B] = {"VFO A/B Split", &vfo_a_b, .help = "The A/B key switches:",
        EACH("frequency, mode, PRE/ATT,\nAGC. All else is shared", "also volume, RIT, XIT,\nspan, averaging, filters",
             "all of Basic, plus notch,\npeak, noise, step, scroll")},
    [BAND_STACK] = {"Band Stack", &stock[BANDS], .help = "Where the BAND keys stop:",
        EACH("on the ham bands", "also in between, where you\nhave listened before")},

    [SPAN] = {"Span", &span, .help = "How much of the band the\nscope shows.", .button = "Button: FUNC, LOCK", .knob = TURN_SPAN},
    [AVERAGING] = {"Averaging", &stock[AVE], .help = "Higher: a calmer scope and\na slower waterfall.", .button = "Button: FUNC, LOCK 2 times"},
    [BACKLIGHT] = {"Backlight", &stock[LIGHT_LEVEL], .help = "The brightest step of the\nLOCK key, which dims the\nscreen. Less saves power.",
        .digits = 2, .first = 2},
    [VFO_SCROLL] = {"VFO Scroll", &vfo_scroll, .help = "When you turn the dial,",
        EACH("stations move and leave\nslanted trails below", "stations move, and their\ntrails below are straight",
             "the scope stands still,\nthen slides at its edge", "the scope stands still,\nthen jumps at its edge")},
    [RECENTER] = {"Recenter", &recenter, .help = "For Push and Page: if you\nstop tuning for this long,\nthe view glides back."},
    [DAYLIGHT] = {"Daylight", &daylight, .help = "Dark on a light screen, to\nread it in bright sun."},
    [DIM_AFTER] = {"Dim After", &dim_after, .help = "If you touch nothing for\nthis long, the screen dims\nto save power."},
    [PALETTE] = {"Palette", &scope_colours, .help = "Scope and waterfall colors"},
    [CONTRAST] = {"Contrast", &contrast, .help = "Makes weak signals clearer"},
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
        EACH("A line opens to the logo", "The logo is put together", "The logo out of static", "The light comes up slowly", "The logo")},
    [POWER_OFF] = {"Power Off", &power_off, .help = "What you see when you\nswitch it off.",
        EACH("Like an old TV", "The stations fade away", "BYE")},
    [BEEP] = {"ON/OFF Beep", &on_off_beep, .help = "What you hear when you\nswitch it on or off.",
        EACH("Nothing", "A tune", "Off: two dits. On: nothing")},
    [BATTERY] = {"Battery", &battery_type, .help = "The voltage changes color\nwhen yours is running low:",
        EACH("amber 12.0 V, red 11.5 V", "amber 11.1 V, red 10.8 V", "amber 12.2 V, red 11.8 V", "it stays white")},
    [LOW_POWER] = {"Low Batt Power", &low_power, .help = "The most it sends when the\nvoltage has turned red.", .tell = why_no_limit},
    [AUX_IN] = {"AUX IN Volume", &stock[AUX_IN_LEVEL], .help = "For digital modes: sound\nfrom the computer that you\ntransmit. Socket: ACC"},
    [AUX_OUT] = {"AUX OUT Volume", &stock[AUX_OUT_LEVEL], .help = "For digital modes: what\nthe computer hears from\nthe radio. Socket: ACC"},
    [CLOCK] = {"RCLK Tune", &stock[RCLK], .help = "Corrects the radio's clock\nif every station is off by\na few Hz. Normally 0.",
        .digits = 3, .first = 1},
    [FIRMWARE] = {"Version", &version, .help = "Firmware of the head unit,\nand of the main unit if it\ndiffers. Press: more",
        .open = show_version},
};

#define TOPIC(name, help, ...) {name, help, (const unsigned char[]){__VA_ARGS__, NONE}}
static const struct topic {
    const char *name, *help;
    const unsigned char *lines;                               /* NONE is behind the last one */
} topics[] = {
    {"Favorites", "Settings you use most. To\nadd one, go to it in its\ntopic and press PIN.", 0},
    TOPIC("Receive", "How loud and how wide you\nhear a station.", AGC, PREAMP, RF_GAIN, SQUELCH, FILTER_MODE, FILTER_WIDTH, FILTER_CENTER,
          FILTER_LOW, FILTER_HIGH),
    TOPIC("Noise", "Against hiss, whistles and\nstations close to yours.", DIGITAL_NR, BLANKER, BLANKER_LEVEL, BLANKER_WIDTH, AUTO_NOTCH, NOTCH,
          NOTCH_PITCH, NOTCH_WIDTH, NOTCH_FOLLOW, PEAK_FILTER, PEAK_WIDTH),
    TOPIC("CW", "Morse code: your key, how\nit sounds, the decoder and\nmessages.", SPEED, KEY_TYPE, SIDE_JACK, IAMBIC, DAH_RATIO,
          KEY_DEBOUNCE, STUCK_KEY, BREAK_IN, BREAK_IN_DELAY, RX_DELAY, CW_TONE, CW_VOLUME, SIDETONE, CW_DECODER, CW_VIEW, CW_TEXT, CW_MESSAGE),
    TOPIC("Voice", "Microphone, compressor,\nVOX and recorded messages.", MIC_GAIN, MIC_INPUT, COMPRESSOR, CLEAN_TX, VOX, VOX_GAIN, ANTI_VOX,
          VOX_DELAY, VOICE_MESSAGE),
    TOPIC("Transmit", "Power, antenna, split, and\nwhere you may send.", POWER, SWR_LIMIT, SWR_SWEEP, TUNER, SPLIT, TIME_LIMIT, LICENSE),
    TOPIC("Tuning", "The dial, both VFOs, RIT,\nXIT, and the BAND keys.", RIT, XIT, VFO_A_B, FAST_DIAL, DIAL_RETURNS, BAND_STACK),
    TOPIC("Display", "Scope, waterfall, colors,\nbrightness.", SPAN, AVERAGING, VFO_SCROLL, RECENTER, PALETTE, CONTRAST, DECODER, DAYLIGHT,
          BACKLIGHT, DIM_AFTER),
    TOPIC("Buttons", "Choose what the knobs and\nbuttons do when you hold\nthem.", KNOB, VOL, MW, AB, PRE, CMP, NB, MIC_UP_DOWN, MIC_F1, MIC_F2),
    TOPIC("System", "Battery, power on and off,\ncomputer sound, version.", BATTERY, LOW_POWER, POWER_ON, POWER_OFF, BEEP, AUX_IN, AUX_OUT, CLOCK,
          FIRMWARE),
};
enum { FAVORITES, TOPICS = sizeof topics / sizeof *topics };
