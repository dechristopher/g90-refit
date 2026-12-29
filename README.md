<p align="center"><img src="docs/images/banner.png" alt="G90 Refit, an open-source patch set for the Xiegu G90. Refit 2.0 for OEM 1.81, by KF1BER"></p>

<p align="center">
  <a href="https://dechristopher.github.io/g90-refit/"><b>Install it from your browser</b></a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="docs/install.md">Installing and going back</a> ·
  <a href="https://github.com/dechristopher/g90-refit/releases">Releases</a>
</p>

Refit is an open-source patch set for the Xiegu G90. It takes Xiegu's own firmware, V1.81, and builds on it. The scope zooms, the CW decoder copies real signals, the menu explains itself, and a good number of the oddities
that G90 owners have put up with for years are gone.

It should feel as if it had come from the factory. New screens use Xiegu's fonts, colors and buttons, every button still has its old job, and most new settings start with what stock does until you change them. Under the
hood it is a faithful patch: fewer than 700 of the 309,520 bytes in Xiegu's firmware are changed, and everything else is new code that sits behind theirs.

| Stock 1.81 | Refit 2.0 |
|:---:|:---:|
| <img src="docs/images/stock-main.png" width="400" alt="Stock main screen with the 48 kHz scope"> | <img src="docs/images/refit-main.png" width="400" alt="Refit main screen, zoomed in to 16 kHz with RIT on"> |

Both show the same band. Stock always shows 48 kHz of it. Refit is zoomed in to 16 kHz here, with RIT on: amber marks where you transmit, light blue where you listen.

<sub>All pictures on this page were drawn by the firmware itself, running in an emulator on a made-up band.</sub>

## What's new

### Zoom

<img align="right" hspace="14" src="docs/images/zoom.gif" width="340" alt="The scope zooms in from 48 kHz to 1.6 kHz">

The scope goes from 48 kHz down to 1.6 kHz in 16 steps, and the grid lines are always at round numbers. The narrower the view, the finer the detail, so two CW stations 50 Hz apart show up as two.

When you turn the dial, the stations can move past you as they always did. Or the scope holds still and you move across it.

There are ten color palettes, and a contrast setting that lifts weak signals out of the noise.

<br clear="right">

### CW Focus

<img align="right" hspace="14" src="docs/images/cw-focus.png" width="340" alt="CW Focus: tall waterfall and two lines of decoded text">

This is a second main screen, made for CW: a tall waterfall, two lines of large decoded text, and icons for what is switched on. What you hear is green and what you send is amber.

The decoder is new, too. It follows 8 to 47 WPM, puts up with fading and with stations that are a little off your tone, and prints prosigns.

You also get four message memories with a repeating CQ, a peak filter, and a button that tunes to the station you hear. If you like, a second key goes into the jack on the head.

<br clear="right">

### A menu that explains itself

| Stock 1.81 | Refit 2.0 |
|:---:|:---:|
| <img src="docs/images/stock-menu.png" width="400" alt="Stock system menu with one setting on the screen"> | <img src="docs/images/refit-menu.png" width="400" alt="Refit menu with a list of CW settings, help text and the button that does the same"> |

Hold FUNC, as before. Settings are sorted by topic, and every one of them has a line or two of plain help and tells you which button does the same. Changes count at once. Pin the ones you use most and they are on a page of
their own.

### Your antenna at a glance

| One band | All bands |
|:---:|:---:|
| <img src="docs/images/swr-band.png" width="400" alt="SWR curve of the 40 m band with a cursor"> | <img src="docs/images/swr-bands.png" width="400" alt="The best SWR of each band as colored tiles"> |

Hold POW and press SWEEP. The radio sends 2 W for less than a second and draws the SWR over the whole band, or it goes through all ten bands in nine seconds. It stays inside the ham bands.

The antenna tuner has a new search that works out the match instead of hunting for it. On the test radio it took about 0.2 seconds a band, and it tells you the SWR that it got.

### Made for the field

| Daylight | CW Focus in Daylight |
|:---:|:---:|
| <img src="docs/images/daylight-usual.png" width="400" alt="The main screen, dark on light"> | <img src="docs/images/daylight.png" width="400" alt="CW Focus, dark on light"> |

