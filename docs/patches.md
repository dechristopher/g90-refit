<!-- Made by `go run ./cmd/docs maps` from docs/memory.toml and patches/. Change those, and run it again. -->

# All patches

In the order in which the build tool applies them. [architecture.md](architecture.md) explains the columns, and [findings.md](findings.md) describes what each patch does and how it was tested.

- **Bytes:** what the patch adds behind the firmware. In the head, code and texts that an earlier patch has already are not added again, so a different order gives different numbers.
- **Sites:** how many places it changes in Xiegu's firmware.
- **Replaces:** functions of earlier patches that it replaces.
- **Uses:** patches whose functions it calls. They must come before it.

## Head unit: 41 patches, 86,556 bytes

| Patch | Bytes | Sites | Replaces | Uses | Purpose |
|---|---:|---:|---|---|---|
| `fault-head` | 24 | 1 |  |  | If the program of this unit fails, the unit starts again. In stock the screen stands still then and POWER does nothing. |
| `zoom-head` | 1,474 | 4 |  |  | FFT Scale becomes SPAN: 16 steps from 48 kHz to 1.6 kHz, each with a grid in round numbers, the passband drawn to scale and moved by RIT, a line at the transmit frequency. Needs zoom-main. |
| `filter-head` | 3,065 | 8 |  |  | Adds 'Filter Mode: Stock / Simple / Edges' to the system menu. Simple sets width and centre of the filter directly, Edges its low and high end. |
| `keyer-head` | 5,036 | 9 |  |  | Four CW messages: hold MODE or BAND to send, FUNC then the same key to edit. The same page for the callsign. The system menu has the debounce time for a straight key. Needs keyer-main. |
| `voice-head` | 3,265 |  | `send_voice` in keyer-head, `edit_voice` in keyer-head, `voice_word` in keyer-head, `voice_trouble` in keyer-head |  | Four voice messages. In LSB, USB, AM and FM, holding MODE or BAND sends one, and FUNC with the same key opens its page: record, listen, save, delete, repeat. Goes after keyer-head, and needs voice-main in the main unit. |
| `tone-head` | 0 | 1 |  |  | CW tone down to 300 Hz instead of 500. |
| `sidetone-head` | 120 |  | `sidetone_code` in keyer-head |  | The sound of the sidetone for the system menu: Soft, Warm or Stock. Needs keyer-head before it, menu-head after it, and sidetone-main. |
| `cwvolume-head` | 424 | 7 |  |  | CW volume in percent, finer and down to 15 dB below stock's 1. Needs menu-head after it, cwvolume-main and sidetone-main. |
| `clean-head` | 103 |  | `clean_code` in keyer-head |  | Clean TX On or Off for the system menu. Needs keyer-head before it, menu-head after it, and clean-main. |
| `colour-head` | 1,545 | 6 |  |  | System menu: a palette for the scope and the waterfall, and a colour for the decoder's text. Goes before xit-head and decoder-head. |
| `blend-head` | 472 | 1 |  |  | The scope is painted in a fraction of the time: the see-through columns under the curve no longer take 14 calls of the graphics library for each pixel. Every pixel is the same as before. |
| `xit-head` | 336 | 7 |  |  | FUNC, then hold the dial: XIT, -500 to 500 Hz. Needs xit-main. |
| `decoder-head` | 686 | 4 |  | colour-head | CW decoder: the text enters at the right and moves left, in a lower bar below 11 rows of waterfall. The spectrum is 6 rows shorter meanwhile. |
| `define-head` | 1,652 | 4 |  | filter-head, cwvolume-head, xit-head | Twelve more functions for User define: Freq 10 kHz and 1 kHz, RIT, XIT, Filter Width, Center, Low and High, Notch Pitch, CW Tone and Volume, Mic Gain. Needs filter-head and xit-head before it, and menu-head after it. |
| `saved-head` | 2,886 | 7 | `callsign_is_saved` in keyer-head | filter-head | Every setting is saved within a second or so, and nothing is erased when the power fails. Room for more settings of ours. And the callsign is still there after flashing. Needs keyer-head before it. |
| `notch-head` | 2,651 |  | `notch_code` in keyer-head, `press_used` in keyer-head, `notch_dial` in xit-head, `before_lines` in zoom-head, `before_popup` in zoom-head, `pitch_of_notch` in define-head, `its_function_ends` in filter-head |  | Notch filter: its settings on the dial, its place on the scope, and what the main unit has to know. Needs zoom-head, keyer-head, xit-head and saved-head before it, and button-head after it. |
| `peak-head` | 708 | 1 | `peak_code` in keyer-head | define-head | Peak filter around the CW tone: on, off, its width, and how it looks in the filter icon. Needs keyer-head and define-head before it, and button-head after it. |
| `autotune-head` | 455 |  | `ask_code` in keyer-head | define-head | CW Auto Tune: moves the dial, or RIT if it is on, so that the station that is heard is at the CW tone. Needs decoder-main, and keyer-head and define-head before it, and button-head after it. |
| `noise-head` | 1,011 | 1 | `noise_code` in keyer-head, `before_signs` in zoom-head | define-head | Noise reduction and automatic notch: on, off, how much, and two signs on the main screen. Needs zoom-head, keyer-head and define-head before it, button-head and menu-head after it. |
| `volume-head` | 714 | 5 |  | define-head, notch-head | 39 even volume steps and a solid bar. Hold VOL: user define 2; FUNC, then hold: choose it. Needs keyer-head, define-head and volume-main. |
| `button-head` | 1,752 |  | `button_held` in keyer-head, `press_used_too` in keyer-head, `after_func_pressed` in keyer-head, `is_to_be_changed` in keyer-head | filter-head, define-head, notch-head, peak-head, autotune-head, noise-head | Hold MW, A/B, PRE, CMP or NB: user define 3 to 7. They switch Break-In, the filter mode, the noise blanker, the sideband, the key type, RIT and XIT, a wide span, the notch or the peak filter, tune to a CW station, or open the settings of the notch. FUNC, then hold: choose it. FUNC, then PRE or VM can do the same things. Needs zoom-head, filter-head, keyer-head, xit-head, define-head, notch-head, peak-head and autotune-head before it. |
| `voltage-head` | 864 | 2 | `power_code` in keyer-head, `news_code` in keyer-head |  | The supply voltage turns amber and then red as the battery runs down, and then less power is sent if wanted. The system menu has the kind of battery. Needs keyer-head and saved-head. |
| `milliwatt-head` | 476 | 1 | `less_code` in keyer-head | define-head | The power goes down to 0.5, 0.2 and 0.1 W. clean-main does it. And the power that the button function Low Power goes to. Needs keyer-head, define-head and voltage-head before it. |
| `fm-head` | 728 |  | `repeater_code` in keyer-head, `to_the_input` in zoom-head |  | FM Tone, FM Shift and FM Deviation, for repeaters on 10 m. Needs zoom-head and keyer-head before it, license-head, usual-head and menu-head after it, and fm-main. |
| `boot-head` | 1,063 | 3 |  |  | The start-up screen has the logo of G90 Refit instead of Xiegu's, and the version. A saved callsign stays. |
| `knob-head` | 452 | 4 |  |  | A knob with a worn or dirty contact no longer steps the wrong way. Clicks of a good knob count as in stock. |
| `daylight-head` | 408 |  |  |  | A dark picture on a light screen, to read it in the sun. Needs saved-head before it, and power-head, which has the way to the screen, and menu-head after it. |
| `dim-head` | 373 | 1 |  |  | The light goes down when nobody touches the radio for a while. Needs saved-head before it and menu-head after it. |
| `power-head` | 4,381 | 12 | `beep_code` in keyer-head, `logo_begins` in boot-head | daylight-head | Moving pictures when switching on and off, and "dit dit" for the beep. Needs keyer-head, boot-head and daylight-head before it, menu-head after it, and power-main for the dits. |
| `dial-head` | 1,022 | 1 | `dial_speed` in define-head |  | Fast Dial: Off, Low, Medium or High. Spun quickly, the dial goes further with each click. Dial Returns: how soon it tunes again. De-FUNC: how soon FUNC goes off by itself. FUNC Wink: its light winks until then. Needs define-head and saved-head before it and menu-head after it. |
| `license-head` | 3,929 | 7 | `before_digits` in zoom-head, `behind_lines` in zoom-head, `row_made` in decoder-head | xit-head, fm-head | The frequency turns amber where a license may not transmit in this mode, in ten countries and regions, and dashed lines show where that is. The VFO that is not in use is gray, and the tuned digit has its box only while the dial tunes. Needs zoom-head, xit-head and decoder-head before it and menu-head after it. |
| `cwview-head` | 13,573 | 13 | `whose_text` in decoder-head | zoom-head, colour-head, define-head, notch-head, volume-head, voltage-head, license-head | CW Focus: a screen of its own for CW, with large decoded text, a tall waterfall, a tuning line, icons, and windows that open over the waterfall. Goes after license-head and the patches whose settings it shows, and before scroll-head and menu-head. |
| `usual-head` | 1,323 | 15 | `usual_screen_passes` in cwview-head, `usual_screen_window` in cwview-head | colour-head, fm-head | Details of the usual screen: a sign while it transmits, larger values in the small windows, tidy numbers on the scope. Goes after cwview-head, which asks for them. |
| `scroll-head` | 1,565 | 1 | `scroll_code` in keyer-head, `take_levels` in cwview-head | colour-head | VFO Scroll: what scope and waterfall do when the dial turns. Center, Straight, Push or Page. Needs zoom-head, keyer-head and cwview-head before it, menu-head after it, and zoom-main. |
| `vfo-head` | 1,818 | 4 |  | filter-head, saved-head, volume-head, dial-head, cwview-head | Separate VFOs in the system menu: RIT, XIT, span, filters and more can be separate for VFO A and B. Needs keyer-head, saved-head, filter-head and notch-head before it, menu-head after it. |
| `stuck-head` | 700 | 1 |  |  | Stuck Key and TX Limit for the menu, and a window when one of them stops the transmitter. Needs keyer-head and saved-head before it, qsk-head and menu-head after it, and stuck-main. |
| `qsk-head` | 443 | 3 | `quick_code` in keyer-head | stuck-head | BK Delay, which stock calls QSK Time, with a real 0 besides stock's 50 ms, Break-In for the name of stock's QSK, and RX Delay for the menu. Needs keyer-head and stuck-head before it, menu-head after it, and keyer-main and settle-main. |
| `jack-head` | 998 | 1 |  |  | Side Jack: the CAT port on the side of the head can take a second key, a paddle or a straight key. Needs keyer-head and saved-head before it, menu-head after it, and keyer-main. |
| `tuner-head` | 453 | 2 |  | define-head, cwview-head | TUNE is over as soon as the main unit has finished, and a window says whether it has matched, and the SWR. Goes after define-head and cwview-head. |
| `meter-head` | 1,076 | 3 |  |  | The SWR as a number above its bar, while the radio transmits and for a moment after that, and red when it is high. The scale that does not count now is dimmed: power and SWR while it receives, signal while it transmits. |
| `menu-head` | 22,532 | 3 | `define_menu` in define-head, `started` in power-head, `do_later_one` in button-head | filter-head, keyer-head, sidetone-head, cwvolume-head, clean-head, colour-head, saved-head, notch-head, peak-head, noise-head, voltage-head, milliwatt-head, fm-head, daylight-head, dim-head, dial-head, license-head, cwview-head, scroll-head, vfo-head, stuck-head, qsk-head, jack-head | The system menu has ten topics with a list of settings each, an explanation for every setting, and favorites. The menus for User define list all choices. Five of the things that a button can do are here, too. Needs all patches with a setting before it, see topics.h. |

