# Installing and going back

The G90 has two units, and each one has its own firmware. The main unit contains the radio. The head unit has the screen and the controls. To install Refit, you flash the main unit first, and then the head unit.

- [Before you start](#before-you-start)
- [Install from the browser](#install-from-the-browser)
- [Update Refit](#update-refit)
- [Go back to the stock firmware](#go-back-to-the-stock-firmware)
- [Troubleshooting](#troubleshooting)
- [Use another program](#use-another-program)

## Before you start

You need:

- The USB cable for G90 updates. It has a 3.5 mm plug and a serial chip inside. An ordinary audio cable does not work.
- A computer with a recent version of Chrome, Edge, Opera or Firefox. Safari and mobile browsers cannot use the cable. If your computer has only Safari, [use another program](#use-another-program).
- A reliable power supply or a fully charged battery.
- [Firmware V1.81 from Xiegu](https://xiegu.eu/sdm_downloads/xiegu-g90-firmware-v1-81-25-08-25). You need both files: `G90_MainUnit_Fw_V1.81.xgf` for the main unit and `G90_DispUnit_Fw_V1.81.xgf` for the head unit. If the download is a ZIP file, you do not have to unpack it.

Take photos of the settings that you need. On the test radio, all settings stayed except the callsign on the start-up screen, but Xiegu recommends a factory reset with each update.

If your radio does not have V1.81 yet, flash the stock V1.81 first. Use "Go back to stock 1.81" on the same page. This also shows that your cable works and that you can go back later.

Refit runs on a G90 with a serial number that starts with V. We have no reports from other radios yet.

## Install from the browser

Open the [flasher](https://dechristopher.github.io/g90-refit/) and drop both of Xiegu's files on the page. The page shows a check mark for each unit when its file is there. Your browser checks that the files are the original V1.81 and applies the patch. The files stay on your computer. Then click "Flash my G90". The button works only when both files are there.

To turn off the radio, hold POWER until the radio turns off. A short press only turns off the screen. The DC power cable can stay connected. Disconnect it only if POWER does not turn off the radio. This can happen when the two units cannot communicate, for example after a transfer that stopped.

### Main unit

1. Turn off the radio.
2. Connect the USB cable to the COMM jack on the back.
3. Click Start. If the browser asks for a port, select the USB serial port.
4. Press POWER.

COMM LOST may blink on the screen of the radio during the transfer. This is normal.

### Head unit

1. Turn off the radio.
2. Move the USB cable to the lower jack on the left side of the head unit. The upper jack is for headphones.
3. Click Start.
4. Hold the VOL knob in and press POWER.
5. Release the knob when the page shows "Erasing".

The screen of the radio stays dark until the transfer is complete.

### After both units

1. Disconnect the USB cable.
2. Turn on the radio. The start-up screen shows the G90 Refit logo and the version.
3. The first time, the radio asks for your country and your license class. Turn a knob to select one, and press OK. If you do not want this, press EXIT.
4. Open the menu and go to System, Version. Both units must show the same number.
5. If you had a callsign on the start-up screen, enter it again. The stock firmware keeps it in a part of the memory that every update erases. Refit has a second copy, so you must do this only the first time.

Disconnect the USB cable for normal use. Xiegu's manual warns that the radio can start an update if the cable is connected when you turn it on.

## Update Refit

To install a later version, do the same steps again. You do not have to remove the old version first. If you use the same browser, it still has Xiegu's files.

Your settings, callsign and CW messages stay. A factory reset still deletes the callsign. The voice messages are in the main unit, and we do not know yet if they stay after an update.

## Go back to the stock firmware

Click "Go back to stock 1.81" on the same page and do the same steps. The stock firmware keeps its own settings and ignores the settings that only Refit has.

The bootloader is the small program in the radio that receives new firmware. The flasher never writes to it, so you can always flash the radio again.

## Troubleshooting

| Problem | What to do |
|---|---|
| The transfer stopped | Disconnect the DC power cable, wait 5 seconds, and connect it again. Then flash the same unit again. The unit does not start until you do this, because the old firmware is already erased. The bootloader still works |
| POWER does not turn off the radio | The two units cannot communicate. Disconnect the DC power cable, wait 5 seconds, and connect it again |
| Nothing happens after you press POWER | Main unit: make sure that the plug is fully in the COMM jack. Head unit: make sure that you use the lower jack, and that you hold VOL before you press POWER |
| "The radio started normally" | You did not hold the VOL knob, or you released it too early. Turn off the radio and try again |
| The browser shows no port | Try another USB port on the computer. Windows may need a driver for the chip in the cable, which is often a CH340, FTDI or Silicon Labs chip |
| "Another program is using the USB cable" | Close logging programs, WSJT-X, rig control programs, and other browser tabs that use the port |
| COMM LOST stays on the screen after both units are done | Turn off the radio and wait 15 seconds. Disconnect the USB cable and turn on the radio. If the message is still there, flash the main unit again |
| The radio does not behave as it should | Do a factory reset. Turn off the radio, hold FUNC, press POWER, and press PRE to confirm. Your messages, and most settings that only Refit has, should stay |

Below the steps, the page has "Messages from the radio". It contains everything that the bootloader sent. If you need help, copy it into an [issue](https://github.com/dechristopher/g90-refit/issues).

## Use another program

First, get the two patched files. You can click "Save files" on the page. Without a browser, use this command (it needs [Go](https://go.dev) and a copy of this repository) with a [release](https://github.com/dechristopher/g90-refit/releases) and Xiegu's two files:

    go run ./cmd/g90fw apply G90_Refit_v2.0.json G90_MainUnit_Fw_V1.81.xgf G90_DispUnit_Fw_V1.81.xgf

Both ways give you `G90_MainUnit_v2.0.xgf` and `G90_DispUnit_v2.0.xgf`. These files contain Xiegu's firmware, so please do not share them. The Version page of the radio will show the day on which you made the files as the date of the last flash.

[g90updatefw](https://github.com/DaleFarnsworth/g90updatefw) by Dale Farnsworth runs on Linux, macOS and Windows. The steps at the radio are the same as above. Flash one unit at a time:

    g90updatefw G90_MainUnit_v2.0.xgf PORT
    g90updatefw G90_DispUnit_v2.0.xgf PORT

Replace `PORT` with the name of your serial port. This is `COM5` or similar on Windows, `/dev/cu.…` on a Mac, and `/dev/ttyUSB0` on Linux.

- g90updatefw always tells you to hold the volume knob. On the G90, do this only for the head unit.
- Wait for `Complete!`, which comes from the radio. The program also prints `Upload complete.` if the transfer failed.
- An `R` between the dots means that the program sent a block again. If the `R`s do not stop, press Ctrl-C. Disconnect the DC power cable, wait 5 seconds, and connect it again. Then flash that unit again.

You can also use a terminal program that can send XMODEM-1K. Set it to 115200 baud, 8N1. Press a key while the bootloader counts down, select 1, and send the file.

**Caution:** The bootloader and these programs do not check that a file is for the correct unit. The flasher page does.
