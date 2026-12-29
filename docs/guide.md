# Guide to Refit 2.0

You do not have to read this to use the radio. Everything below is also in the menu, with a line or two of help. This page is for finding out what there is.

- [Right after the update](#right-after-the-update)
- [Five things to try first](#five-things-to-try-first)
- [Knobs and buttons](#knobs-and-buttons)
- [The menu](#the-menu)
- [All settings](#all-settings)
- [CW Focus](#cw-focus)
- [Messages](#messages)
- [SWR sweep](#swr-sweep)

## Right after the update

The radio looks almost as it did, and most new settings are off or set to what stock does. These things are different at once:

- The volume knob has 39 even steps. The loudest is as loud as before, and the radio starts at the volume you had.
- The knobs and some buttons do something when you [hold them](#knobs-and-buttons).
- The CW decoder, the antenna tuner and the SWR meter are the new ones.
- The sidetone is a little softer, and so are the edges of the CW signal that you send. Clean TX is on for SSB. You can set Sidetone and Clean TX back in the menu.
- A Morse key that is held down for 10 seconds is taken for stuck, and voice or data stops after 10 minutes in one go. Both times can be changed or switched off.
- The voltage turns amber and red as a LiFePO4 battery runs low. If you have another kind, set System, Battery.
- There is a new picture when you switch the radio on, and one for switching it off.

## Five things to try first

1. Press FUNC, then LOCK, and turn the dial: the scope zooms. To have that on a knob, hold the filter knob until a list opens, and choose FFT Span.
2. Hold FUNC. Turn the dial through the topics and press it to open one.
3. If you work CW: in the menu, CW, turn on CW Focus.
4. In the menu, Receive, set Filter Mode to Simple. Then the filter knob sets the width, and after a press where the filter sits.
5. Hold POW, press SWEEP, and look at your antenna.

## Knobs and buttons

A short press does what it always did. New is what happens when you hold something for a second:

| Hold | At first it | Choose another: press FUNC, then hold it |
|---|---|---|
| Volume knob | tunes in steps of 100 kHz when you turn it. Press it and it is the volume again | anything from the list of the knobs |
| Filter knob | ends setting the filter. Then it does what you have chosen, in stock and here | hold it once more |
| MW | goes to the next filter mode | |
| A/B | switches Break-In on or off | |
| PRE | shows all 48 kHz on the scope, and goes back | |
| CMP | switches the peak filter on or off | |
| NB | opens the notch filter: turn the dial, and press NB for its next setting | |
| MODE or BAND, left or right | sends [message](#messages) 1, 2, 3 or 4 | FUNC, then the button, to write or record it |
| Dial | sets RIT, as in stock | |
| FUNC, then hold the dial | sets XIT, which moves only what you send | |
| POW | opens the [SWR sweep](#swr-sweep) | |

The knobs can have: Freq 100 kHz, 10 kHz or 1 kHz, SQL Level, PO Level, Key Speed, FFT Span, RF Gain, RIT, XIT, Filter Width, Center, Low or High, CW Tone, CW Volume.

The buttons can have: Filter Mode, Break-In, Noise Blanker, Sideband, Key Type, RIT/XIT to zero and back, Span Wide, Notch, Notch On/Off, Peak Filter, CW Auto Tune, Digital NR, Auto Notch.

CW Auto Tune tunes to the CW station that you hear, so that it is on your tone. If RIT is on, it moves RIT and your transmit frequency stays.

## The menu

Hold FUNC. There are ten topics, and a list of settings in each.

- The dial goes from setting to setting. The volume and the filter knob change the marked one. You can also press the dial, change it with the dial, and press it again.
- Everything counts at once. There is nothing to save.
- PREV and NEXT go to the topics beside it, EXIT goes one level up, and FUNC closes the menu.
- PIN puts a setting on the page Favorites, too.
- The gray text explains the setting, the green line says what your choice does, and the amber line which button does the same.

Switch the radio off with POWER and not by pulling the plug, or what you changed on your last visit may be lost.

## All settings

The tables have what is new, and what can do more or has another name than in stock. A new setting starts with the first choice that is named here.

### Receive

AGC, PRE/ATT, RF Gain and Squelch are Xiegu's.

| Setting | Choices, and what it does |
|---|---|
| Filter Mode | Stock: two filters of a fixed width that overlap. Simple: the knob sets the width, and after a press the center. Edges: the low end, and after a press the high end |
| Filter Width, Center, Low, High | The same filter in numbers. They work with Simple and Edges |

### Noise

| Setting | Choices, and what it does |
|---|---|
| Digital NR | Off, Low, Medium, High. Less hiss behind voice and CW. Very weak stations get weaker with it, so switch it off for those |
| Noise Blanker, NB Level, NB Width | Xiegu's, against ticking noise |
| Auto Notch | Off, On. Removes up to three steady whistles by itself. Only in SSB |
| Notch, Notch Pitch, Notch Width | Cuts out what you point it at: a carrier with 50 to 300 Hz, a station beside yours with 500 to 1500 Hz. CW, SSB, data and AM/FM each remember their own |
| Notch Follow | Whether the notch goes along with the whistle when you turn the dial |
| Peak Filter, Peak Width | CW only. The station on your tone stands out and the others stay audible behind it. 80, 40 or 150 Hz |

### CW

Speed, Iambic Mode, Dah Ratio and CW Tone are Xiegu's.

| Setting | Choices, and what it does |
|---|---|
| Key Type | Straight, Paddle L, Paddle R. Stock calls them MAN, AUTO-L and AUTO-R |
| Side Jack | CAT, Paddle, Straight. A second key in the lower jack of the head, next to the one on the back. Choose it before you plug the key in, and set it back to CAT before you connect a computer |
| Key Debounce | 5 ms; Off, or 1 to 15 ms. For keys that chatter or a bug with rough dits |
| Stuck Key | 10 s; Off, 5, 20, 30 or 60 s. After that a key that is down is ignored until you let go |
| Break-In | On: the key transmits. Off: you only hear yourself. Stock calls it QSK |
| BK Delay | How long after your last dit the radio starts to listen. Stock calls it QSK Time. 0 ms is now a real zero |
| RX Delay | 53 ms, down to 20. How long the receiver stays silent after that. Lower lets you hear more between letters, and may click |
| CW Volume | In percent of loudness, down to very quiet. 50 % is stock's default |
| Sidetone | Soft, Warm, Stock. How your keying sounds to you |
| CW Decoder | Copies 8 to 47 WPM. Hold KEY does the same |
| CW Focus | Off, On. The [screen for CW](#cw-focus) |
| CW Message | Opens the four [messages](#messages) |

### Voice

Mic Gain, Mic Input, Compressor and the VOX settings are Xiegu's.

| Setting | Choices, and what it does |
|---|---|
| Clean TX | On, Off. Keeps your signal from getting wide on loud words. Off is stock's transmitter |
| Voice Message | Opens the four [messages](#messages) |

### Transmit

SWR Limit, Tuner and Split are Xiegu's.

| Setting | Choices, and what it does |
|---|---|
| Power | 1 to 20 W, and 0.5, 0.2 and 0.1 W. TUNE always sends 5 W and the SWR sweep 2 W |
| SWR Sweep | [See below](#swr-sweep) |
| TX Limit | 10 min; Off, or 1 to 30 min. The longest that voice or data can go on. It counts down for the last 10 seconds. CW has Stuck Key instead |
| License | Off, Technician, General, Advanced, Extra. The frequency turns amber where this US license may not send in this mode, and dashed lines show where that begins. It never blocks anything |

### Tuning

RIT and Band Stack are Xiegu's.

| Setting | Choices, and what it does |
|---|---|
| XIT | Like RIT, but for what you send |
| VFO A/B Split | What each VFO has for itself. Off: as in stock. Basic: also volume, RIT, XIT, span and filters. Full: also notch, noise reduction, tuning step and VFO Scroll |
| Fast Dial | Off, Low, Medium, High. Spin the dial and each click tunes further. Slow turns stay exact |
| Dial Returns | 15, 10, 5 or 3 s. How soon the dial tunes again after POW, KEY and the like |

### Display

Averaging and Backlight are Xiegu's.

| Setting | Choices, and what it does |
|---|---|
| Span | 48, 40, 32, 25, 20, 16, 12.8, 10, 8, 6.4, 5, 4, 3.2, 2.5, 2 or 1.6 kHz |
| VFO Scroll | What happens when you tune. Center: stations move and leave slanted trails, as in stock. Straight: the trails move along and stay upright. Push: the scope stands still, and slides when you get to its edge. Page: the same, but it jumps |
| Recenter | Off, 3, 5 or 10 s. With Push and Page the view glides back when you stop tuning |
| Palette | Classic, Contrast, Ocean, Fire, Viridis, Phosphor, Amber, Night, Gray, Pink |
| Contrast | Stock, Medium, High. Makes weak signals stand out in the waterfall. Daylight has its own and starts with High |
| Decoder | The color of decoded text |
| Daylight | Off, On. Dark on a light screen |
| Dim After | Off, or 15 s to 10 min. Any knob or key brings the light back |

### Buttons

What the knobs and buttons do when you [hold them](#knobs-and-buttons), and Xiegu's settings for the hand mic.

### System

AUX IN Volume, AUX OUT Volume and RCLK Tune are Xiegu's.

| Setting | Choices, and what it does |
|---|---|
| Battery | LiFePO4: amber below 12.0 V, red below 11.5. Li-ion 3S: 11.1 and 10.8. Lead-acid: 12.2 and 11.8. Off |
| Low Batt Power | Off, or 1 to 20 W. The most that the radio sends once the voltage has turned red |
| Power On | CRT, Dish, Noise, Fade in, Stock |
| Power Off | CRT, Band fade, Stock |
| ON/OFF Beep | Nothing, Xiegu's tune, or dit dit as the radio goes off |
| Version | Both units, and which source they were built from |

## CW Focus

<img align="right" hspace="14" src="images/cw-focus.png" width="340" alt="CW Focus">

It replaces the main screen in CW and CWR. Other modes look as usual.

- The top line has the VFO, the mode, your speed, the filter width and the voltage.
- The thin line under the frequency shows how far the station is from your tone. When it says TUNED, you are on its frequency.
- The bar above the waterfall is your filter, and dotted lines mark its edges.
- What you change shows large in the top right corner for a moment and never covers the waterfall.
- The tiles at the left show what is on. Amber ones are those that are easy to forget: attenuator, split, lock, a message that repeats.
- The bar at the right is the S-meter. While you send it shows power, and the SWR beside it.

<br clear="right">

## Messages

There are four for CW and four for voice. In CW and CWR the buttons send the first kind, in LSB, USB, AM and FM the second.

| | Send | Write or record |
|---|---|---|
| 1 | Hold MODE left | FUNC, then MODE left |
| 2 | Hold MODE right | FUNC, then MODE right |
| 3 | Hold BAND left | FUNC, then BAND left |
| 4 | Hold BAND right | FUNC, then BAND right |

The key or any button stops a message, and PTT stops a voice message. A message can repeat, with a pause of 0.5 to 30 seconds, until you stop it.

For CW, turn the dial to a letter and press it, or simply send the text with your key: nothing goes on the air while the editor is open. There is room for 75 characters. `=` is BT, `+` AR, `(` KN and `>` SK.

For voice, hold PTT and speak, up to 15 seconds. That does not transmit. PLAY lets you hear it, SAVE keeps it.

## SWR sweep

<img align="right" hspace="14" src="images/swr-band.png" width="340" alt="The SWR of a dipole on 40 m">

Hold POW. Nothing is sent until you press SWEEP. Listen first, as you would before tuning up.

- One band takes 0.8 seconds with 2 W. Turn the dial to move the cursor. It begins where the SWR is best, and the amber triangle is where you are tuned.
- Press the dial for all bands as tiles: green up to 2, amber up to 3, red above. SWEEP goes through all ten of them. Choose a tile and press the dial to see that band.
- "< too long" and "too short >" tell you which way to trim a dipole or a vertical.

It shows the antenna without the tuner, also when the tuner is in.

<br clear="right">
