/* Xiegu's functions, by their address:
 *
 *     void delay_ms(int) AT(0x0800a465);
 *
 * The build tool knows such a name and makes a direct call of it, 4 bytes. A call through a pointer, ((void (*)(int))0x0800a465)(10), needs a register
 * and up to 8 bytes, and takes longer. The address of a function is odd, as always in Thumb code. */
#pragma once
#define AT(address) __asm__("stock_" #address)
