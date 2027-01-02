<!-- Made by `go run ./cmd/docs maps` from docs/memory.toml and patches/. Change those, and run it again. -->

# Memory maps

Who has which part of the memory, in both units. [architecture.md](architecture.md) explains how the parts work together.

If your patch needs memory, take a free region in [memory.toml](memory.toml) and run `go run ./cmd/docs maps`. A test in `internal/docs` compares the table with the
sources. It finds an address that nobody has claimed, and a structure that is larger than its region.

## Head unit, flash

![Map: head unit, flash](images/map-head-flash.svg)

| From | To | Size | Owner | What |
|---|---|---:|---|---|
| `0x08000000` | `0x08003fff` | 16,384 | bootloader | Receives new firmware. Nothing of ours ever writes here |
| `0x08004000` | `0x0802462f` | 132,656 | Xiegu | The stock firmware V1.81, with about 400 bytes changed |
| `0x08024630` | `0x0803984f` | 86,560 | Refit | The patches, one behind the other, in the order of `patches/order.toml` |
| `0x08039850` | `0x0803c7ff` | 12,208 | free | Room for the image. The build tool refuses a larger one |
| `0x0803c800` | `0x0803d7ff` | 4,096 | free | Not used. Flashing the head erases these two pages |
| `0x0803d800` | `0x0803dfff` | 2,048 | Xiegu | The callsign. Flashing the head erases it |
| `0x0803e000` | `0x0803e38b` | 908 | Xiegu | The settings, the bands and the filters: 227 words. The page is written at power-off, and when the log is full |
| `0x0803e38c` | `0x0803e3ff` | 116 | free | Erased with this page |
| `0x0803e400` | `0x0803e4bf` | 192 | `saved-head` | Our settings |
| `0x0803e4c0` | `0x0803e5b3` | 244 | `saved-head` | What the menus save, and the notches |
| `0x0803e5b4` | `0x0803e7ff` | 588 | free | Erased with this page |
| `0x0803e800` | `0x0803e89b` | 156 | Xiegu | What the menus save: 39 words |
| `0x0803e89c` | `0x0803ec97` | 1,020 | `saved-head` | The log: all other settings, Xiegu's and ours |
| `0x0803ec98` | `0x0803efff` | 872 | `saved-head` | The log: up to 109 changes. Nothing here is erased when the DC power fails |
| `0x0803f000` | `0x0803f7df` | 2,016 | `keyer-head` | The four CW messages |
| `0x0803f7e0` | `0x0803f7fb` | 28 | `keyer-head` | A copy of the callsign (`callsign.h`) |
| `0x0803f7fc` | `0x0803f7ff` | 4 | free |  |
| `0x0803f800` | `0x0803ffff` | 2,048 | Xiegu | The memory channels |

## Head unit, RAM

![Map: head unit, ram](images/map-head-ram.svg)

