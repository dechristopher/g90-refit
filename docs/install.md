# Installing and going back

The G90 is two computers: the main unit does the radio, and the head has the screen and the buttons. Refit has a part for each, so there are two transfers, one after the other.

- [Before you start](#before-you-start)
- [From the browser](#from-the-browser)
- [Updating Refit](#updating-refit)
- [Going back to stock](#going-back-to-stock)
- [If something goes wrong](#if-something-goes-wrong)
- [With another program](#with-another-program)

## Before you start

You need:

- The G90's USB cable for updates, from USB to a 3.5 mm plug. It has a serial chip inside, so an ordinary audio cable will not do.
- A computer with a recent Chrome, Edge, Opera or Firefox. Safari, phones and tablets cannot reach the cable. For those there is [another way](#with-another-program).
- A power supply that will not be interrupted, or a well charged battery.
- Xiegu's firmware V1.81, [from their site](https://xiegu.eu/sdm_downloads/xiegu-g90-firmware-v1-81-25-08-25). The flasher takes the download as it is, zipped or not.

Take a photo of the settings that you care about. On the test radio they all survived, but Xiegu recommends a factory reset with every update.

If your radio does not have V1.81 yet, it is a good idea to flash Xiegu's V1.81 first, with "Go back to stock 1.81" on the same page. Then you know that your cable works and that the way back does, too.

Refit has been tried on a G90 whose serial number starts with V. There are no reports from others yet.

## From the browser

Open the [flasher](https://dechristopher.github.io/g90-refit/), drop Xiegu's zip on it, and click Continue. The page checks that it is the real V1.81 and applies the patch. All of that happens on your computer.

**Main unit**

1. Switch the radio off and unplug its DC power.
2. Plug the cable into COMM on the back.
3. Click Start, and choose the USB serial port if the browser asks.
4. Plug the DC power in again and press POWER.

The radio may blink COMM LOST meanwhile. That is normal.

**Head**

1. Switch the radio off and unplug its DC power.
2. Move the cable to the lower jack on the left side of the head. The upper one is for headphones.
3. Click Start.
4. Plug the DC power in again. Hold the VOL knob in and press POWER. Let go when the page says that it erases.

The screen of the radio stays dark until it is done.

Unplug the cable when both are finished. The start-up screen now says G90 Refit, and System, Version in the menu shows the same number for both units.

Do not leave the cable plugged in when you switch the radio on in everyday use. Xiegu's manual warns that this can start an update.

## Updating Refit

A later version goes in the same way, on top of the one that you have. It needs both units again, and the page has kept Xiegu's files if you use the same browser. Settings and CW messages stay. Voice messages are kept in the main
unit, and we do not know yet whether they survive its update.

## Going back to stock

Choose "Go back to stock 1.81" on the same page and do the same steps. Stock ignores the settings that only
Refit has, and keeps using its own.

The bootloader, the small program that takes the new firmware, is never overwritten. That is why there is always a way back.

## If something goes wrong

| What you see | What to do |
|---|---|
| The transfer stopped halfway | Switch the radio off, unplug DC, and do the same unit again. The old firmware is erased before the new one goes in, so until then the unit does not start. Its bootloader does, and that is all it takes |
| Nothing happens after POWER | Main unit: is the plug all the way in, and in COMM? Head: is it the lower jack, and was VOL held in before POWER was pressed? |
| "The radio started as usual" | VOL was not held, or let go too early. Switch it off and try again |
| No port in the browser's list | Try another USB socket and look for the maker of the cable's chip (often CH340, FTDI or Silicon Labs). Windows may need its driver |
| "Something else is using it" | Close logging programs, WSJT-X, rig control and other tabs that use the port |
| COMM LOST stays after both units are done | Switch off, wait 15 seconds, unplug the cable, and switch on. If it is still there, flash the main unit again |
| Something behaves oddly | Factory reset: radio off, hold FUNC, press POWER, and confirm with PRE. Your messages and most of the settings that only Refit has should stay |

"What the radio says" below the picture on the page has everything that the bootloader wrote. Please copy it into your [issue](https://github.com/dechristopher/g90-refit/issues) if you get stuck.

## With another program

Click "Save the files instead" on the page. You get `G90_MainUnit_v2.0.xgf` and `G90_DispUnit_v2.0.xgf`, which go into the radio like Xiegu's own. Without a browser, this makes the same two files from a
[release](https://github.com/dechristopher/g90-refit/releases) and Xiegu's V1.81:

    uv run g90fw.py apply G90_Refit_v2.0.json G90_MainUnit_Fw_V1.81.xgf G90_DispUnit_Fw_V1.81.xgf

They contain Xiegu's firmware, so please do not pass them on.

[g90updatefw](https://github.com/DaleFarnsworth/g90updatefw) by Dale Farnsworth runs on Linux, macOS and Windows:

    g90updatefw G90_MainUnit_v2.0.xgf PORT
    g90updatefw G90_DispUnit_v2.0.xgf PORT

`PORT` is `COM5` or the like on Windows, `/dev/cu.…` on a Mac and `/dev/ttyUSB0` on Linux. The steps at the radio are the same as above. The program always tells you to hold the volume knob, but on the G90 that is only for the head.
Look for `Complete!`, which comes from the radio. `Upload complete.` comes from the program, and it prints that even if it had to give up.
An `R` among the dots is a block that was sent again. If they do not end, stop it with Ctrl-C, switch the radio off, and start that unit again.

Any terminal program that can send XMODEM-1K works, too: 115200 baud, 8N1, press a key while the bootloader counts down, choose 1, and send the file.

Neither the bootloader nor these programs check that a file is for the unit that you send it to. The web page does.
