<p align="center"><picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/banner.png"><img src="docs/images/banner.webp" alt="G90 Refit, an open-source patch set for the Xiegu G90. Refit 2.2 for OEM 1.81, by KF1BER"></picture></p>

<p align="center">
  <a href="https://g90refit.com/"><b>Install it from your browser</b></a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="docs/install.md">Installing and going back</a> ·
  <a href="https://github.com/dechristopher/g90-refit/releases">Releases</a>
</p>

Refit is an open-source patch set for the Xiegu G90. It takes Xiegu's own firmware, V1.81, and adds a zoomable scope, a new CW decoder, a clearer menu, and much more. It also fixes a long list of small things that G90 owners have lived with for years.

It still feels like a G90. The new screens use Xiegu's fonts, colors and buttons, every button keeps its old function, and most new settings do what the stock firmware does until you change them. Refit changes fewer than 750
of the 309,520 bytes in Xiegu's firmware, choosing mostly to add on to it.

| Stock 1.81 | Refit 2.2 |
|:---:|:---:|
| <picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/stock-main.png"><img src="docs/images/stock-main.webp" width="400" alt="The stock main screen: the scope shows 48 kHz"></picture> | <picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/refit-main.png"><img src="docs/images/refit-main.webp" width="400" alt="The Refit main screen: the scope zooms in to 3.2 kHz, and then RIT goes to -420 Hz"></picture> |

Both screens show the same band. The stock scope on the left always shows 48 kHz of it. On the right, Refit zooms in to 3.2 kHz, and then RIT goes on: you transmit on the amber line and listen on the light blue one, 420 Hz lower. The shaded area around it is your filter, drawn to scale.

<sub>The firmware itself drew the radio screens on this page, in an emulator with a simulated band.</sub>

## What's new

### Zoom

<picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/zoom.png"><img align="right" hspace="14" src="docs/images/zoom.webp" width="340" alt="The scope zooms in from 48 kHz to 1.6 kHz"></picture>

The scope now zooms in from 48 kHz to 1.6 kHz, in 16 steps, and the grid lines always fall on round numbers. You see more detail as you zoom in, so two CW signals that are only 50 Hz apart become two separate lines.

When you tune, the stations move past you, as they always have. If you prefer, the scope stands still, and you move across it.

There are also ten color palettes, and a contrast setting that brings out weak signals.

<br clear="right">

### CW Focus

<picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/cw-focus.png"><img align="right" hspace="14" src="docs/images/cw-focus.webp" width="340" alt="CW Focus: a tall waterfall, and a line of decoded text with both sides of a contact"></picture>

This is a second main screen, made for CW operators. It has a tall waterfall, a line of decoded text, and icons for the functions that are on. What you hear is green, and what you send is amber. If you like large letters, set Decoder Style to Big.

Behind it is a new CW decoder. It copies 8 to 47 WPM, follows a signal through fading, and still works when the station is slightly off your tone. It shows prosigns, too.

Four CW messages can call CQ for you, and repeat until you stop them. The peak filter makes one station stand out from the others, and CW Auto Tune puts you on its frequency. You can even connect a second key to the jack on
the head unit.

<br clear="right">

### A menu that explains itself

| Stock 1.81 | Refit 2.2 |
|:---:|:---:|
| <picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/stock-menu.png"><img src="docs/images/stock-menu.webp" width="400" alt="The stock system menu: one setting on the screen at a time"></picture> | <picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/refit-menu.png"><img src="docs/images/refit-menu.webp" width="400" alt="The Refit menu: a list of settings, and help text for each one"></picture> |

Hold FUNC, as before. The settings are now sorted by topic, and each one tells you in a line or two what it does and which button does the same thing. Changes take effect immediately, so there is nothing to save. Pin the
settings that you use most, and they get a page of their own.

### Your antenna at a glance

| One band | All bands |
|:---:|:---:|
| <picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/swr-band.png"><img src="docs/images/swr-band.webp" width="400" alt="The SWR curve of the 40 m band, and a cursor that moves along it"></picture> | <picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/swr-bands.png"><img src="docs/images/swr-bands.webp" width="400" alt="The radio measures one band after the other and shows the best SWR of each as a colored tile"></picture> |

Hold POW and press SWEEP. In less than a second, with 2 W, the radio draws the SWR curve of the band. It can also check all ten bands in nine seconds. The sweep never leaves the ham bands.

The antenna tuner is new as well. It calculates the match from a few measurements, which took about 0.2 seconds per band on the test radio. Then it shows you the SWR that it reached.

### In the field

| Daylight | CW Focus in Daylight |
|:---:|:---:|
| <picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/daylight-usual.png"><img src="docs/images/daylight-usual.webp" width="400" alt="The main screen changes from light on dark to dark on light"></picture> | <picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/daylight.png"><img src="docs/images/daylight.webp" width="400" alt="CW Focus, dark on light: a contact with K4SWL, from CQ to the last dits"></picture> |

Daylight gives you dark text on a light screen, so you can read it in the sun. When the battery gets low, the voltage turns amber and then red, at the right levels for your type of battery. From there, the radio can reduce its
power by itself. Dim After turns down the backlight while you only listen. And if you enjoy QRPp, the power now goes down to 0.5, 0.2 and 0.1 W.

### FM repeaters on 10 m

<picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/fm-repeater.png"><img align="right" hspace="14" src="docs/images/fm-repeater.webp" width="340" alt="The main screen in FM on 29.640 MHz, with -100k T100.0 in amber on the scope"></picture>

The stock firmware has FM, but it cannot send a CTCSS tone, so most repeaters stay closed. Refit has 50 tones, the shift of -100 kHz, and the deviation of 5 kHz that most repeaters on 10 m expect.