| From | To | Size | Owner | What |
|---|---|---:|---|---|
| `0x20000000` | `0x20008853` | 34,900 | Xiegu | Variables. While CW Focus is open, `cwview-head` uses the waterfall's (`0x20005a5c`, 4,800 bytes) and the scope's (`0x20006dc8`, 640 bytes) |
| `0x20008854` | `0x20008857` | 4 | `stuck-head` | What it has told the main unit |
| `0x20008858` | `0x2000885c` | 5 | `keyer-head`, `voice-head` | The message that plays, and the open page (`messages.h`) |
| `0x2000885d` | `0x2000885d` | 1 | `volume-head` | The volume knob sets something else |
| `0x2000885e` | `0x2000885f` | 2 | `voltage-head` | The color of the voltage |
| `0x20008860` | `0x20008863` | 4 | `button-head`, `vfo-head` | The last RIT and XIT |
| `0x20008864` | `0x20008865` | 2 | `power-head` | How far the light has come up |
| `0x20008866` | `0x20008873` | 14 | `jack-head` | The key in the side jack (`sidejack.h`) |
| `0x20008874` | `0x20008874` | 1 | `peak-head` | The peak filter is on |
| `0x20008875` | `0x20008875` | 1 | `autotune-head` | It asks for the station (`station.h`) |
| `0x20008876` | `0x20008876` | 1 | `daylight-head`, `power-head` | What happens to pixels on their way to the screen (`daylight.h`) |
| `0x20008877` | `0x20008877` | 1 | `license-head` | Which frequency is amber, red or gray |
| `0x20008878` | `0x2000887f` | 8 | `dial-head` | The speed of the dial |
| `0x20008880` | `0x200088ff` | 128 | `saved-head` | Settings that are saved (`struct saved` in `saved.h`) |
| `0x20008900` | `0x2000891b` | 28 | `notch-head` | The notch in use (`notch.h`) |
| `0x2000891c` | `0x20008929` | 14 | `menu-head` | The place where the menu was left |
| `0x2000892a` | `0x2000892b` | 2 | `dial-head` | When FUNC was last used |
| `0x2000892c` | `0x20008947` | 28 | `vfo-head` | What each VFO keeps until power-off |
| `0x20008948` | `0x2000894f` | 8 | `saved-head` | More settings that are saved (`struct newer` in `saved.h`) |
| `0x20008950` | `0x20008957` | 8 | `dim-head` | When something was last touched |
| `0x20008958` | `0x20008967` | 16 | `cwview-head` | Its tiles and flags |
| `0x20008968` | `0x200097c7` | 3,680 | `power-head` (at certain times) | The picture, while it moves at power-on and power-off |
| `0x200097c8` | `0x200097ef` | 40 | `power-head` (at certain times) | The colors of that picture |
| `0x200097f0` | `0x200097fb` | 12 | `cwview-head` | What it has drawn before |
| `0x200097fc` | `0x200097ff` | 4 | `saved-head` | The last settings that are saved (`struct latest` in `saved.h`) |
| `0x20009800` | `0x20009813` | 20 | `filter-head` | The filter that was asked for |
| `0x20009814` | `0x2000981b` | 8 | `filter-head` | The filter while it is edited (`filter.h`) |
| `0x2000981c` | `0x2000981c` | 1 | `dial-head` | When the main loop was last there, for the light of FUNC |
| `0x2000981d` | `0x2000981f` | 3 | free |  |
| `0x20009820` | `0x20009897` | 120 | `knob-head` | The contacts of the three knobs |
| `0x20009898` | `0x2000989f` | 8 | `saved-head` | Since when the settings are the same |
| `0x200098a0` | `0x200098ab` | 12 | `scroll-head` | Where the scope is (`scroll.h`) |
| `0x200098ac` | `0x200098b3` | 8 | `jack-head` | The message to the main unit |
| `0x200098b4` | `0x200098b4` | 1 | `tuner-head` | TUNE has begun |
| `0x200098b5` | `0x200098b5` | 1 | free |  |
| `0x200098b6` | `0x200098b9` | 4 | `meter-head` | The SWR as a number |
| `0x200098ba` | `0x200098ba` | 1 | `usual-head` | TX is on the screen |
| `0x200098bb` | `0x200098bb` | 1 | `usual-head` | NFM is called FM there |
| `0x200098bc` | `0x200098be` | 3 | `saved-head` | When it has looked at them last, and how often the log was full |
| `0x200098bf` | `0x200098bf` | 1 | free |  |
| `0x200098c0` | `0x200098ff` | 64 | `power-head` (at certain times) | The picture, while it moves |
| `0x20009900` | `0x20009bff` | 768 | `power-head`, `menu-head` (at certain times) | The picture, while it moves. The curves of the SWR sweep, while its page is open |
| `0x20009c00` | `0x2000b4df` | 6,368 | `power-head` (at certain times) | The picture, while it moves |
| `0x2000b4e0` | `0x2000b6df` | 512 | `power-head` (at certain times) | Its colors on the way to black |
| `0x2000b6e0` | `0x2000bfff` | 2,336 | stack | 2.3 KB. The most that the tests have seen is 1.9 KB |

## Main unit, flash

![Map: main unit, flash](images/map-main-flash.svg)

| From | To | Size | Owner | What |
|---|---|---:|---|---|
| `0x08000000` | `0x08003fff` | 16,384 | bootloader | Receives new firmware. Nothing of ours ever writes here |
| `0x08004000` | `0x0802f2df` | 176,864 | Xiegu | The stock firmware V1.81, with fewer than 300 bytes changed |
| `0x0802f2e0` | `0x0803ceaf` | 56,272 | Refit | The patches, one behind the other, in the order of `patches/order.toml` |
| `0x0803ceb0` | `0x0807ffff` | 274,768 | free | Room for the image. The build tool refuses a larger one |
| `0x08080000` | `0x0809ffff` | 131,072 | `voice-main` | Voice message 1. One sector of 128 KB each, because that is the least that can be erased |
| `0x080a0000` | `0x080bffff` | 131,072 | `voice-main` | Voice message 2 |
| `0x080c0000` | `0x080dffff` | 131,072 | `voice-main` | Voice message 3 |
| `0x080e0000` | `0x080fffff` | 131,072 | `voice-main` | Voice message 4 |

