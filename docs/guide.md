# Guide to Refit 2.0

The menu of the radio explains every setting, so you can use Refit without this guide. Read it to find out what is new and where it is.

- [What changes immediately](#what-changes-immediately)
- [Five things to try first](#five-things-to-try-first)
- [Knobs and buttons](#knobs-and-buttons)
- [The menu](#the-menu)
- [All settings](#all-settings)
- [CW Focus](#cw-focus)
- [Messages](#messages)
- [SWR sweep](#swr-sweep)

## What changes immediately

<img align="right" hspace="14" src="images/start.png" width="260" alt="The start-up screen with the logo, a callsign and the version">

After the update, the radio looks almost the same. Most new settings are off or do what the stock firmware does. These things are different:

- The first time you turn it on, the radio asks for your country and your license class. It then [marks the frequencies](#transmit) that you cannot use. If you do not want this, press EXIT. The radio does not ask again, but you can change both settings in the menu.
- The volume has 39 even steps. The highest step is as loud as before, and your radio keeps its volume.
- The knobs and some buttons have a second function when you [hold them](#knobs-and-buttons).
- The CW decoder, the antenna tuner and the SWR meter are new.
- The small windows use the same names as the menu. Warnings are amber or red.
- On the main screen, amber shows things that you can easily forget: the attenuator, AGC off, lock, split, and CW with Break-In off. What is not in use is gray: the other VFO, unless split is on, the scales for power and SWR when you receive, and the S-meter when you transmit.
- Your sidetone and the edges of your CW signal are a little softer. Clean TX is on for SSB. You can set Sidetone and Clean TX back to the stock behavior in the menu.
- If a Morse key stays closed for 10 seconds, the radio stops the transmission. For voice and data, it stops after 10 minutes. You can change both times or turn them off.
- The voltage becomes amber and then red when a LiFePO4 battery is low. If you use a different battery, set its type in System, Battery.
- The start-up screen shows the G90 Refit logo, your callsign if you saved one, and the version. The radio also has new pictures when you turn it off.
- The radio saves a setting about one second after you change it, and a loss of DC power does not reset it. The frequency is saved when you stay on it for 30 seconds.

<br clear="right">

## Five things to try first

1. Press FUNC, press LOCK, and turn the dial. The scope zooms in and out. To put this function on the filter knob, hold the knob until a list opens. Then select Span.
2. Hold FUNC to open the menu. Turn the dial to select a topic, and press the dial to open it.
3. If you operate CW, open the topic CW and turn on CW Focus.
4. Open the topic Receive and set Filter Mode to Simple. The filter knob now sets the width of the filter. Press the knob to set the center.
5. Hold POW and press SWEEP to see the SWR of your antenna.

## Knobs and buttons

A short press does the same as before. To use the second function, hold the control for a second.

| Hold | First function | To change the function |
|---|---|---|
| Volume knob | The knob tunes in steps of 100 kHz. Press it to set the volume again | Press FUNC, and then hold the knob |
| Filter knob | The knob stops setting the filter and does what you selected, as in the stock firmware | Hold the knob again |
| MW | Changes the filter mode | Press FUNC, and then hold MW |
| A/B | Turns Break-In on or off | Press FUNC, and then hold A/B |
| PRE | Shows all 48 kHz on the scope. Hold it again to go back | Press FUNC, and then hold PRE |
| CMP | Turns the peak filter on or off | Press FUNC, and then hold CMP |
| NB | Opens the notch filter. Turn the dial to change a setting, and press NB for the next one | Press FUNC, and then hold NB |
| MODE or BAND, left or right | Sends [message](#messages) 1, 2, 3 or 4 | Press FUNC, and then the button, to write or record the message |
| Dial | Sets RIT, as in the stock firmware | |
| FUNC, and then hold the dial | Sets XIT, which moves only your transmit frequency | |
| POW | Opens the [SWR sweep](#swr-sweep) | |
| VM | Opens the editor for [your callsign](#messages) | |

Two more functions need only short presses. They are not set at first:

| Press | First function | To change the function |
|---|---|---|
| FUNC, and then PRE | Opens a list. Select a function, and the two buttons do it from then on | Press FUNC, hold PRE, and press NEXT |
| FUNC, and then VM | The same | Press FUNC, and then hold VM |

You can put these functions on the two knobs: Freq 100 kHz, Freq 10 kHz, Freq 1 kHz, RIT, XIT, Filter Width, Filter Center, Filter Low, Filter High, Notch Pitch, Squelch, Power, RF Gain, Span, Speed, CW Tone, CW Volume, Mic Gain.

You can put these functions on the five buttons, and on FUNC with PRE or VM: Break-In, Filter Mode, Noise Blanker, Sideband, Key Type, RIT/XIT, Span Wide, Notch, Notch On/Off, Peak Filter, CW Auto Tune, Digital NR, Auto Notch, CW Focus, Split, Daylight, Low Power, Favorites.

- Notch Pitch turns the notch filter on when you turn the knob. Hold the same knob to turn the notch off. A press of the knob keeps the notch on. While the notch is on, press FUNC and then hold the knob to open the list of functions.
- RIT/XIT sets both offsets to 0. Hold the button again to restore them.
- Low Power sets the power to 1 W. Hold the button again to go back to your usual power. You can set a different low power in the topic Transmit.
- Favorites opens your page of [favorite settings](#the-menu).
- CW Auto Tune tunes to the CW station that you hear, until it is at your CW tone. If RIT is on, only RIT changes, and your transmit frequency stays the same.

## The menu

Hold FUNC to open the menu. It has ten topics, and each topic has a list of settings.

- Turn the dial to go to a setting. Turn the volume knob or the filter knob to change it.
- You can also use only the dial. Press it, turn it to change the setting, and press it again.
- Every change takes effect immediately. You do not have to save it.
- PREV and NEXT open the previous and the next topic. EXIT goes back one level. FUNC closes the menu.
- PIN adds a setting to the page Favorites.
- The gray text explains the setting. The green text explains your selection. The amber text shows which button or knob does the same thing, or why you cannot change the setting now.

Use POWER to turn off the radio. If the power fails, your settings stay. Refit saves a setting when you close the menu, and a few seconds after you change it with a button or a knob.

## All settings

The tables show the settings that are new, or that have more functions or a different name than in the stock firmware. The first value of a new setting is its default.

### Receive

AGC, RF Gain, PRE/ATT and Squelch are the same as in the stock firmware.

| Setting | Values and function |
|---|---|
| Filter Mode | Stock: two filters with a fixed width that overlap. Simple: the knob sets the width, and after a press the center. Edges: the knob sets the low edge, and after a press the high edge |
| Filter Width, Center, Low, High | The same filter in numbers. These settings work in Simple and Edges |

### Noise

| Setting | Values and function |
|---|---|
| Digital NR | Off, Low, Medium, High. Reduces the hiss behind voice and CW. It also makes very weak stations weaker, so turn it off for those |
| Auto Notch | Off, On. Removes up to three steady whistles automatically. It works only in SSB |
| Notch, Notch Pitch, Notch Width | Remove one signal that you select. Use 50 to 300 Hz for a carrier, and 500 to 1500 Hz for a station next to yours. CW, SSB, data and AM/FM each have their own notch |
| Notch Follow | Keeps the notch on the whistle when you turn the dial |
| Peak Filter, Peak Width | 80, 40 or 150 Hz. Makes the station at your CW tone stand out. You still hear the other stations behind it. It works only in CW |
| Noise Blanker, NB Level, NB Width | Remove ticking noise, as in the stock firmware |

### CW

Speed, CW Tone, Iambic Mode and Dah Ratio are the same as in the stock firmware.

| Setting | Values and function |
|---|---|
| CW Message | Opens the four CW [messages](#messages) |
| CW Volume | In percent of loudness, down to a very quiet level. 50 % is the stock default |
| Sidetone | Soft, Warm, Stock. Changes the sound of your own keying |
| Break-In | On: the key transmits. Off: you hear only the sidetone. The stock name is QSK |
| BK Delay | The time from your last dit until the radio receives. 0 ms is now a real 0 ms. The stock name is QSK Time |
| RX Delay | 53 ms. You can set down to 20 ms. The receiver stays silent for this time after the change to receive. A shorter time lets you hear more between letters, but it can cause clicks |
| CW Focus | Off, On. Turns on the [screen for CW](#cw-focus) |
| CW Decoder | Copies 8 to 47 WPM. You can also hold KEY to turn it on or off |
| Decoder Style | Thin, Big. Sets how CW Focus shows decoded text: one thin line that moves to the left, or two lines of large letters |
| Text Color | The color of the decoded text |
| Key Type | Straight, Paddle L, Paddle R. The stock names are MAN, AUTO-L and AUTO-R |
| Side Jack | CAT, Paddle, Straight. Lets you connect a second key to the lower jack of the head unit. Set this before you connect the key. Set it to CAT again before you connect a computer |
| Key Debounce | 5 ms. You can set 1 to 15 ms, or Off. Corrects a key with contacts that bounce, or a bug with rough dits |
| Stuck Key | 10 s. You can set 5, 20, 30 or 60 s, or Off. After this time, the radio ignores a closed key until you release it |

### Voice

Mic Gain, Compressor, the VOX settings, Mic Input, AUX IN Volume and AUX OUT Volume are the same as in the stock firmware. If you use digital modes, the last three set the sound to and from the computer.

| Setting | Values and function |
|---|---|
| Clean TX | On, Off. Your signal spreads less when you speak loudly. Off uses the stock transmitter |
| Voice Message | Opens the four voice [messages](#messages) |

### Transmit

Tuner and SWR Limit are the same as in the stock firmware.

| Setting | Values and function |
|---|---|
| Power | 1 to 20 W, and also 0.5, 0.2 and 0.1 W. TUNE always transmits 5 W, and the SWR sweep always transmits 2 W |
| Low Power | 1 W. You can set 0.1 to 20 W. The power that the button function Low Power changes to |
| SWR Sweep | Opens the [SWR sweep](#swr-sweep) |
| TX Limit | 10 min. You can set 1 to 30 min, or Off. This is the longest time for one voice or data transmission. The radio counts down the last 10 seconds. For CW, use Stuck Key |
| Country | USA, Canada, UK, Germany, Australia, New Zealand, Japan, or one of the three IARU regions. If your country is not in the list, select its region: 1 is Europe, Africa, the Middle East and northern Asia, 2 is the Americas, and 3 is the rest of Asia and the Pacific |
| License | Off, or a license class of your country. The frequency becomes amber where this license does not permit your mode. Dashed lines show the limits. The radio does not block the transmission. In the USA and in Japan, the law says where you can use each mode. For the other countries, the radio uses the band plan of the IARU, which is a recommendation. The radio does not check the power limits |

### Tuning

RIT, Split and Band Stack are the same as in the stock firmware.

| Setting | Values and function |
|---|---|
| XIT | Moves only your transmit frequency |
| Fast Dial | Off, Low, Medium, High. When you turn the dial quickly, each click tunes further. Slow turns stay exact |
| Dial Returns | 15, 10, 5 or 3 s. After you press POW, KEY or a similar button, the dial tunes again after this time |
| Separate VFOs | Sets what each VFO keeps for itself. Off: as in the stock firmware. Basic: also the volume, RIT, XIT, span and filters. Full: also the notch, noise reduction, tuning step and VFO Scroll |

### Display

Averaging and Backlight are the same as in the stock firmware.

| Setting | Values and function |
|---|---|
| Span | 48, 40, 32, 25, 20, 16, 12.8, 10, 8, 6.4, 5, 4, 3.2, 2.5, 2 or 1.6 kHz |
| Contrast | Stock, Medium, High. Makes weak signals easier to see in the waterfall. Daylight has its own value, and its default is High |
| Palette | Classic, Contrast, Ocean, Fire, Viridis, Phosphor, Amber, Night, Gray, Pink |
| VFO Scroll | Sets what the scope does when you tune. Center: the stations move and leave slanted trails, as in the stock firmware. Straight: the trails move with the stations and stay vertical. Push: the scope stands still, and slides when you reach its edge. Page: the scope stands still, and jumps when you reach its edge |
| Recenter | Off, 3, 5 or 10 s. In Push and Page, the view moves back to the center when you stop tuning |
| Daylight | Off, On. Shows a light screen with dark text |
| Dim After | Off, or 15 s to 10 min. Reduces the backlight after this time. Touch any knob or button to restore it |

### Buttons

This topic contains the functions for the [knobs and buttons](#knobs-and-buttons), and the stock settings for the hand mic.

### System

RCLK Tune is the same as in the stock firmware.

| Setting | Values and function |
|---|---|
| Battery | LiFePO4: amber below 12.0 V, red below 11.5 V. Li-ion 3S: 11.1 V and 10.8 V. Lead-acid: 12.2 V and 11.8 V. Off: no colors |
| Low Batt Power | Off, or 1 to 20 W. The maximum power when the voltage is red |
| De-FUNC | 5 s. You can set 3, 10 or 30 s, or Off. If you press FUNC and then no other button, FUNC turns itself off after this time. Off: FUNC stays on, as in the stock firmware |
| FUNC Wink | On. After you press FUNC, its light winks until you press another button. Off: the light is steady, as in the stock firmware |
| Power On | CRT, Refit, Noise, Fade in, Stock |
| Power Off | CRT, Band fade, Stock |
| Power Beep | Off, Tune, Dit dit. Tune is the stock melody and the default. With Dit dit, the radio sends two dits when you turn it off, and no sound when you turn it on. The stock name is ON/OFF Beep |
| Version | Shows the date of the last flash, the version of both units, and the source that they were built from |

## CW Focus

CW Focus replaces the main screen in CW and CWR. The other modes keep the usual screen.

- The top line shows the VFO, the mode, your speed, the filter width and the voltage.
- The thin line below the frequency shows how far the station is from your CW tone. When you see TUNED, you are on its frequency.
- The bar above the waterfall is your filter. Dotted lines show its edges.
- The decoded text is below the waterfall. Received text is green, and sent text is amber. With Decoder Style on Big, you see two lines of large letters and a shorter waterfall.
- When you change a setting, its value appears in the top right corner for a moment. It does not cover the waterfall.
- The icons on the left show the functions that are on. Amber icons show things that you can easily forget, for example the attenuator, split, lock, or a message that repeats.
- The bar on the right is the S-meter. When you transmit, it shows your power and the SWR.

| Decoder Style: Thin | Decoder Style: Big |
|:---:|:---:|
| <img src="images/cw-focus.png" width="340" alt="One thin line of text"> | <img src="images/cw-focus-big.png" width="340" alt="Two lines of large letters"> |

## Messages

The radio has four CW messages and four voice messages. In CW and CWR, the buttons send the CW messages. In LSB, USB, AM and FM, they send the voice messages.

| Message | Send | Write or record |
|---|---|---|
| 1 | Hold MODE left | Press FUNC, and then MODE left |
| 2 | Hold MODE right | Press FUNC, and then MODE right |
| 3 | Hold BAND left | Press FUNC, and then BAND left |
| 4 | Hold BAND right | Press FUNC, and then BAND right |

A message can repeat with a pause of 0.5 to 30 seconds. To stop a message, press any button or use your key. PTT also stops a voice message.

**CW:** Turn the dial to a character and press the dial to insert it. You can also send the text with your key. The radio does not transmit while the editor is open.

To correct a message, turn the volume knob or the filter knob until the cursor is behind the wrong character. Press DEL, and then send or insert the correct one. The radio adds spaces between words, but it does not add one inside a word that you correct. To insert a space yourself, press the filter knob. Press the volume knob to go to the end of the message, and press it again to go to the start.

A message can have 75 characters. `=` is BT, `+` is AR, `(` is KN, and `>` is SK.

**Callsign:** Hold VM to write the callsign that the radio shows when you turn it on. The editor is the same, but a callsign can have only 19 characters. You can also send it with your key.

**Voice:** Hold PTT and speak for up to 15 seconds. The radio does not transmit while you record. Press PLAY to hear the message and SAVE to keep it.

## SWR sweep

<img align="right" hspace="14" src="images/swr-band.png" width="340" alt="The SWR of a dipole on 40 m">

Hold POW to open the SWR sweep. The radio transmits only after you press SWEEP. Before you press it, make sure that the frequency is not in use.

- The sweep of one band takes 0.8 seconds with 2 W. Turn the dial to move the cursor, which starts at the lowest SWR. The amber triangle shows your current frequency.
- Press the dial to see all bands. SWEEP then measures all ten. A band is green up to an SWR of 2, amber up to 3, and red above 3. To open a band, select it and press the dial.
- "< too long" and "too short >" tell you how to change the length of a dipole or a vertical antenna.

The sweep always shows the antenna without the tuner, even when the tuner is on.

<br clear="right">
