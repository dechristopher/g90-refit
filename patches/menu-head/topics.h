/* Everything there is to set, and what the menu says about it.
 *
 * The help has room for three lines of 26 small letters below the settings, in three colours, and no sentence goes from one colour into the next:
 *
 *     gray    what the setting is good for. The same whatever is chosen, whole sentences, each with a full stop
 *     green   what the present choice does. It begins on a line of its own with a capital, says it all without the gray line, and has no full
 *             stop at its end
 *     amber   something to do: mostly the button or the knob that gets there without the menu, or what is in the way of setting it now. Always
 *             the last of the three lines, and no full stop at its end
 *
 * A setting with something green has one gray line, so that nothing moves from one choice to the next. If it has something amber too, there is
 * one line for the green. A setting that shows colours has one line, because the colours need the rest. Write for somebody who has never
 * seen the setting, and say something that is worth reading for somebody who has.
 *
 * All that is said about a setting is one text, with | between its parts, and TEXT() has it packed (internal/firmware/texts.go):
 *
 *     TEXT("Name" "|What it is good for." "|Button: that gets there" "|What the first choice does" "|What the second one does" ...)
 *
 * What is behind the last part that is needed can be left out. A name has 18 letters at most together with the longest value. */

/* Favorites are saved by these numbers: new ones go last, and WAS_JACK_TEST is one that is no more. */
enum setting_number {
    NONE, FILTER_MODE, DIGITAL_NR, AUTO_NOTCH, NOTCH, NOTCH_PITCH, NOTCH_WIDTH, NOTCH_FOLLOW, PEAK_FILTER, PEAK_WIDTH, KEY_DEBOUNCE, SIDETONE,
    CLEAN_TX, LICENSE, FAST_DIAL, BAND_STACK, BACKLIGHT, VFO_SCROLL, PALETTE, DECODER, KNOB, VOL, MW, AB, PRE, CMP, NB, MIC_UP_DOWN, MIC_F1, MIC_F2,
    POWER_ON, POWER_OFF, BEEP, BATTERY, AUX_IN, AUX_OUT, CLOCK, FIRMWARE,
    AGC, PREAMP, RF_GAIN, SQUELCH, FILTER_WIDTH, FILTER_CENTER, FILTER_LOW, FILTER_HIGH, BLANKER, BLANKER_LEVEL, BLANKER_WIDTH, SPEED, KEY_TYPE,
    IAMBIC, DAH_RATIO, BREAK_IN, BREAK_IN_DELAY, CW_TONE, CW_VOLUME, CW_DECODER, CW_MESSAGE, MIC_GAIN, MIC_INPUT, COMPRESSOR, VOX, VOX_GAIN, ANTI_VOX,
    VOX_DELAY, VOICE_MESSAGE, POWER, SWR_LIMIT, SPLIT, TUNER, RIT, XIT, SPAN, AVERAGING, VFO_A_B, RX_DELAY, WAS_JACK_TEST, SIDE_JACK, DAYLIGHT,
    DIM_AFTER, LOW_POWER, CW_VIEW, STUCK_KEY, TIME_LIMIT, SWR_SWEEP, DIAL_RETURNS, RECENTER, CONTRAST, CW_TEXT, COUNTRY, DE_FUNC, BUTTON_POWER, F_PRE, F_VM,
    FUNC_WINK, FM_TONE, FM_SHIFT, FM_DEVIATION, LINES
};

enum part { NAME, PURPOSE, BUTTON, FIRST_CHOICE };

/* Who knows what the green line says. The first ones have something for each choice, so the list of the choices can show it, too. The last two
 * have nothing green, but may have a reason in amber. */
enum speaker { NOBODY, EACH_CHOICE, WHAT_A_BUTTON_DOES, WHAT_A_KNOB_DOES, WHAT_F1_AND_F2_DO, WHAT_FUNC_DOES, THE_MESSAGE, WHY_NO_FILTER, WHY_NO_LIMIT };