## Main unit, RAM

![Map: main unit, ram](images/map-main-ram.svg)

| From | To | Size | Owner | What |
|---|---|---:|---|---|
| `0x20000000` | `0x2000db2f` | 56,112 | Xiegu | Variables |
| `0x2000db30` | `0x2000dc07` | 216 | `keyer-main` | The message that plays, and the decoder for your own keying |
| `0x2000dc08` | `0x2000dc0b` | 4 | free |  |
| `0x2000dc0c` | `0x2000dc17` | 12 | `keyer-main`, `settle-main` | The break-in times (`qsk.h`) |
| `0x2000dc18` | `0x2000dc2f` | 24 | `sidetone-main` | The curve of the sidetone |
| `0x2000dc30` | `0x2000dc4f` | 32 | `stuck-main` | How long a key has been down |
| `0x2000dc50` | `0x2000e7ff` | 2,992 | Xiegu | The heap. The highest address that the tests have seen in use is `0x2000e7b4` |
| `0x2000e800` | `0x2000efef` | 2,032 | free |  |
| `0x2000eff0` | `0x2000efff` | 16 | `meter-main` | The SWR meter |
| `0x2000f000` | `0x2000fd3f` | 3,392 | `tuner-main` | The search for a match |
| `0x2000fd40` | `0x2000ffff` | 704 | free |  |
| `0x20010000` | `0x2001048f` | 1,168 | `tuner-main` | The SWR sweep |
| `0x20010490` | `0x200107ff` | 880 | free |  |
| `0x20010800` | `0x200127ff` | 8,192 | `comm-main` | What a computer asks for at the COMM jack, and the answers |
| `0x20012800` | `0x200147ff` | 8,192 | free |  |
| `0x20014800` | `0x20017fff` | 14,336 | `noise-main` | Noise reduction and the automatic notch |
| `0x20018000` | `0x2002039f` | 33,696 | `zoom-main` | The second FFT, for the zoom |
| `0x200203a0` | `0x20020fff` | 3,168 | free |  |
| `0x20021000` | `0x2002c4ff` | 46,336 | `decoder-main` | The CW decoder |
| `0x2002c500` | `0x2002c54f` | 80 | `settle-main` | The receiver after a transmission |
| `0x2002c550` | `0x2002c57f` | 48 | free |  |
| `0x2002c580` | `0x2002c58f` | 16 | `tone-main` | The test tone |
| `0x2002c590` | `0x2002c5ff` | 112 | `power-main` | The dits at power-off |
| `0x2002c600` | `0x2002c68f` | 144 | `notch-main` | The notch filter |
| `0x2002c690` | `0x2002c6ff` | 112 | free |  |
| `0x2002c700` | `0x2002cc0f` | 1,296 | `clean-main` | The limiter for SSB |
| `0x2002cc10` | `0x2002cc3f` | 48 | free |  |
| `0x2002cc40` | `0x2002cc63` | 36 | `peak-main` | The peak filter |
| `0x2002cc64` | `0x2002cc7f` | 28 | free |  |
| `0x2002cc80` | `0x2002d6bf` | 2,624 | `decoder-main` | The search for a station, for CW Auto Tune |
| `0x2002d6c0` | `0x2002dc7f` | 1,472 | free |  |
| `0x2002dc80` | `0x2002dd1f` | 160 | `clean-main` | The power of the first dits |
| `0x2002dd20` | `0x2002dd7f` | 96 | free |  |
| `0x2002dd80` | `0x2002ddef` | 112 | `clean-main` | Power below 1 W |
| `0x2002ddf0` | `0x2002de0f` | 32 | `fm-main` | The turn of the CTCSS tone, and its filters |
| `0x2002de10` | `0x2002dfff` | 496 | free |  |
| `0x2002e000` | `0x2002e3af` | 944 | `voice-main` | The voice messages: state, buffers, and the code that writes the flash |
| `0x2002e3b0` | `0x2002f7ff` | 5,200 | free |  |
| `0x2002f800` | `0x2002ffff` | 2,048 | stack | 2 KB, and the tests have seen less than that in use |

## Main unit, RAM that only the processor can reach

| From | To | Size | Owner | What |
|---|---|---:|---|---|
| `0x10000000` | `0x1000ffff` | 65,536 | `voice-main` | A voice message, while you record it and until it is saved |
