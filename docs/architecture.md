# How Refit is built

This page explains how the patches, the build tool and the memory of the radio work together. Read it before you write a patch. [CONTRIBUTING.md](../CONTRIBUTING.md) tells you how to start, and [findings.md](findings.md) contains what we know about Xiegu's code.

- [Two units](#two-units)
- [From Xiegu's file to ours](#from-xiegus-file-to-ours)
- [How a patch gets in](#how-a-patch-gets-in)
- [patch.toml](#patchtoml)
- [hook.c](#hookc)
- [One patch that changes another](#one-patch-that-changes-another)
- [Shared headers](#shared-headers)
- [When your code runs](#when-your-code-runs)
- [Memory](#memory)
- [Settings](#settings)
- [How the two units talk](#how-the-two-units-talk)
- [The build tool](#the-build-tool)
- [The tests](#the-tests)

## Two units

![The two units, their processors, and the link between them](images/two-units.svg)

Each unit has its own processor, its own firmware file and its own patches. The name of a patch ends with `-head` or `-main`. A function that needs both units has two patches, for example `volume-head` and `volume-main`.

People flash one unit after the other, so for some minutes the versions are different. Each unit must also work with an older version of the other one. The function may be missing during that time, but nothing else may stop working.

## From Xiegu's file to ours

An `.xgf` file is the program as it is in the flash from `0x08004000` on, encrypted with AES-256. It has no header, no checksum and no signature. We do not have Xiegu's source code, so we cannot compile a new firmware. Refit does two things to the image:

1. It adds its own code behind the end of Xiegu's code.
2. It changes a few of Xiegu's instructions so that they jump to the new code. These places are called sites.

All other bytes stay as they are. Refit changes fewer than 750 bytes of Xiegu's firmware. Everything else is new code behind it.

## How a patch gets in

![A site in Xiegu's code calls power-head, which calls Xiegu's main loop and then a function that menu-head replaces](images/one-patch.svg)

The picture shows the question for your country at the first start. It uses all three connections that exist:

1. **From Xiegu's code to ours.** A site in `patch.toml` replaces an instruction.
2. **From our code to Xiegu's.** `AT(address)` gives one of Xiegu's functions a name in C.
3. **From one patch to a later one.** The earlier patch has an empty function, and the later patch replaces it.

Every patch is a folder in `patches/`:

| File | Contents |
|---|---|
| `patch.toml` | The purpose of the patch, and its sites |
| `hook.c` | The new code. A patch that only changes numbers does not need it, for example `tone-head` |
| `*.h` | Parts of `hook.c`, if it is long |

`patches/order.toml` contains the names of all patches of a unit, in the order in which the build tool applies them. A patch can only use functions of the patches before it. [patches.md](patches.md) lists all of them with their size, their sites and what they use.

## patch.toml

```toml
name = "power-head"         # the name of the folder
unit = "head"               # or "main"
base = "8d48b9f2..."        # SHA-256 of Xiegu's file that the patch is for
about = "Moving pictures when switching on and off, ..."
src = "hook.c"              # leave it out if there is no code

[[site]]                    # say which function this is, and what the old bytes do. Here: main(), the call of the main loop
addr = 0x08009414
old = "03f050ff"
bl = "main_loop_once"
```

A patch can have as many sites as it needs. Each site has an address, the old bytes, and one replacement:

| Key | Meaning |
|---|---|
| `addr = 0x...` | An address in Xiegu's firmware |
| `addr = "name"` | A function of an earlier patch. See [below](#one-patch-that-changes-another) |
| `old = "..."` | The bytes that must be there now, as hex digits. This number of bytes is replaced |
| `new = "..."` | Puts these bytes there |
| `bl = "name"` | Puts a call of this function there, 4 bytes. The function returns to the next instruction |
| `b = "name"` | Puts a jump to this function there, 4 bytes. The function returns to the caller of the old code |
| `word = "name"` | Puts the address of this function or table there, 4 bytes. Use it for tables of pointers |

If the replacement is shorter than `old`, the build tool fills the rest with `nop`.

The build stops with an error in these cases:

- The bytes at a site are not the ones in `old`. This protects you from a patch for another version of the firmware.
- Two patches change the same byte.
- Two patches have a global function with the same name. Make your functions `static` if no other patch needs them.
- A patch uses a function that no patch before it has.
- The image is too large for its part of the flash.
- The code has variables that can change (see the next section), or it causes a compiler warning.

## hook.c

This is ordinary C11, with these limits:

- **No global variables.** There is no start-up code that would set them. `static const` tables are fine. For everything that changes, use a structure at a [fixed address](#memory).
- **No library.** There is no libc. Xiegu's firmware has a small `sprintf` at `0x0801baed` in the head, and many patches use it.
- **Nobody saves the registers for you.** A site at the call of a function is easy, because C code can replace it. In the middle of a function, the code after the site still needs its registers. Then write a small `naked` function in assembler that saves them and calls your C code. Avoid this if you can find a call nearby.

To call one of Xiegu's functions, give it a name. The address is odd because this is Thumb code:

```c
#include "../direct.h"
void delay_ms(int) AT(0x0800a465);
```

The head is compiled for size (`-Oz`), because its flash has little room left. The main unit is compiled for speed (`-O2`), because its audio interrupt has little time.

Each file begins with a comment: what the patch is good for, how Xiegu's firmware does it, and why the patch does it differently. Please do the same.

## One patch that changes another

Patches must not change each other's source code to work together. If a patch must call code that comes later in the order, it has an empty function for it:

```c
__attribute__((naked)) void started(void) { __asm__("nop\n bx lr"); }          /* menu-head puts a branch to its own here */
```

The later patch replaces it by its name, like a site in Xiegu's code. The old bytes are those of `nop` and `bx lr`:

```toml
[[site]]
addr = "started"
old = "00bf7047"
b = "first_start"
```

The function must be `naked` or `weak`. Without one of them, the compiler sees that it does nothing and removes the call. If the function has a result, let the empty one return what is right without the later patch.

In this way, the earlier patch also works without the later one, and a test can leave out patches.

## Shared headers

The headers in `patches/` belong to all patches. Look there before you write a helper of your own.

| Header | Contents |
|---|---|
| `direct.h` | `AT(address)`, for calls of Xiegu's functions |
| `draw.h` | Fonts, text and boxes on the screen, with Xiegu's graphics library |
| `colours.h` | The palettes and the colors of the text |
| `menu.h` | `struct setting`: how a patch describes a setting for the menu. Also the free bits in Xiegu's settings that we use |
| `saved.h` | `struct saved` and `struct newer`: our settings that did not fit there |
| `define.h` | The functions that you can put on a knob or a button |
| `messages.h`, `callsign.h` | The pages for messages, and the callsign with its copy |
| `zoom.h`, `scroll.h`, `filter.h`, `notch.h`, `daylight.h` | What other patches need to know about these functions |
| `recording.h` | A voice message in the flash of the main unit. `voice-main` writes it, and `comm-main` sends it to the flasher |
| `keyer.h`, `voice.h`, `fm.h`, `station.h`, `stuck.h`, `sweep.h`, `sidejack.h`, `extra.h` and others | What the two units tell each other. Both units include the same header, so they cannot disagree |
| `version.h` | The version of the firmware |

## When your code runs

Choose the site for the time when your code must run. A site in the wrong place causes trouble that you do not see in the emulator, because everything there takes as long as it needs.

| Unit | Where | How often | What to remember |
|---|---|---|---|
| Head | Timer interrupt, `0x0800900c` | Every 0.5 ms | It reads the knobs and handles the link. Keep it very short, and do not draw here |
| Head | Main loop, `0x0800d2b8` | As often as possible. A pass takes 0.3 ms, and about 30 ms with a new picture | Keys, menus and drawing. A menu has its own loop, and the main loop waits until you close it |
| Head | Power-fail interrupt, `0x08009054` | When the supply fails | Saves the settings, but the power does not last until the end. Do not depend on it |
| Main | Audio interrupt, `0x0800880c` | Every 667 µs, for 32 samples | About 65 % of this time is in use while you receive, and up to 82 % with all filters on (calculated in the emulator). There is no time for a slow loop here |
| Main | Timer interrupt, `0x0800add8` | Every millisecond | The link and the CW keyer. The audio interrupt can interrupt it |
| Main | Main loop, `0x0800b444` | As often as possible | Tuning, and the change between receive and transmit. The tuner and the relays can stop it for a while |

While the flash is erased, the processor stops: for about 30 ms in the head, and for 1 to 2 seconds in the main unit. Never do this during a transmission.

In the main unit, code that writes the flash must not run from the flash, and nothing else may read the flash in the meantime. `flash_work()` in `voice-main` shows how: it runs from the RAM, with the interrupts and the data cache off, and it restarts the unit if the flash stays busy for more than 4 seconds.

A page in the head has its own loop, and Xiegu's main loop waits until that ends. Two things are then up to you:

- **The link.** The last frame of the main unit stays in the memory. If you wait for an answer, only count new frames, and stop after a time limit. Otherwise a main unit that has stopped keeps your page open forever.
- **POWER.** Only the main loop looks at it. Call `power_is_held()` in `messages.h`, and leave your loop when it says so.

## Memory

The maps below come from [memory.toml](memory.toml), and [memory.md](memory.md) contains every region with its owner. If your patch needs memory, take a free region there first. A test compares this table with all fixed addresses in the sources.

### Flash of the head unit

![Map of the flash of the head unit](images/map-head-flash.svg)

This is the memory with the least room. Each build shows how much is left, and [sizes.md](sizes.md) has the history. The bootloader erases everything below `0x0803e000` when you flash the head. Settings and messages are above it, so they stay.

The page at `0x0803e000` is special. Xiegu's firmware erases and writes it each time you turn off the radio, and also when the DC power fails. Do not put anything there that has no second copy.

### RAM of the head unit

![Map of the RAM of the head unit](images/map-head-ram.svg)

Memory in the first group is 0 when the radio starts, because `keyer-head` moves the end of the cleared memory and the start of the heap to `0x20008968`. If you need more of it, change the two sites in `keyer-head/patch.toml` that contain this address.

Memory in the second group can contain anything after power-on. Set it before you read it, or use a value that cannot be there by accident.

You can also use the striped part, if your page is never open while the radio starts or turns off. The SWR sweep does this.

### Flash of the main unit

![Map of the flash of the main unit](images/map-main-flash.svg)

There is room here, but nobody has tried an image of more than 289,488 bytes. The bootloader may have a limit that we do not know.

### RAM of the main unit

![Map of the RAM of the main unit](images/map-main-ram.svg)

Only the 288 bytes in front of the heap are 0 when the radio starts. All other regions can contain anything. Most patches have a number at the start of their structure that shows if it is ready to use.

## Settings

A setting has three parts.

**A place.** Every setting must be there again after power-off, and also after the DC power fails. `saved-head` does this for you if the setting is in one of these places:

| Place | Header | Room |
|---|---|---|
| `struct more`, `OUR_BYTES` | `menu.h` | Bits that Xiegu's firmware leaves free in its own settings. Nearly all are in use |
| `struct saved` | `saved.h` | 128 bytes, all used. `favorites` is longer than people need, so you can take a byte from its end. `country` came in this way |
| `struct newer` | `saved.h` | 8 bytes, all used |
| Another place in the RAM | `saved-head/hook.c` | The 28 bytes from `UNUSED` on are free in the flash. Add your place to `places[]`. The notch is saved this way |

The main loop looks at all these places. It saves what has not changed for a second, so your patch does not have to do anything. Do not put a value there that changes by itself: each change is written to the flash.

A radio that has never saved your setting has 0 there, or all bits set, or a value of an older version of Refit. All of these must mean the default. The default is what the stock firmware does.

**A description.** Your patch has a `struct setting` with the current choice, a function that sets another one, and their names. See `fast_dial` in `patches/dial-head/hook.c` for a short example.

**A line in the menu.** In `patches/menu-head/topics.h`, add a number at the end of `enum setting_number`, a line in `lines[]` with the help text, and the number in one of the topics. The favorites of all radios contain these numbers, so never change their order. The comment at the top of the file explains the text.

## How the two units talk

The head sends its settings as a frame of 96 bytes, every 28 ms. The main unit sends a frame of 372 bytes every 85 ms, with the spectrum, the S-meter and its state. Xiegu's firmware does not use all bits of these frames. Refit uses some of the free ones, and the headers in the table above say which.

Rules for a new bit or byte:

- Find out what the stock firmware and older versions of Refit send there. This is 0 in most places, but in some all bits are set. This value must mean "nothing new".
- Both frames have a checksum. Change them only at the places that the other patches use, before the checksum is calculated.
- Do not add frames of your own. `jack-head` is the only patch that does this, because a Morse key cannot wait for 28 ms.

## The build tool

`cmd/g90fw` builds everything, with the code in `internal/firmware`. The comment in `internal/firmware/doc.go` explains its parts in detail. In short, for each unit:

1. It finds Xiegu's file by its SHA-256 and decrypts it.
2. For each patch in `order.toml`, clang compiles `hook.c`, and a small linker puts the result at the end of the image.
3. It changes the sites of this patch.
4. It encrypts the image again.

In the head, the linker also saves room:

- **Equal parts.** Before it adds a table, a text or a function, it looks if the same bytes are in the image already. Therefore 18 patches can use the helpers in `draw.h`, and each helper is only there once.
- **Packed texts.** Texts in `TEXT()` have one byte for pairs of letters that are often next to each other. The menu unpacks them.

The same sources always give the same bytes. Never put a date, a path or a random number into the image. (The day on which the radio is flashed comes later: the flasher puts it into the finished file, see `patches/flashed.h`.) The only exception is the label of a local build, which `-id` can set. This is why everyone can [check a release](releasing.md#checking-a-release).

## The tests

The tests in `tests/` run the real firmware, Xiegu's code and ours, in an emulator for the processor (Unicorn). They are normal Go tests. Three packages do the work for them:

| Package | What it does |
|---|---|
| `internal/emu` | `New` makes one unit with these patches, or the stock firmware for the name `"main"`. `Call` runs a function by its name or address, and `Read` and `Write` use the memory. `NewHead` is the head with its screen, knobs and keys. `LCD` is the picture that the firmware has drawn, and the package also reads text, menus and lists from it |
| `internal/bench` | Complete radios for the tests: somebody who turns the knobs and sends Morse code, an antenna, stations on the band, and a microphone |
| `internal/check` | Short names for the usual questions, for example `check.Equal` and `check.Near` |

Go only repeats tests if something has changed that they depend on. This includes the files in `patches/`.

A call that runs for more than 2 minutes, or a test program that uses more than 3,000 MB of memory, is stopped and fails. Without these limits, a test that waits for something that never comes can fill the memory of your computer until it stops.

The emulator shows that the logic is right. It does not know the analog parts, how long the flash takes, or how a real key bounces. [findings.md](findings.md) therefore has a label for each statement: **static** (read in the code), **emulated** (a test shows it) or **radio** (seen on a real G90).
