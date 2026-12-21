# G90 V1.81 findings

Checked on 2026-12-21 against the official images. Supersedes `research.md` where they disagree.
Evidence labels: **emulated** = the real routine was run in a Cortex-M4 emulator; **static** = read from
disassembly; **reported** = someone else's claim. Nothing here has been run on a radio.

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
| `0x0800b444` | main loop; reads the head frame at `0x2000d968` |
| `0x08007fe4` | scale setter: `exp(-0.767528 * (min(v,10) - 1))` to `0x20000194`, which nothing reads |
| `0x08008034` | spectrum: window, 1024-point complex FFT, averaging, 160 pixels out at `0x20005b0c` |
| `0x080082a4` | pixel loop: `bin = ceilf(6.4 * pixel)`, then sums 6 bins (46.9 Hz each) |
| `0x0800dfe0` | `1200 / WPM` dot length, so the CW keyer is in the main unit (**static**) |

## Head unit V1.81

| Address | What |
|---|---|
| `0x0800ad94` | SCALE popup: `movs r3,#1` is the max, copied to the min at `0x0800adb0` |
| `0x080117a0` | clamp helper `(int *value, delta, min, max)` |
| `0x0800955c` | spectrum painter; passband edges at `x = Hz/300 + 80` (divide by 300 appears 5 times) |
| `0x0802040c` | knob menu table: `{name, handler, 1}` |
| `0x0800f6d4` | CALL SIGN EDITOR, an existing on-radio text entry screen (possible base for CW messages) |
| `0x200057ec` | outgoing 96-byte frame; scale is the low nibble of byte `0x13 + 16 * vfo` |

## Span patch status

`patches/span-main` turns the unused scale value into a frequency zoom: 1 = 48 kHz, 2 = 24, 3 = 12, 4 = 6 kHz total.
`patches/span-head` unlocks the popup to 1..4 and relabels it SPAN.

Emulated: scale 1 output is bit-identical to stock, tones land where expected at each zoom, and the popup changes
only its own nibble. Still to do:

1. Head: the passband overlay still assumes 300 Hz per pixel, so it is drawn at the wrong width when zoomed.
2. Main: 6 bins are still summed per pixel, so peaks smear and shift left by up to 6 bins at high zoom.
3. Head: value 1 displays as "AUTO"; it should show the span.
4. Everything on real hardware.