static const char *const shared[] = {                         /* from WHAT_A_BUTTON_DOES on, for several settings. In the order of define.h */
    TEXT("Send CW, or only practice" "|Next way to set the filter" "|Removes ticking noise" "|LSB or USB, CW or CWR" "|Straight key or paddle"
         "|Both to 0, then back" "|Scope shows all, and back" "|Opens its four settings" "|Cuts out one whistle" "|One CW station stands out"
         "|Tunes to the CW you hear" "|Less hiss behind signals" "|Removes whistles in SSB" "|The screen made for CW" "|Sends on the other VFO"
         "|Dark on a light screen" "|To low power, and back" "|Opens your favorites"),
    TEXT("Tunes 100 kHz a click" "|Tunes 10 kHz a click" "|Tunes 1 kHz a click" "|Moves only your receiver" "|Moves only your signal"
         "|How wide the filter is" "|Where the filter sits" "|The lowest pitch you hear" "|The highest pitch you hear" "|Notch. While on, hold: off"
         "|Silence below this signal" "|How much power you send" "|How sensitive it receives" "|How much the scope shows" "|Speed of the CW keyer"
         "|Pitch of the CW you hear" "|Loudness of your keying" "|How loud your mic is"),
    TEXT("Preamp, attenuator or none" "|Sends on the other VFO" "|Removes ticking noise" "|Makes your voice stronger" "|How fast volume adapts"),
};
_Static_assert(HELD_END == 19 && TURN_END == 19, "each of them has its words in shared[]");
#define HOLDS_FOR_A_MESSAGE TEXT("Send it: hold MODE left" "|Send it: hold MODE right" "|Send it: hold BAND left" "|Send it: hold BAND right")

/* What a press of a knob does, if it is something special */
enum opens { NO_PAGE_OF_ITS_OWN, MESSAGE_PAGE, SWEEP_PAGE, VERSION_PAGE };

