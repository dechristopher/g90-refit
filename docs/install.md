# Installing and going back

If you've updated a G90 before, you know most of this. It's the same cable and the same two files, and the main unit goes first. The difference is that your browser does the flashing.

- [Before you start](#before-you-start)
- [Install from the browser](#install-from-the-browser)
- [Update Refit](#update-refit)
- [Go back to the stock firmware](#go-back-to-the-stock-firmware)
- [Troubleshooting](#troubleshooting)
- [Use another program](#use-another-program)

## Before you start

You need:

- The USB cable for G90 updates, the one with the 3.5 mm plug. It has a serial chip inside, so an audio cable won't do.
- A computer with a recent Chrome, Edge, Opera or Firefox. Safari and phones can't talk to the cable. If Safari is all you have, [use another program](#use-another-program).
- A power supply you trust, or a full battery.
- [Xiegu's V1.81 firmware](https://xiegu.eu/sdm_downloads/xiegu-g90-firmware-v1-81-25-08-25), both files: `G90_MainUnit_Fw_V1.81.xgf` and `G90_DispUnit_Fw_V1.81.xgf`. If you get a ZIP, leave it as it is.

If your radio isn't on V1.81 yet, flash the stock V1.81 first, with "Go back to stock 1.81" on the flasher page. That also proves that your cable works and that you know the way back.

Take a few photos of your settings. On the test radio, everything survived except the callsign on the start-up screen, but Xiegu recommends a factory reset with every update.

Refit runs on a G90 with a serial number that starts with V. The flasher also knows the bootloader of older radios, whose number starts with another letter, such as X. But nobody has told us yet how Refit itself runs on one, so if that's you, please [tell us how it went](https://github.com/dechristopher/g90-refit/issues/new?template=radio.yml).

## Install from the browser

1. Open the [flasher](https://g90refit.com/) and drop both of Xiegu's files on the page.
2. Look for the check mark on each file. It means that the page has checked it against the original V1.81. The files never leave your computer.
3. Click "Flash my G90" and follow the steps on the page. Here they are, too, in case you want to read ahead.

### Main unit

1. Turn the radio off: hold POWER until it's really off, because a short press only blanks the screen. The DC lead can stay connected.
2. Plug the USB cable into the COMM jack on the back.
3. Click Start. If the browser asks for a port, pick the USB serial port.
4. Press POWER.

COMM LOST may blink on the radio while the main unit is being flashed. That's normal.

### Head unit

1. Turn the radio off again.
2. Move the USB cable to the lower jack on the left side of the head unit. The upper one is for headphones.
3. Click Start.
4. Hold the VOL knob in and press POWER.
5. Let go of the knob when the page says "Erasing".

Do the same if your serial number doesn't start with V. Those radios don't need the knob. They wait for a key from the computer, which is why Xiegu tells you to press the space bar in a terminal program. The page does that for you.

The radio's screen stays dark until the transfer is done.

### First power-up

1. Unplug the USB cable first. According to Xiegu's manual, the radio can start an update if you turn it on with the cable connected.
2. Turn the radio on. You should see the G90 Refit logo and the version.
3. Choose your country and license class, or press EXIT to skip this. The radio only asks once.
4. Hold FUNC and go to System, Version. Both units should show the same number.
5. If you had a callsign on the start-up screen, hold VM and enter it again. The stock firmware keeps it where every update erases it. Refit keeps a second copy, so you only do this once.

The [guide](guide.md) shows what to try next.

## Update Refit

Do the same again with the new version, right over the old one. In the same browser, you don't even need Xiegu's files again.

Your settings, callsign and CW messages stay. A factory reset does erase the callsign.

### Keep your voice messages

They're in the main unit, and flashing it erases them. If your radio already has Refit 2.2 or later, the flasher page can save them first:

1. At the main unit, click "Save them first". Leave the radio on, with the cable in the COMM jack, and click Save. Your radio doesn't change.
2. Click "Flash the main unit". The radio restarts for the update by itself. If it stays off, press POWER.
3. When the main unit is done, leave the cable where it is and click Restore. The page waits until the radio is back on, which takes about 15 seconds, and tells you when the messages are in. If your serial number doesn't start with V, the radio may not restart by itself. Then the page asks you to unplug the DC lead for 5 seconds.

Saving and restoring each take about 6 seconds for a full message. You can also restore them later, because the copy stays in your browser until then, or save them as WAV files.

Versions 2.0 and 2.1 can't send their messages, so you'll have to record them again. Flashing only the head unit leaves them alone.

## Go back to the stock firmware

Click "Go back to stock 1.81" on the flasher page and go through the same steps. The stock firmware keeps its own settings and ignores the ones that only Refit has. If you save your [voice messages](#keep-your-voice-messages) first, you can restore them when you install Refit again.

You can always do this, even after a transfer that failed. The bootloader is what receives new firmware, and the flasher never writes to it.

## Troubleshooting

| Problem | What to do |
|---|---|
| The transfer stopped | Unplug the DC lead for 5 seconds, plug it back in, and turn the radio on the way you did before. The page is still listening and starts over by itself. Until then that unit won't start, because its old firmware is already erased. The bootloader is still there |
| The page says "Trying again" | The radio missed a block, and the page sends it once more. Give it half a minute. If that doesn't help, the page tells you what to do |
| "The USB cable stopped taking data" | Unplug the cable from the computer, plug it back in, and click Try again |
| POWER doesn't turn the radio off | This happens when the two units can't talk to each other, for example after a transfer that stopped. Unplug the DC lead for 5 seconds |
| "Voice messages not saved" or "not restored" | Turn the radio off and on, and click Try again. A copy that the page has saved stays in your browser until the radio has the messages |
| Nothing happens after you press POWER | Main unit: push the plug all the way into the COMM jack. Head unit: check that you're in the lower jack, and hold VOL before you press POWER |
| "The radio started normally" | VOL wasn't held in, or you let go too soon. Turn the radio off and try again |
| The browser shows no port | Try another USB port. Windows may need a driver for the chip in the cable, usually a CH340, FTDI or Silicon Labs |
| "Another program is using the USB cable" | Close WSJT-X, your logger, rig control, and any other browser tab that uses the port |
| COMM LOST stays on after both units are done | Turn the radio off, wait 15 seconds, unplug the USB cable, and turn it on again. If it still says so, flash the main unit again |
| The radio acts up | Do a factory reset: with the radio off, hold FUNC, press POWER, and press PRE to confirm. Your messages, and most of the settings that only Refit has, should survive it |

Still stuck? Under "Messages from the radio", the flasher page has everything that the bootloader said. Copy that into [this form](https://github.com/dechristopher/g90-refit/issues/new?template=flashing.yml), and we'll have a look.

## Use another program

You need the two patched files first. The easy way is "Save files" on the flasher page.

You can also make them without a browser. For that, you need [Go](https://go.dev), a copy of this repository, a [release](https://github.com/dechristopher/g90-refit/releases) and Xiegu's two files:

    go run ./cmd/g90fw apply G90_Refit_v2.2.json G90_MainUnit_Fw_V1.81.xgf G90_DispUnit_Fw_V1.81.xgf

Either way, you get `G90_MainUnit_v2.2.xgf` and `G90_DispUnit_v2.2.xgf`. Please don't share them, because Xiegu's firmware is in there. On the radio's Version page, the date of the last flash will be the day you made the files.

Then flash them with [g90updatefw](https://github.com/DaleFarnsworth/g90updatefw) by Dale Farnsworth, which runs on Linux, macOS and Windows. The steps at the radio are the same as above, but these programs can't save your voice messages. Do one unit at a time:

    g90updatefw G90_MainUnit_v2.2.xgf PORT
    g90updatefw G90_DispUnit_v2.2.xgf PORT

`PORT` is your serial port: something like `COM5` on Windows, `/dev/cu.…` on a Mac, or `/dev/ttyUSB0` on Linux.

- The program always tells you to hold the volume knob. On the G90, that's only for the head unit, and only if your serial number starts with V.
- Wait for `Complete!`, which comes from the radio. `Upload complete.` comes from the program, and it prints that even if the transfer failed.
- An `R` between the dots means that a block was sent again. If the `R`s don't stop, press Ctrl-C, unplug the DC lead for 5 seconds, and flash that unit again.

A terminal program with XMODEM-1K works, too. Set it to 115200 baud, 8N1, press a key while the bootloader counts down, select 1, and send the file. With a serial number that starts with V, the head unit doesn't count down. Hold VOL in at power-on instead.

**Careful:** neither the bootloader nor these programs check that a file is for the right unit. The flasher page does.
