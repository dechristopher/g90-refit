# Contributing to G90 Refit

Thank you for your interest in Refit. You can help even if you have never written firmware. Reports from real radios are worth as much as code.

- [Help without code](#help-without-code)
- [What you need to build it](#what-you-need-to-build-it)
- [Where to find what](#where-to-find-what)
- [Try a change on your radio](#try-a-change-on-your-radio)
- [Your first change: add a country](#your-first-change-add-a-country)
- [Add a setting](#add-a-setting)
- [Add a patch](#add-a-patch)
- [Test your change](#test-your-change)
- [Rules](#rules)
- [Send a pull request](#send-a-pull-request)

## Help without code

- **Tell us how Refit works on your radio.** We know only one radio, and its serial number starts with V. [Fill in this form](https://github.com/dechristopher/g90-refit/issues/new?template=radio.yml) with your serial number (the first letters are enough) and the text on your Version page.
- **Check the functions that you use.** All of them work on that one radio, and we do not know about others. [flashing.md](docs/flashing.md) has a short check for almost every function. The status table in [findings.md](docs/findings.md) shows how each one was tested.
- **Check the rules of your country.** The tables are in [countries.h](patches/license-head/countries.h). If a band or a license is wrong, send us a link to the official text.
- **Report a problem.** Tell us what you did, what you expected, and what happened. Also tell us the mode, the band and the settings that are different from the defaults. A photo of the screen helps.

## What you need to build it

- [Go](https://go.dev) 1.26 or newer. It downloads the few packages that the tools use.
- clang. On a Mac, it is in Apple's command line tools (`xcode-select --install`). The regular LLVM works too. If you have more than one, write the path of the one you want in `$G90_CC`.
- Xiegu's two V1.81 files in `firmware/stock/`. [The installation page](docs/install.md#before-you-start) has the link.
- The AES key of the update files, as 64 hex digits in the file `.g90key`. It is not in this repository. [findings.md](docs/findings.md#what-we-believed-at-first) tells you where it was published.

Build both units:

    make build

The new files are in `build/`, and the flasher on your computer now has them too. The tool also shows their size and the room that is left. It does not overwrite a file. If a file is there already, use `go run ./cmd/g90fw build -o build/NAME.xgf head`. `make` without a word after it shows what else there is.

The tests need two more things:

- [Unicorn](https://www.unicorn-engine.org) 2.1.1 or newer, the emulator for the processor, and `pkg-config`: `brew install unicorn pkgconf` on a Mac, or `apt install libunicorn-dev pkg-config` on Debian and Ubuntu.
- For the page of the flasher: Chrome or Chromium, and Node.js. Without them, the tests of the page are skipped. If the browser is in an unusual place, write its path in `$G90_BROWSER`.

### Without Xiegu's files and the key

    make check

This looks at the format, compiles every patch, and runs the tests that do not need the firmware. These are the ones of the site's texts and links, of the build tool, and of code that also runs on your computer, for example the CW decoder and the speech limiter. It skips all others, because they run the firmware in the emulator. With `make container DO=check`, you only need Docker.

After a change in `docs/guide.md` or `docs/install.md`, `go run ./cmd/docs guide` makes the pages of the site again.

### Or use a container

With [Docker](https://www.docker.com), you do not need any of these tools on your computer. You still need Xiegu's two files and the key.

    make container
    make container DO=check
    make container DO=test
    make container DO='test T=menu'

The first line builds both units into `build/` and updates the flasher on your computer. The others run the tests that need no firmware, all tests, or only those in `tests/menu`. The first time, Docker downloads the tools, and the image needs 2 GB on your disk. The tests use up to 4 GB of memory.

The container can read your copy of the project, but it can only write to `build/` and `web/firmware/`. For `make docs`, `make sizes`, `make pictures` and `make release` you need the tools on your computer.

The container has its own version of clang, so its files are not the same, byte for byte, as those from a Mac. The tests in the container check the code that this version makes. Nobody has tried it on a radio yet.

## Where to find what

| Folder or file | Contents |
|---|---|
| `cmd/g90fw/`, `internal/firmware/` | The build tool. `internal/firmware/doc.go` explains how it works |
| `cmd/docs/` | Makes the maps, the pictures, the films, the charts, and the guide on the site |
| `patches/` | The patches, one folder each, and the headers that they share |
| `tests/` | The tests, one folder for each part of the radio |
| `internal/emu/`, `internal/bench/` | The emulator that runs the firmware, and the radios for the tests |
| `web/` | The site: the page that flashes the radio, and the guide. It has no build step and no libraries, and it loads nothing from other addresses |
| `worker/` | Puts the site on Cloudflare. [releasing.md](docs/releasing.md#the-site) explains it |
| [docs/architecture.md](docs/architecture.md) | How the patches, the build tool and the memory work together. **Read this before you write code** |
| [docs/memory.md](docs/memory.md) | Maps of the memory, and who has which part of it |
| [docs/patches.md](docs/patches.md) | All patches with their size, their sites and what they need |
| [docs/findings.md](docs/findings.md) | What we know about Xiegu's code, and how each function works |
| [docs/sizes.md](docs/sizes.md) | The size of every version |
| [docs/guide.md](docs/guide.md), [docs/install.md](docs/install.md) | The pages for users |
| [docs/releasing.md](docs/releasing.md) | How to make a release |

These two maps show where the head has room, because it has the least:

![Map of the flash of the head unit](docs/images/map-head-flash.svg)

![Map of the RAM of the head unit](docs/images/map-head-ram.svg)

The [architecture page](docs/architecture.md#memory) explains them, and also has the maps of the main unit.

## Try a change on your radio

1. Read [Before you start](docs/install.md#before-you-start). Make sure that you can go back: flash the stock V1.81 once and see that it works.
2. Run the tests. The emulator finds most mistakes before your radio does.
3. Start the flasher on your computer with `make serve` and open http://localhost:8000. It has the version that `make build` made last. For other files, use "Flash files of your own".
4. Do the checks in [flashing.md](docs/flashing.md) for the functions that you changed.

The flasher never writes to the bootloader, so you can flash the radio again if your build does not start. For checks that transmit, use low power and a clear frequency where you may send this mode, and give your callsign. A dummy load is better if you have one.

## Your first change: add a country

This is a good way to learn how a change goes through the project. It needs no knowledge of the hardware.

1. Find the official text for your country: the law or the regulator's document, not a table from a website. You need the bands of each license between 1.8 and 30 MHz.
2. Open `patches/license-head/countries.h`. Copy the table of a similar country and enter your bands. `S(who, from, to)` has the licenses as bits (1 is the first license, 2 the second, 4 the third) and the frequencies in kHz. Put the name and the date of the document in the comment.
3. Add the country at the end of the `enum`, before `COUNTRIES`, and at the end of `countries[]`. Radios save this number, so never change the order. The band plan is `plan_1`, `plan_2` or `plan_3` for your IARU region. If your law says where each mode belongs, make a plan of your own, as Japan has it.
4. Open `tests/license/chart_test.go`. Add the country at the end of the list that begins with `usa`, and its bands to `law`. **Enter the bands again from the official text.** Do not copy them from your first table, because then the test cannot find a mistake.
5. Run `make test T=license` (see [below](#test-your-change)).
6. Add the country to the table in [findings.md](docs/findings.md), with a link to the document, and to the list in [guide.md](docs/guide.md#transmit).

The names have room for 11 letters. Seven licenses for each country are possible.

## Add a setting

1. Decide what the default is. It must be what the stock firmware does.
2. Find a place where it is saved. [Settings](docs/architecture.md#settings) explains which places exist. All of them must still work with what older versions have saved there.
3. Describe it in your patch with a `struct setting` (`patches/menu.h`). `Fast Dial` in `patches/dial-head/hook.c` is a short example.
4. Add its line to `patches/menu-head/topics.h`: a new number at the end of the list, the help text, and its place in a topic.
5. Add its name to `Topics` in `internal/emu/head.go` and its default to `atFirst` in `tests/menu/topics_test.go`. The tests in `tests/saved` then check that it survives when the DC power fails.
6. Write a test for what it does.

The help text is for a person who has never seen the setting. Write what it is good for, not how it works.

## Add a patch

Read [How a patch gets in](docs/architecture.md#how-a-patch-gets-in) first. `patches/tone-head` is the smallest one, with a single site and no code. `patches/dial-head` has everything that a larger patch has: a setting, a saved value, memory of its own, and a function that an earlier patch calls.

1. Find the place in Xiegu's code. Decrypt the file with `go run ./cmd/g90fw decrypt FILE.xgf OUT.bin` and open it in a disassembler such as Ghidra (ARM Cortex, little endian, base address `0x08004000`). [findings.md](docs/findings.md) has a table of the functions and variables that we know.
2. Make the folder `patches/NAME-head` or `patches/NAME-main` with `patch.toml` and `hook.c`.
3. Add its name to `patches/order.toml`, after all patches that it uses.
4. If it needs memory, take a free region in `docs/memory.toml`.
5. Write a test, in the folder of `tests/` that fits best or in a new one. First show with the stock firmware that the problem exists. Then show that your patch solves it, and that nothing else changes.
6. Add what you found out to `docs/findings.md`: the addresses, how it works, and its status (**static**, **emulated** or **radio**).
7. Run `make docs`. This updates the maps, the table of patches, and the guide on the site. Also run it after you change `docs/guide.md` or `docs/install.md`.

## Test your change

Run the tests for the part that you changed:

    make test T=license

Leave out `T=license` to run all of them. They need about 6 minutes on a Mac with 6 cores. The next time, Go repeats only those that your change can affect. Run them before you send your change, because patches share memory, sites and settings.

The tests in `tests/page` open the flasher in a real browser that you do not see, with a simulated radio at its port.

A test is only useful if it fails when the code is wrong. Break your code on purpose, for example with a wrong number or a missing line, and run the test again. If it still passes, it does not test that part.

## Rules

1. **Never add Xiegu's firmware or the key to the repository.** This includes decrypted files and long listings of the disassembly. `.gitignore` leaves out the usual places.
2. **Stock behavior is the default.** A person who changes no settings gets the radio that they know, with fewer faults.
3. **Every setting survives a loss of the DC power.**
4. **Never touch the bootloader.** It is the way back for everyone.
5. **The radio transmits only when the operator wants it.** A function that transmits by itself needs a clear message on the screen, low power, and a key that stops it. It must stay inside the bands.
6. **Each unit works with older versions of the other one.**
7. **Keep it small.** Tell us in your pull request how many bytes your change adds to each unit. In the head, 1 KB is a lot.
8. **Say what you know and how you know it.** "Emulated" is a good status. A guess is fine too, if you call it a guess.
9. **Use code of other projects only if its license allows it**, and name the source.

Texts are in simple English: short sentences, one word for one thing, and no advertising. The pages for users say main unit, head unit, turn on, turn off, press, hold, select and stock firmware.

## Send a pull request

Use one pull request for one thing. If you plan something large, open an issue first, so that you do not work for nothing.

GitHub runs `make check` for your pull request. The tests in the emulator need the key, and GitHub does not give it to a pull request from another account. The maintainer runs these tests before your change gets in.

Your description should answer these questions:

- What is better now, and for whom?
- What did the stock firmware do?
- Which tests did you add, and did all tests pass?
- Did you try it on a radio? Which one?
- How many bytes does it add?

Do not change `patches/version.h`. The version goes up when your change is in the main branch. For the same reason, you do not need to update `docs/sizes.md`.

Refit uses the [GPL-3.0](LICENSE). When you send a change, you agree that it has the same license.

73, and thank you!