Daylight turns the screen dark on light, so you can read it in the sun. The voltage turns amber and then red when your kind of battery runs low, and the radio can lower its power by itself from there. Dim After turns the
light down while you only listen. For QRPp there are 0.5, 0.2 and 0.1 W.

### And for voice

- Four voice messages of up to 15 seconds, recorded with the hand mic. Hold a button and the radio calls CQ for you.
- Clean TX keeps loud words from splattering onto the stations next to you.
- Noise reduction in three strengths, an automatic notch for whistles, and a notch that you set yourself, from 50 to 1500 Hz wide.
- Filters by width and center, or by their low and high edge, instead of two fixed windows that overlap.

## What's fixed

| In stock 1.81 | With Refit |
|---|---|
| The SWR meter reads 1.0 at 5 W when the real SWR is 1.5 | It reads 1.5 |
| At the lowest volume a station is still easy to hear | 39 even steps, the lowest 23 dB quieter |
| A strong false signal shows on the scope after you transmit, and the receiver needs a moment to settle | The false signal is gone and the receiver is back at once |
| A burst of loud audio at power-on | The sound fades in |
| Quick dits get lost if you are ahead of the keyer | They are remembered |
| The first dits after a change of power or mode are weak, the very first one under 2 W of 20 | Full power within the first dit |
| QSK Time 0 ms is really 50 ms | 0 is 0. The switch is now called Break-In, because that is what it does |
| The filter knob suddenly tunes by 100 kHz, because a small window closed | It stays on the filter until you hold it |
| A worn knob jumps back and forth | Its clicks go the way you turn it |
| A mic key that is stuck keeps the radio transmitting | It stops after a time that you choose, and so does a stuck Morse key |
| With the screen off, holding POWER does nothing | The radio switches off |
| The CW decoder wants 18 to 22 WPM, right on the tone | 8 to 47 WPM, up to 90 Hz off |

The [guide](docs/guide.md) has all settings and where to find them.

## Install it

You need the G90's USB cable for updates and a computer with a recent Chrome, Edge or Firefox.

1. Download firmware V1.81 [from Xiegu](https://xiegu.eu/sdm_downloads/xiegu-g90-firmware-v1-81-25-08-25). Refit is a patch, so it needs the original.
2. Open the [flasher](https://dechristopher.github.io/g90-refit/) and drop the file on it. It checks the file and applies the patch on your computer. Nothing is uploaded.
3. Follow the pictures, first for the main unit and then for the head.

You can go back to stock whenever you like, with the same page. The bootloader of the radio is never touched, so if a transfer breaks off you start it again. [Installing and going back](docs/install.md) also covers other programs,
the command line, and what to do if something goes wrong.

## How well is it tested?

KF1BER uses it on the air, on one G90 with a serial number that starts with V. More than 4,000 automatic tests run the real firmware of both units in an emulator, with Xiegu's version beside it, and compare what they
receive, send and draw.

Some things have only been tested in the emulator so far, among them Clean TX, the power below 1 W, the first dit, and the times for break-in. [findings.md](docs/findings.md) says so for every feature. If your
G90 behaves differently, please [open an issue](https://github.com/dechristopher/g90-refit/issues) and say what System, Version shows.

## Build it yourself

You need a Mac with Apple's command line tools, [uv](https://docs.astral.sh/uv/), Xiegu's two V1.81 files in `firmware/stock/`, and the AES key of the update files in `.g90key`.

    uv run g90fw.py build main
    uv run g90fw.py build head

Every patch is a folder in `patches/` with a few C files and a list of the places in Xiegu's code that it hooks into. [findings.md](docs/findings.md) is the map of that code, and [releasing.md](docs/releasing.md) tells how a
release is made and how to check that one was built from this source.

## Thanks

- Xiegu, for a radio that is worth the trouble.
- Dale Farnsworth, for [g90updatefw](https://github.com/DaleFarnsworth/g90updatefw), which flashed every version of this on the way to 2.0.
- He-no3opbc9l, for [xg-flasher](https://github.com/He-no3opbc9l/xg-flasher), which showed that a G90 can be flashed from a web page.
- Everyone who has written down what bothers them about the G90. A good part of this list is yours.

## License

[GPL-3.0](LICENSE). Refit is a hobby project and has nothing to do with Xiegu. Neither this repository nor its releases contain Xiegu's firmware. You install it at your own risk, and you are responsible for what your station
sends.

73 de KF1BER