You set all three once. They only work in FM from 29 MHz up, and the scope shows in amber what you send. With a tone set, the radio also filters out the hum of the repeater's own tone.

<br clear="right">

### Voice

- Record up to four voice messages of 15 seconds with the hand mic, and hold a button to call CQ. An update of the main unit erases them, but the flasher can save them first and restore them after it.
- With Clean TX, loud words spread less onto the stations next to you.
- Noise reduction has three levels. An automatic notch removes whistles, and you can set a notch of your own, from 50 to 1500 Hz wide.
- Set your filter by its width and center, or by its low and high edge. The stock firmware has two fixed filters that overlap.

## What is fixed

| Stock 1.81 | Refit |
|---|---|
| At 5 W, the SWR meter shows 1.0 when the real SWR is 1.5 | The meter shows 1.5 |
| Stations are still easy to hear at the lowest volume | The volume has 39 even steps, and the lowest is 23 dB quieter |
| After you transmit, a false signal appears on the scope, and the receiver needs time to settle | The false signal is gone, and the receiver is ready immediately |
| When the radio goes back to receive, it tunes to the receive frequency before the transmitter is off | The transmitter goes off first |
| The audio can be very loud when you turn on the radio | The audio fades in |
| The keyer misses dits that you send too early | The keyer remembers them |
| After a change of power or mode, the first dits are weak. At 20 W, the very first is below 2 W | The radio reaches full power within the first dit |
| A QSK Time of 0 ms is really 50 ms | 0 ms is 0 ms. QSK is now called Break-In, because that is what it does |
| The filter knob can suddenly tune by 100 kHz after a small window closes | The knob controls the filter until you hold it |
| A worn knob can jump in the wrong direction | The clicks go in the direction that you turn the knob |
| A stuck PTT key keeps the radio on the air | The radio stops after a time that you set. It also stops for a stuck Morse key |
| When the screen is off, you cannot turn off the radio with POWER | Hold POWER, and the radio turns off |
| Every firmware update erases your callsign | Refit keeps a copy and restores it |
| In FM, the volume changes with the width of the filter. At the usual 9000 Hz, it is much quieter than SSB | The volume is the same for each width |
| The CW decoder needs 18 to 22 WPM, exactly on the tone | The decoder copies 8 to 47 WPM, up to 90 Hz off the tone |

The [guide](docs/guide.md) lists all settings and shows where to find them.

## Install Refit

<p align="center"><a href="https://g90refit.com/"><picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/images/flasher.png"><img src="docs/images/flasher.webp" width="760" alt="The flasher, a web page with a G90 on it. It checks the files, and then updates the main unit and the head unit"></picture></a></p>

<p align="center"><sub>The radio in this film is simulated, and most of the waiting is cut out.</sub></p>

You need the USB cable for G90 updates and a computer with a recent version of Chrome, Edge or Firefox.

1. Download firmware V1.81 [from Xiegu](https://xiegu.eu/sdm_downloads/xiegu-g90-firmware-v1-81-25-08-25). Refit is a patch, so it needs the original. You need both files: one for the main unit and one for the head unit.
2. Open the [flasher](https://g90refit.com/) and drop both files on the page. Your browser checks the files and applies the patch. They stay on your computer.
3. Follow the steps on the page. Flash the main unit first, and then the head unit.

You can go back to the stock firmware at any time with the same page. The flasher never writes to the bootloader of the radio, so if a transfer stops, you can start it again. [Installing and going back](docs/install.md) also
tells you how to use other programs and the command line, and what to do if something goes wrong.

## How well is it tested?

KF1BER uses Refit on the air, with a G90 that has a serial number starting with V. More than 4,000 automatic tests also run the real firmware of both units in an emulator. They compare what Refit and the stock firmware
receive, send and draw.

All functions work on this one radio. FM repeaters are new in 2.2: receivers beside the radio heard the right tone, the shift and the voice, but nobody has opened a repeater with it yet. The flasher also handles older radios, whose serial number starts with another letter, but we do not know yet how Refit runs on them. [findings.md](docs/findings.md) gives the test status of every feature. If your G90 behaves
differently, please [open an issue](https://github.com/dechristopher/g90-refit/issues/new/choose) and tell us what the Version page shows.

## Build it yourself

You need [Go](https://go.dev) and clang. On a Mac, clang is in Apple's command line tools. Put Xiegu's two V1.81 files in `firmware/stock/`, and the AES key of the update files in `.g90key`. Then run:

    go run ./cmd/g90fw build main
    go run ./cmd/g90fw build head

If you have Docker, `make container` does the same without Go and clang on your computer.

Each patch is a folder in `patches/`, with a few C files and a list of the places where it hooks into Xiegu's code. [findings.md](docs/findings.md) is a map of that code. [releasing.md](docs/releasing.md) explains how to
make a release, and how to check that a release was built from this source.

Do you want to help? [CONTRIBUTING.md](CONTRIBUTING.md) tells you how, with or without code.

## Thanks

- Xiegu, for a killer radio.
- Dale Farnsworth, for [g90updatefw](https://github.com/DaleFarnsworth/g90updatefw). It flashed every version of Refit on the way to 2.0.
- He-no3opbc9l, for [xg-flasher](https://github.com/He-no3opbc9l/xg-flasher), which showed that a web page can flash a G90.
- Everyone who wrote down what bothers them about the G90. Many of the fixes above are yours.

## License

Refit uses the [GPL-3.0](LICENSE). The fonts in `web/fonts` have their own license, the OFL. This repository and its releases do not contain Xiegu's firmware.

Refit is a hobby project and is not affiliated with Xiegu. You install it at your own risk, and you are responsible for the signals that your station transmits.

73 de KF1BER
