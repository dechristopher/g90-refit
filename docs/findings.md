# G90 V1.81 findings

Checked on 2026-12-21 against the official images. Supersedes `research.md` where they disagree.
Evidence labels: **emulated** = the real routine was run in a Cortex-M4 emulator; **static** = read from
disassembly; **reported** = someone else's claim. **radio** = seen working on the owner's radio.
`zoom-main`, `zoom-head` and `filter-head` together: **radio**, 2026-12-21, "work great and are reliable". RIT was added to the zoom
patches after that and is only **emulated** so far.

## Corrections to research.md

| research.md said | What we found |
|---|---|
| Recover the AES key with an SWD RAM dump | Not needed. The key is published in the source of `sstjohn/x6100-rxhold`. It decrypts every official image we have, and V1.81 re-encrypts byte for byte. |
| FFT Scale was a span/zoom control that got disabled | It was only ever a vertical "spectrum reference level". The V1.78 manual fixes the span at 48 kHz. V1.79b02 pinned the scale to AUTO. |
| Re-enable it by un-gating the menu | The head gate is 3 bytes, but the V1.81 body computes the value and never uses it (**emulated**: scale 1, 2, 5 and 10 give identical output). |
| Independent filter edges were disabled | V1.79b02 replaced them with two adjustable band-pass filters (BPF1/BPF2). |
| Use `SydneyOwl/g90toolkit` | The repository now returns 404. |
| Nobody has built open G90 firmware | `He-no3opbc9l/g90-open` ships experimental open-firmware binaries for both units; no source yet. |

## Images

- `.xgf` = AES-256-ECB over the raw application image, loaded at `0x08004000`. Same key for both units. No header.
- Patched V1.81 head images reportedly run on real radios (`DE8MSH/Xiegu_G90_Hacks`, **reported**), so the
  bootloader does not appear to reject modified images.
- Head: ends `0x08024630`, settings pages from `0x0803d000`, about 98 KB free between them.
- Main: ends `0x0802f2e0` of 1 MB. Earlier official main images were larger than our patched one.

## Main unit V1.81

| Address | What |
|---|---|
| `0x0800b444` | main loop; the last good head frame (24 words) is at `0x2000d968` |
| `0x0800880c` | receive interrupt, one 32-sample I/Q block at 48 kHz every 667 us; finished block at `0x200058fc` |
| `0x08008034` | spectrum: window, 1024-point complex FFT, averaging, 160 pixels out at `0x20005b0c`. S-meter and squelch use the same FFT |
| `0x080082a4` | pixel loop: `bin = ceilf(6.4 * pixel)`, then sums 6 bins (46.9 Hz each) |
| `0x200003c0` | display reference: smoothed mean of the 160 pixels, used by nothing else |
| `0x08007618`, `0x080076b8` | load the high-edge and low-edge audio filter from tables: 256 steps of 50 Hz each. `0x0800cff0` does the same for the I/Q low-pass |
| `0x080078bc` | applies the audio filter, once, after demodulation. All the edge-driven filters are receive-only (**static**) |
| `0x0800dfe0` | `1200 / WPM` dot length, so the CW keyer is in the main unit (**static**) |
| `0x2000db30` up | heap start; about 130 KB of SRAM above it is free. The zoom patch uses `0x20018000` to `0x2001e000` |

## Head unit V1.81

| Address | What |
|---|---|
| `0x200057ec` | settings, saved to flash at `0x0803e000` and sent to the main unit as a 96-byte frame. Words `0x58` and `0x5c` are unused; `0x5c` holds the CRC in the sent copy |
| `0x0800ad94` | FFT Scale handler; `0x0800b34c` switches between it and AVE |
| `0x0802040c` | functions that can be put on the knob with "User define": `{name, handler, 1}` |
| `0x0800aba8` | filter knob handler: moves BPF1 or BPF2 by 50 Hz, width fixed |
| `0x20000014` | pointers to 5 filters (SSB, digital, CW, NFM, AM): `{selected, middle, range, lo1, hi1, lo2, hi2}`; the passband is the overlap |
| `0x08008db0` | power-on check: any window that is not the stock width is put back to stock |
| `0x0800955c` | spectrum painter; edges at `x = Hz/300 + 80`, only called from `0x0800c2ee` |
| `0x08020a68` | system menu: ten 0x34-byte entries, run by `0x080108dc(table, count, ...)` |
| `0x0800f6d4` | CALL SIGN EDITOR, an existing on-radio text entry screen (possible base for CW messages) |

## Patches

| Patch | Unit | Effect |
|---|---|---|
| `zoom-main` | main | Second FFT of a decimated copy of the I/Q. 40 spans, 48 kHz to 1.5 kHz, bins down to 5.9 Hz. No change until the head sends a zoom code |
| `zoom-head` | head | "FFT Scale" becomes "FFT Span"; the passband is drawn to scale |
| `filter-head` | head | System menu item "Filter Mode: Stock / Simple" |

**Zoom.** Clockwise zooms in, about 9 % a step. In CW the tuned signal stays on its stock pixel at every span. In other modes the
view stays centred on the carrier. One setting covers both VFOs and all bands, and it survives power-off.

**RIT.** Stock retunes the receiver by the RIT offset (settings word `0x54`, signed low half, Hz) and draws the spectrum around the
receiver, so stations slide and the passband stands still. Now the dial frequency keeps its pixel, stations stand still, and the
passband moves by the offset. At full span 500 Hz is under 2 pixels, so it only really shows when zoomed. Off while
transmitting, as in stock. AM and FM receive 100 Hz above the dial; the view now allows for that too. Flash both units.

**Simple filter.** Press the filter knob to swap between width (`W500`) and centre (`C700`, in audio Hz). Width moves in 50 Hz
steps up to 1 kHz, then 100 Hz. Centre moves in 50 Hz steps. Limits: 50 Hz to 1.3 kHz wide in CW, 50 to 4600 Hz audio in
SSB and digital. AM and FM have width only, never wider than stock. Either "reset BPF" key resets the filter. Stock mode is
unchanged. Changing Simple to Stock puts back any window that is not the stock width, and so does flashing stock firmware.

The stock filters are not brick walls. Calculated from their tables, "200 Hz" is about 290 Hz wide at -6 dB, "100 Hz" about 190.

**Emulated** (121 tests): with zoom and RIT off the spectrum is bit-identical to stock; a signal in the middle of the real passband is
drawn in the middle of the painted one at every RIT and zoom tried; tones land on the right pixel in SSB, CW and CWR; two carriers 50 Hz
apart separate; strong signals outside the view fold in below -80 dB; the painted passband lines up; stock filter mode matches
the stock image for every knob move tested; settings survive a save and reload.

The zoom adds about 15 % to the receive interrupt (31,900 to 36,700 instructions a block in CW with NR and NB off). The owner
reports no trouble in use. RIT adds nothing to speak of.

Run the tests with

    uv run --with pytest --with unicorn --with numpy --with cryptography pytest -q tests

## Next

CW message memory. What is there to build on (**static**):

- Main: the keyer `0x0800e024` runs every millisecond from the timer at `0x0800add8`. Its object at `0x2000bcf8` starts with two
  callbacks: key output (`0x0800ad6c`) and paddles (`0x0800ad1c`, bit 0 and bit 1). `+0x38` is the dot length in ms, `+0x3c` the
  dash ratio, `+0x30` the hang time.
- Head: the CALL SIGN EDITOR `0x0800f6d4`; the mic F1/F2 assignments in the system menu; key tables at `0x08020300`,
  `{event, argument, handler}`; about 98 KB of free flash.