static const struct line {
    const char *text;                                         /* see above */
    const struct setting *setting;                            /* one of ours, or 0: */
    unsigned stocks : 6;                                      /* one of fields[] in stock.h, from 1 on */
    unsigned says : 4, page : 2;                              /* enum speaker, enum opens */
    unsigned held : 5, knob : 5;                              /* its number as something that a held button or knob can do, see define.h */
    unsigned digits : 2, first : 2, zeros : 1;                /* of a number: how many a press goes through, the one to begin with, those behind */
    unsigned group : 1;                                       /* others beside it can change with it */
} lines[LINES] = {
#define OURS(name) .setting = &name
#define STOCKS(field) .stocks = 1 + (field)
    [AGC] = {TEXT("AGC" "|Evens out loud and weak." "|Button: AGC" "|You do it, with RF Gain" "|Slow, restful for voice" "|Quick, best for CW"
                  "|Fast in CW, medium in SSB"), STOCKS(AGC_SPEED), .says = EACH_CHOICE},
    [PREAMP] = {TEXT("PRE/ATT" "|Boosts or weakens signals." "|Button: PRE" "|Straight from the antenna" "|Stronger, for quiet bands"
                     "|Weaker, against overload"), STOCKS(PRE_ATT), .says = EACH_CHOICE},
    [RF_GAIN] = {TEXT("RF Gain" "|Turn it down until noise\nfades and stations stay." "|Button: hold AGC"), STOCKS(RF_LEVEL), .knob = TURN_RF_GAIN,
                .digits = 2, .first = 1},
    [SQUELCH] = {TEXT("Squelch" "|Silent until the S-meter\nshows about this much."), STOCKS(SQL_LEVEL), .knob = TURN_SQUELCH},
    [FILTER_MODE] = {TEXT("Filter Mode" "|How you set the filter." "|" "|Overlap of two filters" "|Width. Press for center"
                          "|Low end. Press for high"), OURS(filter_mode), .says = EACH_CHOICE, .held = HELD_FILTER_MODE, .group = 1},
    [FILTER_WIDTH] = {TEXT("Filter Width" "|In Hz. Narrow keeps others\nout. Voice 2400, CW 500."), OURS(filter_settings[WIDTH]),
                      .says = WHY_NO_FILTER, .knob = TURN_WIDTH, .group = 1},
    [FILTER_CENTER] = {TEXT("Filter Center" "|The middle in Hz. Move it\naway from other stations."), OURS(filter_settings[CENTRE]),
                      .says = WHY_NO_FILTER, .knob = TURN_CENTER, .group = 1},
    [FILTER_LOW] = {TEXT("Filter Low" "|The lowest pitch in Hz.\nRaise it against hum."), OURS(filter_settings[LOW]), .says = WHY_NO_FILTER,
                   .knob = TURN_LOW, .group = 1},
    [FILTER_HIGH] = {TEXT("Filter High" "|The highest pitch in Hz.\nLower it against hiss."), OURS(filter_settings[HIGH]), .says = WHY_NO_FILTER,
                    .knob = TURN_HIGH, .group = 1},

    [DIGITAL_NR] = {TEXT("Digital NR" "|Less hiss behind signals." "|" "|Everything as it comes in" "|A little less hiss" "|Much less hiss"
                         "|Least hiss, weak ones fade"), OURS(noise_reduction), .says = EACH_CHOICE, .held = HELD_DIGITAL_NR},
    [BLANKER] = {TEXT("Noise Blanker" "|Cuts out ticking, as from\na fence. Not in AM or FM." "|Button: NB"), STOCKS(NB_ON),
                .held = HELD_NOISE_BLANKER},
    [BLANKER_LEVEL] = {TEXT("NB Level" "|Higher removes more ticks.\nToo high distorts voices." "|Button: NB 2 times"), STOCKS(NB_LEVEL)},
    [BLANKER_WIDTH] = {TEXT("NB Width" "|Higher for longer ticks.\nToo high distorts voices." "|Button: NB 3 times"), STOCKS(NB_WIDTH)},
    [AUTO_NOTCH] = {TEXT("Auto Notch" "|Finds steady whistles and\nremoves them. SSB only."), OURS(automatic_notch), .held = HELD_AUTO_NOTCH},
    [NOTCH] = {TEXT("Notch" "|Cuts out one whistle or\nstation that you choose."), OURS(notch_settings[0]), .held = HELD_NOTCH_ON_OFF,
               .knob = TURN_NOTCH},
    [NOTCH_PITCH] = {TEXT("Notch Pitch" "|Turn on Notch, then change\nthis until it is gone."), OURS(notch_settings[1]), .held = HELD_NOTCH,
                     .knob = TURN_NOTCH, .digits = 2, .first = 1, .zeros = 1},
    [NOTCH_WIDTH] = {TEXT("Notch Width" "|100 or 200 for a whistle,\n500 or more for a station."), OURS(notch_settings[2]), .held = HELD_NOTCH},
    [NOTCH_FOLLOW] = {TEXT("Notch Follow" "|What tuning does to Notch." "|" "|It stays at one pitch" "|It moves with the whistle"),
                      OURS(notch_settings[3]),
                     .says = EACH_CHOICE, .held = HELD_NOTCH},
    [PEAK_FILTER] = {TEXT("Peak Filter" "|CW only: the station you\ntuned to stands out."), OURS(peak_settings[0]), .held = HELD_PEAK},
    [PEAK_WIDTH] = {TEXT("Peak Width" "|Narrow is quieter, but\nneeds careful tuning."), OURS(peak_settings[1]), .held = HELD_PEAK},

    [SPEED] = {TEXT("Speed" "|Words a minute, for your\npaddle and the messages." "|Button: KEY"), STOCKS(WPM), .knob = TURN_SPEED},
    [KEY_TYPE] = {TEXT("Key Type" "|What you send with." "|Button: KEY 2 times" "|Straight key or bug" "|Paddle, sides as wired" "|Paddle, sides swapped"),
                 STOCKS(KEY), .says = EACH_CHOICE, .held = HELD_KEY_TYPE},
    [SIDE_JACK] = {TEXT("Side Jack" "|What the side jack is for." "|Set before you plug it in" "|A computer, for CAT" "|A second paddle"
                        "|A straight key or bug"), OURS(side_jack), .says = EACH_CHOICE},
    [IAMBIC] = {TEXT("Iambic Mode" "|What a squeeze ends with." "|Button: KEY 3 times" "|The dit or dah being sent" "|One more dit or dah"),
               STOCKS(MODE_A_B), .says = EACH_CHOICE},
    [DAH_RATIO] = {TEXT("Dah Ratio" "|A dah is as long as this\nmany dits. 3.0 is usual." "|Button: KEY 6 times"), STOCKS(RATIO)},
    [BREAK_IN] = {TEXT("Break-In" "|What your key does (QSK)." "|Button: KEY 4 times" "|Practice. Hold PTT to send" "|Transmits when you key"),
                 STOCKS(BREAK_IN_ON), .says = EACH_CHOICE, .held = HELD_BREAK_IN},
    [BREAK_IN_DELAY] = {TEXT("BK Delay" "|Receives again this long\nafter a dit. 0: near QSK." "|Button: KEY 5 times"), OURS(break_in_delay)},
    [RX_DELAY] = {TEXT("RX Delay" "|Silence after you send CW.\nLower hears more, but may\nclick. Usual: 53 ms."), OURS(rx_delay)},
    [CW_TONE] = {TEXT("CW Tone" "|Pitch of your keying, and\nof a station tuned right." "|Button: FUNC, KEY 2 times"), STOCKS(TONE_HZ),
                .knob = TURN_TONE},
    [CW_VOLUME] = {TEXT("CW Volume" "|How loud you hear your\nown keying. Usual: 50 %." "|Button: FUNC, KEY"), OURS(cw_volume),
                   .knob = TURN_CW_VOLUME},
    [CW_DECODER] = {TEXT("CW Decoder" "|Shows CW as text, what you\nhear and what you send." "|Button: hold KEY"), STOCKS(DECODER_ON)},
    [CW_VIEW] = {TEXT("CW Focus" "|For CW only: a tall\nwaterfall, text and icons."), OURS(cw_view), .held = HELD_CW_FOCUS},
    [CW_TEXT] = {TEXT("Decoder Style" "|Decoded text in CW Focus." "|" "|One thin line that moves" "|Two lines of large letters"), OURS(cw_text),
                .says = EACH_CHOICE},
    [CW_MESSAGE] = {TEXT("CW Message" "|Press to write or change."), OURS(messages[IN_CW]), .says = THE_MESSAGE, .page = MESSAGE_PAGE},
    [KEY_DEBOUNCE] = {TEXT("Key Debounce" "|Ignores contacts that\nbounce. Raise it if dits\nare doubled or broken up."), OURS(key_debounce)},
    [STUCK_KEY] = {TEXT("Stuck Key" "|If your key stays down for\nthis long, sending stops\nuntil you let it go."), OURS(stuck_key)},
    [SIDETONE] = {TEXT("Sidetone" "|How you hear your keying." "|" "|Smooth, without clicks" "|Smooth and fuller"
                       "|Xiegu's, a bit harsher"), OURS(sidetone_sound), .says = EACH_CHOICE},

    [MIC_GAIN] = {TEXT("Mic Gain" "|How strongly the mic picks\nyou up. Too high distorts." "|Button: FUNC, POW"), STOCKS(MIC_LEVEL),
                .knob = TURN_MIC_GAIN},
    [MIC_INPUT] = {TEXT("Mic Input" "|What you transmit." "|Button: FUNC, POW 2 times" "|The microphone" "|Sound from the ACC socket"),
                  STOCKS(LINE_IN), .says = EACH_CHOICE},
    [COMPRESSOR] = {TEXT("Compressor" "|Makes your voice carry\nbetter when you are weak." "|Button: CMP"), STOCKS(CMP_ON)},
    [VOX] = {TEXT("VOX" "|Transmits when you speak,\nwithout pressing PTT." "|Button: FUNC, VOL"), STOCKS(VOX_ON)},
    [VOX_GAIN] = {TEXT("VOX Gain" "|Raise it until it starts\nat your normal voice." "|Button: FUNC, VOL 2 times"), STOCKS(VOX_LEVEL), .digits = 2,
                 .first = 1},
    [ANTI_VOX] = {TEXT("Anti-VOX" "|Raise it if the speaker\nmakes it transmit." "|Button: FUNC, VOL 3 times"), STOCKS(VOX_ANTI), .digits = 2,
                 .first = 1},
    [VOX_DELAY] = {TEXT("VOX Delay" "|How long it still sends\nwhen you stop speaking." "|Button: FUNC, VOL 4 times"), STOCKS(VOX_TIME)},
    [VOICE_MESSAGE] = {TEXT("Voice Message" "|Press to record or play."), OURS(messages[BY_VOICE]), .says = THE_MESSAGE, .page = MESSAGE_PAGE},
    [CLEAN_TX] = {TEXT("Clean TX" "|Keeps loud words from\nspreading onto stations\nnext to you."), OURS(clean_tx)},

    [POWER] = {TEXT("Power" "|20 W need 13.8 V or more.\nAM sends a quarter of it." "|Button: POW"), OURS(sent_power), .knob = TURN_POWER},
    [BUTTON_POWER] = {TEXT("Low Power" "|A button takes you to this\npower, and back again." "|Choose a button in Buttons"), OURS(button_power),
                      .held = HELD_LOW_POWER},
    [SWR_LIMIT] = {TEXT("SWR Limit" "|It warns you above this:\nyour antenna is no match." "|Button: POW 2 times"), STOCKS(SWR_THR)},
    [SWR_SWEEP] = {TEXT("SWR Sweep" "|Shows at which frequencies\nyour antenna is good." "|Button: hold POW"), OURS(sweep_line), .page = SWEEP_PAGE},
    [SPLIT] = {TEXT("Split" "|Receive on this VFO, send\non the other one." "|Button: FUNC, AGC"), STOCKS(SPLIT_ON), .held = HELD_SPLIT, .group = 1},
    [TUNER] = {TEXT("Tuner" "|Matches your antenna. Hold\nTUNE to find the match." "|Button: TUNE"), STOCKS(TUNER_ON)},
    [TIME_LIMIT] = {TEXT("TX Limit" "|The longest you can talk\nor send data in one go. It\nstops a mic that is stuck."), OURS(time_limit)},
    [COUNTRY] = {TEXT("Country" "|Whose bands and licenses\ncount. If yours is not\nthere, take its region."), OURS(country)},
    [LICENSE] = {TEXT("License" "|The frequency turns amber\nwhere this license may not\nsend. It only warns."), OURS(license)},

    [FM_TONE] = {TEXT("FM Tone" "|Opens a repeater (CTCSS).\nUsed in FM from 29 MHz up.\nYou do not hear it."), OURS(fm_tone)},
    [FM_SHIFT] = {TEXT("FM Shift" "|For FM repeaters on 10 m." "|" "|You send on the dial" "|From 29.61 MHz up you send\n100 kHz below the dial"),
                  OURS(fm_shift), .says = EACH_CHOICE},
    [FM_DEVIATION] = {TEXT("FM Deviation" "|How loud others hear you." "|" "|As Xiegu has it, quieter" "|As most repeaters want it.\nOnly from 29 MHz up"),
                      OURS(fm_deviation), .says = EACH_CHOICE},

    [RIT] = {TEXT("RIT" "|Moves what you hear. You\nstill send on the dial." "|Button: hold DIAL"), OURS(offsets[0]), .knob = TURN_RIT, .digits = 3,
            .first = 2},
    [XIT] = {TEXT("XIT" "|Moves what you send. You\nstill hear on the dial." "|Button: FUNC, hold DIAL"), OURS(offsets[1]), .knob = TURN_XIT,
             .digits = 3,
            .first = 2},
    [FAST_DIAL] = {TEXT("Fast Dial" "|Spin fast to tune further." "|" "|Every click the same" "|Up to 4 times as far"
                        "|Up to 8 times as far" "|Up to 16 times as far"), OURS(fast_dial), .says = EACH_CHOICE},
    [DIAL_RETURNS] = {TEXT("Dial Returns" "|How long POW, KEY and such\nkeep the dial. 3 s on air.\nRIT, XIT and notch: 15 s."), OURS(dial_returns)},
    [VFO_A_B] = {TEXT("Separate VFOs" "|What the A/B key switches." "|" "|Frequency, mode, PRE/ATT,\nAGC. All else is shared"
                      "|Volume, RIT, XIT, span,\naveraging and filters too" "|All of Basic, plus notch,\npeak, noise, step, scroll"), OURS(vfo_a_b),
                .says = EACH_CHOICE},
    [BAND_STACK] = {TEXT("Band Stack" "|Where the BAND keys stop." "|" "|On the ham bands" "|Also in between, where you\nhave listened before"),
                   STOCKS(BANDS), .says = EACH_CHOICE},

    [SPAN] = {TEXT("Span" "|How much of the band the\nscope shows." "|Button: FUNC, LOCK"), OURS(span), .knob = TURN_SPAN},
    [AVERAGING] = {TEXT("Averaging" "|Higher: a calmer scope and\na slower waterfall." "|Button: FUNC, LOCK 2 times"), STOCKS(AVE)},
    [BACKLIGHT] = {TEXT("Backlight" "|How bright the screen is.\nPress LOCK to dim it. Less\nsaves power."), STOCKS(LIGHT_LEVEL),
                  .digits = 2, .first = 2},
    [VFO_SCROLL] = {TEXT("VFO Scroll" "|What moves when you tune." "|" "|Stations move and leave\nslanted trails below"
                         "|Stations move, and their\ntrails below are straight" "|The scope stands still,\nthen slides at its edge"
                         "|The scope stands still,\nthen jumps at its edge"), OURS(vfo_scroll), .says = EACH_CHOICE},
    [RECENTER] = {TEXT("Recenter" "|For Push and Page: if you\nstop tuning for this long,\nthe view glides back."), OURS(recenter)},
    [DAYLIGHT] = {TEXT("Daylight" "|Dark on a light screen, to\nread it in bright sun."), OURS(daylight), .held = HELD_DAYLIGHT},
    [DIM_AFTER] = {TEXT("Dim After" "|If you touch nothing for\nthis long, the screen dims\nto save power."), OURS(dim_after)},
    [PALETTE] = {TEXT("Palette" "|Scope & waterfall colors."), OURS(scope_colours)},
    [CONTRAST] = {TEXT("Contrast" "|Weak signals get clearer."), OURS(contrast)},
    [DECODER] = {TEXT("Text Color" "|Color of the decoded CW."), OURS(text_colour)},

    [KNOB] = {TEXT("KNOB" "|What the filter knob does." "|Press: filter. Hold: back"), OURS(knob_settings[0]), .says = WHAT_A_KNOB_DOES},
    [VOL] = {TEXT("VOL" "|What VOL does when held." "|Hold, turn. Press: volume"), OURS(knob_settings[1]), .says = WHAT_A_KNOB_DOES},
#define HOLD(which, name) \
    {TEXT(name "|What holding " name " does." "|Shortcut: FUNC, hold " name), OURS(button_settings[which]), .says = WHAT_A_BUTTON_DOES}
    [MW] = HOLD(0, "MW"),
    [AB] = HOLD(1, "A/B"),
    [PRE] = HOLD(2, "PRE"),
    [CMP] = HOLD(3, "CMP"),
    [NB] = HOLD(4, "NB"),
    [F_PRE] = {TEXT("F+PRE" "|What FUNC, then PRE does." "|FUNC, hold PRE, then NEXT"), OURS(after_func[0]), .says = WHAT_FUNC_DOES},
    [F_VM] = {TEXT("F+VM" "|What FUNC, then VM does." "|Shortcut: FUNC, hold VM"), OURS(after_func[1]), .says = WHAT_FUNC_DOES},
    [MIC_UP_DOWN] = {TEXT("Mic Up/Dn" "|What UP and DOWN on the\nhand mic change."), STOCKS(UP_DOWN)},
    [MIC_F1] = {TEXT("Mic F1" "|What F1 on the mic does."), STOCKS(F1), .says = WHAT_F1_AND_F2_DO},
    [MIC_F2] = {TEXT("Mic F2" "|What F2 on the mic does."), STOCKS(F2), .says = WHAT_F1_AND_F2_DO},

    [POWER_ON] = {TEXT("Power On" "|How the screen starts." "|" "|A line opens to the logo" "|The logo is put together"
                       "|The logo out of static" "|The light comes up slowly" "|The logo"), OURS(power_on), .says = EACH_CHOICE},
    [POWER_OFF] = {TEXT("Power Off" "|How the screen goes off." "|" "|Like an old TV" "|The stations fade away" "|BYE"), OURS(power_off),
                  .says = EACH_CHOICE},
    [BEEP] = {TEXT("Power Beep" "|Sound at power-on and off." "|" "|No sound" "|A tune" "|Two dits when it goes off"),
             OURS(on_off_beep), .says = EACH_CHOICE},
    [BATTERY] = {TEXT("Battery" "|Warns when yours runs low." "|" "|Amber 12.0 V, red 11.5 V" "|Amber 11.1 V, red 10.8 V"
                      "|Amber 12.2 V, red 11.8 V" "|No warning"), OURS(battery_type), .says = EACH_CHOICE},
    [LOW_POWER] = {TEXT("Low Batt Power" "|The most it sends when the\nvoltage has turned red."), OURS(low_power), .says = WHY_NO_LIMIT},
    [DE_FUNC] = {TEXT("De-FUNC" "|How long FUNC waits for a\nkey before it turns off."), OURS(func_off)},
    [FUNC_WINK] = {TEXT("FUNC Wink" "|The FUNC light winks while\nFUNC waits for a key."), OURS(func_wink)},
    [AUX_IN] = {TEXT("AUX IN Volume" "|For digital modes: sound\nfrom the computer that you\ntransmit. Socket: ACC."), STOCKS(AUX_IN_LEVEL)},
    [AUX_OUT] = {TEXT("AUX OUT Volume" "|For digital modes: what\nthe computer hears from\nthe radio. Socket: ACC."), STOCKS(AUX_OUT_LEVEL)},
    [CLOCK] = {TEXT("RCLK Tune" "|Corrects the radio's clock\nif every station is off by\na few Hz. Normally 0."), STOCKS(RCLK), .digits = 3,
              .first = 1},
    [FIRMWARE] = {TEXT("Version" "|Firmware of the head, and\nof the main if it differs." "|Press for more"), OURS(version),
                  .page = VERSION_PAGE},
};