## Main unit: 23 patches, 56,265 bytes

| Patch | Bytes | Sites | Replaces | Uses | Purpose |
|---|---:|---:|---|---|---|
| `fault-main` | 60 | 1 |  |  | If the program of this unit fails, the unit starts again, unless the radio has just been switched off. Stock stands still then, and only without DC does it come back. |
| `zoom-main` | 6,112 | 11 |  |  | Fine frequency zoom, 48 kHz to 1.6 kHz. The dial frequency keeps its place when RIT moves and when transmitting, and with VFO Scroll the stations do when the dial turns. |
| `keyer-main` | 4,412 | 5 |  |  | Plays the CW messages that keyer-head sends. Any touch of the paddle or key stops them. Waits with the first element for the antenna relay. Remembers quick presses of the paddle, and debounces a straight key. Decodes the paddle for the editor, and all sent keying for the CW decoder. |
| `stuck-main` | 481 | 1 | `stuck` in keyer-main |  | Stops transmitting when a key or a PTT is stuck. Needs keyer-main before it, and stuck-head for the limits. |
| `xit-main` | 113 | 1 |  |  | Transmits at the dial frequency plus the XIT that xit-head sets, and 100 kHz lower if fm-head asks for it. |
| `volume-main` | 218 | 11 |  |  | Volume down to -29 dB instead of -6 dB, in even steps that volume-head sets. |
| `decoder-main` | 9,272 | 3 | `station` in keyer-main |  | A new CW decoder: finds the signal within 100 Hz of the CW tone and follows its strength and speed, 8 to 47 WPM. Also finds the station for CW Auto Tune. Goes after keyer-main. |
| `notch-main` | 1,340 |  | `notched` in decoder-main |  | Notch filter in the received audio, ahead of the AGC and the CW decoder, where the head says. Goes after decoder-main. |
| `peak-main` | 399 |  | `peak` in decoder-main |  | Peak filter around the CW tone in the received audio, ahead of the AGC, when the head says so. The CW decoder does not see it. Goes after decoder-main. |
| `noise-main` | 4,169 | 2 | `no_whistles` in decoder-main |  | Noise reduction behind the AGC, and an automatic notch for whistles in SSB ahead of it, when the head says so. Goes after decoder-main. |
| `settle-main` | 1,596 | 5 |  |  | The receiver is itself again at once after transmitting, and the sound fades in at power-on. |
| `relay-main` | 52 | 4 |  |  | After transmitting, the amplifier and the antenna relay go off before the radio is tuned to receive. In stock it is the other way round, and for a moment the transmitter is on another frequency. |
| `tone-main` | 356 | 2 |  |  | A test tone with the pitch of the CW tone when the CW volume or the CW tone changes. Stock plays 523 Hz, and only for the volume. |
| `clean-main` | 5,038 | 10 |  |  | Cleaner transmitting: curved CW edges of 6 ms, full CW power from the first dit, and for SSB a look-ahead limiter and steady power control, unless clean-head says no. |
| `sidetone-main` | 862 | 1 |  |  | The sidetone starts and ends softly instead of with a click, and has a warmer sound if sidetone-head says so. Needs keyer-main before it. |
| `cwvolume-main` | 10 | 2 |  |  | Notices the steps of the CW volume that cwvolume-head adds. Needs sidetone-main, which makes them. |
| `voice-main` | 5,244 | 2 | `last_in_block` in noise-main, `voice_message` in keyer-main, `add_to_sidetone` in sidetone-main |  | Four voice messages: records the microphone, keeps them in the upper half of the flash, and sends them. Goes after keyer-main, noise-main and sidetone-main. |
| `comm-main` | 1,340 | 1 | `every_pass` in voice-main | fault-main | Listens on the COMM jack: the page of the flasher saves the voice messages before it erases them, and puts them back. Goes after fault-main and voice-main. |
| `power-main` | 466 | 3 |  |  | When switching off: "dit dit" at the CW tone and the speed of the keyer, and the cut together with the picture, if power-head asks for them. |
| `meter-main` | 992 | 2 |  |  | The SWR on the screen is right: the sensors' diodes are taken into account. |
| `tuner-main` | 12,448 | 2 | `other_picture` in zoom-main | meter-main | The antenna tuner searches in a fraction of a second, and aims at the middle of what its sensors take for a match. Works without tuner-head. And it measures the SWR over a whole band if the head asks. |
| `fm-main` | 1,164 | 2 |  |  | FM for repeaters, when the head says so: a CTCSS tone under the voice, more deviation, and a filter against the repeater's own tone. And FM has the same volume with every width of the filter, and is no longer 20 dB quieter than SSB. |
| `version-main` | 121 | 4 |  |  | The main unit calls itself by the version in version.h, and says that it comes from V1.81 and when it was flashed. |
