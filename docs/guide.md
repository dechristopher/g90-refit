# Guide to Refit 2.2

You already know the G90, so this guide only covers what Refit adds or changes. You won't need it in the field: the menu on the radio has a few words about every setting.

- [What's different right away](#whats-different-right-away)
- [Five things to try first](#five-things-to-try-first)
- [Knobs and buttons](#knobs-and-buttons)
- [The menu](#the-menu)
- [CW Focus](#cw-focus)
- [Messages](#messages)
- [FM repeaters on 10 m](#fm-repeaters-on-10-m)
- [SWR sweep](#swr-sweep)
- [All settings](#all-settings)

## What's different right away

<img align="right" hspace="14" src="images/start.png" width="260" alt="The start-up screen with the logo, a callsign and the version">

Most of the new functions are off, or do what stock does, until you change them. These are the exceptions.

At the first power-up, the radio asks for your country and license class. From then on, the frequency turns amber wherever your license doesn't cover the mode you're in. It's only a warning, and the radio still transmits there. If you'd rather not have it, press EXIT. You can always set it later, under [Transmit](#transmit).

### On the air

- The volume has 39 even steps and finally gets quiet at the bottom. Full volume is the same as before, and your radio keeps the level you had.
- The CW decoder, the antenna tuner and the SWR meter are new, but you use them the same way.
- Your CW signal has smoother edges, which means fewer key clicks. The sidetone is softer, too. If you miss the old one, set Sidetone to Stock.
- FM is about as loud as SSB now, whatever the filter width. In stock it is about 20 dB quieter at the usual 9 kHz, so turn the volume down before your first FM with the squelch open.
- Clean TX keeps your voice peaks in check, so you splatter less. You can turn it off.
- If the key stays down for 10 seconds, the radio stops transmitting. In voice and data, it stops after 10 minutes. Stuck Key and TX Limit change these times or turn them off.

### On the screen

- Amber is for things you might forget: attenuator, AGC off, lock, split, and CW with break-in off.
- Gray is for what's not in use: the second VFO unless you're working split, the power and SWR scales on receive, and the S-meter on transmit.
- The voltage turns amber and then red as the battery runs down. The levels are for LiFePO4. If you run something else, choose it in System, Battery.
- The start-up and shutdown screens are new. Xiegu's are still there, under Power On and Power Off in System.

### Saved as you go

Every setting is saved about a second after you change it, so you lose nothing if the DC lead comes out. The frequency is saved once you've been on it for 30 seconds.

<br clear="right">

## Five things to try first

1. Press FUNC, then LOCK, and turn the dial. The scope zooms from 48 kHz down to 1.6 kHz.
2. Hold FUNC to open the new menu. The dial picks a topic, and a press opens it.
3. If you work CW, turn on CW Focus in the CW topic.
4. In the Receive topic, set Filter Mode to Simple. The filter knob now sets the width of the passband. Press it, and it sets the center.
5. Listen first, then hold POW and press SWEEP. The radio plots the SWR of your antenna from one end of the band to the other.

## Knobs and buttons

Short presses do what they always did. The new functions are on a long press of about a second, and you can change most of them.

| Hold | Out of the box |
|---|---|
| Volume knob | Tunes in 100 kHz steps. Press the knob to get the volume back |
| Filter knob | Leaves the filter and goes to the function you've chosen (User define in stock) |
| MW | Next Filter Mode |
| A/B | Break-in on or off |
| PRE | Scope to the full 48 kHz, and back to your span |
| CMP | Peak filter on or off |
| NB | Notch. The dial changes the value, and a press of NB goes to the next one |

To put something else there, press FUNC, then hold the same knob or button, and pick from the list. The filter knob doesn't need FUNC: once it has left the filter, just hold it again.

There are two more slots, called F+PRE and F+VM: press FUNC, then PRE or VM. They start out empty, so the first press opens the list. To change F+VM later, press FUNC and hold VM. For F+PRE, press FUNC, hold PRE, and press NEXT.

All of these are in the Buttons topic of the menu, too.

The rest is fixed:

| Control | What it does |
|---|---|
| Hold MODE or BAND, left or right | Sends [message](#messages) 1, 2, 3 or 4 |
| Hold the dial | RIT, as before |
| FUNC, then hold the dial | XIT |
| Hold POW | [SWR sweep](#swr-sweep) |
| Hold VM | [Your callsign](#your-callsign) for the start-up screen |

### Functions for the knobs

Freq 100 kHz, Freq 10 kHz, Freq 1 kHz, RIT, XIT, Filter Width, Filter Center, Filter Low, Filter High, Notch Pitch, Squelch, Power, RF Gain, Span, Speed, CW Tone, CW Volume, Mic Gain.

With Notch Pitch, turning the knob also turns the notch on. A press of the knob leaves it on, and holding the knob turns it off. To get to the list while the notch is on, press FUNC first.

### Functions for the buttons

Break-In, Filter Mode, Noise Blanker, Sideband, Key Type, RIT/XIT, Span Wide, Notch, Notch On/Off, Peak Filter, CW Auto Tune, Digital NR, Auto Notch, CW Focus, Split, Daylight, Low Power, Favorites.

- CW Auto Tune zero-beats the station you hear. If RIT is on, it moves RIT and leaves your transmit frequency alone.
- RIT/XIT zeroes both offsets, and brings them back the next time.
- Low Power drops you to 1 W, and takes you back to your usual power the next time. Transmit, Low Power sets a different level.
- Favorites opens the settings you've [pinned](#the-menu).

## The menu

<img align="right" hspace="14" src="images/refit-menu.png" width="340" alt="The CW topic of the menu, with a list of settings and three lines of help">

Hold FUNC, as before. Everything is now sorted into ten topics.

- Pick a setting with the dial, and change it with the volume or filter knob. If you prefer to stay on the dial, press it, turn it, and press it again.
- What you change takes effect right away, so there is no SAVE any more.
- PREV and NEXT take you to the topics on either side. EXIT goes up a level, and FUNC closes the menu.
- PIN puts a setting on your Favorites page.

Below the list, the gray text says what a setting is for, and the green text what your present choice does. The amber text is the shortcut for it. If you can't change the setting right now, it says why.

<br clear="right">

## CW Focus

This is a second main screen, for CW and CWR only. Turn it on in the CW topic, or put it on a button.

- The line below the frequency shows how far you are from zero beat. When it says TUNED, you're there.
- The bar above the waterfall is your passband, drawn to scale, and the dotted lines are its edges.
- The decoder prints below the waterfall: green for what you hear, amber for what you send. Set Decoder Style to Big if you'd rather have two lines of large letters and a shorter waterfall.
- The icons on the left show what's switched on. The amber ones are things you might forget, like the attenuator, split, lock, or a message on repeat.
- The bar on the right is the S-meter, and on transmit your power and SWR.
- When you change a setting, its value shows up in the top right corner for a moment and stays clear of the waterfall.

| Decoder Style: Thin | Decoder Style: Big |
|:---:|:---:|
| <img src="images/cw-focus.png" width="340" alt="One thin line of text"> | <img src="images/cw-focus-big.png" width="340" alt="Two lines of large letters"> |

## Messages

You have four memories for CW and four for voice, on the same buttons. CW and CWR send the CW ones, and LSB, USB, AM and FM the voice ones.

| Message | Send | Write or record |
|---|---|---|
| 1 | Hold MODE left | FUNC, then MODE left |
| 2 | Hold MODE right | FUNC, then MODE right |
| 3 | Hold BAND left | FUNC, then BAND left |
| 4 | Hold BAND right | FUNC, then BAND right |

A message can repeat, with a pause of 0.5 to 30 seconds, so it can call CQ for you. Set the pause with -REP and REP+ in the CW editor, or with the dial on the voice page. Your key or any button stops a message. So does PTT, for a voice message. PTT on the ACC socket only works between repeats, because the radio keys that line itself while it transmits.

### CW messages

Just send the text with your key or paddle. While the editor is open, you only hear the sidetone, and nothing goes out. You can also pick characters with the dial and press it to insert them. A message holds 75 characters. `=` is BT, `+` is AR, `(` is KN and `>` is SK.

To fix a mistake, move the cursor behind the wrong character with the volume or filter knob, press DEL, and send the right one. The radio puts the spaces between words for you, except inside a word you're fixing. Press the filter knob to insert a space yourself. Press the volume knob to jump to the end of the message, and again to jump to the start.

### Voice messages

Hold PTT and talk for up to 15 seconds. Nothing goes out while you record. PLAY plays it back, and SAVE keeps it. The radio stands still for a second or two while it saves.

They stay when you turn the radio off, but an update of the main unit erases them. The flasher page can [save and restore them](install.md#keep-your-voice-messages).

### Your callsign

Hold VM to set the callsign on the start-up screen. It's the same editor, so you can key it in. There's room for 19 characters.

## FM repeaters on 10 m

<img align="right" hspace="14" src="images/fm-repeater.png" width="260" alt="The main screen in FM on 29.640 MHz, with -100k T100.0 in amber on the scope">

Stock has FM, but it can't send a CTCSS tone, so most repeaters never open for it. With three settings in the [Transmit](#transmit) topic, they do:

1. Set FM Tone to the CTCSS (PL) tone of your repeater.
2. Set FM Shift to -100 kHz, the usual shift on 10 m.
3. Set FM Deviation to Wide if the repeater uses 5 kHz, as most on 10 m do. Your audio comes through 3 dB louder. Your signal is then about 16 kHz wide.

Then switch to FM, tune to the repeater's output, such as 29.640 MHz, and key up. The scope shows what you send, in amber: `-100k T100.0` means 100 kHz below the dial, with a 100.0 Hz tone. With Wide, the mode is called FM instead of NFM.

You can leave all three on. They only work in FM from 29 MHz up, and the shift only with the dial between 29.610 and 29.700 MHz, so 29.600 stays simplex. With split on, there's no shift, because the other VFO already says where you transmit. Use that for a repeater with another shift. The tone goes along.

Leave the filter at W9000 for these stations. In FM, it lets through 9 kHz on each side of the carrier, so a 5 kHz signal fits. A narrower filter distorts it.

With a tone set, the radio also filters out the one that the repeater sends. TUNE doesn't use the shift: it puts out its carrier right on the dial, which is the repeater's output. Tune up on a clear frequency first. There's no 1750 Hz tone burst, which some repeaters in Europe want.

<br clear="right">

## SWR sweep

Hold POW, where stock has its SWR scanner. The radio doesn't transmit until you press SWEEP. The sweep crosses the whole band, so listen first.

| One band | All bands |
|:---:|:---:|
| <img src="images/swr-band.png" width="340" alt="The SWR of a dipole on 40 m"> | <img src="images/swr-bands.png" width="340" alt="The best SWR of each band as colored tiles"> |

One band takes 0.8 seconds at 2 W, and the sweep never leaves the ham bands. The cursor starts at the lowest SWR, and you move it along the curve with the dial. The amber triangle is where you're tuned. "< too long" and "too short >" tell you which way to trim a dipole or a vertical.

Press the dial to see all ten bands, then press SWEEP to measure them. Green means an SWR of up to 2, amber up to 3, and red anything above. To look at one of them, turn to it and press the dial.

The sweep always shows the antenna itself, even if the tuner is on.

## All settings

Here is every setting that's new, renamed, or does more than it did in stock, in the order of the menu. What isn't listed works as before. For a new setting, the first value is the default.

### New names

The small windows on the main screen use these names, too.

| Stock | Refit |
|---|---|
| QSK | Break-In |
| QSK Time | BK Delay |
| MAN, AUTO-L, AUTO-R | Key Type: Straight, Paddle L, Paddle R |
| User define | KNOB, in the Buttons topic |
| ON/OFF Beep | Power Beep |

### Receive

| Setting | Values | What it does |
|---|---|---|
| Filter Mode | Stock, Simple, Edges | Stock works like twin passband tuning: two fixed filters, and you hear where they overlap. With Simple, the filter knob sets the width, or the center after a press. With Edges, it sets the low edge, or the high edge after a press |
| Filter Width, Center, Low, High | Hz | The same passband by the numbers, in Simple and Edges |

### Noise

| Setting | Values | What it does |
|---|---|---|
| Digital NR | Off, Low, Medium, High | Less hiss behind voice and CW. Very weak signals get weaker, too, so turn it off when you're digging for one. It leaves the data modes alone |
| Auto Notch | Off, On | Finds and removes up to three steady carriers. SSB only |
| Notch, Notch Pitch, Notch Width | 50 to 1500 Hz wide | Your own notch: 50 to 300 Hz for a carrier, 500 Hz and up for a station next to yours. CW, SSB, data and AM/FM each remember theirs |
| Notch Follow | On, Off | The notch stays on the carrier when you tune |
| Peak Filter, Peak Width | 80 Hz (40 or 150) | An audio peak filter at your CW tone. The station you're on stands out, and you still hear the others behind it. CW only |

### CW

| Setting | Values | What it does |
|---|---|---|
| CW Message | | Opens the four [messages](#messages) |
| CW Volume | 0 to 100 % | Sidetone level, now down to almost nothing. 50 % is the stock default |
| Sidetone | Soft, Warm, Stock | Soft is smooth, Warm is a bit fuller, and Stock is the slightly harsher one you know |
| Break-In | On, Off | Off is for practice: sidetone only |
| BK Delay | 0 to 1000 ms | Time from your last dit until the radio goes back to receive. 0 really is 0 now. In stock, it's 50 ms |
| RX Delay | 53 ms (down to 20) | The receiver stays muted this long after the changeover. Less lets you hear more between letters, but it can click |
| CW Focus | Off, On | The [second main screen](#cw-focus) |
| CW Decoder | Off, On | Copies 8 to 47 WPM. Hold KEY to turn it on or off |
| Decoder Style | Thin, Big | One scrolling line in CW Focus, or two lines of large letters |
| Text Color | | The color of the decoded text |
| Key Type | Straight, Paddle L, Paddle R | Straight is also for bugs |
| Side Jack | CAT, Paddle, Straight | Lets you plug a second key into the lower jack of the head unit. Set it before you connect the key, and set it back to CAT before you connect a computer |
| Key Debounce | 5 ms (1 to 15, or Off) | Cleans up bouncing contacts, or a bug with scratchy dits |
| Stuck Key | 10 s (5 to 60, or Off) | A key that's down for this long is ignored until you let go. Raise it if you key down to tune an amplifier |

### Voice

| Setting | Values | What it does |
|---|---|---|
| Clean TX | On, Off | Keeps voice peaks close to the power you set, so you splatter less. Off is the stock transmitter |
| Voice Message | | Opens the four [messages](#messages) |

### Transmit

| Setting | Values | What it does |
|---|---|---|
| Power | 0.1, 0.2, 0.5 and 1 to 20 W | Now also for QRPp. TUNE still sends 5 W, and the SWR sweep 2 W, whatever you set |
| Low Power | 1 W (0.1 to 20) | Where the button function Low Power takes you |
| SWR Sweep | | Opens the [SWR sweep](#swr-sweep) |
| TX Limit | 10 min (1 to 30, or Off) | Time-out timer for voice and data. The screen counts down the last 10 seconds |
| FM Tone | Off, 67.0 to 254.1 Hz | CTCSS tone for [repeaters](#fm-repeaters-on-10-m) |
| FM Shift | Off, -100 kHz | Transmits 100 kHz below the dial, from 29.610 MHz up |
| FM Deviation | Narrow, Wide | Narrow is stock, about 3 kHz on peaks. Wide is for repeaters that expect 5 kHz |
| Country | USA, Canada, UK, Germany, Australia, New Zealand, Japan, or an IARU region | Not on the list? Take your IARU region: 1 is Europe, Africa, the Middle East and northern Asia, 2 is the Americas, and 3 is the rest of Asia and the Pacific |
| License | Off, or a class of your country | The frequency turns amber where you can't use this mode, and dashed lines on the scope mark the edges. It counts your whole signal, so LSB on 7.177 is amber for a US General. It never stops you from transmitting, and it doesn't know power limits |

For the USA and Japan, the mode segments are the legal ones. For all others, they come from the IARU band plan, which is a recommendation.

### Tuning

| Setting | Values | What it does |
|---|---|---|
| XIT | -500 to +500 Hz | Shifts only your transmit frequency |
| Fast Dial | Off, Low, Medium, High | Spin the dial fast, and each click goes further. Slow tuning stays as it is |
| Dial Returns | 15, 10, 5, 3 s | After POW, KEY and the like, the dial goes back to tuning after this time |
| Separate VFOs | Off, Basic, Full | What each VFO keeps to itself. Off is stock. Basic adds volume, RIT, XIT, span and filters. Full adds notch, noise reduction, tuning step and VFO Scroll on top |

### Display

| Setting | Values | What it does |
|---|---|---|
| Span | 48, 40, 32, 25, 20, 16, 12.8, 10, 8, 6.4, 5, 4, 3.2, 2.5, 2, 1.6 kHz | How much of the band the scope shows |
| Contrast | Stock, Medium, High | Makes weak signals stand out in the waterfall. Daylight has its own value, which starts at High |
| Palette | Classic, Contrast, Ocean, Fire, Viridis, Phosphor, Amber, Night, Gray, Pink | Scope and waterfall colors |
| VFO Scroll | Center, Straight, Push, Page | What moves when you tune. Center is stock: the signals move and leave slanted trails. Straight keeps the trails vertical. With Push and Page, the scope stands still and you move across it. At the edge, it slides (Push) or jumps (Page) |
| Recenter | Off, 3, 5, 10 s | For Push and Page: puts you back in the center when you've stopped tuning |
| Daylight | Off, On | Dark text on a light screen, for operating in the sun |
| Dim After | Off, 15 s to 10 min | Dims the backlight when you've left the radio alone. Any knob or button brings it back |

### Buttons

Here you choose the functions for the [knobs and buttons](#knobs-and-buttons), and for the keys of the hand mic as before.

### System

| Setting | Values | What it does |
|---|---|---|
| Battery | LiFePO4, Li-ion 3S, Lead-acid, Off | Sets where the voltage turns amber and red: 12.0 and 11.5 V for LiFePO4, 11.1 and 10.8 V for Li-ion 3S, 12.2 and 11.8 V for lead-acid |
| Low Batt Power | Off, 1 to 20 W | Caps your power once the voltage is red |
| De-FUNC | 5 s (3, 10 or 30, or Off) | FUNC turns itself off if you don't press another button. With Off it stays on, as in stock |
| FUNC Wink | On, Off | The FUNC light winks while it's waiting for a button |
| Power On | CRT, Refit, Noise, Fade in, Stock | How the screen comes up |
| Power Off | CRT, Band fade, Stock | How it goes out |
| Power Beep | Tune, Off, Dit dit | Tune is the stock melody. Dit dit is silent at power-on and sends you off with two dits |
| Version | | The version of both units, the day you last flashed, and the source they were built from |
