# Flashing

For radios whose serial number starts with V. Nothing in this repository has been run on a radio yet, so go one step at a
time and stop at the first surprise. The stock bootloader is never touched, which should always leave a way back.

You need stock V1.81 for both units (`firmware/stock/`), the two files in `build/`, the USB cable, and a terminal program that can
send XMODEM-1K at 115200 baud. Write down your menu settings first: the vendor asks for a factory
reset before and after every update (radio off, hold FUNC, press POWER, confirm with PRE/ATT).

## Getting into the bootloader

- **Main unit:** cable in the COMM jack on the back. Unplug DC power for a minute first. Then hold the space bar in the terminal while
  you press POWER.
- **Head unit:** cable in the lower COMM jack on the left of the head. Hold the volume knob in while you power on.

Then press `1` (Update FW) and send the file with XMODEM-1K. The bootloader gives up after about 10 seconds. The old
firmware is erased before the new one is written, so do not cut the power during a transfer. While the main unit updates, the
display blinks "COMM LOST"; that is normal.

## Order

| Step | Flash | Check before going on |
|---|---|---|
| 1 | **Stock** V1.81 main, then **stock** V1.81 head | The radio works as before. This proves you can recover |
| 2 | `G90_MainUnit_Fw_V1.81_zoom-main.xgf` | Nothing looks or sounds different: spectrum, audio, S-meter, transmit into a dummy load |
| 3 | `G90_DispUnit_Fw_V1.81_zoom-head+filter-head.xgf` | The checks below |

To go back, flash stock V1.81 to the unit in question.

## Checks after step 3

1. System menu, "User define": choose "FFT Span". The knob now sets the span.
2. Tune a steady carrier in CW and zoom in slowly. It should stay on the same pixel. Repeat in CWR.
3. Listen for clicks or dropouts at 16, 6 and 1.5 kHz, with NR and NB off and then on.
4. Compare the S-meter at 48 kHz and 1.5 kHz: same reading.
5. Transmit into a dummy load while zoomed, then go back to receive. The display should recover within half a second.
6. System menu, "Filter Mode": Simple. Press the filter knob to swap width and centre, and check that the audio follows.
7. Switch off and on. The span, the filter mode and the filter should all be kept.
