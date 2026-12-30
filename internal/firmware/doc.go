// Package firmware builds G90 Refit, and makes and applies its releases. The command cmd/g90fw is a thin layer above it.
//
// # How it works, for whoever has to change it
//
// The G90 has two processors, and each has a firmware of its own: the head unit (screen, knobs, keys; Cortex-M3) and the main unit (the radio
// itself; Cortex-M4). Xiegu publishes both as .xgf files. Such a file is nothing but the program as it lies in the flash from Base on, encrypted.
//
// We have no source of Xiegu's program, so we do not compile a new one. We put our own code behind the end of theirs, and change a few of their
// instructions so that they jump there. Every folder in patches/ is one such patch:
//
//	patch.toml   what it is for, and its sites: addresses in Xiegu's program, the bytes that have to be there now, and what replaces them
//	hook.c       the code that is added
//
// patches/order.toml says in which order they are applied. A patch can call the functions of those before it, and may change them by a site
// whose address is the name of a function.
//
// The way from the sources to a file:
//
//	Stock()       finds Xiegu's file and decrypts it                                 files.go
//	compile()     clang makes an object file of one hook.c                           compile.go
//	takeApart()   its functions, tables and texts, and the addresses they need       object.go
//	linker        gives these their addresses, and leaves out what is there already  linker.go, texts.go
//	Combine()     does that for one patch after the other, and changes the sites     patch.go
//	Encrypt()     and back into a file                                               files.go
//
// There is no linker script and no libc. The linker here is small because it has only one job: put read-only code and constants at the end of an
// image. Patches have no variables of the usual kind, as there is no start-up code that would set them. Their RAM is at fixed addresses, written
// in the sources, and docs/memory.md has the maps of what is free. docs/architecture.md explains all of this at more length.
//
// # A new patch, step by step
//
//  1. Find the place in Xiegu's program with a disassembler. docs/findings.md says what is known about it.
//  2. Make the folder patches/NAME-head or patches/NAME-main with the two files, and put its name into patches/order.toml. Memory that it needs is
//     entered in docs/memory.toml.
//  3. Call Xiegu's functions as in patches/direct.h, and draw with patches/draw.h. A setting for the menu: patches/menu.h and
//     patches/menu-head/topics.h.
//  4. Write a test. The package internal/emu runs what Combine() returns in an emulator, next to Xiegu's program.
//  5. Raise patches/version.h, and build both units. The output says how large they have become, and what room is left.
//
// If something goes wrong: every check here returns an error with a sentence that says what to look at.
package firmware