#define TOPIC(name, help, ...) {TEXT(name "|" help), (const unsigned char[]){__VA_ARGS__, NONE}}
/* In each topic what is needed often comes first, and what belongs to a setting comes right behind it. */
static const struct topic {
    const char *text;                                         /* its NAME and PURPOSE */
    const unsigned char *lines;                               /* NONE is behind the last one */
} topics[] = {
    {TEXT("Favorites" "|Settings you use most. To\nadd one, go to it in its\ntopic and press PIN."), 0},
    TOPIC("Receive", "How loud and how wide you\nhear a station.", AGC, RF_GAIN, PREAMP, FILTER_MODE, FILTER_WIDTH, FILTER_CENTER, FILTER_LOW,
          FILTER_HIGH, SQUELCH),
    TOPIC("Noise", "Against hiss, whistles and\nstations close to yours.", DIGITAL_NR, AUTO_NOTCH, NOTCH, NOTCH_PITCH, NOTCH_WIDTH, NOTCH_FOLLOW,
          PEAK_FILTER, PEAK_WIDTH, BLANKER, BLANKER_LEVEL, BLANKER_WIDTH),
    TOPIC("CW", "Morse code: your key, its\ntone, decoder, messages.", SPEED, CW_MESSAGE, CW_TONE, CW_VOLUME, SIDETONE,
          BREAK_IN, BREAK_IN_DELAY, RX_DELAY, CW_VIEW, CW_DECODER, CW_TEXT, DECODER, KEY_TYPE, IAMBIC, DAH_RATIO, SIDE_JACK, KEY_DEBOUNCE, STUCK_KEY),
    TOPIC("Voice", "Microphone, VOX, messages,\nand sound from a computer.", MIC_GAIN, COMPRESSOR, CLEAN_TX, VOICE_MESSAGE, VOX,
          VOX_GAIN, VOX_DELAY, ANTI_VOX, MIC_INPUT, AUX_IN, AUX_OUT),
    TOPIC("Transmit", "Power, antenna, repeaters,\nand where you may send.", POWER, BUTTON_POWER, TUNER, SWR_SWEEP, SWR_LIMIT, TIME_LIMIT, FM_TONE,
          FM_SHIFT, FM_DEVIATION, COUNTRY, LICENSE),
    TOPIC("Tuning", "The dial, both VFOs, RIT,\nXIT, split, BAND keys.", RIT, XIT, SPLIT, FAST_DIAL, DIAL_RETURNS, BAND_STACK, VFO_A_B),
    TOPIC("Display", "Scope, waterfall, colors,\nbrightness.", SPAN, AVERAGING, CONTRAST, PALETTE, VFO_SCROLL, RECENTER, DAYLIGHT, BACKLIGHT,
          DIM_AFTER),
    TOPIC("Buttons", "Your own functions for the\nknobs, held buttons, hand\nmic, and FUNC + PRE or VM.", KNOB, VOL, MW, AB, PRE, CMP, NB,
          F_PRE, F_VM, MIC_UP_DOWN, MIC_F1, MIC_F2),
    TOPIC("System", "Battery, FUNC, turning on\nand off, version.", BATTERY, LOW_POWER, DE_FUNC, FUNC_WINK, POWER_ON, POWER_OFF, BEEP, CLOCK, FIRMWARE),
};
enum { FAVORITES, TOPICS = sizeof topics / sizeof *topics };
